package rebalance

import (
	"bytes"
	"encoding/csv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/pkg/dataquality"
	"github.com/Allinost/go-backend-core/internal/services/auth"
)

func TestValidateProfileDefaultsAndErrors(t *testing.T) {
	p := &Profile{Name: "  稳健配置  ", DriftThresholdPercent: 5}
	require.NoError(t, validateProfile(p))
	require.Equal(t, "稳健配置", p.Name)
	require.Equal(t, "CNY", p.Currency)
	require.Equal(t, ProfileStatusActive, p.Status)

	bad := *p
	bad.Currency = "USD"
	require.Error(t, validateProfile(&bad))

	bad = *p
	bad.DriftThresholdPercent = -1
	require.Error(t, validateProfile(&bad))

	bad = *p
	bad.Status = "unknown"
	require.Error(t, validateProfile(&bad))
}

func TestValidateTargetsSumAndDuplicates(t *testing.T) {
	items, err := validateTargets([]TargetItem{
		{AssetClass: " Equity ", TargetPercent: 60, TolerancePercent: 5},
		{AssetClass: "cash", TargetPercent: 20},
		{AssetClass: "fixed_income", TargetPercent: 20},
	})
	require.NoError(t, err)
	require.Len(t, items, 3)
	require.Equal(t, "equity", items[0].AssetClass)

	_, err = validateTargets([]TargetItem{{AssetClass: "equity", TargetPercent: 90}})
	require.Error(t, err)
	var re *RebalanceError
	require.ErrorAs(t, err, &re)
	require.Equal(t, ErrTargetSum, re.Code)

	_, err = validateTargets([]TargetItem{
		{AssetClass: "equity", TargetPercent: 50},
		{AssetClass: "equity", TargetPercent: 50},
	})
	require.Error(t, err)
	require.ErrorAs(t, err, &re)
	require.Equal(t, ErrDuplicateTarget, re.Code)

	_, err = validateTargets(nil)
	require.Error(t, err)
	require.ErrorAs(t, err, &re)
	require.Equal(t, ErrTargetSum, re.Code)
}

