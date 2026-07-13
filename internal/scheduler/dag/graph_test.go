package dag

import (
	"strings"
	"testing"
)

// Helper: build a 3-node linear chain A -> B -> C
func buildChain(t *testing.T) *DependencyGraph {
	t.Helper()
	nodes := []*DAGNode{
		{TaskID: "A", DependsOn: []string{}},
		{TaskID: "B", DependsOn: []string{"A"}},
		{TaskID: "C", DependsOn: []string{"B"}},
	}
	g, err := NewDependencyGraph(nodes)
	if err != nil {
		t.Fatalf("NewDependencyGraph failed: %v", err)
	}
	return g
}

// Helper: build diamond A -> {B, C} -> D
func buildDiamond(t *testing.T) *DependencyGraph {
	t.Helper()
	nodes := []*DAGNode{
		{TaskID: "A", DependsOn: []string{}},
		{TaskID: "B", DependsOn: []string{"A"}},
		{TaskID: "C", DependsOn: []string{"A"}},
		{TaskID: "D", DependsOn: []string{"B", "C"}},
	}
	g, err := NewDependencyGraph(nodes)
	if err != nil {
		t.Fatalf("NewDependencyGraph failed: %v", err)
	}
	return g
}

func TestNewDependencyGraph_Success(t *testing.T) {
	g := buildChain(t)
	if got := g.NodeCount(); got != 3 {
		t.Errorf("NodeCount = %d, want 3", got)
	}
}

func TestNewDependencyGraph_DuplicateNode(t *testing.T) {
	nodes := []*DAGNode{
		{TaskID: "A"},
		{TaskID: "A"}, // duplicate
	}
	_, err := NewDependencyGraph(nodes)
	if err == nil {
		t.Fatal("expected error for duplicate node, got nil")
	}
	if !strings.Contains(err.Error(), "duplicate") {
		t.Errorf("expected duplicate error, got: %v", err)
	}
}

func TestNewDependencyGraph_MissingDependency(t *testing.T) {
	nodes := []*DAGNode{
		{TaskID: "A", DependsOn: []string{"ghost"}},
	}
	_, err := NewDependencyGraph(nodes)
	if err == nil {
		t.Fatal("expected error for missing dependency, got nil")
	}
	if !strings.Contains(err.Error(), "non-existent") {
		t.Errorf("expected non-existent error, got: %v", err)
	}
}

