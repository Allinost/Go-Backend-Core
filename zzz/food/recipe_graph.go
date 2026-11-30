package food

import (
	"encoding/json"
	"math"
	"sort"
)

// ValidateRecipeGraph 校验画布结构。
func ValidateRecipeGraph(nodes []RecipeNode, edges []RecipeEdge) error {
	if len(nodes) == 0 {
		return newFoodErrorDetail(ErrParam, "菜谱至少需要起点和终点")
	}
	byKey := make(map[string]*RecipeNode, len(nodes))
	startCount, endCount := 0, 0
	for i := range nodes {
		n := &nodes[i]
		if n.NodeKey == "" {
			return newFoodErrorDetail(ErrParam, "节点 node_key 不能为空")
		}
		if !validNodeTypes[n.NodeType] {
			return newFoodErrorDetail(ErrParam, "节点类型非法: "+n.NodeType)
		}
		if _, exists := byKey[n.NodeKey]; exists {
			return newFoodErrorDetail(ErrParam, "节点 node_key 重复: "+n.NodeKey)
		}
		byKey[n.NodeKey] = n
		switch n.NodeType {
		case NodeStart:
			startCount++
		case NodeEnd:
			endCount++
		case NodeStep:
			if nodeDurationSeconds(n) <= 0 {
				return newFoodErrorDetail(ErrParam, "厨具步骤缺少时间: "+n.NodeKey)
			}
		case NodeSubrecipe:
			if n.RefID == nil {
				return newFoodErrorDetail(ErrParam, "子流程节点缺少 ref_id: "+n.NodeKey)
			}
		case NodeItem:
			if n.RefID == nil {
				return newFoodErrorDetail(ErrParam, "食材/调料节点缺少 ref_id: "+n.NodeKey)
			}
		}
	}
	if startCount != 1 {
		return newFoodErrorDetail(ErrParam, "必须有且只有一个起点")
	}
	if endCount != 1 {
		return newFoodErrorDetail(ErrParam, "必须有且只有一个终点")
	}

	flowAdj := make(map[string][]string)
	flowIn := make(map[string]int)
	itemConnected := make(map[string]bool)
	for _, e := range edges {
		from, okFrom := byKey[e.FromNodeKey]
		to, okTo := byKey[e.ToNodeKey]
		if !okFrom || !okTo {
			return newFoodErrorDetail(ErrParam, "边引用了不存在的节点")
		}
		edgeType := e.EdgeType
		if edgeType == "" {
			edgeType = EdgeFlow
		}
		if !validEdgeTypes[edgeType] {
			return newFoodErrorDetail(ErrParam, "边类型非法: "+edgeType)
		}
		switch edgeType {
		case EdgeFlow, EdgeSubflow:
			flowAdj[from.NodeKey] = append(flowAdj[from.NodeKey], to.NodeKey)
			flowIn[to.NodeKey]++
		case EdgeInput:
			if from.NodeType != NodeItem {
				return newFoodErrorDetail(ErrParam, "input 边起点必须是食材/调料节点")
			}
			if to.NodeType != NodeStep && to.NodeType != NodeSubrecipe {
				return newFoodErrorDetail(ErrParam, "input 边终点必须是厨具步骤或子流程")
			}
			itemConnected[from.NodeKey] = true
		}
	}
	for key, n := range byKey {
		if n.NodeType == NodeItem && !itemConnected[key] {
			return newFoodErrorDetail(ErrParam, "食材/调料节点未接入步骤: "+key)
		}
		if n.NodeType == NodeSubrecipe {
			if flowIn[key] == 0 {
				return newFoodErrorDetail(ErrParam, "子流程必须接入主流程（缺少入边）: "+key)
			}
			if len(flowAdj[key]) == 0 {
				return newFoodErrorDetail(ErrParam, "子流程必须接入主流程（缺少出边）: "+key)
			}
		}
		if n.NodeType == NodeStep && flowIn[key] == 0 && n.NodeKey != startKey(byKey) {
			return newFoodErrorDetail(ErrParam, "厨具步骤缺少前序流程: "+key)
		}
	}

	if hasCycle(flowAdj) {
		return newFoodErrorDetail(ErrParam, "菜谱流程不能有环")
	}
	start := startKey(byKey)
	end := endKey(byKey)
	reachable := traverse(flowAdj, start)
	if !reachable[end] {
		return newFoodErrorDetail(ErrParam, "终点不可达")
	}
	for key, n := range byKey {
		if n.NodeType == NodeItem {
			continue
		}
		if !reachable[key] {
			return newFoodErrorDetail(ErrParam, "节点不可从起点到达: "+key)
		}
	}
	reverse := make(map[string][]string)
	for from, tos := range flowAdj {
		for _, to := range tos {
			reverse[to] = append(reverse[to], from)
		}
	}
	canReachEnd := traverse(reverse, end)
	for key, n := range byKey {
		if n.NodeType == NodeItem {
			continue
		}
		if !canReachEnd[key] {
			return newFoodErrorDetail(ErrParam, "节点无法到达终点: "+key)
		}
	}
	return nil
}

