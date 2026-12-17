package wealth

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/pkg/dataquality"
	"github.com/Allinost/go-backend-core/internal/services/auth"
)

func TestBuildWealthOverviewConsistencyAndDedup(t *testing.T) {
	asOf := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	resp := BuildWealthOverview(AggregationInput{
		AsOf: asOf,
		Accounts: []AssetAccountRow{
			{ID: 1, Name: "银行卡", AccountType: "bank_card", Currency: "CNY", LiquidityClass: "liquid", Balance: 1000, IncludeInAssets: true},
			{ID: 2, Name: "信用卡", AccountType: "credit_card", Currency: "USD", LiquidityClass: "liability", Balance: 200, IncludeInAssets: true},
			{ID: 3, Name: "关联投资账户", AccountType: "investment", Currency: "CNY", LiquidityClass: "fixed", IAAccountID: "ia1", Balance: 5000, IncludeInAssets: true},
			{ID: 4, Name: "缺失投资账户", AccountType: "investment", Currency: "CNY", LiquidityClass: "fixed", IAAccountID: "ia-missing", Balance: 300, IncludeInAssets: true},
			{ID: 5, Name: "欧元账户", AccountType: "bank_card", Currency: "EUR", LiquidityClass: "liquid", Balance: 100, IncludeInAssets: true},
			{ID: 6, Name: "不计入账户", AccountType: "bank_card", Currency: "CNY", LiquidityClass: "liquid", Balance: 9999, IncludeInAssets: false},
		},
		Items: []AssetItemRow{
			{ID: 1, Name: "储值卡", ItemType: "stored_value", Currency: "CNY", LiquidityClass: "liquid", Balance: 500, IncludeInAssets: true},
			{ID: 2, Name: "续费项", ItemType: "renewal", Currency: "CNY", LiquidityClass: "liquid", Balance: 100, IncludeInAssets: true},
		},
		AssetFx: map[string]float64{"USD": 7},
		IAAccounts: []IAAccountRow{
			{ID: "ia1", Name: "财富投资账户", Type: "broker", Currency: "CNY", Status: "active"},
		},
		IAPositions: []IAPositionAgg{
			{AccountID: "ia1", Currency: "CNY", Value: 5000, Cost: 4000, Count: 1},
		},
		IACash:                 []IACashAgg{{AccountID: "ia1", Currency: "CNY", Balance: 80}},
		IAFx:                   map[string]float64{},
		IncludeStandaloneItems: true,
	})

	// 投资账户：持仓 5000 + 现金净额 80 = 5080，未实现收益 1000。
	require.Equal(t, 1, resp.Investments.Accounts)
	require.InDelta(t, 5080, resp.Investments.TotalValueCNY, 1e-4)
	require.InDelta(t, 4000, resp.Investments.CostCNY, 1e-4)
	require.InDelta(t, 80, resp.Investments.CashBalanceCNY, 1e-4)
	require.InDelta(t, 1000, resp.Investments.UnrealizedPnL, 1e-4)
	require.Len(t, resp.Investments.Items, 1)
	require.Equal(t, 1, resp.Investments.Items[0].Positions)

	// 资产部分：银行卡 1000 + 缺失 IA 回退 300 + 独立条目 500 = 1800；信用卡负债 200 USD×7 = 1400。
	// 已关联 IA 的包装账户 5000 不重复计入资产；不计入账户/续费项/缺汇率欧元账户均排除。
	require.InDelta(t, 1800, resp.Assets.TotalAssets, 1e-4)
	require.InDelta(t, 1400, resp.Assets.TotalLiabilities, 1e-4)
	require.InDelta(t, 400, resp.Assets.NetWorth, 1e-4)
	require.InDelta(t, 1500, resp.Assets.LiquidAssets, 1e-4)
	require.Equal(t, []string{"EUR"}, resp.Assets.MissingFx)

	// 合并口径：总资产 = 非关联资产 1800 + 投资 5080 = 6880，总负债 1400，净资产 5480，流动资产含 IA 现金 80。
	require.InDelta(t, 6880, resp.Totals.TotalAssets, 1e-4)
	require.InDelta(t, 1400, resp.Totals.TotalLiabilities, 1e-4)
	require.InDelta(t, 5480, resp.Totals.NetWorth, 1e-4)
	require.InDelta(t, 1580, resp.Totals.LiquidAssets, 1e-4)
	require.InDelta(t, 5080, resp.Totals.InvestmentValue, 1e-4)

	// 对账：关联包装账户 1 个差异（5000 vs 5080 -> -80），1 个缺失 IA。
	require.Equal(t, 2, resp.Reconciliation.LinkedCount)
	require.Equal(t, 0, resp.Reconciliation.MatchedCount)
	require.Equal(t, 1, resp.Reconciliation.DiffCount)
	require.Equal(t, 1, resp.Reconciliation.MissingCount)
	require.Len(t, resp.Reconciliation.Items, 2)
	var wrapperItem, missingItem *WealthReconciliationItem
	for i := range resp.Reconciliation.Items {
		item := &resp.Reconciliation.Items[i]
		if item.AssetAccountID == 3 {
			wrapperItem = item
		}
		if item.AssetAccountID == 4 {
			missingItem = item
		}
	}
	require.NotNil(t, wrapperItem)
	require.Equal(t, "diff", wrapperItem.Status)
	require.InDelta(t, -80, wrapperItem.Difference, 1e-4)
	require.Equal(t, "ia1", wrapperItem.IAAccountID)
	require.NotNil(t, missingItem)
	require.Equal(t, "missing", missingItem.Status)

	require.NotEmpty(t, resp.Warnings)
	require.Equal(t, dataquality.StatusPartial, resp.DataQuality)
	require.NotNil(t, resp.Metrics["total_net_worth"].Value)
	require.InDelta(t, 5480, *resp.Metrics["total_net_worth"].Value, 1e-4)
	require.Equal(t, "2026-12-17", resp.AsOf)
	require.Equal(t, "CNY", resp.Currency)
}

