package scheduler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
	"github.com/jmoiron/sqlx"
	"go.etcd.io/etcd/client/v3"
	"go.uber.org/zap"

	"github.com/hive-scheduler/hive-scheduler/internal/scheduler/dag"
)

// Server is the main scheduler server
type Server struct {
	etcd         *clientv3.Client
	mysql        *sqlx.DB
	redis        *redis.Client
	election     *LeaderElection
	logger       *zap.Logger
	startTime    time.Time
	scanner      *TaskScanner
	dispatcher   *TaskDispatcher
	cronParser   *CronParser
	dagScheduler *dag.DAGScheduler
	stopCh       chan struct{}
	wg           sync.WaitGroup
	stopOnce     sync.Once
	mu           sync.RWMutex
}

// NewServer creates a new scheduler server
func NewServer(etcd *clientv3.Client, mysql *sqlx.DB, redis *redis.Client, election *LeaderElection, logger *zap.Logger) *Server {
	cronParser := NewCronParser()

	scanner := NewTaskScanner(etcd, mysql, redis, 100, logger)
	dispatcher := NewTaskDispatcher(redis, etcd, mysql, logger)

	server := &Server{
		etcd:         etcd,
		mysql:        mysql,
		redis:        redis,
		election:     election,
		logger:       logger,
		startTime:    time.Now(),
		scanner:      scanner,
		dispatcher:   dispatcher,
		cronParser:   cronParser,
		dagScheduler: dag.NewDAGScheduler(),
		stopCh:       make(chan struct{}),
	}

	return server
}

// Start starts the scheduler server
func (s *Server) Start(ctx context.Context) error {
	s.logger.Info("Starting scheduler server")

	// Start task scanning loop (only on leader)
	s.wg.Add(1)
	go s.runScanner(ctx)

	// Start leader election watcher
	s.wg.Add(1)
	go s.runLeaderWatch(ctx)

	return nil
}

// Stop stops the scheduler server. Safe to call multiple times; the
// second and subsequent calls are no-ops.
func (s *Server) Stop() {
	s.stopOnce.Do(func() {
		s.logger.Info("Stopping scheduler server")
		close(s.stopCh)
		s.wg.Wait()
		s.logger.Info("Scheduler server stopped")
	})
}

// Uptime returns the server uptime
func (s *Server) Uptime() time.Duration {
	return time.Since(s.startTime)
}

// runScanner runs the task scanner loop
func (s *Server) runScanner(ctx context.Context) {
	defer s.wg.Done()

	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	s.logger.Info("Task scanner started")

	for {
		select {
		case <-ctx.Done():
			s.logger.Info("Task scanner stopped due to context cancellation")
			return
		case <-s.stopCh:
			s.logger.Info("Task scanner stopped")
			return
		case <-ticker.C:
			if !s.election.IsLeader() {
				continue
			}

			// Refresh queue length gauge (so /metrics reflects current backlog)
			if q := NewTaskQueue(s.redis, s.logger); q != nil {
				if _, err := q.Size(ctx); err != nil {
					s.logger.Warn("failed to refresh queue size", zap.Error(err))
				}
			}

			tasks, err := s.scanner.Scan(ctx)
			if err != nil {
				s.logger.Error("Failed to scan tasks", zap.Error(err))
				continue
			}

			for _, task := range tasks {
				// Dispatch task
				if err := s.dispatcher.Dispatch(ctx, task); err != nil {
					s.logger.Error("Failed to dispatch task",
						zap.Int64("task_id", task.ID),
						zap.Error(err))
					continue
				}

				// Update next run time
				if err := s.scanner.UpdateTaskNextRunTime(ctx, task, s.cronParser); err != nil {
					s.logger.Error("Failed to update next run time",
						zap.Int64("task_id", task.ID),
						zap.Error(err))
				}
			}
		}
	}
}

// runLeaderWatch watches for leadership changes
func (s *Server) runLeaderWatch(ctx context.Context) {
	defer s.wg.Done()

	s.logger.Info("Leader watcher started")

	for {
		select {
		case <-ctx.Done():
			s.logger.Info("Leader watcher stopped")
			return
		case <-s.stopCh:
			return
		default:
			if s.election.IsLeader() {
				s.logger.Info("I am the leader, taking over scheduling")
			}
			time.Sleep(5 * time.Second)
		}
	}
}

