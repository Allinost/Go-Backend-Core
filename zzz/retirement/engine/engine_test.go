package engine

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func baseInput() SimulationInput {
	return SimulationInput{
		BaseDate:                  "2026-01-01",
		BirthDate:                 "1986-01",
		LifeExpectancyAge:         41,
		BaseCurrency:              "CNY",
		TargetMode:                TargetModeFullFI,
		PlannedTransitionDate:     "2026-01",
		PlannedFullRetirementDate: "2026-01",
		SafeWithdrawalRate:        0.03,
		CashBufferMonths:          18,
		BaseInflationRate:         0.0,
		HousingMode:               "rent",
		ChildPlan:                 "none",
		WithdrawalStrategy:        WithdrawalFixedReal,
		RebalanceStrategy:         RebalanceNone,
		Stages: []Stage{{
			StageType: StageFullRetire, Name: "已退休", StartDate: "2026-01",
			MonthlyLivingExpense: MustMoney("1000"), WorkRequired: false,
		}},
		AssetBuckets: []AssetBucket{{AssetClass: AssetCash, Amount: MustMoney("12000"), Liquid: true, TargetWeight: 1}},
		Scenarios: []Scenario{{
			Code: ScenarioBase, Name: "基准", ReturnAssumptions: map[string]float64{
				AssetCash: 0, AssetFixedIncome: 0, AssetEquity: 0, AssetRealEstate: 0, AssetOther: 0,
			},
			InflationRate: floatPtr(0), ExpenseMultiplier: 1,
		}},
		MonteCarlo: MonteCarloConfig{Enabled: false, Paths: 10, Seed: 1, SuccessThreshold: 0.9, AssetClasses: DefaultAssetClasses,
			ExpectedReturn: DefaultMonteCarloExpected(), Volatility: DefaultMonteCarloVolatility(), Correlation: DefaultCorrelation()},
	}
}

func TestZeroReturnZeroInflationAndDepletionMonth(t *testing.T) {
	in := baseInput()
	opts := Options{IncludeCurve: true, IncludeMC: false, SkipSensitivity: true}
	res, err := SimulatePlan(context.Background(), in, opts)
	require.NoError(t, err)
	require.Len(t, res.MonthlyCurve, 13)
	require.Equal(t, MustMoney("0"), res.MonthlyCurve[11].LiquidAssets)
	require.False(t, res.MonthlyCurve[11].Depleted)
	require.True(t, res.MonthlyCurve[12].Depleted)
	require.Equal(t, "2027-01", res.Summary.DepletionMonth)
	require.True(t, res.Summary.Depleted)
}

func TestSwrTargetExactThreePercentAndLockedSeparate(t *testing.T) {
	in := baseInput()
	in.Stages[0].MonthlyLivingExpense = MustMoney("5000")
	in.AssetBuckets = []AssetBucket{
		{AssetClass: AssetCash, Amount: MustMoney("100000"), Liquid: true, TargetWeight: 0.2},
		{AssetClass: AssetRealEstate, Amount: MustMoney("5000000"), Liquid: false, TargetWeight: 0.8},
	}
	in.Scenarios[0].ReturnAssumptions[AssetCash] = 0
	res, err := SimulatePlan(context.Background(), in, Options{IncludeCurve: true, IncludeMC: false, SkipSensitivity: true})
	require.NoError(t, err)
	require.Equal(t, MustMoney("2000000"), res.Summary.FIMetrics.SwrTarget)
	require.Equal(t, MustMoney("100000"), res.Summary.LiquidAssetsAtBase)
	require.Equal(t, MustMoney("5000000"), res.Summary.LockedAssetsAtBase)
	// 基准月 2026-01 已发生当月 5000 支出，因此目标月月末流动本金 95000；锁定房产不混入
	require.Equal(t, MustMoney("95000"), res.Summary.FIMetrics.LiquidAssetsAtTargetDate)
	require.True(t, res.Summary.FIMetrics.Gap < 0)
}

