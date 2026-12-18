package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

func SimulateScenario(ctx context.Context, in SimulationInput, sc Scenario, opts Options) (*ScenarioResult, error) {
	normalized, err := normalizeInput(in)
	if err != nil {
		return nil, err
	}
	// 使用调用方指定的情景（若为空则取基准）
	if strings.TrimSpace(sc.Code) == "" {
		for _, item := range normalized.Scenarios {
			if item.Code == ScenarioBase {
				sc = item
				break
			}
		}
	}
	return simulateOne(ctx, normalized, sc, opts)
}

func simulateOne(ctx context.Context, in SimulationInput, sc Scenario, opts Options) (*ScenarioResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	baseYM, _ := parseMonth(in.BaseDate)
	birthYM, _ := parseMonth(in.BirthDate)
	sched, err := buildSchedule(in, sc, opts)
	if err != nil {
		return nil, err
	}
	// 初始资产桶：流动/锁定分离；同资产类别合并
	liquid := make([]Money, 5)
	locked := make([]Money, 5)
	classIdx := map[string]int{
		AssetCash: 0, AssetFixedIncome: 1, AssetEquity: 2, AssetRealEstate: 3, AssetOther: 4,
	}
	targetLiquid := make([]float64, 5)
	hasLiquid := make([]bool, 5)
	var initialLiquidTotal Money
	for _, b := range in.AssetBuckets {
		idx, ok := classIdx[b.AssetClass]
		if !ok {
			idx = 4
		}
		if b.Liquid {
			liquid[idx] = liquid[idx].Add(b.Amount)
			initialLiquidTotal = initialLiquidTotal.Add(b.Amount)
			hasLiquid[idx] = true
		} else {
			locked[idx] = locked[idx].Add(b.Amount)
		}
	}
	// 权重：显式 target_weight 优先，否则按初始金额分布
	var weightSum float64
	for _, b := range in.AssetBuckets {
		if !b.Liquid {
			continue
		}
		idx := classIdx[b.AssetClass]
		if b.TargetWeight > 0 {
			targetLiquid[idx] += b.TargetWeight
		}
	}
	for i := range targetLiquid {
		weightSum += targetLiquid[i]
	}
	if weightSum <= 0 && initialLiquidTotal > 0 {
		for i := range liquid {
			if liquid[i] > 0 {
				targetLiquid[i] = liquid[i].Float64() / initialLiquidTotal.Float64()
			}
		}
		weightSum = 1
	}
	if weightSum > 0 {
		for i := range targetLiquid {
			targetLiquid[i] = targetLiquid[i] / weightSum
		}
	}
	_ = hasLiquid

	initialLiquid := sumMoney(liquid)
	initialLocked := sumMoney(locked).Add(sched.lockedBenefit[0])
	initialTotal := initialLiquid.Add(initialLocked)

	curve := make([]MonthPoint, 0, sched.months)
	depleted := false
	firstDepletionIdx := -1
	depletionShortfall := Money(0)
	guardrailCuts := 0
	currentAgeMonths := baseYM - birthYM
	if currentAgeMonths < 0 {
		currentAgeMonths = 0
	}

	var retPoint MonthPoint
	var transitionPoint MonthPoint
	retPointSet, transitionPointSet := false, false

	for m := 0; m < sched.months; m++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		f := sched.flows[m]
		openingLiquid := sumMoney(liquid)
		income := f.employmentIncome.Add(f.sideIncome).Add(f.otherIncome).Add(f.benefitPayout)
		expense := f.essentialExpense.Add(f.optionalExpense)
		if in.WithdrawalStrategy == WithdrawalGuardrail && expense > 0 && f.recurringEssential > 0 {
			runway := f.recurringEssential.MulDiv(36, 1)
			if openingLiquid < runway {
				expense = expense.MulRate(0.90)
				guardrailCuts++
			}
		}
		// 步骤2：收入到账 + 福利一次性释放进入现金桶
		if release := sched.release[m]; release > 0 {
			liquid[classIdx[AssetCash]] = liquid[classIdx[AssetCash]].Add(release)
		}
		net := income.Sub(expense)
		withdrawal := Money(0)
		if net >= 0 {
			liquid[classIdx[AssetCash]] = liquid[classIdx[AssetCash]].Add(net)
		} else {
			need := net.Neg()
			withdrawal = need
			shortfall := withdrawOrdered(&liquid, need, classIdx)
			if shortfall > 0 {
				if !depleted {
					depleted = true
					firstDepletionIdx = m
					depletionShortfall = shortfall
				}
			}
		}
		// 步骤5：收益（含市场冲击与恢复期）
		shockApplied := false
		for i, class := range DefaultAssetClasses {
			if liquid[i] == 0 && locked[i] == 0 {
				continue
			}
			shockAffected := sched.shockIdx == m && m >= 0 && sched.shockClasses[class]
			if sched.shockClasses["all"] && sched.shockIdx == m {
				shockAffected = true
			}
			if shockAffected {
				shockApplied = true
				factor := RateFactor(1 + sched.scenario.MarketShockPercent)
				liquid[i] = liquid[i].MulFactor(factor)
				locked[i] = locked[i].MulFactor(factor)
			}
			rate := sched.scenarioReturn[class]
			factor := MonthlyFactor(rate)
			if sched.recoveryMonths > 0 && sched.shockIdx >= 0 && m > sched.shockIdx &&
				m <= sched.shockIdx+sched.recoveryMonths && (sched.shockClasses[class] || sched.shockClasses["all"]) {
				factor = int64(math.Round(float64(factor) * float64(sched.recoveryFactor) / float64(factorScale)))
			}
			liquid[i] = liquid[i].MulFactor(factor)
			locked[i] = locked[i].MulFactor(factor)
		}
		// 步骤6：再平衡（仅流动桶）
		if in.RebalanceStrategy != RebalanceNone && initialLiquidTotal > 0 {
			total := sumMoney(liquid)
			if total > 0 && rebalanceDue(in, liquid, targetLiquid, m) {
				for i := 1; i < len(liquid); i++ {
					liquid[i] = total.MulRate(targetLiquid[i])
				}
				liquid[0] = total.Sub(sumMoney(liquid[1:]))
			}
		}
		// 记录曲线点
		liqTotal := sumMoney(liquid)
		lockedTotal := sumMoney(locked).Add(sched.lockedBenefit[m])
		inflationFactor := RateFactor(math.Pow(1+sched.inflation, float64(m)/12.0))
		point := MonthPoint{
			Month:            formatYearMonth(baseYM + m),
			Year:             (baseYM + m) / 12,
			AgeMonths:        currentAgeMonths + m,
			AgeYears:         float64(currentAgeMonths+m) / 12.0,
			LiquidAssets:     liqTotal,
			LiquidAssetsReal: liqTotal.RealValue(inflationFactor),
			LockedAssets:     lockedTotal,
			TotalAssets:      liqTotal.Add(lockedTotal),
			Income:           income,
			Expense:          expense,
			BenefitPayout:    f.benefitPayout,
			Withdrawal:       withdrawal,
			NetCashflow:      net,
			Depleted:         depleted,
			ShockApplied:     shockApplied,
			BenefitBalance:   sched.lockedBenefit[m],
		}
		if opts.IncludeCurve {
			curve = append(curve, point)
		}
		if m == sched.retIdx && !retPointSet {
			retPoint = point
			retPointSet = true
		}
		if m == sched.transitionIdx && !transitionPointSet {
			transitionPoint = point
			transitionPointSet = true
		}
	}
	if !retPointSet {
		retPoint = MonthPoint{Month: formatYearMonth(baseYM + sched.retIdx)}
	}
	if !transitionPointSet {
		transitionPoint = retPoint
	}

	// FI 门槛
	fi := computeFIMetrics(in, sched, retPoint)
	// 为每月曲线补 FI 目标（默认全周期显示目标）
	fiTargetNominal := fi.TotalFITarget
	fiTargetReal := fi.TotalFITargetReal
	for i := range curve {
		curve[i].FiTarget = fiTargetNominal
		curve[i].FiTargetReal = fiTargetReal
	}

	payouts := make([]Money, sched.months)
	// 计算各月福利支付用于桥接（buildSchedule 已写入 flows）
	for m := 0; m < sched.months; m++ {
		payouts[m] = sched.flows[m].benefitPayout
	}
	_ = payouts

	fullStatus := StatusState{
		Code: TargetModeFullFI, Name: "完全财务独立（full_fi）",
		Date: fi.TargetDate, Status: "not_funded", Funded: false,
		LiquidAssets: retPoint.LiquidAssets,
		Note:         "需通过确定性压力情景、现金缓冲、桥接缺口、蒙特卡洛阈值与数据质量门禁后判定",
	}
	careerStatus := statusFromPoint(TargetModeCareer, "职业转轨（career_transition）", formatYearMonth(baseYM+sched.transitionIdx), transitionPoint, retPoint, sched.months, sched.retIdx, depleted, firstDepletionIdx)
	semiStatus := statusFromPoint(TargetModeSemi, "半退休（semi_retirement）", formatYearMonth(baseYM+sched.transitionIdx), transitionPoint, retPoint, sched.months, sched.retIdx, depleted, firstDepletionIdx)
	if in.TargetMode == TargetModeCareer {
		careerStatus.Status = "target_mode"
	}
	if in.TargetMode == TargetModeSemi {
		semiStatus.Status = "target_mode"
	}

	summary := Summary{
		AsOf:                     in.BaseDate,
		CurrentAgeMonths:         currentAgeMonths,
		HorizonMonths:            sched.months,
		LifeExpectancyAge:        in.LifeExpectancyAge,
		LiquidAssetsAtBase:       initialLiquid,
		LockedAssetsAtBase:       initialLocked,
		TotalNetWorthAtBase:      initialTotal,
		LiquidAssetsAtRetirement: retPoint.LiquidAssets,
		LockedAssetsAtRetirement: retPoint.LockedAssets,
		FiTarget:                 fi.TotalFITarget,
		FiTargetReal:             fi.TotalFITargetReal,
		Gap:                      fi.Gap,
		FundedRatio:              fi.FundedRatio,
		Depleted:                 depleted,
		FIMetrics:                fi,
		CareerTransition:         careerStatus,
		SemiRetirement:           semiStatus,
		FullFI:                   fullStatus,
		Method:                   "monthly_deterministic_decimal_fixed_point",
	}
	if depleted && firstDepletionIdx >= 0 {
		summary.DepletionMonth = formatYearMonth(baseYM + firstDepletionIdx)
		summary.DepletionAge = float64(currentAgeMonths+firstDepletionIdx) / 12.0
		summary.FailureReasons = append(summary.FailureReasons, fmt.Sprintf("portfolio_depleted_at_%s", summary.DepletionMonth))
	}
	if retPoint.LiquidAssets < fi.TotalFITarget {
		summary.FailureReasons = append(summary.FailureReasons, "fi_target_gap")
	}

	warnings := append([]string(nil), sched.warnings...)
	if guardrailCuts > 0 {
		warnings = append(warnings, fmt.Sprintf("guardrail 动态提款策略触发 %d 个月：资产低于 3 年必要支出时削减支出 10%%", guardrailCuts))
	}
	if in.SimplifiedReturnModel {
		warnings = append(warnings, "未配置按资产类别收益假设，已使用组合/默认收益简化模型")
	}
	if depleted {
		warnings = append(warnings, fmt.Sprintf("资产在 %s（约 %.1f 岁）耗尽，累计缺口 %s", summary.DepletionMonth, summary.DepletionAge, depletionShortfall.String()))
	}
	if len(sched.warnings) > 0 {
		summary.FailureReasons = append(summary.FailureReasons, "data_warnings")
	}

	return &ScenarioResult{
		ScenarioCode: sc.Code,
		ScenarioName: sc.Name,
		InputHash:    InputHash(in),
		DataQuality:  dataQualityFromInput(in),
		Warnings:     warnings,
		Summary:      summary,
		Milestones:   buildMilestones(summary),
		MonthlyCurve: curve,
		Assumptions:  buildAssumptionSummary(in, sc, sched),
	}, nil
}

