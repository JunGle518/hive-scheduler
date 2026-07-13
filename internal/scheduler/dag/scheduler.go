package dag

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"
)

// ExecutorClient is the interface for executing tasks
type ExecutorClient interface {
	SubmitTask(ctx context.Context, node *DAGNode, instanceID string) error
	GetNodeStatus(ctx context.Context, instanceID, nodeID string) (string, error)
}

// DAGScheduler schedules DAG workflow executions
type DAGScheduler struct {
	executorClient ExecutorClient
	dispatcher     func(ctx context.Context, taskType string, config map[string]interface{}, timeout int, instanceID string) error
	mu             sync.Mutex
}

// NewDAGScheduler creates a new DAG scheduler
func NewDAGScheduler() *DAGScheduler {
	return &DAGScheduler{
		executorClient: nil,
	}
}

// SetExecutorClient sets the executor client
func (s *DAGScheduler) SetExecutorClient(client ExecutorClient) {
	s.executorClient = client
}

// SetDispatcher sets the task dispatcher function
func (s *DAGScheduler) SetDispatcher(dispatcher func(ctx context.Context, taskType string, config map[string]interface{}, timeout int, instanceID string) error) {
	s.dispatcher = dispatcher
}

// Schedule executes a DAG workflow
func (s *DAGScheduler) Schedule(ctx context.Context, dag *DAGWorkflow, inst *DAGInstance) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Build and validate dependency graph
	graph, err := NewDependencyGraph(dag.Nodes)
	if err != nil {
		return fmt.Errorf("failed to build dependency graph: %w", err)
	}

	if err := graph.Validate(); err != nil {
		return fmt.Errorf("invalid DAG: %w", err)
	}

	// Get topological order
	executionOrder, err := graph.TopologicalSort()
	if err != nil {
		return fmt.Errorf("failed to get execution order: %w", err)
	}

	// Update instance status
	inst.Status = DAGStatusRunning
	inst.StartTime = time.Now()

	// Initialize node instances
	for _, node := range dag.Nodes {
		inst.NodeInstances[node.TaskID] = &NodeInstance{
			TaskID:    node.TaskID,
			Status:    NodeStatusPending,
			StartTime: time.Time{},
			EndTime:   time.Time{},
			Error:     "",
		}
	}

	log.Printf("[DAGScheduler] Starting DAG %s (instance: %s) with %d nodes", dag.ID, inst.ID, len(dag.Nodes))

	// Execute nodes in topological order
	for _, nodeID := range executionOrder {
		node := dag.GetNode(nodeID)
		if node == nil {
			continue
		}

		log.Printf("[DAGScheduler] Processing node %s (depends on: %v)", nodeID, node.DependsOn)

		// Wait for dependencies to complete
		if err := s.waitForDependencies(ctx, dag, inst, node); err != nil {
			inst.Status = DAGStatusFailed
			inst.EndTime = time.Now()
			return err
		}

		// Skip if already failed due to dependency failure
		if inst.NodeInstances[nodeID].Status == NodeStatusSkipped {
			log.Printf("[DAGScheduler] Node %s skipped due to failed dependency", nodeID)
			continue
		}

		// Trigger node execution
		if err := s.triggerNode(ctx, dag, inst, node); err != nil {
			inst.Status = DAGStatusFailed
			inst.EndTime = time.Now()
			return err
		}
	}

	// Check if all nodes succeeded
	allSuccess := true
	for _, nodeInst := range inst.NodeInstances {
		if nodeInst.Status == NodeStatusFailed {
			allSuccess = false
			break
		}
	}

	if allSuccess {
		inst.Status = DAGStatusSuccess
	} else {
		inst.Status = DAGStatusFailed
	}
	inst.EndTime = time.Now()

	log.Printf("[DAGScheduler] DAG %s (instance: %s) finished with status: %s", dag.ID, inst.ID, inst.Status)
	return nil
}

