package backup

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/testutil"
)

func TestPostgresJobStoreCRUD(t *testing.T) {
	db := testutil.OpenPG(t)
	require.NoError(t, testutil.ApplyMigrations(t, db))
	ctx := context.Background()
	store := NewPostgresJobStore(db)

	now := time.Now()
	created, err := store.Create(ctx, &Job{
		Type: JobTypeExport, Status: StatusPending, Modules: []string{"asset", "auth"},
		Tables: []string{"users", "zzz_asset_account"}, CreatedBy: "tester",
		StartedAt: &now, Report: json.RawMessage(`{"schema_version":"backup-export/v1"}`),
	})
	require.NoError(t, err)
	require.NotZero(t, created.ID)
	require.Equal(t, []string{"asset", "auth"}, created.Modules)
	require.Equal(t, []string{"users", "zzz_asset_account"}, created.Tables)
	require.NotNil(t, created.StartedAt)

	created.Status = StatusSuccess
	created.TotalTables = 2
	created.TotalRows = 3
	created.TotalSize = 128
	created.Checksum = "abc"
	created.ManifestKey = "backup/exports/1/manifest.json"
	created.DataKey = "backup/exports/1/data.json"
	created.Report = json.RawMessage(`{"schema_version":"backup-export/v1","ok":true}`)
	finish := time.Now()
	created.FinishedAt = &finish
	require.NoError(t, store.Update(ctx, created))

	got, err := store.Get(ctx, created.ID)
	require.NoError(t, err)
	require.Equal(t, StatusSuccess, got.Status)
	require.Equal(t, int64(3), got.TotalRows)
	require.Equal(t, created.ManifestKey, got.ManifestKey)
	require.NotNil(t, got.FinishedAt)
	var report map[string]any
	require.NoError(t, json.Unmarshal(got.Report, &report))
	require.Equal(t, true, report["ok"])

	items, hasMore, total, err := store.List(ctx, &JobFilter{Type: JobTypeExport, Status: StatusSuccess, Page: 1, PageSize: 10})
	require.NoError(t, err)
	require.False(t, hasMore)
	require.Equal(t, 1, total)
	require.Len(t, items, 1)
	require.Equal(t, created.ID, items[0].ID)

	_, err = store.Get(ctx, 999999)
	require.ErrorIs(t, err, ErrJobNotFound)
}
