package asset

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/testutil"
)

// newPGAssetService 在临时 schema 上应用全部 PG 迁移，返回资产模块 Service。
// 未设置 TEST_DATABASE_URL 时 testutil.OpenPG 会跳过测试。
func newPGAssetService(t *testing.T) (*Service, *Repository) {
	t.Helper()
	db := testutil.OpenPG(t)
	require.NoError(t, testutil.ApplyMigrations(t, db))
	repo := NewRepository(db)
	return NewService(repo), repo
}

// TestRepositoryAssetMutationsPostgres 覆盖分类/条目/估值/图表偏好/汇率/退休方案的写路径。
func TestRepositoryAssetMutationsPostgres(t *testing.T) {
	ctx := context.Background()
	svc, _ := newPGAssetService(t)
	today := time.Now().Format("2006-01-02")

	// 分类更新 / 子分类 / 删除
	parent, err := svc.CreateCategory(ctx, &CreateCategoryReq{Kind: CategoryStoredValue, Name: "一级分类"})
	require.NoError(t, err)
	child, err := svc.CreateCategory(ctx, &CreateCategoryReq{ParentID: &parent.ID, Kind: CategoryStoredValue, Name: "二级分类"})
	require.NoError(t, err)
	newName := "改名分类"
	updatedCategory, err := svc.UpdateCategory(ctx, child.ID, &UpdateCategoryReq{Name: &newName})
	require.NoError(t, err)
	require.Equal(t, newName, updatedCategory.Name)
	require.NoError(t, svc.DeleteCategory(ctx, child.ID))
	require.NoError(t, svc.DeleteCategory(ctx, parent.ID))

	// 条目更新 / 删除
	category, err := svc.CreateCategory(ctx, &CreateCategoryReq{Kind: CategoryStoredValue, Name: "条目分类"})
	require.NoError(t, err)
	amount := 100.0
	balance := 100.0
	item, err := svc.CreateItem(ctx, &CreateItemReq{
		CategoryID: &category.ID, Name: "测试储值", ItemType: ItemStoredValue,
		Amount: &amount, Balance: &balance,
	}, "tester")
	require.NoError(t, err)
	newItemName := "改名储值"
	updatedItem, err := svc.UpdateItem(ctx, item.ID, &UpdateItemReq{Name: &newItemName}, "tester")
	require.NoError(t, err)
	require.Equal(t, newItemName, updatedItem.Name)
	require.NoError(t, svc.DeleteItem(ctx, item.ID))
	require.NoError(t, svc.DeleteCategory(ctx, category.ID))

	// 账户 + 估值
	accountBalance := 1000.0
	account, err := svc.CreateAccount(ctx, &CreateAccountReq{
		Name: "估值账户", AccountType: AccountBankCard, Balance: &accountBalance,
	}, "tester")
	require.NoError(t, err)
	valuation, err := svc.CreateValuation(ctx, &CreateValuationReq{
		AccountID: &account.ID, Value: 1200, Currency: "CNY", ValuationDate: today, Source: "manual", Note: "测试估值",
	})
	require.NoError(t, err)
	require.NotZero(t, valuation.ID)
	valuations, err := svc.ListValuations(ctx, &ListValuationsReq{AccountID: account.ID})
	require.NoError(t, err)
	require.Len(t, valuations, 1)
	require.InDelta(t, 1200, valuations[0].Value, 1e-6)

	// 图表偏好
	require.NoError(t, svc.UpsertChartPreference(ctx, 1, &UpsertChartPrefReq{ChartKey: "overview", Config: map[string]any{"type": "donut"}}))
	require.NoError(t, svc.UpsertChartPreference(ctx, 1, &UpsertChartPrefReq{ChartKey: "trend", Config: map[string]any{"type": "bar"}}))
	prefs, err := svc.ListChartPreferences(ctx, 1)
	require.NoError(t, err)
	require.Len(t, prefs, 2)
	require.NoError(t, svc.DeleteChartPreference(ctx, 1, "overview"))
	prefs, err = svc.ListChartPreferences(ctx, 1)
	require.NoError(t, err)
	require.Len(t, prefs, 1)

	// 汇率
	require.NoError(t, svc.UpsertFxRate(ctx, &UpsertFxRateReq{Currency: "USD", RateToCNY: 7.2, RateDate: today}))
	require.NoError(t, svc.UpsertFxRate(ctx, &UpsertFxRateReq{Currency: "USD", RateToCNY: 7.25, RateDate: today}))
	rates, err := svc.ListFxRates(ctx)
	require.NoError(t, err)
	require.InDelta(t, 7.25, rates["USD"], 1e-6)

	// 退休方案
	plan, err := svc.CreateRetirementPlan(ctx, &CreateRetirementPlanReq{
		Name: "测试方案", CurrentAge: 30, RetireAge: 60, NetWorth: 1000000,
		MonthlyExpense: 8000, MonthlySaving: 10000, ExpectedReturn: 0.05,
		Inflation: 0.03, Pension: 3000, Scenario: "base",
	})
	require.NoError(t, err)
	planName := "更新方案"
	updatedPlan, err := svc.UpdateRetirementPlan(ctx, plan.ID, &UpdateRetirementPlanReq{Name: &planName})
	require.NoError(t, err)
	require.Equal(t, planName, updatedPlan.Name)
	sim, err := svc.SimulateRetirementPlan(ctx, plan.ID, &SimulateRetirementReq{})
	require.NoError(t, err)
	require.NotNil(t, sim)
	plans, err := svc.ListRetirementPlans(ctx)
	require.NoError(t, err)
	require.Len(t, plans, 1)
	require.NoError(t, svc.DeleteRetirementPlan(ctx, plan.ID))
	plans, err = svc.ListRetirementPlans(ctx)
	require.NoError(t, err)
	require.Empty(t, plans)
}

