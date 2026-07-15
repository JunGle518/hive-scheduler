package admin

import (
	"encoding/json"
	"math/rand"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
)

// TaskHandler handles task-related HTTP requests
type TaskHandler struct {
	db *sqlx.DB
}

// NewTaskHandler creates a new TaskHandler
func NewTaskHandler(db *sqlx.DB) *TaskHandler {
	return &TaskHandler{db: db}
}

// Task represents a scheduled task
type Task struct {
	ID             int64      `json:"id" db:"id"`
	NamespaceID    int64      `json:"namespace_id" db:"namespace_id"`
	Name           string     `json:"name" db:"name"`
	Description    string     `json:"description" db:"description"`
	TaskType       string     `json:"task_type" db:"task_type"`
	CronExpression string     `json:"cron_expression" db:"cron_expression"`
	ScheduleType   string     `json:"schedule_type" db:"schedule_type"`
	Config         string     `json:"config" db:"config"`
	TargetLabels   string     `json:"target_labels" db:"target_labels"`
	RetryPolicy    string     `json:"retry_policy" db:"retry_policy"`
	Timeout        int        `json:"timeout" db:"timeout"`
	MaxInstances   int        `json:"max_instances" db:"max_instances"`
	Priority       int        `json:"priority" db:"priority"`
	Enabled        bool       `json:"enabled" db:"enabled"`
	Status         string     `json:"status" db:"status"`
	NextRunTime    *time.Time `json:"next_run_time" db:"next_run_time"`
	LastRunTime    *time.Time `json:"last_run_time" db:"last_run_time"`
	CreatedBy      string     `json:"created_by" db:"created_by"`
	CreatedAt      time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at" db:"updated_at"`
	Version        int        `json:"version" db:"version"`
}