func statusFromPoint(code, name, date string, point, retPoint MonthPoint, months, retIdx int, depleted bool, depletionIdx int) StatusState {
	net := point.Income.Sub(point.Expense)
	sustainable := !depleted && point.LiquidAssets > 0
	if depleted && depletionIdx >= 0 && point.Month != "" {
		// 若耗尽发生在该日期之前，则判定不可持续
		// point.Month 由 base+idx 生成，直接通过 LiquidAssets 为 0 及 Depleted 判断
		if point.Depleted {
			sustainable = false
		}
	}
	st := StatusState{
		Code: code, Name: name, Date: date,
		MonthlyIncome: point.Income, MonthlyExpense: point.Expense, NetCashflow: net,
		LiquidAssets: point.LiquidAssets,
		Funded:       sustainable,
		Status:       "not_sustainable",
	}
	if sustainable {
		st.Status = "sustainable"
	}
	if point.Depleted {
		st.Note = "该日期已处于资产耗尽状态"
	} else if net < 0 {
		st.Note = "当月现金流为负，需由资产组合补贴"
	} else {
		st.Note = "当月现金流非负"
	}
	return st
}

func computeFIMetrics(in SimulationInput, sched *schedule, retPoint MonthPoint) FIMetrics {
	retIdx := sched.retIdx
	flow := sched.flows[retIdx]
	essentialMonthly := flow.recurringEssential
	swr := in.SafeWithdrawalRate
	if swr <= 0 {
		swr = DefaultSWR
	}
	swrTarget := essentialMonthly.MulRate(12).MulFactor(RateFactor(1.0 / swr))
	cashBufferTarget := essentialMonthly.MulDiv(int64(in.CashBufferMonths), 1)

	// 桥接缺口：完全退休到最晚一项经常性福利开始之间的必要支出 - 福利净额，折现到退休月
	bridgeEnd := retIdx
	hasBridge := false
	for _, bp := range sched.benefitPlans {
		if (bp.def.PayoutMode == PayoutMonthly || bp.def.PayoutMode == PayoutAnnual) && bp.availIdx > retIdx && bp.availIdx < sched.months {
			if bp.payoutGross > 0 {
				bridgeEnd = bp.availIdx
				hasBridge = true
			}
		}
	}
	bridgeTarget := Money(0)
	bridgeMonths := 0
	if hasBridge && bridgeEnd > retIdx {
		bridgeMonths = bridgeEnd - retIdx
		discountMonthly := 1.0 / math.Pow(1+DefaultBridgeDiscountRate, 1.0/12.0)
		for m := retIdx; m <= bridgeEnd && m < sched.months; m++ {
			need := sched.flows[m].recurringEssential
			benefit := sched.flows[m].benefitPayout
			short := need.Sub(benefit)
			if short <= 0 {
				continue
			}
			df := RateFactor(math.Pow(discountMonthly, float64(m-retIdx)))
			bridgeTarget = bridgeTarget.Add(short.MulFactor(df))
		}
	}

	// 一次性刚性支出准备金：退休后尚未单列 separate_goal 的必要一次性支出（退休时名义值）
	inflationFactorAtRet := RateFactor(math.Pow(1+sched.inflation, float64(retIdx)/12.0))
	oneOff := Money(0)
	oneOffCount := 0
	baseYM, _ := parseMonth(in.BaseDate)
	for _, ev := range in.Events {
		if ev.Direction != DirectionExpense || !ev.Essential || ev.Frequency != FreqOnce || ev.FundingSource == FundingSeparateGoal {
			continue
		}
		startYM, err := parseMonth(ev.StartDate)
		if err != nil {
			continue
		}
		idx := startYM - baseYM
		if idx < retIdx {
			continue
		}
		oneOff = oneOff.Add(ev.Amount.MulFactor(inflationFactorAtRet))
		oneOffCount++
	}

	total := swrTarget.Add(bridgeTarget).Add(cashBufferTarget).Add(oneOff)
	// 实际在计划完全退休月仍可作为流动本金的福利（已到期 lump_sum 等）
	liquidAtRet := retPoint.LiquidAssets
	lockedAtRet := retPoint.LockedAssets

	fm := FIMetrics{
		SwrTarget: swrTarget, BridgeTarget: bridgeTarget, CashBufferTarget: cashBufferTarget,
		OneOffReserve: oneOff, TotalFITarget: total,
		SwrTargetReal:                   swrTarget.RealValue(inflationFactorAtRet),
		BridgeTargetReal:                bridgeTarget.RealValue(inflationFactorAtRet),
		CashBufferTargetReal:            cashBufferTarget.RealValue(inflationFactorAtRet),
		OneOffReserveReal:               oneOff.RealValue(inflationFactorAtRet),
		TotalFITargetReal:               total.RealValue(inflationFactorAtRet),
		LiquidAssetsAtTargetDate:        liquidAtRet,
		LiquidAssetsAtTargetDateReal:    liquidAtRet.RealValue(inflationFactorAtRet),
		LockedAssetsAtTargetDate:        lockedAtRet,
		LockedAssetsAtTargetDateReal:    lockedAtRet.RealValue(inflationFactorAtRet),
		TargetDate:                      monthDate(baseYM + retIdx),
		EssentialMonthlyExpenseAtRetire: essentialMonthly,
		OneOffItemCount:                 oneOffCount,
		BridgeMonths:                    bridgeMonths,
		BridgeDiscountRate:              DefaultBridgeDiscountRate,
		StatusNotes: []string{
			"swr_target = 退休月经常性必要年支出 / safe_withdrawal_rate；不使用退休当年支出一刀切扣减养老金",
			"bridge_target = 完全退休至最晚经常性福利开始月之间的月度缺口现值（按 2% 年化折现）",
			"cash_buffer_target = 退休月必要月支出 × cash_buffer_months",
			"one_off_reserve = 退休后尚未单列到 Goals 的必要一次性支出（退休时名义值）",
			"locked_assets 不计入流动本金与 gap/funded_ratio",
		},
	}
	fm.Gap = liquidAtRet.Sub(total)
	if total > 0 {
		fm.FundedRatio = liquidAtRet.Float64() / total.Float64()
	} else {
		fm.FundedRatio = 1
	}
	if lockedAtRet > 0 {
		fm.StatusNotes = append(fm.StatusNotes, fmt.Sprintf("锁定资产 %s 单列展示，不计入立即可用本金", lockedAtRet.String()))
	}
	return fm
}

