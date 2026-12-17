package rebalance

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Allinost/go-backend-core/internal/pkg/dbutil"
)

const (
	tableProfiles = "zzz_rebalance_profile"
	tableTargets  = "zzz_rebalance_target"
	profileCols   = `id, subject_id, owner_user_id, name, currency, drift_threshold_percent,
		status, note, deleted, deleted_at, created_by, updated_by, created_at, updated_at`
	targetCols = `id, profile_id, asset_class, target_percent, tolerance_percent, created_at, updated_at`
)

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository { return &Repository{db: db} }

func (r *Repository) query(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	return r.db.QueryContext(ctx, dbutil.Rebind(q), args...)
}

func (r *Repository) queryRow(ctx context.Context, q string, args ...any) *sql.Row {
	return r.db.QueryRowContext(ctx, dbutil.Rebind(q), args...)
}

func (r *Repository) exec(ctx context.Context, q string, args ...any) (sql.Result, error) {
	return r.db.ExecContext(ctx, dbutil.Rebind(q), args...)
}

func scanProfile(scanner interface{ Scan(dest ...any) error }) (*Profile, error) {
	var p Profile
	var subjectID sql.NullInt64
	var deletedAt sql.NullTime
	if err := scanner.Scan(&p.ID, &subjectID, &p.OwnerUserID, &p.Name, &p.Currency,
		&p.DriftThresholdPercent, &p.Status, &p.Note, &p.Deleted, &deletedAt,
		&p.CreatedBy, &p.UpdatedBy, &p.CreatedAt, &p.UpdatedAt); err != nil {
		return nil, err
	}
	if subjectID.Valid {
		v := subjectID.Int64
		p.SubjectID = &v
	}
	if deletedAt.Valid {
		v := deletedAt.Time
		p.DeletedAt = &v
	}
	return &p, nil
}

func (r *Repository) ListProfiles(ctx context.Context, req *ListProfilesReq, scope AccessScope) ([]Profile, error) {
	conds := []string{"deleted = false"}
	args := []any{}
	if req != nil && req.SubjectID != nil && *req.SubjectID > 0 {
		conds = append(conds, "subject_id = ?")
		args = append(args, *req.SubjectID)
	}
	if req != nil && strings.TrimSpace(req.Status) != "" {
		conds = append(conds, "status = ?")
		args = append(args, strings.ToLower(strings.TrimSpace(req.Status)))
	}
	if req != nil && strings.TrimSpace(req.Keyword) != "" {
		kw := "%" + strings.TrimSpace(req.Keyword) + "%"
		conds = append(conds, "(name ILIKE ? OR note ILIKE ?)")
		args = append(args, kw, kw)
	}
	if !scope.All {
		conds = append(conds, `(owner_user_id = ? OR (subject_id IS NOT NULL AND EXISTS (
			SELECT 1 FROM zzz_fin_subject s
			WHERE s.id = subject_id AND s.deleted = false
			  AND (s.owner_user_id = ? OR EXISTS (
				SELECT 1 FROM zzz_fin_subject_member m WHERE m.subject_id = s.id AND m.user_id = ?
			  ))
		)))`)
		args = append(args, scope.UserID, scope.UserID, scope.UserID)
	}
	q := fmt.Sprintf(`SELECT %s FROM %s WHERE %s ORDER BY created_at DESC, id DESC`,
		profileCols, tableProfiles, strings.Join(conds, " AND "))
	rows, err := r.query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]Profile, 0)
	for rows.Next() {
		p, err := scanProfile(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *p)
	}
	return items, rows.Err()
}

func (r *Repository) GetProfile(ctx context.Context, id int64) (*Profile, error) {
	row := r.queryRow(ctx, fmt.Sprintf(`SELECT %s FROM %s WHERE id = ? AND deleted = false`, profileCols, tableProfiles), id)
	return scanProfile(row)
}