// CalculateRecipeDuration 计算关键路径总耗时（秒）。
func CalculateRecipeDuration(nodes []RecipeNode, edges []RecipeEdge) (int, []string, error) {
	byKey := make(map[string]*RecipeNode, len(nodes))
	for i := range nodes {
		byKey[nodes[i].NodeKey] = &nodes[i]
	}
	adj := make(map[string][]string)
	indegree := make(map[string]int)
	for _, n := range nodes {
		indegree[n.NodeKey] = 0
	}
	for _, e := range edges {
		edgeType := e.EdgeType
		if edgeType == "" {
			edgeType = EdgeFlow
		}
		if edgeType != EdgeFlow && edgeType != EdgeSubflow {
			continue
		}
		adj[e.FromNodeKey] = append(adj[e.FromNodeKey], e.ToNodeKey)
		indegree[e.ToNodeKey]++
	}
	start := ""
	end := ""
	for _, n := range nodes {
		if n.NodeType == NodeStart {
			start = n.NodeKey
		}
		if n.NodeType == NodeEnd {
			end = n.NodeKey
		}
	}
	if start == "" || end == "" {
		return 0, nil, newFoodErrorDetail(ErrParam, "缺少起点或终点")
	}
	queue := []string{}
	for key, deg := range indegree {
		if deg == 0 {
			queue = append(queue, key)
		}
	}
	sort.Strings(queue)
	finish := make(map[string]int, len(nodes))
	parent := make(map[string]string, len(nodes))
	for len(queue) > 0 {
		key := queue[0]
		queue = queue[1:]
		duration := 0
		if key != start && key != end {
			duration = nodeDurationSeconds(byKey[key])
		}
		bestStart := 0
		for _, pred := range reverseAdj(edges, key) {
			if finish[pred] >= bestStart {
				bestStart = finish[pred]
				parent[key] = pred
			}
		}
		finish[key] = bestStart + duration
		for _, next := range adj[key] {
			indegree[next]--
			if indegree[next] == 0 {
				queue = append(queue, next)
			}
		}
	}
	total := finish[end]
	path := []string{}
	for key := end; key != ""; key = parent[key] {
		path = append(path, key)
		if key == start {
			break
		}
	}
	for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
		path[i], path[j] = path[j], path[i]
	}
	return total, path, nil
}

// ScaleRecipeItems 按份数缩放食材/调料用量。
func ScaleRecipeItems(items []RecipeItem, baseServings, targetServings int) []RecipeItem {
	if baseServings <= 0 {
		baseServings = 1
	}
	if targetServings <= 0 {
		targetServings = baseServings
	}
	ratio := float64(targetServings) / float64(baseServings)
	out := make([]RecipeItem, len(items))
	for i, item := range items {
		out[i] = item
		out[i].Quantity = math.Round(item.Quantity*ratio*1000) / 1000
	}
	return out
}

// RecipeCost 计算菜谱总成本（按目标份数缩放）。
func RecipeCost(items []RecipeItem, baseServings, targetServings int) float64 {
	scaled := ScaleRecipeItems(items, baseServings, targetServings)
	total := 0.0
	for _, item := range scaled {
		total += item.Quantity * item.Price
	}
	return math.Round(total*100) / 100
}

// fillGraphKeys 用节点 ID 回填边和用量的 node_key，供前端与耗时计算使用。
func fillGraphKeys(nodes []RecipeNode, edges []RecipeEdge, items []RecipeItem) {
	keyByID := make(map[int64]string, len(nodes))
	for _, n := range nodes {
		keyByID[n.ID] = n.NodeKey
	}
	for i := range edges {
		if edges[i].FromNodeKey == "" {
			edges[i].FromNodeKey = keyByID[edges[i].FromNodeID]
		}
		if edges[i].ToNodeKey == "" {
			edges[i].ToNodeKey = keyByID[edges[i].ToNodeID]
		}
	}
	for i := range items {
		if items[i].NodeKey == "" && items[i].NodeID != nil {
			items[i].NodeKey = keyByID[*items[i].NodeID]
		}
	}
}

func nodeDurationSeconds(n *RecipeNode) int {
	if n == nil {
		return 0
	}
	cfg := n.Config
	if cfg == nil {
		return 0
	}
	if v, ok := configInt(cfg, "duration_seconds"); ok && v > 0 {
		return v
	}
	maxV, _ := configInt(cfg, "duration_max_seconds")
	minV, _ := configInt(cfg, "duration_min_seconds")
	if maxV > 0 {
		return maxV
	}
	return minV
}

func configInt(cfg map[string]any, key string) (int, bool) {
	v, ok := cfg[key]
	if !ok {
		return 0, false
	}
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	case json.Number:
		i, err := n.Int64()
		return int(i), err == nil
	default:
		return 0, false
	}
}

func startKey(byKey map[string]*RecipeNode) string {
	for key, n := range byKey {
		if n.NodeType == NodeStart {
			return key
		}
	}
	return ""
}

func endKey(byKey map[string]*RecipeNode) string {
	for key, n := range byKey {
		if n.NodeType == NodeEnd {
			return key
		}
	}
	return ""
}

func hasCycle(adj map[string][]string) bool {
	state := make(map[string]int)
	var visit func(string) bool
	visit = func(node string) bool {
		switch state[node] {
		case 1:
			return true
		case 2:
			return false
		}
		state[node] = 1
		for _, next := range adj[node] {
			if visit(next) {
				return true
			}
		}
		state[node] = 2
		return false
	}
	for node := range adj {
		if visit(node) {
			return true
		}
	}
	return false
}

func traverse(adj map[string][]string, start string) map[string]bool {
	seen := map[string]bool{}
	var walk func(string)
	walk = func(node string) {
		if node == "" || seen[node] {
			return
		}
		seen[node] = true
		for _, next := range adj[node] {
			walk(next)
		}
	}
	walk(start)
	return seen
}

func reverseAdj(edges []RecipeEdge, node string) []string {
	var result []string
	for _, e := range edges {
		edgeType := e.EdgeType
		if edgeType == "" {
			edgeType = EdgeFlow
		}
		if (edgeType == EdgeFlow || edgeType == EdgeSubflow) && e.ToNodeKey == node {
			result = append(result, e.FromNodeKey)
		}
	}
	return result
}

func graphWarning(nodes []RecipeNode) []string {
	return nil
}
