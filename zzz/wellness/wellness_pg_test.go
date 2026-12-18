package wellness

import (
	"context"
	"database/sql"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/services/audit"
	"github.com/Allinost/go-backend-core/internal/testutil"
	"github.com/Allinost/go-backend-core/zzz/retirement/engine"
)

func newPGWellnessService(t *testing.T) (*Service, *Repository, *sql.DB) {
	t.Helper()
	db := testutil.OpenPG(t)
	require.NoError(t, testutil.ApplyMigrations(t, db))
	repo := NewRepository(db)
	return NewService(repo), repo, db
}

func strPtr(v string) *string { return &v }
func intPtr(v int) *int       { return &v }
func boolPtr(v bool) *bool    { return &v }
func moneyPtr(v engine.Money) *engine.Money {
	return &v
}
func floatPtr(v float64) *float64 { return &v }

func TestWellnessCRUDIsolationAuditAndHealthRiskPostgres(t *testing.T) {
	ctx := context.Background()
	svc, _, db := newPGWellnessService(t)
	store := audit.NewMemoryStore()
	audit.InitDefaultService(audit.NewService(store))

	admin := AccessScope{UserID: 1, All: true}
	owner := AccessScope{UserID: 7}
	member := AccessScope{UserID: 99}
	outsider := AccessScope{UserID: 100}

	var subjectID int64
	require.NoError(t, db.QueryRowContext(ctx, `INSERT INTO zzz_fin_subject (name, subject_type, owner_user_id, status)
		VALUES ('UATPROD-健康测试主体', 'person', 7, 'active') RETURNING id`).Scan(&subjectID))
	_, err := db.ExecContext(ctx, `INSERT INTO zzz_fin_subject_member (subject_id, user_id, role)
		VALUES ($1, 99, 'viewer')`, subjectID)
	require.NoError(t, err)

	// 主体无关用户不能使用该主体
	_, err = svc.CreateProfile(ctx, &CreateProfileReq{SubjectID: &subjectID, Name: "UATPROD-越权档案"}, "outsider", outsider)
	var we *WellnessError
	require.ErrorAs(t, err, &we)
	require.Equal(t, ErrSubjectForbidden, we.Code)

	profile, err := svc.CreateProfile(ctx, &CreateProfileReq{
		SubjectID: &subjectID, Name: "UATPROD-健康档案", BirthYear: intPtr(1982), Gender: "female",
		BasicCoverageNote: "已有基础医疗险，保单信息仅在资产模块维护", Note: "仅规划假设，不保存病历",
	}, "owner7", owner)
	require.NoError(t, err)
	require.NotZero(t, profile.ID)
	require.Equal(t, int64(7), profile.OwnerUserID)
	require.Equal(t, "female", profile.Gender)
	require.Equal(t, 1982, profile.BirthYear)

	// 列表可见性：所有者/主体成员/管理员可见，外部用户不可见
	adminList, err := svc.ListProfiles(ctx, &ProfileListReq{Page: 1, PageSize: 20}, admin)
	require.NoError(t, err)
	require.Equal(t, 1, adminList.Total)
	require.Len(t, adminList.Items, 1)
	memberList, err := svc.ListProfiles(ctx, &ProfileListReq{Page: 1, PageSize: 20}, member)
	require.NoError(t, err)
	require.Equal(t, 1, memberList.Total)
	outsiderList, err := svc.ListProfiles(ctx, &ProfileListReq{Page: 1, PageSize: 20}, outsider)
	require.NoError(t, err)
	require.Equal(t, 0, outsiderList.Total)
	_, err = svc.GetProfile(ctx, profile.ID, outsider)
	require.ErrorAs(t, err, &we)
	require.Equal(t, ErrProfileForbidden, we.Code)

	// 更新档案
	updated, err := svc.UpdateProfile(ctx, profile.ID, &UpdateProfileReq{
		Name: strPtr("UATPROD-健康档案-更新"), Note: strPtr("更新备注"),
	}, "owner7", owner)
	require.NoError(t, err)
	require.Equal(t, "UATPROD-健康档案-更新", updated.Name)
	require.Equal(t, "更新备注", updated.Note)

	budget, err := svc.CreateBudget(ctx, &CreateBudgetReq{
		ProfileID: profile.ID, MedicalExpenseMonthly: engine.MustMoney("1200.5"),
		LongTermCareMonthly: engine.MustMoney("3500.25"), LongTermCareStartAge: intPtr(78),
		AsOf: "2026-12", Note: "规划预算",
	}, "owner7", owner)
	require.NoError(t, err)
	require.Equal(t, "1200.5000", budget.MedicalExpenseMonthly.String())
	require.Equal(t, "3500.2500", budget.LongTermCareMonthly.String())
	require.Equal(t, "2026-12-01", budget.AsOf)
	require.Equal(t, 0.03, budget.MedicalInflationRate)
	require.Equal(t, DataQualityEstimated, budget.DataQuality)
	require.Equal(t, "manual", budget.Source)

	scenario, err := svc.CreateScenario(ctx, &CreateScenarioReq{
		ProfileID: profile.ID, Name: "UATPROD-健康寿命情景", HealthSpanYears: 82,
		CareDurationYears: 3, IsDefault: true, Note: "规划假设",
	}, "owner7", owner)
	require.NoError(t, err)
	require.True(t, scenario.Enabled)
	require.True(t, scenario.IsDefault)
	require.Equal(t, 82, scenario.HealthSpanYears)

	// 第二个 default 情景创建后旧 default 应清除
	scenario2, err := svc.CreateScenario(ctx, &CreateScenarioReq{
		ProfileID: profile.ID, Name: "UATPROD-健康寿命情景2", HealthSpanYears: 85,
		CareDurationYears: 2, IsDefault: true,
	}, "owner7", owner)
	require.NoError(t, err)
	reloaded, err := svc.GetScenario(ctx, scenario.ID, owner)
	require.NoError(t, err)
	require.False(t, reloaded.IsDefault)
	require.True(t, scenario2.IsDefault)

	// 预算/情景隔离
	_, err = svc.GetBudget(ctx, budget.ID, outsider)
	require.ErrorAs(t, err, &we)
	require.Equal(t, ErrProfileForbidden, we.Code)
	_, err = svc.UpdateScenario(ctx, scenario.ID, &UpdateScenarioReq{Name: strPtr("x")}, "outsider", outsider)
	require.ErrorAs(t, err, &we)
	require.Equal(t, ErrProfileForbidden, we.Code)
	_, err = svc.CreateBudget(ctx, &CreateBudgetReq{ProfileID: profile.ID, MedicalExpenseMonthly: engine.MustMoney("1")}, "outsider", outsider)
	require.ErrorAs(t, err, &we)
	require.Equal(t, ErrProfileForbidden, we.Code)

	// 健康风险摘要：仅当前 scope 可访问数据，默认取 default 情景
	summary, err := svc.RetirementHealthRisk(ctx, &subjectID, owner)
	require.NoError(t, err)
	require.NotNil(t, summary)
	require.Equal(t, profile.ID, summary.ProfileID)
	require.Equal(t, budget.ID, summary.BudgetID)
	require.Equal(t, scenario2.ID, summary.ScenarioID)
	require.Equal(t, "1200.5000", summary.MedicalExpenseMonthly.String())
	require.Equal(t, "3500.2500", summary.LongTermCareMonthly.String())
	require.Equal(t, 78, summary.LongTermCareStartAge)
	require.Equal(t, 85, summary.HealthSpanYears)
	require.Equal(t, "wellness:manual", summary.Source)
	require.Equal(t, DataQualityEstimated, summary.DataQuality)
	require.NotEmpty(t, summary.Warnings)
	require.Contains(t, summary.Warnings[0], "不构成临床诊断")
	summaryAdmin, err := svc.RetirementHealthRisk(ctx, &subjectID, admin)
	require.NoError(t, err)
	require.NotNil(t, summaryAdmin)
	summaryMember, err := svc.RetirementHealthRisk(ctx, &subjectID, member)
	require.NoError(t, err)
	require.NotNil(t, summaryMember)
	summaryOutsider, err := svc.RetirementHealthRisk(ctx, &subjectID, outsider)
	require.NoError(t, err)
	require.Nil(t, summaryOutsider)

	// 更新预算数据质量与情景字段
	updatedBudget, err := svc.UpdateBudget(ctx, budget.ID, &UpdateBudgetReq{
		DataQuality: strPtr(DataQualityUserConfirmed), Source: strPtr("insurance_policy"),
		LongTermCareMonthly:  moneyPtr(engine.MustMoney("3800")),
		MedicalInflationRate: floatPtr(0.05), LongTermCareInflationRate: floatPtr(0.04),
	}, "owner7", owner)
	require.NoError(t, err)
	require.Equal(t, DataQualityUserConfirmed, updatedBudget.DataQuality)
	require.Equal(t, "3800.0000", updatedBudget.LongTermCareMonthly.String())
	require.Equal(t, 0.05, updatedBudget.MedicalInflationRate)
	updatedScenario, err := svc.UpdateScenario(ctx, scenario2.ID, &UpdateScenarioReq{
		HealthSpanYears: intPtr(86), CareDurationYears: intPtr(4), Enabled: boolPtr(true),
	}, "owner7", owner)
	require.NoError(t, err)
	require.Equal(t, 86, updatedScenario.HealthSpanYears)
	summary, err = svc.RetirementHealthRisk(ctx, &subjectID, owner)
	require.NoError(t, err)
	require.Equal(t, DataQualityUserConfirmed, summary.DataQuality)
	require.Equal(t, "wellness:insurance_policy", summary.Source)
	require.Equal(t, 86, summary.HealthSpanYears)
	require.Equal(t, 4, summary.CareDurationYears)

	// 删除预算后回退为仅有情景摘要并提示缺少预算
	require.NoError(t, svc.DeleteBudget(ctx, budget.ID, "owner7", owner))
	_, err = svc.GetBudget(ctx, budget.ID, owner)
	require.ErrorAs(t, err, &we)
	require.Equal(t, ErrBudgetNotFound, we.Code)
	summary, err = svc.RetirementHealthRisk(ctx, &subjectID, owner)
	require.NoError(t, err)
	require.NotNil(t, summary)
	require.Zero(t, summary.BudgetID)
	require.Equal(t, "wellness:scenario_only", summary.Source)
	require.Contains(t, summary.Warnings, "健康档案尚未配置医疗/长期照护预算")

	require.NoError(t, svc.DeleteScenario(ctx, scenario.ID, "owner7", owner))
	require.NoError(t, svc.DeleteScenario(ctx, scenario2.ID, "owner7", owner))
	summary, err = svc.RetirementHealthRisk(ctx, &subjectID, owner)
	require.NoError(t, err)
	require.Nil(t, summary)

	// 删除档案应级联软删除预算/情景
	profile2, err := svc.CreateProfile(ctx, &CreateProfileReq{SubjectID: &subjectID, Name: "UATPROD-级联删除档案"}, "owner7", owner)
	require.NoError(t, err)
	budget2, err := svc.CreateBudget(ctx, &CreateBudgetReq{ProfileID: profile2.ID, MedicalExpenseMonthly: engine.MustMoney("100")}, "owner7", owner)
	require.NoError(t, err)
	scenario3, err := svc.CreateScenario(ctx, &CreateScenarioReq{ProfileID: profile2.ID, Name: "级联情景", HealthSpanYears: 80}, "owner7", owner)
	require.NoError(t, err)
	require.NoError(t, svc.DeleteProfile(ctx, profile2.ID, "owner7", owner))
	_, err = svc.GetBudget(ctx, budget2.ID, owner)
	require.ErrorAs(t, err, &we)
	require.Equal(t, ErrBudgetNotFound, we.Code)
	_, err = svc.GetScenario(ctx, scenario3.ID, owner)
	require.ErrorAs(t, err, &we)
	require.Equal(t, ErrScenarioNotFound, we.Code)

	// 审计记录覆盖档案/预算/情景写操作
	for _, resource := range []string{"wellness_profile", "wellness_budget", "wellness_scenario"} {
		entries, qerr := store.Query(ctx, audit.Filter{Resource: resource, Limit: 50})
		require.NoError(t, qerr)
		require.NotEmpty(t, entries, resource)
	}
}
