package food

import (
	"context"
	"encoding/json"
	"strings"
)

// ---------- 菜谱分类 ----------

func (s *Service) ListRecipeCategories(ctx context.Context, includeDeleted bool) ([]RecipeCategory, error) {
	return s.repo.ListRecipeCategories(ctx, includeDeleted)
}

func (s *Service) CreateRecipeCategory(ctx context.Context, req *CategoryReq) (*RecipeCategory, error) {
	if strings.TrimSpace(req.Name) == "" {
		return nil, newFoodErrorDetail(ErrParam, "分类名称不能为空")
	}
	return s.repo.CreateRecipeCategory(ctx, &RecipeCategory{ParentID: req.ParentID, Name: req.Name, SortOrder: req.SortOrder})
}

func (s *Service) UpdateRecipeCategory(ctx context.Context, id int64, req *CategoryReq) (*RecipeCategory, error) {
	existing, err := s.repo.GetRecipeCategory(ctx, id)
	if err != nil {
		if isNotFound(err) {
			return nil, newFoodErrorDetail(ErrParam, "菜谱分类不存在")
		}
		return nil, err
	}
	if strings.TrimSpace(req.Name) != "" {
		existing.Name = req.Name
	}
	existing.ParentID = req.ParentID
	existing.SortOrder = req.SortOrder
	if err := s.repo.UpdateRecipeCategory(ctx, id, existing); err != nil {
		return nil, err
	}
	return s.repo.GetRecipeCategory(ctx, id)
}

func (s *Service) DeleteRecipeCategory(ctx context.Context, id int64) error {
	count, err := s.repo.CountRecipesByCategory(ctx, id)
	if err != nil {
		return err
	}
	if count > 0 {
		return newFoodErrorDetail(ErrParam, "分类下仍有菜谱，不能删除")
	}
	if err := s.repo.DeleteRecipeCategory(ctx, id); err != nil {
		if isNotFound(err) {
			return newFoodErrorDetail(ErrParam, "菜谱分类不存在")
		}
		return err
	}
	return nil
}

// ---------- 菜谱 ----------

func (s *Service) ListRecipes(ctx context.Context, req *ListRecipesReq) ([]Recipe, bool, int, error) {
	return s.repo.ListRecipes(ctx, req)
}

func (s *Service) GetRecipe(ctx context.Context, id int64) (*Recipe, error) {
	item, err := s.repo.GetRecipe(ctx, id)
	if isNotFound(err) {
		return nil, newFoodErrorDetail(ErrParam, "菜谱不存在")
	}
	return item, err
}

func (s *Service) CreateRecipe(ctx context.Context, req *CreateRecipeReq, actor string) (*Recipe, error) {
	if strings.TrimSpace(req.Name) == "" {
		return nil, newFoodErrorDetail(ErrParam, "菜谱名称不能为空")
	}
	baseServings := req.BaseServings
	if baseServings <= 0 {
		baseServings = 1
	}
	status := req.Status
	if status == "" {
		status = RecipeDraft
	}
	if !validRecipeStatuses[status] {
		return nil, newFoodErrorDetail(ErrParam, "菜谱状态非法")
	}
	if req.CategoryID != nil {
		if _, err := s.repo.GetRecipeCategory(ctx, *req.CategoryID); err != nil {
			return nil, newFoodErrorDetail(ErrParam, "菜谱分类不存在")
		}
	}
	if req.SourceRecipeID != nil {
		if _, err := s.repo.GetRecipe(ctx, *req.SourceRecipeID); err != nil {
			return nil, newFoodErrorDetail(ErrParam, "来源菜谱不存在")
		}
	}
	item := &Recipe{
		Name: req.Name, CategoryID: req.CategoryID, Description: req.Description,
		BaseServings: baseServings, Status: status, IsTemplate: req.IsTemplate,
		SourceRecipeID: req.SourceRecipeID, Owner: actor, CreatedBy: actor, UpdatedBy: actor,
	}
	return s.repo.CreateRecipe(ctx, item)
}

