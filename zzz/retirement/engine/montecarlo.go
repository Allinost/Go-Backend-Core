package engine

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"runtime"
	"sort"
	"sync"
	"time"
)

type mcPathResult struct {
	retAssets    Money
	endingAssets Money
	maxDrawdown  float64
	depletionIdx int
	depleted     bool
}

// RunMonteCarlo 在基准情景的月度现金流上，按资产类别随机化收益。
func RunMonteCarlo(ctx context.Context, in SimulationInput, base Scenario, baseResult *ScenarioResult, cfg MonteCarloConfig) (*MonteCarloResult, error) {
	if !cfg.Enabled {
		return nil, nil
	}
	if cfg.Paths <= 0 {
		return nil, newErr(CodeInvalidRate, "monte_carlo.paths 必须大于 0", "")
	}
	if cfg.Paths > 100000 {
		return nil, newErr(CodeInvalidRate, "monte_carlo.paths 不能超过 100000", fmt.Sprintf("%d", cfg.Paths))
	}
	classes := cfg.AssetClasses
	if len(classes) == 0 {
		classes = append([]string(nil), DefaultAssetClasses...)
	}
	n := len(classes)
	if len(cfg.Correlation) != n {
		return nil, newErr(CodeInvalidCorrelation, "相关系数矩阵维度与资产类别数量不一致", fmt.Sprintf("matrix=%d classes=%d", len(cfg.Correlation), n))
	}
	chol, err := choleskyCorrelation(cfg.Correlation)
	if err != nil {
		return nil, err
	}
	expected := make([]float64, n)
	vol := make([]float64, n)
	for i, class := range classes {
		er, ok := cfg.ExpectedReturn[class]
		if !ok {
			er = 0.03
		}
		v, ok := cfg.Volatility[class]
		if !ok {
			v = 0.1
		}
		if !validRate(er, -0.5, 0.5) {
			return nil, newErr(CodeInvalidRate, "monte_carlo 期望收益超出范围", class)
		}
		if !validRate(v, 0, 1) {
			return nil, newErr(CodeInvalidRate, "monte_carlo 波动率超出范围", class)
		}
		expected[i] = er / 12.0
		vol[i] = v / math.Sqrt(12.0)
	}

	sched, err := buildSchedule(in, base, Options{})
	if err != nil {
		return nil, err
	}
	baseYM, _ := parseMonth(in.BaseDate)
	birthYM, _ := parseMonth(in.BirthDate)
	classIdx := map[string]int{AssetCash: 0, AssetFixedIncome: 1, AssetEquity: 2, AssetRealEstate: 3, AssetOther: 4}
	initial := make([]Money, 5)
	for _, b := range in.AssetBuckets {
		if !b.Liquid {
			continue
		}
		idx, ok := classIdx[b.AssetClass]
		if !ok {
			idx = 4
		}
		initial[idx] = initial[idx].Add(b.Amount)
	}
	// 随机收益按 classes 维度映射到固定 5 桶
	classPos := make([]int, 5)
	for i := range classPos {
		classPos[i] = -1
	}
	for i, c := range classes {
		if idx, ok := classIdx[stringsLower(c)]; ok {
			classPos[idx] = i
		}
	}
	// 没有配置随机参数的桶使用基准 return assumptions 的确定性收益
	detReturn := make([]int64, 5)
	for i, c := range DefaultAssetClasses {
		r := sched.scenarioReturn[c]
		detReturn[i] = MonthlyFactor(r)
	}

	// 预生成确定性的月度现金流数组，path 内循环避免 map/反射
	months := sched.months
	income := make([]Money, months)
	expense := make([]Money, months)
	release := sched.release
	runwayLimit := make([]Money, months)
	for m := 0; m < months; m++ {
		f := sched.flows[m]
		income[m] = f.employmentIncome.Add(f.sideIncome).Add(f.otherIncome).Add(f.benefitPayout)
		expense[m] = f.essentialExpense.Add(f.optionalExpense)
		if in.WithdrawalStrategy == WithdrawalGuardrail && f.recurringEssential > 0 {
			runwayLimit[m] = f.recurringEssential.MulDiv(36, 1)
		}
	}
	shockIdx := sched.shockIdx
	shockFactor := RateFactor(1 + sched.scenario.MarketShockPercent)
	shockClasses := sched.shockClasses
	start := time.Now()
	paths := cfg.Paths
	seed := cfg.Seed
	if seed == 0 {
		seed = DefaultMCSeed
	}
	if cfg.SuccessThreshold == 0 {
		cfg.SuccessThreshold = in.MCSuccessThreshold
		if cfg.SuccessThreshold == 0 {
			cfg.SuccessThreshold = DefaultMCSuccessThreshold
		}
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	results := make([]mcPathResult, paths)
	workers := runtime.NumCPU()
	if workers > 8 {
		workers = 8
	}
	if workers < 1 {
		workers = 1
	}
	if workers > paths {
		workers = paths
	}
	jobs := make(chan int)
	var wg sync.WaitGroup
	var firstErr error
	var errOnce sync.Once
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				if ctx.Err() != nil {
					return
				}
				r := runMCPath(idx, seed, months, initial, classPos, expected, vol, chol, detReturn, income, expense, release, runwayLimit, in.WithdrawalStrategy == WithdrawalGuardrail, sched.retIdx, sched.shockIdx, shockFactor, shockClasses)
				results[idx] = r
			}
		}()
	}
	// 喂任务并在 context 取消时及时停止
	feedErr := func() error {
		defer close(jobs)
		for i := 0; i < paths; i++ {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case jobs <- i:
			}
			if i%64 == 0 && ctx.Err() != nil {
				return ctx.Err()
			}
		}
		return nil
	}()
	if feedErr != nil {
		errOnce.Do(func() { firstErr = feedErr })
		cancel()
	}
	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	_ = shockIdx

	// 聚合统计
	retAssets := make([]Money, paths)
	ending := make([]Money, paths)
	drawdowns := make([]float64, paths)
	success := 0
	ageBuckets := map[int]int{}
	for i, r := range results {
		retAssets[i] = r.retAssets
		ending[i] = r.endingAssets
		drawdowns[i] = r.maxDrawdown
		if !r.depleted {
			success++
		} else {
			ageMonths := (baseYM + r.depletionIdx) - birthYM
			age := float64(ageMonths) / 12.0
			bucket := int(age/10) * 10
			if bucket < 50 {
				bucket = 50
			}
			if bucket > 90 {
				bucket = 90
			}
			ageBuckets[bucket]++
		}
	}
	sort.Slice(retAssets, func(i, j int) bool { return retAssets[i] < retAssets[j] })
	sort.Slice(ending, func(i, j int) bool { return ending[i] < ending[j] })
	sort.Float64s(drawdowns)
	dist := make([]MonteCarloBucket, 0, 6)
	labels := map[int]string{50: "<60 岁", 60: "60–69 岁", 70: "70–79 岁", 80: "80–89 岁", 90: "90+ 岁"}
	for _, b := range []int{50, 60, 70, 80, 90} {
		dist = append(dist, MonteCarloBucket{Label: labels[b], Count: ageBuckets[b]})
	}
	warnings := []string{"成功率仅为给定假设/相关性/参数下的模型结果，不构成收益或退休保证"}
	if len(ageBuckets) == 0 {
		warnings = append(warnings, "所有 path 均未耗尽资产，请关注尾部风险与参数假设是否过于乐观")
	}
	return &MonteCarloResult{
		Enabled: true, Paths: paths, Seed: seed,
		SuccessRate:         float64(success) / float64(paths),
		SuccessThreshold:    cfg.SuccessThreshold,
		RetirementAssetsP10: percentileMoney(retAssets, 0.10),
		RetirementAssetsP50: percentileMoney(retAssets, 0.50),
		RetirementAssetsP90: percentileMoney(retAssets, 0.90),
		EndingAssetsP10:     percentileMoney(ending, 0.10),
		EndingAssetsP50:     percentileMoney(ending, 0.50),
		EndingAssetsP90:     percentileMoney(ending, 0.90),
		MaxDrawdownP10:      percentileFloat(drawdowns, 0.10),
		MaxDrawdownP50:      percentileFloat(drawdowns, 0.50),
		MaxDrawdownP90:      percentileFloat(drawdowns, 0.90),
		DepletionAgeDist:    dist,
		Warnings:            warnings,
		ElapsedMS:           time.Since(start).Milliseconds(),
		CorrelationStatus:   "valid",
	}, nil
}

