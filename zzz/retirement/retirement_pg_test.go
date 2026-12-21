package retirement

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/testutil"
	"github.com/Allinost/go-backend-core/zzz/retirement/engine"
)

type fakeProviders struct {
	wealth     *WealthSnapshot
	spending   *SpendingBaseline
	insurance  *InsuranceSnapshot
	investment *InvestmentSnapshot
	goals      *GoalsSnapshot
	resolved   []ResolvedAccount
	health     *HealthRiskProfile
	healthErr  error
}

func (f *fakeProviders) WealthSnapshot(ctx context.Context, subjectID *int64, scope AccessScope) (*WealthSnapshot, error) {
	return f.wealth, nil
}
func (f *fakeProviders) SpendingBaseline(ctx context.Context, subjectID *int64, months int, scope AccessScope) (*SpendingBaseline, error) {
	return f.spending, nil
}
func (f *fakeProviders) InsuranceSnapshot(ctx context.Context, subjectID *int64, scope AccessScope) (*InsuranceSnapshot, error) {
	return f.insurance, nil
}
func (f *fakeProviders) InvestmentSnapshot(ctx context.Context, subjectID *int64, scope AccessScope) (*InvestmentSnapshot, error) {
	return f.investment, nil
}
func (f *fakeProviders) GoalsSnapshot(ctx context.Context, subjectID *int64, scope AccessScope) (*GoalsSnapshot, error) {
	return f.goals, nil
}
func (f *fakeProviders) ResolveAccounts(ctx context.Context, links []engine.AssetLink, subjectID *int64, scope AccessScope) ([]ResolvedAccount, []engine.DataGap, []string, error) {
	return f.resolved, nil, nil, nil
}
func (f *fakeProviders) RetirementHealthRisk(ctx context.Context, subjectID *int64, scope AccessScope) (*HealthRiskProfile, error) {
	return f.health, f.healthErr
}

func float64Ptr(v float64) *float64 { return &v }
func intPtr(v int) *int             { return &v }
func boolPtr(v bool) *bool          { return &v }
func stringPtr(v string) *string    { return &v }
func int64ToText(v int64) string    { return strconv.FormatInt(v, 10) }
func engineMoneyPtr(s string) *engine.Money {
	v := engine.MustMoney(s)
	return &v
}

func newRetirementTestService(t *testing.T) (*Service, *Repository, context.Context) {
	db := testutil.OpenPG(t)
	require.NoError(t, testutil.ApplyMigrations(t, db))
	repo := NewRepository(db)
	svc := NewService(repo)
	fp := &fakeProviders{
		wealth: &WealthSnapshot{
			AsOf: "2026-01-01", DataQuality: engine.DataQualityGood,
			TotalNetWorth: engine.MustMoney("1000000"), LiquidAssets: engine.MustMoney("700000"),
			LockedAssets: engine.MustMoney("300000"), Liabilities: engine.MustMoney("0"),
			Accounts: []WealthAccountValue{
				{AccountKind: "asset", AccountID: "1", Name: "现金", Currency: "CNY", AssetClass: "cash", LiquidityClass: "liquid", ValueCNY: engine.MustMoney("700000"), SuggestedInclude: true},
			},
			Method: "fake_wealth",
		},
		spending: &SpendingBaseline{
			AsOfMonth: "2026-01", FromMonth: "2025-02", ToMonth: "2026-01", Months: 12, CoveredMonths: 12,
			TotalExpense: engine.MustMoney("30000"), MonthlyAverage: engine.MustMoney("2500"),
			MonthlyMedian: engine.MustMoney("2500"), MonthlyP75: engine.MustMoney("3000"),
		},
		insurance: &InsuranceSnapshot{
			AsOf: "2026-01-01", DataQuality: engine.DataQualityGood, PolicyCount: 1,
			AnnualPremiums: engine.MustMoney("6000"),
			Premiums: []InsurancePremiumCashflow{{
				PolicyID: 1, PolicyName: "医疗险", Amount: engine.MustMoney("500"), Currency: "CNY",
				Frequency: "monthly", StartDate: "2026-01", EndDate: "2030-12",
			}},
		},
		investment: &InvestmentSnapshot{
			AsOf: "2026-01-01", DataQuality: engine.DataQualityGood,
			Allocation: map[string]float64{"cash": 0.2, "equity": 0.6, "fixed_income": 0.2}, Concentration: 0.2,
		},
		goals: &GoalsSnapshot{AsOf: "2026-01-01", Goals: []GoalSummary{{ID: 1, Name: "买房", TargetAmount: engine.MustMoney("500000"), TargetDate: "2032-01-01"}}},
		health: &HealthRiskProfile{
			AsOf: "2026-01-01", MedicalExpenseMonthly: engine.MustMoney("500"),
			LongTermCareMonthly: engine.MustMoney("2000"), LongTermCareStartAge: 80, HealthSpanYears: 75,
			Source: "wellness_manual", DataQuality: engine.DataQualityGood, Warnings: []string{"健康预算为手工规划假设"},
		},
	}
	svc.SetProviders(fp, fp, fp, fp, fp, fp, fp)
	return svc, repo, context.Background()
}