func (s *Service) UpdateRecipe(ctx context.Context, id int64, req *UpdateRecipeReq, actor string) (*Recipe, error) {
	item, err := s.GetRecipe(ctx, id)
	if err != nil {
		return nil, err
	}
	if req.Name != nil {
		if strings.TrimSpace(*req.Name) == "" {
			return nil, newFoodErrorDetail(ErrParam, "菜谱名称不能为空")
		}
		item.Name = *req.Name
	}
	if req.CategoryID != nil {
		item.CategoryID = req.CategoryID
	}
	if req.Description != nil {
		item.Description = *req.Description
	}
	if req.BaseServings != nil {
		if *req.BaseServings <= 0 {
			return nil, newFoodErrorDetail(ErrParam, "基准份数必须大于 0")
		}
		item.BaseServings = *req.BaseServings
	}
	if req.Status != nil {
		if !validRecipeStatuses[*req.Status] {
			return nil, newFoodErrorDetail(ErrParam, "菜谱状态非法")
		}
		item.Status = *req.Status
	}
	if req.IsTemplate != nil {
		item.IsTemplate = *req.IsTemplate
	}
	item.UpdatedBy = actor
	if err := s.repo.UpdateRecipe(ctx, item); err != nil {
		if isNotFound(err) {
			return nil, newFoodErrorDetail(ErrParam, "菜谱不存在")
		}
		return nil, err
	}
	return s.GetRecipe(ctx, id)
}

func (s *Service) DeleteRecipe(ctx context.Context, id int64) error {
	if err := s.repo.DeleteRecipe(ctx, id); err != nil {
		if isNotFound(err) {
			return newFoodErrorDetail(ErrParam, "菜谱不存在")
		}
		return err
	}
	return nil
}

func (s *Service) SaveRecipeGraph(ctx context.Context, id int64, req *SaveRecipeGraphReq, actor string) (*RecipeGraphResp, error) {
	recipe, err := s.GetRecipe(ctx, id)
	if err != nil {
		return nil, err
	}
	nodes := make([]RecipeNode, 0, len(req.Nodes))
	for _, item := range req.Nodes {
		config := item.Config
		if config == nil {
			config = map[string]any{}
		}
		nodes = append(nodes, RecipeNode{
			NodeKey: item.NodeKey, NodeType: item.NodeType, RefID: item.RefID, Name: item.Name,
			X: item.X, Y: item.Y, Config: config, SortOrder: item.SortOrder,
		})
	}
	edges := make([]RecipeEdge, 0, len(req.Edges))
	for _, item := range req.Edges {
		edgeType := item.EdgeType
		if edgeType == "" {
			edgeType = EdgeFlow
		}
		edges = append(edges, RecipeEdge{
			FromNodeKey: item.FromNodeKey, ToNodeKey: item.ToNodeKey, EdgeType: edgeType,
			Label: item.Label, SortOrder: item.SortOrder,
		})
	}
	items := make([]RecipeItem, 0, len(req.Items))
	for _, item := range req.Items {
		items = append(items, RecipeItem{
			NodeKey: item.NodeKey, ItemID: item.ItemID, Quantity: item.Quantity,
			Unit: item.Unit, Price: item.Price, Note: item.Note,
		})
	}
	if err := s.enrichGraph(ctx, nodes, edges, items); err != nil {
		return nil, err
	}
	if err := ValidateRecipeGraph(nodes, edges); err != nil {
		return nil, err
	}
	total, _, err := CalculateRecipeDuration(nodes, edges)
	if err != nil {
		return nil, err
	}
	cost := RecipeCost(items, recipe.BaseServings, recipe.BaseServings)
	if err := s.repo.ReplaceRecipeGraph(ctx, id, nodes, edges, items); err != nil {
		return nil, err
	}
	if err := s.repo.UpdateRecipeTotals(ctx, id, total, cost); err != nil {
		return nil, err
	}
	recipe.UpdatedBy = actor
	return s.GetRecipeGraph(ctx, id)
}