func stringsLower(s string) string {
	b := []byte(s)
	for i := range b {
		if b[i] >= 'A' && b[i] <= 'Z' {
			b[i] += 'a' - 'A'
		}
	}
	return string(b)
}

func choleskyCorrelation(corr [][]float64) ([][]float64, error) {
	n := len(corr)
	L := make([][]float64, n)
	for i := 0; i < n; i++ {
		if len(corr[i]) != n {
			return nil, newErr(CodeInvalidCorrelation, "相关系数矩阵不是方阵", fmt.Sprintf("row=%d", i))
		}
		L[i] = make([]float64, n)
	}
	for i := 0; i < n; i++ {
		for j := 0; j < n; j++ {
			if math.IsNaN(corr[i][j]) || math.IsInf(corr[i][j], 0) || corr[i][j] < -1.0001 || corr[i][j] > 1.0001 {
				return nil, newErr(CodeInvalidCorrelation, "相关系数超出 [-1,1]", fmt.Sprintf("i=%d j=%d", i, j))
			}
			if math.Abs(corr[i][j]-corr[j][i]) > 1e-4 {
				return nil, newErr(CodeInvalidCorrelation, "相关系数矩阵不对称", fmt.Sprintf("i=%d j=%d", i, j))
			}
		}
		if math.Abs(corr[i][i]-1) > 1e-4 {
			return nil, newErr(CodeInvalidCorrelation, "相关系数矩阵对角线必须为 1", fmt.Sprintf("i=%d diag=%v", i, corr[i][i]))
		}
	}
	for i := 0; i < n; i++ {
		for j := 0; j <= i; j++ {
			sum := corr[i][j]
			for k := 0; k < j; k++ {
				sum -= L[i][k] * L[j][k]
			}
			if i == j {
				if sum <= 1e-9 {
					return nil, newErr(CodeInvalidCorrelation, "相关系数矩阵非半正定（Cholesky 失败）", fmt.Sprintf("第 %d 阶主元=%v", i, sum))
				}
				L[i][j] = math.Sqrt(sum)
			} else {
				L[i][j] = sum / L[j][j]
			}
		}
	}
	return L, nil
}

