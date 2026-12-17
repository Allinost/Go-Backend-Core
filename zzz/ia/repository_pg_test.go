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

// TestRepositoryIAMutationsPostgres 覆盖 ia 在 PostgreSQL 上的更新/删除/确认与报表路径。
func TestRepositoryIAMutationsPostgres(t *testing.T) {
	ctx := context.Background()
	svc, repo := newPGService(t)
	today := time.Now().Format("2006-01-02")

	// 账户更新 / 删除
	emptyAcct, err := svc.CreateAccount(ctx, &CreateAccountReq{Name: "待删除账户", Type: "broker", Currency: "CNY"})
	require.NoError(t, err)
	newName := "已改名账户"
	updatedAcct, err := svc.UpdateAccount(ctx, emptyAcct.ID, &UpdateAccountReq{Name: &newName})
	require.NoError(t, err)
	require.Equal(t, newName, updatedAcct.Name)
	require.NoError(t, svc.DeleteAccount(ctx, emptyAcct.ID))

	// 佣金/ETF/额外费率：创建、回读、更新与范围校验（0-1%）
	rate := 0.0005
	etfRate := 0.0001
	extraRate := 0.00005
	commissionAcct, err := svc.CreateAccount(ctx, &CreateAccountReq{
		Name: "佣金账户", Type: "broker", Currency: "CNY",
		CommissionRate: &rate, ETFCommissionRate: &etfRate, ExtraFeeRate: &extraRate,
	})
	require.NoError(t, err)
	require.InDelta(t, 0.0005, commissionAcct.CommissionRate, 1e-9)
	require.InDelta(t, 0.0001, commissionAcct.ETFCommissionRate, 1e-9)
	require.InDelta(t, 0.00005, commissionAcct.ExtraFeeRate, 1e-9)
	newRate := 0.00025
	newETFRate := 0.00008
	newExtraRate := 0.00002
	updatedCommission, err := svc.UpdateAccount(ctx, commissionAcct.ID, &UpdateAccountReq{
		CommissionRate: &newRate, ETFCommissionRate: &newETFRate, ExtraFeeRate: &newExtraRate,
	})
	require.NoError(t, err)
	require.InDelta(t, 0.00025, updatedCommission.CommissionRate, 1e-9)
	require.InDelta(t, 0.00008, updatedCommission.ETFCommissionRate, 1e-9)
	require.InDelta(t, 0.00002, updatedCommission.ExtraFeeRate, 1e-9)
	badRate := 0.02
	_, err = svc.CreateAccount(ctx, &CreateAccountReq{Name: "非法佣金账户", Type: "broker", Currency: "CNY", CommissionRate: &badRate})
	require.Error(t, err)
	_, err = svc.UpdateAccount(ctx, commissionAcct.ID, &UpdateAccountReq{CommissionRate: &badRate})
	require.Error(t, err)
	_, err = svc.UpdateAccount(ctx, commissionAcct.ID, &UpdateAccountReq{ETFCommissionRate: &badRate})
	require.Error(t, err)
	_, err = svc.UpdateAccount(ctx, commissionAcct.ID, &UpdateAccountReq{ExtraFeeRate: &badRate})
	require.Error(t, err)
	require.NoError(t, svc.DeleteAccount(ctx, commissionAcct.ID))

	// 标的更新 / 删除（无持仓）
	emptyAsset, err := svc.CreateAsset(ctx, &CreateAssetReq{
		Code: "TEST-001", Name: "待删除标的", AssetType: "fund", Market: "OTC", Currency: "CNY",
	})
	require.NoError(t, err)
	newRisk := "R3"
	updatedAsset, err := svc.UpdateAsset(ctx, emptyAsset.ID, &UpdateAssetReq{RiskLevel: &newRisk})
	require.NoError(t, err)
	require.Equal(t, newRisk, updatedAsset.RiskLevel)
	require.NoError(t, svc.DeleteAsset(ctx, emptyAsset.ID))

	// 主账户 + 标的 + 已确认买入
	acct, err := svc.CreateAccount(ctx, &CreateAccountReq{Name: "交易账户", Type: "broker", Currency: "CNY"})
	require.NoError(t, err)
	asset, err := svc.CreateAsset(ctx, &CreateAssetReq{
		Code: "000001", Name: "平安银行", AssetType: "stock", Market: "CN-SZ", Currency: "CNY",
	})
	require.NoError(t, err)

	buy, err := svc.CreateTransaction(ctx, &CreateTransactionReq{
		AccountID: acct.ID, AssetID: asset.ID, TradeType: "buy", Shares: 100, Price: 10,
	})
	require.NoError(t, err)

	// 追踪目标
	require.NoError(t, svc.SetPositionTarget(ctx, &SetPositionTargetReq{
		AccountID: acct.ID, AssetID: asset.ID, TargetPrice: 15, StopLossPrice: 8,
	}))
	positions, err := svc.ListPositions(ctx, &ListPositionsReq{AccountID: acct.ID})
	require.NoError(t, err)
	require.Len(t, positions, 1)
	require.InDelta(t, 15, positions[0].TargetPrice, 1e-6)
	require.InDelta(t, 8, positions[0].StopLossPrice, 1e-6)

	// 在途交易确认
	pending, err := svc.CreateTransaction(ctx, &CreateTransactionReq{
		AccountID: acct.ID, AssetID: asset.ID, TradeType: "buy", Shares: 50, Price: 11, Status: "pending",
	})
	require.NoError(t, err)
	require.Equal(t, "pending", pending.Status)
	require.NoError(t, svc.ConfirmTransaction(ctx, pending.ID))
	confirmed, err := repo.GetTransaction(ctx, pending.ID)
	require.NoError(t, err)
	require.Equal(t, "confirmed", confirmed.Status)

	positions, err = svc.ListPositions(ctx, &ListPositionsReq{AccountID: acct.ID})
	require.NoError(t, err)
	require.Len(t, positions, 1)
	require.InDelta(t, 150, positions[0].Shares, 1e-6)

	// 删除在途交易并回放
	require.NoError(t, svc.DeleteTransaction(ctx, pending.ID))
	positions, err = svc.ListPositions(ctx, &ListPositionsReq{AccountID: acct.ID})
	require.NoError(t, err)
	require.InDelta(t, 100, positions[0].Shares, 1e-6)

	// 资金流水删除
	flow, err := svc.CreateCashFlow(ctx, &CreateCashFlowReq{
		AccountID: acct.ID, FlowType: "deposit", Amount: 5000, FlowDate: today,
	})
	require.NoError(t, err)
	require.NoError(t, svc.DeleteCashFlow(ctx, flow.ID))

	// 独立费用删除
	fee, err := repo.CreateFee(ctx, &FeeRecord{
		AccountID: acct.ID, FeeType: "custody", Amount: 3, Currency: "CNY", ChargeDate: today,
	})
	require.NoError(t, err)
	require.NoError(t, repo.DeleteFee(ctx, fee.ID))

	// 定投更新 / 删除
	plan, err := svc.CreateDCAPlan(ctx, &CreateDCAPlanReq{
		Name: "原始定投", AccountID: acct.ID, AssetID: asset.ID, Amount: 500,
		Cycle: "monthly", ExecDay: 1, StartDate: today,
	})
	require.NoError(t, err)
	planName := "改名定投"
	planAmount := 800.0
	updatedPlan, err := svc.UpdateDCAPlan(ctx, plan.ID, &UpdateDCAPlanReq{Name: &planName, Amount: &planAmount})
	require.NoError(t, err)
	require.Equal(t, planName, updatedPlan.Name)
	require.InDelta(t, 800, updatedPlan.Amount, 1e-6)
	require.NoError(t, svc.DeleteDCAPlan(ctx, plan.ID))
	plans, _, totalPlans, err := svc.ListDCAPlans(ctx, &ListDCAPlansReq{Page: 1, PageSize: 20})
	require.NoError(t, err)
	require.Zero(t, totalPlans)
	require.Empty(t, plans)

	// 配比更新 / 回顾 / 删除
	alloc, err := svc.CreateAllocation(ctx, &CreateAllocationReq{Category: "stock", TargetRatio: 0.5})
	require.NoError(t, err)
	ratio := 0.7
	updatedAlloc, err := svc.UpdateAllocation(ctx, alloc.ID, &UpdateAllocationReq{TargetRatio: &ratio})
	require.NoError(t, err)
	require.InDelta(t, 0.7, updatedAlloc.TargetRatio, 1e-6)
	review, err := svc.AllocationReview(ctx, acct.ID)
	require.NoError(t, err)
	require.NotNil(t, review)
	require.NoError(t, svc.DeleteAllocation(ctx, alloc.ID))

	// 告警更新 / 删除
	alert, err := svc.CreateAlert(ctx, &CreateAlertReq{
		AccountID: acct.ID, AssetID: asset.ID, AlertType: "stop_loss", TargetPrice: 9,
	})
	require.NoError(t, err)
	newTarget := 8.5
	newNote := "更新后的告警"
	updatedAlert, err := svc.UpdateAlert(ctx, alert.ID, &UpdateAlertReq{TargetPrice: &newTarget, Note: &newNote})
	require.NoError(t, err)
	require.InDelta(t, 8.5, updatedAlert.TargetPrice, 1e-6)
	require.Equal(t, newNote, updatedAlert.Note)
	require.NoError(t, svc.DeleteAlert(ctx, alert.ID))

	// 汇率列表
	require.NoError(t, repo.UpsertFxRate(ctx, &FxRate{BaseCcy: "USD", QuoteCcy: "CNY", Rate: 7.1, RateDate: today, Source: "manual"}))
	fx, err := repo.ListFxRates(ctx, &ListFxRatesReq{BaseCcy: "USD", QuoteCcy: "CNY"})
	require.NoError(t, err)
	require.Len(t, fx, 1)

	// 分析报表
	risk, err := svc.RiskMetrics(ctx, &AnalyticsReq{AccountID: acct.ID}, 10)
	require.NoError(t, err)
	require.NotNil(t, risk)
	returns, err := svc.ReturnsAnalytics(ctx, &AnalyticsReq{AccountID: acct.ID})
	require.NoError(t, err)
	require.NotNil(t, returns)
	equity, err := svc.EquityCurve(ctx, &AnalyticsReq{AccountID: acct.ID}, "")
	require.NoError(t, err)
	require.NotNil(t, equity)
	tradesReview, err := svc.TradesReview(ctx, &AnalyticsReq{AccountID: acct.ID})
	require.NoError(t, err)
	require.NotNil(t, tradesReview)

	// CSV 导入 + 去重（覆盖 TxTupleExists / 自动建标的 / 重放）
	csvText := "日期,类型,代码,市场,名称,份额,价格,费用\n2026-11-30,buy,600519,CN-SH,贵州茅台,10,100,1\n"
	imp, err := svc.ImportTransactions(ctx, &ImportTxReq{AccountID: acct.ID, CSV: csvText, AutoCreate: true})
	require.NoError(t, err)
	require.Equal(t, 1, imp.TotalRows)
	require.Equal(t, 1, imp.Created)
	require.Empty(t, imp.Errors)
	impAgain, err := svc.ImportTransactions(ctx, &ImportTxReq{AccountID: acct.ID, CSV: csvText, AutoCreate: true})
	require.NoError(t, err)
	require.Equal(t, 1, impAgain.Duplicates)

	// 买入与在途交易清理后，原持仓归零
	require.NoError(t, svc.DeleteTransaction(ctx, buy.ID))
	positions, err = svc.ListPositions(ctx, &ListPositionsReq{AccountID: acct.ID})
	require.NoError(t, err)
	for _, p := range positions {
		require.NotEqual(t, asset.ID, p.AssetID, "删除买入后原标的持仓应清除")
	}
}

