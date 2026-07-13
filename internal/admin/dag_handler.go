package admin

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"

	"github.com/hive-scheduler/hive-scheduler/internal/scheduler/dag"
)

// DAGHandler handles DAG workflow-related HTTP requests
type DAGHandler struct {
	db  *sqlx.DB
	dag *dag.DAGScheduler
}

// NewDAGHandler creates a new DAGHandler
func NewDAGHandler(db *sqlx.DB, dagScheduler *dag.DAGScheduler) *DAGHandler {
	return &DAGHandler{
		db:  db,
		dag: dagScheduler,
	}
}

// DAGWorkflow represents a DAG workflow in the database
type DAGWorkflow struct {
	ID          int64     `json:"id" db:"id"`
	NamespaceID int64     `json:"namespace_id" db:"namespace_id"`
	Name        string    `json:"name" db:"name"`
	Description string    `json:"description" db:"description"`
	Nodes       string    `json:"nodes" db:"nodes"` // JSON string
	CreatedBy   string    `json:"created_by" db:"created_by"`
	CreatedAt   time.Time `json:"created_at" db:"created_at"`
	UpdatedAt   time.Time `json:"updated_at" db:"updated_at"`
	Status      string    `json:"status" db:"status"`
}

// DAGInstance represents a DAG workflow instance in the database
type DAGInstance struct {
	ID            int64      `json:"id" db:"id"`
	WorkflowID    int64      `json:"workflow_id" db:"workflow_id"`
	InstanceID    string     `json:"instance_id" db:"instance_id"`
	Status        string     `json:"status" db:"status"`
	NodeInstances string     `json:"node_instances" db:"node_instances"` // JSON string
	StartTime     time.Time  `json:"start_time" db:"start_time"`
	EndTime       *time.Time `json:"end_time" db:"end_time"`
	CreatedAt     time.Time  `json:"created_at" db:"created_at"`
}

// CreateWorkflowRequest represents the request to create a DAG workflow
type CreateWorkflowRequest struct {
	NamespaceID int64                    `json:"namespace_id" binding:"required"`
	Name        string                   `json:"name" binding:"required"`
	Description string                   `json:"description"`
	Nodes       []map[string]interface{} `json:"nodes" binding:"required"`
}

// CreateWorkflow handles POST /api/v1/dag/workflows
func (h *DAGHandler) CreateWorkflow(c *gin.Context) {
	var req CreateWorkflowRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Validate nodes
	if len(req.Nodes) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "at least one node is required"})
		return
	}

	// Validate node structure
	for i, node := range req.Nodes {
		if node["task_id"] == nil || node["name"] == nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("node %d: task_id and name are required", i)})
			return
		}
	}

	// Convert nodes to JSON
	nodesJSON, err := json.Marshal(req.Nodes)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to marshal nodes"})
		return
	}

	// Get username
	username := c.GetString("username")
	if username == "" {
		username = "system"
	}

	query := `
		INSERT INTO hive_dag_workflow (namespace_id, name, description, nodes, created_by, status)
		VALUES (?, ?, ?, ?, ?, 'ACTIVE')
	`

	result, err := h.db.Exec(query, req.NamespaceID, req.Name, req.Description, string(nodesJSON), username)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	id, _ := result.LastInsertId()

	// Fetch and return the created workflow
	workflow, err := h.getWorkflowByID(id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch created workflow"})
		return
	}

	// Log audit
	LogAudit(c, "create", "dag_workflow", fmt.Sprintf("%d", id), fmt.Sprintf("Created workflow: %s", req.Name))

	c.JSON(http.StatusCreated, workflow)
}

// GetWorkflow handles GET /api/v1/dag/workflows/:id
func (h *DAGHandler) GetWorkflow(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid workflow id"})
		return
	}

	workflow, err := h.getWorkflowByID(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "workflow not found"})
		return
	}

	c.JSON(http.StatusOK, workflow)
}

