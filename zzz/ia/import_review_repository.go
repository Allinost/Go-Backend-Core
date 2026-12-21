package ia

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
)

const (
	tableImportBatch = "zzz_ia_import_batch"
	tableImportRow   = "zzz_ia_import_row"
)

const importBatchColumns = `id, account_id, source, COALESCE(filename,''), status, auto_create,
	COALESCE(default_type,''), total_rows, imported_rows, duplicate_rows, pending_review_rows,
	confirmed_rows, ignored_rows, COALESCE(created_by,''), created_at, updated_at`

const importRowColumns = `id, batch_id, line_no, status, COALESCE(raw_row::text,'{}'),
	COALESCE(raw_line,''), COALESCE(parsed::text,'{}'), COALESCE(warnings::text,'[]'),
	COALESCE(errors::text,'[]'), transaction_id, COALESCE(asset_id,''), COALESCE(reviewed_by,''),
	reviewed_at, COALESCE(review_note,''), created_at, updated_at`

const importRowColumnsAliased = `r.id, r.batch_id, r.line_no, r.status, COALESCE(r.raw_row::text,'{}'),
	COALESCE(r.raw_line,''), COALESCE(r.parsed::text,'{}'), COALESCE(r.warnings::text,'[]'),
	COALESCE(r.errors::text,'[]'), r.transaction_id, COALESCE(r.asset_id,''), COALESCE(r.reviewed_by,''),
	r.reviewed_at, COALESCE(r.review_note,''), r.created_at, r.updated_at`

func scanImportBatch(scanner interface{ Scan(dest ...any) error }) (*ImportBatch, error) {
	var b ImportBatch
	if err := scanner.Scan(
		&b.ID, &b.AccountID, &b.Source, &b.Filename, &b.Status, &b.AutoCreate,
		&b.DefaultType, &b.TotalRows, &b.ImportedRows, &b.DuplicateRows, &b.PendingReviewRows,
		&b.ConfirmedRows, &b.IgnoredRows, &b.CreatedBy, &b.CreatedAt, &b.UpdatedAt,
	); err != nil {
		return nil, err
	}
	return &b, nil
}

func scanImportRow(scanner interface{ Scan(dest ...any) error }) (*ImportReviewRow, error) {
	var r ImportReviewRow
	var rawText, parsedText, warningsText, errorsText string
	var txID sql.NullInt64
	var reviewedAt sql.NullTime
	if err := scanner.Scan(
		&r.ID, &r.BatchID, &r.LineNo, &r.Status, &rawText, &r.RawLine, &parsedText,
		&warningsText, &errorsText, &txID, &r.AssetID, &r.ReviewedBy, &reviewedAt,
		&r.ReviewNote, &r.CreatedAt, &r.UpdatedAt,
	); err != nil {
		return nil, err
	}
	if rawText != "" {
		_ = json.Unmarshal([]byte(rawText), &r.RawRow)
	}
	if r.RawRow == nil {
		r.RawRow = map[string]any{}
	}
	if parsedText != "" {
		_ = json.Unmarshal([]byte(parsedText), &r.Parsed)
	}
	if warningsText != "" {
		_ = json.Unmarshal([]byte(warningsText), &r.Warnings)
	}
	if r.Warnings == nil {
		r.Warnings = []string{}
	}
	if errorsText != "" {
		_ = json.Unmarshal([]byte(errorsText), &r.Errors)
	}
	if r.Errors == nil {
		r.Errors = []string{}
	}
	if txID.Valid {
		r.TransactionID = txID.Int64
	}
	if reviewedAt.Valid {
		t := reviewedAt.Time
		r.ReviewedAt = &t
	}
	return &r, nil
}

func jsonString(v any, fallback string) string {
	data, err := json.Marshal(v)
	if err != nil || len(data) == 0 {
		return fallback
	}
	return string(data)
}

func jsonStringSlice(items []string) string {
	if items == nil {
		items = []string{}
	}
	return jsonString(items, "[]")
}