// ---- HTTP Handlers ----

// ListTasks lists all tasks
func (s *Server) ListTasks(c *gin.Context) {
	var tasks []*Task
	query := `SELECT * FROM hive_task ORDER BY id DESC LIMIT 100`

	if err := s.mysql.SelectContext(c.Request.Context(), &tasks, query); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data":  tasks,
		"total": len(tasks),
	})
}

// CreateTask creates a new task
func (s *Server) CreateTask(c *gin.Context) {
	var req struct {
		NamespaceID    int64  `json:"namespace_id"`
		Name           string `json:"name" binding:"required"`
		TaskType       string `json:"task_type" binding:"required"`
		CronExpression string `json:"cron_expression"`
		Config         string `json:"config"`
		Timeout        int    `json:"timeout"`
		Priority       int    `json:"priority"`
		Description    string `json:"description"`
		ScheduleType   string `json:"schedule_type"`
		RetryPolicy    string `json:"retry_policy"`
	}

	if req.NamespaceID == 0 {
		req.NamespaceID = 1
	}
	createdBy := c.GetString("username")
	if createdBy == "" {
		createdBy = "perf-test"
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Parse cron expression to get next run time
	nextRun := time.Now()
	if req.CronExpression != "" {
		cron, err := s.cronParser.Parse(req.CronExpression)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("invalid cron expression: %v", err)})
			return
		}
		nextRun = cron.Next(time.Now())
	}

	task := &Task{
		NamespaceID:    req.NamespaceID,
		Name:           req.Name,
		TaskType:       req.TaskType,
		CronExpression: req.CronExpression,
		Config:         req.Config,
		Timeout:        req.Timeout,
		Priority:       req.Priority,
		Description:    req.Description,
		ScheduleType:   req.ScheduleType,
		RetryPolicy:    req.RetryPolicy,
		NextRunTime:    nextRun,
		Status:         TaskStatusNormal,
		Enabled:        true,
		CreatedBy:      createdBy,
		CreatedAt:      time.Now(),
		UpdatedAt:      time.Now(),
	}

	query := `
		INSERT INTO hive_task (namespace_id, name, task_type, cron_expression, config, timeout, priority,
		                       description, schedule_type, retry_policy, next_run_time, status, enabled, created_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`

	result, err := s.mysql.ExecContext(c.Request.Context(), query,
		task.NamespaceID, task.Name, task.TaskType, task.CronExpression, task.Config, task.Timeout, task.Priority,
		task.Description, task.ScheduleType, task.RetryPolicy, task.NextRunTime, task.Status, task.Enabled,
		task.CreatedBy, task.CreatedAt, task.UpdatedAt)

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	id, _ := result.LastInsertId()
	task.ID = id

	c.JSON(http.StatusCreated, task)
}

// GetTask gets a task by ID
func (s *Server) GetTask(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid task ID"})
		return
	}

	var task Task
	query := `SELECT * FROM hive_task WHERE id = ?`
	if err := s.mysql.GetContext(c.Request.Context(), &task, query, id); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "task not found"})
		return
	}

	c.JSON(http.StatusOK, task)
}

