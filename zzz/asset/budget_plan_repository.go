package asset

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/Allinost/go-backend-core/internal/pkg/dbutil"
)

const (
	tableBudgetGroup     = "zzz_budget_group"
	tableBudgetGroupItem = "zzz_budget_group_item"
	tableBudgetOverride  = "zzz_budget_month_override"

	budgetGroupColumns = `id, subject_id, name, currency, rollover_default, status,
		COALESCE(note, ''), deleted, deleted_at, COALESCE(created_by, ''), COALESCE(updated_by, ''),
		created_at, updated_at`
	budgetGroupItemColumns = `id, group_id, category_id, name, default_monthly_amount::text,
		rollover, include_in_stats, sort_order, status, COALESCE(note, ''), deleted, created_at, updated_at`
	budgetOverrideColumns = `id, group_id, item_id, period_key, amount::text, COALESCE(note, ''),
		COALESCE(created_by, ''), created_at, updated_at`
)

func scanBudgetGroup(row rowScanner) (*BudgetGroup, error) {
	var g BudgetGroup
	var subjectID sql.NullInt64
	var deletedAt sql.NullTime
	if err := row.Scan(&g.ID, &subjectID, &g.Name, &g.Currency, &g.RolloverDefault, &g.Status,
		&g.Note, &g.Deleted, &deletedAt, &g.CreatedBy, &g.UpdatedBy, &g.CreatedAt, &g.UpdatedAt); err != nil {
		return nil, err
	}
	if subjectID.Valid {
		v := subjectID.Int64
		g.SubjectID = &v
	}
	if deletedAt.Valid {
		v := deletedAt.Time
		g.DeletedAt = &v
	}
	return &g, nil
}

func scanBudgetGroupItem(row rowScanner) (*BudgetGroupItem, error) {
	var it BudgetGroupItem
	var categoryID sql.NullInt64
	if err := row.Scan(&it.ID, &it.GroupID, &categoryID, &it.Name, &it.DefaultMonthlyAmount,
		&it.Rollover, &it.IncludeInStats, &it.SortOrder, &it.Status, &it.Note, &it.Deleted,
		&it.CreatedAt, &it.UpdatedAt); err != nil {
		return nil, err
	}
	if categoryID.Valid {
		v := categoryID.Int64
		it.CategoryID = &v
	}
	return &it, nil
}

func scanBudgetOverride(row rowScanner) (*BudgetMonthOverride, error) {
	var o BudgetMonthOverride
	if err := row.Scan(&o.ID, &o.GroupID, &o.ItemID, &o.PeriodKey, &o.Amount, &o.Note,
		&o.CreatedBy, &o.CreatedAt, &o.UpdatedAt); err != nil {
		return nil, err
	}
	return &o, nil
}

func (r *Repository) ListBudgetGroups(ctx context.Context, subjectID *int64, status string) ([]BudgetGroup, error) {
	conds := []string{"deleted = false"}
	args := []any{}
	if subjectID != nil && *subjectID > 0 {
		conds = append(conds, "subject_id = ?")
		args = append(args, *subjectID)
	}
	if strings.TrimSpace(status) != "" {
		conds = append(conds, "status = ?")
		args = append(args, strings.ToLower(strings.TrimSpace(status)))
	}
	rows, err := r.query(ctx, "SELECT "+budgetGroupColumns+" FROM "+tableBudgetGroup+
		" WHERE "+strings.Join(conds, " AND ")+" ORDER BY id DESC", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]BudgetGroup, 0)
	for rows.Next() {
		g, err := scanBudgetGroup(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *g)
	}
	return items, rows.Err()
}

func (r *Repository) GetBudgetGroup(ctx context.Context, id int64) (*BudgetGroup, error) {
	return scanBudgetGroup(r.queryRow(ctx, "SELECT "+budgetGroupColumns+" FROM "+tableBudgetGroup+
		" WHERE id = ? AND deleted = false", id))
}

