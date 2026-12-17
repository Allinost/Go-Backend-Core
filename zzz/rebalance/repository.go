package rebalance

import (
	"context"
	"database/sql"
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