func TestNewDependencyGraph_EmptyInput(t *testing.T) {
	g, err := NewDependencyGraph([]*DAGNode{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if g.NodeCount() != 0 {
		t.Errorf("expected empty graph, got %d nodes", g.NodeCount())
	}
}

func TestValidate_LinearChain(t *testing.T) {
	g := buildChain(t)
	if err := g.Validate(); err != nil {
		t.Errorf("expected no cycle, got: %v", err)
	}
}

func TestValidate_Diamond(t *testing.T) {
	g := buildDiamond(t)
	if err := g.Validate(); err != nil {
		t.Errorf("diamond should be valid, got: %v", err)
	}
}

func TestValidate_Cycle(t *testing.T) {
	nodes := []*DAGNode{
		{TaskID: "A", DependsOn: []string{"C"}},
		{TaskID: "B", DependsOn: []string{"A"}},
		{TaskID: "C", DependsOn: []string{"B"}}, // C -> B -> A -> C
	}
	g, err := NewDependencyGraph(nodes)
	if err != nil {
		t.Fatalf("NewDependencyGraph failed: %v", err)
	}
	err = g.Validate()
	if err == nil {
		t.Fatal("expected cycle error, got nil")
	}
	if !strings.Contains(err.Error(), "circular") {
		t.Errorf("expected circular dependency error, got: %v", err)
	}
}

func TestValidate_SelfLoop(t *testing.T) {
	nodes := []*DAGNode{
		{TaskID: "A", DependsOn: []string{"A"}}, // A depends on itself
	}
	g, err := NewDependencyGraph(nodes)
	if err != nil {
		t.Fatalf("NewDependencyGraph failed: %v", err)
	}
	err = g.Validate()
	if err == nil {
		t.Fatal("expected cycle error for self-loop, got nil")
	}
}

func TestTopologicalSort_LinearChain(t *testing.T) {
	g := buildChain(t)
	order, err := g.TopologicalSort()
	if err != nil {
		t.Fatalf("TopologicalSort failed: %v", err)
	}
	if len(order) != 3 {
		t.Fatalf("expected 3 nodes, got %d", len(order))
	}
	// A must come before B, B before C
	posOf := func(s string) int {
		for i, v := range order {
			if v == s {
				return i
			}
		}
		return -1
	}
	if !(posOf("A") < posOf("B") && posOf("B") < posOf("C")) {
		t.Errorf("invalid topological order: %v", order)
	}
}

func TestTopologicalSort_Diamond(t *testing.T) {
	g := buildDiamond(t)
	order, err := g.TopologicalSort()
	if err != nil {
		t.Fatalf("TopologicalSort failed: %v", err)
	}
	posOf := func(s string) int {
		for i, v := range order {
			if v == s {
				return i
			}
		}
		return -1
	}
	if posOf("A") >= posOf("B") || posOf("A") >= posOf("C") {
		t.Errorf("A must precede B and C, got: %v", order)
	}
	if posOf("D") <= posOf("B") || posOf("D") <= posOf("C") {
		t.Errorf("D must come after B and C, got: %v", order)
	}
}

func TestTopologicalSort_DeterministicOrder(t *testing.T) {
	// Independent nodes should sort alphabetically for determinism
	nodes := []*DAGNode{
		{TaskID: "zebra"},
		{TaskID: "apple"},
		{TaskID: "mango"},
	}
	g, err := NewDependencyGraph(nodes)
	if err != nil {
		t.Fatalf("NewDependencyGraph failed: %v", err)
	}
	order, err := g.TopologicalSort()
	if err != nil {
		t.Fatalf("TopologicalSort failed: %v", err)
	}
	expected := []string{"apple", "mango", "zebra"}
	for i, v := range expected {
		if order[i] != v {
			t.Errorf("order[%d] = %s, want %s (full: %v)", i, order[i], v, order)
		}
	}
}

func TestGetDependencies(t *testing.T) {
	g := buildDiamond(t)
	deps := g.GetDependencies("D")
	if len(deps) != 2 {
		t.Errorf("D deps = %d, want 2", len(deps))
	}
}

func TestGetDependencies_NonExistent(t *testing.T) {
	g := buildDiamond(t)
	deps := g.GetDependencies("ghost")
	if deps != nil {
		t.Errorf("expected nil for non-existent node, got: %v", deps)
	}
}

func TestGetDependents(t *testing.T) {
	g := buildDiamond(t)
	deps := g.GetDependents("A")
	if len(deps) != 2 {
		t.Errorf("A dependents = %d, want 2", len(deps))
	}
}

func TestGetAllDependencies(t *testing.T) {
	g := buildDiamond(t)
	all := g.GetAllDependencies("D")
	if len(all) != 3 {
		t.Errorf("D all deps = %d, want 3 (A, B, C)", len(all))
	}
	// Should contain A, B, C
	have := map[string]bool{}
	for _, d := range all {
		have[d] = true
	}
	for _, want := range []string{"A", "B", "C"} {
		if !have[want] {
			t.Errorf("missing dependency: %s", want)
		}
	}
}

func TestHasNode(t *testing.T) {
	g := buildChain(t)
	if !g.HasNode("A") {
		t.Error("expected to find A")
	}
	if g.HasNode("ghost") {
		t.Error("expected NOT to find ghost")
	}
}

// Test concurrent access (RWMutex sanity)
func TestConcurrentAccess(t *testing.T) {
	g := buildChain(t)
	done := make(chan bool, 20)
	for i := 0; i < 10; i++ {
		go func() {
			_ = g.Validate()
			done <- true
		}()
		go func() {
			_ = g.NodeCount()
			done <- true
		}()
	}
	for i := 0; i < 20; i++ {
		<-done
	}
}

// Benchmark topological sort
func BenchmarkTopologicalSort_100Nodes(b *testing.B) {
	nodes := make([]*DAGNode, 100)
	for i := 0; i < 100; i++ {
		deps := []string{}
		if i > 0 {
			deps = []string{nodes[i-1].TaskID}
		}
		nodes[i] = &DAGNode{TaskID: string(rune('A'+i%26)) + "_" + intToStr(i), DependsOn: deps}
	}
	g, _ := NewDependencyGraph(nodes)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = g.TopologicalSort()
	}
}

func intToStr(i int) string {
	if i == 0 {
		return "0"
	}
	return string(rune('0'+i%10)) + intToStr(i/10)
}
