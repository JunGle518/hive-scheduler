package scheduler

import (
	"encoding/json"
	"fmt"
	"time"
)

// Task represents a scheduled task definition
type Task struct {
	ID             int64     `json:"id" db:"id"`
	NamespaceID    int64     `json:"namespace_id" db:"namespace_id"`
	Name           string    `json:"name" db:"name"`
	Description    string    `json:"description" db:"description"`
	TaskType       string    `json:"task_type" db:"task_type"`
	CronExpression string    `json:"cron_expression" db:"cron_expression"`
	Config         string    `json:"config" db:"config"`
	Timeout        int       `json:"timeout" db:"timeout"`
	Priority       int       `json:"priority" db:"priority"`
	NextRunTime    time.Time `json:"next_run_time" db:"next_run_time"`
	LastRunTime    time.Time `json:"last_run_time" db:"last_run_time"`
	RetryPolicy    string    `json:"retry_policy" db:"retry_policy"`
	ScheduleType   string    `json:"schedule_type" db:"schedule_type"`
	TargetLabels   string    `json:"target_labels" db:"target_labels"`
	MaxInstances   int       `json:"max_instances" db:"max_instances"`
	Enabled        bool      `json:"enabled" db:"enabled"`
	Status         string    `json:"status" db:"status"`
	CreatedBy      string    `json:"created_by" db:"created_by"`
	CreatedAt      time.Time `json:"created_at" db:"created_at"`
	UpdatedAt      time.Time `json:"updated_at" db:"updated_at"`
	Version        int       `json:"version" db:"version"`
}

// TaskInstance represents a single execution instance of a task
type TaskInstance struct {
	ID            int64           `json:"id" db:"id"`
	TaskID        int64           `json:"task_id" db:"task_id"`
	ExecutorID    string          `json:"executor_id" db:"executor_id"`
	Status        string          `json:"status" db:"status"`
	TriggerType   string          `json:"trigger_type" db:"trigger_type"`
	TriggerTime   time.Time       `json:"trigger_time" db:"trigger_time"`
	StartTime     *time.Time      `json:"start_time" db:"start_time"`
	EndTime       *time.Time      `json:"end_time" db:"end_time"`
	ExecutionTime int             `json:"execution_time" db:"execution_time"`
	Result        json.RawMessage `json:"result" db:"result"`
	Output        string          `json:"output" db:"output"`
	ErrorMsg      string          `json:"error_msg" db:"error_msg"`
	RetryCount    int             `json:"retry_count" db:"retry_count"`
	InstanceID    string          `json:"instance_id" db:"instance_id"`
	CreatedAt     time.Time       `json:"created_at" db:"created_at"`
}

// Executor represents a worker node that executes tasks
type Executor struct {
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	Host         string            `json:"host"`
	Port         int               `json:"port"`
	Labels       map[string]string `json:"labels"`
	CurrentLoad  int               `json:"current_load"`
	MaxLoad      int               `json:"max_load"`
	Status       string            `json:"status"`
	ExecutorType string            `json:"executor_type"`
}

// RetryPolicy defines how a task should be retried on failure
type RetryPolicy struct {
	MaxRetries    int           `json:"max_retries"`
	RetryInterval time.Duration `json:"retry_interval"`
	Backoff       string        `json:"backoff"` // fixed, exponential
}

// TaskDispatchMsg is the message sent to executors for task execution
type TaskDispatchMsg struct {
	TaskID     int64           `json:"task_id"`
	InstanceID string          `json:"instance_id"`
	ExecutorID string          `json:"executor_id"`
	Config     json.RawMessage `json:"config"`
	Timeout    int             `json:"timeout"`
	Retry      *RetryPolicy    `json:"retry"`
	TaskType   string          `json:"task_type"`
}

// TaskStatus constants
const (
	TaskStatusNormal  = "NORMAL"
	TaskStatusPaused  = "PAUSED"
	TaskStatusStopped = "STOPPED"
)

// InstanceStatus constants
const (
	InstanceStatusPending = "PENDING"
	InstanceStatusRunning = "RUNNING"
	InstanceStatusSuccess = "SUCCESS"
	InstanceStatusFailed  = "FAILED"
	InstanceStatusTimeout = "TIMEOUT"
	InstanceStatusKilled  = "KILLED"
)

// ExecutorStatus constants
const (
	ExecutorStatusOnline  = "online"
	ExecutorStatusOffline = "offline"
	ExecutorStatusBusy    = "busy"
)

// TriggerType constants
const (
	TriggerTypeCron       = "cron"
	TriggerTypeManual     = "manual"
	TriggerTypeAPI        = "api"
	TriggerTypeDependency = "dependency"
)

// marshalTask serializes a task to JSON bytes
func marshalTask(task *Task) ([]byte, error) {
	return json.Marshal(task)
}

// unmarshalTask deserializes a task from JSON bytes
func unmarshalTask(data []byte) (*Task, error) {
	var task Task
	if err := json.Unmarshal(data, &task); err != nil {
		return nil, err
	}
	return &task, nil
}

// ValidateTask validates a task's fields
func ValidateTask(task *Task) error {
	if task.Name == "" {
		return fmt.Errorf("task name is required")
	}
	if task.TaskType == "" {
		return fmt.Errorf("task type is required")
	}
	if task.Timeout < 0 {
		return fmt.Errorf("timeout must be non-negative")
	}
	if task.Priority < 0 || task.Priority > 3 {
		return fmt.Errorf("priority must be between 0 and 3")
	}
	return nil
}

// ToTaskDispatchMsg converts a Task to TaskDispatchMsg
func (t *Task) ToTaskDispatchMsg(instanceID string) *TaskDispatchMsg {
	return &TaskDispatchMsg{
		TaskID:     t.ID,
		InstanceID: instanceID,
		Config:     json.RawMessage(t.Config),
		Timeout:    t.Timeout,
		TaskType:   t.TaskType,
		Retry:      parseRetryPolicy(t.RetryPolicy),
	}
}

// parseRetryPolicy parses retry policy from JSON string
func parseRetryPolicy(policyJSON string) *RetryPolicy {
	if policyJSON == "" {
		return &RetryPolicy{MaxRetries: 3, RetryInterval: time.Second, Backoff: "exponential"}
	}
	var policy RetryPolicy
	if err := json.Unmarshal([]byte(policyJSON), &policy); err != nil {
		return &RetryPolicy{MaxRetries: 3, RetryInterval: time.Second, Backoff: "exponential"}
	}
	return &policy
}