func (r *Repository) CreateProfile(ctx context.Context, p *Profile) (*Profile, error) {
	var id int64
	err := r.queryRow(ctx, fmt.Sprintf(`INSERT INTO %s
		(subject_id, owner_user_id, name, currency, drift_threshold_percent, status, note, created_by, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`, tableProfiles),
		p.SubjectID, p.OwnerUserID, p.Name, p.Currency, p.DriftThresholdPercent, p.Status, p.Note,
		p.CreatedBy, p.UpdatedBy).Scan(&id)
	if err != nil {
		return nil, err
	}
	return r.GetProfile(ctx, id)
}

func (r *Repository) UpdateProfile(ctx context.Context, p *Profile) error {
	res, err := r.exec(ctx, fmt.Sprintf(`UPDATE %s SET
		subject_id = ?, name = ?, currency = ?, drift_threshold_percent = ?, status = ?, note = ?,
		updated_by = ?, updated_at = now() WHERE id = ? AND deleted = false`, tableProfiles),
		p.SubjectID, p.Name, p.Currency, p.DriftThresholdPercent, p.Status, p.Note, p.UpdatedBy, p.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) DeleteProfile(ctx context.Context, id int64, actor string) error {
	res, err := r.exec(ctx, fmt.Sprintf(`UPDATE %s SET deleted = true, deleted_at = now(),
		updated_by = ?, updated_at = now() WHERE id = ? AND deleted = false`, tableProfiles), actor, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) ListTargets(ctx context.Context, profileID int64) ([]Target, error) {
	rows, err := r.query(ctx, fmt.Sprintf(`SELECT %s FROM %s WHERE profile_id = ?
		ORDER BY target_percent DESC, asset_class ASC`, targetCols, tableTargets), profileID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]Target, 0)
	for rows.Next() {
		var t Target
		if err := rows.Scan(&t.ID, &t.ProfileID, &t.AssetClass, &t.TargetPercent,
			&t.TolerancePercent, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, t)
	}
	return items, rows.Err()
}

func (r *Repository) ReplaceTargets(ctx context.Context, profileID int64, items []TargetItem) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, dbutil.Rebind(fmt.Sprintf(`DELETE FROM %s WHERE profile_id = ?`, tableTargets)), profileID); err != nil {
		return err
	}
	for _, item := range items {
		if _, err = tx.ExecContext(ctx, dbutil.Rebind(fmt.Sprintf(`INSERT INTO %s
			(profile_id, asset_class, target_percent, tolerance_percent) VALUES (?, ?, ?, ?)`, tableTargets)),
			profileID, item.AssetClass, item.TargetPercent, item.TolerancePercent); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *Repository) ListWorksheetAccounts(ctx context.Context, subjectID *int64) ([]worksheetAssetAccount, error) {
	q := `SELECT id, name, COALESCE(account_type, ''), COALESCE(currency, 'CNY'),
		COALESCE(liquidity_class, 'liquid'), COALESCE(asset_class, ''), COALESCE(ia_account_id, ''),
		COALESCE(balance, 0), COALESCE(include_in_assets, true)
		FROM zzz_asset_account WHERE deleted = false`
	args := []any{}
	if subjectID != nil && *subjectID > 0 {
		q += ` AND subject_id = ?`
		args = append(args, *subjectID)
	}
	q += ` ORDER BY id ASC`
	rows, err := r.query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]worksheetAssetAccount, 0)
	for rows.Next() {
		var a worksheetAssetAccount
		if err := rows.Scan(&a.ID, &a.Name, &a.AccountType, &a.Currency, &a.LiquidityClass,
			&a.AssetClass, &a.IAAccountID, &a.Balance, &a.IncludeInAssets); err != nil {
			return nil, err
		}
		items = append(items, a)
	}
	return items, rows.Err()
}