func buildMilestones(summary Summary) []Milestone {
	return []Milestone{
		{
			Code: TargetModeCareer, Name: "职业转轨",
			Date: summary.CareerTransition.Date, Status: summary.CareerTransition.Status,
			Funded: summary.CareerTransition.Funded, Assets: summary.CareerTransition.LiquidAssets,
			Target: summary.FIMetrics.TotalFITarget, Gap: summary.CareerTransition.LiquidAssets.Sub(summary.FIMetrics.TotalFITarget),
			Note: summary.CareerTransition.Note,
		},
		{
			Code: TargetModeSemi, Name: "半退休",
			Date: summary.SemiRetirement.Date, Status: summary.SemiRetirement.Status,
			Funded: summary.SemiRetirement.Funded, Assets: summary.SemiRetirement.LiquidAssets,
			Target: summary.FIMetrics.TotalFITarget, Gap: summary.SemiRetirement.LiquidAssets.Sub(summary.FIMetrics.TotalFITarget),
			Note: summary.SemiRetirement.Note,
		},
		{
			Code: TargetModeFullFI, Name: "完全财务独立",
			Date: summary.FullFI.Date, Status: summary.FullFI.Status,
			Funded: summary.FullFI.Funded, Assets: summary.FIMetrics.LiquidAssetsAtTargetDate,
			Target: summary.FIMetrics.TotalFITarget, Gap: summary.FIMetrics.Gap,
			Note: summary.FullFI.Note,
		},
	}
}

