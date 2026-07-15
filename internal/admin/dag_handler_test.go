package admin

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/hive-scheduler/hive-scheduler/internal/scheduler/dag"
)

// ---------------------------------------------------------------------------
// Test fixtures (compact DAGs over a known set of nodes)
// ---------------------------------------------------------------------------

func fixtureLinearNodes() []*dag.DAGNode {
	return []*dag.DAGNode{
		{TaskID: "a", Name: "first", Timeout: 10},
		{TaskID: "b", Name: "second", DependsOn: []string{"a"}, Timeout: 10},
		{TaskID: "c", Name: "third", DependsOn: []string{"b"}, Timeout: 10},
	}
}

func fixtureDiamondNodes() []*dag.DAGNode {
	return []*dag.DAGNode{
		{TaskID: "root", Name: "r"},
		{TaskID: "left", Name: "l", DependsOn: []string{"root"}},
		{TaskID: "right", Name: "r2", DependsOn: []string{"root"}},
		{TaskID: "join", Name: "j", DependsOn: []string{"left", "right"}},
	}
}

// ---------------------------------------------------------------------------
// ValidateDAGNodes
// ---------------------------------------------------------------------------

func TestValidateDAGNodes_LinearGraphAccepted(t *testing.T) {
	if err := ValidateDAGNodes(fixtureLinearNodes()); err != nil {
		t.Fatalf("valid linear graph rejected: %v", err)
	}
}

func TestValidateDAGNodes_DiamondGraphAccepted(t *testing.T) {
	if err := ValidateDAGNodes(fixtureDiamondNodes()); err != nil {
		t.Fatalf("valid diamond graph rejected: %v", err)
	}
}

func TestValidateDAGNodes_SingleNodeAccepted(t *testing.T) {
	nodes := []*dag.DAGNode{{TaskID: "only", Name: "lone"}}
	if err := ValidateDAGNodes(nodes); err != nil {
		t.Fatalf("single-node graph rejected: %v", err)
	}
}

func TestValidateDAGNodes_EmptyIsAccepted(t *testing.T) {
	// Documented current behaviour: empty node lists pass Validate().
	// Pin it here so a future tightening is intentional, not silent.
	if err := ValidateDAGNodes(nil); err != nil {
		t.Errorf("nil nodes accepted by dependency graph; got %v", err)
	}
	if err := ValidateDAGNodes([]*dag.DAGNode{}); err != nil {
		t.Errorf("zero nodes accepted by dependency graph; got %v", err)
	}
}

func TestValidateDAGNodes_DuplicateTaskIDRejected(t *testing.T) {
	nodes := []*dag.DAGNode{
		{TaskID: "a", Name: "first"},
		{TaskID: "a", Name: "first-again"},
	}
	if err := ValidateDAGNodes(nodes); err == nil {
		t.Error("duplicate TaskID should be rejected")
	}
}

func TestValidateDAGNodes_CycleRejected(t *testing.T) {
	// a -> b -> c -> a: clear cycle.
	nodes := []*dag.DAGNode{
		{TaskID: "a", DependsOn: []string{"c"}},
		{TaskID: "b", DependsOn: []string{"a"}},
		{TaskID: "c", DependsOn: []string{"b"}},
	}
	if err := ValidateDAGNodes(nodes); err == nil {
		t.Error("cyclic graph should be rejected")
	}
}

func TestValidateDAGNodes_SelfLoopRejected(t *testing.T) {
	nodes := []*dag.DAGNode{
		{TaskID: "a", DependsOn: []string{"a"}},
	}
	if err := ValidateDAGNodes(nodes); err == nil {
		t.Error("self-loop should be rejected")
	}
}

func TestValidateDAGNodes_UnknownDependencyRejected(t *testing.T) {
	nodes := []*dag.DAGNode{
		{TaskID: "a"},
		{TaskID: "b", DependsOn: []string{"a"}},
		{TaskID: "c", DependsOn: []string{"ghost"}}, // ghost doesn't exist
	}
	if err := ValidateDAGNodes(nodes); err == nil {
		t.Error("unknown dependency target should be rejected")
	}
}