func TestComputeWorksheetAndCSV(t *testing.T) {
	profile := &Profile{ID: 1, Name: "稳健配置", Currency: "CNY", DriftThresholdPercent: 5}
	targets := []Target{
		{ProfileID: 1, AssetClass: "equity", TargetPercent: 50, TolerancePercent: 5},
		{ProfileID: 1, AssetClass: "fixed_income", TargetPercent: 30},
		{ProfileID: 1, AssetClass: "cash", TargetPercent: 20},
	}
	in := worksheetInput{
		Profile: profile, Targets: targets, AsOf: time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC),
		Accounts: []worksheetAssetAccount{
			{ID: 1, Name: "银行卡", AccountType: "bank_card", Currency: "CNY", LiquidityClass: "liquid", Balance: 1000, IncludeInAssets: true},
			{ID: 2, Name: "投资包装账户", AccountType: "investment", Currency: "CNY", LiquidityClass: "fixed", IAAccountID: "ia1", AssetClass: "equity", Balance: 5000, IncludeInAssets: true},
			{ID: 3, Name: "股票账户", AccountType: "other", Currency: "CNY", LiquidityClass: "long_term", AssetClass: "equity", Balance: 2000, IncludeInAssets: true},
			{ID: 4, Name: "美元账户", AccountType: "other", Currency: "USD", LiquidityClass: "long_term", AssetClass: "equity", Balance: 100, IncludeInAssets: true},
			{ID: 5, Name: "欧元账户", AccountType: "bank_card", Currency: "EUR", LiquidityClass: "liquid", Balance: 100, IncludeInAssets: true},
			{ID: 6, Name: "信用卡", AccountType: "credit_card", Currency: "CNY", LiquidityClass: "liability", Balance: 200, IncludeInAssets: true},
		},
		Items: []worksheetAssetItem{
			{Name: "储值卡", ItemType: "stored_value", Currency: "CNY", Balance: 500, IncludeInAssets: true},
			{Name: "续费项", ItemType: "renewal", Currency: "CNY", Balance: 999, IncludeInAssets: true},
		},
		AssetFx:    map[string]float64{"USD": 7},
		IAExists:   map[string]bool{"ia1": true},
		IAHoldings: []worksheetIAHolding{{AccountID: "ia1", Currency: "CNY", AssetClass: "equity", AssetType: "stock", Value: 5000}},
		IACash:     []worksheetIACash{{AccountID: "ia1", Currency: "CNY", Balance: 200}},
		IAFx:       map[string]float64{},
	}
	ws, err := ComputeWorksheet(in)
	require.NoError(t, err)
	// 现金：银行卡 1000 + 储值卡 500 + IA 现金 200 = 1700；权益：股票账户 2000 + 美元账户 700 + IA 持仓 5000 = 7700。
	require.InDelta(t, 9400, ws.TotalValueCNY, 1e-4)
	require.Len(t, ws.Rows, 3)
	require.Equal(t, "equity", ws.Rows[0].AssetClass)
	require.InDelta(t, 7700, ws.Rows[0].CurrentValueCNY, 1e-4)
	require.InDelta(t, 81.9149, ws.Rows[0].CurrentPercent, 0.01)
	require.True(t, ws.Rows[0].Breach)
	require.Equal(t, "sell", ws.Rows[0].Action)
	require.InDelta(t, -3000, ws.Rows[0].DifferenceValueCNY, 1e-4)
	require.InDelta(t, 3000, ws.Rows[0].TradeAmountCNY, 1e-4)

	require.Equal(t, "fixed_income", ws.Rows[1].AssetClass)
	require.True(t, ws.Rows[1].Breach)
	require.Equal(t, "buy", ws.Rows[1].Action)
	require.InDelta(t, 2820, ws.Rows[1].TradeAmountCNY, 1e-4)

	require.Equal(t, "cash", ws.Rows[2].AssetClass)
	require.InDelta(t, 1700, ws.Rows[2].CurrentValueCNY, 1e-4)
	require.False(t, ws.Rows[2].Breach, "现金偏离 1.91%% 在 5%% 容忍阈值内")
	require.Equal(t, "hold", ws.Rows[2].Action)
	require.InDelta(t, 0, ws.Rows[2].TradeAmountCNY, 1e-9)

	require.NotEmpty(t, ws.Warnings)
	require.Equal(t, dataquality.StatusPartial, ws.DataQuality)
	require.NotNil(t, ws.Metrics["breach_count"].Value)
	require.InDelta(t, 2, *ws.Metrics["breach_count"].Value, 1e-9)
	require.InDelta(t, 5820, *ws.Metrics["trade_total"].Value, 1e-4)

	csvData, err := BuildWorksheetCSV(ws)
	require.NoError(t, err)
	reader := csv.NewReader(bytes.NewReader(csvData))
	records, err := reader.ReadAll()
	require.NoError(t, err)
	require.Len(t, records, 4)
	require.Equal(t, []string{
		"asset_class", "current_value_cny", "current_percent", "target_percent",
		"deviation_percent", "tolerance_percent", "breach", "difference_value_cny",
		"action", "trade_amount_cny",
	}, records[0])
	require.Equal(t, "equity", records[1][0])
	require.Equal(t, "7700.0000", records[1][1])
	require.Equal(t, "true", records[1][6])
	require.Equal(t, "sell", records[1][8])
	require.Equal(t, "3000.0000", records[1][9])
}

func TestComputeWorksheetWithinToleranceNoWarnings(t *testing.T) {
	profile := &Profile{ID: 2, Name: "平衡配置", Currency: "CNY", DriftThresholdPercent: 5}
	targets := []Target{
		{ProfileID: 2, AssetClass: "equity", TargetPercent: 60},
		{ProfileID: 2, AssetClass: "cash", TargetPercent: 40},
	}
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	ws, err := ComputeWorksheet(worksheetInput{
		Profile: profile, Targets: targets, AsOf: today,
		Accounts: []worksheetAssetAccount{
			{ID: 1, Name: "股票账户", AccountType: "other", Currency: "CNY", LiquidityClass: "long_term", AssetClass: "equity", Balance: 6000, IncludeInAssets: true},
			{ID: 2, Name: "现金账户", AccountType: "cash", Currency: "CNY", LiquidityClass: "liquid", Balance: 4000, IncludeInAssets: true},
		},
		AssetFx: map[string]float64{}, IAExists: map[string]bool{}, IAFx: map[string]float64{},
	})
	require.NoError(t, err)
	require.InDelta(t, 10000, ws.TotalValueCNY, 1e-4)
	require.Empty(t, ws.Warnings)
	require.Equal(t, dataquality.StatusGood, ws.DataQuality)
	for _, row := range ws.Rows {
		require.False(t, row.Breach)
		require.Equal(t, "hold", row.Action)
		require.InDelta(t, 0, row.TradeAmountCNY, 1e-9)
	}
}

