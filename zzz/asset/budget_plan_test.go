package asset

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func budgetInt64Ptr(v int64) *int64 { return &v }

func TestBudgetMonthHelpers(t *testing.T) {
	prev, err := budgetMonthAdd("2026-01", -1)
	require.NoError(t, err)
	require.Equal(t, "2025-12", prev)
	months, err := budgetMonthList("2025-11", "2026-01")
	require.NoError(t, err)
	require.Equal(t, []string{"2025-11", "2025-12", "2026-01"}, months)
	_, err = budgetMonthAdd("2026-13", 0)
	require.Error(t, err)
}

func TestComputeBudgetGroupPlanRolloverOverrideAndSpend(t *testing.T) {
	group := &BudgetGroup{
		ID: 1, Name: "家庭预算", Currency: "CNY", RolloverDefault: false,
		CreatedAt: time.Date(2026, 11, 1, 0, 0, 0, 0, time.Local),
	}
	catDining, catTransport := int64(1), int64(2)
	items := []BudgetGroupItem{
		{ID: 1, GroupID: 1, CategoryID: &catDining, Name: "餐饮", DefaultMonthlyAmount: "1000.0000", Rollover: true},
		{ID: 2, GroupID: 1, CategoryID: &catTransport, Name: "交通", DefaultMonthlyAmount: "500.0000", Rollover: false},
	}
	overrides := map[string]map[int64]BudgetMonthOverride{
		"2026-12": {1: {ItemID: 1, PeriodKey: "2026-12", Amount: "1200.0000"}},
	}
	spendByMonth := map[string]map[int64]string{
		"2026-11": {1: "600.0000", 2: "300.0000", 0: "900.0000"},
		"2026-12": {1: "1600.0000", 2: "200.0000", 0: "1800.0000"},
	}
	plan := computeBudgetGroupPlan(group, items, "2026-12", overrides, spendByMonth)
	require.Len(t, plan.Items, 2)

	dining := plan.Items[0]
	require.Equal(t, int64(1), dining.ItemID)
	require.True(t, dining.HasOverride)
	require.Equal(t, "1200.0000", dining.OverrideAmount)
	// 11 月默认 1000 - 支出 600 = 400 结转，12 月覆盖 1200 + 400 = 1600
	require.Equal(t, "400.0000", dining.RolloverCarryIn)
	require.Equal(t, "1600.0000", dining.EffectiveBudget)
	require.Equal(t, "1600.0000", dining.Spent)
	require.Equal(t, "0.0000", dining.Remaining)
	require.Equal(t, "100.00", dining.UsagePercent)
	require.False(t, dining.Exceeded)

	transport := plan.Items[1]
	require.False(t, transport.Rollover)
	require.Equal(t, "0.0000", transport.RolloverCarryIn)
	require.Equal(t, "500.0000", transport.EffectiveBudget)
	require.Equal(t, "200.0000", transport.Spent)
	require.Equal(t, "300.0000", transport.Remaining)
	require.Equal(t, "40.00", transport.UsagePercent)
	require.False(t, transport.Exceeded)

	require.Equal(t, "2100.0000", plan.TotalBudget)
	require.Equal(t, "1800.0000", plan.TotalSpent)
	require.Equal(t, "300.0000", plan.TotalRemaining)
}

func TestBuildSpendingInsights(t *testing.T) {
	asOf := time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local)
	rows := []budgetMonthExpenseRow{
		{Month: "2026-10", CategoryID: 1, CategoryName: "餐饮", Amount: "1000.0000"},
		{Month: "2026-10", CategoryID: 2, CategoryName: "交通", Amount: "500.0000"},
		{Month: "2026-11", CategoryID: 1, CategoryName: "餐饮", Amount: "1200.0000"},
		{Month: "2026-11", CategoryID: 2, CategoryName: "交通", Amount: "400.0000"},
		{Month: "2026-12", CategoryID: 1, CategoryName: "餐饮", Amount: "800.0000"},
		{Month: "2026-12", CategoryID: 2, CategoryName: "交通", Amount: "600.0000"},
		{Month: "2026-12", CategoryID: 3, CategoryName: "购物", Amount: "1000.0000"},
	}
	largest := []budgetLargestExpenseRow{
		{JournalID: 9, OccurredDate: "2026-12-10", Vendor: "超市", CategoryName: "购物", Amount: "1000.0000"},
	}
	resp := buildSpendingInsights(rows, largest, asOf, 3, 2)
	require.Equal(t, "2026-10", resp.FromMonth)
	require.Equal(t, "2026-12", resp.ToMonth)
	require.Equal(t, "5500.0000", resp.TotalExpense)
	require.Equal(t, "1833.3333", resp.MonthlyAverage)
	require.Equal(t, "2400.0000", resp.CurrentMonthExpense)
	require.Equal(t, "1600.0000", resp.PreviousMonthExpense)
	require.NotNil(t, resp.MoMChangePercent)
	require.InDelta(t, 50, *resp.MoMChangePercent, 1e-6)
	require.Len(t, resp.TopCategories, 2)
	require.Equal(t, int64(1), resp.TopCategories[0].CategoryID)
	require.Equal(t, "3000.0000", resp.TopCategories[0].Amount)
	require.InDelta(t, 54.5455, resp.TopCategories[0].SharePercent, 0.01)
	require.Equal(t, "800.0000", resp.TopCategories[0].CurrentMonthAmount)
	require.NotNil(t, resp.TopCategories[0].ChangePercent)
	require.InDelta(t, -33.3333, *resp.TopCategories[0].ChangePercent, 0.01)
	require.Equal(t, int64(2), resp.TopCategories[1].CategoryID)
	require.InDelta(t, 50, *resp.TopCategories[1].ChangePercent, 0.01)
	require.Len(t, resp.MonthlyTrend, 3)
	require.Equal(t, "1500.0000", resp.MonthlyTrend[0].Total)
	require.Equal(t, "餐饮", resp.MonthlyTrend[0].TopCategory)
	require.Equal(t, "购物", resp.MonthlyTrend[2].TopCategory)
	require.Len(t, resp.LargestExpenses, 1)
	require.Equal(t, "1000.0000", resp.LargestExpenses[0].Amount)
	require.NotEmpty(t, resp.Highlights)
	require.Contains(t, resp.Highlights[0], "餐饮")
}