func buildAssumptionSummary(in SimulationInput, sc Scenario, sched *schedule) AssumptionSummary {
	inflation := in.BaseInflationRate
	if sc.InflationRate != nil {
		inflation = *sc.InflationRate
	}
	returns := make(map[string]float64, len(sched.scenarioReturn))
	for k, v := range sched.scenarioReturn {
		returns[k] = v
	}
	return AssumptionSummary{
		BaseDate: in.BaseDate, BirthDate: in.BirthDate, LifeExpectancyAge: in.LifeExpectancyAge,
		TargetMode: in.TargetMode, SafeWithdrawalRate: in.SafeWithdrawalRate,
		CashBufferMonths: in.CashBufferMonths, BaseInflationRate: in.BaseInflationRate,
		WithdrawalStrategy: in.WithdrawalStrategy, RebalanceStrategy: in.RebalanceStrategy,
		RebalanceThreshold: in.RebalanceThreshold, ReturnAssumptions: returns,
		ScenarioInflation: inflation, ScenarioName: sc.Name,
		SimplifiedReturnModel: in.SimplifiedReturnModel,
		BridgeDiscountRate:    DefaultBridgeDiscountRate,
		CashflowOrder: []string{
			"1_期初资产", "2_当月收入/福利到账/福利一次性释放", "3_当月生活/社保/保险/事件/负债支出",
			"4_净现金流入现金桶或按现金→固收→权益→其他顺序提款", "5_市场冲击后按资产类别计收益(含恢复期)",
			"6_按策略再平衡", "7_期末资产记录(名义与基准日不变价)",
		},
		Units: map[string]string{
			"amounts": "基准币种元，JSON 字符串保留 4 位小数（数据库 NUMERIC(20,4)）",
			"rates":   "小数（0.03=3%）", "dates": "YYYY-MM（输入兼容 YYYY-MM-DD，按月初归一）",
			"money_precision": "核心金额使用 1e-4 固定精度整数（int64 + 128 位中间值），不用 float64 做金额加减/提款",
		},
	}
}

