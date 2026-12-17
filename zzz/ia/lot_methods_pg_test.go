package ia

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCostMethodsCorporateActionsTransferPostgres(t *testing.T) {
	ctx := context.Background()
	svc, repo := newPGService(t)
	asset, err := svc.CreateAsset(ctx, &CreateAssetReq{
		Code: "LOT-M-001", Name: "成本法与公司行动标的", AssetType: "stock", Market: "CN-SH", Currency: "CNY",
	})
	require.NoError(t, err)

	createAccount := func(name, method string) *Account {
		acct, err := svc.CreateAccount(ctx, &CreateAccountReq{
			Name: name, Type: "broker", Currency: "CNY", CostMethod: method,
		})
		require.NoError(t, err)
		return acct
	}
	buy := func(accountID string, shares, price float64) {
		_, err := svc.CreateTransaction(ctx, &CreateTransactionReq{
			AccountID: accountID, AssetID: asset.ID, TradeType: "buy", Shares: shares, Price: price,
		})
		require.NoError(t, err)
	}
	sell := func(accountID string, shares, price float64) *Transaction {
		tx, err := svc.CreateTransaction(ctx, &CreateTransactionReq{
			AccountID: accountID, AssetID: asset.ID, TradeType: "sell", Shares: shares, Price: price,
		})
		require.NoError(t, err)
		fresh, err := repo.GetTransaction(ctx, tx.ID)
		require.NoError(t, err)
		return fresh
	}
	getPosition := func(accountID string) *Position {
		positions, err := svc.ListPositions(ctx, &ListPositionsReq{AccountID: accountID})
		require.NoError(t, err)
		require.Len(t, positions, 1)
		return &positions[0].Position
	}
	getClosedPosition := func(accountID string) *Position {
		positions, err := svc.ListPositions(ctx, &ListPositionsReq{AccountID: accountID, Status: "closed"})
		require.NoError(t, err)
		require.Len(t, positions, 1)
		return &positions[0].Position
	}

	// 1) FIFO / LIFO / HIFO / WAC 成本法对比：
	// 买入 100@10、100@30、100@20；卖出 150@40（成交额 6000）。
	// FIFO 耗用 100@10 + 50@30 = 2500，收益 3500，剩余成本 3500；
	// LIFO 耗用 100@20 + 50@30 = 3500，收益 2500，剩余成本 2500；
	// HIFO 耗用 100@30 + 50@20 = 4000，收益 2000，剩余成本 2000；
	// WAC 平均成本 20，耗用 3000，收益 3000，剩余成本 3000。
	costCases := []struct {
		method          string
		realizedPnL     float64
		remainCost      float64
		remainAvgCost   float64
		expectLotCount  int
		expectOpenLots  int
		expectClosedLot int
	}{
		{method: "fifo", realizedPnL: 3500, remainCost: 3500, remainAvgCost: 3500.0 / 150.0, expectLotCount: 3, expectOpenLots: 2, expectClosedLot: 1},
		{method: "lifo", realizedPnL: 2500, remainCost: 2500, remainAvgCost: 2500.0 / 150.0, expectLotCount: 3, expectOpenLots: 2, expectClosedLot: 1},
		{method: "hifo", realizedPnL: 2000, remainCost: 2000, remainAvgCost: 2000.0 / 150.0, expectLotCount: 3, expectOpenLots: 2, expectClosedLot: 1},
		{method: "wac", realizedPnL: 3000, remainCost: 3000, remainAvgCost: 20, expectLotCount: 0, expectOpenLots: 0, expectClosedLot: 0},
	}
	for _, tc := range costCases {
		acct := createAccount("成本法-"+tc.method, tc.method)
		buy(acct.ID, 100, 10)
		buy(acct.ID, 100, 30)
		buy(acct.ID, 100, 20)
		sellTx := sell(acct.ID, 150, 40)
		require.InDelta(t, tc.realizedPnL, sellTx.RealizedPnL, 1e-4, "method=%s", tc.method)
		require.Equal(t, tc.method, sellTx.Method)

		pos := getPosition(acct.ID)
		require.InDelta(t, 150, pos.Shares, 1e-6, "method=%s", tc.method)
		require.InDelta(t, tc.remainCost, pos.CostAmount, 1e-4, "method=%s", tc.method)
		require.InDelta(t, tc.remainAvgCost, pos.AvgCost, 1e-5, "method=%s", tc.method)

		lots, err := svc.ListLots(ctx, &ListLotsReq{AccountID: acct.ID, AssetID: asset.ID})
		require.NoError(t, err)
		require.Equal(t, tc.expectLotCount, lots.Total, "method=%s", tc.method)
		if tc.expectLotCount > 0 {
			require.Equal(t, tc.expectOpenLots, lots.Summary.OpenLots, "method=%s", tc.method)
			require.Equal(t, tc.expectClosedLot, lots.Summary.ClosedLots, "method=%s", tc.method)
			require.InDelta(t, 150, lots.Summary.OpenShares, 1e-6, "method=%s", tc.method)
			require.InDelta(t, tc.remainCost, lots.Summary.OpenCost, 1e-4, "method=%s", tc.method)
			require.InDelta(t, tc.realizedPnL, lots.Summary.RealizedPnL, 1e-4, "method=%s", tc.method)
			for i := range lots.Items {
				require.Equal(t, tc.method, lots.Items[i].Method)
			}
		}
	}

	// 2) DRIP + 送转 + 拆股（批次法）：
	// 买入 100@10（成本 1000）→ 红利再投 10@5（成本 50）→ 送转 110 份（10 送 10，比例 2）
	// → 1 拆 2（比例 2）→ 共 440 份、总成本 1050；卖出 100@10，FIFO 耗用 100×2.5=250，收益 750。
	corp := createAccount("公司行动-FIFO", "fifo")
	buy(corp.ID, 100, 10)
	_, err = svc.CreateTransaction(ctx, &CreateTransactionReq{
		AccountID: corp.ID, AssetID: asset.ID, TradeType: "dividend_reinvest", Shares: 10, Price: 5,
	})
	require.NoError(t, err)
	_, err = svc.CreateTransaction(ctx, &CreateTransactionReq{
		AccountID: corp.ID, AssetID: asset.ID, TradeType: "bonus_shares", Shares: 110,
	})
	require.NoError(t, err)
	_, err = svc.CreateTransaction(ctx, &CreateTransactionReq{
		AccountID: corp.ID, AssetID: asset.ID, TradeType: "stock_split", Shares: 2,
	})
	require.NoError(t, err)
	corpPosBeforeSell := getPosition(corp.ID)
	require.InDelta(t, 440, corpPosBeforeSell.Shares, 1e-6)
	require.InDelta(t, 1050, corpPosBeforeSell.CostAmount, 1e-4)

	corpSell := sell(corp.ID, 100, 10)
	require.InDelta(t, 750, corpSell.RealizedPnL, 1e-4)
	corpPos := getPosition(corp.ID)
	require.InDelta(t, 340, corpPos.Shares, 1e-6)
	require.InDelta(t, 800, corpPos.CostAmount, 1e-4)
	corpLots, err := svc.ListLots(ctx, &ListLotsReq{AccountID: corp.ID, AssetID: asset.ID})
	require.NoError(t, err)
	require.Equal(t, 2, corpLots.Summary.OpenLots)
	require.InDelta(t, 340, corpLots.Summary.OpenShares, 1e-6)
	require.InDelta(t, 800, corpLots.Summary.OpenCost, 1e-4)
	require.InDelta(t, 750, corpLots.Summary.RealizedPnL, 1e-4)

	// 3) 账户间证券转移：源账户 FIFO 转出 150 份（耗用 100@10 + 50@20，结转成本 2000）到 LIFO 账户；
	// 不产生已实现收益，两端持仓份额/成本与批次合计一致。
	fromAcct := createAccount("转出-FIFO", "fifo")
	toAcct := createAccount("转入-LIFO", "lifo")
	buy(fromAcct.ID, 100, 10)
	buy(fromAcct.ID, 100, 20)
	transfer, err := svc.TransferAsset(ctx, &TransferAssetReq{
		FromAccountID: fromAcct.ID, ToAccountID: toAcct.ID, AssetID: asset.ID, Shares: 150, Remark: "账户迁移",
	})
	require.NoError(t, err)
	require.NotEmpty(t, transfer.TransferGroupID)
	require.InDelta(t, 2000, transfer.CarriedCost, 1e-4)
	require.Equal(t, "transfer_out", transfer.Out.TradeType)
	require.Equal(t, "transfer_in", transfer.In.TradeType)
	require.Equal(t, transfer.TransferGroupID, transfer.Out.TransferGroupID)
	require.Equal(t, transfer.TransferGroupID, transfer.In.TransferGroupID)
	require.Equal(t, toAcct.ID, transfer.Out.CounterAccountID)
	require.Equal(t, fromAcct.ID, transfer.In.CounterAccountID)
	require.InDelta(t, 2000, transfer.Out.Amount, 1e-4)
	require.InDelta(t, 2000, transfer.In.Amount, 1e-4)

	fromPos := getPosition(fromAcct.ID)
	require.InDelta(t, 50, fromPos.Shares, 1e-6)
	require.InDelta(t, 1000, fromPos.CostAmount, 1e-4)
	toPos := getPosition(toAcct.ID)
	require.InDelta(t, 150, toPos.Shares, 1e-6)
	require.InDelta(t, 2000, toPos.CostAmount, 1e-4)
	require.InDelta(t, 2000.0/150.0, toPos.AvgCost, 1e-5)
	fromRealized, err := repo.RealizedLotsByAsset(ctx, fromAcct.ID, asset.ID)
	require.NoError(t, err)
	require.Empty(t, fromRealized, "证券转移不应产生已实现收益")
	toLots, err := svc.ListLots(ctx, &ListLotsReq{AccountID: toAcct.ID, AssetID: asset.ID})
	require.NoError(t, err)
	require.Equal(t, 1, toLots.Total)
	require.Equal(t, "lifo", toLots.Items[0].Method)
	require.InDelta(t, 150, toLots.Summary.OpenShares, 1e-6)
	require.InDelta(t, 2000, toLots.Summary.OpenCost, 1e-4)

	// 转入后卖出 50@30：FIFO/LIFO 下按批次单位成本结转 2000/150×50，收益 833.3333。
	toSell := sell(toAcct.ID, 50, 30)
	require.InDelta(t, 1500-2000.0/150.0*50, toSell.RealizedPnL, 1e-4)
	toPosAfter := getPosition(toAcct.ID)
	require.InDelta(t, 100, toPosAfter.Shares, 1e-6)
	require.InDelta(t, 2000.0/150.0*100, toPosAfter.CostAmount, 1e-4)

	// 4) 全量批次回填与校验：覆盖 FIFO/LIFO/HIFO 账户，校验无错误且重放幂等。
	backfill, err := svc.BackfillLots(ctx)
	require.NoError(t, err)
	require.True(t, backfill.Validated, "errors=%v", backfill.Errors)
	require.Empty(t, backfill.Errors)
	again, err := svc.BackfillLots(ctx)
	require.NoError(t, err)
	require.True(t, again.Validated, "errors=%v", again.Errors)
	require.Equal(t, backfill.Lots, again.Lots)

	// 5) 删除转移流水：配对删除并恢复两端持仓。
	delFrom := createAccount("删除转出", "fifo")
	delTo := createAccount("删除转入", "wac")
	buy(delFrom.ID, 10, 100)
	tr2, err := svc.TransferAsset(ctx, &TransferAssetReq{
		FromAccountID: delFrom.ID, ToAccountID: delTo.ID, AssetID: asset.ID, Shares: 10,
	})
	require.NoError(t, err)
	require.NoError(t, svc.DeleteTransaction(ctx, tr2.Out.ID))
	pairs, err := repo.ListTransactionsByTransferGroup(ctx, tr2.TransferGroupID)
	require.NoError(t, err)
	require.Empty(t, pairs)
	restoredFrom := getPosition(delFrom.ID)
	require.InDelta(t, 10, restoredFrom.Shares, 1e-6)
	require.InDelta(t, 1000, restoredFrom.CostAmount, 1e-4)
	restoredTo := getClosedPosition(delTo.ID)
	require.InDelta(t, 0, restoredTo.Shares, 1e-6)
	require.InDelta(t, 0, restoredTo.CostAmount, 1e-4)
}