// 账户/标的/资金流水/交易/持仓/总览/汇率/净值/快照/定投/配比/告警/到期。
// TestIAReplayWAFIFOPostgres 验证 WA/FIFO 重放后的已实现收益与剩余持仓成本。
func TestIAReplayWAFIFOPostgres(t *testing.T) {
	ctx := context.Background()
	svc, repo := newPGService(t)

	asset, err := svc.CreateAsset(ctx, &CreateAssetReq{
		Code: "FIFO-001", Name: "成本测试标的", AssetType: "stock", Market: "CN-SH", Currency: "CNY",
	})
	require.NoError(t, err)

	newAccount := func(name, method string) *Account {
		acct, err := svc.CreateAccount(ctx, &CreateAccountReq{Name: name, Type: "broker", Currency: "CNY", CostMethod: method})
		require.NoError(t, err)
		return acct
	}

	run := func(acct *Account) *Transaction {
		_, err := svc.CreateTransaction(ctx, &CreateTransactionReq{
			AccountID: acct.ID, AssetID: asset.ID, TradeType: "buy", Shares: 100, Price: 10,
		})
		require.NoError(t, err)
		_, err = svc.CreateTransaction(ctx, &CreateTransactionReq{
			AccountID: acct.ID, AssetID: asset.ID, TradeType: "buy", Shares: 100, Price: 20,
		})
		require.NoError(t, err)
		sell, err := svc.CreateTransaction(ctx, &CreateTransactionReq{
			AccountID: acct.ID, AssetID: asset.ID, TradeType: "sell", Shares: 150, Price: 30,
		})
		require.NoError(t, err)
		return sell
	}

	waAcct := newAccount("WA 账户", "wa")
	waSell := run(waAcct)
	waSell, err = repo.GetTransaction(ctx, waSell.ID)
	require.NoError(t, err)
	require.InDelta(t, 2250, waSell.RealizedPnL, 1e-6) // 4500 - 150×15

	waPos, err := svc.ListPositions(ctx, &ListPositionsReq{AccountID: waAcct.ID})
	require.NoError(t, err)
	require.Len(t, waPos, 1)
	require.InDelta(t, 50, waPos[0].Shares, 1e-6)
	require.InDelta(t, 15, waPos[0].AvgCost, 1e-6)

	fifoAcct := newAccount("FIFO 账户", "fifo")
	fifoSell := run(fifoAcct)
	fifoSell, err = repo.GetTransaction(ctx, fifoSell.ID)
	require.NoError(t, err)
	require.InDelta(t, 2500, fifoSell.RealizedPnL, 1e-6) // 4500 - (100×10 + 50×20)

	fifoPos, err := svc.ListPositions(ctx, &ListPositionsReq{AccountID: fifoAcct.ID})
	require.NoError(t, err)
	require.Len(t, fifoPos, 1)
	require.InDelta(t, 50, fifoPos[0].Shares, 1e-6)
	require.InDelta(t, 20, fifoPos[0].AvgCost, 1e-6)

	lots, err := repo.RealizedLotsByAsset(ctx, fifoAcct.ID, asset.ID)
	require.NoError(t, err)
	require.Len(t, lots, 1)
	require.InDelta(t, 150, lots[0].Shares, 1e-6)
	require.NotZero(t, lots[0].LotTransactionID, "FIFO 应记录命中的首个买入批次")
}