func (r *Repository) CreateBudgetGroup(ctx context.Context, g *BudgetGroup) (*BudgetGroup, error) {
	var id int64
	err := r.queryRow(ctx, `INSERT INTO `+tableBudgetGroup+`
		(subject_id, name, currency, rollover_default, status, note, created_by, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		g.SubjectID, g.Name, g.Currency, g.RolloverDefault, g.Status, g.Note, g.CreatedBy, g.UpdatedBy).Scan(&id)
	if err != nil {
		return nil, err
	}
	return r.GetBudgetGroup(ctx, id)
}

func (r *Repository) UpdateBudgetGroup(ctx context.Context, g *BudgetGroup) error {
	res, err := r.exec(ctx, `UPDATE `+tableBudgetGroup+`
		SET subject_id = ?, name = ?, currency = ?, rollover_default = ?, status = ?, note = ?,
		    updated_by = ?, updated_at = now()
		WHERE id = ? AND deleted = false`,
		g.SubjectID, g.Name, g.Currency, g.RolloverDefault, g.Status, g.Note, g.UpdatedBy, g.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) DeleteBudgetGroup(ctx context.Context, id int64, actor string) error {
	res, err := r.exec(ctx, `UPDATE `+tableBudgetGroup+`
		SET deleted = true, deleted_at = now(), updated_by = ?, updated_at = now()
		WHERE id = ? AND deleted = false`, actor, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) ListBudgetGroupItems(ctx context.Context, groupID int64) ([]BudgetGroupItem, error) {
	rows, err := r.query(ctx, "SELECT "+budgetGroupItemColumns+" FROM "+tableBudgetGroupItem+
		" WHERE group_id = ? AND deleted = false ORDER BY sort_order ASC, id ASC", groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]BudgetGroupItem, 0)
	for rows.Next() {
		it, err := scanBudgetGroupItem(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *it)
	}
	return items, rows.Err()
}

func (r *Repository) ReplaceBudgetGroupItems(ctx context.Context, groupID int64, items []BudgetGroupItem) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, dbutil.Rebind(`DELETE FROM `+tableBudgetOverride+` WHERE group_id = ?`), groupID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, dbutil.Rebind(`DELETE FROM `+tableBudgetGroupItem+` WHERE group_id = ?`), groupID); err != nil {
		return err
	}
	for _, it := range items {
		if _, err = tx.ExecContext(ctx, dbutil.Rebind(`INSERT INTO `+tableBudgetGroupItem+`
			(group_id, category_id, name, default_monthly_amount, rollover, include_in_stats,
			 sort_order, status, note)
			VALUES (?, ?, ?, ?::numeric, ?, ?, ?, ?, ?)`),
			groupID, it.CategoryID, it.Name, it.DefaultMonthlyAmount, it.Rollover, it.IncludeInStats,
			it.SortOrder, it.Status, it.Note); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *Repository) ListBudgetMonthOverridesRange(ctx context.Context, groupID int64, fromPeriod, toPeriod string) ([]BudgetMonthOverride, error) {
	rows, err := r.query(ctx, "SELECT "+budgetOverrideColumns+" FROM "+tableBudgetOverride+`
		WHERE group_id = ? AND period_key >= ? AND period_key <= ? ORDER BY period_key ASC, item_id ASC`,
		groupID, fromPeriod, toPeriod)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]BudgetMonthOverride, 0)
	for rows.Next() {
		o, err := scanBudgetOverride(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *o)
	}
	return items, rows.Err()
}

func (r *Repository) ReplaceBudgetMonthOverrides(ctx context.Context, groupID int64, periodKey string, items []BudgetMonthOverride) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, dbutil.Rebind(`DELETE FROM `+tableBudgetOverride+` WHERE group_id = ? AND period_key = ?`),
		groupID, periodKey); err != nil {
		return err
	}
	for _, o := range items {
		if _, err = tx.ExecContext(ctx, dbutil.Rebind(`INSERT INTO `+tableBudgetOverride+`
			(group_id, item_id, period_key, amount, note, created_by)
			VALUES (?, ?, ?, ?::numeric, ?, ?)`),
			groupID, o.ItemID, periodKey, o.Amount, o.Note, o.CreatedBy); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *Repository) DeleteBudgetMonthOverrides(ctx context.Context, groupID int64, periodKey string) error {
	_, err := r.exec(ctx, `DELETE FROM `+tableBudgetOverride+` WHERE group_id = ? AND period_key = ?`, groupID, periodKey)
	return err
}

func (r *Repository) CopyBudgetMonthOverrides(ctx context.Context, groupID int64, fromPeriod, toPeriod string) (int, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, dbutil.Rebind(`DELETE FROM `+tableBudgetOverride+` WHERE group_id = ? AND period_key = ?`),
		groupID, toPeriod); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, dbutil.Rebind(`INSERT INTO `+tableBudgetOverride+`
		(group_id, item_id, period_key, amount, note, created_by)
		SELECT group_id, item_id, ?, amount, note, created_by
		FROM `+tableBudgetOverride+` WHERE group_id = ? AND period_key = ?`),
		toPeriod, groupID, fromPeriod)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return int(n), nil
}

func (r *Repository) ExpenseMonthlyByCategory(ctx context.Context, subjectID int64, from, to time.Time) ([]budgetMonthExpenseRow, error) {
	rows, err := r.query(ctx, `SELECT to_char(j.occurred_at, 'YYYY-MM'), COALESCE(p.category_id, j.category_id, 0),
		COALESCE(c.name, '未分类'), SUM(ABS(p.amount_cny))::text
		FROM `+tableJournal+` j
		JOIN `+tablePosting+` p ON p.journal_id = j.id
		JOIN `+tableAccount+` a ON a.id = p.account_id
		LEFT JOIN `+tableCategory+` c ON c.id = COALESCE(p.category_id, j.category_id)
		WHERE j.status = 'posted' AND j.entry_type = 'expense' AND a.account_type = 'expense'
		  AND j.occurred_at >= ? AND j.occurred_at < ?
		  AND (? = 0 OR j.subject_id = ?)
		GROUP BY 1, 2, 3
		ORDER BY 1 ASC, 4 DESC`, from, to, subjectID, subjectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]budgetMonthExpenseRow, 0)
	for rows.Next() {
		var row budgetMonthExpenseRow
		if err := rows.Scan(&row.Month, &row.CategoryID, &row.CategoryName, &row.Amount); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (r *Repository) ListLargestExpenses(ctx context.Context, subjectID int64, from, to time.Time, limit int) ([]budgetLargestExpenseRow, error) {
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	rows, err := r.query(ctx, `SELECT j.id, to_char(j.occurred_at, 'YYYY-MM-DD'), COALESCE(j.vendor, ''),
		COALESCE(j.note, ''), COALESCE(c.name, '未分类'), SUM(ABS(p.amount_cny))::text
		FROM `+tableJournal+` j
		JOIN `+tablePosting+` p ON p.journal_id = j.id
		JOIN `+tableAccount+` a ON a.id = p.account_id
		LEFT JOIN `+tableCategory+` c ON c.id = COALESCE(p.category_id, j.category_id)
		WHERE j.status = 'posted' AND j.entry_type = 'expense' AND a.account_type = 'expense'
		  AND j.occurred_at >= ? AND j.occurred_at < ?
		  AND (? = 0 OR j.subject_id = ?)
		GROUP BY j.id, j.occurred_at, j.vendor, j.note, c.name
		ORDER BY SUM(ABS(p.amount_cny)) DESC, j.id DESC
		LIMIT ?`, from, to, subjectID, subjectID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]budgetLargestExpenseRow, 0)
	for rows.Next() {
		var row budgetLargestExpenseRow
		if err := rows.Scan(&row.JournalID, &row.OccurredDate, &row.Vendor, &row.Note,
			&row.CategoryName, &row.Amount); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}
