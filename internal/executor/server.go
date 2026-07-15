package executor

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
	"github.com/hive-scheduler/hive-scheduler/internal/executor/executors"
	"go.etcd.io/etcd/client/v3"
	"go.uber.org/zap"
)

// ExecutorServer is the main executor server
type ExecutorServer struct {
	id        string
	hostname  string
	port      int
	pool      *WorkerPool
	registry  *executors.ExecutorRegistry
	etcd      *clientv3.Client
	redis     *redis.Client
	logger    *zap.Logger
	leaseID   clientv3.LeaseID
	startTime time.Time
	stopCh    chan struct{}
	wg        sync.WaitGroup
	mu        sync.RWMutex
}

// Stats returns executor statistics
type Stats struct {
	RunningTasks int           `json:"running_tasks"`
	Load         int           `json:"load"`
	Uptime       time.Duration `json:"uptime"`
}

// NewServer creates a new executor server
func NewServer(id, hostname string, port int, etcd *clientv3.Client, redis *redis.Client, log *zap.Logger) *ExecutorServer {
	registry := executors.NewExecutorRegistry()

	// Register default executors
	shellExec := executors.NewShellExecutor("/tmp")
	httpExec := executors.NewHTTPExecutor(30*time.Second, 3)
	registry.Register("shell", shellExec)
	registry.Register("http", httpExec)

	pool := NewWorkerPool(10, id, registry)

	return &ExecutorServer{
		id:        id,
		hostname:  hostname,
		port:      port,
		pool:      pool,
		registry:  registry,
		etcd:      etcd,
		redis:     redis,
		logger:    log,
		startTime: time.Now(),
		stopCh:    make(chan struct{}),
	}
}

// Start starts the executor server
func (s *ExecutorServer) Start(ctx context.Context) error {
	s.logger.Info("Starting executor server", zap.String("id", s.id))

	// Register with etcd
	if err := s.register(ctx); err != nil {
		s.logger.Error("Failed to register executor", zap.Error(err))
		return err
	}

	// Start worker pool
	s.pool.Start(ctx)

	// Start heartbeat
	s.wg.Add(1)
	go s.runHeartbeat(ctx)

	s.logger.Info("Executor server started", zap.String("id", s.id))
	return nil
}

// Stop stops the executor server
func (s *ExecutorServer) Stop() {
	s.logger.Info("Stopping executor server")
	close(s.stopCh)
	s.wg.Wait()
	s.pool.Close()
	s.logger.Info("Executor server stopped")
}

// Stats returns executor statistics
func (s *ExecutorServer) Stats() Stats {
	poolStats := s.pool.Stats()
	load := 0
	// pool.workers is populated by (*WorkerPool).Start; before Start (or if
	// Start never ran) the map is empty and we must skip the division.
	if len(s.pool.workers) > 0 {
		load = (poolStats.ActiveWorkers * 100) / len(s.pool.workers)
	}
	return Stats{
		RunningTasks: poolStats.ActiveWorkers,
		Load:         load,
		Uptime:       time.Since(s.startTime),
	}
}

// HealthHandler serves the executor's /health endpoint. It is intentionally
// separate from pkg/health.Handler (used for /healthz and /readyz); this one
// exposes operational stats (running tasks, load, uptime) useful for
// dashboards and lightweight monitoring that does not need Kubernetes-grade
// liveness semantics.
//
// `service` is the human-readable service name reported in the JSON body
// (usually cfg.App.Name). Pass "executor" or similar when not wiring the
// full config stack.
func (s *ExecutorServer) HealthHandler(service string) gin.HandlerFunc {
	return func(c *gin.Context) {
		stats := s.Stats()
		c.JSON(http.StatusOK, gin.H{
			"status":      "ok",
			"service":     service,
			"executor_id": s.id,
			"hostname":    s.hostname,
			"tasks":       stats.RunningTasks,
			"load":        stats.Load,
			"uptime":      stats.Uptime.String(),
		})
	}
}