func sumMoney(items []Money) Money {
	var s Money
	for _, v := range items {
		s = s.Add(v)
	}
	return s
}

var withdrawalOrder = []string{AssetCash, AssetFixedIncome, AssetEquity, AssetOther}

func withdrawOrdered(liquid *[]Money, need Money, classIdx map[string]int) Money {
	remaining := need
	for _, class := range withdrawalOrder {
		if remaining <= 0 {
			break
		}
		idx := classIdx[class]
		avail := (*liquid)[idx]
		if avail <= 0 {
			continue
		}
		take := MinMoney(avail, remaining)
		(*liquid)[idx] = avail.Sub(take)
		remaining = remaining.Sub(take)
	}
	return remaining
}

func rebalanceDue(in SimulationInput, liquid []Money, target []float64, m int) bool {
	switch in.RebalanceStrategy {
	case RebalanceNone:
		return false
	case RebalanceAnnual:
		return m > 0 && m%12 == 0
	case RebalanceThreshold:
		total := sumMoney(liquid)
		if total <= 0 {
			return false
		}
		for i := range liquid {
			cur := liquid[i].Float64() / total.Float64()
			if math.Abs(cur-target[i]) > in.RebalanceThreshold {
				return true
			}
		}
		return false
	}
	return false
}

func dataQualityFromInput(in SimulationInput) string {
	critical := 0
	warnings := 0
	for _, g := range in.DataGaps {
		if g.Severity == SeverityCritical {
			critical++
		} else if g.Severity == SeverityWarning {
			warnings++
		}
	}
	for _, s := range in.DataSources {
		if s.DataQuality == DataQualityPartial {
			warnings++
		} else if s.DataQuality == DataQualityMissing {
			critical++
		}
	}
	if critical > 0 {
		return DataQualityMissing
	}
	if warnings > 0 {
		return DataQualityPartial
	}
	for _, s := range in.DataSources {
		if s.DataQuality == DataQualityGood {
			continue
		}
		return DataQualityPartial
	}
	return DataQualityGood
}

