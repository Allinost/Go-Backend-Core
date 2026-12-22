package financehealth

import (
	"math/big"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestBudgetGroupUsageRolloverOverrideAndExceeded(t *testing.T) {
	items := []budgetItemRow{
		{ID: 1, CategoryKey: 10, Name: "餐饮", DefaultAmount: "1000", Rollover: true},
		{ID: 2, CategoryKey: 20, Name: "交通", DefaultAmount: "500", Rollover: false},
	}
	overrides := map[string]map[int64]*big.Rat{
		"2026-02": {2: big.NewRat(800, 1)},
	}
	spend := map[string]map[int64]*big.Rat{}
	budgetAddSpend(spend, "2026-01", 10, big.NewRat(400, 1))
	budgetAddSpend(spend, "2026-02", 10, big.NewRat(1300, 1))
	budgetAddSpend(spend, "2026-02", 20, big.NewRat(900, 1))

	usage := computeBudgetGroupUsage("2026-01", "2026-02", items, overrides, spend)
	// 餐饮：1 月结转 600，2 月有效预算 1600，支出 1300 未超；
	// 交通：2 月覆盖预算 800，支出 900 超支；组总计预算 2400，支出 2200，未整体超支。
	require.False(t, usage.Exceeded)
	require.Equal(t, "2400", usage.TotalBudget.FloatString(0))
	require.Equal(t, "2200", usage.TotalSpent.FloatString(0))

	budgetAddSpend(spend, "2026-02", 10, big.NewRat(400, 1))
	usage = computeBudgetGroupUsage("2026-01", "2026-02", items, overrides, spend)
	require.True(t, usage.Exceeded)
	require.Equal(t, "2600", usage.TotalSpent.FloatString(0))
	require.Equal(t, "200", usage.OverAmount.FloatString(0))
	require.Equal(t, []string{"餐饮", "交通"}, usage.ExceededItems)
}

func TestFxRateStaleUses36HourThreshold(t *testing.T) {
	rateDate := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	require.False(t, fxRateStale(rateDate, rateDate.Add(36*time.Hour)))
	require.True(t, fxRateStale(rateDate, rateDate.Add(36*time.Hour+time.Second)))
	require.True(t, fxRateStale(rateDate, rateDate.Add(7*24*time.Hour)))
}
