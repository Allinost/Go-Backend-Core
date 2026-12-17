package ia

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"
)

const tableInsights = "zzz_ia_insight_snapshot"

// InsightSnapshot 投资分析定时快照（选股/指数/买卖建议）。
type InsightSnapshot struct {
	Kind        string          `json:"kind"`
	ScopeKey    string          `json:"scope_key"`
	Payload     json.RawMessage `json:"payload"`
	Status      string          `json:"status"`
	Error       string          `json:"error,omitempty"`
	GeneratedAt time.Time       `json:"generated_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

// GetInsightSnapshot 读取指定 kind/scope 的最近快照；不存在时返回 (nil, nil)。
func (r *Repository) GetInsightSnapshot(ctx context.Context, kind, scopeKey string) (*InsightSnapshot, error) {
	row := r.queryRow(ctx, `SELECT kind, scope_key, payload::text, status, error, generated_at, updated_at
		FROM `+tableInsights+` WHERE kind = ? AND scope_key = ?`, kind, scopeKey)
	var snap InsightSnapshot
	var payload string
	if err := row.Scan(&snap.Kind, &snap.ScopeKey, &payload, &snap.Status, &snap.Error, &snap.GeneratedAt, &snap.UpdatedAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	snap.Payload = json.RawMessage(payload)
	return &snap, nil
}

// UpsertInsightSnapshot 写入或覆盖定时快照。
func (r *Repository) UpsertInsightSnapshot(ctx context.Context, kind, scopeKey string, payload any, status, errMsg string, generatedAt time.Time) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if generatedAt.IsZero() {
		generatedAt = time.Now()
	}
	_, err = r.exec(ctx, `INSERT INTO `+tableInsights+` (kind, scope_key, payload, status, error, generated_at, updated_at)
		VALUES (?, ?, CAST(? AS jsonb), ?, ?, ?, now())
		ON CONFLICT (kind, scope_key) DO UPDATE SET
			payload = EXCLUDED.payload,
			status = EXCLUDED.status,
			error = EXCLUDED.error,
			generated_at = EXCLUDED.generated_at,
			updated_at = now()`,
		kind, scopeKey, string(raw), status, errMsg, generatedAt)
	return err
}
