package executor

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// newTestServer builds a minimal ExecutorServer sufficient to exercise
// HealthHandler and Stats. Etcd / Redis clients are intentionally nil —
// those fields are only touched by Start / register / runHeartbeat, none
// of which are invoked here. This keeps the test hermetic: no network,
// no docker, no fixtures.
func newTestServer(t *testing.T) *ExecutorServer {
	t.Helper()
	gin.SetMode(gin.TestMode)
	return NewServer(
		"exec-test-1",
		"host-under-test",
		18080,
		nil, // etcd client — unused on this path
		nil, // redis client — unused on this path
		zap.NewNop(),
	)
}

func newHealthRouter(s *ExecutorServer, serviceName string) *gin.Engine {
	r := gin.New()
	r.GET("/health", s.HealthHandler(serviceName))
	return r
}

// doHealth issues a GET /health against the test router and decodes the
// JSON body into a map for ad-hoc assertions.
func doHealth(t *testing.T, r *gin.Engine) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v (raw=%q)", err, w.Body.String())
	}
	return w.Code, body
}

// ---- HealthHandler --------------------------------------------------

func TestHealthHandler_Returns200(t *testing.T) {
	s := newTestServer(t)
	r := newHealthRouter(s, "hive-executor")

	code, _ := doHealth(t, r)
	if code != http.StatusOK {
		t.Fatalf("status: got %d, want 200", code)
	}
}

func TestHealthHandler_ContainsAllFields(t *testing.T) {
	s := newTestServer(t)
	r := newHealthRouter(s, "hive-executor")

	code, body := doHealth(t, r)
	if code != http.StatusOK {
		t.Fatalf("status: got %d, want 200", code)
	}

	required := []string{"status", "service", "executor_id", "hostname", "tasks", "load", "uptime"}
	for _, k := range required {
		if _, ok := body[k]; !ok {
			t.Errorf("missing field %q in body: %v", k, body)
		}
	}
}

func TestHealthHandler_StatusIsOk(t *testing.T) {
	s := newTestServer(t)
	r := newHealthRouter(s, "svc")
	_, body := doHealth(t, r)
	if body["status"] != "ok" {
		t.Errorf("status: got %v, want ok", body["status"])
	}
}

func TestHealthHandler_ServiceNameIsPropagated(t *testing.T) {
	s := newTestServer(t)
	r := newHealthRouter(s, "my-custom-name")
	_, body := doHealth(t, r)
	if body["service"] != "my-custom-name" {
		t.Errorf("service: got %v, want my-custom-name", body["service"])
	}
}

func TestHealthHandler_ExecutorIDAndHostname(t *testing.T) {
	s := newTestServer(t)
	r := newHealthRouter(s, "svc")
	_, body := doHealth(t, r)

	if got := body["executor_id"]; got != "exec-test-1" {
		t.Errorf("executor_id: got %v, want exec-test-1", got)
	}
	if got := body["hostname"]; got != "host-under-test" {
		t.Errorf("hostname: got %v, want host-under-test", got)
	}
}

func TestHealthHandler_TasksAndLoadAreZeroAtStart(t *testing.T) {
	s := newTestServer(t)
	r := newHealthRouter(s, "svc")
	_, body := doHealth(t, r)

	// Stats is called against a pool that NewServer built but whose
	// workers have not been started (no Start() call). ActiveWorkers
	// must be 0.
	if got := body["tasks"]; got != float64(0) {
		t.Errorf("tasks: got %v, want 0 (no Start call yet)", got)
	}
	if got := body["load"]; got != float64(0) {
		t.Errorf("load: got %v, want 0", got)
	}
}

func TestHealthHandler_UptimeIsValidDurationString(t *testing.T) {
	s := newTestServer(t)
	r := newHealthRouter(s, "svc")
	_, body := doHealth(t, r)

	raw, ok := body["uptime"].(string)
	if !ok {
		t.Fatalf("uptime is not a string: %T", body["uptime"])
	}
	d, err := time.ParseDuration(raw)
	if err != nil {
		t.Fatalf("uptime not parseable: %q (%v)", raw, err)
	}
	if d < 0 {
		t.Errorf("uptime must be non-negative, got %s", d)
	}
}

func TestHealthHandler_UptimeGrowsOverTime(t *testing.T) {
	s := newTestServer(t)
	r := newHealthRouter(s, "svc")

	_, first := doHealth(t, r)
	time.Sleep(20 * time.Millisecond)
	_, second := doHealth(t, r)

	firstDur, _ := time.ParseDuration(first["uptime"].(string))
	secondDur, _ := time.ParseDuration(second["uptime"].(string))

	if secondDur <= firstDur {
		t.Errorf("uptime did not advance: first=%s second=%s", firstDur, secondDur)
	}
}

// ---- Stats -----------------------------------------------------------

func TestStats_RunningTasksZeroBeforeStart(t *testing.T) {
	s := newTestServer(t)
	st := s.Stats()
	if st.RunningTasks != 0 {
		t.Errorf("RunningTasks: got %d, want 0 (workers not yet started)", st.RunningTasks)
	}
}

func TestStats_LoadIsZeroInitially(t *testing.T) {
	s := newTestServer(t)
	st := s.Stats()
	if st.Load != 0 {
		t.Errorf("Load: got %d, want 0", st.Load)
	}
}

func TestStats_UptimeIsNonNegative(t *testing.T) {
	s := newTestServer(t)
	st := s.Stats()
	if st.Uptime < 0 {
		t.Errorf("Uptime must be non-negative, got %s", st.Uptime)
	}
}

func TestStats_UptimeIncreases(t *testing.T) {
	s := newTestServer(t)
	first := s.Stats().Uptime
	time.Sleep(25 * time.Millisecond)
	second := s.Stats().Uptime

	if second <= first {
		t.Errorf("uptime did not advance: first=%s second=%s", first, second)
	}
}

func TestStats_LoadDoesNotPanicWhenPoolIsAtCapacity(t *testing.T) {
	// Hit Stats() repeatedly and assert it never panics / errors out,
	// even when no workers have been activated. This guards against
	// any future regression in the div-by-zero guard.
	s := newTestServer(t)
	for i := 0; i < 100; i++ {
		_ = s.Stats()
	}
}

// ---- Handler is reusable on the same instance ----------------------

func TestHealthHandler_MultipleServicesShareOneServer(t *testing.T) {
	// Defensive: same ExecutorServer can back several /health routes with
	// distinct service names (e.g. blue/green deploy labels).
	s := newTestServer(t)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/health/blue", s.HealthHandler("hive-executor-blue"))
	r.GET("/health/green", s.HealthHandler("hive-executor-green"))

	for path, wantService := range map[string]string{
		"/health/blue":  "hive-executor-blue",
		"/health/green": "hive-executor-green",
	} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("%s: status got %d, want 200", path, w.Code)
		}
		var body map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &body)
		if body["service"] != wantService {
			t.Errorf("%s: service got %v, want %s", path, body["service"], wantService)
		}
	}
}
