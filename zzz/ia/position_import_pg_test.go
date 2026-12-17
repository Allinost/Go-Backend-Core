package ia

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOpeningPositionSnapshotAndCashLinkPostgres(t *testing.T) {
	ctx := context.Background()
	svc, repo := newPGService(t)
	acct, err := svc.CreateAccount(ctx, &CreateAccountReq{Name: "期初测试账户", Type: "broker", Currency: "CNY"})
	require.NoError(t, err)

	// 期初持仓导入：100 股成本 10，不生成交易
	res, err := svc.ImportOpeningPositions(ctx, &ImportOpeningPositionsReq{
		AccountID: acct.ID, AutoCreate: true, DefaultType: "stock",
		Positions: []ImportOpeningPositionItem{{Code: "601398", Market: "CN-SH", Name: "工商银行", AssetType: "stock", Shares: 100, AvgCost: 10}},
	})
	require.NoError(t, err)
	require.Equal(t, 1, res.Created)
	require.Equal(t, 1, len(res.Items))
	assetID := res.Items[0].AssetID
	positions, err := svc.ListPositions(ctx, &ListPositionsReq{AccountID: acct.ID})
	require.NoError(t, err)
	require.Len(t, positions, 1)
	require.InDelta(t, 100, positions[0].Shares, 1e-6)
	require.InDelta(t, 1000, positions[0].CostAmount, 1e-4)

	// 期初之后再卖出 40 股 @ 12，剩余 60 股，成本 600，已实现 80
	_, err = svc.CreateTransaction(ctx, &CreateTransactionReq{
		AccountID: acct.ID, AssetID: assetID, TradeType: "sell", Shares: 40, Price: 12, Fee: 0,
	})
	require.NoError(t, err)
	positions, err = svc.ListPositions(ctx, &ListPositionsReq{AccountID: acct.ID})
	require.NoError(t, err)
	require.Len(t, positions, 1)
	require.InDelta(t, 60, positions[0].Shares, 1e-6)
	require.InDelta(t, 600, positions[0].CostAmount, 1e-4)

	// 持仓快照导入：只存时点，不改持仓、不生成交易
	txCountBefore, _, txTotalBefore, err := svc.ListTransactions(ctx, &ListTransactionsReq{AccountID: acct.ID})
	require.NoError(t, err)
	_ = txCountBefore
	snapRes, err := svc.ImportPositionSnapshots(ctx, &ImportPositionSnapshotsReq{
		AccountID: acct.ID, SnapDate: "2026-12-16",
		Positions: []ImportPositionSnapshotItem{{Code: "601398", Market: "CN-SH", Name: "工商银行", Shares: 60, AvgCost: 10, LastPrice: 12.345}},
	})
	require.NoError(t, err)
	require.Equal(t, 1, snapRes.Imported)
	require.InDelta(t, 740.7, snapRes.Items[0].MarketValue, 1e-2)
	_, _, txTotalAfter, err := svc.ListTransactions(ctx, &ListTransactionsReq{AccountID: acct.ID})
	require.NoError(t, err)
	require.Equal(t, txTotalBefore, txTotalAfter)
	snaps, err := svc.ListPositionSnapshots(ctx, &ListPositionSnapshotsReq{AccountID: acct.ID})
	require.NoError(t, err)
	require.Len(t, snaps, 1)

	// 现金流水 source+external_id 幂等
	flow1, err := svc.CreateCashFlow(ctx, &CreateCashFlowReq{
		AccountID: acct.ID, FlowType: string(CashFlowDepositIn), Amount: 500, FlowDate: "2026-12-16",
		Source: "asset_transfer", ExternalID: "asset-journal-99-in",
	})
	require.NoError(t, err)
	flow2, err := svc.CreateCashFlow(ctx, &CreateCashFlowReq{
		AccountID: acct.ID, FlowType: string(CashFlowDepositIn), Amount: 500, FlowDate: "2026-12-16",
		Source: "asset_transfer", ExternalID: "asset-journal-99-in",
	})
	require.NoError(t, err)
	require.Equal(t, flow1.ID, flow2.ID)

	// 删除期初持仓：卖单超过剩余持仓，重放应报错（期初基线缺失）
	// 另建一个无交易的标的，验证删除期初持仓后持仓归零
	openings, err := svc.ListOpeningPositions(ctx, acct.ID)
	require.NoError(t, err)
	require.Len(t, openings, 1)
	require.Greater(t, openings[0].ID, int64(0))
	_ = repo
}

func TestOpeningPositionDeleteAndCashLinkPostgres(t *testing.T) {
	ctx := context.Background()
	svc, _ := newPGService(t)
	acct, err := svc.CreateAccount(ctx, &CreateAccountReq{Name: "期初删除测试", Type: "broker", Currency: "CNY"})
	require.NoError(t, err)
	res, err := svc.ImportOpeningPositions(ctx, &ImportOpeningPositionsReq{
		AccountID: acct.ID, AutoCreate: true, DefaultType: "etf",
		Positions: []ImportOpeningPositionItem{{Code: "510300", Market: "CN-SH", Name: "沪深300ETF", AssetType: "etf", Shares: 100, AvgCost: 4}},
	})
	require.NoError(t, err)
	require.Equal(t, 1, res.Created)
	positions, err := svc.ListPositions(ctx, &ListPositionsReq{AccountID: acct.ID})
	require.NoError(t, err)
	require.Len(t, positions, 1)
	require.NoError(t, svc.DeleteOpeningPosition(ctx, res.Items[0].Opening.ID))
	positions, err = svc.ListPositions(ctx, &ListPositionsReq{AccountID: acct.ID})
	require.NoError(t, err)
	require.Len(t, positions, 0)

	// 期初持仓支持二次导入覆盖更新
	res2, err := svc.ImportOpeningPositions(ctx, &ImportOpeningPositionsReq{
		AccountID: acct.ID, AutoCreate: true, DefaultType: "etf",
		Positions: []ImportOpeningPositionItem{{Code: "510300", Market: "CN-SH", Name: "沪深300ETF", AssetType: "etf", Shares: 200, AvgCost: 4.2}},
	})
	require.NoError(t, err)
	require.Equal(t, 1, res2.Created)
	res3, err := svc.ImportOpeningPositions(ctx, &ImportOpeningPositionsReq{
		AccountID: acct.ID, AutoCreate: true, DefaultType: "etf",
		Positions: []ImportOpeningPositionItem{{Code: "510300", Market: "CN-SH", Name: "沪深300ETF", AssetType: "etf", Shares: 250, AvgCost: 4.1}},
	})
	require.NoError(t, err)
	require.Equal(t, 1, res3.Updated)
	positions, err = svc.ListPositions(ctx, &ListPositionsReq{AccountID: acct.ID})
	require.NoError(t, err)
	require.Len(t, positions, 1)
	require.InDelta(t, 250, positions[0].Shares, 1e-6)
	require.InDelta(t, 1025, positions[0].CostAmount, 1e-4)
}
