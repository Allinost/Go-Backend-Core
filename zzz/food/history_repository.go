package food

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
)

const (
	tableHistory = "zzz_food_history"

	historySelect = `h.id, h.kind, h.title, h.merchant_id, h.branch_id, h.offer_id, h.recipe_id,
		to_char(h.eaten_at, 'YYYY-MM-DD'), h.amount, h.rating, COALESCE(h.review, ''),
		COALESCE(h.tags, '[]'::jsonb), COALESCE(h.created_by, ''), COALESCE(h.updated_by, ''),
		h.created_at, h.updated_at,
		COALESCE(m.name, ''), COALESCE(b.name, ''), COALESCE(o.title, ''), COALESCE(r.name, '')`
	historyFrom = ` FROM ` + tableHistory + ` h
		LEFT JOIN ` + tableMerchant + ` m ON m.id = h.merchant_id
		LEFT JOIN ` + tableBranch + ` b ON b.id = h.branch_id
		LEFT JOIN ` + tableOffer + ` o ON o.id = h.offer_id
		LEFT JOIN ` + tableRecipe + ` r ON r.id = h.recipe_id`
)

func nullableInt64(v *int64) any {
	if v == nil {
		return nil
	}
	return *v
}

func (r *Repository) ListFoodHistory(ctx context.Context, req *ListFoodHistoryReq) ([]FoodHistory, bool, int, error) {
	req.Normalize()
	where, args := historyWhere(req)
	var total int
	if err := r.queryRow(ctx, "SELECT COUNT(*) FROM "+tableHistory+" h"+historyJoinForCount()+" WHERE "+where, args...).Scan(&total); err != nil {
		return nil, false, 0, err
	}
	q := "SELECT " + historySelect + historyFrom + " WHERE " + where +
		" ORDER BY h.eaten_at DESC, h.id DESC LIMIT ? OFFSET ?"
	rows, err := r.query(ctx, q, append(args, req.PageSize+1, req.Offset())...)
	if err != nil {
		return nil, false, 0, err
	}
	defer rows.Close()
	items, err := scanHistories(rows)
	if err != nil {
		return nil, false, 0, err
	}
	hasMore := len(items) > req.PageSize
	if hasMore {
		items = items[:req.PageSize]
	}
	if items == nil {
		items = []FoodHistory{}
	}
	return items, hasMore, total, nil
}

// historyJoinForCount 计数查询与列表 WHERE 使用相同别名，保证关键词涉及关联表时可用。
func historyJoinForCount() string {
	return `
		LEFT JOIN ` + tableMerchant + ` m ON m.id = h.merchant_id
		LEFT JOIN ` + tableBranch + ` b ON b.id = h.branch_id
		LEFT JOIN ` + tableOffer + ` o ON o.id = h.offer_id
		LEFT JOIN ` + tableRecipe + ` r ON r.id = h.recipe_id`
}

func historyWhere(req *ListFoodHistoryReq) (string, []any) {
	conditions := []string{"h.deleted = false"}
	args := []any{}
	if kw := strings.TrimSpace(req.Keyword); kw != "" {
		like := "%" + kw + "%"
		conditions = append(conditions,
			`(h.title ILIKE ? OR h.review ILIKE ? OR m.name ILIKE ? OR o.title ILIKE ? OR r.name ILIKE ?)`)
		args = append(args, like, like, like, like, like)
	}
	if req.Kind != "" {
		conditions = append(conditions, "h.kind = ?")
		args = append(args, req.Kind)
	}
	if req.MerchantID > 0 {
		conditions = append(conditions, "h.merchant_id = ?")
		args = append(args, req.MerchantID)
	}
	if req.BranchID > 0 {
		conditions = append(conditions, "h.branch_id = ?")
		args = append(args, req.BranchID)
	}
	if req.OfferID > 0 {
		conditions = append(conditions, "h.offer_id = ?")
		args = append(args, req.OfferID)
	}
	if req.RecipeID > 0 {
		conditions = append(conditions, "h.recipe_id = ?")
		args = append(args, req.RecipeID)
	}
	if req.MinRating != nil {
		conditions = append(conditions, "h.rating >= ?")
		args = append(args, *req.MinRating)
	}
	if req.MaxRating != nil {
		conditions = append(conditions, "h.rating <= ?")
		args = append(args, *req.MaxRating)
	}
	if strings.TrimSpace(req.From) != "" {
		conditions = append(conditions, "h.eaten_at >= ?::date")
		args = append(args, strings.TrimSpace(req.From))
	}
	if strings.TrimSpace(req.To) != "" {
		conditions = append(conditions, "h.eaten_at <= ?::date")
		args = append(args, strings.TrimSpace(req.To))
	}
	return strings.Join(conditions, " AND "), args
}

func scanHistories(rows *sql.Rows) ([]FoodHistory, error) {
	var items []FoodHistory
	for rows.Next() {
		item, err := scanHistory(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *item)
	}
	return items, rows.Err()
}

