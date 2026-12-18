package engine

// 默认假设集中入口：handler/service/engine 不得散落默认值。
const (
	DefaultLifeExpectancyAge  = 90
	DefaultSWR                = 0.03
	DefaultInflation          = 0.03
	DefaultCashBufferMonths   = 18
	DefaultMCPaths            = 10000
	DefaultMCSeed             = 20261217
	DefaultMCSuccessThreshold = 0.90
	DefaultBridgeDiscountRate = 0.02
	DefaultRebalanceThreshold = 0.05
)

var DefaultAssetClasses = []string{AssetCash, AssetFixedIncome, AssetEquity, AssetRealEstate, AssetOther}

// DefaultReturnAssumptions 资产类别名义年化收益（可按情景覆盖）。
func DefaultReturnAssumptions() map[string]float64 {
	return map[string]float64{
		AssetCash:        0.015,
		AssetFixedIncome: 0.03,
		AssetEquity:      0.06,
		AssetRealEstate:  0.03,
		AssetOther:       0.04,
	}
}

func DefaultMonteCarloExpected() map[string]float64 {
	return map[string]float64{
		AssetCash:        0.015,
		AssetFixedIncome: 0.03,
		AssetEquity:      0.06,
		AssetRealEstate:  0.03,
		AssetOther:       0.04,
	}
}

func DefaultMonteCarloVolatility() map[string]float64 {
	return map[string]float64{
		AssetCash:        0.01,
		AssetFixedIncome: 0.04,
		AssetEquity:      0.18,
		AssetRealEstate:  0.08,
		AssetOther:       0.10,
	}
}

// DefaultCorrelation 顺序对应 DefaultAssetClasses: cash, fixed_income, equity, real_estate, other。
func DefaultCorrelation() [][]float64 {
	return [][]float64{
		{1.00, 0.10, 0.00, 0.00, 0.05},
		{0.10, 1.00, 0.15, 0.10, 0.10},
		{0.00, 0.15, 1.00, 0.25, 0.30},
		{0.00, 0.10, 0.25, 1.00, 0.20},
		{0.05, 0.10, 0.30, 0.20, 1.00},
	}
}

func DefaultMonteCarloConfig() MonteCarloConfig {
	return MonteCarloConfig{
		Enabled:          true,
		Paths:            DefaultMCPaths,
		Seed:             DefaultMCSeed,
		SuccessThreshold: DefaultMCSuccessThreshold,
		AssetClasses:     append([]string(nil), DefaultAssetClasses...),
		ExpectedReturn:   DefaultMonteCarloExpected(),
		Volatility:       DefaultMonteCarloVolatility(),
		Correlation:      DefaultCorrelation(),
	}
}

// DefaultScenarios 生成内置四情景（可被 plan 自定义情景覆盖）。
func DefaultScenarios(baseInflation float64) []Scenario {
	if baseInflation == 0 {
		baseInflation = DefaultInflation
	}
	base := DefaultReturnAssumptions()
	conservative := map[string]float64{
		AssetCash: 0.005, AssetFixedIncome: 0.02, AssetEquity: 0.035, AssetRealEstate: 0.02, AssetOther: 0.025,
	}
	optimistic := map[string]float64{
		AssetCash: 0.02, AssetFixedIncome: 0.035, AssetEquity: 0.075, AssetRealEstate: 0.04, AssetOther: 0.05,
	}
	stress := map[string]float64{
		AssetCash: 0.01, AssetFixedIncome: 0.02, AssetEquity: 0.04, AssetRealEstate: 0.02, AssetOther: 0.02,
	}
	shockOffset := 0
	return []Scenario{
		{
			Code: ScenarioConservative, Name: "保守", ReturnAssumptions: conservative,
			InflationRate: floatPtr(baseInflation + 0.01), IncomeHaircut: 0.10, ExpenseMultiplier: 1.10,
			PartnerIncomeMode: "exclude", IsBuiltin: true,
		},
		{
			Code: ScenarioBase, Name: "基准", ReturnAssumptions: cloneReturns(base),
			InflationRate: floatPtr(baseInflation), IncomeHaircut: 0, ExpenseMultiplier: 1.0,
			PartnerIncomeMode: "exclude", IsBuiltin: true,
		},
		{
			Code: ScenarioOptimistic, Name: "乐观", ReturnAssumptions: optimistic,
			InflationRate: floatPtr(maxFloat(baseInflation-0.005, 0)), IncomeHaircut: 0, ExpenseMultiplier: 0.95,
			PartnerIncomeMode: "exclude", IsBuiltin: true,
		},
		{
			Code: ScenarioStress, Name: "压力（退休前后权益下跌40%/收入归零/支出+20%）",
			ReturnAssumptions: stress, InflationRate: floatPtr(baseInflation + 0.01),
			IncomeHaircut: 1.0, ExpenseMultiplier: 1.20, PartnerIncomeMode: "exclude",
			MarketShockPercent: -0.40, ShockAtRetirementMonth: &shockOffset, RecoveryYears: 0,
			Overrides: map[string]any{
				"shock_asset_classes":    []string{AssetEquity},
				"recovery_percent":       0.0,
				"income_recovery_months": 12,
			},
			IsBuiltin: true,
		},
	}
}

func cloneReturns(in map[string]float64) map[string]float64 {
	out := make(map[string]float64, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func floatPtr(v float64) *float64 { return &v }

func maxFloat(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
