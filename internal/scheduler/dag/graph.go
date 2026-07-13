package dag

import (
	"fmt"
	"sort"
	"sync"
)

// DependencyGraph represents a directed acyclic graph of task dependencies
type DependencyGraph struct {
	nodes map[string]*DAGNode
	edges map[string][]string // nodeID -> dependent nodeIDs (edges go from dependency to dependent)
	mu    sync.RWMutex
}

// NewDependencyGraph creates a new dependency graph from DAG nodes
func NewDependencyGraph(nodes []*DAGNode) (*DependencyGraph, error) {
	g := &DependencyGraph{
		nodes: make(map[string]*DAGNode),
		edges: make(map[string][]string),
	}

	// Add all nodes
	for _, node := range nodes {
		if _, exists := g.nodes[node.TaskID]; exists {
			return nil, fmt.Errorf("duplicate node TaskID: %s", node.TaskID)
		}
		g.nodes[node.TaskID] = node
		g.edges[node.TaskID] = []string{}
	}

	// Build edges based on dependencies
	for _, node := range nodes {
		for _, dep := range node.DependsOn {
			// Verify dependency exists
			if _, exists := g.nodes[dep]; !exists {
				return nil, fmt.Errorf("node %s depends on non-existent node %s", node.TaskID, dep)
			}
			// Add edge from dependency to dependent
			g.edges[dep] = append(g.edges[dep], node.TaskID)
		}
	}

	return g, nil
}

// Validate checks if the graph is a valid DAG (no cycles)
func (g *DependencyGraph) Validate() error {
	g.mu.RLock()
	defer g.mu.RUnlock()

	// Use DFS to detect cycles
	visited := make(map[string]bool)
	inStack := make(map[string]bool)

	var dfs func(nodeID string) error
	dfs = func(nodeID string) error {
		visited[nodeID] = true
		inStack[nodeID] = true

		for _, dependent := range g.edges[nodeID] {
			if !visited[dependent] {
				if err := dfs(dependent); err != nil {
					return err
				}
			} else if inStack[dependent] {
				return fmt.Errorf("circular dependency detected: %s -> %s", nodeID, dependent)
			}
		}

		inStack[nodeID] = false
		return nil
	}

	for nodeID := range g.nodes {
		if !visited[nodeID] {
			if err := dfs(nodeID); err != nil {
				return err
			}
		}
	}

	return nil
}

// TopologicalSort returns nodes in topological order (dependencies come before dependents)
// Uses Kahn's algorithm
func (g *DependencyGraph) TopologicalSort() ([]string, error) {
	g.mu.RLock()
	defer g.mu.RUnlock()

	// Calculate in-degree for each node
	inDegree := make(map[string]int)
	for nodeID := range g.nodes {
		inDegree[nodeID] = 0
	}
	for _, node := range g.nodes {
		for range node.DependsOn {
			inDegree[node.TaskID]++
		}
	}

	// Find all nodes with no dependencies (in-degree = 0)
	var queue []string
	for nodeID, degree := range inDegree {
		if degree == 0 {
			queue = append(queue, nodeID)
		}
	}
	sort.Strings(queue) // Deterministic order

	var result []string
	for len(queue) > 0 {
		// Pop from front
		nodeID := queue[0]
		queue = queue[1:]

		result = append(result, nodeID)

		// Reduce in-degree for all dependents
		dependents := g.edges[nodeID]
		sort.Strings(dependents) // Deterministic order
		for _, dependent := range dependents {
			inDegree[dependent]--
			if inDegree[dependent] == 0 {
				queue = append(queue, dependent)
			}
		}
	}

	// Check if we processed all nodes
	if len(result) != len(g.nodes) {
		return nil, fmt.Errorf("circular dependency detected")
	}

	return result, nil
}

// GetDependencies returns the direct dependencies of a node
func (g *DependencyGraph) GetDependencies(nodeID string) []string {
	g.mu.RLock()
	defer g.mu.RUnlock()

	node, exists := g.nodes[nodeID]
	if !exists {
		return nil
	}

	deps := make([]string, len(node.DependsOn))
	copy(deps, node.DependsOn)
	return deps
}

// GetDependents returns nodes that directly depend on the given node
func (g *DependencyGraph) GetDependents(nodeID string) []string {
	g.mu.RLock()
	defer g.mu.RUnlock()

	dependents, exists := g.edges[nodeID]
	if !exists {
		return nil
	}

	result := make([]string, len(dependents))
	copy(result, dependents)
	return result
}

// GetAllDependencies returns all transitive dependencies of a node
func (g *DependencyGraph) GetAllDependencies(nodeID string) []string {
	g.mu.RLock()
	defer g.mu.RUnlock()

	visited := make(map[string]bool)
	var result []string

	var collect func(id string)
	collect = func(id string) {
		node, exists := g.nodes[id]
		if !exists {
			return
		}
		_ = node // node is used to access DependsOn
		for _, dep := range node.DependsOn {
			if !visited[dep] {
				visited[dep] = true
				result = append(result, dep)
				collect(dep)
			}
		}
	}

	collect(nodeID)

	// Sort for deterministic output
	sort.Strings(result)
	return result
}

// NodeCount returns the number of nodes in the graph
func (g *DependencyGraph) NodeCount() int {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return len(g.nodes)
}

// HasNode checks if a node exists in the graph
func (g *DependencyGraph) HasNode(nodeID string) bool {
	g.mu.RLock()
	defer g.mu.RUnlock()
	_, exists := g.nodes[nodeID]
	return exists
}
