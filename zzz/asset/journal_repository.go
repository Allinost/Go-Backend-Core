package asset

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"github.com/Allinost/go-backend-core/internal/pkg/dbutil"
)

const (
	tableJournal = "zzz_asset_journal"
	tablePosting = "zzz_asset_posting"
	tableTrash   = "zzz_asset_journal_trash"

	journalColumns = `id, subject_id, entry_type, occurred_at, posted_at, category_id, COALESCE(vendor, ''),
		COALESCE(array_to_json(tags)::text, '[]'), COALESCE(note, ''), COALESCE(source, 'manual'), COALESCE(external_id, ''),
		status, voided_at, COALESCE(created_by, ''), created_at`
	postingColumns = `id, journal_id, account_id, amount::text, currency, amount_cny::text, category_id,
		COALESCE(memo, ''), created_at`
)

func scanJournal(row rowScanner) (*Journal, error) {
	var j Journal
	var subjectID, categoryID sql.NullInt64
	var postedAt, voidedAt sql.NullTime
	var tagsJSON string
	if err := row.Scan(&j.ID, &subjectID, &j.EntryType, &j.OccurredAt, &postedAt, &categoryID,
		&j.Vendor, &tagsJSON, &j.Note, &j.Source, &j.ExternalID, &j.Status, &voidedAt,
		&j.CreatedBy, &j.CreatedAt); err != nil {
		return nil, err
	}
	j.Tags = []string{}
	if strings.TrimSpace(tagsJSON) != "" {
		if err := json.Unmarshal([]byte(tagsJSON), &j.Tags); err != nil {
			return nil, err
		}
	}
	if subjectID.Valid {
		j.SubjectID = &subjectID.Int64
	}
	if categoryID.Valid {
		j.CategoryID = &categoryID.Int64
	}
	if postedAt.Valid {
		j.PostedAt = &postedAt.Time
	}
	if voidedAt.Valid {
		j.VoidedAt = &voidedAt.Time
	}
	return &j, nil
}

func scanPosting(row rowScanner) (*Posting, error) {
	var p Posting
	var categoryID sql.NullInt64
	if err := row.Scan(&p.ID, &p.JournalID, &p.AccountID, &p.Amount, &p.Currency,
		&p.AmountCNY, &categoryID, &p.Memo, &p.CreatedAt); err != nil {
		return nil, err
	}
	if categoryID.Valid {
		p.CategoryID = &categoryID.Int64
	}
	return &p, nil
}

func (r *Repository) GetJournal(ctx context.Context, id int64) (*Journal, error) {
	j, err := scanJournal(r.queryRow(ctx, "SELECT "+journalColumns+" FROM "+tableJournal+" WHERE id = ?", id))
	if err != nil {
		return nil, err
	}
	postings, err := r.ListPostings(ctx, id)
	if err != nil {
		return nil, err
	}
	j.Postings = postings
	return j, nil
}

func (r *Repository) GetJournalByExternal(ctx context.Context, source, externalID string) (*Journal, error) {
	if externalID == "" {
		return nil, sql.ErrNoRows
	}
	j, err := scanJournal(r.queryRow(ctx, "SELECT "+journalColumns+" FROM "+tableJournal+
		" WHERE source = ? AND external_id = ? AND status = 'posted'", source, externalID))
	if err != nil {
		return nil, err
	}
	postings, err := r.ListPostings(ctx, j.ID)
	if err != nil {
		return nil, err
	}
	j.Postings = postings
	return j, nil
}