func (s *Service) GetRecipeGraph(ctx context.Context, id int64) (*RecipeGraphResp, error) {
	recipe, err := s.GetRecipe(ctx, id)
	if err != nil {
		return nil, err
	}
	nodes, edges, items := recipe.Nodes, recipe.Edges, recipe.Items
	fillGraphKeys(nodes, edges, items)
	if err := s.enrichGraph(ctx, nodes, edges, items); err != nil {
		return nil, err
	}
	warnings := graphWarning(nodes)
	total, path, calcErr := CalculateRecipeDuration(nodes, edges)
	if calcErr != nil && len(nodes) > 0 {
		warnings = append(warnings, calcErr.Error())
	}
	return &RecipeGraphResp{
		Recipe: *recipe, Nodes: nodes, Edges: edges, Items: items,
		TotalDurationSecs: total, CriticalPath: path, Warnings: warnings,
	}, nil
}

func (s *Service) CopyRecipe(ctx context.Context, id int64, actor string) (*Recipe, error) {
	source, err := s.GetRecipe(ctx, id)
	if err != nil {
		return nil, err
	}
	copied, err := s.repo.CreateRecipe(ctx, &Recipe{
		Name: source.Name + " 副本", CategoryID: source.CategoryID, Description: source.Description,
		BaseServings: source.BaseServings, Status: RecipeDraft, IsTemplate: false,
		SourceRecipeID: &source.ID, Owner: actor, CreatedBy: actor, UpdatedBy: actor,
	})
	if err != nil {
		return nil, err
	}
	nodes := make([]RecipeNode, len(source.Nodes))
	copy(nodes, source.Nodes)
	edges := make([]RecipeEdge, len(source.Edges))
	copy(edges, source.Edges)
	for i := range edges {
		for _, node := range source.Nodes {
			if node.ID == edges[i].FromNodeID {
				edges[i].FromNodeKey = node.NodeKey
			}
			if node.ID == edges[i].ToNodeID {
				edges[i].ToNodeKey = node.NodeKey
			}
		}
	}
	items := make([]RecipeItem, len(source.Items))
	copy(items, source.Items)
	for i := range items {
		if items[i].NodeID != nil {
			for _, node := range source.Nodes {
				if node.ID == *items[i].NodeID {
					items[i].NodeKey = node.NodeKey
					break
				}
			}
		}
	}
	if err := s.repo.ReplaceRecipeGraph(ctx, copied.ID, nodes, edges, items); err != nil {
		return nil, err
	}
	if err := s.repo.UpdateRecipeTotals(ctx, copied.ID, source.TotalDurationSeconds, source.TotalCost); err != nil {
		return nil, err
	}
	return s.GetRecipe(ctx, copied.ID)
}

// ---------- 菜谱版本 ----------

func (s *Service) PublishRecipe(ctx context.Context, id int64, note, actor string) (*RecipeVersion, error) {
	graph, err := s.GetRecipeGraph(ctx, id)
	if err != nil {
		return nil, err
	}
	graph.Recipe.TotalDurationSeconds = graph.TotalDurationSecs
	graph.Recipe.TotalCost = RecipeCost(graph.Items, graph.Recipe.BaseServings, graph.Recipe.BaseServings)
	if err := s.repo.UpdateRecipeTotals(ctx, id, graph.Recipe.TotalDurationSeconds, graph.Recipe.TotalCost); err != nil {
		return nil, err
	}
	snapshot := buildRecipeSnapshot(graph.Recipe, graph.Nodes, graph.Edges, graph.Items)
	raw, err := json.Marshal(snapshot)
	if err != nil {
		return nil, err
	}
	versionNo := graph.Recipe.VersionNo
	if versionNo < 1 {
		versionNo = 1
	}
	version, err := s.repo.CreateRecipeVersion(ctx, &RecipeVersion{
		RecipeID: id, VersionNo: versionNo, Snapshot: raw, Note: note, CreatedBy: actor,
	})
	if err != nil {
		return nil, err
	}
	if err := s.repo.SetRecipePublished(ctx, id, versionNo+1, actor); err != nil {
		return nil, err
	}
	return version, nil
}

