package dag

import (
	"encoding/json"
	"time"
)

// DAGNode represents a single node in a DAG workflow
type DAGNode struct {
	TaskID      string                 `json:"task_id"`
	Name        string                 `json:"name"`
	DependsOn   []string               `json:"depends_on"`
	Config      map[string]interface{} `json:"config"`
	Timeout     int                    `json:"timeout"`
	RetryPolicy *RetryPolicy           `json:"retry_policy"`
}

// RetryPolicy defines retry behavior for a DAG node
type RetryPolicy struct {
	MaxRetries    int           `json:"max_retries"`
	RetryInterval time.Duration `json:"retry_interval"`
	Backoff       string        `json:"backoff"` // fixed, exponential
}

// DAGWorkflow represents a DAG-based workflow definition
type DAGWorkflow struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	NamespaceID int64      `json:"namespace_id"`
	Nodes       []*DAGNode `json:"nodes"`
	CreatedBy   string     `json:"created_by"`
	CreatedAt   time.Time  `json:"created_at"`
}

// GetNode returns a node by its TaskID
func (w *DAGWorkflow) GetNode(taskID string) *DAGNode {
	for _, node := range w.Nodes {
		if node.TaskID == taskID {
			return node
		}
	}
	return nil
}

// DAGInstance represents a running instance of a DAG workflow
type DAGInstance struct {
	ID            string                   `json:"id"`
	WorkflowID    string                   `json:"workflow_id"`
	Status        DAGStatus                `json:"status"`
	NodeInstances map[string]*NodeInstance `json:"node_instances"`
	StartTime     time.Time                `json:"start_time"`
	EndTime       time.Time                `json:"end_time"`
}

// NodeInstance represents a single node execution within a DAG instance
type NodeInstance struct {
	TaskID    string    `json:"task_id"`
	Status    string    `json:"status"`
	StartTime time.Time `json:"start_time"`
	EndTime   time.Time `json:"end_time"`
	Error     string    `json:"error"`
}

// DAGStatus represents the status of a DAG workflow instance
type DAGStatus string

const (
	DAGStatusPending DAGStatus = "PENDING"
	DAGStatusRunning DAGStatus = "RUNNING"
	DAGStatusSuccess DAGStatus = "SUCCESS"
	DAGStatusFailed  DAGStatus = "FAILED"
)

// NodeInstanceStatus constants
const (
	NodeStatusPending = "PENDING"
	NodeStatusRunning = "RUNNING"
	NodeStatusSuccess = "SUCCESS"
	NodeStatusFailed  = "FAILED"
	NodeStatusSkipped = "SKIPPED"
)

// MarshalJSON serializes DAGWorkflow to JSON
func (w *DAGWorkflow) MarshalJSON() ([]byte, error) {
	type Alias DAGWorkflow
	return json.Marshal(&struct {
		*Alias
		CreatedAt string `json:"created_at"`
	}{
		Alias:     (*Alias)(w),
		CreatedAt: w.CreatedAt.Format(time.RFC3339),
	})
}

// MarshalJSON serializes DAGInstance to JSON
func (i *DAGInstance) MarshalJSON() ([]byte, error) {
	type Alias DAGInstance
	return json.Marshal(&struct {
		*Alias
		StartTime string `json:"start_time"`
		EndTime   string `json:"end_time"`
	}{
		Alias:     (*Alias)(i),
		StartTime: i.StartTime.Format(time.RFC3339),
		EndTime:   i.EndTime.Format(time.RFC3339),
	})
}
