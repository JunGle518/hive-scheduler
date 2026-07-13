package executors

import (
	"context"
	"sync"
)

// TaskExecution represents a task to be executed
type TaskExecution struct {
	InstanceID string
	TaskID     string
	TaskType   string
	Config     string
	Timeout    int
	RetryCount int
}

// ExecuteResult represents the result of a task execution
type ExecuteResult struct {
	Success  bool
	Output   string
	Error    string
	ExitCode int
	Duration int64 // milliseconds
}

// TaskExecutor is the interface that all task executors must implement
type TaskExecutor interface {
	Execute(ctx context.Context, exec *TaskExecution) *ExecuteResult
}

// ExecutorRegistry manages all registered task executors
type ExecutorRegistry struct {
	executors map[string]TaskExecutor
	mu        sync.RWMutex
}

// NewExecutorRegistry creates a new executor registry
func NewExecutorRegistry() *ExecutorRegistry {
	return &ExecutorRegistry{
		executors: make(map[string]TaskExecutor),
	}
}

// Register registers a task executor for a specific task type
func (r *ExecutorRegistry) Register(taskType string, executor TaskExecutor) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.executors[taskType] = executor
}

// Get retrieves a task executor by task type
func (r *ExecutorRegistry) Get(taskType string) TaskExecutor {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.executors[taskType]
}

// List returns all registered task types
func (r *ExecutorRegistry) List() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	types := make([]string, 0, len(r.executors))
	for t := range r.executors {
		types = append(types, t)
	}
	return types
}