func (s *Service) ListRecipeVersions(ctx context.Context, id int64) ([]RecipeVersion, error) {
	if _, err := s.GetRecipe(ctx, id); err != nil {
		return nil, err
	}
	return s.repo.ListRecipeVersions(ctx, id)
}

func (s *Service) GetRecipeVersion(ctx context.Context, id int64, versionNo int) (*RecipeVersion, error) {
	if _, err := s.GetRecipe(ctx, id); err != nil {
		return nil, err
	}
	version, err := s.repo.GetRecipeVersion(ctx, id, versionNo)
	if isNotFound(err) {
		return nil, newFoodErrorDetail(ErrParam, "菜谱版本不存在")
	}
	return version, err
}

func (s *Service) RestoreRecipeVersion(ctx context.Context, id int64, versionNo int, actor string) (*RecipeGraphResp, error) {
	version, err := s.GetRecipeVersion(ctx, id, versionNo)
	if err != nil {
		return nil, err
	}
	var snapshot RecipeSnapshot
	if err := json.Unmarshal(version.Snapshot, &snapshot); err != nil {
		return nil, newFoodErrorDetail(ErrParam, "菜谱版本快照损坏")
	}
	recipe, err := s.GetRecipe(ctx, id)
	if err != nil {
		return nil, err
	}
	meta := snapshot.Recipe
	recipe.Name = meta.Name
	recipe.CategoryID = meta.CategoryID
	recipe.Description = meta.Description
	recipe.BaseServings = meta.BaseServings
	recipe.IsTemplate = meta.IsTemplate
	recipe.SourceRecipeID = meta.SourceRecipeID
	recipe.UpdatedBy = actor
	if recipe.BaseServings <= 0 {
		recipe.BaseServings = 1
	}
	if err := s.repo.UpdateRecipe(ctx, recipe); err != nil {
		return nil, err
	}
	if err := s.repo.ReplaceRecipeGraph(ctx, id, snapshot.Nodes, snapshot.Edges, snapshot.Items); err != nil {
		return nil, err
	}
	total, _, calcErr := CalculateRecipeDuration(snapshot.Nodes, snapshot.Edges)
	if calcErr != nil {
		total = meta.TotalDurationSeconds
	}
	cost := RecipeCost(snapshot.Items, recipe.BaseServings, recipe.BaseServings)
	if err := s.repo.UpdateRecipeTotals(ctx, id, total, cost); err != nil {
		return nil, err
	}
	if err := s.repo.SetRecipeDraft(ctx, id, actor); err != nil {
		return nil, err
	}
	return s.GetRecipeGraph(ctx, id)
}

func buildRecipeSnapshot(recipe Recipe, nodes []RecipeNode, edges []RecipeEdge, items []RecipeItem) *RecipeSnapshot {
	keyByID := make(map[int64]string, len(nodes))
	for _, node := range nodes {
		keyByID[node.ID] = node.NodeKey
	}
	snap := &RecipeSnapshot{
		Recipe: RecipeSnapshotMeta{
			Name: recipe.Name, CategoryID: recipe.CategoryID, Description: recipe.Description,
			BaseServings: recipe.BaseServings, IsTemplate: recipe.IsTemplate, SourceRecipeID: recipe.SourceRecipeID,
			TotalDurationSeconds: recipe.TotalDurationSeconds, TotalCost: recipe.TotalCost,
		},
		Nodes: make([]RecipeNode, len(nodes)),
		Edges: make([]RecipeEdge, len(edges)),
		Items: make([]RecipeItem, len(items)),
	}
	copy(snap.Nodes, nodes)
	copy(snap.Edges, edges)
	copy(snap.Items, items)
	for i := range snap.Edges {
		snap.Edges[i].FromNodeKey = keyByID[snap.Edges[i].FromNodeID]
		snap.Edges[i].ToNodeKey = keyByID[snap.Edges[i].ToNodeID]
	}
	for i := range snap.Items {
		if snap.Items[i].NodeID != nil {
			snap.Items[i].NodeKey = keyByID[*snap.Items[i].NodeID]
		}
	}
	return snap
}

