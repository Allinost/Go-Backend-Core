package ia

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/testutil"
)

func TestInsightSnapshotRoundTripPostgres(t *testing.T) {
	db := testutil.OpenPG(t)
	require.NoError(t, testutil.ApplyMigrations(t, db))
	repo := NewRepository(db)
	ctx := context.Background()

	// 不存在时返回 nil,nil
	snap, err := repo.GetInsightSnapshot(ctx, InsightKindAdvice, "")
	require.NoError(t, err)
	require.Nil(t, snap)

	now := time.Now().Truncate(time.Second)
	payload := &TradeAdviceResp{
		Scope: "global", GeneratedAt: now.Format(time.RFC3339),
		Items: []TradeAdviceItem{{AccountID: "a1", AssetID: "x", Action: string(AdviceBuy)}}, BuyCount: 1,
	}
	require.NoError(t, repo.UpsertInsightSnapshot(ctx, InsightKindAdvice, "", payload, "success", "", now))

	snap, err = repo.GetInsightSnapshot(ctx, InsightKindAdvice, "")
	require.NoError(t, err)
	require.NotNil(t, snap)
	require.Equal(t, "success", snap.Status)
	require.NotEmpty(t, snap.Payload)

	// 覆盖更新为错误状态（模拟失败记录）仍可读取
	require.NoError(t, repo.UpsertInsightSnapshot(ctx, InsightKindAdvice, "", map[string]any{}, "error", "upstream failed", now.Add(time.Minute)))
	snap, err = repo.GetInsightSnapshot(ctx, InsightKindAdvice, "")
	require.NoError(t, err)
	require.Equal(t, "error", snap.Status)
	require.Equal(t, "upstream failed", snap.Error)
}