// CreateTask handles POST /api/v1/tasks
func (h *TaskHandler) CreateTask(c *gin.Context) {
	// Bug fix 2026-07-15: JSON-string fields (schedule_type, config, target_labels,
	// retry_policy) were binding:"required" but the DB columns are JSON type which
	// refuse NULL. Drop the required tag and default missing/empty values to "{}"
	// so a minimal POST body (name + task_type + namespace_id) succeeds.
	var req struct {
		NamespaceID    int64  `json:"namespace_id" binding:"required"`
		Name           string `json:"name" binding:"required"`
		Description    string `json:"description"`
		TaskType       string `json:"task_type" binding:"required"`
		CronExpression string `json:"cron_expression"`
		ScheduleType   string `json:"schedule_type"`
		Config         string `json:"config"`
		TargetLabels   string `json:"target_labels"`
		RetryPolicy    string `json:"retry_policy"`
		Timeout        int    `json:"timeout"`
		MaxInstances   int    `json:"max_instances"`
		Priority       int    `json:"priority"`
		Enabled        bool   `json:"enabled"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Default empty JSON-string fields to "{}" so the DB JSON columns accept them.
	if req.ScheduleType == "" {
		req.ScheduleType = "manual"
	}
	if req.Config == "" {
		req.Config = "{}"
	}
	if req.TargetLabels == "" {
		req.TargetLabels = "{}"
	}
	if req.RetryPolicy == "" {
		req.RetryPolicy = "{}"
	}

	createdBy := c.GetString("username")
	if createdBy == "" {
		createdBy = "system"
	}

	query := `
		INSERT INTO hive_task (namespace_id, name, description, task_type, cron_expression,
			schedule_type, config, target_labels, retry_policy, timeout, max_instances,
			priority, enabled, status, created_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'NORMAL', ?)
	`

	result, err := h.db.Exec(query, req.NamespaceID, req.Name, req.Description, req.TaskType,
		req.CronExpression, req.ScheduleType, req.Config, req.TargetLabels, req.RetryPolicy,
		req.Timeout, req.MaxInstances, req.Priority, req.Enabled, createdBy)

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	id, _ := result.LastInsertId()
	task, _ := h.getTaskByID(id)

	c.JSON(http.StatusCreated, task)
}

// GetTask handles GET /api/v1/tasks/:id
func (h *TaskHandler) GetTask(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid task id"})
		return
	}

	task, err := h.getTaskByID(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "task not found"})
		return
	}

	c.JSON(http.StatusOK, task)
}

// UpdateTask handles PUT /api/v1/tasks/:id
func (h *TaskHandler) UpdateTask(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid task id"})
		return
	}

	var req struct {
		Name           string `json:"name"`
		Description    string `json:"description"`
		TaskType       string `json:"task_type"`
		CronExpression string `json:"cron_expression"`
		ScheduleType   string `json:"schedule_type"`
		Config         string `json:"config"`
		TargetLabels   string `json:"target_labels"`
		RetryPolicy    string `json:"retry_policy"`
		Timeout        int    `json:"timeout"`
		MaxInstances   int    `json:"max_instances"`
		Priority       int    `json:"priority"`
		Enabled        *bool  `json:"enabled"`
		Status         string `json:"status"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Build dynamic update query
	query := "UPDATE hive_task SET updated_at = NOW()"
	args := []interface{}{}

	if req.Name != "" {
		query += ", name = ?"
		args = append(args, req.Name)
	}
	if req.Description != "" {
		query += ", description = ?"
		args = append(args, req.Description)
	}
	if req.TaskType != "" {
		query += ", task_type = ?"
		args = append(args, req.TaskType)
	}
	if req.CronExpression != "" {
		query += ", cron_expression = ?"
		args = append(args, req.CronExpression)
	}
	if req.ScheduleType != "" {
		query += ", schedule_type = ?"
		args = append(args, req.ScheduleType)
	}
	if req.Config != "" {
		query += ", config = ?"
		args = append(args, req.Config)
	}
	if req.TargetLabels != "" {
		query += ", target_labels = ?"
		args = append(args, req.TargetLabels)
	}
	if req.RetryPolicy != "" {
		query += ", retry_policy = ?"
		args = append(args, req.RetryPolicy)
	}
	if req.Timeout > 0 {
		query += ", timeout = ?"
		args = append(args, req.Timeout)
	}
	if req.MaxInstances > 0 {
		query += ", max_instances = ?"
		args = append(args, req.MaxInstances)
	}
	if req.Priority > 0 {
		query += ", priority = ?"
		args = append(args, req.Priority)
	}
	if req.Enabled != nil {
		query += ", enabled = ?"
		args = append(args, *req.Enabled)
	}
	if req.Status != "" {
		query += ", status = ?"
		args = append(args, req.Status)
	}

	query += " WHERE id = ?"
	args = append(args, id)

	_, err = h.db.Exec(query, args...)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	task, _ := h.getTaskByID(id)
	c.JSON(http.StatusOK, task)
}

// DeleteTask handles DELETE /api/v1/tasks/:id
func (h *TaskHandler) DeleteTask(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid task id"})
		return
	}

	_, err = h.db.Exec("DELETE FROM hive_task WHERE id = ?", id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "task deleted"})
}

// ListTasks handles GET /api/v1/tasks
func (h *TaskHandler) ListTasks(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	namespaceID := c.Query("namespace_id")
	enabled := c.Query("enabled")
	status := c.Query("status")
	taskType := c.Query("task_type")

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize

	// Bug fix 2026-07-15: replaced SELECT * with explicit column list + COALESCE
	// to handle rows with NULL JSON-string fields. Previously a NULL target_labels
	// would cause "sql: Scan error ... converting NULL to string is unsupported"
	// and the whole GET /api/v1/tasks would return 500.
	query := "SELECT id, namespace_id, name, description, task_type, cron_expression, schedule_type, COALESCE(config,'{}') AS config, COALESCE(target_labels,'{}') AS target_labels, COALESCE(retry_policy,'{}') AS retry_policy, timeout, max_instances, priority, enabled, status, next_run_time, last_run_time, COALESCE(created_by,'system') AS created_by, created_at, updated_at, version FROM hive_task WHERE 1=1"
	countQuery := "SELECT COUNT(*) FROM hive_task WHERE 1=1"
	args := []interface{}{}

	if namespaceID != "" {
		query += " AND namespace_id = ?"
		countQuery += " AND namespace_id = ?"
		args = append(args, namespaceID)
	}
	if enabled != "" {
		query += " AND enabled = ?"
		countQuery += " AND enabled = ?"
		args = append(args, enabled)
	}
	if status != "" {
		query += " AND status = ?"
		countQuery += " AND status = ?"
		args = append(args, status)
	}
	if taskType != "" {
		query += " AND task_type = ?"
		countQuery += " AND task_type = ?"
		args = append(args, taskType)
	}

	// Get total count
	var total int
	h.db.Get(&total, countQuery, args...)

	// Get paginated results
	query += " ORDER BY priority DESC, id DESC LIMIT ? OFFSET ?"
	args = append(args, pageSize, offset)

	var tasks []Task
	err := h.db.Select(&tasks, query, args...)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data":      tasks,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

// ExecuteTask handles POST /api/v1/tasks/:id/execute
func (h *TaskHandler) ExecuteTask(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid task id"})
		return
	}

	task, err := h.getTaskByID(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "task not found"})
		return
	}

	// Generate instance ID
	instanceID := generateInstanceID()

	// Create execution instance
	execQuery := `
		INSERT INTO hive_task_instance (task_id, status, trigger_type, trigger_time, instance_id)
		VALUES (?, 'PENDING', 'manual', NOW(), ?)
	`
	result, err := h.db.Exec(execQuery, task.ID, instanceID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	execID, _ := result.LastInsertId()

	c.JSON(http.StatusAccepted, gin.H{
		"instance_id":  instanceID,
		"execution_id": execID,
		"status":       "PENDING",
		"message":      "Task execution queued",
	})
}