// ListWorkflows handles GET /api/v1/dag/workflows
func (h *DAGHandler) ListWorkflows(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	namespaceID := c.Query("namespace_id")
	status := c.Query("status")

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize

	query := "SELECT * FROM hive_dag_workflow WHERE 1=1"
	countQuery := "SELECT COUNT(*) FROM hive_dag_workflow WHERE 1=1"
	args := []interface{}{}

	if namespaceID != "" {
		query += " AND namespace_id = ?"
		countQuery += " AND namespace_id = ?"
		args = append(args, namespaceID)
	}
	if status != "" {
		query += " AND status = ?"
		countQuery += " AND status = ?"
		args = append(args, status)
	}

	// Get total count
	var total int
	h.db.Get(&total, countQuery, args...)

	// Get paginated results
	query += " ORDER BY created_at DESC LIMIT ? OFFSET ?"
	args = append(args, pageSize, offset)

	var workflows []DAGWorkflow
	err := h.db.Select(&workflows, query, args...)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data":      workflows,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

// UpdateWorkflow handles PUT /api/v1/dag/workflows/:id
func (h *DAGHandler) UpdateWorkflow(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid workflow id"})
		return
	}

	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Nodes       string `json:"nodes"`
		Status      string `json:"status"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Build dynamic update query
	query := "UPDATE hive_dag_workflow SET updated_at = NOW()"
	args := []interface{}{}

	if req.Name != "" {
		query += ", name = ?"
		args = append(args, req.Name)
	}
	if req.Description != "" {
		query += ", description = ?"
		args = append(args, req.Description)
	}
	if req.Nodes != "" {
		query += ", nodes = ?"
		args = append(args, req.Nodes)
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

	workflow, _ := h.getWorkflowByID(id)

	// Log audit
	LogAudit(c, "update", "dag_workflow", fmt.Sprintf("%d", id), fmt.Sprintf("Updated workflow: %s", req.Name))

	c.JSON(http.StatusOK, workflow)
}

// DeleteWorkflow handles DELETE /api/v1/dag/workflows/:id
func (h *DAGHandler) DeleteWorkflow(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid workflow id"})
		return
	}

	// Check if there are running instances
	var count int
	h.db.Get(&count, "SELECT COUNT(*) FROM hive_dag_instance WHERE workflow_id = ? AND status IN ('PENDING', 'RUNNING')", id)
	if count > 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "cannot delete workflow with running instances"})
		return
	}

	_, err = h.db.Exec("DELETE FROM hive_dag_workflow WHERE id = ?", id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// Log audit
	LogAudit(c, "delete", "dag_workflow", fmt.Sprintf("%d", id), "Deleted workflow")

	c.JSON(http.StatusOK, gin.H{"message": "workflow deleted"})
}

// TriggerWorkflow handles POST /api/v1/dag/workflows/:id/trigger
func (h *DAGHandler) TriggerWorkflow(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid workflow id"})
		return
	}

	workflow, err := h.getWorkflowByID(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "workflow not found"})
		return
	}

	// Parse nodes
	var nodes []*dag.DAGNode
	if err := json.Unmarshal([]byte(workflow.Nodes), &nodes); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to parse workflow nodes"})
		return
	}

	// Create DAG workflow object
	dagWorkflow := &dag.DAGWorkflow{
		ID:          fmt.Sprintf("%d", workflow.ID),
		Name:        workflow.Name,
		NamespaceID: workflow.NamespaceID,
		Nodes:       nodes,
		CreatedBy:   workflow.CreatedBy,
		CreatedAt:   workflow.CreatedAt,
	}

	// Generate instance ID
	instanceID := generateInstanceID()

	// Create instance in database
	instQuery := `
		INSERT INTO hive_dag_instance (workflow_id, instance_id, status, node_instances, start_time)
		VALUES (?, ?, 'PENDING', '{}', NOW())
	`
	result, err := h.db.Exec(instQuery, workflow.ID, instanceID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	instID, _ := result.LastInsertId()

	// Create DAG instance
	dagInstance := &dag.DAGInstance{
		ID:            instanceID,
		WorkflowID:    fmt.Sprintf("%d", workflow.ID),
		Status:        dag.DAGStatusPending,
		NodeInstances: make(map[string]*dag.NodeInstance),
		StartTime:     time.Now(),
	}

	// Start async execution if scheduler is available
	if h.dag != nil {
		go func() {
			ctx := c.Request.Context()
			if err := h.dag.Schedule(ctx, dagWorkflow, dagInstance); err != nil {
				// Log error but don't fail
				fmt.Printf("DAG execution error: %v\n", err)
			}

			// Update instance status in database
			h.updateDAGInstanceStatus(instID, dagInstance)
		}()
	} else {
		// Update status to running if no scheduler
		dagInstance.Status = dag.DAGStatusRunning
		h.updateDAGInstanceStatus(instID, dagInstance)
	}

	// Log audit
	LogAudit(c, "trigger", "dag_workflow", fmt.Sprintf("%d", id), fmt.Sprintf("Triggered workflow: %s, instance: %s", workflow.Name, instanceID))

	c.JSON(http.StatusAccepted, gin.H{
		"instance_id": instanceID,
		"status":      "PENDING",
		"message":     "Workflow execution started",
	})
}

// GetWorkflowInstance handles GET /api/v1/dag/instances/:id
func (h *DAGHandler) GetWorkflowInstance(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid instance id"})
		return
	}

	instance, err := h.getInstanceByID(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "instance not found"})
		return
	}

	c.JSON(http.StatusOK, instance)
}

// ListWorkflowInstances handles GET /api/v1/dag/workflows/:id/instances
func (h *DAGHandler) ListWorkflowInstances(c *gin.Context) {
	workflowID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid workflow id"})
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	status := c.Query("status")

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize

	query := "SELECT * FROM hive_dag_instance WHERE workflow_id = ?"
	countQuery := "SELECT COUNT(*) FROM hive_dag_instance WHERE workflow_id = ?"
	args := []interface{}{workflowID}

	if status != "" {
		query += " AND status = ?"
		countQuery += " AND status = ?"
		args = append(args, status)
	}

	// Get total count
	var total int
	h.db.Get(&total, countQuery, args...)

	// Get paginated results
	query += " ORDER BY created_at DESC LIMIT ? OFFSET ?"
	args = append(args, pageSize, offset)

	var instances []DAGInstance
	err = h.db.Select(&instances, query, args...)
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

// StopWorkflowInstance handles POST /api/v1/dag/instances/:id/stop
func (h *DAGHandler) StopWorkflowInstance(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid instance id"})
		return
	}

	// Only allow stopping running instances
	_, err = h.db.Exec("UPDATE hive_dag_instance SET status = 'FAILED', end_time = NOW() WHERE id = ? AND status IN ('PENDING', 'RUNNING')", id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// Log audit
	LogAudit(c, "stop", "dag_instance", fmt.Sprintf("%d", id), "Stopped workflow instance")

	c.JSON(http.StatusOK, gin.H{"message": "workflow instance stop requested"})
}

// getWorkflowByID retrieves a workflow by its ID
func (h *DAGHandler) getWorkflowByID(id int64) (*DAGWorkflow, error) {
	var workflow DAGWorkflow
	err := h.db.Get(&workflow, "SELECT * FROM hive_dag_workflow WHERE id = ?", id)
	if err != nil {
		return nil, err
	}
	return &workflow, nil
}

// getInstanceByID retrieves an instance by its ID
func (h *DAGHandler) getInstanceByID(id int64) (*DAGInstance, error) {
	var instance DAGInstance
	err := h.db.Get(&instance, "SELECT * FROM hive_dag_instance WHERE id = ?", id)
	if err != nil {
		return nil, err
	}
	return &instance, nil
}

// updateDAGInstanceStatus updates the status of a DAG instance in the database
func (h *DAGHandler) updateDAGInstanceStatus(instID int64, inst *dag.DAGInstance) {
	nodeInstancesJSON, _ := json.Marshal(inst.NodeInstances)

	endTime := inst.EndTime
	if endTime.IsZero() {
		endTime = time.Now()
	}

	h.db.Exec(`
		UPDATE hive_dag_instance 
		SET status = ?, node_instances = ?, end_time = ?
		WHERE id = ?
	`, string(inst.Status), string(nodeInstancesJSON), endTime, instID)
}

// DAGWorkflowResponse is the API response format for a DAG workflow
type DAGWorkflowResponse struct {
	ID          int64          `json:"id"`
	NamespaceID int64          `json:"namespace_id"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Nodes       []*dag.DAGNode `json:"nodes"`
	CreatedBy   string         `json:"created_by"`
	CreatedAt   string         `json:"created_at"`
	UpdatedAt   string         `json:"updated_at"`
	Status      string         `json:"status"`
}