// TestIAAnalyticsPostgres 覆盖 PostgreSQL 下的收益/费用/分红/风险报表。
func TestIAAnalyticsPostgres(t *testing.T) {
	ctx := context.Background()
	svc, repo := newPGService(t)
	today := time.Now().Format("2006-01-02")

	acct, err := svc.CreateAccount(ctx, &CreateAccountReq{Name: "分析账户", Type: "broker", Currency: "CNY"})
	require.NoError(t, err)
	asset, err := svc.CreateAsset(ctx, &CreateAssetReq{
		Code: "600000", Name: "浦发银行", AssetType: "stock", Market: "CN-SH", Currency: "CNY",
	})
	require.NoError(t, err)

	_, err = svc.CreateTransaction(ctx, &CreateTransactionReq{
		AccountID: acct.ID, AssetID: asset.ID, TradeType: "buy", Shares: 100, Price: 10, Fee: 5,
	})
	require.NoError(t, err)
	_, err = svc.CreateTransaction(ctx, &CreateTransactionReq{
		AccountID: acct.ID, AssetID: asset.ID, TradeType: "sell", Shares: 50, Price: 12, Fee: 3,
	})
	require.NoError(t, err)
	_, err = svc.CreateTransaction(ctx, &CreateTransactionReq{
		AccountID: acct.ID, AssetID: asset.ID, TradeType: "dividend_cash", Amount: 50, Tax: 5,
	})
	require.NoError(t, err)
	_, err = repo.CreateFee(ctx, &FeeRecord{
		AccountID: acct.ID, FeeType: "management", Amount: 7, Currency: "CNY", ChargeDate: today,
	})
	require.NoError(t, err)

	div, err := svc.DividendReport(ctx, &AnalyticsReq{AccountID: acct.ID})
	require.NoError(t, err)
	require.InDelta(t, 50, div.TotalGross, 1e-6)
	require.InDelta(t, 5, div.TotalTax, 1e-6)
	require.InDelta(t, 45, div.TotalNet, 1e-6)

	fees, err := svc.FeesReport(ctx, &AnalyticsReq{AccountID: acct.ID})
	require.NoError(t, err)
	require.InDelta(t, 8, fees.TotalTradeFees, 1e-6)
	require.InDelta(t, 5, fees.TotalTradeTax, 1e-6)
	require.InDelta(t, 7, fees.TotalStandalone, 1e-6)
	require.InDelta(t, 20, fees.Grand, 1e-6)

	risk, err := svc.RiskMetrics(ctx, &AnalyticsReq{AccountID: acct.ID}, 10)
	require.NoError(t, err)
	require.NotNil(t, risk)
	returns, err := svc.ReturnsAnalytics(ctx, &AnalyticsReq{AccountID: acct.ID})
	require.NoError(t, err)
	require.NotNil(t, returns)
	review, err := svc.TradesReview(ctx, &AnalyticsReq{AccountID: acct.ID})
	require.NoError(t, err)
	require.NotNil(t, review)
	curve, err := svc.EquityCurve(ctx, &AnalyticsReq{AccountID: acct.ID}, "")
	require.NoError(t, err)
	require.NotNil(t, curve)
}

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
	_, err = svc.CreateTransaction(ctx, &CreateTransactionReq{
		AccountID: acct.ID, AssetID: deposit.ID, TradeType: "buy", Shares: 100, Price: 1,
	})
	require.NoError(t, err)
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

	// 存款计息与到期检查（含幂等）
	accrued, err := svc.AccrueInterest(ctx)
	require.NoError(t, err)
	require.Empty(t, accrued.Errors)
	accruedAgain, err := svc.AccrueInterest(ctx)
	require.NoError(t, err)
	require.Empty(t, accruedAgain.Errors)
	require.Zero(t, accruedAgain.Accrued, "同一天重复计息应全部跳过")
	maturityCheck, err := svc.CheckMaturities(ctx)
	require.NoError(t, err)
	require.GreaterOrEqual(t, maturityCheck.Count, 1)

	// 删除交易后重放持仓
	require.NoError(t, svc.DeleteTransaction(ctx, tx.ID))
	positions, err = svc.ListPositions(ctx, &ListPositionsReq{AccountID: acct.ID})
	require.NoError(t, err)
	for _, p := range positions {
		require.NotEqual(t, asset.ID, p.AssetID, "卖出/删除后股票持仓应被清除")
	}
}