func runMCPath(
	pathIdx int, seed int64, months int, initial []Money,
	classPos []int, expected, vol []float64, chol [][]float64, detReturn []int64,
	income, expense, release, runwayLimit []Money, guardrail bool,
	retIdx int, shockIdx int, shockFactor int64, shockClasses map[string]bool,
) mcPathResult {
	rng := rand.New(rand.NewSource(seed + int64(pathIdx)*1000003)) // #nosec G404 -- deterministic Monte Carlo simulation PRNG
	var liq [5]Money
	copy(liq[:], initial)
	n := len(expected)
	z := make([]float64, n)
	cz := make([]float64, n)
	depleted := false
	depletionIdx := -1
	var peak Money
	maxDrawdown := 0.0
	var retAssets Money
	retRecorded := false
	withdrawalIdx := [4]int{0, 1, 2, 4}
	shockAffectedAll := shockClasses["all"]
	for m := 0; m < months; m++ {
		// 步骤2：收入/福利到账，现金桶先接收全部流入
		liq[0] = liq[0].Add(income[m]).Add(release[m])
		// 步骤3：支出（guardrail 在资产低于 36 个月必要支出时削减 10%）
		exp := expense[m]
		if guardrail && runwayLimit[m] > 0 {
			opening := liq[0] + liq[1] + liq[2] + liq[3] + liq[4]
			if opening < runwayLimit[m] {
				exp = exp.MulRate(0.90)
			}
		}
		remaining := exp
		for _, idx := range withdrawalIdx {
			if remaining <= 0 {
				break
			}
			if liq[idx] <= 0 {
				continue
			}
			take := MinMoney(liq[idx], remaining)
			liq[idx] = liq[idx].Sub(take)
			remaining = remaining.Sub(take)
		}
		if remaining > 0 && !depleted {
			depleted = true
			depletionIdx = m
		}
		// 步骤5：生成相关正态冲击并按资产类别计收益（先冲击后计收益）
		for i := 0; i < n; i++ {
			z[i] = rng.NormFloat64()
		}
		for i := 0; i < n; i++ {
			sum := 0.0
			for k := 0; k <= i; k++ {
				sum += chol[i][k] * z[k]
			}
			cz[i] = sum
		}
		for i := 0; i < 5; i++ {
			if liq[i] == 0 {
				continue
			}
			if m == shockIdx && (shockAffectedAll || shockClasses[DefaultAssetClasses[i]]) {
				liq[i] = liq[i].MulFactor(shockFactor)
			}
			pos := classPos[i]
			if pos >= 0 {
				ret := expected[pos] + vol[pos]*cz[pos]
				if ret < -0.95 {
					ret = -0.95
				}
				liq[i] = liq[i].MulFactor(RateFactor(1 + ret))
			} else {
				liq[i] = liq[i].MulFactor(detReturn[i])
			}
		}
		// drawdown
		total := liq[0] + liq[1] + liq[2] + liq[3] + liq[4]
		if total > peak {
			peak = total
		} else if peak > 0 {
			dd := float64(peak-total) / float64(peak)
			if dd > maxDrawdown {
				maxDrawdown = dd
			}
		}
		if m == retIdx && !retRecorded {
			retAssets = total
			retRecorded = true
		}
	}
	if !retRecorded {
		retAssets = liq[0] + liq[1] + liq[2] + liq[3] + liq[4]
	}
	ending := liq[0] + liq[1] + liq[2] + liq[3] + liq[4]
	return mcPathResult{retAssets: retAssets, endingAssets: ending, maxDrawdown: maxDrawdown, depletionIdx: depletionIdx, depleted: depleted}
}

func percentileMoney(sorted []Money, q float64) Money {
	if len(sorted) == 0 {
		return 0
	}
	idx := int(math.Round(q * float64(len(sorted)-1)))
	if idx < 0 {
		idx = 0
	}
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return sorted[idx]
}

func percentileFloat(sorted []float64, q float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	idx := int(math.Round(q * float64(len(sorted)-1)))
	if idx < 0 {
		idx = 0
	}
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return sorted[idx]
}