// ToResponse converts a DAGWorkflow to DAGWorkflowResponse
func (w *DAGWorkflow) ToResponse() (*DAGWorkflowResponse, error) {
	var nodes []*dag.DAGNode
	if err := json.Unmarshal([]byte(w.Nodes), &nodes); err != nil {
		return nil, err
	}

	return &DAGWorkflowResponse{
		ID:          w.ID,
		NamespaceID: w.NamespaceID,
		Name:        w.Name,
		Description: w.Description,
		Nodes:       nodes,
		CreatedBy:   w.CreatedBy,
		CreatedAt:   w.CreatedAt.Format(time.RFC3339),
		UpdatedAt:   w.UpdatedAt.Format(time.RFC3339),
		Status:      w.Status,
	}, nil
}

// DAGInstanceResponse is the API response format for a DAG instance
type DAGInstanceResponse struct {
	ID            string                       `json:"id"`
	WorkflowID    int64                        `json:"workflow_id"`
	InstanceID    string                       `json:"instance_id"`
	Status        string                       `json:"status"`
	NodeInstances map[string]*dag.NodeInstance `json:"node_instances"`
	StartTime     string                       `json:"start_time"`
	EndTime       *string                      `json:"end_time,omitempty"`
	CreatedAt     string                       `json:"created_at"`
}

