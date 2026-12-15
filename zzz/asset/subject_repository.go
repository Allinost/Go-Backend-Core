package asset

import (
	"context"
	"database/sql"
	"strings"
	"time"
)

const (
	tableSubject       = "zzz_fin_subject"
	tableSubjectMember = "zzz_fin_subject_member"
	tableAccountShare  = "zzz_asset_account_share"

	subjectColumns = `id, name, subject_type, parent_id, owner_user_id, currency, include_in_stats, sort_order,
		status, COALESCE(note, ''), deleted, deleted_at, created_at, updated_at`
	subjectMemberColumns = `m.id, m.subject_id, m.user_id, m.role, m.created_at, COALESCE(u.username, ''), COALESCE(u.nickname, '')`
	accountShareColumns  = `id, account_id, subject_id, permission, granted_by, expire_at, created_at`
)

func scanSubject(row rowScanner) (*Subject, error) {
	var s Subject
	var parentID, ownerID sql.NullInt64
	var deletedAt sql.NullTime
	if err := row.Scan(&s.ID, &s.Name, &s.SubjectType, &parentID, &ownerID, &s.Currency,
		&s.IncludeInStats, &s.SortOrder, &s.Status, &s.Note, &s.Deleted, &deletedAt,
		&s.CreatedAt, &s.UpdatedAt); err != nil {
		return nil, err
	}
	if parentID.Valid {
		s.ParentID = &parentID.Int64
	}
	if ownerID.Valid {
		s.OwnerUserID = &ownerID.Int64
	}
	if deletedAt.Valid {
		s.DeletedAt = &deletedAt.Time
	}
	return &s, nil
}

func scanSubjectMember(row rowScanner) (*SubjectMember, error) {
	var m SubjectMember
	if err := row.Scan(&m.ID, &m.SubjectID, &m.UserID, &m.Role, &m.CreatedAt, &m.Username, &m.Nickname); err != nil {
		return nil, err
	}
	return &m, nil
}

func scanAccountShare(row rowScanner) (*AccountShare, error) {
	var s AccountShare
	var grantedBy sql.NullInt64
	var expireAt sql.NullTime
	if err := row.Scan(&s.ID, &s.AccountID, &s.SubjectID, &s.Permission, &grantedBy, &expireAt, &s.CreatedAt); err != nil {
		return nil, err
	}
	if grantedBy.Valid {
		s.GrantedBy = &grantedBy.Int64
	}
	if expireAt.Valid {
		s.ExpireAt = &expireAt.Time
	}
	return &s, nil
}

// ---------- 主体 ----------