func TestBenefitStartsAtAvailableMonthAndSideIncomeZeroForFullFI(t *testing.T) {
	in := baseInput()
	in.Stages = []Stage{{
		StageType: StageCurrentJob, Name: "工作", StartDate: "2026-01",
		MonthlyLivingExpense: MustMoney("1000"), MonthlySideIncome: MustMoney("500"), WorkRequired: true,
	}}
	in.Benefits = []Benefit{{
		BenefitType: BenefitStatePension, Name: "养老金", AvailableDate: "2026-06",
		PayoutMode: PayoutMonthly, PayoutAmount: MustMoney("3000"), VestingPercent: 1, DataQuality: "manual",
	}}
	in.AssetBuckets = []AssetBucket{{AssetClass: AssetCash, Amount: MustMoney("50000"), Liquid: true, TargetWeight: 1}}
	res, err := SimulatePlan(context.Background(), in, Options{IncludeCurve: true, IncludeMC: false, SkipSensitivity: true})
	require.NoError(t, err)
	require.Equal(t, MustMoney("0"), res.MonthlyCurve[0].BenefitPayout)
	require.Equal(t, MustMoney("0"), res.MonthlyCurve[4].BenefitPayout)
	require.Equal(t, MustMoney("3000"), res.MonthlyCurve[5].BenefitPayout)
	// full_fi 模式下副业收入归零
	require.Equal(t, MustMoney("0"), res.MonthlyCurve[0].Income.Sub(res.MonthlyCurve[0].BenefitPayout))
	// semi 模式下保留副业收入
	in.TargetMode = TargetModeSemi
	res2, err := SimulatePlan(context.Background(), in, Options{IncludeCurve: true, IncludeMC: false, SkipSensitivity: true})
	require.NoError(t, err)
	require.Equal(t, MustMoney("500"), res2.MonthlyCurve[0].Income.Sub(res2.MonthlyCurve[0].BenefitPayout))
}

func TestMedicalAndLongTermCareZeroGrowthStaysFixed(t *testing.T) {
	in := baseInput()
	in.BaseInflationRate = 0.03
	in.Scenarios[0].InflationRate = floatPtr(0.03)
	in.Stages[0].MonthlyLivingExpense = 0
	in.AssetBuckets[0].Amount = MustMoney("1000000")
	in.Events = []CashflowEvent{
		{EventType: "medical", Name: "医疗", Direction: DirectionExpense, Frequency: FreqMonthly,
			StartDate: "2026-01", Amount: MustMoney("1000"), GrowthRate: 0, Essential: true, FundingSource: FundingCashflow},
		{EventType: "long_term_care", Name: "长期照护", Direction: DirectionExpense, Frequency: FreqMonthly,
			StartDate: "2026-01", Amount: MustMoney("500"), GrowthRate: 0, Essential: true, FundingSource: FundingCashflow},
	}
	res, err := SimulatePlan(context.Background(), in, Options{IncludeCurve: true, IncludeMC: false, SkipSensitivity: true})
	require.NoError(t, err)
	require.Equal(t, MustMoney("1500"), res.MonthlyCurve[0].Expense)
	require.Equal(t, MustMoney("1500"), res.MonthlyCurve[12].Expense)

	// 其他事件 growth_rate=0 仍保持历史默认：随基准通胀增长
	other := baseInput()
	other.BaseInflationRate = 0.03
	other.Scenarios[0].InflationRate = floatPtr(0.03)
	other.Stages[0].MonthlyLivingExpense = 0
	other.AssetBuckets[0].Amount = MustMoney("1000000")
	other.Events = []CashflowEvent{{
		EventType: "other", Name: "其他支出", Direction: DirectionExpense, Frequency: FreqMonthly,
		StartDate: "2026-01", Amount: MustMoney("1000"), GrowthRate: 0, Essential: true, FundingSource: FundingCashflow,
	}}
	otherRes, err := SimulatePlan(context.Background(), other, Options{IncludeCurve: true, IncludeMC: false, SkipSensitivity: true})
	require.NoError(t, err)
	require.InDelta(t, 1030.0, otherRes.MonthlyCurve[12].Expense.Float64(), 1.0)
}

func TestOneOffEventOnlyOnce(t *testing.T) {
	in := baseInput()
	in.Events = []CashflowEvent{{
		EventType: "wedding", Name: "婚礼", Direction: DirectionExpense, Frequency: FreqOnce,
		StartDate: "2026-03", Amount: MustMoney("5000"), Essential: true, FundingSource: FundingCashflow,
	}}
	res, err := SimulatePlan(context.Background(), in, Options{IncludeCurve: true, IncludeMC: false, SkipSensitivity: true})
	require.NoError(t, err)
	require.Equal(t, MustMoney("1000"), res.MonthlyCurve[0].Expense)
	require.Equal(t, MustMoney("6000"), res.MonthlyCurve[2].Expense)
	require.Equal(t, MustMoney("1000"), res.MonthlyCurve[3].Expense)
}