// TestRepositoryAssetPostgres 覆盖资产账户/条目/流水/总览/账单/快照，
// 并验证与投资分析账户的 UUID 关联（ia_account_id 为字符串）。
func TestRepositoryAssetPostgres(t *testing.T) {
	ctx := context.Background()
	svc, _ := newPGAssetService(t)
	today := time.Now().Format("2006-01-02")

	iaAccountID := "14e5e75a-fd4e-4ee3-a059-f33d4ee0af3a"

	category, err := svc.CreateCategory(ctx, &CreateCategoryReq{Kind: CategoryStoredValue, Name: "储值卡"})
	require.NoError(t, err)
	require.NotZero(t, category.ID)

	balance := 12000.0
	account, err := svc.CreateAccount(ctx, &CreateAccountReq{
		Name: "工资卡", AccountType: AccountBankCard, Institution: "招商银行",
		Currency: "CNY", Balance: &balance, IAAccountID: &iaAccountID,
	}, "tester")
	require.NoError(t, err)
	require.NotZero(t, account.ID)
	require.NotNil(t, account.IAAccountID)
	require.Equal(t, iaAccountID, *account.IAAccountID)

	// 关联更新为另一个 ia 账户
	newIA := "b526dac7-46cf-422c-b129-bedc9f452313"
	updated, err := svc.UpdateAccount(ctx, account.ID, &UpdateAccountReq{IAAccountID: &newIA}, "tester")
	require.NoError(t, err)
	require.NotNil(t, updated.IAAccountID)
	require.Equal(t, newIA, *updated.IAAccountID)

	// 条目
	itemAmount := 1500.0
	itemBalance := 1500.0
	item, err := svc.CreateItem(ctx, &CreateItemReq{
		CategoryID: &category.ID, Name: "咖啡储值", ItemType: ItemStoredValue,
		AccountID: &account.ID, Amount: &itemAmount, Balance: &itemBalance,
	}, "tester")
	require.NoError(t, err)
	require.NotZero(t, item.ID)

	// 收支流水
	ledger, err := svc.CreateLedger(ctx, &CreateLedgerReq{
		AccountID: &account.ID, ItemID: &item.ID, EntryType: EntryExpense,
		CategoryID: &category.ID, Amount: 30, Currency: "CNY", OccurredAt: &today, Note: "咖啡",
	})
	require.NoError(t, err)
	require.NotZero(t, ledger.ID)

	entries, hasMore, total, err := svc.ListLedger(ctx, &ListLedgerReq{Page: 1, PageSize: 20, AccountID: account.ID})
	require.NoError(t, err)
	require.False(t, hasMore)
	require.Equal(t, 1, total)
	require.Len(t, entries, 1)

	// 总览
	overview, err := svc.Overview(ctx)
	require.NoError(t, err)
	require.NotNil(t, overview)
	require.GreaterOrEqual(t, overview.TotalAssets, 0.0)

	// 月度/年度账单
	now := time.Now()
	monthly, err := svc.MonthlyBill(ctx, now.Year(), int(now.Month()))
	require.NoError(t, err)
	require.NotNil(t, monthly)
	yearly, err := svc.YearlyBill(ctx, now.Year())
	require.NoError(t, err)
	require.NotNil(t, yearly)

	// 快照
	snap, err := svc.GenerateSnapshot(ctx, today)
	require.NoError(t, err)
	require.NotNil(t, snap)
	require.Equal(t, today, snap.SnapDate.Format("2006-01-02"))
}