// ToResponse converts a DAGInstance to DAGInstanceResponse
func (i *DAGInstance) ToResponse() (*DAGInstanceResponse, error) {
	var nodeInstances map[string]*dag.NodeInstance
	if err := json.Unmarshal([]byte(i.NodeInstances), &nodeInstances); err != nil {
		return nil, err
	}

	resp := &DAGInstanceResponse{
		ID:            fmt.Sprintf("%d", i.ID),
		WorkflowID:    i.WorkflowID,
		InstanceID:    i.InstanceID,
		Status:        i.Status,
		NodeInstances: nodeInstances,
		StartTime:     i.StartTime.Format(time.RFC3339),
		CreatedAt:     i.CreatedAt.Format(time.RFC3339),
	}

	if i.EndTime != nil {
		endTimeStr := i.EndTime.Format(time.RFC3339)
		resp.EndTime = &endTimeStr
	}

	return resp, nil
}

// ValidateDAGNodes validates a list of DAG nodes for circular dependencies
func ValidateDAGNodes(nodes []*dag.DAGNode) error {
	graph, err := dag.NewDependencyGraph(nodes)
	if err != nil {
		return err
	}

	if err := graph.Validate(); err != nil {
		return err
	}

	_, err = graph.TopologicalSort()
	return err
}

// ParseDAGNodes parses JSON nodes into DAGNode slice
func ParseDAGNodes(nodesJSON string) ([]*dag.DAGNode, error) {
	var nodes []*dag.DAGNode
	if err := json.Unmarshal([]byte(nodesJSON), &nodes); err != nil {
		return nil, err
	}
	return nodes, nil
}