// PauseTask handles POST /api/v1/tasks/:id/pause
func (h *TaskHandler) PauseTask(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid task id"})
		return
	}

	task, err := h.getTaskByID(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "task not found"})
		return
	}

	_, err = h.db.Exec("UPDATE hive_task SET enabled = false, status = 'PAUSED' WHERE id = ?", id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"id":      task.ID,
		"status":  "PAUSED",
		"enabled": false,
		"message": "Task paused",
	})
}

// ResumeTask handles POST /api/v1/tasks/:id/resume
func (h *TaskHandler) ResumeTask(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid task id"})
		return
	}

	task, err := h.getTaskByID(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "task not found"})
		return
	}

	_, err = h.db.Exec("UPDATE hive_task SET enabled = true, status = 'NORMAL' WHERE id = ?", id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"id":      task.ID,
		"status":  "NORMAL",
		"enabled": true,
		"message": "Task resumed",
	})
}

// getTaskByID retrieves a task by its ID
func (h *TaskHandler) getTaskByID(id int64) (*Task, error) {
	// Bug fix 2026-07-15: explicit columns + COALESCE so NULL JSON fields
	// don't break the scan (see ListTasks).
	var task Task
	err := h.db.Get(&task, "SELECT id, namespace_id, name, description, task_type, cron_expression, schedule_type, COALESCE(config,'{}') AS config, COALESCE(target_labels,'{}') AS target_labels, COALESCE(retry_policy,'{}') AS retry_policy, timeout, max_instances, priority, enabled, status, next_run_time, last_run_time, COALESCE(created_by,'system') AS created_by, created_at, updated_at, version FROM hive_task WHERE id = ?", id)
	if err != nil {
		return nil, err
	}
	return &task, nil
}

// ExecutorHandler handles executor-related HTTP requests
type ExecutorHandler struct {
	db *sqlx.DB
}

// NewExecutorHandler creates a new ExecutorHandler
func NewExecutorHandler(db *sqlx.DB) *ExecutorHandler {
	return &ExecutorHandler{db: db}
}

// Executor represents an executor node
type Executor struct {
	ID            string    `json:"id" db:"id"`
	Name          string    `json:"name" db:"name"`
	ExecutorType  string    `json:"executor_type" db:"executor_type"`
	Labels        string    `json:"labels" db:"labels"`
	Host          string    `json:"host" db:"host"`
	Port          int       `json:"port" db:"port"`
	Status        string    `json:"status" db:"status"`
	CurrentLoad   int       `json:"current_load" db:"current_load"`
	MaxLoad       int       `json:"max_load" db:"max_load"`
	RegisteredAt  time.Time `json:"registered_at" db:"registered_at"`
	LastHeartbeat time.Time `json:"last_heartbeat" db:"last_heartbeat"`
}

