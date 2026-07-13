package executors

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestShellExecutor_Success(t *testing.T) {
	exec := NewShellExecutor("")
	result := exec.Execute(context.Background(), &TaskExecution{
		TaskID: "t1",
		Config: "echo hello",
	})
	if !result.Success {
		t.Errorf("expected success, got: %+v", result)
	}
	if !strings.Contains(result.Output, "hello") {
		t.Errorf("expected output to contain 'hello', got: %q", result.Output)
	}
	if result.ExitCode != 0 {
		t.Errorf("expected exit code 0, got %d", result.ExitCode)
	}
}

func TestShellExecutor_NonZeroExit(t *testing.T) {
	exec := NewShellExecutor("")
	result := exec.Execute(context.Background(), &TaskExecution{
		TaskID: "t1",
		Config: "exit 42",
	})
	if result.Success {
		t.Error("expected failure for non-zero exit")
	}
	if result.ExitCode != 42 {
		t.Errorf("expected exit code 42, got %d", result.ExitCode)
	}
}

func TestShellExecutor_StderrCapture(t *testing.T) {
	exec := NewShellExecutor("")
	result := exec.Execute(context.Background(), &TaskExecution{
		TaskID: "t1",
		Config: "echo oops >&2; exit 1",
	})
	if result.Success {
		t.Error("expected failure")
	}
	if !strings.Contains(result.Error, "oops") {
		t.Errorf("expected stderr to contain 'oops', got: %q", result.Error)
	}
}

func TestShellExecutor_ContextCancel(t *testing.T) {
	exec := NewShellExecutor("")
	ctx, cancel := context.WithCancel(context.Background())
	// Cancel almost immediately
	go func() {
		time.Sleep(10 * time.Millisecond)
		cancel()
	}()
	result := exec.Execute(ctx, &TaskExecution{
		TaskID: "t1",
		Config: "sleep 5",
	})
	if result.Success {
		t.Error("expected failure due to cancellation")
	}
	if !strings.Contains(result.Error, "cancel") && !strings.Contains(result.Error, "context") {
		t.Errorf("expected cancel-related error, got: %q", result.Error)
	}
}

func TestShellExecutor_Timeout(t *testing.T) {
	exec := NewShellExecutor("")
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	result := exec.Execute(ctx, &TaskExecution{
		TaskID: "t1",
		Config: "sleep 5",
	})
	if result.Success {
		t.Error("expected failure due to timeout")
	}
}

func TestShellExecutor_WorkDir(t *testing.T) {
	exec := NewShellExecutor("/tmp")
	result := exec.Execute(context.Background(), &TaskExecution{
		TaskID: "t1",
		Config: "pwd",
	})
	if !result.Success {
		t.Fatalf("unexpected failure: %+v", result)
	}
	// /tmp may resolve to /private/tmp on macOS; check both
	out := strings.TrimSpace(result.Output)
	if out != "/tmp" && out != "/private/tmp" {
		t.Errorf("expected pwd=/tmp, got: %q", out)
	}
}

func TestShellExecutor_DurationRecorded(t *testing.T) {
	exec := NewShellExecutor("")
	result := exec.Execute(context.Background(), &TaskExecution{
		TaskID: "t1",
		Config: "sleep 0.1",
	})
	if !result.Success {
		t.Fatalf("expected success: %+v", result)
	}
	if result.Duration < 50 {
		t.Errorf("expected duration >= 50ms, got %d", result.Duration)
	}
}

func TestShellExecutor_EmptyCommand(t *testing.T) {
	exec := NewShellExecutor("")
	result := exec.Execute(context.Background(), &TaskExecution{
		TaskID: "t1",
		Config: "",
	})
	// Empty bash -c "" exits 0 (no-op)
	if !result.Success {
		t.Errorf("expected success for empty command, got: %+v", result)
	}
}
