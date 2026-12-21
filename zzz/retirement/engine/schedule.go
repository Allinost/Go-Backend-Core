package engine

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

func parseMonth(value string) (int, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, newErr(CodeInvalidDate, "日期不能为空", "应为 YYYY-MM 或 YYYY-MM-DD")
	}
	layouts := []string{"2006-01", "2006-01-02", "2006-01-02T15:04:05Z07:00"}
	var t time.Time
	var err error
	for _, layout := range layouts {
		t, err = time.ParseInLocation(layout, value, time.UTC)
		if err == nil {
			return t.Year()*12 + int(t.Month()) - 1, nil
		}
	}
	return 0, newErr(CodeInvalidDate, "日期格式错误", value+" 应为 YYYY-MM 或 YYYY-MM-DD")
}

func parseOptionalMonth(value string) (int, bool, error) {
	if strings.TrimSpace(value) == "" {
		return 0, false, nil
	}
	m, err := parseMonth(value)
	return m, true, err
}

func formatYearMonth(idx int) string {
	y := idx / 12
	m := idx%12 + 1
	return fmt.Sprintf("%04d-%02d", y, m)
}

func monthDate(idx int) string {
	return formatYearMonth(idx) + "-01"
}

func monthDiff(fromIdx, toIdx int) int { return toIdx - fromIdx }

func parseDateString(value string) (time.Time, error) {
	idx, err := parseMonth(value)
	if err != nil {
		return time.Time{}, err
	}
	y := idx / 12
	m := idx%12 + 1
	return time.Date(y, time.Month(m), 1, 0, 0, 0, 0, time.UTC), nil
}

type monthFlow struct {
	employmentIncome    Money
	sideIncome          Money
	otherIncome         Money
	benefitPayout       Money
	recurringEssential  Money
	essentialExpense    Money
	optionalExpense     Money
	benefitContribution Money
}

type schedule struct {
	baseYM         int
	birthYM        int
	retireYM       int
	months         int
	baseYMIdx      int
	retIdx         int
	transitionIdx  int
	flows          []monthFlow
	release        []Money // lump-sum benefit released to liquid cash in that month
	lockedBenefit  []Money // locked benefit balance at end of month
	scenario       Scenario
	inflation      float64
	warnings       []string
	scenarioReturn map[string]float64
	shockIdx       int
	shockClasses   map[string]bool
	recoveryFactor int64
	recoveryMonths int
	benefitPlans   []benefitPlan
}

type benefitPlan struct {
	def            Benefit
	availIdx       int // -1 不可领取
	initialBalance Money
	payoutMode     string
	payoutGross    Money // 每月净额计算前的毛额（monthly 等价；annual 按周年支付）
	releaseAmount  Money
	taxRate        float64
	indexation     int64
	lockedBalance  []Money
}

type Options struct {
	IncludeCurve    bool
	IncludeMC       bool
	MCConfig        *MonteCarloConfig
	SkipMC          bool
	SkipSensitivity bool
}