// SimulatePlan 计算四情景确定性结果、蒙特卡洛、敏感性并执行风险门禁。
func SimulatePlan(ctx context.Context, in SimulationInput, opts Options) (*SimulationResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	normalized, err := normalizeInput(in)
	if err != nil {
		return nil, err
	}
	results := make([]ScenarioResult, 0, len(normalized.Scenarios))
	var baseResult *ScenarioResult
	var stressResult *ScenarioResult
	for _, sc := range normalized.Scenarios {
		scOpts := opts
		scOpts.IncludeCurve = opts.IncludeCurve
		res, err := simulateOne(ctx, normalized, sc, scOpts)
		if err != nil {
			return nil, err
		}
		if sc.Code == ScenarioBase {
			baseResult = res
		}
		if sc.Code == ScenarioStress {
			copyRes := *res
			stressResult = &copyRes
		}
		results = append(results, *res)
	}
	if baseResult == nil {
		// 理论上 normalizeInput 会合并内置情景；兜底取第一个
		baseResult = &results[0]
	}
	if stressResult == nil {
		// 若调用方移除了 stress 情景，则使用默认压力情景计算风险门禁
		var defStress Scenario
		for _, sc := range DefaultScenarios(normalized.BaseInflationRate) {
			if sc.Code == ScenarioStress {
				defStress = sc
			}
		}
		res, err := simulateOne(ctx, normalized, defStress, Options{IncludeCurve: false})
		if err != nil {
			return nil, err
		}
		stressResult = res
	}

	// 蒙特卡洛（默认在基准情景现金流/假设上随机化收益）
	var mc *MonteCarloResult
	if opts.IncludeMC && !opts.SkipMC {
		cfg := normalized.MonteCarlo
		if opts.MCConfig != nil {
			cfg = *opts.MCConfig
		}
		baseScenario := findScenario(normalized.Scenarios, baseResult.ScenarioCode)
		mcRes, err := RunMonteCarlo(ctx, normalized, baseScenario, baseResult, cfg)
		if err != nil {
			return nil, err
		}
		mc = mcRes
		baseResult.MonteCarlo = mc
	}

	// 风险门禁
	gate := computeRiskGate(normalized, baseResult, stressResult, mc)
	baseResult.Summary.RiskGate = gate
	baseResult.Summary.FailureReasons = append(baseResult.Summary.FailureReasons, gateFailureReasons(gate, baseResult, stressResult, mc)...)
	baseResult.Summary.FailureReasons = uniqueStrings(baseResult.Summary.FailureReasons)
	baseResult.Summary.FullFI.Funded = gate.Passed
	if gate.Passed {
		baseResult.Summary.FullFI.Status = "funded"
		baseResult.Summary.FullFI.Note = "通过确定性压力、现金缓冲、桥接、蒙特卡洛阈值与数据质量门禁（仅为该情景假设下达标，不构成保证）"
	} else {
		baseResult.Summary.FullFI.Status = "not_funded"
		baseResult.Summary.FullFI.Note = strings.Join(baseResult.Summary.FailureReasons, "；")
	}
	baseResult.Milestones = buildMilestones(baseResult.Summary)
	// 将压力/其他情景的 summary 也标注计划级风险门禁（文本说明为计划级）
	for i := range results {
		if results[i].ScenarioCode == baseResult.ScenarioCode {
			results[i] = *baseResult
		} else {
			results[i].Summary.RiskGate = gate
		}
	}

	// 敏感性（基于基准情景，纯参数比较，非交易建议）
	if !opts.SkipSensitivity {
		sens := computeSensitivity(ctx, normalized, baseResult, gate)
		baseResult.Sensitivity = sens
		// 同步 comparison 中 base 结果
		for i := range results {
			if results[i].ScenarioCode == baseResult.ScenarioCode {
				results[i] = *baseResult
			}
		}
	}

	// 组装总结果
	baseScenario := findScenario(normalized.Scenarios, baseResult.ScenarioCode)
	total := &SimulationResult{
		AsOf:              normalized.BaseDate,
		EngineVersion:     EngineVersion,
		AssumptionVersion: AssumptionVersion,
		InputHash:         InputHash(normalized),
		AssumptionHash:    assumptionHash(normalized, &baseScenario),
		ScenarioCode:      baseResult.ScenarioCode,
		ScenarioName:      baseResult.ScenarioName,
		DataSources:       normalized.DataSources,
		DataGaps:          normalized.DataGaps,
		DataQuality:       baseResult.DataQuality,
		Warnings:          baseResult.Warnings,
		Assumptions:       baseResult.Assumptions,
		Summary:           baseResult.Summary,
		MonthlyCurve:      baseResult.MonthlyCurve,
		Milestones:        baseResult.Milestones,
		MonteCarlo:        mc,
		Sensitivity:       baseResult.Sensitivity,
		Methods: []string{
			"确定性模型：月度步进、金额采用 1e-4 固定精度整数（128 位乘法），支出按名义增长并同步输出基准日不变价",
			"FI 门槛：SWR 目标 + 桥接缺口现值 + 现金缓冲 + 一次性刚性支出准备金；锁定资产单列不混入流动本金",
			"压力情景：市场冲击按资产类别作用于整个组合，默认权益 -40%，恢复期与支出/收入冲击可参数化",
			"蒙特卡洛：资产类别相关矩阵经 Cholesky 校验，固定种子可复现，有界 worker pool 并响应 context 取消",
			"结果仅在给定情景与假设下成立，不构成收益保证或退休保证；所有建议均为非交易性参数建议",
		},
	}
	if opts.IncludeCurve && len(results) > 0 {
		for i := range results {
			if results[i].ScenarioCode != baseResult.ScenarioCode && !opts.IncludeCurve {
				results[i].MonthlyCurve = nil
			}
		}
	}
	if opts.IncludeCurve {
		total.ScenarioComparison = results
	} else {
		// 对比仍返回摘要，不含月度曲线
		compact := make([]ScenarioResult, 0, len(results))
		for _, r := range results {
			r.MonthlyCurve = nil
			compact = append(compact, r)
		}
		total.ScenarioComparison = compact
	}
	return total, nil
}

func findScenario(list []Scenario, code string) Scenario {
	for _, sc := range list {
		if sc.Code == code {
			return sc
		}
	}
	return list[0]
}

