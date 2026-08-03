package monitor

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hive-scheduler/hive-scheduler/internal/scheduler"
	"github.com/hive-scheduler/hive-scheduler/pkg/metrics"
)

// registerOnce ensures pkg/metrics collectors are registered exactly
// once per process. MustRegister panics on duplicate registration, so
// we recover from the specific AlreadyRegistered panic and move on.
func registerOnce() {
	defer func() {
		if r := recover(); r != nil {
			if !strings.Contains(fmt.Sprint(r), "duplicate metrics collector") {
				panic(r)
			}
		}
	}()
	metrics.Register()
}

var registerOnceGuard sync.Once

func init() {
	registerOnceGuard.Do(registerOnce)
}

// newTestServer returns a MonitorServer wired to a real AlertManager
// (zero side effects, no external deps).
func newTestServer() *MonitorServer {
	return NewMonitorServer(scheduler.NewAlertManager())
}

// freePort asks the kernel for an unused TCP port.
func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// TestNewMonitorServer ensures fields are initialized and AlertManager is wired.
func TestNewMonitorServer(t *testing.T) {
	am := scheduler.NewAlertManager()
	s := NewMonitorServer(am)

	if s == nil {
		t.Fatal("NewMonitorServer returned nil")
	}
	if s.alertMgr != am {
		t.Error("alertMgr not wired")
	}
	if s.metrics == nil {
		t.Error("metrics collector not initialized")
	}
	if s.trace == nil {
		t.Error("tracer not initialized")
	}
	if s.port != 0 {
		t.Errorf("default port should be 0, got %d", s.port)
	}
}

// TestWithPort covers both fluent return and field mutation.
func TestWithPort(t *testing.T) {
	s := newTestServer()

	got := s.WithPort(9090)
	if got != s {
		t.Error("WithPort must return the same receiver for chaining")
	}
	if s.port != 9090 {
		t.Errorf("port = %d, want 9090", s.port)
	}
}

// TestTracer_StartSpan asserts name/startTime are set, endTime is zero.
func TestTracer_StartSpan(t *testing.T) {
	tr := NewTracer()
	before := time.Now()
	sp := tr.StartSpan("op")
	after := time.Now()

	if sp.name != "op" {
		t.Errorf("name = %q, want %q", sp.name, "op")
	}
	if sp.startTime.IsZero() {
		t.Error("startTime should be set")
	}
	if sp.startTime.Before(before) || sp.startTime.After(after) {
		t.Errorf("startTime %v outside [%v, %v]", sp.startTime, before, after)
	}
	if !sp.endTime.IsZero() {
		t.Error("endTime should be zero before End()")
	}
	if sp.Duration() != 0 {
		t.Error("Duration should be 0 before End()")
	}
}

// TestSpan_SetTag covers nil-map safety and accumulation.
func TestSpan_SetTag(t *testing.T) {
	sp := &Span{}

	sp.SetTag("k1", "v1")
	sp.SetTag("k2", "v2")

	if got := sp.tags["k1"]; got != "v1" {
		t.Errorf("tags[k1] = %q, want v1", got)
	}
	if got := sp.tags["k2"]; got != "v2" {
		t.Errorf("tags[k2] = %q, want v2", got)
	}
	if len(sp.tags) != 2 {
		t.Errorf("tags size = %d, want 2", len(sp.tags))
	}
}

// TestSpan_EndAndDuration verifies End sets endTime and Duration is correct.
func TestSpan_EndAndDuration(t *testing.T) {
	sp := &Span{startTime: time.Now().Add(-10 * time.Millisecond)}

	before := time.Now()
	sp.End()
	after := time.Now()

	if sp.endTime.Before(before) || sp.endTime.After(after) {
		t.Errorf("endTime %v outside [%v, %v]", sp.endTime, before, after)
	}
	d := sp.Duration()
	if d < 10*time.Millisecond {
		t.Errorf("Duration %v should be >= 10ms", d)
	}
	if d > time.Second {
		t.Errorf("Duration %v unreasonably large", d)
	}
}

// TestHealthHandlerShape is exercised via TestHealthAndMetricsRoutes
// against a real HTTP listener — handler-level coverage lives there
// to avoid registering a duplicate Gin router for an unauth probe.

// TestHealthAndMetricsRoutes boots a real server on a random port and
// hits both /healthz and /metrics, then cancels to trigger graceful
// shutdown. This is the integration-level test that exercises Start().
func TestHealthAndMetricsRoutes(t *testing.T) {
	port := freePort(t)
	s := newTestServer().WithPort(port)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Start in a goroutine; it returns when the server is shut down.
	errCh := make(chan error, 1)
	go func() { errCh <- s.Start(ctx) }()

	// Wait for the listener to be ready by polling /healthz.
	url := "http://127.0.0.1:" + itoa(port)
	if !waitForReady(t, url+"/healthz", 2*time.Second) {
		cancel()
		t.Fatal("server did not become ready in time")
	}

	// /healthz
	resp, err := http.Get(url + "/healthz")
	if err != nil {
		t.Fatalf("GET /healthz: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("/healthz status = %d, want 200", resp.StatusCode)
	}
	var hb map[string]any
	if err := json.Unmarshal(body, &hb); err != nil {
		t.Fatalf("healthz body: %v", err)
	}
	if hb["status"] != "healthy" {
		t.Errorf("healthz status = %v, want healthy", hb["status"])
	}

	// /metrics should serve the Prometheus handler with at least one
	// hive_* metric exposed. Register the metric package's collectors
	// (only cmd/* binaries call metrics.Register() in production) and
	// seed one sample so the assertion is stable regardless of the
	// 15s collectMetrics ticker cadence. Registration is guarded by
	// init() at the top of this file.
	metrics.TaskScheduleTotal.WithLabelValues("ns", "type", "trigger").Inc()

	resp, err = http.Get(url + "/metrics")
	if err != nil {
		t.Fatalf("GET /metrics: %v", err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("/metrics status = %d, want 200", resp.StatusCode)
	}
	if !strings.Contains(string(body), "hive_task_schedule_total") {
		t.Errorf("/metrics output should contain hive_task_schedule_total; got:\n%s", truncate(string(body), 500))
	}

	// Trigger graceful shutdown.
	cancel()
	select {
	case err := <-errCh:
		if err != nil && err != http.ErrServerClosed {
			t.Errorf("Start returned unexpected error: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("server did not shut down within 3s")
	}
}

// TestStart_HonorsConfiguredPort asserts the port chosen via WithPort is
// actually bound (no default-8083 fallback for explicitly-set ports).
func TestStart_HonorsConfiguredPort(t *testing.T) {
	port := freePort(t)
	s := newTestServer().WithPort(port)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = s.Start(ctx)
	}()

	// Verify the configured port is the one accepting connections.
	if !waitForReady(t, "http://127.0.0.1:"+itoa(port)+"/healthz", 2*time.Second) {
		t.Fatal("configured port not reachable")
	}

	cancel()
	wg.Wait()
}

// waitForReady polls url until it returns 200 or timeout elapses.
func waitForReady(t *testing.T, url string, timeout time.Duration) bool {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		resp, err := http.Get(url)
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return true
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}

// itoa is a tiny strconv-free int formatter to keep imports minimal.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// truncate limits s to n bytes for compact error messages.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…(truncated)"
}
