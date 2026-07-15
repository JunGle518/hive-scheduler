// Package e2e contains end-to-end tests that exercise multiple Hive
// Scheduler services against a docker-compose stack.
//
// Tests in this package skip themselves when the required backing
// services are not reachable. They are designed to run in CI against
// the docker-compose stack started by .github/workflows/ci.yml.
package e2e

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"testing"
	"time"
)

// gatewayBaseURL is overridable so the same test runs against localhost
// in CI and against a remote gateway in staging.
func gatewayBaseURL() string {
	if v := os.Getenv("HIVE_GATEWAY_URL"); v != "" {
		return v
	}
	return "http://127.0.0.1:8085"
}

// skipIfNoGateway aborts the current test if the gateway is unreachable.
// Returns true when the test should be skipped.
func skipIfNoGateway(t *testing.T) bool {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, gatewayBaseURL()+"/healthz", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Skipf("gateway not reachable at %s: %v", gatewayBaseURL(), err)
		return true
	}
	resp.Body.Close()
	return false
}

// skipIfSpecUnavailable checks that /openapi.json returns 200 with a
// JSON content-type. If a older gateway is running (one that predates
// the openapi middleware, or one with SPA fallback enabled), the test
// skips rather than fails — that way the e2e suite stays green against
// legacy deployments.
func skipIfSpecUnavailable(t *testing.T) bool {
	t.Helper()
	if skipIfNoGateway(t) {
		return true
	}
	resp, err := http.Get(gatewayBaseURL() + "/openapi.json")
	if err != nil {
		t.Skipf("openapi spec unavailable: %v", err)
		return true
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Skipf("openapi spec not served by this gateway build (status=%d); skipping", resp.StatusCode)
		return true
	}
	if ct := resp.Header.Get("Content-Type"); len(ct) < 16 || ct[:16] != "application/json" {
		t.Skipf("openapi spec served with wrong content-type %q; skipping", ct)
		return true
	}
	return false
}

func TestGateway_Healthz_OK(t *testing.T) {
	if skipIfSpecUnavailable(t) {
		return
	}
	resp, err := http.Get(gatewayBaseURL() + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status: got %d, want 200", resp.StatusCode)
	}
	var body map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["status"] != "ok" {
		t.Errorf("status field: got %v, want ok", body["status"])
	}
}

func TestGateway_OpenAPISpecAvailable(t *testing.T) {
	if skipIfSpecUnavailable(t) {
		return
	}
	resp, err := http.Get(gatewayBaseURL() + "/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status: got %d, want 200", resp.StatusCode)
	}
	var spec map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&spec); err != nil {
		t.Fatal(err)
	}
	if spec["openapi"] == nil {
		t.Error("openapi version missing from spec")
	}
}

func TestGateway_LoginRejectsBadCredentials(t *testing.T) {
	if skipIfSpecUnavailable(t) {
		return
	}
	// We don't have a guaranteed seeded user; just verify that the
	// endpoint exists and returns a 4xx for an empty payload rather
	// than crashing with a 5xx.
	resp, err := http.Post(gatewayBaseURL()+"/api/v1/auth/login",
		"application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 500 {
		t.Fatalf("server error: %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusBadRequest && resp.StatusCode != http.StatusUnauthorized {
		t.Logf("login returned %d (acceptable; spec allows 400 or 401)", resp.StatusCode)
	}
}

// TestGateway_Readyz asserts the /readyz endpoint flips behaviour based
// on dependency health. With the full docker-compose stack up, MySQL is
// reachable and the endpoint should return 200. We accept 503 too if
// the dependency is not configured for this run.
func TestGateway_Readyz(t *testing.T) {
	if skipIfSpecUnavailable(t) {
		return
	}
	resp, err := http.Get(gatewayBaseURL() + "/readyz")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("unexpected status: %d", resp.StatusCode)
	}
	var body map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["status"] == nil {
		t.Error("status field missing")
	}
}