func computeRiskGate(in SimulationInput, base, stress *ScenarioResult, mc *MonteCarloResult) RiskGateResult {
	checks := make([]RiskCheck, 0, 6)
	criticalGaps := 0
	for _, g := range in.DataGaps {
		if g.Severity == SeverityCritical {
			criticalGaps++
		}
	}
	for _, s := range in.DataSources {
		if s.DataQuality == DataQualityMissing {
			criticalGaps++
		}
	}
	// 1 压力情景不耗尽
	stressPassed := stress != nil && !stress.Summary.Depleted
	stressActual := "未耗尽"
	if stress != nil && stress.Summary.Depleted {
		stressActual = "耗尽于 " + stress.Summary.DepletionMonth
	}
	checks = append(checks, RiskCheck{
		Code: "stress_not_depleted", Label: "确定性压力情景不耗尽",
		Passed: stressPassed, Actual: stressActual, Required: "压力情景全周期不耗尽",
		Message: chooseMsg(stressPassed, "压力情景下组合未耗尽", "压力情景下组合提前耗尽：需降低支出/延迟退休/提高储蓄或调整配置"),
	})
	// 2 现金缓冲：退休时流动本金 >= 现金缓冲目标（保守按整体流动本金）
	fi := base.Summary.FIMetrics
	cashPassed := fi.LiquidAssetsAtTargetDate >= fi.CashBufferTarget
	checks = append(checks, RiskCheck{
		Code: "cash_buffer", Label: "现金缓冲达标",
		Passed: cashPassed, Actual: fmt.Sprintf("退休时流动本金 %s", fi.LiquidAssetsAtTargetDate.String()),
		Required: fmt.Sprintf(">= 现金缓冲目标 %s（%d 个月必要支出）", fi.CashBufferTarget.String(), in.CashBufferMonths),
		Message:  chooseMsg(cashPassed, "流动本金覆盖现金缓冲目标", "退休时流动本金不足以覆盖现金缓冲目标"),
	})
	// 3 桥接期资金达标
	bridgePassed := fi.LiquidAssetsAtTargetDate >= fi.BridgeTarget
	checks = append(checks, RiskCheck{
		Code: "bridge_funding", Label: "桥接期资金达标",
		Passed: bridgePassed, Actual: fmt.Sprintf("退休时流动本金 %s", fi.LiquidAssetsAtTargetDate.String()),
		Required: fmt.Sprintf(">= 桥接缺口现值 %s（%d 个月折现）", fi.BridgeTarget.String(), fi.BridgeMonths),
		Message:  chooseMsg(bridgePassed, "流动本金覆盖养老金/年金开始前的桥接缺口", "桥接期资金不足，需增加退休前储备或延迟完全退休"),
	})
	// 4 蒙特卡洛成功率
	mcPassed := false
	mcActual := "未执行"
	threshold := in.MCSuccessThreshold
	if threshold <= 0 {
		threshold = DefaultMCSuccessThreshold
	}
	if mc != nil && mc.Enabled {
		gateThreshold := threshold
		if mc.SuccessThreshold > 0 {
			gateThreshold = mc.SuccessThreshold
		}
		threshold = gateThreshold
		mcPassed = mc.SuccessRate >= gateThreshold
		mcActual = fmt.Sprintf("%.2f%% (%d paths, seed=%d)", mc.SuccessRate*100, mc.Paths, mc.Seed)
	}
	checks = append(checks, RiskCheck{
		Code: "monte_carlo_success", Label: "蒙特卡洛成功率达标",
		Passed: mcPassed, Actual: mcActual,
		Required: fmt.Sprintf(">= %.1f%%（模型阈值，非保证）", threshold*100),
		Message:  chooseMsg(mcPassed, "蒙特卡洛成功率高于配置阈值", "蒙特卡洛成功率未达标或未运行；请调整参数/配置 Monte Carlo"),
	})
	// 5 无关键数据缺口
	gapPassed := criticalGaps == 0
	checks = append(checks, RiskCheck{
		Code: "no_critical_data_gap", Label: "无关键数据缺口",
		Passed: gapPassed, Actual: fmt.Sprintf("关键缺口 %d", criticalGaps), Required: "0",
		Message: chooseMsg(gapPassed, "数据质量无关键缺口", "存在关键数据缺口（缺失汇率/估值/账户等），需先补齐"),
	})
	// 6 基准本身不耗尽
	basePassed := base != nil && !base.Summary.Depleted
	checks = append(checks, RiskCheck{
		Code: "base_not_depleted", Label: "基准情景不耗尽",
		Passed: basePassed, Actual: chooseMsg(basePassed, "未耗尽", "耗尽于 "+safeDepletion(base)),
		Required: "全周期不耗尽",
		Message:  chooseMsg(basePassed, "基准情景下组合可覆盖现金流", "基准情景下组合提前耗尽"),
	})
	passed := true
	for _, c := range checks {
		if !c.Passed {
			passed = false
		}
	}
	summary := "全部风险门禁通过（仅代表该情景/假设下达标，不构成保证）"
	if !passed {
		summary = "风险门禁未通过：存在未达标项，详见 checks"
	}
	return RiskGateResult{Passed: passed, Checks: checks, Summary: summary, CriticalDataGapCount: criticalGaps}
}

func safeDepletion(r *ScenarioResult) string {
	if r == nil {
		return "-"
	}
	if r.Summary.DepletionMonth == "" {
		return "-"
	}
	return r.Summary.DepletionMonth
}

func chooseMsg(ok bool, a, b string) string {
	if ok {
		return a
	}
	return b
}

func gateFailureReasons(gate RiskGateResult, base, stress *ScenarioResult, mc *MonteCarloResult) []string {
	var out []string
	for _, c := range gate.Checks {
		if c.Passed {
			continue
		}
		switch c.Code {
		case "stress_not_depleted":
			out = append(out, "stress_depleted")
		case "cash_buffer":
			out = append(out, "cash_buffer_below_target")
		case "bridge_funding":
			out = append(out, "bridge_funding_below_target")
		case "monte_carlo_success":
			if mc == nil {
				out = append(out, "monte_carlo_not_run")
			} else {
				out = append(out, "monte_carlo_success_below_threshold")
			}
		case "no_critical_data_gap":
			out = append(out, "critical_data_gap")
		case "base_not_depleted":
			out = append(out, "base_depleted")
		}
	}
	return out
}

