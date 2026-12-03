package asset

import (
	"context"
	"database/sql"
	"strings"
	"time"
)

const tableArchive = "zzz_fin_archive"

func (r *Repository) MonthlyIncomeExpense(ctx context.Context, from, to time.Time, subjectID int64) (map[string][2]string, error) {
	rows, err := r.query(ctx, `SELECT to_char(j.occurred_at, 'YYYY-MM'), j.entry_type, SUM(ABS(p.amount_cny))::text
		FROM `+tableJournal+` j
		JOIN `+tablePosting+` p ON p.journal_id = j.id
		JOIN `+tableAccount+` a ON a.id = p.account_id
		WHERE j.status = 'posted' AND j.entry_type IN ('income', 'expense')
		  AND a.account_type IN ('expense', 'revenue')
		  AND j.occurred_at >= ? AND j.occurred_at < ?
		  AND (? = 0 OR j.subject_id = ?)
		GROUP BY 1, 2 ORDER BY 1`, from, to, subjectID, subjectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][2]string{}
	for rows.Next() {
		var month, entryType, amount string
		if err := rows.Scan(&month, &entryType, &amount); err != nil {
			return nil, err
		}
		pair := out[month]
		if entryType == JournalTypeIncome {
			pair[0] = amount
		} else {
			pair[1] = amount
		}
		out[month] = pair
	}
	return out, rows.Err()
}

func (r *Repository) AnnualCategoryTotals(ctx context.Context, from, to time.Time, subjectID int64) ([]ReportCategory, error) {
	rows, err := r.query(ctx, `SELECT COALESCE(p.category_id, 0), COALESCE(c.name, '未分类'), j.entry_type,
		SUM(ABS(p.amount_cny))::text
		FROM `+tableJournal+` j
		JOIN `+tablePosting+` p ON p.journal_id = j.id
		JOIN `+tableAccount+` a ON a.id = p.account_id
		LEFT JOIN `+tableCategory+` c ON c.id = COALESCE(p.category_id, j.category_id)
		WHERE j.status = 'posted' AND j.entry_type IN ('income', 'expense')
		  AND a.account_type IN ('expense', 'revenue')
		  AND j.occurred_at >= ? AND j.occurred_at < ?
		  AND (? = 0 OR j.subject_id = ?)
		GROUP BY 1, 2, 3 ORDER BY j.entry_type, SUM(ABS(p.amount_cny)) DESC`, from, to, subjectID, subjectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ReportCategory
	for rows.Next() {
		var item ReportCategory
		if err := rows.Scan(&item.CategoryID, &item.CategoryName, &item.EntryType, &item.Amount); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (r *Repository) TaxRows(ctx context.Context, from, to time.Time, subjectID int64) ([]TaxRow, error) {
	rows, err := r.query(ctx, `SELECT j.occurred_at, j.entry_type, COALESCE(c.name, '未分类'), COALESCE(j.vendor, ''),
		ABS(p.amount_cny)::text, p.currency, COALESCE(j.source, ''), COALESCE(j.note, '')
		FROM `+tableJournal+` j
		JOIN `+tablePosting+` p ON p.journal_id = j.id
		JOIN `+tableAccount+` a ON a.id = p.account_id
		LEFT JOIN `+tableCategory+` c ON c.id = COALESCE(p.category_id, j.category_id)
		WHERE j.status = 'posted' AND j.entry_type IN ('income', 'expense')
		  AND a.account_type IN ('expense', 'revenue')
		  AND j.occurred_at >= ? AND j.occurred_at < ?
		  AND (? = 0 OR j.subject_id = ?)
		ORDER BY j.occurred_at, j.id`, from, to, subjectID, subjectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TaxRow
	for rows.Next() {
		var item TaxRow
		if err := rows.Scan(&item.OccurredAt, &item.EntryType, &item.Category, &item.Vendor,
			&item.AmountCNY, &item.Currency, &item.Source, &item.Note); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (r *Repository) CreateArchive(ctx context.Context, a *FinanceArchive) (*FinanceArchive, error) {
	summary := "{}"
	if len(a.Summary) > 0 {
		summary = string(a.Summary)
	}
	var id int64
	var createdAt time.Time
	err := r.queryRow(ctx, `INSERT INTO `+tableArchive+` (year, subject_id, scope, summary, row_count, created_by)
		VALUES (?, ?, ?, ?::jsonb, ?, ?) RETURNING id, created_at`,
		a.Year, a.SubjectID, a.Scope, summary, a.RowCount, a.CreatedBy).Scan(&id, &createdAt)
	if err != nil {
		return nil, err
	}
	a.ID = id
	a.CreatedAt = createdAt
	return a, nil
}

func (r *Repository) ListArchives(ctx context.Context, year int, subjectID int64) ([]FinanceArchive, error) {
	conditions := []string{"1=1"}
	args := []any{}
	if year > 0 {
		conditions = append(conditions, "year = ?")
		args = append(args, year)
	}
	if subjectID > 0 {
		conditions = append(conditions, "subject_id = ?")
		args = append(args, subjectID)
	}
	rows, err := r.query(ctx, `SELECT id, year, subject_id, scope, summary::text, row_count, created_by, created_at
		FROM `+tableArchive+` WHERE `+strings.Join(conditions, " AND ")+`
		ORDER BY year DESC, created_at DESC LIMIT 100`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FinanceArchive
	for rows.Next() {
		var item FinanceArchive
		var subjectID sql.NullInt64
		var summary string
		if err := rows.Scan(&item.ID, &item.Year, &subjectID, &item.Scope, &summary, &item.RowCount,
			&item.CreatedBy, &item.CreatedAt); err != nil {
			return nil, err
		}
		if subjectID.Valid {
			item.SubjectID = &subjectID.Int64
		}
		item.Summary = []byte(summary)
		out = append(out, item)
	}
	return out, rows.Err()
}
