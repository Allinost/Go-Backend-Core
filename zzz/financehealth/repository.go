package financehealth

import (
	"context"
	"database/sql"
	"strings"

	"github.com/Allinost/go-backend-core/internal/pkg/dbutil"
)

// Repository 财务健康中心数据访问与只读检查查询。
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

// ListDismissals 返回指定作用域内的忽略项，key 为 finding_key + "|" + data_hash。
// 同一 finding 同时存在 global 与用户个人记录时，个人记录优先（后写入覆盖）。
func (r *Repository) ListDismissals(ctx context.Context, scopeKeys []string) (map[string]Dismissal, error) {
	result := make(map[string]Dismissal)
	if len(scopeKeys) == 0 {
		return result, nil
	}
	placeholders := make([]string, len(scopeKeys))
	args := make([]any, len(scopeKeys))
	for i, key := range scopeKeys {
		placeholders[i] = "?"
		args[i] = key
	}
	rows, err := r.query(ctx, `SELECT id, finding_key, data_hash, scope_key, code, entity_type, entity_id,
		COALESCE(note, ''), COALESCE(dismissed_by, ''), created_at, updated_at
		FROM zzz_finance_health_dismissal
		WHERE scope_key IN (`+strings.Join(placeholders, ", ")+`)
		ORDER BY CASE WHEN scope_key = 'global' THEN 0 ELSE 1 END, updated_at ASC, id ASC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var d Dismissal
		if err := rows.Scan(&d.ID, &d.FindingKey, &d.DataHash, &d.ScopeKey, &d.Code, &d.EntityType, &d.EntityID,
			&d.Note, &d.DismissedBy, &d.CreatedAt, &d.UpdatedAt); err != nil {
			return nil, err
		}
		result[d.FindingKey+"|"+d.DataHash] = d
	}
	return result, rows.Err()
}

// Dismiss 按 finding + scope_key 写入/更新忽略项。
func (r *Repository) Dismiss(ctx context.Context, key, dataHash, scopeKey, code, entityType, entityID, note, actor string) (*Dismissal, error) {
	var d Dismissal
	err := r.queryRow(ctx, `INSERT INTO zzz_finance_health_dismissal
		(finding_key, data_hash, scope_key, code, entity_type, entity_id, note, dismissed_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (finding_key, data_hash, scope_key) DO UPDATE SET
			code = EXCLUDED.code, entity_type = EXCLUDED.entity_type, entity_id = EXCLUDED.entity_id,
			note = EXCLUDED.note, dismissed_by = EXCLUDED.dismissed_by, updated_at = now()
		RETURNING id, finding_key, data_hash, scope_key, code, entity_type, entity_id, COALESCE(note, ''),
			COALESCE(dismissed_by, ''), created_at, updated_at`,
		key, dataHash, scopeKey, code, entityType, entityID, note, actor).Scan(
		&d.ID, &d.FindingKey, &d.DataHash, &d.ScopeKey, &d.Code, &d.EntityType, &d.EntityID,
		&d.Note, &d.DismissedBy, &d.CreatedAt, &d.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &d, nil
}

// SaveFixLog 写入自动修复日志。
func (r *Repository) SaveFixLog(ctx context.Context, key, dataHash, action, status, message, actor string) (int64, error) {
	var id int64
	err := r.queryRow(ctx, `INSERT INTO zzz_finance_health_fix_log
		(finding_key, data_hash, action, status, message, operator)
		VALUES (?, ?, ?, ?, ?, ?) RETURNING id`,
		key, dataHash, action, status, message, actor).Scan(&id)
	return id, err
}
