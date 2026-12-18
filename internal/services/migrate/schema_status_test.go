package migrate

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSchemaStatusIncludesAppliedEntriesMissingFromDisk(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"001_init.sql", "002_second.sql", "004_future.sql"} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte("SELECT 1;"), 0o600))
	}
	appliedAt := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	db := newTestDB()
	db.tables["_migrations"] = []map[string]any{
		{"version": int64(1), "name": "001_init.sql", "description": "init", "applied_at": appliedAt, "checksum": "c1"},
		{"version": int64(2), "name": "002_second.sql", "description": "second", "applied_at": appliedAt, "checksum": "c2"},
		// 模拟生产挂载只包含部分文件但数据库已实际应用更高版本（如 028..047）。
		{"version": int64(3), "name": "003_remote_only.sql", "description": "remote only", "applied_at": appliedAt, "checksum": "c3"},
	}
	m := &SchemaMigrator{adapter: db, migrationsDir: dir, tableName: "_migrations"}
	status, err := m.Status(context.Background())
	require.NoError(t, err)
	require.Equal(t, 4, status.Total)
	require.Equal(t, 3, status.Applied)
	require.Equal(t, 1, status.Pending)
	require.Len(t, status.Migrations, 4)

	byVersion := map[int]MigrationStatus{}
	for _, item := range status.Migrations {
		byVersion[item.Version] = item
	}
	require.False(t, byVersion[1].FileMissing)
	require.True(t, byVersion[1].Applied)
	require.Equal(t, appliedAt, byVersion[1].AppliedAt)
	require.True(t, byVersion[3].Applied)
	require.True(t, byVersion[3].FileMissing)
	require.Equal(t, "003_remote_only.sql", byVersion[3].Filename)
	require.Equal(t, "remote only", byVersion[3].Description)
	require.Equal(t, "c3", byVersion[3].Checksum)
	require.False(t, byVersion[4].Applied)
	require.False(t, byVersion[4].FileMissing)

	pending, err := m.Pending(context.Background())
	require.NoError(t, err)
	require.Len(t, pending, 1)
	require.Equal(t, 4, pending[0].Version)
}
