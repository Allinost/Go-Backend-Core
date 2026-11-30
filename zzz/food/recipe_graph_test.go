package food

import "testing"

func node(key, typ string, duration int) RecipeNode {
	cfg := map[string]any{}
	if duration > 0 {
		cfg["duration_seconds"] = duration
	}
	return RecipeNode{NodeKey: key, NodeType: typ, Config: cfg}
}

func flow(from, to string) RecipeEdge {
	return RecipeEdge{FromNodeKey: from, ToNodeKey: to, EdgeType: EdgeFlow}
}

func TestRecipeDurationSequential(t *testing.T) {
	nodes := []RecipeNode{
		node("start", NodeStart, 0),
		node("cut", NodeStep, 300),
		node("cook", NodeStep, 600),
		node("end", NodeEnd, 0),
	}
	edges := []RecipeEdge{flow("start", "cut"), flow("cut", "cook"), flow("cook", "end")}
	if err := ValidateRecipeGraph(nodes, edges); err != nil {
		t.Fatalf("validate: %v", err)
	}
	total, path, err := CalculateRecipeDuration(nodes, edges)
	if err != nil {
		t.Fatalf("duration: %v", err)
	}
	if total != 900 {
		t.Fatalf("total=%d, want 900", total)
	}
	if len(path) != 4 {
		t.Fatalf("critical path=%v", path)
	}
}

func TestRecipeDurationParallelAndJoin(t *testing.T) {
	nodes := []RecipeNode{
		node("start", NodeStart, 0),
		node("a", NodeStep, 300),
		node("b", NodeStep, 200),
		node("join", NodeStep, 100),
		node("end", NodeEnd, 0),
	}
	edges := []RecipeEdge{
		flow("start", "a"), flow("start", "b"),
		flow("a", "join"), flow("b", "join"),
		flow("join", "end"),
	}
	if err := ValidateRecipeGraph(nodes, edges); err != nil {
		t.Fatalf("validate: %v", err)
	}
	total, _, err := CalculateRecipeDuration(nodes, edges)
	if err != nil {
		t.Fatalf("duration: %v", err)
	}
	if total != 400 {
		t.Fatalf("total=%d, want 400 (max(300,200)+100)", total)
	}
}

func TestRecipeGraphRejectsCycle(t *testing.T) {
	nodes := []RecipeNode{
		node("start", NodeStart, 0),
		node("a", NodeStep, 100),
		node("b", NodeStep, 100),
		node("end", NodeEnd, 0),
	}
	edges := []RecipeEdge{
		flow("start", "a"), flow("a", "b"), flow("b", "a"), flow("b", "end"),
	}
	if err := ValidateRecipeGraph(nodes, edges); err == nil {
		t.Fatal("expected cycle error")
	}
}

func TestRecipeGraphRejectsUnconnectedItem(t *testing.T) {
	nodes := []RecipeNode{
		node("start", NodeStart, 0),
		node("step", NodeStep, 100),
		node("rice", NodeItem, 0),
		node("end", NodeEnd, 0),
	}
	nodes[2].RefID = int64Ptr(1)
	edges := []RecipeEdge{flow("start", "step"), flow("step", "end")}
	if err := ValidateRecipeGraph(nodes, edges); err == nil {
		t.Fatal("expected item connection error")
	}
}

func TestRecipeGraphRejectsDanglingSubrecipe(t *testing.T) {
	nodes := []RecipeNode{
		node("start", NodeStart, 0),
		node("sub", NodeSubrecipe, 100),
		node("end", NodeEnd, 0),
	}
	nodes[1].RefID = int64Ptr(2)
	edges := []RecipeEdge{flow("sub", "end")}
	if err := ValidateRecipeGraph(nodes, edges); err == nil {
		t.Fatal("expected subrecipe input error")
	}
}

func TestScaleRecipeItems(t *testing.T) {
	items := []RecipeItem{{ItemID: 1, Quantity: 100, Price: 0.5}, {ItemID: 2, Quantity: 2, Price: 3}}
	scaled := ScaleRecipeItems(items, 1, 2)
	if scaled[0].Quantity != 200 || scaled[1].Quantity != 4 {
		t.Fatalf("unexpected scaled items: %+v", scaled)
	}
	cost := RecipeCost(items, 1, 2)
	if cost != 112 {
		t.Fatalf("cost=%v, want 112", cost)
	}
}

func TestBuildRecipeSnapshotKeys(t *testing.T) {
	recipe := Recipe{Name: "焖饭", BaseServings: 2, VersionNo: 3}
	nodes := []RecipeNode{
		{ID: 11, NodeKey: "start", NodeType: NodeStart},
		{ID: 12, NodeKey: "step", NodeType: NodeStep},
		{ID: 13, NodeKey: "end", NodeType: NodeEnd},
	}
	edges := []RecipeEdge{
		{FromNodeID: 11, ToNodeID: 12, EdgeType: EdgeFlow},
		{FromNodeID: 12, ToNodeID: 13, EdgeType: EdgeFlow},
	}
	item := RecipeItem{NodeID: int64Ptr(12), ItemID: 1, Quantity: 1}
	snap := buildRecipeSnapshot(recipe, nodes, edges, []RecipeItem{item})
	if len(snap.Edges) != 2 || snap.Edges[0].FromNodeKey != "start" || snap.Edges[1].ToNodeKey != "end" {
		t.Fatalf("edge keys not filled: %+v", snap.Edges)
	}
	if snap.Items[0].NodeKey != "step" {
		t.Fatalf("item node key not filled: %+v", snap.Items[0])
	}
	if snap.Recipe.Name != "焖饭" || snap.Recipe.BaseServings != 2 {
		t.Fatalf("unexpected meta: %+v", snap.Recipe)
	}
}

func int64Ptr(v int64) *int64 { return &v }
