package executors

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"time"
)

// HTTPExecutor executes HTTP requests
type HTTPExecutor struct {
	client     *http.Client
	maxRetries int
}

// NewHTTPExecutor creates a new HTTP executor
func NewHTTPExecutor(timeout time.Duration, maxRetries int) *HTTPExecutor {
	return &HTTPExecutor{
		client: &http.Client{
			Timeout: timeout,
		},
		maxRetries: maxRetries,
	}
}

// Execute executes an HTTP request
func (e *HTTPExecutor) Execute(ctx context.Context, task *TaskExecution) *ExecuteResult {
	start := time.Now()

	// Parse config - expecting JSON with url, method, headers, body
	url := task.Config
	method := "GET"
	body := ""

	// Try to parse as JSON for more detailed config
	var reqBody *bytes.Buffer
	if body != "" {
		reqBody = bytes.NewBufferString(body)
	} else {
		reqBody = bytes.NewBuffer(nil)
	}

	// Create request
	req, err := http.NewRequestWithContext(ctx, method, url, reqBody)
	if err != nil {
		return &ExecuteResult{
			Success:  false,
			Error:    fmt.Sprintf("failed to create request: %v", err),
			Duration: time.Since(start).Milliseconds(),
		}
	}

	// Execute with retries
	var resp *http.Response
	for i := 0; i <= e.maxRetries; i++ {
		resp, err = e.client.Do(req)
		if err == nil {
			break
		}
		// Exponential backoff
		if i < e.maxRetries {
			select {
			case <-ctx.Done():
				return &ExecuteResult{
					Success:  false,
					Error:    fmt.Sprintf("request cancelled: %v", ctx.Err()),
					Duration: time.Since(start).Milliseconds(),
				}
			case <-time.After(time.Duration(1<<i) * time.Second):
				// retry
			}
		}
	}

	duration := time.Since(start).Milliseconds()

	if err != nil {
		return &ExecuteResult{
			Success:  false,
			Error:    fmt.Sprintf("request failed after %d retries: %v", e.maxRetries, err),
			Duration: duration,
		}
	}
	defer resp.Body.Close()

	// Read response body
	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return &ExecuteResult{
			Success:  false,
			Error:    fmt.Sprintf("failed to read response: %v", err),
			Duration: duration,
		}
	}

	// Check status code
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return &ExecuteResult{
			Success:  true,
			Output:   string(bodyBytes),
			ExitCode: resp.StatusCode,
			Duration: duration,
		}
	}

	return &ExecuteResult{
		Success:  false,
		Output:   string(bodyBytes),
		Error:    fmt.Sprintf("HTTP %d", resp.StatusCode),
		ExitCode: resp.StatusCode,
		Duration: duration,
	}
}
