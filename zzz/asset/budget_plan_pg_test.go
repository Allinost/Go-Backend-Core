package asset

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBudgetGroupPlanAndInsightsPostgres(t *testing.T) {
	ctx := context.Background()
	svc, _ := newPGAssetService(t)

	cat, err := svc.CreateCategory(ctx, &CreateCategoryReq{Kind: CategoryExpense, Name: "预算餐饮"})
	require.NoError(t, err)
	rollover := true
	group, err := svc.CreateBudgetGroup(ctx, &CreateBudgetGroupReq{
		Name: "家庭预算组", RolloverDefault: &rollover,
	}, "tester")
	require.NoError(t, err)
	require.True(t, group.RolloverDefault)

	group, err = svc.ReplaceBudgetGroupItems(ctx, group.ID, &ReplaceBudgetGroupItemsReq{Items: []BudgetGroupItemReq{
		{CategoryID: &cat.ID, DefaultMonthlyAmount: "1000", SortOrder: 1},
	}}, "tester")
	require.NoError(t, err)
	require.Len(t, group.Items, 1)
	itemID := group.Items[0].ID
	require.True(t, group.Items[0].Rollover)

	plan, err := svc.ReplaceBudgetMonthOverrides(ctx, group.ID, "2026-12", &ReplaceBudgetMonthOverridesReq{
		Items: []BudgetOverrideItemReq{{ItemID: itemID, Amount: "1200", Note: "节日月"}},
	}, "tester")
	require.NoError(t, err)
	require.Len(t, plan.Items, 1)
	require.True(t, plan.Items[0].HasOverride)
	require.Equal(t, "1200.0000", plan.Items[0].EffectiveBudget)

	copyResp, err := svc.CopyBudgetMonth(ctx, group.ID, &CopyBudgetMonthReq{
		FromPeriodKey: "2026-12", ToPeriodKey: "2027-01",
	}, "tester")
	require.NoError(t, err)
	require.Equal(t, 1, copyResp.Copied)
	require.Len(t, copyResp.Plan.Items, 1)
	require.True(t, copyResp.Plan.Items[0].HasOverride)
	require.Equal(t, "1200.0000", copyResp.Plan.Items[0].OverrideAmount)

	planAfterDelete, err := svc.DeleteBudgetMonthOverrides(ctx, group.ID, "2027-01")
	require.NoError(t, err)
	require.False(t, planAfterDelete.Items[0].HasOverride)
	// rollover=true：2026-12 有效预算 1200 未支出全额结转到 2027-01，故有效预算=1000+1200=2200
	require.Equal(t, "1200.0000", planAfterDelete.Items[0].RolloverCarryIn)
	require.Equal(t, "2200.0000", planAfterDelete.Items[0].EffectiveBudget)

	insights, err := svc.SpendingInsights(ctx, &SpendingInsightsReq{AsOfMonth: "2026-12", Months: 3})
	require.NoError(t, err)
	require.Equal(t, "2026-12", insights.AsOfMonth)
	require.Len(t, insights.MonthlyTrend, 3)

	require.NoError(t, svc.DeleteBudgetGroup(ctx, group.ID, "tester"))
	_, err = svc.GetBudgetGroup(ctx, group.ID)
	require.Error(t, err)
	var ae *AssetError
	require.ErrorAs(t, err, &ae)
	require.Equal(t, ErrBudgetGroupNotFound, ae.Code)
}
