package food

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"github.com/Allinost/go-backend-core/internal/pkg/dbutil"
)

const (
	tableRecipeCategory  = "zzz_food_recipe_category"
	tableRecipe          = "zzz_food_recipe"
	tableRecipeNode      = "zzz_food_recipe_node"
	tableRecipeEdge      = "zzz_food_recipe_edge"
	tableRecipeItem      = "zzz_food_recipe_item"
	tableRecipeVersion   = "zzz_food_recipe_version"
	tableUtensilCategory = "zzz_food_utensil_category"
	tableUtensil         = "zzz_food_utensil"
	tableUtensilFunction = "zzz_food_utensil_function"
	tableItemCategory    = "zzz_food_item_category"
	tableFoodItem        = "zzz_food_item"
	tableFoodItemPrice   = "zzz_food_item_price"

	recipeColumns = `id, name, category_id, COALESCE(description, ''), base_servings, status, is_template,
		source_recipe_id, total_duration_seconds, total_cost, COALESCE(owner, ''), version_no,
		deleted, deleted_at, COALESCE(created_by, ''), COALESCE(updated_by, ''), created_at, updated_at`
)

// ---------- 菜谱分类 ----------

func (r *Repository) ListRecipeCategories(ctx context.Context, includeDeleted bool) ([]RecipeCategory, error) {
	where := "1=1"
	if !includeDeleted {
		where = "deleted = false"
	}
	rows, err := r.query(ctx, `SELECT id, parent_id, name, sort_order, deleted, deleted_at, created_at, updated_at
		FROM `+tableRecipeCategory+` WHERE `+where+` ORDER BY parent_id NULLS FIRST, sort_order, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []RecipeCategory
	for rows.Next() {
		var c RecipeCategory
		var parent sql.NullInt64
		var deletedAt sql.NullTime
		if err := rows.Scan(&c.ID, &parent, &c.Name, &c.SortOrder, &c.Deleted, &deletedAt, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		if parent.Valid {
			c.ParentID = &parent.Int64
		}
		if deletedAt.Valid {
			c.DeletedAt = &deletedAt.Time
		}
		items = append(items, c)
	}
	return items, rows.Err()
}

func (r *Repository) CreateRecipeCategory(ctx context.Context, c *RecipeCategory) (*RecipeCategory, error) {
	var id int64
	err := r.queryRow(ctx, `INSERT INTO `+tableRecipeCategory+` (parent_id, name, sort_order) VALUES (?, ?, ?) RETURNING id`,
		c.ParentID, c.Name, c.SortOrder).Scan(&id)
	if err != nil {
		return nil, err
	}
	return r.GetRecipeCategory(ctx, id)
}

func (r *Repository) GetRecipeCategory(ctx context.Context, id int64) (*RecipeCategory, error) {
	var c RecipeCategory
	var parent sql.NullInt64
	var deletedAt sql.NullTime
	err := r.queryRow(ctx, `SELECT id, parent_id, name, sort_order, deleted, deleted_at, created_at, updated_at
		FROM `+tableRecipeCategory+` WHERE id = ?`, id).
		Scan(&c.ID, &parent, &c.Name, &c.SortOrder, &c.Deleted, &deletedAt, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if parent.Valid {
		c.ParentID = &parent.Int64
	}
	if deletedAt.Valid {
		c.DeletedAt = &deletedAt.Time
	}
	return &c, nil
}

func (r *Repository) UpdateRecipeCategory(ctx context.Context, id int64, c *RecipeCategory) error {
	res, err := r.exec(ctx, `UPDATE `+tableRecipeCategory+` SET parent_id = ?, name = ?, sort_order = ?, updated_at = now() WHERE id = ? AND deleted = false`,
		c.ParentID, c.Name, c.SortOrder, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) DeleteRecipeCategory(ctx context.Context, id int64) error {
	res, err := r.exec(ctx, `UPDATE `+tableRecipeCategory+` SET deleted = true, deleted_at = now(), updated_at = now() WHERE id = ? AND deleted = false`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// ---------- 菜谱 ----------

func (r *Repository) ListRecipes(ctx context.Context, req *ListRecipesReq) ([]Recipe, bool, int, error) {
	req.Normalize()
	where, args := recipeWhere(req)
	var total int
	if err := r.queryRow(ctx, "SELECT COUNT(*) FROM "+tableRecipe+" WHERE "+where, args...).Scan(&total); err != nil {
		return nil, false, 0, err
	}
	q := "SELECT " + recipeColumns + " FROM " + tableRecipe + " WHERE " + where + " ORDER BY id DESC LIMIT ? OFFSET ?"
	rows, err := r.query(ctx, q, append(args, req.PageSize+1, req.Offset())...)
	if err != nil {
		return nil, false, 0, err
	}
	defer rows.Close()
	items, err := scanRecipes(rows)
	if err != nil {
		return nil, false, 0, err
	}
	hasMore := len(items) > req.PageSize
	if hasMore {
		items = items[:req.PageSize]
	}
	return items, hasMore, total, nil
}

func recipeWhere(req *ListRecipesReq) (string, []any) {
	conditions := []string{}
	args := []any{}
	if !req.IncludeDeleted {
		conditions = append(conditions, "deleted = false")
	}
	if kw := strings.TrimSpace(req.Keyword); kw != "" {
		like := "%" + kw + "%"
		conditions = append(conditions, `(name ILIKE ? OR description ILIKE ?
			OR EXISTS (SELECT 1 FROM zzz_food_recipe_node n WHERE n.recipe_id = zzz_food_recipe.id AND n.name ILIKE ?)
			OR EXISTS (SELECT 1 FROM zzz_food_recipe_item ri JOIN zzz_food_item fi ON fi.id = ri.item_id
				WHERE ri.recipe_id = zzz_food_recipe.id AND fi.name ILIKE ?))`)
		args = append(args, like, like, like, like)
	}
	if req.CategoryID > 0 {
		conditions = append(conditions, "category_id = ?")
		args = append(args, req.CategoryID)
	}
	if req.Status != "" {
		conditions = append(conditions, "status = ?")
		args = append(args, req.Status)
	}
	if req.IsTemplate != nil {
		conditions = append(conditions, "is_template = ?")
		args = append(args, *req.IsTemplate)
	}
	if len(conditions) == 0 {
		return "1=1", args
	}
	return strings.Join(conditions, " AND "), args
}

func scanRecipes(rows *sql.Rows) ([]Recipe, error) {
	var items []Recipe
	for rows.Next() {
		item, err := scanRecipe(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *item)
	}
	return items, rows.Err()
}

func scanRecipe(row rowScanner) (*Recipe, error) {
	var item Recipe
	var categoryID, sourceID sql.NullInt64
	var deletedAt sql.NullTime
	if err := row.Scan(&item.ID, &item.Name, &categoryID, &item.Description, &item.BaseServings, &item.Status,
		&item.IsTemplate, &sourceID, &item.TotalDurationSeconds, &item.TotalCost, &item.Owner, &item.VersionNo,
		&item.Deleted, &deletedAt, &item.CreatedBy, &item.UpdatedBy, &item.CreatedAt, &item.UpdatedAt); err != nil {
		return nil, err
	}
	if categoryID.Valid {
		item.CategoryID = &categoryID.Int64
	}
	if sourceID.Valid {
		item.SourceRecipeID = &sourceID.Int64
	}
	if deletedAt.Valid {
		item.DeletedAt = &deletedAt.Time
	}
	return &item, nil
}

func (r *Repository) GetRecipe(ctx context.Context, id int64) (*Recipe, error) {
	item, err := scanRecipe(r.queryRow(ctx, "SELECT "+recipeColumns+" FROM "+tableRecipe+" WHERE id = ?", id))
	if err != nil {
		return nil, err
	}
	nodes, edges, items, err := r.GetRecipeGraph(ctx, id)
	if err != nil {
		return nil, err
	}
	item.Nodes, item.Edges, item.Items = nodes, edges, items
	return item, nil
}

func (r *Repository) CreateRecipe(ctx context.Context, item *Recipe) (*Recipe, error) {
	var id int64
	err := r.queryRow(ctx, `INSERT INTO `+tableRecipe+`
		(name, category_id, description, base_servings, status, is_template, source_recipe_id, owner, created_by, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		item.Name, item.CategoryID, item.Description, item.BaseServings, item.Status, item.IsTemplate,
		item.SourceRecipeID, item.Owner, item.CreatedBy, item.UpdatedBy).Scan(&id)
	if err != nil {
		return nil, err
	}
	return r.GetRecipe(ctx, id)
}

func (r *Repository) UpdateRecipe(ctx context.Context, item *Recipe) error {
	res, err := r.exec(ctx, `UPDATE `+tableRecipe+`
		SET name = ?, category_id = ?, description = ?, base_servings = ?, status = ?, is_template = ?, updated_by = ?, updated_at = now()
		WHERE id = ? AND deleted = false`,
		item.Name, item.CategoryID, item.Description, item.BaseServings, item.Status, item.IsTemplate, item.UpdatedBy, item.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) DeleteRecipe(ctx context.Context, id int64) error {
	res, err := r.exec(ctx, `UPDATE `+tableRecipe+` SET deleted = true, deleted_at = now(), updated_at = now() WHERE id = ? AND deleted = false`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) GetRecipeGraph(ctx context.Context, recipeID int64) ([]RecipeNode, []RecipeEdge, []RecipeItem, error) {
	nodeRows, err := r.query(ctx, `SELECT id, recipe_id, node_key, node_type, ref_id, name, x, y, config, sort_order
		FROM `+tableRecipeNode+` WHERE recipe_id = ? ORDER BY sort_order, id`, recipeID)
	if err != nil {
		return nil, nil, nil, err
	}
	defer nodeRows.Close()
	var nodes []RecipeNode
	for nodeRows.Next() {
		var n RecipeNode
		var refID sql.NullInt64
		var config []byte
		if err := nodeRows.Scan(&n.ID, &n.RecipeID, &n.NodeKey, &n.NodeType, &refID, &n.Name, &n.X, &n.Y, &config, &n.SortOrder); err != nil {
			return nil, nil, nil, err
		}
		if refID.Valid {
			n.RefID = &refID.Int64
		}
		if len(config) > 0 {
			_ = json.Unmarshal(config, &n.Config)
		}
		nodes = append(nodes, n)
	}
	if err := nodeRows.Err(); err != nil {
		return nil, nil, nil, err
	}

	edgeRows, err := r.query(ctx, `SELECT id, recipe_id, from_node_id, to_node_id, edge_type, COALESCE(label, ''), sort_order
		FROM `+tableRecipeEdge+` WHERE recipe_id = ? ORDER BY sort_order, id`, recipeID)
	if err != nil {
		return nil, nil, nil, err
	}
	defer edgeRows.Close()
	var edges []RecipeEdge
	for edgeRows.Next() {
		var e RecipeEdge
		if err := edgeRows.Scan(&e.ID, &e.RecipeID, &e.FromNodeID, &e.ToNodeID, &e.EdgeType, &e.Label, &e.SortOrder); err != nil {
			return nil, nil, nil, err
		}
		edges = append(edges, e)
	}
	if err := edgeRows.Err(); err != nil {
		return nil, nil, nil, err
	}

	itemRows, err := r.query(ctx, `SELECT id, recipe_id, node_id, item_id, quantity, COALESCE(unit, ''), price, COALESCE(note, '')
		FROM `+tableRecipeItem+` WHERE recipe_id = ? ORDER BY id`, recipeID)
	if err != nil {
		return nil, nil, nil, err
	}
	defer itemRows.Close()
	var items []RecipeItem
	for itemRows.Next() {
		var it RecipeItem
		var nodeID sql.NullInt64
		if err := itemRows.Scan(&it.ID, &it.RecipeID, &nodeID, &it.ItemID, &it.Quantity, &it.Unit, &it.Price, &it.Note); err != nil {
			return nil, nil, nil, err
		}
		if nodeID.Valid {
			it.NodeID = &nodeID.Int64
		}
		items = append(items, it)
	}
	return nodes, edges, items, itemRows.Err()
}

func (r *Repository) ReplaceRecipeGraph(ctx context.Context, recipeID int64, nodes []RecipeNode, edges []RecipeEdge, items []RecipeItem) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, dbutil.Rebind(`DELETE FROM `+tableRecipeEdge+` WHERE recipe_id = ?`), recipeID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, dbutil.Rebind(`DELETE FROM `+tableRecipeItem+` WHERE recipe_id = ?`), recipeID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, dbutil.Rebind(`DELETE FROM `+tableRecipeNode+` WHERE recipe_id = ?`), recipeID); err != nil {
		return err
	}
	nodeIDs := make(map[string]int64, len(nodes))
	for i := range nodes {
		n := &nodes[i]
		config, _ := json.Marshal(n.Config)
		var id int64
		if err := tx.QueryRowContext(ctx, dbutil.Rebind(`INSERT INTO `+tableRecipeNode+`
			(recipe_id, node_key, node_type, ref_id, name, x, y, config, sort_order)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?::jsonb, ?) RETURNING id`),
			recipeID, n.NodeKey, n.NodeType, n.RefID, n.Name, n.X, n.Y, string(config), n.SortOrder).Scan(&id); err != nil {
			return err
		}
		nodeIDs[n.NodeKey] = id
		n.ID = id
		n.RecipeID = recipeID
	}
	for i := range edges {
		e := &edges[i]
		fromID, okFrom := nodeIDs[e.FromNodeKey]
		toID, okTo := nodeIDs[e.ToNodeKey]
		if !okFrom || !okTo {
			continue
		}
		if _, err := tx.ExecContext(ctx, dbutil.Rebind(`INSERT INTO `+tableRecipeEdge+`
			(recipe_id, from_node_id, to_node_id, edge_type, label, sort_order) VALUES (?, ?, ?, ?, ?, ?)`),
			recipeID, fromID, toID, e.EdgeType, e.Label, e.SortOrder); err != nil {
			return err
		}
	}
	for i := range items {
		it := &items[i]
		var nodeID *int64
		if it.NodeKey != "" {
			if id, ok := nodeIDs[it.NodeKey]; ok {
				nodeID = &id
			}
		}
		if _, err := tx.ExecContext(ctx, dbutil.Rebind(`INSERT INTO `+tableRecipeItem+`
			(recipe_id, node_id, item_id, quantity, unit, price, note) VALUES (?, ?, ?, ?, ?, ?, ?)`),
			recipeID, nodeID, it.ItemID, it.Quantity, it.Unit, it.Price, it.Note); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// UpdateRecipeTotals 更新菜谱总耗时/成本。
func (r *Repository) UpdateRecipeTotals(ctx context.Context, recipeID int64, durationSeconds int, cost float64) error {
	_, err := r.exec(ctx, `UPDATE `+tableRecipe+` SET total_duration_seconds = ?, total_cost = ?, updated_at = now() WHERE id = ?`,
		durationSeconds, cost, recipeID)
	return err
}

// ---------- 厨具 ----------

func (r *Repository) ListUtensilCategories(ctx context.Context, includeDeleted bool) ([]UtensilCategory, error) {
	where := "deleted = false"
	if includeDeleted {
		where = "1=1"
	}
	rows, err := r.query(ctx, `SELECT id, parent_id, name, sort_order, deleted, deleted_at, created_at, updated_at
		FROM `+tableUtensilCategory+` WHERE `+where+` ORDER BY parent_id NULLS FIRST, sort_order, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []UtensilCategory
	for rows.Next() {
		var c UtensilCategory
		var parent sql.NullInt64
		var deletedAt sql.NullTime
		if err := rows.Scan(&c.ID, &parent, &c.Name, &c.SortOrder, &c.Deleted, &deletedAt, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		if parent.Valid {
			c.ParentID = &parent.Int64
		}
		if deletedAt.Valid {
			c.DeletedAt = &deletedAt.Time
		}
		items = append(items, c)
	}
	return items, rows.Err()
}

func (r *Repository) CreateUtensilCategory(ctx context.Context, c *UtensilCategory) (*UtensilCategory, error) {
	var id int64
	if err := r.queryRow(ctx, `INSERT INTO `+tableUtensilCategory+` (parent_id, name, sort_order) VALUES (?, ?, ?) RETURNING id`,
		c.ParentID, c.Name, c.SortOrder).Scan(&id); err != nil {
		return nil, err
	}
	c.ID = id
	c.CreatedAt = time.Now()
	c.UpdatedAt = c.CreatedAt
	return c, nil
}

func (r *Repository) UpdateUtensilCategory(ctx context.Context, id int64, c *UtensilCategory) error {
	res, err := r.exec(ctx, `UPDATE `+tableUtensilCategory+` SET parent_id = ?, name = ?, sort_order = ?, updated_at = now() WHERE id = ? AND deleted = false`,
		c.ParentID, c.Name, c.SortOrder, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) DeleteUtensilCategory(ctx context.Context, id int64) error {
	res, err := r.exec(ctx, `UPDATE `+tableUtensilCategory+` SET deleted = true, deleted_at = now(), updated_at = now() WHERE id = ? AND deleted = false`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) ListUtensils(ctx context.Context, categoryID int64, keyword string) ([]Utensil, error) {
	conditions := []string{"deleted = false"}
	args := []any{}
	if categoryID > 0 {
		conditions = append(conditions, "category_id = ?")
		args = append(args, categoryID)
	}
	if kw := strings.TrimSpace(keyword); kw != "" {
		conditions = append(conditions, "name ILIKE ?")
		args = append(args, "%"+kw+"%")
	}
	rows, err := r.query(ctx, `SELECT id, category_id, name, capacity, COALESCE(unit, ''), COALESCE(note, ''),
		deleted, deleted_at, created_at, updated_at FROM `+tableUtensil+` WHERE `+strings.Join(conditions, " AND ")+` ORDER BY id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []Utensil
	for rows.Next() {
		var u Utensil
		var categoryID sql.NullInt64
		var capacity sql.NullFloat64
		var deletedAt sql.NullTime
		if err := rows.Scan(&u.ID, &categoryID, &u.Name, &capacity, &u.Unit, &u.Note, &u.Deleted, &deletedAt, &u.CreatedAt, &u.UpdatedAt); err != nil {
			return nil, err
		}
		if categoryID.Valid {
			u.CategoryID = &categoryID.Int64
		}
		if capacity.Valid {
			u.Capacity = &capacity.Float64
		}
		if deletedAt.Valid {
			u.DeletedAt = &deletedAt.Time
		}
		items = append(items, u)
	}
	return items, rows.Err()
}

func (r *Repository) CreateUtensil(ctx context.Context, u *Utensil) (*Utensil, error) {
	var id int64
	if err := r.queryRow(ctx, `INSERT INTO `+tableUtensil+` (category_id, name, capacity, unit, note) VALUES (?, ?, ?, ?, ?) RETURNING id`,
		u.CategoryID, u.Name, u.Capacity, u.Unit, u.Note).Scan(&id); err != nil {
		return nil, err
	}
	u.ID = id
	u.CreatedAt = time.Now()
	u.UpdatedAt = u.CreatedAt
	return u, nil
}

func (r *Repository) UpdateUtensil(ctx context.Context, id int64, u *Utensil) error {
	res, err := r.exec(ctx, `UPDATE `+tableUtensil+` SET category_id = ?, name = ?, capacity = ?, unit = ?, note = ?, updated_at = now() WHERE id = ? AND deleted = false`,
		u.CategoryID, u.Name, u.Capacity, u.Unit, u.Note, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) DeleteUtensil(ctx context.Context, id int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, dbutil.Rebind(`UPDATE `+tableUtensil+` SET deleted = true, deleted_at = now(), updated_at = now() WHERE id = ? AND deleted = false`), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	if _, err := tx.ExecContext(ctx, dbutil.Rebind(`UPDATE `+tableUtensilFunction+` SET deleted = true, deleted_at = now(), updated_at = now() WHERE utensil_id = ? AND deleted = false`), id); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *Repository) ListUtensilFunctions(ctx context.Context, utensilID int64) ([]UtensilFunction, error) {
	rows, err := r.query(ctx, `SELECT id, utensil_id, name, duration_mode, duration_min_seconds, duration_max_seconds,
		COALESCE(note, ''), deleted, deleted_at, created_at, updated_at FROM `+tableUtensilFunction+`
		WHERE utensil_id = ? AND deleted = false ORDER BY id`, utensilID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []UtensilFunction
	for rows.Next() {
		var f UtensilFunction
		var deletedAt sql.NullTime
		if err := rows.Scan(&f.ID, &f.UtensilID, &f.Name, &f.DurationMode, &f.DurationMinSeconds, &f.DurationMaxSeconds,
			&f.Note, &f.Deleted, &deletedAt, &f.CreatedAt, &f.UpdatedAt); err != nil {
			return nil, err
		}
		if deletedAt.Valid {
			f.DeletedAt = &deletedAt.Time
		}
		items = append(items, f)
	}
	return items, rows.Err()
}

func (r *Repository) CreateUtensilFunction(ctx context.Context, f *UtensilFunction) (*UtensilFunction, error) {
	var id int64
	if err := r.queryRow(ctx, `INSERT INTO `+tableUtensilFunction+`
		(utensil_id, name, duration_mode, duration_min_seconds, duration_max_seconds, note)
		VALUES (?, ?, ?, ?, ?, ?) RETURNING id`,
		f.UtensilID, f.Name, f.DurationMode, f.DurationMinSeconds, f.DurationMaxSeconds, f.Note).Scan(&id); err != nil {
		return nil, err
	}
	f.ID = id
	f.CreatedAt = time.Now()
	f.UpdatedAt = f.CreatedAt
	return f, nil
}

func (r *Repository) GetUtensilFunction(ctx context.Context, id int64) (*UtensilFunction, error) {
	var f UtensilFunction
	var deletedAt sql.NullTime
	err := r.queryRow(ctx, `SELECT id, utensil_id, name, duration_mode, duration_min_seconds, duration_max_seconds,
		COALESCE(note, ''), deleted, deleted_at, created_at, updated_at FROM `+tableUtensilFunction+` WHERE id = ?`, id).
		Scan(&f.ID, &f.UtensilID, &f.Name, &f.DurationMode, &f.DurationMinSeconds, &f.DurationMaxSeconds,
			&f.Note, &f.Deleted, &deletedAt, &f.CreatedAt, &f.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if deletedAt.Valid {
		f.DeletedAt = &deletedAt.Time
	}
	return &f, nil
}

func (r *Repository) UpdateUtensilFunction(ctx context.Context, id int64, f *UtensilFunction) error {
	res, err := r.exec(ctx, `UPDATE `+tableUtensilFunction+`
		SET name = ?, duration_mode = ?, duration_min_seconds = ?, duration_max_seconds = ?, note = ?, updated_at = now()
		WHERE id = ? AND deleted = false`,
		f.Name, f.DurationMode, f.DurationMinSeconds, f.DurationMaxSeconds, f.Note, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) DeleteUtensilFunction(ctx context.Context, id int64) error {
	res, err := r.exec(ctx, `UPDATE `+tableUtensilFunction+` SET deleted = true, deleted_at = now(), updated_at = now() WHERE id = ? AND deleted = false`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// ---------- 食材/调料 ----------

func (r *Repository) ListItemCategories(ctx context.Context, kind string) ([]ItemCategory, error) {
	conditions := []string{"deleted = false"}
	args := []any{}
	if kind != "" {
		conditions = append(conditions, "kind = ?")
		args = append(args, kind)
	}
	rows, err := r.query(ctx, `SELECT id, parent_id, kind, name, sort_order, deleted, deleted_at, created_at, updated_at
		FROM `+tableItemCategory+` WHERE `+strings.Join(conditions, " AND ")+` ORDER BY parent_id NULLS FIRST, sort_order, id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []ItemCategory
	for rows.Next() {
		var c ItemCategory
		var parent sql.NullInt64
		var deletedAt sql.NullTime
		if err := rows.Scan(&c.ID, &parent, &c.Kind, &c.Name, &c.SortOrder, &c.Deleted, &deletedAt, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		if parent.Valid {
			c.ParentID = &parent.Int64
		}
		if deletedAt.Valid {
			c.DeletedAt = &deletedAt.Time
		}
		items = append(items, c)
	}
	return items, rows.Err()
}

func (r *Repository) CreateItemCategory(ctx context.Context, c *ItemCategory) (*ItemCategory, error) {
	var id int64
	if err := r.queryRow(ctx, `INSERT INTO `+tableItemCategory+` (parent_id, kind, name, sort_order) VALUES (?, ?, ?, ?) RETURNING id`,
		c.ParentID, c.Kind, c.Name, c.SortOrder).Scan(&id); err != nil {
		return nil, err
	}
	c.ID = id
	c.CreatedAt = time.Now()
	c.UpdatedAt = c.CreatedAt
	return c, nil
}

func (r *Repository) UpdateItemCategory(ctx context.Context, id int64, c *ItemCategory) error {
	res, err := r.exec(ctx, `UPDATE `+tableItemCategory+` SET parent_id = ?, kind = ?, name = ?, sort_order = ?, updated_at = now() WHERE id = ? AND deleted = false`,
		c.ParentID, c.Kind, c.Name, c.SortOrder, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) DeleteItemCategory(ctx context.Context, id int64) error {
	res, err := r.exec(ctx, `UPDATE `+tableItemCategory+` SET deleted = true, deleted_at = now(), updated_at = now() WHERE id = ? AND deleted = false`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) ListItems(ctx context.Context, kind string, categoryID int64, keyword string) ([]Item, error) {
	conditions := []string{"deleted = false"}
	args := []any{}
	if kind != "" {
		conditions = append(conditions, "kind = ?")
		args = append(args, kind)
	}
	if categoryID > 0 {
		conditions = append(conditions, "category_id = ?")
		args = append(args, categoryID)
	}
	if kw := strings.TrimSpace(keyword); kw != "" {
		conditions = append(conditions, "name ILIKE ?")
		args = append(args, "%"+kw+"%")
	}
	rows, err := r.query(ctx, `SELECT id, category_id, kind, name, COALESCE(unit, ''), default_price,
		shopchecker_product_id, COALESCE(note, ''), deleted, deleted_at, created_at, updated_at
		FROM `+tableFoodItem+` WHERE `+strings.Join(conditions, " AND ")+` ORDER BY id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []Item
	for rows.Next() {
		var it Item
		var categoryID, shopID sql.NullInt64
		var deletedAt sql.NullTime
		if err := rows.Scan(&it.ID, &categoryID, &it.Kind, &it.Name, &it.Unit, &it.DefaultPrice,
			&shopID, &it.Note, &it.Deleted, &deletedAt, &it.CreatedAt, &it.UpdatedAt); err != nil {
			return nil, err
		}
		if categoryID.Valid {
			it.CategoryID = &categoryID.Int64
		}
		if shopID.Valid {
			it.ShopcheckerProductID = &shopID.Int64
		}
		if deletedAt.Valid {
			it.DeletedAt = &deletedAt.Time
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

func (r *Repository) CreateItem(ctx context.Context, it *Item) (*Item, error) {
	var id int64
	if err := r.queryRow(ctx, `INSERT INTO `+tableFoodItem+`
		(category_id, kind, name, unit, default_price, shopchecker_product_id, note)
		VALUES (?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		it.CategoryID, it.Kind, it.Name, it.Unit, it.DefaultPrice, it.ShopcheckerProductID, it.Note).Scan(&id); err != nil {
		return nil, err
	}
	it.ID = id
	it.CreatedAt = time.Now()
	it.UpdatedAt = it.CreatedAt
	return it, nil
}

func (r *Repository) GetItem(ctx context.Context, id int64) (*Item, error) {
	rows, err := r.query(ctx, `SELECT id, category_id, kind, name, COALESCE(unit, ''), default_price,
		shopchecker_product_id, COALESCE(note, ''), deleted, deleted_at, created_at, updated_at
		FROM `+tableFoodItem+` WHERE id = ?`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items, err := scanFoodItems(rows)
	if err != nil || len(items) == 0 {
		if err != nil {
			return nil, err
		}
		return nil, sql.ErrNoRows
	}
	return &items[0], nil
}

func (r *Repository) UpdateItem(ctx context.Context, id int64, it *Item) error {
	res, err := r.exec(ctx, `UPDATE `+tableFoodItem+`
		SET category_id = ?, kind = ?, name = ?, unit = ?, default_price = ?, shopchecker_product_id = ?, note = ?, updated_at = now()
		WHERE id = ? AND deleted = false`,
		it.CategoryID, it.Kind, it.Name, it.Unit, it.DefaultPrice, it.ShopcheckerProductID, it.Note, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) DeleteItem(ctx context.Context, id int64) error {
	res, err := r.exec(ctx, `UPDATE `+tableFoodItem+` SET deleted = true, deleted_at = now(), updated_at = now() WHERE id = ? AND deleted = false`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func scanFoodItems(rows *sql.Rows) ([]Item, error) {
	var items []Item
	for rows.Next() {
		var it Item
		var categoryID, shopID sql.NullInt64
		var deletedAt sql.NullTime
		if err := rows.Scan(&it.ID, &categoryID, &it.Kind, &it.Name, &it.Unit, &it.DefaultPrice,
			&shopID, &it.Note, &it.Deleted, &deletedAt, &it.CreatedAt, &it.UpdatedAt); err != nil {
			return nil, err
		}
		if categoryID.Valid {
			it.CategoryID = &categoryID.Int64
		}
		if shopID.Valid {
			it.ShopcheckerProductID = &shopID.Int64
		}
		if deletedAt.Valid {
			it.DeletedAt = &deletedAt.Time
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

func (r *Repository) ListItemPrices(ctx context.Context, itemID int64, limit int) ([]ItemPrice, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := r.query(ctx, `SELECT id, item_id, price, source, observed_at, COALESCE(note, '')
		FROM `+tableFoodItemPrice+` WHERE item_id = ? ORDER BY observed_at DESC, id DESC LIMIT ?`, itemID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []ItemPrice
	for rows.Next() {
		var p ItemPrice
		if err := rows.Scan(&p.ID, &p.ItemID, &p.Price, &p.Source, &p.ObservedAt, &p.Note); err != nil {
			return nil, err
		}
		items = append(items, p)
	}
	return items, rows.Err()
}

func (r *Repository) CreateItemPrice(ctx context.Context, p *ItemPrice) (*ItemPrice, error) {
	var id int64
	if err := r.queryRow(ctx, `INSERT INTO `+tableFoodItemPrice+` (item_id, price, source, note) VALUES (?, ?, ?, ?) RETURNING id`,
		p.ItemID, p.Price, p.Source, p.Note).Scan(&id); err != nil {
		return nil, err
	}
	p.ID = id
	if p.ObservedAt.IsZero() {
		p.ObservedAt = time.Now()
	}
	return p, nil
}

// ---------- 菜谱版本 ----------

func (r *Repository) CreateRecipeVersion(ctx context.Context, v *RecipeVersion) (*RecipeVersion, error) {
	if _, err := r.exec(ctx, `INSERT INTO `+tableRecipeVersion+`
		(recipe_id, version_no, snapshot, note, created_by) VALUES (?, ?, ?::jsonb, ?, ?)`,
		v.RecipeID, v.VersionNo, string(v.Snapshot), v.Note, v.CreatedBy); err != nil {
		return nil, err
	}
	return r.GetRecipeVersion(ctx, v.RecipeID, v.VersionNo)
}

func (r *Repository) ListRecipeVersions(ctx context.Context, recipeID int64) ([]RecipeVersion, error) {
	rows, err := r.query(ctx, `SELECT id, recipe_id, version_no, '{}'::jsonb, COALESCE(note, ''), COALESCE(created_by, ''), created_at
		FROM `+tableRecipeVersion+` WHERE recipe_id = ? ORDER BY version_no DESC`, recipeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []RecipeVersion
	for rows.Next() {
		var v RecipeVersion
		if err := rows.Scan(&v.ID, &v.RecipeID, &v.VersionNo, &v.Snapshot, &v.Note, &v.CreatedBy, &v.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, v)
	}
	return items, rows.Err()
}

func (r *Repository) GetRecipeVersion(ctx context.Context, recipeID int64, versionNo int) (*RecipeVersion, error) {
	var v RecipeVersion
	err := r.queryRow(ctx, `SELECT id, recipe_id, version_no, snapshot, COALESCE(note, ''), COALESCE(created_by, ''), created_at
		FROM `+tableRecipeVersion+` WHERE recipe_id = ? AND version_no = ?`, recipeID, versionNo).
		Scan(&v.ID, &v.RecipeID, &v.VersionNo, &v.Snapshot, &v.Note, &v.CreatedBy, &v.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &v, nil
}

// SetRecipePublished 发布后设置状态与下一版本号。
func (r *Repository) SetRecipePublished(ctx context.Context, id int64, nextVersion int, actor string) error {
	res, err := r.exec(ctx, `UPDATE `+tableRecipe+`
		SET status = 'published', version_no = ?, updated_by = ?, updated_at = now()
		WHERE id = ? AND deleted = false`, nextVersion, actor, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// SetRecipeDraft 回滚后标记为草稿。
func (r *Repository) SetRecipeDraft(ctx context.Context, id int64, actor string) error {
	_, err := r.exec(ctx, `UPDATE `+tableRecipe+` SET status = 'draft', updated_by = ?, updated_at = now() WHERE id = ? AND deleted = false`, actor, id)
	return err
}

// CountRecipesByCategory 统计分类下菜谱数量。
func (r *Repository) CountRecipesByCategory(ctx context.Context, categoryID int64) (int, error) {
	var total int
	err := r.queryRow(ctx, `SELECT COUNT(*) FROM `+tableRecipe+` WHERE category_id = ? AND deleted = false`, categoryID).Scan(&total)
	return total, err
}
