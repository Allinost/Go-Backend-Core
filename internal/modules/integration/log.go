package integration

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"github.com/Allinost/go-backend-core/internal/pkg/dbutil"
)

var sensitiveActionKeys = []string{
	"password", "passwd", "secret", "signing_key", "access_token",
	"auth_value", "api_key", "private_key", "encrypted_pwd", "encrypted_token",
}

func isSensitiveActionKey(key string) bool {
	lower := strings.ToLower(key)
	for _, word := range sensitiveActionKeys {
		if strings.Contains(lower, word) {
			return true
		}
	}
	return false
}

func redactActionValue(v any) any {
	switch value := v.(type) {
	case map[string]any:
		for k, child := range value {
			if isSensitiveActionKey(k) {
				value[k] = "***"
				continue
			}
			value[k] = redactActionValue(child)
		}
		return value
	case []any:
		for i := range value {
			value[i] = redactActionValue(value[i])
		}
		return value
	default:
		return v
	}
}

func redactActionJSON(raw json.RawMessage) json.RawMessage {
	var parsed any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return raw
	}
	redacted, err := json.Marshal(redactActionValue(parsed))
	if err != nil {
		return raw
	}
	return redacted
}

// ActionLog 动作调用日志
type ActionLog struct {
	Action     string
	Actor      string
	AuthMethod string
	APIKeyID   uint
	Status     string
	Params     json.RawMessage
	RequestID  string
	Replayed   bool
	Result     json.RawMessage
	Error      string
	DurationMS int
}

// ActionLogger 动作调用日志写入接口
type ActionLogger interface {
	Write(ctx context.Context, entry ActionLog) error
}

// PostgresActionLogger 基于 PostgreSQL 的动作日志写入器
type PostgresActionLogger struct {
	db *sql.DB
}

// NewPostgresActionLogger 创建动作日志写入器
func NewPostgresActionLogger(db *sql.DB) *PostgresActionLogger {
	return &PostgresActionLogger{db: db}
}

// Write 写入动作日志，失败不影响主流程
func (l *PostgresActionLogger) Write(ctx context.Context, entry ActionLog) error {
	var params, result any
	if len(entry.Params) > 0 {
		params = string(redactActionJSON(entry.Params))
	}
	if len(entry.Result) > 0 {
		result = string(redactActionJSON(entry.Result))
	}
	_, err := l.db.ExecContext(ctx, dbutil.Rebind(`INSERT INTO zzz_integration_action_logs
		(action, actor, auth_method, api_key_id, status, params, request_id, replayed, result, error, duration_ms, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
		entry.Action, entry.Actor, entry.AuthMethod, entry.APIKeyID, entry.Status,
		params, entry.RequestID, entry.Replayed, result, entry.Error, entry.DurationMS, time.Now().UTC(),
	)
	return err
}