// UpdateTask updates a task
func (s *Server) UpdateTask(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid task ID"})
		return
	}

	var req struct {
		Name           string `json:"name"`
		CronExpression string `json:"cron_expression"`
		Config         string `json:"config"`
		Timeout        int    `json:"timeout"`
		Priority       int    `json:"priority"`
		Description    string `json:"description"`
		Enabled        *bool  `json:"enabled"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Get existing task
	var task Task
	query := `SELECT * FROM hive_task WHERE id = ?`
	if err := s.mysql.GetContext(c.Request.Context(), &task, query, id); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "task not found"})
		return
	}

	// Update fields
	if req.Name != "" {
		task.Name = req.Name
	}
	if req.CronExpression != "" {
		task.CronExpression = req.CronExpression
		if cron, err := s.cronParser.Parse(req.CronExpression); err == nil {
			task.NextRunTime = cron.Next(time.Now())
		}
	}
	if req.Config != "" {
		task.Config = req.Config
	}
	if req.Timeout > 0 {
		task.Timeout = req.Timeout
	}
	if req.Priority >= 0 && req.Priority <= 3 {
		task.Priority = req.Priority
	}
	if req.Description != "" {
		task.Description = req.Description
	}
	if req.Enabled != nil {
		task.Enabled = *req.Enabled
	}

	task.UpdatedAt = time.Now()
	task.Version++

	updateQuery := `
		UPDATE hive_task SET name=?, cron_expression=?, config=?, timeout=?, priority=?,
		                     description=?, enabled=?, updated_at=?, version=? WHERE id=?
	`
	_, err = s.mysql.ExecContext(c.Request.Context(), updateQuery,
		task.Name, task.CronExpression, task.Config, task.Timeout, task.Priority,
		task.Description, task.Enabled, task.UpdatedAt, task.Version, id)

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, task)
}

// DeleteTask deletes a task
func (s *Server) DeleteTask(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid task ID"})
		return
	}

	query := `DELETE FROM hive_task WHERE id = ?`
	_, err = s.mysql.ExecContext(c.Request.Context(), query, id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "task deleted"})
}

// ExecuteTask manually triggers a task
func (s *Server) ExecuteTask(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid task ID"})
		return
	}

	var task Task
	query := `SELECT * FROM hive_task WHERE id = ?`
	if err := s.mysql.GetContext(c.Request.Context(), &task, query, id); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "task not found"})
		return
	}

	// Dispatch immediately
	if err := s.dispatcher.Dispatch(c.Request.Context(), &task); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "task triggered", "task_id": id})
}

// ListExecutions lists execution records
func (s *Server) ListExecutions(c *gin.Context) {
	taskID := c.Query("task_id")
	status := c.Query("status")
	limit := c.DefaultQuery("limit", "50")

	query := `SELECT * FROM hive_task_instance WHERE 1=1`
	args := []interface{}{}

	if taskID != "" {
		query += ` AND task_id = ?`
		args = append(args, taskID)
	}
	if status != "" {
		query += ` AND status = ?`
		args = append(args, status)
	}

	query += ` ORDER BY created_at DESC LIMIT ?`
	args = append(args, limit)

	var instances []*TaskInstance
	if err := s.mysql.SelectContext(c.Request.Context(), &instances, query, args...); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data":  instances,
		"total": len(instances),
	})
}

// GetExecution gets an execution record
func (s *Server) GetExecution(c *gin.Context) {
	id := c.Param("id")

	var instance TaskInstance
	query := `SELECT * FROM hive_task_instance WHERE instance_id = ?`
	if err := s.mysql.GetContext(c.Request.Context(), &instance, query, id); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "execution not found"})
		return
	}

	c.JSON(http.StatusOK, instance)
}

// ListExecutors lists all executors
func (s *Server) ListExecutors(c *gin.Context) {
	ctx := c.Request.Context()

	// Get executors from etcd
	resp, err := s.etcd.Get(ctx, "/hive/executors/", clientv3.WithPrefix())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	type executorInfo struct {
		ID     string            `json:"id"`
		Name   string            `json:"name"`
		Host   string            `json:"host"`
		Port   int               `json:"port"`
		Labels map[string]string `json:"labels"`
		Load   int               `json:"load"`
	}

	executors := make([]*executorInfo, 0, len(resp.Kvs))
	for _, kv := range resp.Kvs {
		var exec executorInfo
		if err := json.Unmarshal(kv.Value, &exec); err != nil {
			continue
		}
		executors = append(executors, &exec)
	}

	c.JSON(http.StatusOK, gin.H{
		"data":  executors,
		"total": len(executors),
	})
}

// ---- DAG Handlers ----

// dagRecord is the database representation of a DAG
type dagRecord struct {
	ID          int64     `db:"id"`
	Name        string    `db:"name"`
	Description string    `db:"description"`
	Nodes       string    `db:"nodes"`
	Status      string    `db:"status"`
	CreatedAt   time.Time `db:"created_at"`
	UpdatedAt   time.Time `db:"updated_at"`
}

// ListDAGs lists all DAG workflows
func (s *Server) ListDAGs(c *gin.Context) {
	var dags []dagRecord
	query := `SELECT * FROM hive_dag ORDER BY id DESC LIMIT 100`

	if err := s.mysql.SelectContext(c.Request.Context(), &dags, query); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	result := make([]gin.H, 0, len(dags))
	for _, d := range dags {
		var nodes []*dag.DAGNode
		json.Unmarshal([]byte(d.Nodes), &nodes)
		result = append(result, gin.H{
			"id":          d.ID,
			"name":        d.Name,
			"description": d.Description,
			"node_count":  len(nodes),
			"status":      d.Status,
			"created_at":  d.CreatedAt,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"data":  result,
		"total": len(result),
	})
}

// CreateDAG creates a new DAG workflow
func (s *Server) CreateDAG(c *gin.Context) {
	var req struct {
		Name        string         `json:"name" binding:"required"`
		Description string         `json:"description"`
		Nodes       []*dag.DAGNode `json:"nodes" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	nodesJSON, _ := json.Marshal(req.Nodes)

	dagRec := &dagRecord{
		Name:        req.Name,
		Description: req.Description,
		Nodes:       string(nodesJSON),
		Status:      "NORMAL",
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	query := `
		INSERT INTO hive_dag (name, description, nodes, status, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`

	result, err := s.mysql.ExecContext(c.Request.Context(), query,
		dagRec.Name, dagRec.Description, dagRec.Nodes, dagRec.Status, dagRec.CreatedAt, dagRec.UpdatedAt)

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	id, _ := result.LastInsertId()

	c.JSON(http.StatusCreated, gin.H{
		"id":          id,
		"name":        dagRec.Name,
		"description": dagRec.Description,
		"node_count":  len(req.Nodes),
		"status":      dagRec.Status,
		"created_at":  dagRec.CreatedAt,
	})
}

// GetDAG gets a DAG by ID
func (s *Server) GetDAG(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid DAG ID"})
		return
	}

	var dagRec dagRecord
	query := `SELECT * FROM hive_dag WHERE id = ?`
	if err := s.mysql.GetContext(c.Request.Context(), &dagRec, query, id); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "DAG not found"})
		return
	}

	var nodes []*dag.DAGNode
	json.Unmarshal([]byte(dagRec.Nodes), &nodes)

	c.JSON(http.StatusOK, gin.H{
		"id":          dagRec.ID,
		"name":        dagRec.Name,
		"description": dagRec.Description,
		"nodes":       nodes,
		"status":      dagRec.Status,
		"created_at":  dagRec.CreatedAt,
	})
}

// ExecuteDAG executes a DAG workflow
func (s *Server) ExecuteDAG(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid DAG ID"})
		return
	}

	var dagRec dagRecord
	query := `SELECT * FROM hive_dag WHERE id = ?`
	if err := s.mysql.GetContext(c.Request.Context(), &dagRec, query, id); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "DAG not found"})
		return
	}

	var nodes []*dag.DAGNode
	if err := json.Unmarshal([]byte(dagRec.Nodes), &nodes); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid DAG nodes"})
		return
	}

	workflow := &dag.DAGWorkflow{
		ID:    fmt.Sprintf("%d", id),
		Name:  dagRec.Name,
		Nodes: nodes,
	}

	instance := &dag.DAGInstance{
		ID:            fmt.Sprintf("dag-%d-%d", id, time.Now().UnixNano()),
		WorkflowID:    fmt.Sprintf("%d", id),
		Status:        dag.DAGStatusPending,
		NodeInstances: make(map[string]*dag.NodeInstance),
		StartTime:     time.Now(),
	}

	if err := s.dagScheduler.Schedule(c.Request.Context(), workflow, instance); err != nil {
		instance.Status = dag.DAGStatusFailed
		instance.EndTime = time.Now()
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, instance)
}