// ScaleRecipe 按目标份数返回缩放后的用量与成本。
func (s *Service) ScaleRecipe(ctx context.Context, id int64, targetServings int) (*RecipeScaleResp, error) {
	recipe, err := s.GetRecipe(ctx, id)
	if err != nil {
		return nil, err
	}
	if targetServings <= 0 {
		targetServings = recipe.BaseServings
	}
	if targetServings > 100 {
		return nil, newFoodErrorDetail(ErrParam, "份数不能超过 100")
	}
	if err := s.enrichGraph(ctx, recipe.Nodes, recipe.Edges, recipe.Items); err != nil {
		return nil, err
	}
	return &RecipeScaleResp{
		RecipeID: recipe.ID, BaseServings: recipe.BaseServings, TargetServings: targetServings,
		Items:     ScaleRecipeItems(recipe.Items, recipe.BaseServings, targetServings),
		TotalCost: RecipeCost(recipe.Items, recipe.BaseServings, targetServings),
	}, nil
}

// ---------- 厨具 ----------

func (s *Service) ListUtensilCategories(ctx context.Context, includeDeleted bool) ([]UtensilCategory, error) {
	return s.repo.ListUtensilCategories(ctx, includeDeleted)
}

func (s *Service) CreateUtensilCategory(ctx context.Context, req *CategoryReq) (*UtensilCategory, error) {
	if strings.TrimSpace(req.Name) == "" {
		return nil, newFoodErrorDetail(ErrParam, "分类名称不能为空")
	}
	return s.repo.CreateUtensilCategory(ctx, &UtensilCategory{ParentID: req.ParentID, Name: req.Name, SortOrder: req.SortOrder})
}

func (s *Service) UpdateUtensilCategory(ctx context.Context, id int64, req *CategoryReq) (*UtensilCategory, error) {
	if strings.TrimSpace(req.Name) == "" {
		return nil, newFoodErrorDetail(ErrParam, "分类名称不能为空")
	}
	c := &UtensilCategory{ParentID: req.ParentID, Name: req.Name, SortOrder: req.SortOrder}
	if err := s.repo.UpdateUtensilCategory(ctx, id, c); err != nil {
		if isNotFound(err) {
			return nil, newFoodError(ErrCategoryNotFound)
		}
		return nil, err
	}
	c.ID = id
	return c, nil
}

func (s *Service) DeleteUtensilCategory(ctx context.Context, id int64) error {
	if err := s.repo.DeleteUtensilCategory(ctx, id); err != nil {
		if isNotFound(err) {
			return newFoodError(ErrCategoryNotFound)
		}
		return err
	}
	return nil
}

func (s *Service) ListUtensils(ctx context.Context, categoryID int64, keyword string) ([]Utensil, error) {
	return s.repo.ListUtensils(ctx, categoryID, keyword)
}

func (s *Service) CreateUtensil(ctx context.Context, req *CreateUtensilReq) (*Utensil, error) {
	if strings.TrimSpace(req.Name) == "" {
		return nil, newFoodErrorDetail(ErrParam, "厨具名称不能为空")
	}
	if req.Capacity != nil && *req.Capacity < 0 {
		return nil, newFoodErrorDetail(ErrParam, "容量不能为负数")
	}
	return s.repo.CreateUtensil(ctx, &Utensil{
		CategoryID: req.CategoryID, Name: req.Name, Capacity: req.Capacity, Unit: req.Unit, Note: req.Note,
	})
}

func (s *Service) UpdateUtensil(ctx context.Context, id int64, req *CreateUtensilReq) (*Utensil, error) {
	if strings.TrimSpace(req.Name) == "" {
		return nil, newFoodErrorDetail(ErrParam, "厨具名称不能为空")
	}
	if req.Capacity != nil && *req.Capacity < 0 {
		return nil, newFoodErrorDetail(ErrParam, "容量不能为负数")
	}
	u := &Utensil{CategoryID: req.CategoryID, Name: req.Name, Capacity: req.Capacity, Unit: req.Unit, Note: req.Note}
	if err := s.repo.UpdateUtensil(ctx, id, u); err != nil {
		if isNotFound(err) {
			return nil, newFoodError(ErrUtensilNotFound)
		}
		return nil, err
	}
	u.ID = id
	return u, nil
}