func (r *Repository) ListWorksheetItems(ctx context.Context, subjectID *int64) ([]worksheetAssetItem, error) {
	if subjectID != nil && *subjectID > 0 {
		// 独立条目无主体归属，按主体过滤时不纳入工作表。
		return []worksheetAssetItem{}, nil
	}
	rows, err := r.query(ctx, `SELECT name, COALESCE(item_type, ''), COALESCE(currency, 'CNY'),
		COALESCE(asset_class, ''), COALESCE(amount, 0), COALESCE(balance, 0), COALESCE(include_in_assets, true)
		FROM zzz_asset_item WHERE deleted = false AND account_id IS NULL ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]worksheetAssetItem, 0)
	for rows.Next() {
		var it worksheetAssetItem
		if err := rows.Scan(&it.Name, &it.ItemType, &it.Currency, &it.AssetClass,
			&it.Amount, &it.Balance, &it.IncludeInAssets); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

func (r *Repository) WorksheetAssetFx(ctx context.Context) (map[string]float64, error) {
	rows, err := r.query(ctx, `SELECT DISTINCT ON (currency) currency, rate_to_cny
		FROM zzz_asset_fx_rate ORDER BY currency, rate_date DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]float64{}
	for rows.Next() {
		var ccy string
		var rate float64
		if err := rows.Scan(&ccy, &rate); err != nil {
			return nil, err
		}
		out[strings.ToUpper(ccy)] = rate
	}
	return out, rows.Err()
}

func (r *Repository) WorksheetIAExists(ctx context.Context, subjectID *int64) (map[string]bool, error) {
	q := `SELECT id FROM zzz_ia_accounts WHERE 1=1`
	args := []any{}
	if subjectID != nil && *subjectID > 0 {
		q += ` AND subject_id = ?`
		args = append(args, *subjectID)
	}
	rows, err := r.query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

func (r *Repository) WorksheetIAHoldings(ctx context.Context, subjectID *int64) ([]worksheetIAHolding, error) {
	q := `SELECT p.account_id, COALESCE(p.currency, 'CNY'), COALESCE(a.asset_class, ''), COALESCE(a.asset_type, ''),
		COALESCE(SUM(p.shares * CASE WHEN COALESCE(p.last_price, 0) > 0 THEN p.last_price ELSE COALESCE(p.avg_cost, 0) END), 0)
		FROM zzz_ia_positions p
		JOIN zzz_ia_accounts ac ON ac.id = p.account_id
		LEFT JOIN zzz_ia_assets a ON a.id = p.asset_id
		WHERE p.status = 'holding'`
	args := []any{}
	if subjectID != nil && *subjectID > 0 {
		q += ` AND ac.subject_id = ?`
		args = append(args, *subjectID)
	}
	q += ` GROUP BY p.account_id, COALESCE(p.currency, 'CNY'), COALESCE(a.asset_class, ''), COALESCE(a.asset_type, '')
		ORDER BY p.account_id, COALESCE(p.currency, 'CNY'), COALESCE(a.asset_class, ''), COALESCE(a.asset_type, '')`
	rows, err := r.query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]worksheetIAHolding, 0)
	for rows.Next() {
		var h worksheetIAHolding
		if err := rows.Scan(&h.AccountID, &h.Currency, &h.AssetClass, &h.AssetType, &h.Value); err != nil {
			return nil, err
		}
		items = append(items, h)
	}
	return items, rows.Err()
}

func (r *Repository) WorksheetIACash(ctx context.Context, subjectID *int64) ([]worksheetIACash, error) {
	q := `SELECT c.account_id, COALESCE(c.currency, 'CNY'),
		COALESCE(SUM(CASE WHEN c.flow_type IN ('deposit', 'transfer_in') THEN c.amount ELSE -c.amount END), 0)
		FROM zzz_ia_cash_flows c
		JOIN zzz_ia_accounts ac ON ac.id = c.account_id
		WHERE 1 = 1`
	args := []any{}
	if subjectID != nil && *subjectID > 0 {
		q += ` AND ac.subject_id = ?`
		args = append(args, *subjectID)
	}
	q += ` GROUP BY c.account_id, COALESCE(c.currency, 'CNY')
		ORDER BY c.account_id, COALESCE(c.currency, 'CNY')`
	rows, err := r.query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]worksheetIACash, 0)
	for rows.Next() {
		var c worksheetIACash
		if err := rows.Scan(&c.AccountID, &c.Currency, &c.Balance); err != nil {
			return nil, err
		}
		items = append(items, c)
	}
	return items, rows.Err()
}

