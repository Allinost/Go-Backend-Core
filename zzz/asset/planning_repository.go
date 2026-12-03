package asset

import (
	"context"
	"database/sql"
	"math/big"
	"strings"
	"time"
)

const (
	tableBudget = "zzz_fin_budget"
	tableRule   = "zzz_fin_category_rule"

	budgetColumns = `id, subject_id, category_id, name, period_type, period_key, amount::text, currency,
		rollover, include_in_stats, status, COALESCE(note, ''), deleted, deleted_at, COALESCE(created_by, ''),
		created_at, updated_at`
	ruleColumns = `id, subject_id, name, priority, entry_type, category_id, match_field, keyword,
		min_amount::text, max_amount::text, source, mode, enabled, hit_count, last_hit_at,
		COALESCE(note, ''), deleted, deleted_at, created_at, updated_at`
)

func scanBudget(row rowScanner) (*Budget, error) {
	var b Budget
	var subjectID, categoryID sql.NullInt64
	var deletedAt sql.NullTime
	if err := row.Scan(&b.ID, &subjectID, &categoryID, &b.Name, &b.PeriodType, &b.PeriodKey, &b.Amount,
		&b.Currency, &b.Rollover, &b.IncludeInStats, &b.Status, &b.Note, &b.Deleted, &deletedAt,
		&b.CreatedBy, &b.CreatedAt, &b.UpdatedAt); err != nil {
		return nil, err
	}
	if subjectID.Valid {
		b.SubjectID = &subjectID.Int64
	}
	if categoryID.Valid {
		b.CategoryID = &categoryID.Int64
	}
	if deletedAt.Valid {
		b.DeletedAt = &deletedAt.Time
	}
	return &b, nil
}

func scanRule(row rowScanner) (*CategoryRule, error) {
	var r CategoryRule
	var subjectID sql.NullInt64
	var minAmount, maxAmount sql.NullString
	var lastHitAt, deletedAt sql.NullTime
	if err := row.Scan(&r.ID, &subjectID, &r.Name, &r.Priority, &r.EntryType, &r.CategoryID, &r.MatchField,
		&r.Keyword, &minAmount, &maxAmount, &r.Source, &r.Mode, &r.Enabled, &r.HitCount, &lastHitAt,
		&r.Note, &r.Deleted, &deletedAt, &r.CreatedAt, &r.UpdatedAt); err != nil {
		return nil, err
	}
	if subjectID.Valid {
		r.SubjectID = &subjectID.Int64
	}
	if minAmount.Valid {
		r.MinAmount = &minAmount.String
	}
	if maxAmount.Valid {
		r.MaxAmount = &maxAmount.String
	}
	if lastHitAt.Valid {
		r.LastHitAt = &lastHitAt.Time
	}
	if deletedAt.Valid {
		r.DeletedAt = &deletedAt.Time
	}
	return &r, nil
}

