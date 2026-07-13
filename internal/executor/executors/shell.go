package executors

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"sync"
	"time"
)

// ShellExecutor executes shell scripts
type ShellExecutor struct {
	workDir string
}

// NewShellExecutor creates a new shell executor
func NewShellExecutor(workDir string) *ShellExecutor {
	return &ShellExecutor{
		workDir: workDir,
	}
}

// Execute executes a shell script.
//
// Implementation note: cmd.Run() launches the child and writes to cmd.Process
// inside the goroutine. We must wait for `started` before touching
// cmd.Process from the calling goroutine (e.g. for Kill on cancel/timeout);
// otherwise the race detector flags os/exec internals. After cancellation
// we also wait for the run goroutine to fully exit before returning so we
// never leak it.
func (e *ShellExecutor) Execute(ctx context.Context, task *TaskExecution) *ExecuteResult {
	start := time.Now()

	var stdout, stderr bytes.Buffer

	cmd := exec.CommandContext(ctx, "bash", "-c", task.Config)
	if e.workDir != "" {
		cmd.Dir = e.workDir
	}
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	// Start the command ourselves (rather than using Cmd.Run in the
	// goroutine) so that cmd.Process is fully populated before any other
	// goroutine — including the caller — reads it.
	if err := cmd.Start(); err != nil {
		return &ExecuteResult{
			Success:  false,
			Output:   "",
			Error:    fmt.Sprintf("failed to start command: %v", err),
			ExitCode: -1,
			Duration: time.Since(start).Milliseconds(),
		}
	}

	var runErr error
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		runErr = cmd.Wait()
	}()

	// Wait for either completion or context cancellation.
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-ctx.Done():
		// Context cancelled or timed out. Kill the child (safe now that
		// cmd.Start has returned) and wait for the goroutine.
		_ = cmd.Process.Kill()
		<-done
		return &ExecuteResult{
			Success:  false,
			Output:   stdout.String(),
			Error:    fmt.Sprintf("task execution cancelled: %v", ctx.Err()),
			ExitCode: -1,
			Duration: time.Since(start).Milliseconds(),
		}
	case <-done:
		// Command completed normally.
	}

	duration := time.Since(start).Milliseconds()

	if runErr != nil {
		exitCode := -1
		if exitError, ok := runErr.(*exec.ExitError); ok {
			exitCode = exitError.ExitCode()
		}
		return &ExecuteResult{
			Success:  false,
			Output:   stdout.String(),
			Error:    stderr.String(),
			ExitCode: exitCode,
			Duration: duration,
		}
	}

	return &ExecuteResult{
		Success:  true,
		Output:   stdout.String(),
		ExitCode: 0,
		Duration: duration,
	}
}