// BuildDAGFromWorkflow creates a DAGWorkflow from database model
func BuildDAGFromWorkflow(w *DAGWorkflow) (*dag.DAGWorkflow, error) {
	nodes, err := ParseDAGNodes(w.Nodes)
	if err != nil {
		return nil, err
	}

	return &dag.DAGWorkflow{
		ID:          fmt.Sprintf("%d", w.ID),
		Name:        w.Name,
		NamespaceID: w.NamespaceID,
		Nodes:       nodes,
		CreatedBy:   w.CreatedBy,
		CreatedAt:   w.CreatedAt,
	}, nil
}

// BuildDAGInstanceFromDB creates a DAGInstance from database model
func BuildDAGInstanceFromDB(i *DAGInstance) (*dag.DAGInstance, error) {
	var nodeInstances map[string]*dag.NodeInstance
	if err := json.Unmarshal([]byte(i.NodeInstances), &nodeInstances); err != nil {
		return nil, err
	}

	var endTime time.Time
	if i.EndTime != nil {
		endTime = *i.EndTime
	}

	return &dag.DAGInstance{
		ID:            i.InstanceID,
		WorkflowID:    fmt.Sprintf("%d", i.WorkflowID),
		Status:        dag.DAGStatus(i.Status),
		NodeInstances: nodeInstances,
		StartTime:     i.StartTime,
		EndTime:       endTime,
	}, nil
}

// DAGStats represents statistics about DAG workflows
type DAGStats struct {
	TotalWorkflows   int     `json:"total_workflows"`
	ActiveWorkflows  int     `json:"active_workflows"`
	TotalInstances   int     `json:"total_instances"`
	RunningInstances int     `json:"running_instances"`
	SuccessRate      float64 `json:"success_rate"`
}

// GetDAGStats handles GET /api/v1/dag/stats
func (h *DAGHandler) GetDAGStats(c *gin.Context) {
	var stats DAGStats

	// Get workflow counts
	h.db.Get(&stats.TotalWorkflows, "SELECT COUNT(*) FROM hive_dag_workflow")
	h.db.Get(&stats.ActiveWorkflows, "SELECT COUNT(*) FROM hive_dag_workflow WHERE status = 'ACTIVE'")

	// Get instance counts
	h.db.Get(&stats.TotalInstances, "SELECT COUNT(*) FROM hive_dag_instance")
	h.db.Get(&stats.RunningInstances, "SELECT COUNT(*) FROM hive_dag_instance WHERE status IN ('PENDING', 'RUNNING')")

	// Calculate success rate
	var successCount, failCount int
	h.db.Get(&successCount, "SELECT COUNT(*) FROM hive_dag_instance WHERE status = 'SUCCESS'")
	h.db.Get(&failCount, "SELECT COUNT(*) FROM hive_dag_instance WHERE status = 'FAILED'")
	total := successCount + failCount
	if total > 0 {
		stats.SuccessRate = float64(successCount) / float64(total) * 100
	}

	c.JSON(http.StatusOK, stats)
}

// SearchWorkflows handles GET /api/v1/dag/workflows/search
func (h *DAGHandler) SearchWorkflows(c *gin.Context) {
	keyword := c.Query("keyword")

	if keyword == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "keyword is required"})
		return
	}

	searchPattern := "%" + strings.ToLower(keyword) + "%"

	var workflows []DAGWorkflow
	err := h.db.Select(&workflows, `
		SELECT * FROM hive_dag_workflow 
		WHERE LOWER(name) LIKE ? OR LOWER(description) LIKE ?
		ORDER BY created_at DESC
		LIMIT 50
	`, searchPattern, searchPattern)

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data":    workflows,
		"total":   len(workflows),
		"keyword": keyword,
	})
}
