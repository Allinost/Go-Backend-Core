package observability

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/testutil"
)

func newPGObservabilityService(t *testing.T) (*Service, *Repository, *sql.DB) {
	t.Helper()
	db := testutil.OpenPG(t)
	require.NoError(t, testutil.ApplyMigrations(t, db))
	repo := NewRepository(db)
	return NewService(repo), repo, db
}

func TestObservabilitySnapshotPostgres(t *testing.T) {
	ctx := context.Background()
	svc, repo, db := newPGObservabilityService(t)
	fixed := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return fixed }

	snap, err := svc.BuildSnapshot(ctx)
	require.NoError(t, err)
	require.Equal(t, "ok", snap.Status)
	require.False(t, snap.FinanceHealth.Available)
	require.NotEmpty(t, snap.Warnings)

	var taskID int64
	require.NoError(t, db.QueryRowContext(ctx, `INSERT INTO scheduler_tasks (name, type, handler, status)
		VALUES ('observability_test_task', 'interval', 'x', 'active') RETURNING id`).Scan(&taskID))
	_, err = db.ExecContext(ctx, `INSERT INTO scheduler_task_logs (task_id, task_name, status, error, created_at)
		VALUES ($1, 'observability_test_task', 'failed', 'boom', $2)`, taskID, fixed.Add(-time.Hour))
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO zzz_backup_job (type, status, error, created_at, finished_at)
		VALUES ('export', 'failed', 'storage down', $1, $2)`, fixed.Add(-time.Hour), fixed.Add(-time.Hour))
	require.NoError(t, err)
	require.NoError(t, repo.SaveAlertState(ctx, &AlertState{
		AlertKey: "finance_health:test", DataHash: "hash1", Severity: "error", Title: "测试告警", Message: "内容",
	}, true, ""))

	snap, err = svc.BuildSnapshot(ctx)
	require.NoError(t, err)
	require.Equal(t, "degraded", snap.Status)
	require.Equal(t, 1, snap.Scheduler.TasksActive)
	require.Equal(t, 1, snap.Scheduler.LogsFailed)
	require.Equal(t, 1, snap.Backups.Failed)
	require.NotEmpty(t, snap.Backups.RecentFailed)
	require.Equal(t, 1, snap.Alerts.TrackedKeys)
	require.Equal(t, 1, snap.Alerts.Sent24h)
	require.NotNil(t, snap.Alerts.LastSentAt)

	alerts, err := svc.ListAlertStates(ctx, 10)
	require.NoError(t, err)
	require.Len(t, alerts, 1)
	require.True(t, alerts[0].WebhookSent)
}