// ListExecutors handles GET /api/v1/executors
func (h *ExecutorHandler) ListExecutors(c *gin.Context) {
	var executors []Executor
	err := h.db.Select(&executors, "SELECT * FROM hive_executor ORDER BY registered_at DESC")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": executors})
}

// GetExecutor handles GET /api/v1/executors/:id
func (h *ExecutorHandler) GetExecutor(c *gin.Context) {
	id := c.Param("id")

	var executor Executor
	err := h.db.Get(&executor, "SELECT * FROM hive_executor WHERE id = ?", id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "executor not found"})
		return
	}

	c.JSON(http.StatusOK, executor)
}

// OfflineExecutor handles POST /api/v1/executors/:id/offline
func (h *ExecutorHandler) OfflineExecutor(c *gin.Context) {
	id := c.Param("id")

	_, err := h.db.Exec("UPDATE hive_executor SET status = 'offline' WHERE id = ?", id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "executor set to offline"})
}

// OnlineExecutor handles POST /api/v1/executors/:id/online
func (h *ExecutorHandler) OnlineExecutor(c *gin.Context) {
	id := c.Param("id")

	_, err := h.db.Exec("UPDATE hive_executor SET status = 'online' WHERE id = ?", id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "executor set to online"})
}

// ExecutionHandler handles execution-related HTTP requests
type ExecutionHandler struct {
	db *sqlx.DB
}

// NewExecutionHandler creates a new ExecutionHandler
func NewExecutionHandler(db *sqlx.DB) *ExecutionHandler {
	return &ExecutionHandler{db: db}
}

// TaskInstance represents a task execution instance
type TaskInstance struct {
	ID            int64     `json:"id" db:"id"`
	TaskID        int64     `json:"task_id" db:"task_id"`
	ExecutorID    string    `json:"executor_id" db:"executor_id"`
	Status        string    `json:"status" db:"status"`
	TriggerType   string    `json:"trigger_type" db:"trigger_type"`
	TriggerTime   time.Time `json:"trigger_time" db:"trigger_time"`
	StartTime     time.Time `json:"start_time" db:"start_time"`
	EndTime       time.Time `json:"end_time" db:"end_time"`
	ExecutionTime int64     `json:"execution_time" db:"execution_time"`
	Result        string    `json:"result" db:"result"`
	Output        string    `json:"output" db:"output"`
	ErrorMsg      string    `json:"error_msg" db:"error_msg"`
	RetryCount    int       `json:"retry_count" db:"retry_count"`
	InstanceID    string    `json:"instance_id" db:"instance_id"`
	CreatedAt     time.Time `json:"created_at" db:"created_at"`
}

// ListExecutions handles GET /api/v1/executions
func (h *ExecutionHandler) ListExecutions(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	taskID := c.Query("task_id")
	status := c.Query("status")

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize

	query := `SELECT id, task_id, COALESCE(executor_id,'') as executor_id, status, trigger_type, trigger_time, CAST(IFNULL(start_time,'1970-01-01 00:00:00') AS DATETIME) as start_time, CAST(IFNULL(end_time,'1970-01-01 00:00:00') AS DATETIME) as end_time, COALESCE(execution_time,0) as execution_time, COALESCE(result,'') as result, COALESCE(output,'') as output, COALESCE(error_msg,'') as error_msg, retry_count, instance_id, created_at FROM hive_task_instance WHERE 1=1`
	countQuery := "SELECT COUNT(*) FROM hive_task_instance WHERE 1=1"
	args := []interface{}{}

	if taskID != "" {
		query += " AND task_id = ?"
		countQuery += " AND task_id = ?"
		args = append(args, taskID)
	}
	if status != "" {
		query += " AND status = ?"
		countQuery += " AND status = ?"
		args = append(args, status)
	}

	var total int
	h.db.Get(&total, countQuery, args...)

	query += " ORDER BY created_at DESC LIMIT ? OFFSET ?"
	args = append(args, pageSize, offset)

	var instances []TaskInstance
	err := h.db.Select(&instances, query, args...)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data":      instances,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

// GetExecution handles GET /api/v1/executions/:id
func (h *ExecutionHandler) GetExecution(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid execution id"})
		return
	}

	var instance TaskInstance
	err = h.db.Get(&instance, `SELECT id, task_id, COALESCE(executor_id,'') as executor_id, status, trigger_type, trigger_time, CAST(IFNULL(start_time,'1970-01-01 00:00:00') AS DATETIME) as start_time, CAST(IFNULL(end_time,'1970-01-01 00:00:00') AS DATETIME) as end_time, COALESCE(execution_time,0) as execution_time, COALESCE(result,'') as result, COALESCE(output,'') as output, COALESCE(error_msg,'') as error_msg, retry_count, instance_id, created_at FROM hive_task_instance WHERE id = ?`, id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "execution not found"})
		return
	}

	c.JSON(http.StatusOK, instance)
}