func TestStressShockAppliesToWholeEquityBucket(t *testing.T) {
	in := baseInput()
	in.Stages[0].MonthlyLivingExpense = 0
	in.AssetBuckets = []AssetBucket{{AssetClass: AssetEquity, Amount: MustMoney("1000000"), Liquid: true, TargetWeight: 1}}
	stress := Scenario{
		Code: ScenarioStress, Name: "压力", ReturnAssumptions: map[string]float64{AssetEquity: 0},
		InflationRate: floatPtr(0), ExpenseMultiplier: 1, IncomeHaircut: 1,
		MarketShockPercent: -0.4, ShockAtRetirementMonth: intPtr(0),
	}
	in.Scenarios = []Scenario{stress}
	res, err := SimulatePlan(context.Background(), in, Options{IncludeCurve: true, IncludeMC: false, SkipSensitivity: true})
	require.NoError(t, err)
	var stressRes *ScenarioResult
	for i := range res.ScenarioComparison {
		if res.ScenarioComparison[i].ScenarioCode == ScenarioStress {
			stressRes = &res.ScenarioComparison[i]
		}
	}
	require.NotNil(t, stressRes)
	// 100 万权益整体下跌 40% => 约 60 万（不再只作用于某个学习仓）
	require.LessOrEqual(t, stressRes.MonthlyCurve[0].LiquidAssets, MustMoney("600001"))
	require.GreaterOrEqual(t, stressRes.MonthlyCurve[0].LiquidAssets, MustMoney("599999"))
	require.True(t, stressRes.MonthlyCurve[0].ShockApplied)
	// 压力情景风险门禁失败
	require.False(t, res.Summary.RiskGate.Passed)
}

func TestRealValueDeflation(t *testing.T) {
	in := baseInput()
	in.BaseInflationRate = 0.03
	in.Scenarios[0].InflationRate = floatPtr(0.03)
	in.Scenarios[0].ReturnAssumptions[AssetCash] = 0
	in.Stages[0].MonthlyLivingExpense = 0
	in.AssetBuckets = []AssetBucket{{AssetClass: AssetCash, Amount: MustMoney("100000"), Liquid: true, TargetWeight: 1}}
	res, err := SimulatePlan(context.Background(), in, Options{IncludeCurve: true, IncludeMC: false, SkipSensitivity: true})
	require.NoError(t, err)
	month12 := res.MonthlyCurve[12]
	require.Equal(t, MustMoney("100000"), month12.LiquidAssets)
	// 一年后 100000 名义按 3% 通胀折现约 97090
	require.InDelta(t, 97090.0, month12.LiquidAssetsReal.Float64(), 80)
}

func TestValidationStageOverlapAndInvalidPercent(t *testing.T) {
	in := baseInput()
	in.Stages = append(in.Stages, Stage{StageType: StageSemiRetirement, Name: "重叠", StartDate: "2026-06", MonthlyLivingExpense: MustMoney("1000")})
	_, err := SimulatePlan(context.Background(), in, Options{IncludeMC: false, SkipSensitivity: true})
	require.Error(t, err)
	var ee *Error
	require.ErrorAs(t, err, &ee)
	require.Equal(t, CodeStageOverlap, ee.Code)

	bad := baseInput()
	bad.SafeWithdrawalRate = 0.5
	_, err = SimulatePlan(context.Background(), bad, Options{IncludeMC: false})
	require.Error(t, err)
}

func TestInputHashDeterministicAndChanges(t *testing.T) {
	in := baseInput()
	h1 := InputHash(in)
	h2 := InputHash(in)
	require.Equal(t, h1, h2)
	in.SafeWithdrawalRate = 0.035
	require.NotEqual(t, h1, InputHash(in))
}

func TestInputHashExcludesVolatileFieldsAndNormalizes(t *testing.T) {
	in := baseInput()
	h := InputHash(in)

	// 数据源/缺口/AsOf、MC 选项、派生标记不属于稳定业务输入
	volatile := baseInput()
	volatile.DataSources = []DataSourceStatus{{
		Source: "wealth", AsOf: "2026-12-21", DataQuality: DataQualityGood,
		Warnings: []string{"today warning"}, Details: map[string]string{"method": "fake"},
	}, {
		Source: "ia", AsOf: "2026-12-22", DataQuality: DataQualityPartial, ItemCount: 3,
	}}
	volatile.DataGaps = []DataGap{{Code: "missing_fx", Severity: SeverityCritical, Message: "missing"}}
	volatile.SimplifiedReturnModel = true
	volatile.MonteCarlo = DefaultMonteCarloConfig()
	volatile.MonteCarlo.Paths = 42
	volatile.MonteCarlo.Seed = 7
	require.Equal(t, h, InputHash(volatile))

	// 等价日期/子资源写法在归一化后哈希一致
	normalized := baseInput()
	normalized.BaseDate = "2026-01"
	normalized.Stages[0].StartDate = "2026-01-01"
	normalized.Events = []CashflowEvent{{
		EventType: "medical", Name: "医疗", Direction: "Expense", Frequency: "Monthly",
		StartDate: "2026-02-01", Amount: MustMoney("100"), FundingSource: "",
	}}
	normalized2 := baseInput()
	normalized2.Events = []CashflowEvent{{
		EventType: "medical", Name: "医疗", Direction: "expense", Frequency: "monthly",
		StartDate: "2026-02", Amount: MustMoney("100"), FundingSource: FundingCashflow,
	}}
	require.Equal(t, InputHash(normalized), InputHash(normalized2))

	// 业务输入变化仍应改变 hash
	changed := baseInput()
	changed.Stages[0].MonthlyLivingExpense = MustMoney("1001")
	require.NotEqual(t, h, InputHash(changed))
	inflation := baseInput()
	inflation.BaseInflationRate = 0.04
	require.NotEqual(t, h, InputHash(inflation))
}

