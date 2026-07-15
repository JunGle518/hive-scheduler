package e2e

import (
	"context"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestGateway_ConcurrentHealthz hammers /healthz in parallel to confirm
// the handler is race-clean and the gateway stays up under load. This is
// a smoke test, not a real load test — for throughput numbers see
// docs/perf/.
func TestGateway_ConcurrentHealthz(t *testing.T) {
	if skipIfSpecUnavailable(t) {
		return
	}
	const goroutines = 50
	const requests = 200

	var wg sync.WaitGroup
	var ok200, other int64
	client := &http.Client{Timeout: 3 * time.Second}

	wg.Add(goroutines)
	for i := 0; i < goroutines; i++ {
		go func() {
			defer wg.Done()
			for j := 0; j < requests/goroutines; j++ {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				req, _ := http.NewRequestWithContext(ctx, http.MethodGet, gatewayBaseURL()+"/healthz", nil)
				resp, err := client.Do(req)
				cancel()
				if err != nil {
					atomic.AddInt64(&other, 1)
					continue
				}
				resp.Body.Close()
				if resp.StatusCode == http.StatusOK {
					atomic.AddInt64(&ok200, 1)
				} else {
					atomic.AddInt64(&other, 1)
				}
			}
		}()
	}
	wg.Wait()

	if ok200 == 0 {
		t.Fatalf("no successful requests (got %d non-200)", other)
	}
	t.Logf("healthz: %d OK / %d other out of %d", ok200, other, requests)
	if other > requests/10 {
		t.Errorf("more than 10%% failures: %d/%d", other, requests)
	}
}