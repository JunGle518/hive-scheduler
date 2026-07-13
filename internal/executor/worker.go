package executor

import (
	"context"
	"log"
	"sync/atomic"
	"time"

	"github.com/hive-scheduler/hive-scheduler/internal/executor/executors"
)

// Worker represents a worker that executes tasks
type Worker struct {
	id          int
	taskQueue   chan *executors.TaskExecution
	executors   *executors.ExecutorRegistry
	executorID  string
	active      atomic.Bool
	currentTask *executors.TaskExecution
	cancel      context.CancelFunc
}

// NewWorker creates a new worker
func NewWorker(id int, taskQueue chan *executors.TaskExecution, reg *executors.ExecutorRegistry, executorID string) *Worker {
	return &Worker{
		id:         id,
		taskQueue:  taskQueue,
		executors:  reg,
		executorID: executorID,
	}
}

// Run starts the worker loop
func (w *Worker) Run(ctx context.Context) {
	log.Printf("worker %d started", w.id)

	for {
		select {
		case <-ctx.Done():
			log.Printf("worker %d stopped: %v", w.id, ctx.Err())
			return
		case task, ok := <-w.taskQueue:
			if !ok {
				log.Printf("worker %d: task queue closed", w.id)
				return
			}
			w.executeTask(ctx, task)
		}
	}
}

func (w *Worker) executeTask(parentCtx context.Context, task *executors.TaskExecution) {
	w.active.Store(true)
	w.currentTask = task

	// Build the execution context: parent first, then per-task timeout.
	// A single cancel is captured in w.cancel so the task can be aborted
	// externally (e.g. via API) and the defer below releases both layers.
	var (
		execCtx context.Context
		cancel  context.CancelFunc
	)
	if task.Timeout > 0 {
		execCtx, cancel = context.WithTimeout(parentCtx, time.Duration(task.Timeout)*time.Second)
	} else {
		execCtx, cancel = context.WithCancel(parentCtx)
	}
	w.cancel = cancel

	defer func() {
		w.active.Store(false)
		w.currentTask = nil
		w.cancel = nil
		cancel()
	}()

	log.Printf("worker %d: executing task %s (instance: %s, timeout=%ds)",
		w.id, task.TaskID, task.InstanceID, task.Timeout)

	// Get executor for task type
	taskExec := w.executors.Get(task.TaskType)
	if taskExec == nil {
		result := &executors.ExecuteResult{
			Success:  false,
			Error:    "unknown task type: " + task.TaskType,
			Duration: 0,
		}
		w.onFailure(task, result)
		return
	}

	// Execute task
	result := taskExec.Execute(execCtx, task)

	// Handle result
	if result.Success {
		w.onSuccess(task, result)
	} else {
		w.onFailure(task, result)
	}
}

func (w *Worker) onSuccess(task *executors.TaskExecution, result *executors.ExecuteResult) {
	log.Printf("worker %d: task %s (instance: %s) succeeded in %dms",
		w.id, task.TaskID, task.InstanceID, result.Duration)
}

func (w *Worker) onFailure(task *executors.TaskExecution, result *executors.ExecuteResult) {
	log.Printf("worker %d: task %s (instance: %s) failed: %s",
		w.id, task.TaskID, task.InstanceID, result.Error)
}

// IsActive returns whether the worker is currently executing a task
func (w *Worker) IsActive() bool {
	return w.active.Load()
}