func (s *Service) DeleteUtensil(ctx context.Context, id int64) error {
	if err := s.repo.DeleteUtensil(ctx, id); err != nil {
		if isNotFound(err) {
			return newFoodError(ErrUtensilNotFound)
		}
		return err
	}
	return nil
}

func (s *Service) ListUtensilFunctions(ctx context.Context, utensilID int64) ([]UtensilFunction, error) {
	return s.repo.ListUtensilFunctions(ctx, utensilID)
}

func (s *Service) CreateUtensilFunction(ctx context.Context, utensilID int64, req *CreateUtensilFunctionReq) (*UtensilFunction, error) {
	if strings.TrimSpace(req.Name) == "" {
		return nil, newFoodErrorDetail(ErrParam, "功能名称不能为空")
	}
	mode := req.DurationMode
	if mode == "" {
		mode = "exact"
	}
	if mode != "exact" && mode != "range" {
		return nil, newFoodErrorDetail(ErrParam, "duration_mode 应为 exact/range")
	}
	if req.DurationMinSeconds < 0 || req.DurationMaxSeconds < 0 {
		return nil, newFoodErrorDetail(ErrParam, "时间不能为负数")
	}
	if mode == "exact" && req.DurationMinSeconds <= 0 {
		return nil, newFoodErrorDetail(ErrParam, "精确时间必须大于 0")
	}
	if mode == "range" {
		if req.DurationMaxSeconds <= 0 {
			return nil, newFoodErrorDetail(ErrParam, "范围时间最大值必须大于 0")
		}
		if req.DurationMaxSeconds < req.DurationMinSeconds {
			return nil, newFoodErrorDetail(ErrParam, "范围最大值不能小于最小值")
		}
	}
	return s.repo.CreateUtensilFunction(ctx, &UtensilFunction{
		UtensilID: utensilID, Name: req.Name, DurationMode: mode,
		DurationMinSeconds: req.DurationMinSeconds, DurationMaxSeconds: req.DurationMaxSeconds, Note: req.Note,
	})
}

func (s *Service) UpdateUtensilFunction(ctx context.Context, id int64, req *CreateUtensilFunctionReq) (*UtensilFunction, error) {
	if strings.TrimSpace(req.Name) == "" {
		return nil, newFoodErrorDetail(ErrParam, "功能名称不能为空")
	}
	mode := req.DurationMode
	if mode == "" {
		mode = "exact"
	}
	if mode != "exact" && mode != "range" {
		return nil, newFoodErrorDetail(ErrParam, "duration_mode 应为 exact/range")
	}
	if req.DurationMinSeconds < 0 || req.DurationMaxSeconds < 0 {
		return nil, newFoodErrorDetail(ErrParam, "时间不能为负数")
	}
	if mode == "exact" && req.DurationMinSeconds <= 0 {
		return nil, newFoodErrorDetail(ErrParam, "精确时间必须大于 0")
	}
	if mode == "range" {
		if req.DurationMaxSeconds <= 0 {
			return nil, newFoodErrorDetail(ErrParam, "范围时间最大值必须大于 0")
		}
		if req.DurationMaxSeconds < req.DurationMinSeconds {
			return nil, newFoodErrorDetail(ErrParam, "范围最大值不能小于最小值")
		}
	}
	f := &UtensilFunction{Name: req.Name, DurationMode: mode,
		DurationMinSeconds: req.DurationMinSeconds, DurationMaxSeconds: req.DurationMaxSeconds, Note: req.Note}
	if err := s.repo.UpdateUtensilFunction(ctx, id, f); err != nil {
		if isNotFound(err) {
			return nil, newFoodError(ErrUtensilFuncNotFound)
		}
		return nil, err
	}
	f.ID = id
	return f, nil
}

func (s *Service) DeleteUtensilFunction(ctx context.Context, id int64) error {
	if err := s.repo.DeleteUtensilFunction(ctx, id); err != nil {
		if isNotFound(err) {
			return newFoodError(ErrUtensilFuncNotFound)
		}
		return err
	}
	return nil
}

