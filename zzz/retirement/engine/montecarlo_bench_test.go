package engine

import (
	"context"
	"runtime"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func longHorizonInput() SimulationInput {
	in := baseInput()
	in.BirthDate = "2010-01"
	in.LifeExpectancyAge = 116 // 基准日 2026-01 起约 100 年（1200 个月）
	in.PlannedTransitionDate = "2026-01"
	in.PlannedFullRetirementDate = "2026-01"
	in.Stages = []Stage{{
		StageType: StageFullRetire, Name: "长期退休",
		StartDate:            "2026-01",
		MonthlyLivingExpense: MustMoney("5000"), WorkRequired: false,
	}}
	in.AssetBuckets = []AssetBucket{
		{AssetClass: AssetCash, Amount: MustMoney("200000"), Liquid: true, TargetWeight: 0.1},
		{AssetClass: AssetFixedIncome, Amount: MustMoney("800000"), Liquid: true, TargetWeight: 0.3},
		{AssetClass: AssetEquity, Amount: MustMoney("3000000"), Liquid: true, TargetWeight: 0.6},
	}
	in.Scenarios = DefaultScenarios(0.03)
	in.MonteCarlo = DefaultMonteCarloConfig()
	return in
}

func BenchmarkMonteCarlo10000Paths100Years(b *testing.B) {
	in := longHorizonInput()
	baseRes, err := SimulatePlan(context.Background(), in, Options{IncludeMC: false, SkipSensitivity: true})
	require.NoError(b, err)
	baseSc := in.Scenarios[1]
	cfg := in.MonteCarlo
	cfg.Paths = 10000

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res, err := RunMonteCarlo(context.Background(), in, baseSc, &baseRes.ScenarioComparison[1], cfg)
		if err != nil {
			b.Fatal(err)
		}
		_ = res
	}
}

func BenchmarkSimulatePlan100Years4Scenarios(b *testing.B) {
	in := longHorizonInput()
	opts := Options{IncludeCurve: true, IncludeMC: false, SkipSensitivity: true}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res, err := SimulatePlan(context.Background(), in, opts)
		if err != nil {
			b.Fatal(err)
		}
		_ = res
	}
}

func TestMonteCarlo10000Paths100YearsPerformance(t *testing.T) {
	if testing.Short() {
		t.Skip("short")
	}
	if raceDetectorEnabled {
		t.Skip("performance threshold skipped under -race; functional correctness covered by other tests")
	}
	in := longHorizonInput()
	baseRes, err := SimulatePlan(context.Background(), in, Options{IncludeMC: false, SkipSensitivity: true})
	require.NoError(t, err)
	cfg := in.MonteCarlo
	cfg.Paths = 10000
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	start := time.Now()
	res, err := RunMonteCarlo(context.Background(), in, in.Scenarios[1], &baseRes.ScenarioComparison[1], cfg)
	require.NoError(t, err)
	elapsed := time.Since(start)
	runtime.ReadMemStats(&after)
	allocated := uint64(0)
	if after.TotalAlloc > before.TotalAlloc {
		allocated = after.TotalAlloc - before.TotalAlloc
	}
	require.NotNil(t, res)
	require.Equal(t, 10000, res.Paths)
	require.Less(t, elapsed, 2*time.Second, "MC 10000 paths × 100 years should stay under p95 target in local verification")
	require.Less(t, allocated, uint64(256*1024*1024), "MC 10000 paths × 100 years total allocation should stay under 256MB")
	t.Logf("10000 paths x ~100 years elapsed=%v total_alloc=%d bytes", elapsed, allocated)
}

func TestSimulatePlan100Years4ScenariosPerformance(t *testing.T) {
	if testing.Short() {
		t.Skip("short")
	}
	if raceDetectorEnabled {
		t.Skip("performance threshold skipped under -race; functional correctness covered by other tests")
	}
	in := longHorizonInput()
	opts := Options{IncludeCurve: true, IncludeMC: false, SkipSensitivity: true}
	// 预热后取 5 次样本，按第 5 个（p95）判断单次确定性 4 情景模拟目标 <100ms。
	res, err := SimulatePlan(context.Background(), in, opts)
	require.NoError(t, err)
	require.Len(t, res.ScenarioComparison, 4)
	require.NotEmpty(t, res.MonthlyCurve)
	durations := make([]time.Duration, 5)
	for i := range durations {
		start := time.Now()
		res, err = SimulatePlan(context.Background(), in, opts)
		durations[i] = time.Since(start)
		require.NoError(t, err)
	}
	sort.Slice(durations, func(i, j int) bool { return durations[i] < durations[j] })
	p95 := durations[len(durations)-1]
	require.Less(t, p95, 100*time.Millisecond, "deterministic 100-year 4-scenario simulation p95 should be under 100ms")
	t.Logf("deterministic ~100 years x 4 scenarios p95=%v samples=%v", p95, durations)
}

func TestMonteCarloConcurrentDeterminism(t *testing.T) {
	in := longHorizonInput()
	baseRes, err := SimulatePlan(context.Background(), in, Options{IncludeMC: false, SkipSensitivity: true})
	require.NoError(t, err)
	baseSc := in.Scenarios[1]
	cfg := in.MonteCarlo
	cfg.Paths = 64
	cfg.Seed = 424242

	want, err := RunMonteCarlo(context.Background(), in, baseSc, &baseRes.ScenarioComparison[1], cfg)
	require.NoError(t, err)

	const workers = 4
	results := make([]*MonteCarloResult, workers)
	errs := make([]error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			results[idx], errs[idx] = RunMonteCarlo(context.Background(), in, baseSc, &baseRes.ScenarioComparison[1], cfg)
		}(i)
	}
	wg.Wait()
	for i := 0; i < workers; i++ {
		require.NoError(t, errs[i])
		require.NotNil(t, results[i])
		require.Equal(t, want.SuccessRate, results[i].SuccessRate)
		require.Equal(t, want.RetirementAssetsP10, results[i].RetirementAssetsP10)
		require.Equal(t, want.RetirementAssetsP50, results[i].RetirementAssetsP50)
		require.Equal(t, want.RetirementAssetsP90, results[i].RetirementAssetsP90)
		require.Equal(t, want.EndingAssetsP50, results[i].EndingAssetsP50)
		require.Equal(t, want.MaxDrawdownP50, results[i].MaxDrawdownP50)
		require.Equal(t, want.SuccessThreshold, results[i].SuccessThreshold)
	}
}