// waitForDependencies waits for all dependencies of a node to complete successfully
func (s *DAGScheduler) waitForDependencies(ctx context.Context, dag *DAGWorkflow, inst *DAGInstance, node *DAGNode) error {
	if len(node.DependsOn) == 0 {
		return nil
	}

	log.Printf("[DAGScheduler] Waiting for dependencies of node %s: %v", node.TaskID, node.DependsOn)

	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			allDone := true
			allSuccess := true

			for _, depID := range node.DependsOn {
				depInst, exists := inst.NodeInstances[depID]
				if !exists {
					return fmt.Errorf("dependency node %s not found in instance", depID)
				}

				if depInst.Status == NodeStatusPending || depInst.Status == NodeStatusRunning {
					allDone = false
					break
				}

				if depInst.Status == NodeStatusFailed {
					allSuccess = false
					break
				}
			}

			if !allDone {
				continue
			}

			if !allSuccess {
				// Mark this node as skipped
				inst.NodeInstances[node.TaskID].Status = NodeStatusSkipped
				inst.NodeInstances[node.TaskID].EndTime = time.Now()
				inst.NodeInstances[node.TaskID].Error = "skipped due to failed dependency"
				return nil
			}

			return nil
		}
	}
}

// triggerNode triggers execution of a single node
func (s *DAGScheduler) triggerNode(ctx context.Context, dag *DAGWorkflow, inst *DAGInstance, node *DAGNode) error {
	log.Printf("[DAGScheduler] Triggering node %s", node.TaskID)

	// Update node status to running
	inst.NodeInstances[node.TaskID].Status = NodeStatusRunning
	inst.NodeInstances[node.TaskID].StartTime = time.Now()

	// Determine timeout
	timeout := node.Timeout
	if timeout <= 0 {
		timeout = 3600 // Default 1 hour
	}

	// Create execution context with timeout
	nodeCtx, cancel := context.WithTimeout(ctx, time.Duration(timeout)*time.Second)
	defer cancel()

	// Execute the node
	err := s.executeNode(nodeCtx, dag, inst, node)

	if err != nil {
		inst.NodeInstances[node.TaskID].Status = NodeStatusFailed
		inst.NodeInstances[node.TaskID].EndTime = time.Now()
		inst.NodeInstances[node.TaskID].Error = err.Error()
		log.Printf("[DAGScheduler] Node %s failed: %v", node.TaskID, err)
		return err
	}

	inst.NodeInstances[node.TaskID].Status = NodeStatusSuccess
	inst.NodeInstances[node.TaskID].EndTime = time.Now()
	log.Printf("[DAGScheduler] Node %s completed successfully", node.TaskID)
	return nil
}

// executeNode executes a single DAG node
func (s *DAGScheduler) executeNode(ctx context.Context, dag *DAGWorkflow, inst *DAGInstance, node *DAGNode) error {
	// If we have an executor client, use it
	if s.executorClient != nil {
		return s.executorClient.SubmitTask(ctx, node, inst.ID)
	}

	// If we have a dispatcher function, use it
	if s.dispatcher != nil {
		return s.dispatcher(ctx, "dag_node", node.Config, node.Timeout, inst.ID)
	}

	// Otherwise, simulate execution for testing
	return s.simulateExecution(ctx, node)
}

// simulateExecution simulates node execution for testing purposes
func (s *DAGScheduler) simulateExecution(ctx context.Context, node *DAGNode) error {
	// Simulate some work
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(100 * time.Millisecond):
		return nil
	}
}

// GetNodeInstanceStatus returns the current status of a node instance
func (s *DAGScheduler) GetNodeInstanceStatus(inst *DAGInstance, nodeID string) string {
	nodeInst, exists := inst.NodeInstances[nodeID]
	if !exists {
		return "UNKNOWN"
	}
	return nodeInst.Status
}

// IsNodeComplete checks if a specific node has completed (success or failed)
func (s *DAGScheduler) IsNodeComplete(inst *DAGInstance, nodeID string) bool {
	status := s.GetNodeInstanceStatus(inst, nodeID)
	return status == NodeStatusSuccess || status == NodeStatusFailed || status == NodeStatusSkipped
}

// AreAllNodesComplete checks if all nodes in the DAG have completed
func (s *DAGScheduler) AreAllNodesComplete(inst *DAGInstance) bool {
	for _, nodeInst := range inst.NodeInstances {
		if nodeInst.Status == NodeStatusPending || nodeInst.Status == NodeStatusRunning {
			return false
		}
	}
	return true
}