func (r *Repository) ListPostings(ctx context.Context, journalID int64) ([]Posting, error) {
	rows, err := r.query(ctx, "SELECT "+postingColumns+" FROM "+tablePosting+
		" WHERE journal_id = ? ORDER BY id", journalID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []Posting
	for rows.Next() {
		p, err := scanPosting(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *p)
	}
	return items, rows.Err()
}

func (r *Repository) CreateJournalWithPostings(ctx context.Context, j *Journal, postings []Posting) (*Journal, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	var id int64
	err = tx.QueryRowContext(ctx, dbutil.Rebind(`INSERT INTO `+tableJournal+`
		(subject_id, entry_type, occurred_at, posted_at, category_id, vendor, tags, note, source, external_id, status, created_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`),
		j.SubjectID, j.EntryType, j.OccurredAt, j.PostedAt, j.CategoryID, j.Vendor, j.Tags, j.Note,
		j.Source, j.ExternalID, j.Status, j.CreatedBy).Scan(&id)
	if err != nil {
		return nil, err
	}
	j.ID = id
	for i := range postings {
		p := &postings[i]
		p.JournalID = id
		err = tx.QueryRowContext(ctx, dbutil.Rebind(`INSERT INTO `+tablePosting+`
			(journal_id, account_id, amount, currency, amount_cny, category_id, memo)
			VALUES (?, ?, ?::numeric, ?, ?::numeric, ?, ?) RETURNING id`),
			id, p.AccountID, p.Amount, p.Currency, p.AmountCNY, p.CategoryID, p.Memo).Scan(&p.ID)
		if err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, dbutil.Rebind(
			`UPDATE `+tableAccount+` SET balance = balance + ?::numeric, updated_at = now() WHERE id = ?`),
			p.Amount, p.AccountID); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	j.Postings = postings
	return j, nil
}

func (r *Repository) ListJournals(ctx context.Context, req *ListJournalsReq) ([]Journal, bool, int, error) {
	return r.ListJournalsScoped(ctx, req, nil, false)
}

// ListJournalsScoped 按允许账户 ID 过滤凭证；仅返回全部分录账户均可读的凭证。
func (r *Repository) ListJournalsScoped(ctx context.Context, req *ListJournalsReq, accountIDs []int64, restricted bool) ([]Journal, bool, int, error) {
	conditions := []string{"1=1"}
	args := []any{}
	if req.SubjectID != nil {
		conditions = append(conditions, "j.subject_id = ?")
		args = append(args, *req.SubjectID)
	}
	if req.EntryType != "" {
		conditions = append(conditions, "j.entry_type = ?")
		args = append(args, req.EntryType)
	}
	if req.From != "" {
		if t, err := parseDateTime(req.From); err == nil {
			conditions = append(conditions, "j.occurred_at >= ?")
			args = append(args, t)
		}
	}
	if req.To != "" {
		if t, err := parseDateTime(req.To); err == nil {
			conditions = append(conditions, "j.occurred_at < ?")
			args = append(args, t)
		}
	}
	if restricted {
		if len(accountIDs) == 0 {
			conditions = append(conditions, "FALSE")
		} else {
			placeholders := strings.TrimSuffix(strings.Repeat("?,", len(accountIDs)), ",")
			conditions = append(conditions, "EXISTS (SELECT 1 FROM "+tablePosting+" p WHERE p.journal_id = j.id) AND NOT EXISTS ("+
				"SELECT 1 FROM "+tablePosting+" p WHERE p.journal_id = j.id AND p.account_id NOT IN ("+placeholders+"))")
			for _, id := range accountIDs {
				args = append(args, id)
			}
		}
	}
	where := strings.Join(conditions, " AND ")
	var total int
	if err := r.queryRow(ctx, "SELECT COUNT(*) FROM "+tableJournal+" j WHERE "+where, args...).Scan(&total); err != nil {
		return nil, false, 0, err
	}
	query := "SELECT " + journalColumns + " FROM " + tableJournal + " j WHERE " + where +
		" ORDER BY j.occurred_at DESC, j.id DESC LIMIT ? OFFSET ?"
	queryArgs := append(append([]any{}, args...), req.PageSize+1, req.Offset())
	rows, err := r.query(ctx, query, queryArgs...)
	if err != nil {
		return nil, false, 0, err
	}
	defer rows.Close()
	var items []Journal
	for rows.Next() {
		j, err := scanJournal(rows)
		if err != nil {
			return nil, false, 0, err
		}
		items = append(items, *j)
	}
	if err := rows.Err(); err != nil {
		return nil, false, 0, err
	}
	rows.Close()
	hasMore := len(items) > req.PageSize
	if hasMore {
		items = items[:req.PageSize]
	}
	for i := range items {
		postings, err := r.ListPostings(ctx, items[i].ID)
		if err != nil {
			return nil, false, 0, err
		}
		items[i].Postings = postings
	}
	return items, hasMore, total, nil
}

// DerivedBalances 返回账户余额 = SUM(已过账 posting.amount)。
func (r *Repository) DerivedBalances(ctx context.Context) (map[int64]string, error) {
	rows, err := r.query(ctx, `SELECT p.account_id, SUM(p.amount)::text
		FROM `+tablePosting+` p JOIN `+tableJournal+` j ON j.id = p.journal_id
		WHERE j.status = 'posted' GROUP BY p.account_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[int64]string)
	for rows.Next() {
		var id int64
		var amount string
		if err := rows.Scan(&id, &amount); err != nil {
			return nil, err
		}
		out[id] = amount
	}
	return out, rows.Err()
}

// LatestFxRate 返回某币种最近汇率（字符串，避免 float 精度损失）。
func (r *Repository) LatestFxRate(ctx context.Context, currency string, asOf time.Time) (string, bool, error) {
	var rate string
	err := r.queryRow(ctx, `SELECT rate_to_cny::text FROM `+tableFxRate+`
		WHERE currency = ? AND rate_date <= ?::date ORDER BY rate_date DESC, id DESC LIMIT 1`,
		strings.ToUpper(currency), asOf.Format("2006-01-02")).Scan(&rate)
	if isNotFound(err) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return rate, true, nil
}

// JournalBillRows 复式账单：按 expense/revenue 科目侧取数。
func (r *Repository) JournalBillRows(ctx context.Context, from, to time.Time) ([]JournalBillRow, error) {
	return r.JournalBillRowsScoped(ctx, from, to, nil, false)
}

// JournalBillRowsScoped 按允许账户 ID 过滤复式账单聚合。
func (r *Repository) JournalBillRowsScoped(ctx context.Context, from, to time.Time, accountIDs []int64, restricted bool) ([]JournalBillRow, error) {
	if restricted && len(accountIDs) == 0 {
		return []JournalBillRow{}, nil
	}
	query := `SELECT j.entry_type, COALESCE(p.category_id, 0), COALESCE(c.name, '未分类'),
		COALESCE(j.source, ''), SUM(p.amount)::text
		FROM ` + tableJournal + ` j
		JOIN ` + tablePosting + ` p ON p.journal_id = j.id
		JOIN ` + tableAccount + ` a ON a.id = p.account_id
		LEFT JOIN ` + tableCategory + ` c ON c.id = p.category_id
		WHERE j.status = 'posted'
		  AND j.occurred_at >= ? AND j.occurred_at < ?
		  AND ((j.entry_type = 'expense' AND a.account_type = 'expense')
		    OR (j.entry_type = 'income' AND a.account_type = 'revenue'))`
	args := []any{from, to}
	if restricted {
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(accountIDs)), ",")
		query += " AND p.account_id IN (" + placeholders + ")"
		for _, id := range accountIDs {
			args = append(args, id)
		}
	}
	query += `
		GROUP BY j.entry_type, p.category_id, c.name, j.source
		ORDER BY j.entry_type, SUM(p.amount) DESC`
	rows, err := r.query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []JournalBillRow
	for rows.Next() {
		var row JournalBillRow
		if err := rows.Scan(&row.EntryType, &row.CategoryID, &row.CategoryName, &row.Source, &row.Amount); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// TrashJournal 将凭证快照写入回收站并物理删除。
func (r *Repository) TrashJournal(ctx context.Context, id int64, actor, reason string, purgeAfter time.Time) error {
	j, err := r.GetJournal(ctx, id)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(j)
	if err != nil {
		return err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, dbutil.Rebind(`INSERT INTO `+tableTrash+`
		(journal_id, payload, deleted_by, delete_reason, purge_after) VALUES (?, ?::jsonb, ?, ?, ?)`),
		id, string(payload), actor, reason, purgeAfter); err != nil {
		return err
	}
	for _, p := range j.Postings {
		if _, err := tx.ExecContext(ctx, dbutil.Rebind(
			`UPDATE `+tableAccount+` SET balance = balance - ?::numeric, updated_at = now() WHERE id = ?`),
			p.Amount, p.AccountID); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, dbutil.Rebind(`DELETE FROM `+tableJournal+` WHERE id = ?`), id); err != nil {
		return err
	}
	return tx.Commit()
}

// ListTrash 列出未过期回收站条目。
func (r *Repository) ListTrash(ctx context.Context) ([]TrashEntry, error) {
	rows, err := r.query(ctx, `SELECT id, journal_id, payload::text, deleted_by, delete_reason, deleted_at, purge_after
		FROM `+tableTrash+` WHERE purge_after > now() ORDER BY deleted_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]TrashEntry, 0)
	for rows.Next() {
		e, err := scanTrashEntry(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *e)
	}
	return items, rows.Err()
}

