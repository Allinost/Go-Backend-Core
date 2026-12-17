package ia

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/testutil"
)

// TestAttributionLatestFullSnapshotNullJSONBPostgres 覆盖历史快照 by_type/by_currency 为 NULL 时
// 归因读取快照不应触发 jsonb = ” 类型转换错误。
func TestAttributionLatestFullSnapshotNullJSONBPostgres(t *testing.T) {
	db := testutil.OpenPG(t)
	require.NoError(t, testutil.ApplyMigrations(t, db))
	repo := NewRepository(db)
	ctx := context.Background()

	_, err := db.ExecContext(ctx, `INSERT INTO zzz_ia_portfolio_snapshots
		(snap_date, account_id, total_cost, total_value, total_pnl, cash_amount, by_type, by_currency)
		VALUES (CURRENT_DATE, 'acct-null-jsonb', 1000, 1200, 200, 50, NULL, NULL)`)
	require.NoError(t, err)

	snap, err := repo.LatestFullSnapshotBefore(ctx, "acct-null-jsonb", todayStr())
	require.NoError(t, err)
	require.NotNil(t, snap)
	require.Equal(t, "", snap.ByType)
	require.Equal(t, "", snap.ByCurrency)
}
