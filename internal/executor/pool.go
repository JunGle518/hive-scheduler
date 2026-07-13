package executor

import (
	"context"
	"fmt"
	"log"
	"sync"
	"sync/atomic"

	"github.com/hive-scheduler/hive-scheduler/internal/executor/executors"
)

// WorkerPool manages a pool of workers
type WorkerPool struct {
	workers    map[int]*Worker
	taskQueue  chan *executors.TaskExecution
	maxWorkers int
	mu         sync.RWMutex
	stats      PoolStats
	executors  *executors.ExecutorRegistry
	executorID string
}

// PoolStats holds statistics about the worker pool
type PoolStats struct {
	ActiveWorkers int
	TotalTasks    int64
	FailedTasks   int64
}

// NewWorkerPool creates a new worker pool
func NewWorkerPool(maxWorkers int, executorID string, reg *executors.ExecutorRegistry) *WorkerPool {
	return &WorkerPool{
		workers:    make(map[int]*Worker),
		taskQueue:  make(chan *executors.TaskExecution, 1000),
		maxWorkers: maxWorkers,
		executorID: executorID,
		executors:  reg,
	}
}

// Start starts the worker pool
func (p *WorkerPool) Start(ctx context.Context) {
	log.Printf("starting worker pool with %d workers", p.maxWorkers)

	p.mu.Lock()
	for i := 0; i < p.maxWorkers; i++ {
		worker := NewWorker(i, p.taskQueue, p.executors, p.executorID)
		p.workers[i] = worker
		go worker.Run(ctx)
	}
	p.mu.Unlock()

	log.Printf("worker pool started")
}

// Submit submits a task to the pool
func (p *WorkerPool) Submit(task *executors.TaskExecution) error {
	select {
	case p.taskQueue <- task:
		atomic.AddInt64(&p.stats.TotalTasks, 1)
		return nil
	default:
		return fmt.Errorf("task queue is full")
	}
}

// Stats returns the current pool statistics
func (p *WorkerPool) Stats() PoolStats {
	p.mu.RLock()
	defer p.mu.RUnlock()

	activeWorkers := 0
	for _, w := range p.workers {
		if w.IsActive() {
			activeWorkers++
		}
	}

	return PoolStats{
		ActiveWorkers: activeWorkers,
		TotalTasks:    atomic.LoadInt64(&p.stats.TotalTasks),
		FailedTasks:   atomic.LoadInt64(&p.stats.FailedTasks),
	}
}

// TaskQueueSize returns the current size of the task queue
func (p *WorkerPool) TaskQueueSize() int {
	return len(p.taskQueue)
}

// Close closes the worker pool
func (p *WorkerPool) Close() {
	close(p.taskQueue)
}