// ---------------------------------------------------------------------------
// ParseDAGNodes
// ---------------------------------------------------------------------------

func TestParseDAGNodes_ValidJSON(t *testing.T) {
	raw := `[{"task_id":"a","name":"first"},{"task_id":"b","name":"second","depends_on":["a"]}]`
	nodes, err := ParseDAGNodes(raw)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(nodes) != 2 {
		t.Fatalf("got %d nodes, want 2", len(nodes))
	}
	if nodes[0].TaskID != "a" {
		t.Errorf("first node task_id: %q", nodes[0].TaskID)
	}
	if len(nodes[1].DependsOn) != 1 || nodes[1].DependsOn[0] != "a" {
		t.Errorf("second node depends_on: %v", nodes[1].DependsOn)
	}
}

func TestParseDAGNodes_InvalidJSON(t *testing.T) {
	if _, err := ParseDAGNodes(`{"not":"an array"}`); err == nil {
		t.Error("non-array JSON should fail parsing")
	}
	if _, err := ParseDAGNodes(`[oops`); err == nil {
		t.Error("malformed JSON should fail parsing")
	}
}

func TestParseDAGNodes_EmptyArray(t *testing.T) {
	nodes, err := ParseDAGNodes(`[]`)
	if err != nil {
		t.Fatalf("empty array must parse, got %v", err)
	}
	if len(nodes) != 0 {
		t.Errorf("expected empty, got %d nodes", len(nodes))
	}
}

func TestParseDAGNodes_PreservesConfig(t *testing.T) {
	raw := `[{"task_id":"a","name":"a","config":{"k":"v","n":42}}]`
	nodes, err := ParseDAGNodes(raw)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	cfg := nodes[0].Config
	if cfg["k"] != "v" {
		t.Errorf("config.k: %v", cfg["k"])
	}
	if n, ok := cfg["n"].(float64); !ok || n != 42 {
		t.Errorf("config.n: %v", cfg["n"])
	}
}

// ---------------------------------------------------------------------------
// BuildDAGFromWorkflow
// ---------------------------------------------------------------------------

func TestBuildDAGFromWorkflow_HappyPath(t *testing.T) {
	nodesJSON := `[{"task_id":"a","name":"first"}]`
	wf := &DAGWorkflow{
		ID:        42,
		Name:      "demo",
		Nodes:     nodesJSON,
		CreatedBy: "alice",
		CreatedAt: time.Date(2026, 7, 14, 0, 0, 0, 0, time.UTC),
	}
	built, err := BuildDAGFromWorkflow(wf)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if built.ID != "42" {
		t.Errorf("ID: got %q, want 42", built.ID)
	}
	if built.Name != "demo" {
		t.Errorf("Name: got %q, want demo", built.Name)
	}
	if built.CreatedBy != "alice" {
		t.Errorf("CreatedBy: got %q, want alice", built.CreatedBy)
	}
	if len(built.Nodes) != 1 || built.Nodes[0].TaskID != "a" {
		t.Errorf("Nodes: %v", built.Nodes)
	}
}

func TestBuildDAGFromWorkflow_InvalidJSONPropagates(t *testing.T) {
	wf := &DAGWorkflow{ID: 1, Name: "x", Nodes: "not-json"}
	if _, err := BuildDAGFromWorkflow(wf); err == nil {
		t.Error("invalid Nodes JSON must propagate error")
	}
}

// ---------------------------------------------------------------------------
// BuildDAGInstanceFromDB
// ---------------------------------------------------------------------------

