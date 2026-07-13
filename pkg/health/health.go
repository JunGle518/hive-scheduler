// Package health provides liveness and readiness HTTP handlers for the
// Hive Scheduler services.
//
// Conventions:
//
//   GET /healthz  – liveness; cheap, no dependencies. Returns 200 if the
//                   process is up and the event loop is alive.
//   GET /readyz   – readiness; checks downstream dependencies (etcd,
//                   mysql, redis). Returns 503 if any required dependency
//                   is unhealthy so Kubernetes stops routing traffic.
//
// A small JSON body is always returned so operators can curl the endpoint
// for a quick status check.
package health

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
)

// Checker is implemented by anything that can self-report whether it is
// healthy (etcd client, mysql pool, redis client, …).
type Checker interface {
	// HealthCheck returns nil when the dependency is reachable. A non-nil
	// error is forwarded verbatim into the readiness response payload.
	HealthCheck(ctx context.Context) error
}

// Status is the JSON body returned by both endpoints.
type Status struct {
	Status     string            `json:"status"`               // "ok" | "degraded" | "unhealthy"
	Service    string            `json:"service"`              // service name
	NodeID     string            `json:"node_id,omitempty"`    // optional
	Leader     bool              `json:"leader,omitempty"`     // optional (scheduler only)
	Uptime     string            `json:"uptime"`               // human readable
	StartedAt  time.Time         `json:"started_at"`
	Checks     map[string]string `json:"checks,omitempty"`     // dep name -> "ok" | error message
	Version    string            `json:"version,omitempty"`
}

// Handler serves /healthz and /readyz for a given service. It is safe to
// register on multiple gin routers (scheduler, executor, gateway).
type Handler struct {
	service  string
	nodeID   string
	version  string
	started  time.Time
	ready    atomic.Bool // flipped to true once ProbeDependencies succeeds at least once
	checksMu sync.RWMutex
	checks   map[string]Checker

	// Optional hooks used by callers that want to surface custom data.
	IsLeader func() bool
	Uptime   func() time.Duration
}

// New constructs a Handler. Callers add dependencies via Register and
// must invoke MarkReady() once startup completes.
func New(service, nodeID, version string) *Handler {
	return &Handler{
		service: service,
		nodeID:  nodeID,
		version: version,
		started: time.Now(),
		checks:  make(map[string]Checker),
	}
}

// Register adds a named dependency check. Multiple dependencies may be
// registered; the readiness endpoint reports each independently.
func (h *Handler) Register(name string, c Checker) {
	h.checksMu.Lock()
	defer h.checksMu.Unlock()
	h.checks[name] = c
}

// MarkReady flips the readiness flag. Called by main() once the service
// has finished initialising (server listening, leader campaign attempted,
// etc.).
func (h *Handler) MarkReady() { h.ready.Store(true) }

// MarkNotReady forces the /readyz endpoint to return 503 even if all
// dependencies look healthy. Useful while draining traffic on shutdown.
func (h *Handler) MarkNotReady() { h.ready.Store(false) }

// IsReady reports the current readiness flag (for tests / introspection).
func (h *Handler) IsReady() bool { return h.ready.Load() }

// Healthz is a gin handler for GET /healthz. It is intentionally cheap and
// MUST NOT touch external systems; it exists so K8s can restart pods that
// have deadlocked.
func (h *Handler) Healthz(c *gin.Context) {
	resp := Status{
		Status:    "ok",
		Service:   h.service,
		NodeID:    h.nodeID,
		StartedAt: h.started,
		Uptime:    time.Since(h.started).Truncate(time.Second).String(),
		Version:   h.version,
	}
	if h.IsLeader != nil {
		resp.Leader = h.IsLeader()
	}
	c.JSON(http.StatusOK, resp)
}

// Readyz is a gin handler for GET /readyz. It probes every registered
// dependency in parallel and returns:
//
//   200 OK          — service is ready AND all checks pass
//   503 Unavailable — service is not ready OR any check fails
//
// Each dependency is given a 2s timeout so a single slow backend cannot
// stall the entire readiness probe.
func (h *Handler) Readyz(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()

	h.checksMu.RLock()
	deps := make(map[string]Checker, len(h.checks))
	for k, v := range h.checks {
		deps[k] = v
	}
	h.checksMu.RUnlock()

	results := make(map[string]string, len(deps))
	var wg sync.WaitGroup
	var mu sync.Mutex
	var failed int32 // atomic; 0 == all good

	for name, chk := range deps {
		wg.Add(1)
		go func(name string, chk Checker) {
			defer wg.Done()
			if err := chk.HealthCheck(ctx); err != nil {
				atomic.AddInt32(&failed, 1)
				mu.Lock()
				results[name] = err.Error()
				mu.Unlock()
				return
			}
			mu.Lock()
			results[name] = "ok"
			mu.Unlock()
		}(name, chk)
	}
	wg.Wait()

	resp := Status{
		Service:   h.service,
		NodeID:    h.nodeID,
		StartedAt: h.started,
		Uptime:    time.Since(h.started).Truncate(time.Second).String(),
		Version:   h.version,
		Checks:    results,
	}

	ready := h.ready.Load() && atomic.LoadInt32(&failed) == 0
	if ready {
		resp.Status = "ok"
		c.JSON(http.StatusOK, resp)
		return
	}

	if !h.ready.Load() {
		resp.Status = "starting"
	} else {
		resp.Status = "degraded"
	}
	c.JSON(http.StatusServiceUnavailable, resp)
}

// Snapshot returns the latest readiness state as a JSON-encoded byte slice.
// Used by tests and by the /metrics bridge.
func (h *Handler) Snapshot() ([]byte, error) {
	h.checksMu.RLock()
	defer h.checksMu.RUnlock()
	out := struct {
		Ready   bool              `json:"ready"`
		Service string            `json:"service"`
		NodeID  string            `json:"node_id"`
		Uptime  string            `json:"uptime"`
		Checks  map[string]string `json:"checks"`
	}{
		Ready:   h.ready.Load(),
		Service: h.service,
		NodeID:  h.nodeID,
		Uptime:  time.Since(h.started).Truncate(time.Second).String(),
		Checks:  make(map[string]string, len(h.checks)),
	}
	for k := range h.checks {
		out.Checks[k] = "registered"
	}
	return json.Marshal(out)
}