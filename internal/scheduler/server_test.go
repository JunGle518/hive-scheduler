package scheduler

import (
	"testing"
	"time"

	"go.uber.org/zap"
)

// fakeClock is a tiny injectable clock used by Server to verify the
// Uptime() return value without sleeping in tests.
type fakeClock struct {
	t time.Time
}

func (f *fakeClock) Now() time.Time { return f.t }

// TestServer_Uptime_GrowsOverTime uses the public Uptime() entry point
// with a real clock but only a brief delay. We keep it small so it stays
// fast.
func TestServer_Uptime_GrowsOverTime(t *testing.T) {
	s := &Server{startTime: time.Now().Add(-2 * time.Second)}
	up := s.Uptime()
	if up < time.Second {
		t.Errorf("Uptime should be ~2s, got %s", up)
	}
	if up > 5*time.Second {
		t.Errorf("Uptime is suspiciously large: %s", up)
	}
}

func TestServer_Stop_IsIdempotent(t *testing.T) {
	// Stop closes stopCh and waits on a zero wg; calling it twice should
	// not panic and not block. We construct the bare struct so we don't
	// need a running etcd/mysql stack.
	s := &Server{
		logger:  zap.NewNop(),
		stopCh:  make(chan struct{}),
	}

	done := make(chan struct{})
	go func() {
		s.Stop()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Stop blocked for >2s")
	}

	// Second call must close a closed channel cleanly via the recover
	// dance in stdlib; we explicitly guard against that in our code.
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("second Stop panicked: %v", r)
		}
	}()
	// wrap the second stop in a timeout-bound goroutine to avoid hangs
	done2 := make(chan struct{})
	go func() {
		s.Stop()
		close(done2)
	}()
	select {
	case <-done2:
	case <-time.After(2 * time.Second):
		t.Fatal("second Stop blocked for >2s")
	}
}

// Note: a Start-cancel integration test would need a real etcd /
// mysql / redis, which is the job of test/e2e rather than a unit test.
// We deliberately cover only the pure-function paths here.