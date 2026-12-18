package engine

import (
	"context"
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
		StartDate: "2026-01",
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

func TestMonteCarlo10000Paths100YearsPerformance(t *testing.T) {
	if testing.Short() {
		t.Skip("short")
	}
	in := longHorizonInput()
	baseRes, err := SimulatePlan(context.Background(), in, Options{IncludeMC: false, SkipSensitivity: true})
	require.NoError(t, err)
	cfg := in.MonteCarlo
	cfg.Paths = 10000
	start := time.Now()
	res, err := RunMonteCarlo(context.Background(), in, in.Scenarios[1], &baseRes.ScenarioComparison[1], cfg)
	require.NoError(t, err)
	elapsed := time.Since(start)
	require.NotNil(t, res)
	require.Equal(t, 10000, res.Paths)
	t.Logf("10000 paths x ~100 years elapsed=%v", elapsed)
}