func scanHistory(row rowScanner) (*FoodHistory, error) {
	var item FoodHistory
	var merchantID, branchID, offerID, recipeID sql.NullInt64
	var tags []byte
	if err := row.Scan(&item.ID, &item.Kind, &item.Title, &merchantID, &branchID, &offerID, &recipeID,
		&item.EatenAt, &item.Amount, &item.Rating, &item.Review, &tags,
		&item.CreatedBy, &item.UpdatedBy, &item.CreatedAt, &item.UpdatedAt,
		&item.MerchantName, &item.BranchName, &item.OfferTitle, &item.RecipeName); err != nil {
		return nil, err
	}
	if merchantID.Valid {
		item.MerchantID = &merchantID.Int64
	}
	if branchID.Valid {
		item.BranchID = &branchID.Int64
	}
	if offerID.Valid {
		item.OfferID = &offerID.Int64
	}
	if recipeID.Valid {
		item.RecipeID = &recipeID.Int64
	}
	item.Tags = []string{}
	if len(tags) > 0 {
		_ = json.Unmarshal(tags, &item.Tags)
	}
	if item.Tags == nil {
		item.Tags = []string{}
	}
	return &item, nil
}

func (r *Repository) GetFoodHistory(ctx context.Context, id int64) (*FoodHistory, error) {
	return scanHistory(r.queryRow(ctx, "SELECT "+historySelect+historyFrom+" WHERE h.id = ? AND h.deleted = false", id))
}

func (r *Repository) CreateFoodHistory(ctx context.Context, h *FoodHistory) (*FoodHistory, error) {
	tags, _ := json.Marshal(h.Tags)
	var id int64
	err := r.queryRow(ctx, `INSERT INTO `+tableHistory+`
		(kind, title, merchant_id, branch_id, offer_id, recipe_id, eaten_at, amount, rating, review, tags, created_by, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, ?::date, ?, ?, ?, ?::jsonb, ?, ?) RETURNING id`,
		h.Kind, h.Title, nullableInt64(h.MerchantID), nullableInt64(h.BranchID),
		nullableInt64(h.OfferID), nullableInt64(h.RecipeID), h.EatenAt, h.Amount, h.Rating,
		h.Review, string(tags), h.CreatedBy, h.UpdatedBy).Scan(&id)
	if err != nil {
		return nil, err
	}
	return r.GetFoodHistory(ctx, id)
}

func (r *Repository) CreateFoodHistories(ctx context.Context, items []FoodHistory) ([]FoodHistory, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	ids := make([]int64, 0, len(items))
	for _, h := range items {
		tags, _ := json.Marshal(h.Tags)
		var id int64
		if err := tx.QueryRowContext(ctx, `INSERT INTO `+tableHistory+`
			(kind, title, merchant_id, branch_id, offer_id, recipe_id, eaten_at, amount, rating, review, tags, created_by, updated_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7::date, $8, $9, $10, $11::jsonb, $12, $13) RETURNING id`,
			h.Kind, h.Title, nullableInt64(h.MerchantID), nullableInt64(h.BranchID),
			nullableInt64(h.OfferID), nullableInt64(h.RecipeID), h.EatenAt, h.Amount, h.Rating,
			h.Review, string(tags), h.CreatedBy, h.UpdatedBy).Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	result := make([]FoodHistory, 0, len(ids))
	for _, id := range ids {
		item, err := r.GetFoodHistory(ctx, id)
		if err != nil {
			return nil, err
		}
		result = append(result, *item)
	}
	return result, nil
}

func (r *Repository) UpdateFoodHistory(ctx context.Context, h *FoodHistory) error {
	tags, _ := json.Marshal(h.Tags)
	res, err := r.exec(ctx, `UPDATE `+tableHistory+`
		SET kind = ?, title = ?, merchant_id = ?, branch_id = ?, offer_id = ?, recipe_id = ?,
		    eaten_at = ?::date, amount = ?, rating = ?, review = ?, tags = ?::jsonb,
		    updated_by = ?, updated_at = now()
		WHERE id = ? AND deleted = false`,
		h.Kind, h.Title, nullableInt64(h.MerchantID), nullableInt64(h.BranchID),
		nullableInt64(h.OfferID), nullableInt64(h.RecipeID), h.EatenAt, h.Amount, h.Rating,
		h.Review, string(tags), h.UpdatedBy, h.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) DeleteFoodHistory(ctx context.Context, id int64) error {
	res, err := r.exec(ctx, `UPDATE `+tableHistory+` SET deleted = true, deleted_at = now(), updated_at = now() WHERE id = ? AND deleted = false`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) FoodHistoryStats(ctx context.Context, req *ListFoodHistoryReq) (*FoodHistoryStats, error) {
	where, args := historyWhere(req)
	stats := &FoodHistoryStats{ByKind: []FoodHistoryKindStat{}}
	summaryQ := `SELECT COUNT(*), COALESCE(AVG(h.rating), 0), COALESCE(SUM(h.amount), 0) FROM ` + tableHistory + ` h` +
		historyJoinForCount() + ` WHERE ` + where
	if err := r.queryRow(ctx, summaryQ, args...).Scan(&stats.Total, &stats.AvgRating, &stats.TotalAmount); err != nil {
		return nil, err
	}
	groupQ := `SELECT h.kind, COUNT(*), COALESCE(AVG(h.rating), 0), COALESCE(SUM(h.amount), 0) FROM ` + tableHistory + ` h` +
		historyJoinForCount() + ` WHERE ` + where + ` GROUP BY h.kind ORDER BY h.kind`
	rows, err := r.query(ctx, groupQ, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var s FoodHistoryKindStat
		if err := rows.Scan(&s.Kind, &s.Count, &s.AvgRating, &s.TotalAmount); err != nil {
			return nil, err
		}
		stats.ByKind = append(stats.ByKind, s)
	}
	return stats, rows.Err()
}