func TestRetirementPlanCRUDIsolationSimulateAndRunsPostgres(t *testing.T) {
	svc, repo, ctx := newRetirementTestService(t)
	scope := AccessScope{UserID: 7, All: false}
	admin := AccessScope{UserID: 1, All: true}

	// 创建方案（含示例阶段）
	plan, err := svc.CreatePlan(ctx, &CreatePlanReq{
		Name: "示例退休方案", Description: "UAT sample",
		BaseDate: "2026-01-01", BirthDate: "1999-09", LifeExpectancyAge: 90,
		TargetMode:            engine.TargetModeFullFI,
		PlannedTransitionDate: "2032-04", PlannedFullRetirementDate: "2040-07",
		SafeWithdrawalRate: float64Ptr(0.03), CashBufferMonths: intPtr(18),
		BaseInflationRate: float64Ptr(0.03), HousingMode: "rent", ChildPlan: "none",
		Stages: []engine.Stage{
			{StageType: engine.StageCurrentJob, Name: "现职", StartDate: "2026-01", EndDate: "2032-03",
				MonthlyEmploymentIncome: engine.MustMoney("20000"), MonthlyLivingExpense: engine.MustMoney("5000"), WorkRequired: true},
			{StageType: engine.StageSemiRetirement, Name: "半退休", StartDate: "2032-04", EndDate: "2040-06",
				MonthlySideIncome: engine.MustMoney("5000"), MonthlyLivingExpense: engine.MustMoney("5000"), WorkRequired: false},
			{StageType: engine.StageFullRetire, Name: "完全退休", StartDate: "2040-07",
				MonthlyLivingExpense: engine.MustMoney("5000"), WorkRequired: false},
		},
		AssetLinks: []engine.AssetLink{
			{AccountKind: "manual", AccountID: "cash-1", SharePercent: 1, LiquidityClass: "liquid", IncludeInRetirementPrincipal: true, AssetClass: "cash", OverrideValue: engineMoneyPtr("500000"), Currency: "CNY"},
			{AccountKind: "manual", AccountID: "house-1", SharePercent: 1, LiquidityClass: "locked", IncludeInRetirementPrincipal: true, AssetClass: "real_estate", OverrideValue: engineMoneyPtr("2000000"), Currency: "CNY"},
		},
	}, "tester7", scope)
	require.NoError(t, err)
	require.NotZero(t, plan.ID)
	require.Equal(t, int64(7), plan.OwnerUserID)
	require.Len(t, plan.Stages, 3)
	require.Len(t, plan.Scenarios, 4)

	// 更新 + 子资源替换
	newName := "示例退休方案v2"
	updated, err := svc.UpdatePlan(ctx, plan.ID, &UpdatePlanReq{Name: &newName}, "tester7", scope)
	require.NoError(t, err)
	require.Equal(t, newName, updated.Name)

	benefits, err := svc.ReplaceBenefits(ctx, plan.ID, []engine.Benefit{{
		BenefitType: engine.BenefitStatePension, Name: "社保养老金", AvailableDate: "2040-07",
		PayoutMode: engine.PayoutMonthly, PayoutAmount: engine.MustMoney("2500"), VestingPercent: 1,
		IndexationRate: 0.02, TaxRate: 0, DataQuality: "unverified",
	}}, "tester7", scope)
	require.NoError(t, err)
	require.Len(t, benefits.Benefits, 1)

	events, err := svc.ReplaceEvents(ctx, plan.ID, []engine.CashflowEvent{{
		EventType: "wedding", Name: "婚礼", Direction: engine.DirectionExpense, Frequency: engine.FreqOnce,
		StartDate: "2041-06", Amount: engine.MustMoney("50000"), Essential: true, FundingSource: engine.FundingCashflow,
	}}, "tester7", scope)
	require.NoError(t, err)
	require.Len(t, events.Events, 1)

	// 主体隔离：其他用户不可见/不可读
	otherList, err := svc.ListPlans(ctx, AccessScope{UserID: 99}, nil, "")
	require.NoError(t, err)
	require.Empty(t, otherList)
	_, err = svc.GetPlan(ctx, plan.ID, AccessScope{UserID: 99})
	require.Error(t, err)
	var re *RetirementError
	require.True(t, errors.As(err, &re))
	require.Equal(t, ErrPlanForbidden, re.Code)
	adminList, err := svc.ListPlans(ctx, admin, nil, "")
	require.NoError(t, err)
	require.Len(t, adminList, 1)

	// baseline 派生只返回建议不写入
	baseline, err := svc.DeriveBaseline(ctx, plan.ID, 12, scope)
	require.NoError(t, err)
	require.NotNil(t, baseline.SuggestedExpense)
	require.Equal(t, engine.MustMoney("2500"), baseline.SuggestedExpense.Amount)
	require.NotEmpty(t, baseline.SuggestedAssetLinks)
	require.NotEmpty(t, baseline.SuggestedScenarios)
	require.NotNil(t, baseline.Insurance)
	require.NotNil(t, baseline.Investment)
	// 可选健康风险 Provider：存在时仅作为建议输出，不自动写入方案事件
	require.NotNil(t, baseline.HealthRisk)
	require.Equal(t, engine.MustMoney("500"), baseline.HealthRisk.MedicalExpenseMonthly)
	require.Equal(t, engine.MustMoney("2000"), baseline.HealthRisk.LongTermCareMonthly)
	require.Equal(t, 75, baseline.HealthRisk.HealthSpanYears)
	planAfterBaseline, err := svc.GetPlan(ctx, plan.ID, scope)
	require.NoError(t, err)
	require.Len(t, planAfterBaseline.Events, 1)

	// health provider 为 nil 或报错时仅告警，不阻塞基线派生
	svc.SetProviders(svc.wealth, svc.spending, svc.insurance, svc.investment, svc.goals, svc.accounts, nil)
	noHealth, err := svc.DeriveBaseline(ctx, plan.ID, 12, scope)
	require.NoError(t, err)
	require.Nil(t, noHealth.HealthRisk)
	fp := &fakeProviders{
		wealth: svc.wealth.(*fakeProviders).wealth, spending: svc.spending.(*fakeProviders).spending,
		insurance: svc.insurance.(*fakeProviders).insurance, investment: svc.investment.(*fakeProviders).investment,
		goals: svc.goals.(*fakeProviders).goals, resolved: svc.accounts.(*fakeProviders).resolved,
		healthErr: errors.New("wellness unavailable"),
	}
	// 上面 Provider 接口实际都是 *fakeProviders，直接通过接口字段设置以保持类型安全
	svc.SetProviders(svc.wealth, svc.spending, svc.insurance, svc.investment, svc.goals, svc.accounts, fp)
	healthErrBaseline, err := svc.DeriveBaseline(ctx, plan.ID, 12, scope)
	require.NoError(t, err)
	require.Nil(t, healthErrBaseline.HealthRisk)
	require.Contains(t, strings.Join(healthErrBaseline.Warnings, "；"), "读取健康管理数据失败")

	// 模拟（保存 run）+ 蒙特卡洛少量路径 + 敏感性
	res, saved, err := svc.Simulate(ctx, plan.ID, &SimulateReq{
		SaveRun: true, IncludeCurve: boolPtr(true), IncludeMonteCarlo: boolPtr(true), IncludeSensitivity: boolPtr(true),
		MonteCarlo: &SimulateMonteCarloReq{Enabled: boolPtr(true), Paths: 80, Seed: 42},
	}, "tester7", scope)
	require.NoError(t, err)
	require.NotNil(t, res)
	require.NotNil(t, saved)
	require.NotZero(t, res.InputHash)
	require.NotEmpty(t, res.MonthlyCurve)
	require.Greater(t, res.MonthlyCurve[0].LiquidAssets, engine.Money(0))
	require.Len(t, res.ScenarioComparison, 4)
	require.NotNil(t, res.MonteCarlo)
	require.Equal(t, 80, res.MonteCarlo.Paths)
	require.NotEmpty(t, res.Sensitivity)
	require.Greater(t, res.Summary.FIMetrics.LockedAssetsAtTargetDate, engine.Money(0))
	// 资产关联显式配置时不再走财富 fallback；保险保费已注入
	foundInsurance := false
	for _, ev := range res.Assumptions.CashflowOrder {
		if strings.Contains(ev, "当月") {
			foundInsurance = true
		}
	}
	require.True(t, foundInsurance)

	// runs 列表 stale 判定
	runs, err := svc.ListRuns(ctx, plan.ID, 10, scope)
	require.NoError(t, err)
	require.Len(t, runs, 1)
	require.False(t, runs[0].Stale)
	// 数据源 AsOf 等易变元数据变化不应导致快照 stale
	if fpInv, ok := svc.investment.(*fakeProviders); ok {
		fpInv.investment = &InvestmentSnapshot{
			AsOf: "2026-02-01", DataQuality: engine.DataQualityGood,
			Allocation: map[string]float64{"cash": 0.2, "equity": 0.6, "fixed_income": 0.2}, Concentration: 0.2,
		}
		runs, err = svc.ListRuns(ctx, plan.ID, 10, scope)
		require.NoError(t, err)
		require.False(t, runs[0].Stale)
	}
	// 修改方案后旧 run 标记 stale
	_, err = svc.UpdatePlan(ctx, plan.ID, &UpdatePlanReq{SafeWithdrawalRate: float64Ptr(0.035)}, "tester7", scope)
	require.NoError(t, err)
	runs, err = svc.ListRuns(ctx, plan.ID, 10, scope)
	require.NoError(t, err)
	require.True(t, runs[0].Stale)

	// 导出
	jsonExp, err := svc.ExportJSON(ctx, plan.ID, scope)
	require.NoError(t, err)
	require.Equal(t, engine.EngineVersion, jsonExp.EngineVersion)
	require.NotNil(t, jsonExp.Simulation)
	require.NotNil(t, jsonExp.Simulation.MonteCarlo)
	mcCheckRan := false
	for _, chk := range jsonExp.Simulation.Summary.RiskGate.Checks {
		if chk.Code == "monte_carlo_success" && chk.Actual != "未执行" {
			mcCheckRan = true
		}
	}
	require.True(t, mcCheckRan, "导出模拟应执行蒙特卡洛而非让 risk_gate 恒失败")
	csvBytes, filename, err := svc.ExportCSV(ctx, plan.ID, scope)
	require.NoError(t, err)
	require.Contains(t, filename, "retirement-")
	require.Contains(t, string(csvBytes), "liquid_assets_real")

	// 软删除：查询返回 not found，行仍在表内 deleted=true
	require.NoError(t, svc.DeletePlan(ctx, plan.ID, "tester7", scope))
	_, err = svc.GetPlan(ctx, plan.ID, scope)
	require.Error(t, err)
	require.True(t, strings.Contains(err.Error(), ErrPlanNotFound) || errors.As(err, &re) && re.Code == ErrPlanNotFound)
	var deleted bool
	require.NoError(t, repo.queryRow(ctx, `SELECT deleted FROM `+tablePlan+` WHERE id = ?`, plan.ID).Scan(&deleted))
	require.True(t, deleted)

	// 旧表与旧路由/旧模型已删除
	var oldTableExists bool
	require.NoError(t, repo.db.QueryRowContext(ctx, `SELECT to_regclass('zzz_asset_retirement_plan') IS NOT NULL`).Scan(&oldTableExists))
	require.False(t, oldTableExists)
}