func scanTrashEntry(row rowScanner) (*TrashEntry, error) {
	var e TrashEntry
	var payload string
	if err := row.Scan(&e.ID, &e.JournalID, &payload, &e.DeletedBy, &e.DeleteReason, &e.DeletedAt, &e.PurgeAfter); err != nil {
		return nil, err
	}
	e.Payload = []byte(payload)
	return &e, nil
}

// GetTrashEntry 读取指定回收站条目（含原始凭证快照）。
func (r *Repository) GetTrashEntry(ctx context.Context, id int64) (*TrashEntry, error) {
	return scanTrashEntry(r.queryRow(ctx, `SELECT id, journal_id, payload::text, deleted_by, delete_reason, deleted_at, purge_after
		FROM `+tableTrash+` WHERE id = ?`, id))
}

// RestoreJournal 从回收站恢复凭证与分录。
func (r *Repository) RestoreJournal(ctx context.Context, trashID int64) (*Journal, error) {
	var payload []byte
	if err := r.queryRow(ctx, `SELECT payload::text FROM `+tableTrash+` WHERE id = ?`, trashID).Scan(&payload); err != nil {
		return nil, err
	}
	var j Journal
	if err := json.Unmarshal(payload, &j); err != nil {
		return nil, err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, dbutil.Rebind(`INSERT INTO `+tableJournal+`
		(id, subject_id, entry_type, occurred_at, posted_at, category_id, vendor, tags, note, source, external_id, status, created_by, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
		j.ID, j.SubjectID, j.EntryType, j.OccurredAt, j.PostedAt, j.CategoryID, j.Vendor, j.Tags, j.Note,
		j.Source, j.ExternalID, j.Status, j.CreatedBy, j.CreatedAt); err != nil {
		return nil, err
	}
	for i := range j.Postings {
		p := &j.Postings[i]
		if _, err := tx.ExecContext(ctx, dbutil.Rebind(`INSERT INTO `+tablePosting+`
			(id, journal_id, account_id, amount, currency, amount_cny, category_id, memo, created_at)
			VALUES (?, ?, ?, ?::numeric, ?, ?::numeric, ?, ?, ?)`),
			p.ID, j.ID, p.AccountID, p.Amount, p.Currency, p.AmountCNY, p.CategoryID, p.Memo, p.CreatedAt); err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, dbutil.Rebind(
			`UPDATE `+tableAccount+` SET balance = balance + ?::numeric, updated_at = now() WHERE id = ?`),
			p.Amount, p.AccountID); err != nil {
			return nil, err
		}
	}
	if _, err := tx.ExecContext(ctx, dbutil.Rebind(`DELETE FROM `+tableTrash+` WHERE id = ?`), trashID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return r.GetJournal(ctx, j.ID)
}

// PurgeExpiredTrash 清理过期回收站。
func (r *Repository) PurgeExpiredTrash(ctx context.Context) (int64, error) {
	res, err := r.exec(ctx, `DELETE FROM `+tableTrash+` WHERE purge_after <= now()`)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}