func (r *Repository) CreateImportBatch(ctx context.Context, batch *ImportBatch) (*ImportBatch, error) {
	if batch.Source == "" {
		batch.Source = "csv"
	}
	if batch.Status == "" {
		batch.Status = ImportBatchPendingReview
	}
	q := fmt.Sprintf(`INSERT INTO %s (account_id, source, filename, status, auto_create, default_type, created_by)
		VALUES (?,?,?,?,?,?,?) RETURNING id`, tableImportBatch)
	var id int64
	if err := r.queryRow(ctx, q, batch.AccountID, batch.Source, batch.Filename, batch.Status,
		batch.AutoCreate, batch.DefaultType, batch.CreatedBy).Scan(&id); err != nil {
		return nil, err
	}
	return r.GetImportBatch(ctx, id)
}

func (r *Repository) GetImportBatch(ctx context.Context, id int64) (*ImportBatch, error) {
	q := fmt.Sprintf(`SELECT %s FROM %s WHERE id = ?`, importBatchColumns, tableImportBatch)
	b, err := scanImportBatch(r.queryRow(ctx, q, id))
	if err == sql.ErrNoRows {
		return nil, NewIAError(ErrImportBatchNotFound)
	}
	return b, err
}

func (r *Repository) beginTx(ctx context.Context) (*sql.Tx, error) {
	return r.db.BeginTx(ctx, nil)
}

func (r *Repository) getImportBatchTx(ctx context.Context, tx *sql.Tx, id int64, forUpdate bool) (*ImportBatch, error) {
	q := fmt.Sprintf(`SELECT %s FROM %s WHERE id = ?`, importBatchColumns, tableImportBatch)
	if forUpdate {
		q += ` FOR UPDATE`
	}
	b, err := scanImportBatch(tx.QueryRowContext(ctx, rebind(q), id))
	if err == sql.ErrNoRows {
		return nil, NewIAError(ErrImportBatchNotFound)
	}
	return b, err
}

func (r *Repository) lockImportBatchTx(ctx context.Context, tx *sql.Tx, id int64) (*ImportBatch, error) {
	return r.getImportBatchTx(ctx, tx, id, true)
}

func (r *Repository) getImportRowTx(ctx context.Context, tx *sql.Tx, id int64, forUpdate bool) (*ImportReviewRow, error) {
	q := fmt.Sprintf(`SELECT %s FROM %s WHERE id = ?`, importRowColumns, tableImportRow)
	if forUpdate {
		q += ` FOR UPDATE`
	}
	row, err := scanImportRow(tx.QueryRowContext(ctx, rebind(q), id))
	if err == sql.ErrNoRows {
		return nil, NewIAError(ErrImportRowNotFound)
	}
	return row, err
}

func (r *Repository) updateImportRowTx(ctx context.Context, tx *sql.Tx, row *ImportReviewRow) (*ImportReviewRow, error) {
	var txID sql.NullInt64
	if row.TransactionID > 0 {
		txID = sql.NullInt64{Int64: row.TransactionID, Valid: true}
	}
	q := fmt.Sprintf(`UPDATE %s SET status = ?, raw_row = CAST(? AS jsonb), raw_line = ?, parsed = CAST(? AS jsonb),
		warnings = CAST(? AS jsonb), errors = CAST(? AS jsonb), transaction_id = ?, asset_id = ?,
		reviewed_by = ?, reviewed_at = ?, review_note = ?, updated_at = now() WHERE id = ?`, tableImportRow)
	res, err := tx.ExecContext(ctx, rebind(q), row.Status, jsonString(row.RawRow, "{}"), row.RawLine,
		jsonString(row.Parsed, "{}"), jsonStringSlice(row.Warnings), jsonStringSlice(row.Errors),
		txID, row.AssetID, row.ReviewedBy, row.ReviewedAt, row.ReviewNote, row.ID)
	if err != nil {
		return nil, err
	}
	if affected, aerr := res.RowsAffected(); aerr == nil && affected == 0 {
		return nil, NewIAError(ErrImportRowNotFound)
	}
	return r.getImportRowTx(ctx, tx, row.ID, false)
}

