package scheduler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"sync"
	"time"

	"github.com/go-redis/redis/v8"
	"github.com/jmoiron/sqlx"
	"go.etcd.io/etcd/client/v3"
	"go.uber.org/zap"

	"github.com/hive-scheduler/hive-scheduler/pkg/metrics"
)

// TaskDispatcher dispatches tasks to executors
type TaskDispatcher struct {
	redis        *redis.Client
	etcd         *clientv3.Client
	mysql        *sqlx.DB
	loadBalancer *LoadBalancer
	logger       *zap.Logger
}

// NewTaskDispatcher creates a new task dispatcher
func NewTaskDispatcher(redis *redis.Client, etcd *clientv3.Client, mysql *sqlx.DB, logger *zap.Logger) *TaskDispatcher {
	lb := NewLoadBalancer(redis, etcd, logger)
	return &TaskDispatcher{
		redis:        redis,
		etcd:         etcd,
		mysql:        mysql,
		loadBalancer: lb,
		logger:       logger,
	}
}

// Dispatch dispatches a task to an executor
func (d *TaskDispatcher) Dispatch(ctx context.Context, task *Task) error {
	ns := fmt.Sprintf("%d", task.NamespaceID)
	tt := task.TaskType
	if task.NamespaceID == 0 {
		ns = "default"
	}

	// 1. Select an executor using load balancer
	executor, err := d.loadBalancer.Select(ctx, task)
	if err != nil {
		metrics.DispatchTotal.WithLabelValues(ns, tt, "failure").Inc()
		metrics.DispatchErrors.WithLabelValues(ns, tt, "no_executor").Inc()
		return fmt.Errorf("no available executor: %w", err)
	}

	d.logger.Info("dispatching task",
		zap.Int64("task_id", task.ID),
		zap.String("executor_id", executor.ID),
		zap.String("executor_host", executor.Host))

	// 2. Build dispatch message
	msg := &TaskDispatchMsg{
		TaskID:     task.ID,
		InstanceID: generateInstanceID(),
		ExecutorID: executor.ID,
		Config:     json.RawMessage(task.Config),
		Timeout:    task.Timeout,
		TaskType:   task.TaskType,
	}

	// 3. Send to executor (gRPC or HTTP)
	if err := d.sendToExecutor(ctx, executor, msg); err != nil {
		d.logger.Error("failed to send task to executor",
			zap.Int64("task_id", task.ID),
			zap.String("executor_id", executor.ID),
			zap.Error(err))
		metrics.DispatchTotal.WithLabelValues(ns, tt, "failure").Inc()
		metrics.DispatchErrors.WithLabelValues(ns, tt, "send_failed").Inc()
		// Requeue for retry
		d.requeueTask(ctx, task)
		return err
	}

	// 4. Update executor load
	d.loadBalancer.UpdateExecutorLoad(ctx, executor.ID, 1)

	// 5. Update task status in MySQL
	if err := d.updateTaskStatus(ctx, task.ID, InstanceStatusRunning); err != nil {
		d.logger.Warn("failed to update task status", zap.Error(err))
		metrics.DispatchErrors.WithLabelValues(ns, tt, "status_update_failed").Inc()
	}

	metrics.DispatchTotal.WithLabelValues(ns, tt, "success").Inc()

	d.logger.Info("task dispatched successfully",
		zap.Int64("task_id", task.ID),
		zap.String("instance_id", msg.InstanceID),
		zap.String("executor_id", executor.ID))

	return nil
}

// sharedHTTPClient is reused across dispatch calls to benefit from
// connection pooling. Timeout is set per-request via context.
var sharedHTTPClient = &http.Client{
	Timeout: 60 * time.Second,
	Transport: &http.Transport{
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 10,
		IdleConnTimeout:     90 * time.Second,
	},
}

// sendToExecutor sends a task to an executor over HTTP.
//
// NOTE: gRPC is defined in proto/executor but the runtime dispatcher
// only ships HTTP for now. Migrate to gRPC when per-request streaming
// and bidirectional cancellation are required.
func (d *TaskDispatcher) sendToExecutor(ctx context.Context, executor *Executor, msg *TaskDispatchMsg) error {
	// Build executor address
	addr := fmt.Sprintf("%s:%d", executor.Host, executor.Port)
	httpURL := fmt.Sprintf("http://%s/api/v1/task/submit", addr)

	data, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("failed to marshal dispatch message: %w", err)
	}

	// Per-request timeout via context. sharedHTTPClient.Timeout acts as a
	// safety net but reqCtx governs the actual deadline.
	timeout := time.Duration(msg.Timeout) * time.Second
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, "POST", httpURL, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := sharedHTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return fmt.Errorf("executor returned error status: %d", resp.StatusCode)
	}

	return nil
}

// requeueTask re-queues a failed task for retry
func (d *TaskDispatcher) requeueTask(ctx context.Context, task *Task) {
	// Add back to queue with same priority
	queue := NewTaskQueue(d.redis, d.logger)
	if err := queue.Enqueue(ctx, task, task.Priority); err != nil {
		d.logger.Error("failed to requeue task",
			zap.Int64("task_id", task.ID),
			zap.Error(err))
	}
}

// updateTaskStatus updates the status of a task instance
func (d *TaskDispatcher) updateTaskStatus(ctx context.Context, taskID int64, status string) error {
	query := `UPDATE hive_task SET status = ?, updated_at = NOW() WHERE id = ?`
	_, err := d.mysql.ExecContext(ctx, query, status, taskID)
	return err
}

// generateInstanceID generates a unique instance ID
func generateInstanceID() string {
	return fmt.Sprintf("%d-%d", time.Now().UnixNano(), rand.Intn(1000000))
}

