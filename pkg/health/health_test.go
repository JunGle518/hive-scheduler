package health

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

type stubChecker struct{ err error }

func (s stubChecker) HealthCheck(_ context.Context) error { return s.err }

func newTestRouter(h *Handler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/healthz", h.Healthz)
	r.GET("/readyz", h.Readyz)
	return r
}

func TestHealthz_ReturnsOKWithoutDeps(t *testing.T) {
	h := New("test-svc", "node-1", "v0.0.1")
	r := newTestRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status: got %d, want 200", w.Code)
	}
	var body Status
	if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Status != "ok" {
		t.Errorf("status field: got %q, want %q", body.Status, "ok")
	}
	if body.Service != "test-svc" {
		t.Errorf("service: got %q, want %q", body.Service, "test-svc")
	}
	if body.Uptime == "" {
		t.Error("uptime should be populated")
	}
}

func TestReadyz_NotReadyByDefault(t *testing.T) {
	h := New("svc", "n1", "v1")
	r := newTestRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", w.Code)
	}
}

func TestReadyz_AllDepsOK(t *testing.T) {
	h := New("svc", "n1", "v1")
	h.Register("etcd", stubChecker{})
	h.Register("mysql", stubChecker{})
	h.Register("redis", stubChecker{})
	h.MarkReady()

	r := newTestRouter(h)
	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d, body=%s", w.Code, w.Body.String())
	}
	var body Status
	_ = json.NewDecoder(w.Body).Decode(&body)
	if body.Status != "ok" {
		t.Errorf("status: got %q", body.Status)
	}
	for _, dep := range []string{"etcd", "mysql", "redis"} {
		if body.Checks[dep] != "ok" {
			t.Errorf("dep %s: got %q, want ok", dep, body.Checks[dep])
		}
	}
}

func TestReadyz_OneDepDown(t *testing.T) {
	h := New("svc", "n1", "v1")
	h.Register("etcd", stubChecker{})
	h.Register("mysql", stubChecker{err: errors.New("connection refused")})
	h.Register("redis", stubChecker{})
	h.MarkReady()

	r := newTestRouter(h)
	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", w.Code)
	}
	var body Status
	_ = json.NewDecoder(w.Body).Decode(&body)
	if body.Status != "degraded" {
		t.Errorf("status: got %q, want degraded", body.Status)
	}
	if body.Checks["mysql"] == "ok" {
		t.Error("mysql should not be ok")
	}
	if body.Checks["etcd"] != "ok" || body.Checks["redis"] != "ok" {
		t.Errorf("other deps should remain ok, got %+v", body.Checks)
	}
}

func TestReadyz_ProbeRunsInParallel(t *testing.T) {
	// 3 deps each sleep 200ms; readiness probe must finish in < 500ms.
	slow := func(_ context.Context) error { time.Sleep(200 * time.Millisecond); return nil }
	h := New("svc", "n1", "v1")
	h.Register("a", checkerFunc(slow))
	h.Register("b", checkerFunc(slow))
	h.Register("c", checkerFunc(slow))
	h.MarkReady()

	r := newTestRouter(h)
	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	w := httptest.NewRecorder()

	start := time.Now()
	r.ServeHTTP(w, req)
	elapsed := time.Since(start)

	if elapsed > 500*time.Millisecond {
		t.Errorf("probe ran serially (took %s); expected parallel <500ms", elapsed)
	}
	if w.Code != http.StatusOK {
		t.Errorf("status: got %d, want 200", w.Code)
	}
}

func TestReadyz_MarkNotReady(t *testing.T) {
	h := New("svc", "n1", "v1")
	h.Register("etcd", stubChecker{})
	h.MarkReady()
	h.MarkNotReady()

	r := newTestRouter(h)
	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("MarkNotReady should flip readiness, got %d", w.Code)
	}
}

func TestHealthz_IsLeaderHook(t *testing.T) {
	h := New("sched", "n1", "v1")
	h.IsLeader = func() bool { return true }
	r := newTestRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	var body Status
	_ = json.NewDecoder(w.Body).Decode(&body)
	if !body.Leader {
		t.Errorf("expected leader=true via hook")
	}
}

type checkerFunc func(context.Context) error

func (f checkerFunc) HealthCheck(ctx context.Context) error { return f(ctx) }