func TestRetirementShareConflictWithGoalsPostgres(t *testing.T) {
	svc, _, ctx := newRetirementTestService(t)
	scope := AccessScope{UserID: 7, All: false}
	// 创建资产账户与 Goal 占用 50%
	var assetAccountID int64
	require.NoError(t, svc.repo.queryRow(ctx, `INSERT INTO zzz_asset_account
		(name, account_type, currency, balance, include_in_assets, liquidity_class, status, deleted)
		VALUES ('退休测试账户', 'bank_card', 'CNY', 100000, true, 'liquid', 'active', false) RETURNING id`).Scan(&assetAccountID))
	var goalID int64
	require.NoError(t, svc.repo.queryRow(ctx, `INSERT INTO zzz_goal
		(owner_user_id, name, goal_type, target_amount, target_date, status)
		VALUES (7, '买房目标', 'house', 500000, '2032-01-01', 'active') RETURNING id`).Scan(&goalID))
	_, err := svc.repo.exec(ctx, `INSERT INTO zzz_goal_account_share (goal_id, account_kind, account_id, share_percent)
		VALUES (?, 'asset', ?, 50)`, goalID, int64ToText(assetAccountID))
	require.NoError(t, err)

	plan, err := svc.CreatePlan(ctx, &CreatePlanReq{
		Name: "份额冲突方案", BaseDate: "2026-01-01", BirthDate: "1990-01", LifeExpectancyAge: 85,
		TargetMode: engine.TargetModeFullFI, PlannedTransitionDate: "2035-01", PlannedFullRetirementDate: "2040-01",
		Stages: []engine.Stage{{StageType: engine.StageCurrentJob, Name: "工作", StartDate: "2026-01",
			MonthlyEmploymentIncome: engine.MustMoney("10000"), MonthlyLivingExpense: engine.MustMoney("3000"), WorkRequired: true}},
		AssetLinks: []engine.AssetLink{{AccountKind: "asset", AccountID: int64ToText(assetAccountID), SharePercent: 0.4,
			LiquidityClass: "liquid", IncludeInRetirementPrincipal: true, AssetClass: "cash", Currency: "CNY"}},
	}, "tester7", scope)
	require.NoError(t, err)

	// 同账户新增 0.6 份额 => 与 Goal 50% 合计 110% 应冲突
	_, err = svc.ReplaceAssetLinks(ctx, plan.ID, []engine.AssetLink{{
		AccountKind: "asset", AccountID: int64ToText(assetAccountID), SharePercent: 0.6,
		LiquidityClass: "liquid", IncludeInRetirementPrincipal: true, AssetClass: "cash", Currency: "CNY",
	}}, "tester7", scope)
	require.Error(t, err)
	var re *RetirementError
	require.True(t, errors.As(err, &re))
	require.Equal(t, ErrShareExceeded, re.Code)

	// 降至 0.5 后合计 100% 可正常保存
	_, err = svc.ReplaceAssetLinks(ctx, plan.ID, []engine.AssetLink{{
		AccountKind: "asset", AccountID: int64ToText(assetAccountID), SharePercent: 0.5,
		LiquidityClass: "liquid", IncludeInRetirementPrincipal: true, AssetClass: "cash", Currency: "CNY",
	}}, "tester7", scope)
	require.NoError(t, err)
}