// LoadBalancer selects executors using various strategies
type LoadBalancer struct {
	strategies []SelectStrategy
	redis      *redis.Client
	etcd       *clientv3.Client
	logger     *zap.Logger
	mu         sync.RWMutex
}

// NewLoadBalancer creates a new load balancer with default strategies
func NewLoadBalancer(redis *redis.Client, etcd *clientv3.Client, logger *zap.Logger) *LoadBalancer {
	lb := &LoadBalancer{
		strategies: make([]SelectStrategy, 0),
		redis:      redis,
		etcd:       etcd,
		logger:     logger,
	}

	// Add default strategies
	lb.strategies = append(lb.strategies, &RoundRobinStrategy{})
	lb.strategies = append(lb.strategies, &LeastLoadStrategy{})

	return lb
}

// Select selects an executor for a task
func (lb *LoadBalancer) Select(ctx context.Context, task *Task) (*Executor, error) {
	// Get all online executors from etcd
	executors, err := lb.getOnlineExecutors(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get executors: %w", err)
	}

	if len(executors) == 0 {
		return nil, ErrNoExecutorAvailable
	}

	// Filter by target labels if specified
	filtered := lb.filterByLabels(executors, task.TargetLabels)
	if len(filtered) == 0 {
		filtered = executors
	}

	// Try strategies in order
	for _, strategy := range lb.strategies {
		if strategy.CanHandle(task) {
			executor, err := strategy.Select(ctx, task, filtered)
			if err == nil && executor != nil {
				return executor, nil
			}
		}
	}

	// Default to least load strategy
	return (&LeastLoadStrategy{}).Select(ctx, task, filtered)
}

// getOnlineExecutors retrieves all online executors from etcd
func (lb *LoadBalancer) getOnlineExecutors(ctx context.Context) ([]*Executor, error) {
	// Query etcd for all executors
	resp, err := lb.etcd.Get(ctx, "/hive/executors/", clientv3.WithPrefix())
	if err != nil {
		return nil, err
	}

	executors := make([]*Executor, 0, len(resp.Kvs))
	for _, kv := range resp.Kvs {
		var executor Executor
		if err := json.Unmarshal(kv.Value, &executor); err != nil {
			continue
		}
		if executor.Status == ExecutorStatusOnline {
			executors = append(executors, &executor)
		}
	}

	return executors, nil
}

// filterByLabels filters executors by labels
func (lb *LoadBalancer) filterByLabels(executors []*Executor, targetLabelsJSON string) []*Executor {
	if targetLabelsJSON == "" {
		return executors
	}

	var targetLabels map[string]string
	if err := json.Unmarshal([]byte(targetLabelsJSON), &targetLabels); err != nil {
		return executors
	}

	filtered := make([]*Executor, 0)
	for _, e := range executors {
		if matchesLabels(e.Labels, targetLabels) {
			filtered = append(filtered, e)
		}
	}

	return filtered
}

// matchesLabels checks if executor labels match target labels
func matchesLabels(executorLabels, targetLabels map[string]string) bool {
	for k, v := range targetLabels {
		if executorLabels[k] != v {
			return false
		}
	}
	return true
}

// UpdateExecutorLoad updates the load of an executor
func (lb *LoadBalancer) UpdateExecutorLoad(ctx context.Context, executorID string, delta int) error {
	key := fmt.Sprintf("/hive/executors/%s", executorID)

	resp, err := lb.etcd.Get(ctx, key)
	if err != nil || len(resp.Kvs) == 0 {
		return err
	}

	var executor Executor
	if err := json.Unmarshal(resp.Kvs[0].Value, &executor); err != nil {
		return err
	}

	executor.CurrentLoad += delta
	if executor.CurrentLoad < 0 {
		executor.CurrentLoad = 0
	}

	data, _ := json.Marshal(executor)
	_, err = lb.etcd.Put(ctx, key, string(data))

	return err
}

// Errors
var (
	ErrNoExecutorAvailable = fmt.Errorf("no executor available")
)

// SelectStrategy is the interface for executor selection strategies
type SelectStrategy interface {
	Select(ctx context.Context, task *Task, executors []*Executor) (*Executor, error)
	CanHandle(task *Task) bool
}

// RoundRobinStrategy selects executors in round-robin order
type RoundRobinStrategy struct {
	counter uint64
	mu      sync.Mutex
}

// Select selects the next executor in round-robin fashion
func (s *RoundRobinStrategy) Select(ctx context.Context, task *Task, executors []*Executor) (*Executor, error) {
	if len(executors) == 0 {
		return nil, ErrNoExecutorAvailable
	}

	s.mu.Lock()
	index := int(s.counter % uint64(len(executors)))
	s.counter++
	s.mu.Unlock()

	return executors[index], nil
}

// CanHandle returns true for all tasks
func (s *RoundRobinStrategy) CanHandle(task *Task) bool {
	return true
}

// LeastLoadStrategy selects the executor with the lowest load
type LeastLoadStrategy struct{}

// Select selects the executor with the lowest current load
func (s *LeastLoadStrategy) Select(ctx context.Context, task *Task, executors []*Executor) (*Executor, error) {
	if len(executors) == 0 {
		return nil, ErrNoExecutorAvailable
	}

	// Find executor with lowest load
	var best *Executor
	minLoad := int(^uint(0) >> 1) // Max int

	for _, e := range executors {
		// Skip if at max load
		if e.CurrentLoad >= e.MaxLoad {
			continue
		}

		if e.CurrentLoad < minLoad {
			minLoad = e.CurrentLoad
			best = e
		}
	}

	if best == nil {
		return nil, ErrNoExecutorAvailable
	}

	return best, nil
}

// CanHandle returns true for all tasks
func (s *LeastLoadStrategy) CanHandle(task *Task) bool {
	return true
}