func (r *Repository) ListBudgets(ctx context.Context, req *ListBudgetsReq) ([]Budget, error) {
	conditions := []string{"deleted = false"}
	args := []any{}
	if req != nil && req.IncludeAll {
		conditions = []string{"1=1"}
	}
	if req != nil && req.SubjectID != nil {
		conditions = append(conditions, "subject_id = ?")
		args = append(args, *req.SubjectID)
	}
	if req != nil && strings.TrimSpace(req.PeriodType) != "" {
		conditions = append(conditions, "period_type = ?")
		args = append(args, req.PeriodType)
	}
	if req != nil && strings.TrimSpace(req.PeriodKey) != "" {
		conditions = append(conditions, "period_key = ?")
		args = append(args, req.PeriodKey)
	}
	rows, err := r.query(ctx, "SELECT "+budgetColumns+" FROM "+tableBudget+" WHERE "+
		strings.Join(conditions, " AND ")+" ORDER BY period_key DESC, id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []Budget
	for rows.Next() {
		b, err := scanBudget(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *b)
	}
	return items, rows.Err()
}

func (r *Repository) GetBudget(ctx context.Context, id int64) (*Budget, error) {
	return scanBudget(r.queryRow(ctx, "SELECT "+budgetColumns+" FROM "+tableBudget+" WHERE id = ?", id))
}

func (r *Repository) CreateBudget(ctx context.Context, b *Budget) (*Budget, error) {
	var id int64
	err := r.queryRow(ctx, `INSERT INTO `+tableBudget+`
		(subject_id, category_id, name, period_type, period_key, amount, currency, rollover, include_in_stats,
		 status, note, created_by)
		VALUES (?, ?, ?, ?, ?, ?::numeric, ?, ?, ?, ?, ?, ?) RETURNING id`,
		b.SubjectID, b.CategoryID, b.Name, b.PeriodType, b.PeriodKey, b.Amount, b.Currency, b.Rollover,
		b.IncludeInStats, b.Status, b.Note, b.CreatedBy).Scan(&id)
	if err != nil {
		return nil, err
	}
	return r.GetBudget(ctx, id)
}

func (r *Repository) UpdateBudget(ctx context.Context, b *Budget) error {
	res, err := r.exec(ctx, `UPDATE `+tableBudget+`
		SET subject_id = ?, category_id = ?, name = ?, period_type = ?, period_key = ?, amount = ?::numeric,
		    currency = ?, rollover = ?, include_in_stats = ?, status = ?, note = ?, updated_at = now()
		WHERE id = ? AND deleted = false`,
		b.SubjectID, b.CategoryID, b.Name, b.PeriodType, b.PeriodKey, b.Amount, b.Currency, b.Rollover,
		b.IncludeInStats, b.Status, b.Note, b.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) DeleteBudget(ctx context.Context, id int64) error {
	res, err := r.exec(ctx, `UPDATE `+tableBudget+` SET deleted = true, deleted_at = now(), updated_at = now()
		WHERE id = ? AND deleted = false`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// CategoryExpenseSummary 返回期间内费用分类支出与总支出，金额为 CNY 字符串。
func (r *Repository) CategoryExpenseSummary(ctx context.Context, subjectID int64, from, to time.Time) (map[int64]string, string, error) {
	rows, err := r.query(ctx, `SELECT COALESCE(p.category_id, 0), SUM(ABS(p.amount_cny))::text
		FROM `+tableJournal+` j
		JOIN `+tablePosting+` p ON p.journal_id = j.id
		JOIN `+tableAccount+` a ON a.id = p.account_id
		WHERE j.status = 'posted' AND j.entry_type = 'expense' AND a.account_type = 'expense'
		  AND j.occurred_at >= ? AND j.occurred_at < ?
		  AND (? = 0 OR j.subject_id = ?)
		GROUP BY 1`, from, to, subjectID, subjectID)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	out := map[int64]string{}
	total := "0.0000"
	for rows.Next() {
		var categoryID int64
		var amount string
		if err := rows.Scan(&categoryID, &amount); err != nil {
			return nil, "", err
		}
		out[categoryID] = amount
		total = normalizeMoney(new(big.Rat).Add(mustMoney(total), mustMoney(amount)))
	}
	return out, total, rows.Err()
}

func (r *Repository) ListCategoryRules(ctx context.Context, req *ListCategoryRulesReq) ([]CategoryRule, error) {
	conditions := []string{"deleted = false"}
	args := []any{}
	if req != nil && req.SubjectID != nil {
		conditions = append(conditions, "(subject_id IS NULL OR subject_id = ?)")
		args = append(args, *req.SubjectID)
	}
	if req != nil && req.Enabled != nil {
		conditions = append(conditions, "enabled = ?")
		args = append(args, *req.Enabled)
	}
	if req != nil && strings.TrimSpace(req.Mode) != "" {
		conditions = append(conditions, "mode = ?")
		args = append(args, req.Mode)
	}
	rows, err := r.query(ctx, "SELECT "+ruleColumns+" FROM "+tableRule+" WHERE "+
		strings.Join(conditions, " AND ")+" ORDER BY priority, id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []CategoryRule
	for rows.Next() {
		rule, err := scanRule(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *rule)
	}
	return items, rows.Err()
}

func (r *Repository) GetCategoryRule(ctx context.Context, id int64) (*CategoryRule, error) {
	return scanRule(r.queryRow(ctx, "SELECT "+ruleColumns+" FROM "+tableRule+" WHERE id = ?", id))
}

func (r *Repository) CreateCategoryRule(ctx context.Context, rule *CategoryRule) (*CategoryRule, error) {
	var id int64
	err := r.queryRow(ctx, `INSERT INTO `+tableRule+`
		(subject_id, name, priority, entry_type, category_id, match_field, keyword, min_amount, max_amount,
		 source, mode, enabled, note)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?::numeric, ?::numeric, ?, ?, ?, ?) RETURNING id`,
		rule.SubjectID, rule.Name, rule.Priority, rule.EntryType, rule.CategoryID, rule.MatchField,
		rule.Keyword, rule.MinAmount, rule.MaxAmount, rule.Source, rule.Mode, rule.Enabled, rule.Note).Scan(&id)
	if err != nil {
		return nil, err
	}
	return r.GetCategoryRule(ctx, id)
}

func (r *Repository) UpdateCategoryRule(ctx context.Context, rule *CategoryRule) error {
	res, err := r.exec(ctx, `UPDATE `+tableRule+`
		SET subject_id = ?, name = ?, priority = ?, entry_type = ?, category_id = ?, match_field = ?,
		    keyword = ?, min_amount = ?::numeric, max_amount = ?::numeric, source = ?, mode = ?, enabled = ?,
		    note = ?, updated_at = now()
		WHERE id = ? AND deleted = false`,
		rule.SubjectID, rule.Name, rule.Priority, rule.EntryType, rule.CategoryID, rule.MatchField,
		rule.Keyword, rule.MinAmount, rule.MaxAmount, rule.Source, rule.Mode, rule.Enabled, rule.Note, rule.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) DeleteCategoryRule(ctx context.Context, id int64) error {
	res, err := r.exec(ctx, `UPDATE `+tableRule+` SET deleted = true, deleted_at = now(), updated_at = now()
		WHERE id = ? AND deleted = false`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) IncrementRuleHit(ctx context.Context, id int64) error {
	_, err := r.exec(ctx, `UPDATE `+tableRule+` SET hit_count = hit_count + 1, last_hit_at = now(),
		updated_at = now() WHERE id = ?`, id)
	return err
}

func (r *Repository) UpdatePostingCategory(ctx context.Context, postingID, categoryID int64) error {
	_, err := r.exec(ctx, `UPDATE `+tablePosting+` SET category_id = ? WHERE id = ?`, categoryID, postingID)
	return err
}