func normalizeInput(in SimulationInput) (SimulationInput, error) {
	if strings.TrimSpace(in.BaseDate) == "" {
		return in, newErr(CodeInvalidDate, "base_date 不能为空", "请提供方案基准日 YYYY-MM-DD")
	}
	baseYM, err := parseMonth(in.BaseDate)
	if err != nil {
		return in, err
	}
	if strings.TrimSpace(in.BirthDate) == "" {
		return in, newErr(CodeInvalidDate, "birth_date 不能为空", "请提供出生年月 YYYY-MM")
	}
	birthYM, err := parseMonth(in.BirthDate)
	if err != nil {
		return in, err
	}
	if baseYM <= birthYM {
		return in, newErr(CodeInvalidDate, "birth_date 必须早于 base_date", "")
	}
	if in.LifeExpectancyAge == 0 {
		in.LifeExpectancyAge = DefaultLifeExpectancyAge
	}
	if in.LifeExpectancyAge < 40 || in.LifeExpectancyAge > 120 {
		return in, newErr(CodeInvalidRate, "life_expectancy_age 应在 40–120 之间", fmt.Sprintf("%d", in.LifeExpectancyAge))
	}
	if (birthYM+in.LifeExpectancyAge*12)/12 <= baseYM/12 {
		return in, newErr(CodeInvalidDate, "预期寿命必须晚于基准日", "")
	}
	if strings.TrimSpace(in.BaseCurrency) == "" {
		in.BaseCurrency = "CNY"
	}
	in.BaseCurrency = strings.ToUpper(strings.TrimSpace(in.BaseCurrency))
	if in.BaseCurrency != "CNY" {
		return in, newErr(CodeInvalidRate, "base_currency 当前仅支持 CNY（来源原币需先按汇率快照换算）", in.BaseCurrency)
	}
	in.TargetMode = strings.ToLower(strings.TrimSpace(in.TargetMode))
	if in.TargetMode == "" {
		in.TargetMode = TargetModeFullFI
	}
	switch in.TargetMode {
	case TargetModeCareer, TargetModeSemi, TargetModeFullFI:
	default:
		return in, newErr(CodeInvalidRate, "target_mode 非法", in.TargetMode)
	}
	if in.SafeWithdrawalRate == 0 {
		in.SafeWithdrawalRate = DefaultSWR
	}
	if in.SafeWithdrawalRate < 0.001 || in.SafeWithdrawalRate > 0.20 {
		return in, newErr(CodeInvalidRate, "safe_withdrawal_rate 应在 0.001–0.20 之间（小数）", fmt.Sprintf("%v", in.SafeWithdrawalRate))
	}
	if in.CashBufferMonths < 0 {
		return in, newErr(CodeInvalidRate, "cash_buffer_months 不能为负", fmt.Sprintf("%d", in.CashBufferMonths))
	}
	if in.CashBufferMonths == 0 {
		in.CashBufferMonths = DefaultCashBufferMonths
	}
	if in.CashBufferMonths > 120 {
		return in, newErr(CodeInvalidRate, "cash_buffer_months 不能超过 120", fmt.Sprintf("%d", in.CashBufferMonths))
	}
	if in.BaseInflationRate == 0 {
		in.BaseInflationRate = DefaultInflation
	}
	if in.BaseInflationRate < -0.05 || in.BaseInflationRate > 0.20 {
		return in, newErr(CodeInvalidRate, "base_inflation_rate 应在 -0.05–0.20 之间（小数）", fmt.Sprintf("%v", in.BaseInflationRate))
	}
	if in.HousingMode == "" {
		in.HousingMode = "rent"
	}
	if in.ChildPlan == "" {
		in.ChildPlan = "none"
	}
	if in.MCSuccessThreshold == 0 {
		in.MCSuccessThreshold = DefaultMCSuccessThreshold
	}
	if in.MCSuccessThreshold < 0.5 || in.MCSuccessThreshold > 1 {
		return in, newErr(CodeInvalidRate, "mc_success_threshold 应在 0.5–1 之间", fmt.Sprintf("%v", in.MCSuccessThreshold))
	}
	if in.WithdrawalStrategy == "" {
		in.WithdrawalStrategy = WithdrawalFixedReal
	}
	switch in.WithdrawalStrategy {
	case WithdrawalFixedReal, WithdrawalGuardrail:
	default:
		return in, newErr(CodeInvalidRate, "withdrawal_strategy 非法", in.WithdrawalStrategy)
	}
	if in.RebalanceStrategy == "" {
		in.RebalanceStrategy = RebalanceAnnual
	}
	switch in.RebalanceStrategy {
	case RebalanceNone, RebalanceAnnual, RebalanceThreshold:
	default:
		return in, newErr(CodeInvalidRate, "rebalance_strategy 非法", in.RebalanceStrategy)
	}
	if in.RebalanceThreshold == 0 {
		in.RebalanceThreshold = DefaultRebalanceThreshold
	}
	if in.RebalanceThreshold < 0.005 || in.RebalanceThreshold > 0.5 {
		return in, newErr(CodeInvalidRate, "rebalance_threshold 应在 0.005–0.5 之间", fmt.Sprintf("%v", in.RebalanceThreshold))
	}
	if strings.TrimSpace(in.PlannedTransitionDate) != "" {
		if _, err := parseMonth(in.PlannedTransitionDate); err != nil {
			return in, err
		}
	}
	if strings.TrimSpace(in.PlannedFullRetirementDate) != "" {
		if _, err := parseMonth(in.PlannedFullRetirementDate); err != nil {
			return in, err
		}
	}

	// stages
	if len(in.Stages) == 0 {
		return in, newErr(CodeInvalidInput, "stages 不能为空", "至少需要一个收入/支出阶段")
	}
	sort.SliceStable(in.Stages, func(i, j int) bool {
		if in.Stages[i].StartDate == in.Stages[j].StartDate {
			return in.Stages[i].SortOrder < in.Stages[j].SortOrder
		}
		return in.Stages[i].StartDate < in.Stages[j].StartDate
	})
	type span struct {
		start, end int
		name       string
	}
	spans := make([]span, 0, len(in.Stages))
	for i := range in.Stages {
		st := &in.Stages[i]
		st.StageType = strings.ToLower(strings.TrimSpace(st.StageType))
		if st.StageType == "" {
			st.StageType = StageCurrentJob
		}
		st.Name = strings.TrimSpace(st.Name)
		if st.Name == "" {
			st.Name = "阶段 " + fmt.Sprintf("%d", i+1)
		}
		start, err := parseMonth(st.StartDate)
		if err != nil {
			return in, err
		}
		end, hasEnd, err := parseOptionalMonth(st.EndDate)
		if err != nil {
			return in, err
		}
		if hasEnd && end < start {
			return in, newErr(CodeInvalidDate, "阶段结束日期早于开始日期", st.Name)
		}
		if !hasEnd {
			end = birthYM + in.LifeExpectancyAge*12
		}
		for _, sp := range spans {
			if start <= sp.end && end >= sp.start {
				return in, newErr(CodeStageOverlap, "阶段日期重叠", fmt.Sprintf("%s 与 %s 重叠", st.Name, sp.name))
			}
		}
		spans = append(spans, span{start: start, end: end, name: st.Name})
		st.StartDate = formatYearMonth(start)
		if hasEnd {
			st.EndDate = formatYearMonth(end)
		}
		for _, v := range []Money{st.MonthlyEmploymentIncome, st.MonthlySideIncome, st.MonthlyLivingExpense, st.MonthlySocialInsurance, st.MonthlyOtherExpense} {
			if v < 0 {
				return in, newErr(CodeInvalidAmount, "阶段收入/支出不能为负数", st.Name)
			}
		}
		if !validRate(st.IncomeGrowthRate, -0.5, 0.5) {
			return in, newErr(CodeInvalidRate, "income_growth_rate 超出范围", st.Name)
		}
		if st.ExpenseGrowthMode == "" {
			st.ExpenseGrowthMode = "inflation"
		}
		switch st.ExpenseGrowthMode {
		case "inflation", "fixed", "custom":
		default:
			return in, newErr(CodeInvalidRate, "expense_growth_mode 非法（inflation/fixed/custom）", st.Name)
		}
		if !validRate(st.ExpenseGrowthRate, -0.2, 0.5) {
			return in, newErr(CodeInvalidRate, "expense_growth_rate 超出范围", st.Name)
		}
	}

	// benefits
	for i := range in.Benefits {
		b := &in.Benefits[i]
		b.BenefitType = strings.ToLower(strings.TrimSpace(b.BenefitType))
		if b.BenefitType == "" {
			b.BenefitType = BenefitOther
		}
		b.Name = strings.TrimSpace(b.Name)
		if b.Name == "" {
			b.Name = string(b.BenefitType)
		}
		for _, v := range []Money{b.CurrentBalance, b.MonthlyContribution, b.EmployerContribution, b.PayoutAmount} {
			if v < 0 {
				return in, newErr(CodeInvalidAmount, "福利金额不能为负数", b.Name)
			}
		}
		if b.PayoutMode == "" {
			b.PayoutMode = PayoutMonthly
		}
		switch b.PayoutMode {
		case PayoutLumpSum, PayoutMonthly, PayoutAnnual:
		default:
			return in, newErr(CodeInvalidRate, "payout_mode 非法（lump_sum/monthly/annual）", b.Name)
		}
		if b.VestingPercent == 0 {
			b.VestingPercent = 1
		}
		if !validRate(b.VestingPercent, 0, 1) {
			return in, newErr(CodeInvalidRate, "vesting_percent 应在 0–1（小数）", b.Name)
		}
		for name, v := range map[string]float64{
			"growth_rate": b.GrowthRate, "indexation_rate": b.IndexationRate, "tax_rate": b.TaxRate,
		} {
			if !validRate(v, -0.2, 0.5) {
				return in, newErr(CodeInvalidRate, name+" 超出范围", b.Name)
			}
		}
		if b.TaxRate < 0 || b.TaxRate > 1 {
			return in, newErr(CodeInvalidRate, "tax_rate 应在 0–1", b.Name)
		}
		if strings.TrimSpace(b.AvailableDate) != "" {
			ym, err := parseMonth(b.AvailableDate)
			if err != nil {
				return in, err
			}
			b.AvailableDate = formatYearMonth(ym)
		} else if b.AvailableAge > 0 {
			b.AvailableDate = formatYearMonth(birthYM + b.AvailableAge*12)
		}
		if strings.TrimSpace(b.VestingDate) != "" {
			ym, err := parseMonth(b.VestingDate)
			if err != nil {
				return in, err
			}
			b.VestingDate = formatYearMonth(ym)
		}
		if b.Source == "" {
			b.Source = "manual"
		}
		if b.DataQuality == "" {
			b.DataQuality = "unverified"
		}
	}

	// events
	for i := range in.Events {
		ev := &in.Events[i]
		ev.Direction = strings.ToLower(strings.TrimSpace(ev.Direction))
		if ev.Direction == "" {
			ev.Direction = DirectionExpense
		}
		switch ev.Direction {
		case DirectionIncome, DirectionExpense:
		default:
			return in, newErr(CodeInvalidRate, "事件 direction 非法", ev.Name)
		}
		ev.Frequency = strings.ToLower(strings.TrimSpace(ev.Frequency))
		if ev.Frequency == "" {
			ev.Frequency = FreqOnce
		}
		switch ev.Frequency {
		case FreqOnce, FreqMonthly, FreqYearly:
		default:
			return in, newErr(CodeInvalidRate, "事件 frequency 非法（once/monthly/yearly）", ev.Name)
		}
		start, err := parseMonth(ev.StartDate)
		if err != nil {
			return in, err
		}
		end, hasEnd, err := parseOptionalMonth(ev.EndDate)
		if err != nil {
			return in, err
		}
		if hasEnd && end < start {
			return in, newErr(CodeInvalidDate, "事件结束日期早于开始日期", ev.Name)
		}
		ev.StartDate = formatYearMonth(start)
		if hasEnd {
			ev.EndDate = formatYearMonth(end)
		}
		if ev.Amount < 0 {
			return in, newErr(CodeInvalidAmount, "事件金额不能为负数", ev.Name)
		}
		if !validRate(ev.GrowthRate, -0.2, 0.5) {
			return in, newErr(CodeInvalidRate, "事件 growth_rate 超出范围", ev.Name)
		}
		ev.FundingSource = strings.ToLower(strings.TrimSpace(ev.FundingSource))
		if ev.FundingSource == "" {
			ev.FundingSource = FundingCashflow
		}
		switch ev.FundingSource {
		case FundingCashflow, FundingLiquidPortfolio, FundingSeparateGoal:
		default:
			return in, newErr(CodeInvalidRate, "事件 funding_source 非法", ev.Name)
		}
		if ev.EventType == "" {
			ev.EventType = "other"
		}
		if ev.Name == "" {
			ev.Name = ev.EventType
		}
	}

	// liabilities
	for i := range in.Liabilities {
		l := &in.Liabilities[i]
		l.Name = strings.TrimSpace(l.Name)
		if l.Name == "" {
			l.Name = "负债"
		}
		if l.Balance < 0 || l.MonthlyPayment < 0 {
			return in, newErr(CodeInvalidAmount, "负债金额不能为负数", l.Name)
		}
		if strings.TrimSpace(l.EndDate) != "" {
			ym, err := parseMonth(l.EndDate)
			if err != nil {
				return in, err
			}
			l.EndDate = formatYearMonth(ym)
		}
		if !validRate(l.InterestRate, 0, 0.5) {
			return in, newErr(CodeInvalidRate, "负债利率超出范围", l.Name)
		}
	}

	// asset buckets
	for i := range in.AssetBuckets {
		b := &in.AssetBuckets[i]
		if b.AssetClass == "" {
			b.AssetClass = AssetOther
		}
		if b.AssetClass != AssetCash && b.AssetClass != AssetFixedIncome && b.AssetClass != AssetEquity && b.AssetClass != AssetRealEstate && b.AssetClass != AssetOther {
			return in, newErr(CodeInvalidRate, "asset_class 非法", b.AssetClass)
		}
		if b.Amount < 0 {
			return in, newErr(CodeInvalidAmount, "资产桶金额不能为负数", b.AssetClass)
		}
		if b.TargetWeight < 0 || b.TargetWeight > 1 {
			return in, newErr(CodeInvalidRate, "target_weight 应在 0–1 之间", b.AssetClass)
		}
	}

	// scenarios: builtins first, custom overrides by code
	scenarios := DefaultScenarios(in.BaseInflationRate)
	custom := map[string]Scenario{}
	for _, sc := range in.Scenarios {
		code := strings.ToLower(strings.TrimSpace(sc.Code))
		if code == "" {
			return in, newErr(CodeInvalidRate, "scenario code 不能为空", "")
		}
		sc.Code = code
		if sc.Name == "" {
			sc.Name = code
		}
		if sc.ExpenseMultiplier == 0 {
			sc.ExpenseMultiplier = 1
		}
		if sc.ExpenseMultiplier < 0.3 || sc.ExpenseMultiplier > 3 {
			return in, newErr(CodeInvalidRate, "scenario expense_multiplier 应在 0.3–3", sc.Code)
		}
		if sc.IncomeHaircut < 0 || sc.IncomeHaircut > 1 {
			return in, newErr(CodeInvalidRate, "scenario income_haircut 应在 0–1", sc.Code)
		}
		if sc.InflationRate != nil && (*sc.InflationRate < -0.05 || *sc.InflationRate > 0.25) {
			return in, newErr(CodeInvalidRate, "scenario inflation_rate 超出范围", sc.Code)
		}
		if sc.MarketShockPercent < -0.9 || sc.MarketShockPercent > 0.5 {
			return in, newErr(CodeInvalidRate, "scenario market_shock_percent 应在 -0.9–0.5", sc.Code)
		}
		if sc.RecoveryYears < 0 || sc.RecoveryYears > 30 {
			return in, newErr(CodeInvalidRate, "scenario recovery_years 应在 0–30", sc.Code)
		}
		if sc.ShockDate != "" {
			ym, err := parseMonth(sc.ShockDate)
			if err != nil {
				return in, err
			}
			sc.ShockDate = formatYearMonth(ym)
		}
		custom[sc.Code] = sc
	}
	merged := make([]Scenario, 0, len(scenarios)+len(custom))
	seen := map[string]bool{}
	for _, sc := range scenarios {
		if c, ok := custom[sc.Code]; ok {
			// keep builtin defaults for missing fields
			if len(c.ReturnAssumptions) == 0 {
				c.ReturnAssumptions = sc.ReturnAssumptions
			}
			if c.Name == "" || c.Name == c.Code {
				c.Name = sc.Name
			}
			c.IsBuiltin = true
			merged = append(merged, c)
			delete(custom, sc.Code)
		} else {
			merged = append(merged, sc)
		}
		seen[sc.Code] = true
	}
	for code, sc := range custom {
		if !seen[code] {
			merged = append(merged, sc)
		}
	}
	// stable order builtins then custom sorted by code
	sort.SliceStable(merged, func(i, j int) bool {
		order := map[string]int{ScenarioBase: 0, ScenarioConservative: 1, ScenarioOptimistic: 2, ScenarioStress: 3}
		oi, ok1 := order[merged[i].Code]
		oj, ok2 := order[merged[j].Code]
		if ok1 && ok2 {
			return oi < oj
		}
		if ok1 != ok2 {
			return ok1
		}
		return merged[i].Code < merged[j].Code
	})
	in.Scenarios = merged

	// MC config defaults
	if in.MonteCarlo.Paths == 0 && in.MonteCarlo.AssetClasses == nil && in.MonteCarlo.ExpectedReturn == nil {
		in.MonteCarlo = DefaultMonteCarloConfig()
	} else {
		def := DefaultMonteCarloConfig()
		if in.MonteCarlo.Paths <= 0 {
			in.MonteCarlo.Paths = def.Paths
		}
		if in.MonteCarlo.Seed == 0 {
			in.MonteCarlo.Seed = def.Seed
		}
		if in.MonteCarlo.SuccessThreshold == 0 {
			in.MonteCarlo.SuccessThreshold = in.MCSuccessThreshold
		}
		if len(in.MonteCarlo.AssetClasses) == 0 {
			in.MonteCarlo.AssetClasses = def.AssetClasses
		}
		if in.MonteCarlo.ExpectedReturn == nil {
			in.MonteCarlo.ExpectedReturn = def.ExpectedReturn
		}
		if in.MonteCarlo.Volatility == nil {
			in.MonteCarlo.Volatility = def.Volatility
		}
		if in.MonteCarlo.Correlation == nil {
			in.MonteCarlo.Correlation = def.Correlation
		}
	}
	if !in.MonteCarlo.Enabled && in.MonteCarlo.Paths == 0 {
		in.MonteCarlo.Enabled = true
	}
	if in.MonteCarlo.Paths < 1 || in.MonteCarlo.Paths > 100000 {
		return in, newErr(CodeInvalidRate, "monte_carlo.paths 应在 1–100000", fmt.Sprintf("%d", in.MonteCarlo.Paths))
	}
	if in.MonteCarlo.SuccessThreshold < 0 || in.MonteCarlo.SuccessThreshold > 1 {
		return in, newErr(CodeInvalidRate, "monte_carlo.success_threshold 应在 0–1", "")
	}
	return in, nil
}