// register registers this executor with etcd
func (s *ExecutorServer) register(ctx context.Context) error {
	// Create a lease for this executor (10s TTL)
	resp, err := s.etcd.Grant(ctx, 10)
	if err != nil {
		return fmt.Errorf("failed to create lease: %w", err)
	}
	s.leaseID = resp.ID

	// Register in etcd
	key := fmt.Sprintf("/hive/executors/%s", s.id)
	execInfo := map[string]interface{}{
		"id":     s.id,
		"name":   fmt.Sprintf("executor-%s", s.hostname),
		"host":   s.hostname,
		"port":   s.port,
		"status": "online",
		"labels": map[string]string{},
		"load":   0,
	}
	data, _ := json.Marshal(execInfo)

	_, err = s.etcd.Put(ctx, key, string(data), clientv3.WithLease(s.leaseID))
	if err != nil {
		return fmt.Errorf("failed to register executor: %w", err)
	}

	s.logger.Info("Executor registered", zap.String("key", key))
	return nil
}

// runHeartbeat sends periodic heartbeats
func (s *ExecutorServer) runHeartbeat(ctx context.Context) {
	defer s.wg.Done()

	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-s.stopCh:
			return
		case <-ticker.C:
			s.sendHeartbeat(ctx)
		}
	}
}

func (s *ExecutorServer) sendHeartbeat(ctx context.Context) {
	key := fmt.Sprintf("/hive/executors/%s", s.id)

	stats := s.Stats()
	update := map[string]interface{}{
		"id":             s.id,
		"name":           fmt.Sprintf("executor-%s", s.hostname),
		"host":           s.hostname,
		"port":           s.port,
		"status":         "online",
		"labels":         map[string]string{},
		"load":           stats.Load,
		"last_heartbeat": time.Now().Format(time.RFC3339),
	}
	data, _ := json.Marshal(update)

	_, err := s.etcd.Put(ctx, key, string(data), clientv3.WithLease(s.leaseID))
	if err != nil {
		s.logger.Warn("Failed to send heartbeat", zap.Error(err))
	}
}

// ---- HTTP Handlers ----

// SubmitTask handles task submission
func (s *ExecutorServer) SubmitTask(c *gin.Context) {
	var req struct {
		TaskID     int64  `json:"task_id"`
		InstanceID string `json:"instance_id"`
		ExecutorID string `json:"executor_id"`
		Config     string `json:"config"`
		Timeout    int    `json:"timeout"`
		TaskType   string `json:"task_type"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	task := &executors.TaskExecution{
		InstanceID: req.InstanceID,
		TaskType:   req.TaskType,
		Config:     req.Config,
		Timeout:    req.Timeout,
	}

	err := s.pool.Submit(task)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":     "task submitted",
		"instance_id": req.InstanceID,
	})
}

// GetTaskStatus gets the status of a task
func (s *ExecutorServer) GetTaskStatus(c *gin.Context) {
	instanceID := c.Param("instance_id")

	// Check running tasks
	s.pool.mu.RLock()
	for _, w := range s.pool.workers {
		if w.currentTask != nil && w.currentTask.InstanceID == instanceID {
			s.pool.mu.RUnlock()
			c.JSON(http.StatusOK, gin.H{
				"instance_id": instanceID,
				"status":      "RUNNING",
			})
			return
		}
	}
	s.pool.mu.RUnlock()

	c.JSON(http.StatusOK, gin.H{
		"instance_id": instanceID,
		"status":      "COMPLETED",
	})
}

// KillTask kills a running task
func (s *ExecutorServer) KillTask(c *gin.Context) {
	instanceID := c.Param("instance_id")

	s.pool.mu.RLock()
	for _, w := range s.pool.workers {
		if w.currentTask != nil && w.currentTask.InstanceID == instanceID {
			w.cancel()
			s.pool.mu.RUnlock()
			c.JSON(http.StatusOK, gin.H{"message": "task killed"})
			return
		}
	}
	s.pool.mu.RUnlock()

	c.JSON(http.StatusNotFound, gin.H{"error": "task not found"})
}

// RegisterExecutor registers a new executor
func (s *ExecutorServer) RegisterExecutor(c *gin.Context) {
	var req struct {
		Name   string            `json:"name"`
		Type   string            `json:"type"`
		Host   string            `json:"host"`
		Port   int               `json:"port"`
		Labels map[string]string `json:"labels"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Re-register with updated info
	ctx := c.Request.Context()
	if err := s.register(ctx); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "executor registered", "id": s.id})
}

// Heartbeat handles executor heartbeat
func (s *ExecutorServer) Heartbeat(c *gin.Context) {
	ctx := c.Request.Context()
	s.sendHeartbeat(ctx)
	c.JSON(http.StatusOK, gin.H{"message": "ok"})
}
