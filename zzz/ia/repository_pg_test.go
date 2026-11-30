package ia

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/testutil"
)

// newPGService 在临时 schema 上应用全部 PG 迁移，返回 PG 版 Service/Repository。
// 未设置 TEST_DATABASE_URL 时 testutil.OpenPG 会跳过测试。
func newPGService(t *testing.T) (*Service, *Repository) {
	t.Helper()
	db := testutil.OpenPG(t)
	require.NoError(t, testutil.ApplyMigrations(t, db))
	repo := NewRepository(db)
	return NewService(repo), repo
}

// TestRepositoryIAPostgres 覆盖 ia 迁移到 PostgreSQL 后的主要读写路径：
// 账户/标的/资金流水/交易/持仓/总览/汇率/净值/快照/定投/配比/告警/到期。
func TestRepositoryIAPostgres(t *testing.T) {
	ctx := context.Background()
	svc, repo := newPGService(t)

	acct, err := svc.CreateAccount(ctx, &CreateAccountReq{Name: "PG 测试账户", Type: "broker", Currency: "CNY"})
	require.NoError(t, err)
	require.NotEmpty(t, acct.ID)

	asset, err := svc.CreateAsset(ctx, &CreateAssetReq{
		Code: "600519", Name: "贵州茅台", AssetType: "stock", Market: "CN-SH", Currency: "CNY",
	})
	require.NoError(t, err)
	require.NotEmpty(t, asset.ID)

	maturity := time.Now().AddDate(0, 0, 5).Format("2006-01-02")
	deposit, err := svc.CreateAsset(ctx, &CreateAssetReq{
		Code: "DEP-001", Name: "七日存款", AssetType: "deposit", Market: "BANK",
		Currency: "CNY", AnnualRate: 0.02, StartDate: time.Now().Format("2006-01-02"), MaturityDate: maturity,
	})
	require.NoError(t, err)

	// 资金流水
	flow, err := svc.CreateCashFlow(ctx, &CreateCashFlowReq{
		AccountID: acct.ID, FlowType: "deposit", Amount: 100000, FlowDate: time.Now().Format("2006-01-02"),
	})
	require.NoError(t, err)
	require.NotZero(t, flow.ID)

	flows, _, totalFlows, err := svc.ListCashFlows(ctx, &ListCashFlowsReq{Page: 1, PageSize: 20, AccountID: acct.ID})
	require.NoError(t, err)
	require.Equal(t, 1, totalFlows)
	require.Len(t, flows, 1)

	// 买入交易 + 持仓重放
	tx, err := svc.CreateTransaction(ctx, &CreateTransactionReq{
		AccountID: acct.ID, AssetID: asset.ID, TradeType: "buy", Shares: 100, Price: 10, Fee: 5,
	})
	require.NoError(t, err)
	require.NotZero(t, tx.ID)

	txs, _, totalTxs, err := svc.ListTransactions(ctx, &ListTransactionsReq{Page: 1, PageSize: 20, AccountID: acct.ID})
	require.NoError(t, err)
	require.Equal(t, 1, totalTxs)
	require.Len(t, txs, 1)
	require.Equal(t, asset.ID, txs[0].AssetID)

	positions, err := svc.ListPositions(ctx, &ListPositionsReq{AccountID: acct.ID})
	require.NoError(t, err)
	require.Len(t, positions, 1)
	require.InDelta(t, 100, positions[0].Shares, 1e-6)
	require.InDelta(t, 10.05, positions[0].AvgCost, 1e-6)
	require.Equal(t, asset.ID, positions[0].AssetID)
	require.NotNil(t, positions[0].Asset)
	require.Equal(t, asset.ID, positions[0].Asset.ID)

	// 手工估值
	require.NoError(t, svc.UpdateLastPrice(ctx, acct.ID, asset.ID, 12))
	positions, err = svc.ListPositions(ctx, &ListPositionsReq{AccountID: acct.ID})
	require.NoError(t, err)
	require.InDelta(t, 12, positions[0].LastPrice, 1e-6)

	overview, err := svc.Overview(ctx)
	require.NoError(t, err)
	require.NotNil(t, overview)

	// 汇率 upsert 覆盖
	today := time.Now().Format("2006-01-02")
	require.NoError(t, repo.UpsertFxRate(ctx, &FxRate{BaseCcy: "USD", QuoteCcy: "CNY", Rate: 7.2, RateDate: today, Source: "manual"}))
	require.NoError(t, repo.UpsertFxRate(ctx, &FxRate{BaseCcy: "USD", QuoteCcy: "CNY", Rate: 7.25, RateDate: today, Source: "manual"}))
	rates, err := repo.LatestFxRates(ctx)
	require.NoError(t, err)
	require.InDelta(t, 7.25, rates["USD->CNY"], 1e-6)

	// 净值历史 upsert 覆盖
	require.NoError(t, repo.UpsertPrice(ctx, asset.ID, today, 11, "manual"))
	require.NoError(t, repo.UpsertPrice(ctx, asset.ID, today, 12, "manual"))
	prices, err := repo.ListPriceHistory(ctx, asset.ID, 10)
	require.NoError(t, err)
	require.Len(t, prices, 1)
	require.InDelta(t, 12, prices[0].Nav, 1e-6)

	// 组合快照
	snap, err := svc.GenerateSnapshots(ctx)
	require.NoError(t, err)
	require.Equal(t, today, snap.Date)
	require.Zero(t, snap.Failed)

	// 定投计划
	plan, err := svc.CreateDCAPlan(ctx, &CreateDCAPlanReq{
		Name: "月度定投", AccountID: acct.ID, AssetID: asset.ID, Amount: 1000,
		Cycle: "monthly", ExecDay: 1, StartDate: today,
	})
	require.NoError(t, err)
	require.NotEmpty(t, plan.ID)

	plans, _, totalPlans, err := svc.ListDCAPlans(ctx, &ListDCAPlansReq{Page: 1, PageSize: 20, AccountID: acct.ID})
	require.NoError(t, err)
	require.Equal(t, 1, totalPlans)
	require.Len(t, plans, 1)
	require.False(t, plans[0].AutoBuy)

	// 资产配比
	alloc, err := svc.CreateAllocation(ctx, &CreateAllocationReq{Category: "stock", TargetRatio: 0.5})
	require.NoError(t, err)
	require.NotEmpty(t, alloc.ID)

	allocs, err := svc.ListAllocations(ctx, &ListAllocationsReq{})
	require.NoError(t, err)
	require.Len(t, allocs, 1)

	// 独立费用写入/查询
	fee, err := repo.CreateFee(ctx, &FeeRecord{
		AccountID: acct.ID, FeeType: "management", Amount: 12.5, Currency: "CNY",
		ChargeDate: today, Remark: "PG 测试费用",
	})
	require.NoError(t, err)
	require.NotZero(t, fee.ID)
	fees, _, totalFees, err := repo.ListFees(ctx, &ListFeesReq{Page: 1, PageSize: 20, AccountID: acct.ID})
	require.NoError(t, err)
	require.Equal(t, 1, totalFees)
	require.Len(t, fees, 1)

	// 价格告警
	alert, err := svc.CreateAlert(ctx, &CreateAlertReq{
		AccountID: acct.ID, AssetID: asset.ID, AlertType: "take_profit", TargetPrice: 20,
	})
	require.NoError(t, err)
	require.NotEmpty(t, alert.ID)

	alerts, _, totalAlerts, err := svc.ListAlerts(ctx, &ListAlertsReq{Page: 1, PageSize: 20, AccountID: acct.ID})
	require.NoError(t, err)
	require.Equal(t, 1, totalAlerts)
	require.Len(t, alerts, 1)
	require.NotNil(t, alerts[0].Asset)
	require.Equal(t, asset.ID, alerts[0].Asset.ID)

	// 年度费用/分红报表使用 EXTRACT(YEAR ...) 聚合
	feesReport, err := svc.FeesReport(ctx, &AnalyticsReq{AccountID: acct.ID})
	require.NoError(t, err)
	require.NotNil(t, feesReport)
	dividendReport, err := svc.DividendReport(ctx, &AnalyticsReq{AccountID: acct.ID})
	require.NoError(t, err)
	require.NotNil(t, dividendReport)

	// 到期检测：存款需有持仓才会进入到期提醒
	require.NoError(t, repo.UpsertPosition(ctx, &Position{
		AccountID: acct.ID, AssetID: deposit.ID, Shares: 1, AvailableShares: 1,
		AvgCost: 100, CostAmount: 100, Currency: "CNY", Status: "holding",
	}))
	maturing, err := repo.ListMaturingAssets(ctx, 7)
	require.NoError(t, err)
	found := false
	for _, m := range maturing {
		if m.AssetID == deposit.ID {
			found = true
			require.GreaterOrEqual(t, m.DaysLeft, 0)
		}
	}
	require.True(t, found, "到期 5 天的存款应出现在 7 天窗口内")

	// 删除交易后重放持仓
	require.NoError(t, svc.DeleteTransaction(ctx, tx.ID))
	positions, err = svc.ListPositions(ctx, &ListPositionsReq{AccountID: acct.ID})
	require.NoError(t, err)
	for _, p := range positions {
		require.NotEqual(t, asset.ID, p.AssetID, "卖出/删除后股票持仓应被清除")
	}
}