// ---------- 食材/调料 ----------

func (s *Service) ListItemCategories(ctx context.Context, kind string) ([]ItemCategory, error) {
	return s.repo.ListItemCategories(ctx, kind)
}

func (s *Service) CreateItemCategory(ctx context.Context, req *CategoryReq, kind string) (*ItemCategory, error) {
	if strings.TrimSpace(req.Name) == "" {
		return nil, newFoodErrorDetail(ErrParam, "分类名称不能为空")
	}
	if kind == "" {
		kind = "ingredient"
	}
	if kind != "ingredient" && kind != "seasoning" {
		return nil, newFoodErrorDetail(ErrParam, "kind 应为 ingredient/seasoning")
	}
	return s.repo.CreateItemCategory(ctx, &ItemCategory{ParentID: req.ParentID, Kind: kind, Name: req.Name, SortOrder: req.SortOrder})
}

func (s *Service) UpdateItemCategory(ctx context.Context, id int64, req *CategoryReq, kind string) (*ItemCategory, error) {
	if strings.TrimSpace(req.Name) == "" {
		return nil, newFoodErrorDetail(ErrParam, "分类名称不能为空")
	}
	if kind == "" {
		kind = "ingredient"
	}
	if kind != "ingredient" && kind != "seasoning" {
		return nil, newFoodErrorDetail(ErrParam, "kind 应为 ingredient/seasoning")
	}
	c := &ItemCategory{ParentID: req.ParentID, Kind: kind, Name: req.Name, SortOrder: req.SortOrder}
	if err := s.repo.UpdateItemCategory(ctx, id, c); err != nil {
		if isNotFound(err) {
			return nil, newFoodError(ErrCategoryNotFound)
		}
		return nil, err
	}
	c.ID = id
	return c, nil
}

func (s *Service) DeleteItemCategory(ctx context.Context, id int64) error {
	if err := s.repo.DeleteItemCategory(ctx, id); err != nil {
		if isNotFound(err) {
			return newFoodError(ErrCategoryNotFound)
		}
		return err
	}
	return nil
}

func (s *Service) ListItems(ctx context.Context, kind string, categoryID int64, keyword string) ([]Item, error) {
	return s.repo.ListItems(ctx, kind, categoryID, keyword)
}

func (s *Service) CreateItem(ctx context.Context, req *CreateItemReq) (*Item, error) {
	if strings.TrimSpace(req.Name) == "" {
		return nil, newFoodErrorDetail(ErrParam, "食材/调料名称不能为空")
	}
	kind := req.Kind
	if kind == "" {
		kind = "ingredient"
	}
	if kind != "ingredient" && kind != "seasoning" {
		return nil, newFoodErrorDetail(ErrParam, "kind 应为 ingredient/seasoning")
	}
	if req.DefaultPrice < 0 {
		return nil, newFoodErrorDetail(ErrParam, "默认价格不能为负数")
	}
	return s.repo.CreateItem(ctx, &Item{
		CategoryID: req.CategoryID, Kind: kind, Name: req.Name, Unit: req.Unit,
		DefaultPrice: req.DefaultPrice, ShopcheckerProductID: req.ShopcheckerProductID, Note: req.Note,
	})
}

func (s *Service) UpdateItem(ctx context.Context, id int64, req *CreateItemReq) (*Item, error) {
	if strings.TrimSpace(req.Name) == "" {
		return nil, newFoodErrorDetail(ErrParam, "食材/调料名称不能为空")
	}
	kind := req.Kind
	if kind == "" {
		kind = "ingredient"
	}
	if kind != "ingredient" && kind != "seasoning" {
		return nil, newFoodErrorDetail(ErrParam, "kind 应为 ingredient/seasoning")
	}
	if req.DefaultPrice < 0 {
		return nil, newFoodErrorDetail(ErrParam, "默认价格不能为负数")
	}
	it := &Item{
		CategoryID: req.CategoryID, Kind: kind, Name: req.Name, Unit: req.Unit,
		DefaultPrice: req.DefaultPrice, ShopcheckerProductID: req.ShopcheckerProductID, Note: req.Note,
	}
	if err := s.repo.UpdateItem(ctx, id, it); err != nil {
		if isNotFound(err) {
			return nil, newFoodError(ErrItemNotFound)
		}
		return nil, err
	}
	it.ID = id
	return it, nil
}