func (r *Repository) refreshImportBatchCountsTx(ctx context.Context, tx *sql.Tx, batchID int64) (*ImportBatch, error) {
	if _, err := r.lockImportBatchTx(ctx, tx, batchID); err != nil {
		return nil, err
	}
	q := fmt.Sprintf(`UPDATE %s b SET
		total_rows = (SELECT COUNT(*) FROM %s r WHERE r.batch_id = b.id),
		imported_rows = (SELECT COUNT(*) FROM %s r WHERE r.batch_id = b.id AND r.status = 'imported'),
		duplicate_rows = (SELECT COUNT(*) FROM %s r WHERE r.batch_id = b.id AND r.status = 'duplicate'),
		pending_review_rows = (SELECT COUNT(*) FROM %s r WHERE r.batch_id = b.id AND r.status = 'needs_review'),
		confirmed_rows = (SELECT COUNT(*) FROM %s r WHERE r.batch_id = b.id AND r.status = 'confirmed'),
		ignored_rows = (SELECT COUNT(*) FROM %s r WHERE r.batch_id = b.id AND r.status = 'ignored'),
		status = CASE WHEN (SELECT COUNT(*) FROM %s r WHERE r.batch_id = b.id AND r.status = 'needs_review') > 0
			THEN 'pending_review' ELSE 'completed' END,
		updated_at = now()
		WHERE b.id = ?`, tableImportBatch, tableImportRow, tableImportRow, tableImportRow,
		tableImportRow, tableImportRow, tableImportRow, tableImportRow)
	if _, err := tx.ExecContext(ctx, rebind(q), batchID); err != nil {
		return nil, err
	}
	return r.getImportBatchTx(ctx, tx, batchID, false)
}

