package asset

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/testutil"
	ret "github.com/Allinost/go-backend-core/zzz/retirement"
	"github.com/Allinost/go-backend-core/zzz/retirement/engine"
	"github.com/Allinost/go-backend-core/zzz/wellness"
)

type failingHealthProvider struct{}

func (failingHealthProvider) RetirementHealthRisk(ctx context.Context, subjectID *int64, scope ret.AccessScope) (*ret.HealthRiskProfile, error) {
	return nil, errors.New("wellness unavailable")
}

func TestWellnessAdapterFeedsRetirementBaselineWithoutAutoModifyPostgres(t *testing.T) {
	ctx := context.Background()
	db := testutil.OpenPG(t)
	require.NoError(t, testutil.ApplyMigrations(t, db))

	assetRepo := NewRepository(db)
	assetSvc := NewService(assetRepo)
	wellnessSvc := wellness.NewService(wellness.NewRepository(db))
	healthProvider := newWellnessHealthProvider(wellnessSvc)

	retRepo := ret.NewRepository(db)
	retSvc := ret.NewService(retRepo)
	providers := newAssetRetirementProviders(assetRepo, assetSvc, nil, nil)
	retSvc.SetProviders(providers, providers, providers, providers, providers, providers, healthProvider)

	scope := ret.AccessScope{UserID: 7}
	// 无健康数据时 adapter 返回 nil，不产生 health_management 数据源，不影响基线。
	emptyProfile, err := healthProvider.RetirementHealthRisk(ctx, nil, scope)
	require.NoError(t, err)
	require.Nil(t, emptyProfile)

	profile, err := wellnessSvc.CreateProfile(ctx, &wellness.CreateProfileReq{Name: "UATPROD-退休适配档案"}, "owner7", wellness.AccessScope{UserID: 7})
	require.NoError(t, err)
	_, err = wellnessSvc.CreateBudget(ctx, &wellness.CreateBudgetReq{
		ProfileID: profile.ID, MedicalExpenseMonthly: engine.MustMoney("500"),
		LongTermCareMonthly: engine.MustMoney("2000"), LongTermCareStartAge: func() *int { v := 80; return &v }(),
		DataQuality: "user_confirmed", Source: "manual",
	}, "owner7", wellness.AccessScope{UserID: 7})
	require.NoError(t, err)
	_, err = wellnessSvc.CreateScenario(ctx, &wellness.CreateScenarioReq{
		ProfileID: profile.ID, Name: "UATPROD-健康寿命", HealthSpanYears: 75, CareDurationYears: 3, IsDefault: true,
	}, "owner7", wellness.AccessScope{UserID: 7})
	require.NoError(t, err)

	plan, err := retSvc.CreatePlan(ctx, &ret.CreatePlanReq{
		Name: "UATPROD-健康适配退休方案", BaseDate: "2026-01-01", BirthDate: "1984-01",
		LifeExpectancyAge: 90, TargetMode: engine.TargetModeFullFI,
		Stages: []engine.Stage{
			{StageType: engine.StageCurrentJob, Name: "在职", StartDate: "2026-01", EndDate: "2044-12",
				MonthlyEmploymentIncome: engine.MustMoney("15000"), MonthlyLivingExpense: engine.MustMoney("8000"), WorkRequired: true},
			{StageType: engine.StageFullRetire, Name: "退休", StartDate: "2045-01",
				MonthlyLivingExpense: engine.MustMoney("8000"), WorkRequired: false},
		},
		AssetLinks: []engine.AssetLink{
			{AccountKind: "manual", AccountID: "cash-1", SharePercent: 1, LiquidityClass: "liquid",
				IncludeInRetirementPrincipal: true, AssetClass: "cash", Currency: "CNY",
				OverrideValue: func() *engine.Money { v := engine.MustMoney("2000000"); return &v }()},
		},
	}, "owner7", scope)
	require.NoError(t, err)
	require.Len(t, plan.Events, 0)

	baseline, err := retSvc.DeriveBaseline(ctx, plan.ID, 12, ret.AccessScope{UserID: 7, All: true})
	require.NoError(t, err)
	require.NotNil(t, baseline.HealthRisk)
	require.Equal(t, "500.0000", baseline.HealthRisk.MedicalExpenseMonthly.String())
	require.Equal(t, "2000.0000", baseline.HealthRisk.LongTermCareMonthly.String())
	require.Equal(t, 80, baseline.HealthRisk.LongTermCareStartAge)
	require.Equal(t, 75, baseline.HealthRisk.HealthSpanYears)
	require.Equal(t, "wellness:manual", baseline.HealthRisk.Source)
	require.Equal(t, engine.DataQualityGood, baseline.HealthRisk.DataQuality)
	var foundHealthSource bool
	for _, src := range baseline.DataSources {
		if src.Source == "health_management" {
			foundHealthSource = true
			require.Equal(t, engine.DataQualityGood, src.DataQuality)
		}
	}
	require.True(t, foundHealthSource)
	require.Contains(t, baseline.Note, "不自动写入")

	// derive-baseline 仅给出建议，不得自动修改退休方案/预期寿命/写入事件
	after, err := retSvc.GetPlan(ctx, plan.ID, scope)
	require.NoError(t, err)
	require.Equal(t, plan.LifeExpectancyAge, after.LifeExpectancyAge)
	require.Equal(t, plan.PlannedFullRetirementDate, after.PlannedFullRetirementDate)
	require.Len(t, after.Events, 0)
	require.Len(t, after.Stages, 2)

	// provider 报错时不阻塞基线/模拟路径，仅记录 warning
	retSvc.SetProviders(providers, providers, providers, providers, providers, providers, failingHealthProvider{})
	baseline2, err := retSvc.DeriveBaseline(ctx, plan.ID, 12, ret.AccessScope{UserID: 7, All: true})
	require.NoError(t, err)
	require.Nil(t, baseline2.HealthRisk)
	var warned bool
	for _, w := range baseline2.Warnings {
		if w == "获取健康管理适配数据失败："+"wellness unavailable" {
			warned = true
		}
	}
	if !warned {
		// 文案随实现变化时至少确认存在健康相关 warning
		for _, w := range baseline2.Warnings {
			if len(w) > 0 && (contains(w, "健康") || contains(w, "wellness")) {
				warned = true
			}
		}
	}
	require.True(t, warned)
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