func (s *Service) DeleteItem(ctx context.Context, id int64) error {
	if err := s.repo.DeleteItem(ctx, id); err != nil {
		if isNotFound(err) {
			return newFoodError(ErrItemNotFound)
		}
		return err
	}
	return nil
}

func (s *Service) ListItemPrices(ctx context.Context, itemID int64, limit int) ([]ItemPrice, error) {
	if _, err := s.repo.GetItem(ctx, itemID); err != nil {
		if isNotFound(err) {
			return nil, newFoodErrorDetail(ErrParam, "食材/调料不存在")
		}
		return nil, err
	}
	return s.repo.ListItemPrices(ctx, itemID, limit)
}

func (s *Service) CreateItemPrice(ctx context.Context, itemID int64, req *CreateItemPriceReq) (*ItemPrice, error) {
	if _, err := s.repo.GetItem(ctx, itemID); err != nil {
		if isNotFound(err) {
			return nil, newFoodErrorDetail(ErrParam, "食材/调料不存在")
		}
		return nil, err
	}
	if req.Price < 0 {
		return nil, newFoodErrorDetail(ErrParam, "价格不能为负数")
	}
	source := req.Source
	if source == "" {
		source = "manual"
	}
	return s.repo.CreateItemPrice(ctx, &ItemPrice{ItemID: itemID, Price: req.Price, Source: source, Note: req.Note})
}

// ---------- 内部 ----------

func (s *Service) enrichGraph(ctx context.Context, nodes []RecipeNode, edges []RecipeEdge, items []RecipeItem) error {
	for i := range nodes {
		node := &nodes[i]
		if node.Config == nil {
			node.Config = map[string]any{}
		}
		switch node.NodeType {
		case NodeStep:
			if fnID, ok := configInt64(node.Config, "function_id"); ok && fnID > 0 {
				fn, err := s.repo.GetUtensilFunction(ctx, fnID)
				if err != nil {
					return newFoodErrorDetail(ErrParam, "厨具功能不存在")
				}
				fillDurationConfig(node.Config, fn)
			}
		case NodeSubrecipe:
			if node.RefID != nil {
				child, err := s.repo.GetRecipe(ctx, *node.RefID)
				if err != nil {
					return newFoodErrorDetail(ErrParam, "子菜谱不存在")
				}
				if _, ok := configInt(node.Config, "duration_seconds"); !ok {
					node.Config["duration_seconds"] = child.TotalDurationSeconds
				}
			}
		}
	}
	for i := range items {
		item := &items[i]
		foodItem, err := s.repo.GetItem(ctx, item.ItemID)
		if err != nil {
			return newFoodErrorDetail(ErrParam, "食材/调料不存在")
		}
		if item.Unit == "" {
			item.Unit = foodItem.Unit
		}
		if item.Price == 0 {
			item.Price = foodItem.DefaultPrice
		}
	}
	return nil
}

func fillDurationConfig(cfg map[string]any, fn *UtensilFunction) {
	if cfg == nil {
		return
	}
	if v, ok := configInt(cfg, "duration_seconds"); ok && v > 0 {
		return
	}
	if fn.DurationMode == "range" {
		cfg["duration_mode"] = "range"
		cfg["duration_min_seconds"] = fn.DurationMinSeconds
		cfg["duration_max_seconds"] = fn.DurationMaxSeconds
		cfg["duration_seconds"] = fn.DurationMaxSeconds
		return
	}
	cfg["duration_mode"] = "exact"
	cfg["duration_seconds"] = fn.DurationMinSeconds
}

func configInt64(cfg map[string]any, key string) (int64, bool) {
	v, ok := cfg[key]
	if !ok {
		return 0, false
	}
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int64:
		return n, true
	case float64:
		return int64(n), true
	default:
		return 0, false
	}
}