// KillExecution handles POST /api/v1/executions/:id/kill
func (h *ExecutionHandler) KillExecution(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid execution id"})
		return
	}

	_, err = h.db.Exec("UPDATE hive_task_instance SET status = 'KILLED' WHERE id = ? AND status IN ('PENDING', 'RUNNING')", id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "execution kill requested"})
}

// GetExecutionLogs handles GET /api/v1/executions/:id/logs
func (h *ExecutionHandler) GetExecutionLogs(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid execution id"})
		return
	}

	var instance TaskInstance
	err = h.db.Get(&instance, "SELECT output, error_msg FROM hive_task_instance WHERE id = ?", id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "execution not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"stdout": instance.Output,
		"stderr": instance.ErrorMsg,
	})
}

// MetricsHandler handles metrics-related HTTP requests
type MetricsHandler struct {
	db *sqlx.DB
}

// NewMetricsHandler creates a new MetricsHandler
func NewMetricsHandler(db *sqlx.DB) *MetricsHandler {
	return &MetricsHandler{db: db}
}

// TaskMetrics holds task execution metrics
type TaskMetrics struct {
	TaskID       string `json:"task_id"`
	TotalCount   int    `json:"total_count"`
	SuccessCount int    `json:"success_count"`
	FailCount    int    `json:"fail_count"`
	AvgDuration  int64  `json:"avg_duration_ms"`
}

// GetMetrics handles GET /api/v1/metrics
func (h *MetricsHandler) GetMetrics(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"timestamp": time.Now(),
		"status":    "ok",
	})
}

// GetTaskMetrics handles GET /api/v1/metrics/task/:id
func (h *MetricsHandler) GetTaskMetrics(c *gin.Context) {
	taskID := c.Param("id")

	var metrics TaskMetrics
	metrics.TaskID = taskID

	query := `
		SELECT 
			COUNT(*) as total_count,
			SUM(CASE WHEN status = 'SUCCESS' THEN 1 ELSE 0 END) as success_count,
			SUM(CASE WHEN status = 'FAILED' THEN 1 ELSE 0 END) as fail_count,
			AVG(execution_time) as avg_duration_ms
		FROM hive_task_instance
		WHERE task_id = ?
	`
	h.db.Get(&metrics, query, taskID)

	c.JSON(http.StatusOK, metrics)
}

// GetExecutorMetrics handles GET /api/v1/metrics/executor/:id
func (h *MetricsHandler) GetExecutorMetrics(c *gin.Context) {
	executorID := c.Param("id")

	var metrics struct {
		ExecutorID  string `json:"executor_id"`
		CurrentLoad int    `json:"current_load"`
		MaxLoad     int    `json:"max_load"`
		Status      string `json:"status"`
	}

	metrics.ExecutorID = executorID

	err := h.db.Get(&metrics, "SELECT current_load, max_load, status FROM hive_executor WHERE id = ?", executorID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "executor not found"})
		return
	}

	c.JSON(http.StatusOK, metrics)
}

func generateInstanceID() string {
	return "inst-" + time.Now().Format("20060102150405") + "-" + randomString(8)
}

func randomString(n int) string {
	const letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, n)
	src := rand.NewSource(time.Now().UnixNano())
	for i := range b {
		b[i] = letters[int(src.Int63())%len(letters)]
	}
	return string(b)
}

// Config represents task configuration
type Config struct {
	Type string `json:"type"`
	Data string `json:"data"`
}

func parseConfig(configStr string) (*Config, error) {
	var cfg Config
	if err := json.Unmarshal([]byte(configStr), &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}
