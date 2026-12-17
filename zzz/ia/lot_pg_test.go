package ia

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFIFOLotsAndBackfillPostgres(t *testing.T) {
	ctx := context.Background()
	svc, repo := newPGService(t)
	asset, err := svc.CreateAsset(ctx, &CreateAssetReq{
		Code: "LOT-001", Name: "批次测试标的", AssetType: "stock", Market: "CN-SH", Currency: "CNY",
	})
	require.NoError(t, err)
	acct, err := svc.CreateAccount(ctx, &CreateAccountReq{Name: "FIFO 批次账户", Type: "broker", Currency: "CNY", CostMethod: "fifo"})
	require.NoError(t, err)

	_, err = svc.CreateTransaction(ctx, &CreateTransactionReq{AccountID: acct.ID, AssetID: asset.ID, TradeType: "buy", Shares: 100, Price: 10})
	require.NoError(t, err)
	_, err = svc.CreateTransaction(ctx, &CreateTransactionReq{AccountID: acct.ID, AssetID: asset.ID, TradeType: "buy", Shares: 100, Price: 20})
	require.NoError(t, err)
	_, err = svc.CreateTransaction(ctx, &CreateTransactionReq{AccountID: acct.ID, AssetID: asset.ID, TradeType: "sell", Shares: 150, Price: 30})
	require.NoError(t, err)

	resp, err := svc.ListLots(ctx, &ListLotsReq{AccountID: acct.ID, AssetID: asset.ID})
	require.NoError(t, err)
	require.Equal(t, 2, resp.Total)
	require.Equal(t, 1, resp.Summary.OpenLots)
	require.Equal(t, 1, resp.Summary.ClosedLots)
	require.InDelta(t, 50, resp.Summary.OpenShares, 1e-6)
	require.InDelta(t, 1000, resp.Summary.OpenCost, 1e-4)
	require.InDelta(t, 2500, resp.Summary.RealizedPnL, 1e-4)

	backfill, err := svc.BackfillLots(ctx)
	require.NoError(t, err)
	require.True(t, backfill.Validated, "errors=%v", backfill.Errors)
	require.Empty(t, backfill.Errors)
	require.GreaterOrEqual(t, backfill.Lots, 2)

	// 重放幂等：再次回填后批次数量不变
	again, err := svc.BackfillLots(ctx)
	require.NoError(t, err)
	require.True(t, again.Validated)
	require.Equal(t, backfill.Lots, again.Lots)
	_, err = repo.LotSummary(ctx, acct.ID, asset.ID)
	require.NoError(t, err)
}
