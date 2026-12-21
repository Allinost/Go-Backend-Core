package retirement

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/zzz/retirement/engine"
)

func TestSimulateForExportRunsMonteCarloRiskGate(t *testing.T) {
	ctx := context.Background()
	override := engine.MustMoney("1000000")
	detail := &PlanDetail{
		Plan: Plan{
			ID: 1, Name: "导出风险门禁测试", BaseDate: "2026-01-01", BirthDate: "1976-01",
			LifeExpectancyAge: 51, BaseCurrency: "CNY", TargetMode: engine.TargetModeFullFI,
			PlannedTransitionDate: "2026-01", PlannedFullRetirementDate: "2026-01",
			SafeWithdrawalRate: 0.03, CashBufferMonths: 18, BaseInflationRate: 0.03,
			HousingMode: "rent", ChildPlan: "none", MCSuccessThreshold: 0.9,
			WithdrawalStrategy: engine.WithdrawalFixedReal, RebalanceStrategy: engine.RebalanceAnnual,
			RebalanceThreshold: engine.DefaultRebalanceThreshold,
		},
		Stages: []engine.Stage{{
			StageType: engine.StageFullRetire, Name: "退休", StartDate: "2026-01",
			MonthlyLivingExpense: engine.MustMoney("1000"), WorkRequired: false,
		}},
		AssetLinks: []engine.AssetLink{{
			AccountKind: "manual", AccountID: "cash", SharePercent: 1,
			LiquidityClass: "liquid", IncludeInRetirementPrincipal: true,
			AssetClass: engine.AssetCash, OverrideValue: &override, Currency: "CNY",
		}},
	}
	svc := NewService(nil)
	res, err := svc.simulateForExport(ctx, detail, AccessScope{UserID: 7})
	require.NoError(t, err)
	require.NotNil(t, res.MonteCarlo)
	require.Equal(t, 10000, res.MonteCarlo.Paths)

	var mcCheck *engine.RiskCheck
	for i := range res.Summary.RiskGate.Checks {
		if res.Summary.RiskGate.Checks[i].Code == "monte_carlo_success" {
			mcCheck = &res.Summary.RiskGate.Checks[i]
			break
		}
	}
	require.NotNil(t, mcCheck)
	require.NotEqual(t, "未执行", mcCheck.Actual)
	require.True(t, mcCheck.Passed)
	require.True(t, res.Summary.RiskGate.Passed)
	require.Contains(t, mcCheck.Actual, "paths")

	// 导出结果与后续 run 的 stale 判定使用同一稳定输入哈希
	in, _, err := svc.BuildSimulationInput(ctx, detail, AccessScope{UserID: 7})
	require.NoError(t, err)
	require.Equal(t, res.InputHash, engine.InputHash(in))
}