func TestComputeWorksheetAsOfIsValuationLabelDate(t *testing.T) {
	profile := &Profile{ID: 3, Name: "标签日配置", Currency: "CNY", DriftThresholdPercent: 5}
	targets := []Target{
		{ProfileID: 3, AssetClass: "equity", TargetPercent: 60},
		{ProfileID: 3, AssetClass: "cash", TargetPercent: 40},
	}
	accounts := []worksheetAssetAccount{
		{ID: 1, Name: "股票账户", AccountType: "other", Currency: "CNY", LiquidityClass: "long_term", AssetClass: "equity", Balance: 6000, IncludeInAssets: true},
		{ID: 2, Name: "现金账户", AccountType: "cash", Currency: "CNY", LiquidityClass: "liquid", Balance: 4000, IncludeInAssets: true},
	}
	past := time.Now().AddDate(0, 0, -7)
	ws, err := ComputeWorksheet(worksheetInput{
		Profile: profile, Targets: targets, AsOf: past,
		Accounts: accounts,
		AssetFx:  map[string]float64{}, IAExists: map[string]bool{}, IAFx: map[string]float64{},
	})
	require.NoError(t, err)
	require.Equal(t, past.Format("2006-01-02"), ws.AsOf)
	// 过去日期不会回放历史行情，仍按当前余额计算，并返回估值标签日警告。
	require.InDelta(t, 10000, ws.TotalValueCNY, 1e-4)
	require.Len(t, ws.Warnings, 1)
	require.Contains(t, ws.Warnings[0], "仅为估值标签日")
	require.Equal(t, dataquality.StatusPartial, ws.DataQuality)

	today := time.Now()
	wsToday, err := ComputeWorksheet(worksheetInput{
		Profile: profile, Targets: targets,
		AsOf:     time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.Local),
		Accounts: accounts,
		AssetFx:  map[string]float64{}, IAExists: map[string]bool{}, IAFx: map[string]float64{},
	})
	require.NoError(t, err)
	require.Empty(t, wsToday.Warnings)
	require.Equal(t, dataquality.StatusGood, wsToday.DataQuality)
}

func TestSeedPermissionsRebalance(t *testing.T) {
	rbac := auth.NewRBACService(auth.NewInMemoryRBACStore())
	other, err := rbac.CreatePermission("wealth.read", "wealth", "read")
	require.NoError(t, err)
	require.NoError(t, rbac.CreateRole("viewer"))
	require.NoError(t, rbac.SetRolePermissions("viewer", []uint{other.ID}))

	require.NoError(t, SeedPermissions(rbac))
	require.NoError(t, SeedPermissions(rbac))

	viewerPerms, err := rbac.GetRolePermissions("viewer")
	require.NoError(t, err)
	names := map[string]bool{}
	for _, p := range viewerPerms {
		names[p.Name] = true
	}
	require.True(t, names["wealth.read"], "保留其他模块权限")
	require.True(t, names["rebalance.read"])
	require.False(t, names["rebalance.create"])

	editorPerms, err := rbac.GetRolePermissions("editor")
	require.NoError(t, err)
	editorNames := map[string]bool{}
	for _, p := range editorPerms {
		editorNames[p.Name] = true
	}
	require.True(t, editorNames["rebalance.read"])
	require.True(t, editorNames["rebalance.create"])
	require.True(t, editorNames["rebalance.update"])
	require.True(t, editorNames["rebalance.delete"])
}