func (r *Repository) ListSubjects(ctx context.Context, req *ListSubjectsReq) ([]Subject, error) {
	conditions := []string{}
	if req == nil || !req.IncludeDeleted {
		conditions = append(conditions, "deleted = false")
	}
	where := ""
	if len(conditions) > 0 {
		where = " WHERE " + strings.Join(conditions, " AND ")
	}
	rows, err := r.query(ctx, "SELECT "+subjectColumns+" FROM "+tableSubject+where+" ORDER BY sort_order, id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []Subject
	for rows.Next() {
		s, err := scanSubject(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *s)
	}
	return items, rows.Err()
}

func (r *Repository) GetSubject(ctx context.Context, id int64) (*Subject, error) {
	return scanSubject(r.queryRow(ctx, "SELECT "+subjectColumns+" FROM "+tableSubject+" WHERE id = ?", id))
}

func (r *Repository) CreateSubject(ctx context.Context, s *Subject) (*Subject, error) {
	var id int64
	err := r.queryRow(ctx, `INSERT INTO `+tableSubject+`
		(name, subject_type, parent_id, owner_user_id, currency, include_in_stats, sort_order, status, note)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		s.Name, s.SubjectType, s.ParentID, s.OwnerUserID, s.Currency, s.IncludeInStats,
		s.SortOrder, s.Status, s.Note).Scan(&id)
	if err != nil {
		return nil, err
	}
	return r.GetSubject(ctx, id)
}

func (r *Repository) UpdateSubject(ctx context.Context, s *Subject) error {
	res, err := r.exec(ctx, `UPDATE `+tableSubject+`
		SET name = ?, subject_type = ?, parent_id = ?, owner_user_id = ?, currency = ?,
		    include_in_stats = ?, sort_order = ?, status = ?, note = ?, updated_at = now()
		WHERE id = ? AND deleted = false`,
		s.Name, s.SubjectType, s.ParentID, s.OwnerUserID, s.Currency, s.IncludeInStats,
		s.SortOrder, s.Status, s.Note, s.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) DeleteSubject(ctx context.Context, id int64) error {
	res, err := r.exec(ctx, `UPDATE `+tableSubject+` SET deleted = true, deleted_at = now(), updated_at = now()
		WHERE id = ? AND deleted = false`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) SubjectHasChildren(ctx context.Context, id int64) (bool, error) {
	var exists bool
	err := r.queryRow(ctx, `SELECT EXISTS(SELECT 1 FROM `+tableSubject+` WHERE parent_id = ? AND deleted = false)`, id).Scan(&exists)
	return exists, err
}

func (r *Repository) CountAccountsBySubject(ctx context.Context, id int64) (int, error) {
	var n int
	err := r.queryRow(ctx, `SELECT COUNT(*) FROM `+tableAccount+` WHERE subject_id = ? AND deleted = false`, id).Scan(&n)
	return n, err
}

// ---------- 成员 ----------

func (r *Repository) ListSubjectMembers(ctx context.Context, subjectID int64) ([]SubjectMember, error) {
	rows, err := r.query(ctx, "SELECT "+subjectMemberColumns+" FROM "+tableSubjectMember+
		" m LEFT JOIN users u ON u.id = m.user_id WHERE m.subject_id = ? ORDER BY m.id", subjectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []SubjectMember
	for rows.Next() {
		m, err := scanSubjectMember(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *m)
	}
	return items, rows.Err()
}

func (r *Repository) AddSubjectMember(ctx context.Context, m *SubjectMember) (*SubjectMember, error) {
	var id int64
	err := r.queryRow(ctx, `INSERT INTO `+tableSubjectMember+` (subject_id, user_id, role)
		VALUES (?, ?, ?)
		ON CONFLICT (subject_id, user_id) DO UPDATE SET role = EXCLUDED.role
		RETURNING id`, m.SubjectID, m.UserID, m.Role).Scan(&id)
	if err != nil {
		return nil, err
	}
	m.ID = id
	m.CreatedAt = time.Now()
	return m, nil
}

func (r *Repository) RemoveSubjectMember(ctx context.Context, subjectID, userID int64) error {
	res, err := r.exec(ctx, `DELETE FROM `+tableSubjectMember+` WHERE subject_id = ? AND user_id = ?`, subjectID, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// ---------- 账户共享 ----------

func (r *Repository) ListAccountShares(ctx context.Context, accountID int64) ([]AccountShare, error) {
	rows, err := r.query(ctx, "SELECT "+accountShareColumns+" FROM "+tableAccountShare+
		" WHERE account_id = ? ORDER BY id", accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []AccountShare
	for rows.Next() {
		s, err := scanAccountShare(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *s)
	}
	return items, rows.Err()
}

func (r *Repository) AddAccountShare(ctx context.Context, s *AccountShare) (*AccountShare, error) {
	var id int64
	err := r.queryRow(ctx, `INSERT INTO `+tableAccountShare+`
		(account_id, subject_id, permission, granted_by, expire_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (account_id, subject_id) DO UPDATE SET
		  permission = EXCLUDED.permission, granted_by = EXCLUDED.granted_by, expire_at = EXCLUDED.expire_at
		RETURNING id`, s.AccountID, s.SubjectID, s.Permission, s.GrantedBy, s.ExpireAt).Scan(&id)
	if err != nil {
		return nil, err
	}
	s.ID = id
	s.CreatedAt = time.Now()
	return s, nil
}

func (r *Repository) RemoveAccountShare(ctx context.Context, accountID, subjectID int64) error {
	res, err := r.exec(ctx, `DELETE FROM `+tableAccountShare+` WHERE account_id = ? AND subject_id = ?`, accountID, subjectID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}