func (r *Repository) RefreshImportBatchCounts(ctx context.Context, batchID int64) (*ImportBatch, error) {
	tx, err := r.beginTx(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	batch, err := r.refreshImportBatchCountsTx(ctx, tx, batchID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return batch, nil
}

func (r *Repository) ListImportBatches(ctx context.Context, req *ListImportBatchesReq) ([]ImportBatch, bool, int, error) {
	if req == nil {
		req = &ListImportBatchesReq{}
	}
	req.Normalize()
	conds := []string{"1=1"}
	args := []any{}
	if strings.TrimSpace(req.AccountID) != "" {
		conds = append(conds, "account_id = ?")
		args = append(args, strings.TrimSpace(req.AccountID))
	}
	if strings.TrimSpace(req.Status) != "" {
		conds = append(conds, "status = ?")
		args = append(args, strings.TrimSpace(req.Status))
	}
	where := strings.Join(conds, " AND ")
	var total int
	if err := r.queryRow(ctx, fmt.Sprintf(`SELECT COUNT(*) FROM %s WHERE %s`, tableImportBatch, where), args...).Scan(&total); err != nil {
		return nil, false, 0, err
	}
	q := fmt.Sprintf(`SELECT %s FROM %s WHERE %s ORDER BY id DESC LIMIT ? OFFSET ?`,
		importBatchColumns, tableImportBatch, where)
	rows, err := r.query(ctx, q, append(args, req.PageSize+1, req.Offset())...)
	if err != nil {
		return nil, false, 0, err
	}
	defer rows.Close()
	items := make([]ImportBatch, 0)
	for rows.Next() {
		b, err := scanImportBatch(rows)
		if err != nil {
			return nil, false, 0, err
		}
		items = append(items, *b)
	}
	if err := rows.Err(); err != nil {
		return nil, false, 0, err
	}
	hasMore := len(items) > req.PageSize
	if hasMore {
		items = items[:req.PageSize]
	}
	return items, hasMore, total, nil
}

func (r *Repository) CreateImportRow(ctx context.Context, row *ImportReviewRow) (*ImportReviewRow, error) {
	if row.Status == "" {
		row.Status = ImportRowNeedsReview
	}
	var txID sql.NullInt64
	if row.TransactionID > 0 {
		txID = sql.NullInt64{Int64: row.TransactionID, Valid: true}
	}
	q := fmt.Sprintf(`INSERT INTO %s (batch_id, line_no, status, raw_row, raw_line, parsed, warnings, errors,
		transaction_id, asset_id, reviewed_by, reviewed_at, review_note)
		VALUES (?,?,?,CAST(? AS jsonb),?,CAST(? AS jsonb),CAST(? AS jsonb),CAST(? AS jsonb),?,?,?,?,?)
		RETURNING id`, tableImportRow)
	var id int64
	if err := r.queryRow(ctx, q, row.BatchID, row.LineNo, row.Status,
		jsonString(row.RawRow, "{}"), row.RawLine, jsonString(row.Parsed, "{}"),
		jsonStringSlice(row.Warnings), jsonStringSlice(row.Errors), txID, row.AssetID,
		row.ReviewedBy, row.ReviewedAt, row.ReviewNote).Scan(&id); err != nil {
		return nil, err
	}
	return r.GetImportRow(ctx, id)
}

func (r *Repository) UpdateImportRow(ctx context.Context, row *ImportReviewRow) (*ImportReviewRow, error) {
	var txID sql.NullInt64
	if row.TransactionID > 0 {
		txID = sql.NullInt64{Int64: row.TransactionID, Valid: true}
	}
	effectiveNote := row.ReviewNote
	q := fmt.Sprintf(`UPDATE %s SET status = ?, raw_row = CAST(? AS jsonb), raw_line = ?, parsed = CAST(? AS jsonb),
		warnings = CAST(? AS jsonb), errors = CAST(? AS jsonb), transaction_id = ?, asset_id = ?,
		reviewed_by = ?, reviewed_at = ?, review_note = ?, updated_at = now() WHERE id = ?`, tableImportRow)
	res, err := r.exec(ctx, q, row.Status, jsonString(row.RawRow, "{}"), row.RawLine,
		jsonString(row.Parsed, "{}"), jsonStringSlice(row.Warnings), jsonStringSlice(row.Errors),
		txID, row.AssetID, row.ReviewedBy, row.ReviewedAt, effectiveNote, row.ID)
	if err != nil {
		return nil, err
	}
	if affected, aerr := res.RowsAffected(); aerr == nil && affected == 0 {
		return nil, NewIAError(ErrImportRowNotFound)
	}
	return r.GetImportRow(ctx, row.ID)
}

func (r *Repository) GetImportRow(ctx context.Context, id int64) (*ImportReviewRow, error) {
	q := fmt.Sprintf(`SELECT %s FROM %s WHERE id = ?`, importRowColumns, tableImportRow)
	row, err := scanImportRow(r.queryRow(ctx, q, id))
	if err == sql.ErrNoRows {
		return nil, NewIAError(ErrImportRowNotFound)
	}
	return row, err
}

func (r *Repository) ListImportReviewRows(ctx context.Context, req *ListImportReviewRowsReq) ([]ImportReviewRow, bool, int, error) {
	if req == nil {
		req = &ListImportReviewRowsReq{}
	}
	req.Normalize()
	conds := []string{"1=1"}
	args := []any{}
	join := ""
	if req.BatchID > 0 {
		conds = append(conds, "r.batch_id = ?")
		args = append(args, req.BatchID)
	}
	if strings.TrimSpace(req.AccountID) != "" {
		join = " JOIN " + tableImportBatch + " b ON b.id = r.batch_id"
		conds = append(conds, "b.account_id = ?")
		args = append(args, strings.TrimSpace(req.AccountID))
	}
	if strings.TrimSpace(req.Status) != "" {
		conds = append(conds, "r.status = ?")
		args = append(args, strings.TrimSpace(req.Status))
	}
	where := strings.Join(conds, " AND ")
	var total int
	countQ := fmt.Sprintf(`SELECT COUNT(*) FROM %s r%s WHERE %s`, tableImportRow, join, where)
	if err := r.queryRow(ctx, countQ, args...).Scan(&total); err != nil {
		return nil, false, 0, err
	}
	q := fmt.Sprintf(`SELECT %s FROM %s r%s WHERE %s ORDER BY r.id DESC LIMIT ? OFFSET ?`,
		importRowColumnsAliased, tableImportRow, join, where)
	rows, err := r.query(ctx, q, append(args, req.PageSize+1, req.Offset())...)
	if err != nil {
		return nil, false, 0, err
	}
	defer rows.Close()
	items := make([]ImportReviewRow, 0)
	for rows.Next() {
		row, err := scanImportRow(rows)
		if err != nil {
			return nil, false, 0, err
		}
		items = append(items, *row)
	}
	if err := rows.Err(); err != nil {
		return nil, false, 0, err
	}
	hasMore := len(items) > req.PageSize
	if hasMore {
		items = items[:req.PageSize]
	}
	return items, hasMore, total, nil
}