func uniqueStrings(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func cloneInput(in SimulationInput) SimulationInput {
	b, _ := json.Marshal(in)
	var out SimulationInput
	_ = json.Unmarshal(b, &out)
	return out
}

func computeSensitivity(ctx context.Context, in SimulationInput, base *ScenarioResult, gate RiskGateResult) []SensitivityItem {
	baseGap := base.Summary.FIMetrics.Gap
	baseRatio := base.Summary.FIMetrics.FundedRatio
	baseScenario := findScenario(in.Scenarios, base.ScenarioCode)
	items := make([]SensitivityItem, 0, 6)

	run := func(param, label, change, rec string, mutate func(copyIn *SimulationInput, sc *Scenario)) {
		if ctx.Err() != nil {
			return
		}
		cp := cloneInput(in)
		sc := baseScenario
		// 深拷贝情景 returns/overrides
		if sc.ReturnAssumptions != nil {
			m := make(map[string]float64, len(sc.ReturnAssumptions))
			for k, v := range sc.ReturnAssumptions {
				m[k] = v
			}
			sc.ReturnAssumptions = m
		}
		if sc.InflationRate != nil {
			v := *sc.InflationRate
			sc.InflationRate = &v
		}
		mutate(&cp, &sc)
		res, err := simulateOne(context.Background(), cp, sc, Options{IncludeCurve: false})
		if err != nil {
			return
		}
		impact := res.Summary.FIMetrics.Gap.Sub(baseGap)
		item := SensitivityItem{
			Parameter: param, Label: label, Change: change,
			ImpactOnGap: impact, ImpactOnFundedRatio: res.Summary.FIMetrics.FundedRatio - baseRatio,
			AssetsAtRetirement: res.Summary.LiquidAssetsAtRetirement, Depleted: res.Summary.Depleted,
		}
		if impact > 0 {
			item.Recommendation = rec
		} else {
			item.Recommendation = "影响有限或为负，建议结合自身约束评估"
		}
		items = append(items, item)
	}

	run("expenses", "必要/可选支出下降 10%", "expense_multiplier × 0.9",
		"压缩支出可改善 FI 缺口，是最直接的非交易性杠杆",
		func(cp *SimulationInput, sc *Scenario) {
			mult := sc.ExpenseMultiplier
			if mult == 0 {
				mult = 1
			}
			sc.ExpenseMultiplier = mult * 0.9
		})
	run("income", "劳动/副业收入提高 10%", "stage income × 1.1",
		"提高收入/延长高收入阶段可改善缺口（full_fi 目标仍不依赖副业）",
		func(cp *SimulationInput, sc *Scenario) {
			for i := range cp.Stages {
				cp.Stages[i].MonthlyEmploymentIncome = cp.Stages[i].MonthlyEmploymentIncome.MulRate(1.1)
				cp.Stages[i].MonthlySideIncome = cp.Stages[i].MonthlySideIncome.MulRate(1.1)
			}
		})
	run("equity_return", "权益类年化收益 +1%", "return_assumptions.equity +0.01",
		"提高权益假设可改善缺口但会提高波动与顺序风险，应通过蒙特卡洛验证",
		func(cp *SimulationInput, sc *Scenario) {
			if sc.ReturnAssumptions == nil {
				sc.ReturnAssumptions = DefaultReturnAssumptions()
			}
			sc.ReturnAssumptions[AssetEquity] += 0.01
		})
	run("inflation", "通胀下降 1%", "inflation_rate -0.01",
		"更低通胀假设改善实际缺口，但不应基于乐观假设做承诺",
		func(cp *SimulationInput, sc *Scenario) {
			cur := cp.BaseInflationRate
			if sc.InflationRate != nil {
				cur = *sc.InflationRate
			}
			v := cur - 0.01
			if v < -0.05 {
				v = -0.05
			}
			sc.InflationRate = &v
		})
	run("safe_withdrawal", "安全提取率 +0.5%", "safe_withdrawal_rate +0.005",
		"提高 SWR 会降低 FI 目标但增加长寿/顺序风险；40 年退休期应谨慎",
		func(cp *SimulationInput, sc *Scenario) {
			cp.SafeWithdrawalRate += 0.005
			if cp.SafeWithdrawalRate > 0.20 {
				cp.SafeWithdrawalRate = 0.20
			}
		})
	run("cash_buffer", "现金缓冲减少 3 个月", "cash_buffer_months -3",
		"降低现金缓冲会减少目标但削弱短期抗风险能力",
		func(cp *SimulationInput, sc *Scenario) {
			if cp.CashBufferMonths > 3 {
				cp.CashBufferMonths -= 3
			}
		})
	sort.SliceStable(items, func(i, j int) bool { return items[i].ImpactOnGap > items[j].ImpactOnGap })
	for i := range items {
		if items[i].ImpactOnGap > 0 {
			items[i].Recommendation = "优先评估：" + items[i].Recommendation
		}
	}
	return items
}

// helper for tests / callers that need a stable "as of" string.
func Today() string { return time.Now().UTC().Format("2006-01-02") }