func validRate(v, min, max float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= min && v <= max
}

func normalizeScenario(in SimulationInput, sc Scenario, baseYM int, birthYM int, horizonEnd int) (Scenario, error) {
	if sc.Name == "" {
		sc.Name = sc.Code
	}
	if sc.ExpenseMultiplier == 0 {
		sc.ExpenseMultiplier = 1
	}
	if sc.ReturnAssumptions == nil {
		sc.ReturnAssumptions = DefaultReturnAssumptions()
	}
	if len(sc.ReturnAssumptions) == 0 {
		sc.ReturnAssumptions = DefaultReturnAssumptions()
	}
	if sc.InflationRate == nil {
		v := in.BaseInflationRate
		sc.InflationRate = &v
	}
	if !validRate(sc.IncomeHaircut, 0, 1) {
		return sc, newErr(CodeInvalidRate, "income_haircut 超出范围", sc.Code)
	}
	if strings.TrimSpace(in.PlannedTransitionDate) == "" {
		// 继续使用阶段推导的转轨日期
	}
	return sc, nil
}

func resolveBenefitAvail(b Benefit, birthYM, baseYM int) int {
	if strings.TrimSpace(b.AvailableDate) != "" {
		ym, err := parseMonth(b.AvailableDate)
		if err == nil {
			return ym
		}
	}
	if b.AvailableAge > 0 {
		return birthYM + b.AvailableAge*12
	}
	return 0
}