func TestMonteCarloDeterministicAndCorrelationError(t *testing.T) {
	in := baseInput()
	in.LifeExpectancyAge = 40 // age 40 -> 1 month? birth 1986-01, base 2026-01 = 40 years => horizon 1? adjust
	in.BirthDate = "1986-02"
	in.LifeExpectancyAge = 41
	in.Stages[0].MonthlyLivingExpense = 0
	in.MonteCarlo = MonteCarloConfig{
		Enabled: true, Paths: 32, Seed: 42, SuccessThreshold: 0.9,
		AssetClasses:   []string{AssetCash, AssetEquity},
		ExpectedReturn: map[string]float64{AssetCash: 0.01, AssetEquity: 0.05},
		Volatility:     map[string]float64{AssetCash: 0.01, AssetEquity: 0.18},
		Correlation:    [][]float64{{1, 0.2}, {0.2, 1}},
	}
	baseSc := in.Scenarios[0]
	baseRes, err := SimulatePlan(context.Background(), in, Options{IncludeMC: false, SkipSensitivity: true})
	require.NoError(t, err)
	mc1, err := RunMonteCarlo(context.Background(), in, baseSc, &baseRes.ScenarioComparison[0], in.MonteCarlo)
	require.NoError(t, err)
	mc2, err := RunMonteCarlo(context.Background(), in, baseSc, &baseRes.ScenarioComparison[0], in.MonteCarlo)
	require.NoError(t, err)
	require.Equal(t, mc1.SuccessRate, mc2.SuccessRate)
	require.Equal(t, mc1.RetirementAssetsP50, mc2.RetirementAssetsP50)
	require.Equal(t, "valid", mc1.CorrelationStatus)

	in.MonteCarlo.Correlation = [][]float64{{1, 0.9}, {0.9, 1.1}}
	_, err = RunMonteCarlo(context.Background(), in, baseSc, &baseRes.ScenarioComparison[0], in.MonteCarlo)
	require.Error(t, err)

	in.MonteCarlo.Correlation = [][]float64{{1, 2}, {2, 1}}
	_, err = RunMonteCarlo(context.Background(), in, baseSc, &baseRes.ScenarioComparison[0], in.MonteCarlo)
	require.Error(t, err)
}

func TestMonteCarloContextCancel(t *testing.T) {
	in := baseInput()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	baseRes, err := SimulatePlan(context.Background(), in, Options{IncludeMC: false, SkipSensitivity: true})
	require.NoError(t, err)
	_, err = RunMonteCarlo(ctx, in, in.Scenarios[0], &baseRes.ScenarioComparison[0], MonteCarloConfig{
		Enabled: true, Paths: 10, Seed: 1, Correlation: DefaultCorrelation(), AssetClasses: DefaultAssetClasses,
		ExpectedReturn: DefaultMonteCarloExpected(), Volatility: DefaultMonteCarloVolatility(),
	})
	require.Error(t, err)
}

func TestSimulatePlanPerformanceSmoke(t *testing.T) {
	if testing.Short() {
		t.Skip("short")
	}
	in := baseInput()
	in.MonteCarlo = DefaultMonteCarloConfig()
	in.MonteCarlo.Paths = 100
	start := time.Now()
	res, err := SimulatePlan(context.Background(), in, Options{IncludeCurve: true, IncludeMC: true, SkipSensitivity: false})
	require.NoError(t, err)
	require.NotNil(t, res.MonteCarlo)
	t.Logf("simulate 100 paths elapsed=%v", time.Since(start))
}

func TestMoneyMulDivExactDivisionAndRounding(t *testing.T) {
	require.Equal(t, MustMoney("7200"), MustMoney("600").MulDiv(12, 1))
	require.Equal(t, MustMoney("-7200"), MustMoney("-600").MulDiv(12, 1))
	require.Equal(t, MustMoney("1.0001"), MustMoney("1").MulDiv(10001, 10000))
	require.Equal(t, MustMoney("1.0000"), MustMoney("1").MulDiv(10000, 10000))
	require.Equal(t, MustMoney("0.3333"), MustMoney("1").MulDiv(1, 3))
	require.Equal(t, MustMoney("0.0001"), MustMoney("0.0001").MulDiv(1, 2))
	require.Equal(t, MustMoney("0.0000"), MustMoney("0.0001").MulDiv(1, 3))
	require.Equal(t, MustMoney("97087.3786"), MustMoney("100000").RealValue(1030000000))
}

func intPtr(v int) *int { return &v }
