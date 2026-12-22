package financehealth

import (
	"context"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFinanceHealthWellnessCheckersPostgres(t *testing.T) {
	ctx := context.Background()
	svc, repo := newPGHealthService(t)
	all := AccessScope{All: true}
	owner7 := AccessScope{UserID: 7}
	owner8 := AccessScope{UserID: 8}

	var subject7, subject7B, subject8 int64
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO zzz_fin_subject (name, subject_type, owner_user_id, status)
		VALUES ('健康检查主体7', 'person', 7, 'active') RETURNING id`).Scan(&subject7))
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO zzz_fin_subject (name, subject_type, owner_user_id, status)
		VALUES ('健康检查主体7B', 'person', 7, 'active') RETURNING id`).Scan(&subject7B))
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO zzz_fin_subject (name, subject_type, owner_user_id, status)
		VALUES ('健康检查主体8', 'person', 8, 'active') RETURNING id`).Scan(&subject8))

	// 档案 A：缺预算与情景
	var profileA int64
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO zzz_wellness_profile (subject_id, owner_user_id, name)
		VALUES (?, 7, 'UATPROD-健康检查档案A') RETURNING id`, subject7).Scan(&profileA))

	// 档案 B：有预算但未确认，无保险（独立主体，避免被档案 C 的保单覆盖）
	var profileB, budgetB int64
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO zzz_wellness_profile (subject_id, owner_user_id, name)
		VALUES (?, 7, 'UATPROD-健康检查档案B') RETURNING id`, subject7B).Scan(&profileB))
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO zzz_wellness_budget
		(profile_id, name, medical_expense_monthly, long_term_care_monthly, data_quality, source)
		VALUES (?, '估算预算', 500, 2000, 'estimated', 'manual') RETURNING id`, profileB).Scan(&budgetB))
	_, err := repo.exec(ctx, `INSERT INTO zzz_wellness_scenario
		(profile_id, name, health_span_years, care_duration_years, enabled, is_default)
		VALUES (?, '默认情景', 80, 3, true, true)`, profileB)
	require.NoError(t, err)

	// 档案 C：已确认预算 + 已有 CNY 有效保单，应无 wellness finding
	var profileC int64
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO zzz_wellness_profile (subject_id, owner_user_id, name)
		VALUES (?, 7, 'UATPROD-健康检查档案C') RETURNING id`, subject7).Scan(&profileC))
	_, err = repo.exec(ctx, `INSERT INTO zzz_wellness_budget
		(profile_id, name, medical_expense_monthly, long_term_care_monthly, data_quality, source)
		VALUES (?, '已确认预算', 800, 2500, 'user_confirmed', 'insurance_policy')`, profileC)
	require.NoError(t, err)
	_, err = repo.exec(ctx, `INSERT INTO zzz_wellness_scenario
		(profile_id, name, health_span_years, care_duration_years, enabled, is_default)
		VALUES (?, '默认情景', 82, 2, true, true)`, profileC)
	require.NoError(t, err)
	_, err = repo.exec(ctx, `INSERT INTO zzz_insurance_policy
		(subject_id, name, status, currency, coverage_amount)
		VALUES (?, 'UATPROD-重疾医疗险', 'active', 'CNY', 500000)`, subject7)
	require.NoError(t, err)

	// 档案 D：其他 owner/主体，user7 不可见
	var profileD int64
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO zzz_wellness_profile (subject_id, owner_user_id, name)
		VALUES (?, 8, 'UATPROD-健康检查档案D') RETURNING id`, subject8).Scan(&profileD))

	resp, err := svc.Run(ctx, CategoryWellness, owner7)
	require.NoError(t, err)
	require.Contains(t, resp.Categories, CategoryWellness)

	entityA := strconv.FormatInt(profileA, 10)
	entityB := strconv.FormatInt(budgetB, 10)
	entityC := strconv.FormatInt(profileC, 10)
	entityD := strconv.FormatInt(profileD, 10)
	for _, f := range resp.Findings {
		if f.Category == CategoryWellness {
			require.Equal(t, "/wellness", f.NavigateTo)
		}
	}
	require.True(t, hasFinding(resp, "wellness.profile_incomplete", entityA))
	require.True(t, hasFinding(resp, "wellness.budget_unconfirmed", entityB))
	require.True(t, hasFinding(resp, "wellness.insurance_coverage_gap", strconv.FormatInt(profileB, 10)))
	require.False(t, hasFinding(resp, "wellness.profile_incomplete", entityC))
	require.False(t, hasFinding(resp, "wellness.budget_unconfirmed", strconv.FormatInt(profileB, 10)))
	require.False(t, hasFinding(resp, "wellness.insurance_coverage_gap", entityC))
	require.False(t, hasFinding(resp, "wellness.profile_incomplete", entityD))
	require.False(t, hasFinding(resp, "wellness.insurance_coverage_gap", entityD))

	// 管理员可见其他 owner 档案 D 的缺预算/情景 finding
	adminResp, err := svc.Run(ctx, CategoryWellness, all)
	require.NoError(t, err)
	require.True(t, hasFinding(adminResp, "wellness.profile_incomplete", entityD))

	// 确认预算后 budget_unconfirmed 消失（数据变化导致 finding 自动失效）
	_, err = repo.exec(ctx, `UPDATE zzz_wellness_budget SET data_quality = 'user_confirmed' WHERE id = ?`, budgetB)
	require.NoError(t, err)
	after, err := svc.Run(ctx, CategoryWellness, owner7)
	require.NoError(t, err)
	require.False(t, hasFinding(after, "wellness.budget_unconfirmed", entityB))
	require.True(t, hasFinding(after, "wellness.insurance_coverage_gap", strconv.FormatInt(profileB, 10)))

	// 补录有效 CNY 保单后保障参考缺口消失，且不修改 business 数据
	_, err = repo.exec(ctx, `INSERT INTO zzz_insurance_policy
		(subject_id, name, status, currency, coverage_amount)
		VALUES (?, 'UATPROD-长期照护险', 'active', 'CNY', 300000)`, subject7B)
	require.NoError(t, err)
	finalResp, err := svc.Run(ctx, CategoryWellness, owner7)
	require.NoError(t, err)
	require.False(t, hasFinding(finalResp, "wellness.insurance_coverage_gap", strconv.FormatInt(profileB, 10)))
	require.False(t, hasFinding(finalResp, "wellness.insurance_coverage_gap", entityC))
	_ = owner8
}
