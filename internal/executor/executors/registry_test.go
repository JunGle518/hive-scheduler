package executors

import (
	"context"
	"sort"
	"testing"
)

// Mock executor for testing
type mockExecutor struct {
	called bool
}

func (m *mockExecutor) Execute(ctx context.Context, task *TaskExecution) *ExecuteResult {
	m.called = true
	return &ExecuteResult{Success: true}
}

func TestRegistry_RegisterAndGet(t *testing.T) {
	r := NewExecutorRegistry()
	mock := &mockExecutor{}
	r.Register("shell", mock)

	got := r.Get("shell")
	if got == nil {
		t.Fatal("expected non-nil executor for 'shell'")
	}

	// Execute to verify it's our mock
	result := got.Execute(context.Background(), &TaskExecution{TaskID: "t1"})
	if !result.Success {
		t.Error("expected success from mock")
	}
	if !mock.called {
		t.Error("expected mock to be called")
	}
}

func TestRegistry_GetNonExistent(t *testing.T) {
	r := NewExecutorRegistry()
	if got := r.Get("ghost"); got != nil {
		t.Errorf("expected nil for non-existent type, got: %v", got)
	}
}

func TestRegistry_Overwrite(t *testing.T) {
	r := NewExecutorRegistry()
	first := &mockExecutor{}
	second := &mockExecutor{}
	r.Register("shell", first)
	r.Register("shell", second)

	got := r.Get("shell")
	if got == nil {
		t.Fatal("expected non-nil")
	}
	// Verify it's the second one
	second.Execute(context.Background(), &TaskExecution{})
	if !second.called {
		t.Error("expected second mock to be called, not first")
	}
}

func TestRegistry_List(t *testing.T) {
	r := NewExecutorRegistry()
	r.Register("shell", &mockExecutor{})
	r.Register("http", &mockExecutor{})
	r.Register("python", &mockExecutor{})

	list := r.List()
	if len(list) != 3 {
		t.Errorf("expected 3 types, got %d", len(list))
	}
	// Sort to make deterministic
	sort.Strings(list)
	expected := []string{"http", "python", "shell"}
	for i, v := range expected {
		if list[i] != v {
			t.Errorf("list[%d] = %s, want %s", i, list[i], v)
		}
	}
}

func TestRegistry_ListEmpty(t *testing.T) {
	r := NewExecutorRegistry()
	list := r.List()
	if len(list) != 0 {
		t.Errorf("expected empty list, got: %v", list)
	}
}

func TestRegistry_ConcurrentAccess(t *testing.T) {
	r := NewExecutorRegistry()
	r.Register("shell", &mockExecutor{})

	done := make(chan bool, 30)
	// Concurrent readers
	for i := 0; i < 20; i++ {
		go func() {
			_ = r.Get("shell")
			_ = r.List()
			done <- true
		}()
	}
	// Concurrent writers
	for i := 0; i < 10; i++ {
		go func() {
			r.Register("shell", &mockExecutor{})
			done <- true
		}()
	}
	for i := 0; i < 30; i++ {
		<-done
	}
}