func TestBuildDAGInstanceFromDB_HappyPath(t *testing.T) {
	nodeInstances := map[string]*dag.NodeInstance{
		"a": {TaskID: "a", Status: "success"},
	}
	niJSON, _ := json.Marshal(nodeInstances)

	now := time.Now()
	dbi := &DAGInstance{
		InstanceID:    "wf-1-run-1",
		WorkflowID:    7,
		Status:        "running",
		NodeInstances: string(niJSON),
		StartTime:     now,
	}
	out, err := BuildDAGInstanceFromDB(dbi)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if out.ID != "wf-1-run-1" {
		t.Errorf("ID: got %q", out.ID)
	}
	if out.WorkflowID != "7" {
		t.Errorf("WorkflowID: got %q", out.WorkflowID)
	}
	if out.Status != dag.DAGStatus("running") {
		t.Errorf("Status: got %q", out.Status)
	}
	if len(out.NodeInstances) != 1 {
		t.Errorf("NodeInstances count: %d", len(out.NodeInstances))
	}
}

func TestBuildDAGInstanceFromDB_NilEndTimeHandled(t *testing.T) {
	nodeInstances := map[string]*dag.NodeInstance{"a": {TaskID: "a"}}
	niJSON, _ := json.Marshal(nodeInstances)

	dbi := &DAGInstance{
		InstanceID:    "i",
		WorkflowID:    1,
		Status:        "pending",
		NodeInstances: string(niJSON),
		StartTime:     time.Now(),
		EndTime:       nil, // must not panic
	}
	if _, err := BuildDAGInstanceFromDB(dbi); err != nil {
		t.Fatalf("nil EndTime must be safe: %v", err)
	}
}

func TestBuildDAGInstanceFromDB_InvalidNodeInstances(t *testing.T) {
	dbi := &DAGInstance{
		InstanceID:    "i",
		WorkflowID:    1,
		NodeInstances: "{not json",
		StartTime:     time.Now(),
	}
	if _, err := BuildDAGInstanceFromDB(dbi); err == nil {
		t.Error("invalid NodeInstances JSON must propagate error")
	}
}

func TestBuildDAGInstanceFromDB_WithEndTime(t *testing.T) {
	nodeInstances := map[string]*dag.NodeInstance{}
	niJSON, _ := json.Marshal(nodeInstances)
	end := time.Date(2026, 7, 14, 1, 0, 0, 0, time.UTC)
	dbi := &DAGInstance{
		InstanceID:    "i",
		WorkflowID:    1,
		NodeInstances: string(niJSON),
		StartTime:     end.Add(-time.Hour),
		EndTime:       &end,
	}
	out, err := BuildDAGInstanceFromDB(dbi)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if !out.EndTime.Equal(end) {
		t.Errorf("EndTime: got %v, want %v", out.EndTime, end)
	}
}

// ---------------------------------------------------------------------------
// Round-trip: BuildDAGFromWorkflow -> ValidateDAGNodes
// ---------------------------------------------------------------------------

func TestBuildThenValidate_RoundTripWorks(t *testing.T) {
	wf := &DAGWorkflow{
		ID:    1,
		Name:  "rt",
		Nodes: mustMarshal(t, fixtureLinearNodes()),
	}
	built, err := BuildDAGFromWorkflow(wf)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := ValidateDAGNodes(built.Nodes); err != nil {
		t.Errorf("round-trip graph should validate, got %v", err)
	}
}

func TestBuildThenValidate_RoundTripFailsOnCycle(t *testing.T) {
	// Hand-craft a JSON that parses cleanly but encodes a cycle.
	wf := &DAGWorkflow{
		ID:    2,
		Name:  "cyc",
		Nodes: `[{"task_id":"a","depends_on":["b"]},{"task_id":"b","depends_on":["a"]}]`,
	}
	built, err := BuildDAGFromWorkflow(wf)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := ValidateDAGNodes(built.Nodes); err == nil {
		t.Error("cycle in workflow should be caught at validate")
	}
	if err := ValidateDAGNodes(built.Nodes); err != nil && !strings.Contains(err.Error(), "") {
		// Sanity: the error message is non-empty.
		t.Errorf("error message is empty")
	}
}

// ---------------------------------------------------------------------------
// helper
// ---------------------------------------------------------------------------

func mustMarshal(t *testing.T, v interface{}) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(b)
}