func (r *Repository) WorksheetIAFx(ctx context.Context) (map[string]float64, error) {
	rows, err := r.query(ctx, `SELECT f.base_ccy, f.quote_ccy, f.rate FROM zzz_ia_fx_rates f
		JOIN (
			SELECT base_ccy, quote_ccy, MAX(CONCAT(rate_date, LPAD(id::text, 10, '0'))) AS mk
			FROM zzz_ia_fx_rates GROUP BY base_ccy, quote_ccy
		) m ON f.base_ccy = m.base_ccy AND f.quote_ccy = m.quote_ccy
			AND CONCAT(f.rate_date, LPAD(f.id::text, 10, '0')) = m.mk`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]float64{}
	for rows.Next() {
		var base, quote string
		var rate float64
		if err := rows.Scan(&base, &quote, &rate); err != nil {
			return nil, err
		}
		out[strings.ToUpper(base)+"->"+strings.ToUpper(quote)] = rate
	}
	return out, rows.Err()
}

const draftCols = `id, profile_id, owner_user_id, name, to_char(as_of, 'YYYY-MM-DD'), payload, created_by, created_at`

func scanDraft(scanner interface{ Scan(dest ...any) error }) (*Draft, error) {
	var d Draft
	var payload []byte
	if err := scanner.Scan(&d.ID, &d.ProfileID, &d.OwnerUserID, &d.Name, &d.AsOf, &payload, &d.CreatedBy, &d.CreatedAt); err != nil {
		return nil, err
	}
	if len(payload) == 0 {
		payload = []byte("{}")
	}
	d.Payload = json.RawMessage(payload)
	return &d, nil
}

func (r *Repository) CreateDraft(ctx context.Context, d *Draft, payload []byte) (*Draft, error) {
	var id int64
	err := r.queryRow(ctx, `INSERT INTO zzz_rebalance_draft
		(profile_id, owner_user_id, name, as_of, payload, created_by)
		VALUES (?, ?, ?, ?::date, ?::jsonb, ?) RETURNING id`,
		d.ProfileID, d.OwnerUserID, d.Name, d.AsOf, string(payload), d.CreatedBy).Scan(&id)
	if err != nil {
		return nil, err
	}
	return r.GetDraft(ctx, id)
}

func (r *Repository) GetDraft(ctx context.Context, id int64) (*Draft, error) {
	row := r.queryRow(ctx, fmt.Sprintf(`SELECT %s FROM zzz_rebalance_draft WHERE id = ?`, draftCols), id)
	return scanDraft(row)
}

func (r *Repository) ListDrafts(ctx context.Context, profileID int64) ([]Draft, error) {
	rows, err := r.query(ctx, fmt.Sprintf(`SELECT %s FROM zzz_rebalance_draft
		WHERE profile_id = ? ORDER BY created_at DESC, id DESC`, draftCols), profileID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]Draft, 0)
	for rows.Next() {
		d, err := scanDraft(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *d)
	}
	return items, rows.Err()
}

func (r *Repository) DeleteDraft(ctx context.Context, id int64) error {
	res, err := r.exec(ctx, `DELETE FROM zzz_rebalance_draft WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) SubjectAccessible(ctx context.Context, subjectID, userID int64, all bool) (bool, bool, error) {
	var owner sql.NullInt64
	err := r.queryRow(ctx, `SELECT owner_user_id FROM zzz_fin_subject WHERE id = ? AND deleted = false`, subjectID).Scan(&owner)
	if err == sql.ErrNoRows {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	if all || (owner.Valid && owner.Int64 == userID) {
		return true, true, nil
	}
	var member bool
	if err := r.queryRow(ctx, `SELECT EXISTS(SELECT 1 FROM zzz_fin_subject_member WHERE subject_id = ? AND user_id = ?)`,
		subjectID, userID).Scan(&member); err != nil {
		return true, false, err
	}
	return true, member, nil
}