func stageRequiresWork(st Stage) bool {
	if st.WorkRequired {
		return true
	}
	switch st.StageType {
	case StageCurrentJob, StageCareer, StageSemiRetirement, StageWLB:
		return true
	default:
		return false
	}
}

func buildSchedule(in SimulationInput, sc Scenario, opts Options) (*schedule, error) {
	baseYM, _ := parseMonth(in.BaseDate)
	birthYM, _ := parseMonth(in.BirthDate)
	lifeEndYM := birthYM + in.LifeExpectancyAge*12
	months := lifeEndYM - baseYM + 1
	if months <= 0 || months > 150*12 {
		return nil, newErr(CodeInvalidDate, "模拟时间轴非法", fmt.Sprintf("months=%d", months))
	}
	retireYM := lifeEndYM
	if strings.TrimSpace(in.PlannedFullRetirementDate) != "" {
		ym, err := parseMonth(in.PlannedFullRetirementDate)
		if err != nil {
			return nil, err
		}
		retireYM = ym
	} else {
		// 取最后一个非工作阶段的开始月（兼容未显式传 work_required 的阶段类型）
		for _, st := range in.Stages {
			if stageRequiresWork(st) {
				continue
			}
			ym, err := parseMonth(st.StartDate)
			if err == nil && ym > 0 {
				retireYM = ym
			}
		}
	}
	retIdx := retireYM - baseYM
	if retIdx < 0 {
		retIdx = 0
	}
	if retIdx >= months {
		retIdx = months - 1
	}
	transitionYM := baseYM
	if strings.TrimSpace(in.PlannedTransitionDate) != "" {
		ym, err := parseMonth(in.PlannedTransitionDate)
		if err != nil {
			return nil, err
		}
		transitionYM = ym
	} else {
		for _, st := range in.Stages {
			if st.StageType == StageCareer || st.StageType == StageSemiRetirement || st.StageType == StageWLB {
				ym, _ := parseMonth(st.StartDate)
				transitionYM = ym
				break
			}
		}
	}
	transitionIdx := transitionYM - baseYM
	if transitionIdx < 0 {
		transitionIdx = 0
	}
	if transitionIdx > retIdx {
		transitionIdx = retIdx
	}

	sc, err := normalizeScenario(in, sc, baseYM, birthYM, lifeEndYM)
	if err != nil {
		return nil, err
	}
	inflation := in.BaseInflationRate
	if sc.InflationRate != nil {
		inflation = *sc.InflationRate
	}
	if inflation < -0.05 || inflation > 0.25 {
		return nil, newErr(CodeInvalidRate, "scenario inflation_rate 超出范围", sc.Code)
	}
	returns := make(map[string]float64)
	for k, v := range DefaultReturnAssumptions() {
		returns[k] = v
	}
	for k, v := range sc.ReturnAssumptions {
		if !validRate(v, -0.5, 0.5) {
			return nil, newErr(CodeInvalidRate, "return_assumptions 超出范围", k)
		}
		returns[strings.ToLower(strings.TrimSpace(k))] = v
	}

	// 解析事件、福利到月索引；一次构建数组，模拟循环中不再反射/JSON。
	eventStart := make([]int, len(in.Events))
	eventEnd := make([]int, len(in.Events))
	eventHasEnd := make([]bool, len(in.Events))
	for i, ev := range in.Events {
		ym, _ := parseMonth(ev.StartDate)
		eventStart[i] = ym - baseYM
		if strings.TrimSpace(ev.EndDate) != "" {
			end, _ := parseMonth(ev.EndDate)
			eventEnd[i] = end - baseYM
			eventHasEnd[i] = true
		} else {
			eventEnd[i] = months - 1
		}
	}

	// 福利计划：先投影到可领取月，再计算领取金额/锁定余额曲线。
	benefitPlans := make([]benefitPlan, 0, len(in.Benefits))
	release := make([]Money, months)
	payout := make([]Money, months)
	lockedBenefit := make([]Money, months)
	var warnings []string
	for _, b := range in.Benefits {
		availYM := resolveBenefitAvail(b, birthYM, baseYM)
		availIdx := -1
		if availYM > 0 {
			availIdx = availYM - baseYM
		}
		// 归属日：领取日不得早于归属日
		if strings.TrimSpace(b.VestingDate) != "" {
			vy, _ := parseMonth(b.VestingDate)
			vestIdx := vy - baseYM
			if availIdx >= 0 && vestIdx > availIdx {
				availIdx = vestIdx
			}
		}
		bp := benefitPlan{
			def: b, availIdx: availIdx, initialBalance: b.CurrentBalance,
			payoutMode: b.PayoutMode, taxRate: b.TaxRate, indexation: MonthlyFactor(b.IndexationRate),
			lockedBalance: make([]Money, months),
		}
		if availIdx >= months {
			availIdx = -1
			bp.availIdx = -1
		}
		// 投影余额到 availIdx（锁定状态）
		balance := b.CurrentBalance
		growth := MonthlyFactor(b.GrowthRate)
		contrib := b.MonthlyContribution + b.EmployerContribution
		for m := 0; m < months; m++ {
			if availIdx >= 0 && m >= availIdx {
				break
			}
			balance = balance.MulFactor(growth)
			balance = balance.Add(contrib)
			bp.lockedBalance[m] = balance
		}
		if availIdx >= 0 && availIdx < months {
			vested := balance.MulRate(b.VestingPercent)
			switch b.PayoutMode {
			case PayoutLumpSum:
				net := vested.MulRate(1 - b.TaxRate)
				bp.releaseAmount = net
				release[availIdx] = release[availIdx].Add(net)
				for m := availIdx; m < months; m++ {
					bp.lockedBalance[m] = 0
				}
			case PayoutMonthly, PayoutAnnual:
				gross := b.PayoutAmount
				if gross == 0 && vested > 0 {
					remaining := months - availIdx
					if remaining <= 0 {
						remaining = 1
					}
					gross = vested.MulDiv(1, int64(remaining))
				}
				bp.payoutGross = gross
				netBase := gross.MulRate(1 - b.TaxRate)
				remainingBalance := vested
				for m := availIdx; m < months; m++ {
					factor := moneyIndexFactor(bp.indexation, m-availIdx)
					payThis := b.PayoutMode == PayoutMonthly || (m-availIdx)%12 == 0
					if payThis {
						grossThis := gross.MulFactor(factor)
						payout[m] = payout[m].Add(netBase.MulFactor(factor))
						// 自有余额领取：发放的税前金额从锁定余额扣除，避免同一笔资产既作收入又计入总资产
						withdraw := grossThis
						if remainingBalance < withdraw {
							withdraw = remainingBalance
						}
						remainingBalance = remainingBalance.Sub(withdraw)
					}
					if remainingBalance < 0 {
						remainingBalance = 0
					}
					bp.lockedBalance[m] = remainingBalance
				}
			}
		} else if availIdx < 0 {
			for m := 0; m < months; m++ {
				bp.lockedBalance[m] = balance
			}
		}
		if availIdx < 0 && (b.PayoutMode == PayoutLumpSum || b.PayoutAmount > 0) && (b.CurrentBalance > 0 || b.MonthlyContribution+b.EmployerContribution > 0) {
			warnings = append(warnings, fmt.Sprintf("福利「%s」缺少领取日期/年龄，已按未领取锁定资产处理", b.Name))
		}
		benefitPlans = append(benefitPlans, bp)
	}
	for m := 0; m < months; m++ {
		sum := Money(0)
		for _, bp := range benefitPlans {
			if m < len(bp.lockedBalance) {
				sum = sum.Add(bp.lockedBalance[m])
			}
		}
		if lockedBenefit[m] == 0 {
			lockedBenefit[m] = sum
		} else {
			lockedBenefit[m] = sum
		}
	}

	// 缴存个人部分现金流：福利可领取前按月扣缴（避免与阶段社保重复由用户/基线控制）
	benefitContrib := make([]Money, len(in.Benefits))
	for i, b := range in.Benefits {
		if b.MonthlyContribution > 0 {
			benefitContrib[i] = b.MonthlyContribution
		}
	}

	flows := make([]monthFlow, months)
	for m := 0; m < months; m++ {
		var f monthFlow
		for i := range in.Stages {
			st := in.Stages[i]
			start, _ := parseMonth(st.StartDate)
			end := lifeEndYM
			if strings.TrimSpace(st.EndDate) != "" {
				ey, _ := parseMonth(st.EndDate)
				end = ey
			}
			ym := baseYM + m
			if ym < start || ym > end {
				continue
			}
			incomeFactor := RateFactor(math.Pow(1+st.IncomeGrowthRate, float64(m)/12.0))
			emp := st.MonthlyEmploymentIncome.MulFactor(incomeFactor)
			side := st.MonthlySideIncome.MulFactor(incomeFactor)
			if in.TargetMode == TargetModeFullFI {
				// full_fi 判断不使用副业收入
				side = 0
			}
			incomeHaircut := 1 - sc.IncomeHaircut
			if incomeHaircut < 0 {
				incomeHaircut = 0
			}
			emp = emp.MulRate(incomeHaircut)
			side = side.MulRate(incomeHaircut)
			expMode := st.ExpenseGrowthMode
			expRate := inflation
			if expMode == "fixed" {
				expRate = 0
			} else if expMode == "custom" {
				expRate = st.ExpenseGrowthRate
			}
			expFactor := RateFactor(math.Pow(1+expRate, float64(m)/12.0))
			liv := st.MonthlyLivingExpense.MulFactor(expFactor)
			soc := st.MonthlySocialInsurance.MulFactor(expFactor)
			oth := st.MonthlyOtherExpense.MulFactor(expFactor)
			mult := sc.ExpenseMultiplier
			if mult <= 0 {
				mult = 1
			}
			stageExp := liv.Add(soc).Add(oth).MulRate(mult)
			f.employmentIncome = f.employmentIncome.Add(emp)
			f.sideIncome = f.sideIncome.Add(side)
			f.recurringEssential = f.recurringEssential.Add(stageExp)
			f.essentialExpense = f.essentialExpense.Add(stageExp)
			break
		}
		// 负债月供（固定名义月供，至 end_date）
		for _, l := range in.Liabilities {
			if l.MonthlyPayment <= 0 {
				continue
			}
			endIdx := months - 1
			if strings.TrimSpace(l.EndDate) != "" {
				ey, _ := parseMonth(l.EndDate)
				endIdx = ey - baseYM
			}
			if m <= endIdx {
				pay := l.MonthlyPayment
				f.recurringEssential = f.recurringEssential.Add(pay)
				f.essentialExpense = f.essentialExpense.Add(pay)
			}
		}
		// 现金流事件
		for i := range in.Events {
			ev := in.Events[i]
			if ev.FundingSource == FundingSeparateGoal {
				continue
			}
			startIdx := eventStart[i]
			endIdx := eventEnd[i]
			active := false
			switch ev.Frequency {
			case FreqOnce:
				active = m == startIdx
			case FreqMonthly:
				active = m >= startIdx && m <= endIdx
			case FreqYearly:
				// 按开始月份周年支付
				active = m >= startIdx && m <= endIdx && (m-startIdx)%12 == 0
			}
			if !active {
				continue
			}
			rate := ev.GrowthRate
			// living/医疗/长期照护事件的增长率由来源显式给出（可为 0=固定不增长）；
			// 其余事件保持历史语义：growth_rate=0 视为未配置，默认随基准通胀增长。
			switch strings.ToLower(strings.TrimSpace(ev.EventType)) {
			case "living", "medical", "long_term_care":
			default:
				if rate == 0 {
					rate = inflation
				}
			}
			// 事件金额视为基准日不变价（与阶段金额同一口径），从基准日起按增长率名义化
			factor := RateFactor(math.Pow(1+rate, float64(m)/12.0))
			amount := ev.Amount.MulFactor(factor)
			if ev.Direction == DirectionIncome {
				f.otherIncome = f.otherIncome.Add(amount)
				continue
			}
			if ev.EventType == "insurance_premium" || ev.EventType == "insurance" {
				// 保险费按 scenario 支出倍数调整并视为经常性必要支出
				amount = amount.MulRate(sc.ExpenseMultiplier)
				f.recurringEssential = f.recurringEssential.Add(amount)
				f.essentialExpense = f.essentialExpense.Add(amount)
			} else if ev.Essential {
				f.essentialExpense = f.essentialExpense.Add(amount.MulRate(sc.ExpenseMultiplier))
				if ev.Frequency == FreqOnce {
					// 一次性刚性支出同时记录在 essentialExpense，FI one_off_reserve 单独计算
				}
			} else {
				f.optionalExpense = f.optionalExpense.Add(amount.MulRate(sc.ExpenseMultiplier))
			}
		}
		// 福利个人缴存
		for i := range in.Benefits {
			if benefitContrib[i] <= 0 {
				continue
			}
			bp := benefitPlans[i]
			if bp.availIdx >= 0 && m >= bp.availIdx {
				continue
			}
			f.benefitContribution = f.benefitContribution.Add(benefitContrib[i])
		}
		f.essentialExpense = f.essentialExpense.Add(f.benefitContribution)
		f.otherIncome = f.otherIncome.Add(payout[m])
		f.benefitPayout = payout[m]
		flows[m] = f
	}

	// 市场冲击与恢复
	shockIdx := -1
	shockClasses := map[string]bool{AssetEquity: true}
	if len(sc.Overrides) > 0 {
		if v, ok := sc.Overrides["shock_asset_classes"]; ok {
			shockClasses = map[string]bool{}
			switch arr := v.(type) {
			case []string:
				for _, s := range arr {
					shockClasses[strings.ToLower(s)] = true
				}
			case []any:
				for _, x := range arr {
					if s, ok := x.(string); ok {
						shockClasses[strings.ToLower(s)] = true
					}
				}
			}
		}
	}
	if sc.MarketShockPercent != 0 {
		if strings.TrimSpace(sc.ShockDate) != "" {
			ym, _ := parseMonth(sc.ShockDate)
			shockIdx = ym - baseYM
		} else if sc.ShockAtRetirementMonth != nil {
			shockIdx = retIdx + *sc.ShockAtRetirementMonth
		} else {
			shockIdx = retIdx
		}
		if shockIdx < 0 {
			shockIdx = 0
		}
		if shockIdx >= months {
			shockIdx = -1
		}
	}
	recoveryMonths := 0
	recoveryFactor := int64(factorScale)
	recoveryPercent := 0.0
	if len(sc.Overrides) > 0 {
		if v, ok := sc.Overrides["recovery_percent"]; ok {
			switch x := v.(type) {
			case float64:
				recoveryPercent = x
			case int:
				recoveryPercent = float64(x)
			}
		}
	}
	if sc.RecoveryYears > 0 && recoveryPercent > 0 && shockIdx >= 0 && sc.MarketShockPercent < 0 {
		recoveryMonths = int(math.Round(sc.RecoveryYears * 12))
		if recoveryMonths < 1 {
			recoveryMonths = 1
		}
		targetFactor := 1 / (1 + sc.MarketShockPercent*recoveryPercent)
		if targetFactor < 1 {
			targetFactor = 1
		}
		recoveryFactor = RateFactor(math.Pow(targetFactor, 1/float64(recoveryMonths)))
	}

	return &schedule{
		baseYM: baseYM, birthYM: birthYM, retireYM: retireYM, months: months,
		baseYMIdx: baseYM, retIdx: retIdx, transitionIdx: transitionIdx,
		flows: flows, release: release, lockedBenefit: lockedBenefit,
		scenario: sc, inflation: inflation, warnings: warnings,
		scenarioReturn: returns, shockIdx: shockIdx, shockClasses: shockClasses,
		recoveryFactor: recoveryFactor, recoveryMonths: recoveryMonths,
		benefitPlans: benefitPlans,
	}, nil
}

func moneyIndexFactor(monthly int64, months int) int64 {
	if months <= 0 {
		return factorScale
	}
	res := factorScale
	for i := 0; i < months; i++ {
		res = int64(math.Round(float64(res) * float64(monthly) / float64(factorScale)))
	}
	return res
}
