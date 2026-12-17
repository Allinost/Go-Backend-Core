package observability

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/Allinost/go-backend-core/internal/pkg/dbutil"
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

func (r *Repository) SchedulerStats(ctx context.Context, since time.Time) (map[string]int, map[string]int, error) {
	taskCounts := map[string]int{}
	rows, err := r.query(ctx, `SELECT COALESCE(status, ''), COUNT(*) FROM scheduler_tasks GROUP BY status`)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var status string
		var count int
		if err := rows.Scan(&status, &count); err != nil {
			rows.Close()
			return nil, nil, err
		}
		taskCounts[strings.ToLower(status)] = count
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, nil, err
	}
	rows.Close()

	logCounts := map[string]int{}
	logRows, err := r.query(ctx, `SELECT COALESCE(status, ''), COUNT(*) FROM scheduler_task_logs
		WHERE created_at >= ? GROUP BY status`, since)
	if err != nil {
		return nil, nil, err
	}
	defer logRows.Close()
	for logRows.Next() {
		var status string
		var count int
		if err := logRows.Scan(&status, &count); err != nil {
			return nil, nil, err
		}
		logCounts[strings.ToLower(status)] = count
	}
	return taskCounts, logCounts, logRows.Err()
}

func (r *Repository) BackupStats(ctx context.Context, since time.Time) (map[string]int, []FailedBackupJob, error) {
	counts := map[string]int{}
	rows, err := r.query(ctx, `SELECT COALESCE(status, ''), COUNT(*) FROM zzz_backup_job
		WHERE created_at >= ? GROUP BY status`, since)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var status string
		var count int
		if err := rows.Scan(&status, &count); err != nil {
			rows.Close()
			return nil, nil, err
		}
		counts[strings.ToLower(status)] = count
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, nil, err
	}
	rows.Close()

	failedRows, err := r.query(ctx, `SELECT id, COALESCE(type, ''), COALESCE(error, ''), finished_at
		FROM zzz_backup_job WHERE status = 'failed' AND COALESCE(finished_at, created_at) >= ?
		ORDER BY COALESCE(finished_at, created_at) DESC LIMIT 10`, since)
	if err != nil {
		return nil, nil, err
	}
	defer failedRows.Close()
	failed := make([]FailedBackupJob, 0)
	for failedRows.Next() {
		var job FailedBackupJob
		var finished sql.NullTime
		if err := failedRows.Scan(&job.ID, &job.Type, &job.Error, &finished); err != nil {
			return nil, nil, err
		}
		if finished.Valid {
			v := finished.Time
			job.FinishedAt = &v
		}
		failed = append(failed, job)
	}
	return counts, failed, failedRows.Err()
}

func (r *Repository) ImportReviewStats(ctx context.Context) (int, int, error) {
	var pending, batches int
	if err := r.queryRow(ctx, `SELECT COUNT(*) FROM zzz_ia_import_row WHERE status = 'needs_review'`).Scan(&pending); err != nil {
		return 0, 0, err
	}
	if err := r.queryRow(ctx, `SELECT COUNT(*) FROM zzz_ia_import_batch`).Scan(&batches); err != nil {
		return 0, 0, err
	}
	return pending, batches, nil
}

func (r *Repository) AlertStats(ctx context.Context, since time.Time) (int, int, *time.Time, error) {
	var tracked, sent int
	var lastSent sql.NullTime
	if err := r.queryRow(ctx, `SELECT COUNT(*), COALESCE(SUM(CASE WHEN webhook_sent AND last_sent_at >= ? THEN 1 ELSE 0 END), 0),
		MAX(last_sent_at) FROM zzz_observability_alert_state`, since).Scan(&tracked, &sent, &lastSent); err != nil {
		return 0, 0, nil, err
	}
	if lastSent.Valid {
		v := lastSent.Time
		return tracked, sent, &v, nil
	}
	return tracked, sent, nil, nil
}

func (r *Repository) AlertStateSentSince(ctx context.Context, key, dataHash string, since time.Time) (bool, error) {
	var exists bool
	err := r.queryRow(ctx, `SELECT EXISTS(SELECT 1 FROM zzz_observability_alert_state
		WHERE alert_key = ? AND data_hash = ? AND webhook_sent = true AND last_sent_at >= ?)`,
		key, dataHash, since).Scan(&exists)
	return exists, err
}

func (r *Repository) SaveAlertState(ctx context.Context, state *AlertState, sent bool, lastError string) error {
	_, err := r.exec(ctx, `INSERT INTO zzz_observability_alert_state
		(alert_key, data_hash, severity, title, message, webhook_sent, attempts, last_error, last_sent_at)
		VALUES (?, ?, ?, ?, ?, ?, 1, ?, CASE WHEN ? THEN now() ELSE NULL END)
		ON CONFLICT (alert_key, data_hash) DO UPDATE SET
			severity = EXCLUDED.severity, title = EXCLUDED.title, message = EXCLUDED.message,
			attempts = zzz_observability_alert_state.attempts + 1,
			last_error = EXCLUDED.last_error,
			webhook_sent = zzz_observability_alert_state.webhook_sent OR EXCLUDED.webhook_sent,
			last_sent_at = CASE WHEN EXCLUDED.webhook_sent THEN now() ELSE zzz_observability_alert_state.last_sent_at END,
			updated_at = now()`,
		state.AlertKey, state.DataHash, state.Severity, state.Title, state.Message, sent, lastError, sent)
	return err
}

func (r *Repository) ListAlertStates(ctx context.Context, limit int) ([]AlertState, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := r.query(ctx, `SELECT id, alert_key, data_hash, severity, title, message,
		webhook_sent, attempts, COALESCE(last_error, ''), last_sent_at, created_at, updated_at
		FROM zzz_observability_alert_state ORDER BY updated_at DESC, id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]AlertState, 0)
	for rows.Next() {
		var a AlertState
		var lastSent sql.NullTime
		if err := rows.Scan(&a.ID, &a.AlertKey, &a.DataHash, &a.Severity, &a.Title, &a.Message,
			&a.WebhookSent, &a.Attempts, &a.LastError, &lastSent, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, err
		}
		if lastSent.Valid {
			v := lastSent.Time
			a.LastSentAt = &v
		}
		items = append(items, a)
	}
	return items, rows.Err()
}