func TestBuildWealthOverviewNoDoubleCountMatched(t *testing.T) {
	resp := BuildWealthOverview(AggregationInput{
		AsOf: time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC),
		Accounts: []AssetAccountRow{
			{ID: 1, Name: "银行卡", AccountType: "bank_card", Currency: "CNY", LiquidityClass: "liquid", Balance: 1000, IncludeInAssets: true},
			{ID: 2, Name: "投资包装账户", AccountType: "investment", Currency: "CNY", LiquidityClass: "fixed", IAAccountID: "ia1", Balance: 2000, IncludeInAssets: true},
		},
		IAAccounts:             []IAAccountRow{{ID: "ia1", Name: "投资账户", Type: "broker", Currency: "CNY", Status: "active"}},
		IAPositions:            []IAPositionAgg{{AccountID: "ia1", Currency: "CNY", Value: 2000, Cost: 1500, Count: 1}},
		IAFx:                   map[string]float64{},
		IncludeStandaloneItems: true,
	})
	require.InDelta(t, 1000, resp.Assets.TotalAssets, 1e-4)
	require.InDelta(t, 2000, resp.Investments.TotalValueCNY, 1e-4)
	require.InDelta(t, 3000, resp.Totals.TotalAssets, 1e-4)
	require.InDelta(t, 3000, resp.Totals.NetWorth, 1e-4)
	require.Equal(t, 1, resp.Reconciliation.LinkedCount)
	require.Equal(t, 1, resp.Reconciliation.MatchedCount)
	require.Empty(t, resp.Warnings)
	require.Equal(t, dataquality.StatusGood, resp.DataQuality)
	require.Equal(t, "ok", resp.Reconciliation.Items[0].Status)
}

func TestSeedPermissionsWealth(t *testing.T) {
	rbac := auth.NewRBACService(auth.NewInMemoryRBACStore())
	other, err := rbac.CreatePermission("goals.read", "goals", "read")
	require.NoError(t, err)
	require.NoError(t, rbac.CreateRole("viewer"))
	require.NoError(t, rbac.SetRolePermissions("viewer", []uint{other.ID}))

	require.NoError(t, SeedPermissions(rbac))
	require.NoError(t, SeedPermissions(rbac))

	for _, role := range []string{"viewer", "editor"} {
		perms, err := rbac.GetRolePermissions(role)
		require.NoError(t, err)
		names := map[string]bool{}
		for _, p := range perms {
			names[p.Name] = true
		}
		require.True(t, names["wealth.read"], "role=%s", role)
	}
	viewerPerms, err := rbac.GetRolePermissions("viewer")
	require.NoError(t, err)
	found := false
	for _, p := range viewerPerms {
		if p.Name == "goals.read" {
			found = true
		}
	}
	require.True(t, found, "保留其他模块权限")
}
