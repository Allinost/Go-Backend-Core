package financehealth

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// wellnessProfileScopeFilter 按 owner + 财务主体成员隔离个人健康档案。
func wellnessProfileScopeFilter(alias string, scope AccessScope) (string, []any) {
	if scope.All {
		return "TRUE", nil
	}
	cond := "((" + alias + ".owner_user_id = ?) OR (" + alias + ".subject_id IS NOT NULL AND " + alias + ".subject_id IN (" +
		"SELECT s.id FROM zzz_fin_subject s WHERE s.deleted = false AND (s.owner_user_id = ? OR EXISTS (" +
		"SELECT 1 FROM zzz_fin_subject_member m WHERE m.subject_id = s.id AND m.user_id = ?)))))"
	return cond, []any{scope.UserID, scope.UserID, scope.UserID}
}

func wellnessIncompleteIssues(budgets, enabledScenarios int) []string {
	issues := make([]string, 0, 2)
	if budgets == 0 {
		issues = append(issues, "尚未配置医疗/长期照护预算")
	}
	if enabledScenarios == 0 {
		issues = append(issues, "尚未配置启用的健康寿命情景")
	}
	return issues
}

func wellnessBudgetIssues(quality string, zeroAmounts bool) []string {
	issues := make([]string, 0, 2)
	if strings.TrimSpace(quality) != "user_confirmed" {
		issues = append(issues, "预算数据质量为 "+quality+"，尚未由用户确认")
	}
	if zeroAmounts {
		issues = append(issues, "医疗与长期照护月预算均为 0")
	}
	return issues
}

func wellnessInsuranceGap(activePolicies int, hasCNYCoverage bool) bool {
	return activePolicies == 0 || !hasCNYCoverage
}

// checkWellnessProfileIncomplete 提示健康档案缺少预算或启用的健康寿命情景（只读建议）。
func checkWellnessProfileIncomplete(ctx context.Context, repo *Repository, scope AccessScope) ([]Finding, error) {
	cond, args := wellnessProfileScopeFilter("p", scope)
	rows, err := repo.query(ctx, `SELECT p.id, p.name,
		(SELECT COUNT(*) FROM zzz_wellness_budget b WHERE b.profile_id = p.id AND b.deleted = false)::int,
		(SELECT COUNT(*) FROM zzz_wellness_scenario sc WHERE sc.profile_id = p.id AND sc.deleted = false AND sc.enabled = true)::int
		FROM zzz_wellness_profile p
		WHERE p.deleted = false AND `+cond+`
		ORDER BY p.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	findings := make([]Finding, 0)
	for rows.Next() {
		var id int64
		var name string
		var budgets, scenarios int
		if err := rows.Scan(&id, &name, &budgets, &scenarios); err != nil {
			return nil, err
		}
		issues := wellnessIncompleteIssues(budgets, scenarios)
		if len(issues) == 0 {
			continue
		}
		findings = append(findings, Finding{
			Code: "wellness.profile_incomplete", Severity: SeverityWarning, Category: CategoryWellness,
			EntityType: "wellness_profile", EntityID: strconv.FormatInt(id, 10), EntityName: name,
			Message:    "健康档案缺少预算或健康寿命情景",
			Detail:     fmt.Sprintf("档案 #%d「%s」：%s（仅作规划建议，不自动写入退休方案）", id, name, strings.Join(issues, "；")),
			NavigateTo: "/asset?tab=wellness",
		})
	}
	return findings, rows.Err()
}

// checkWellnessBudgetUnconfirmed 提示最新健康预算未确认或金额为 0（只读建议）。
func checkWellnessBudgetUnconfirmed(ctx context.Context, repo *Repository, scope AccessScope) ([]Finding, error) {
	cond, args := wellnessProfileScopeFilter("p", scope)
	rows, err := repo.query(ctx, `SELECT p.id, p.name, b.id, b.name, b.data_quality, b.source,
		(b.medical_expense_monthly = 0 AND b.long_term_care_monthly = 0),
		to_char(b.as_of, 'YYYY-MM-DD'), b.medical_expense_monthly::text, b.long_term_care_monthly::text
		FROM zzz_wellness_profile p
		JOIN LATERAL (
			SELECT * FROM zzz_wellness_budget b WHERE b.profile_id = p.id AND b.deleted = false
			ORDER BY b.as_of DESC, b.updated_at DESC, b.id DESC LIMIT 1
		) b ON true
		WHERE p.deleted = false AND `+cond+`
		ORDER BY p.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	findings := make([]Finding, 0)
	for rows.Next() {
		var profileID, budgetID int64
		var profileName, budgetName, quality, source, asOf, medical, care string
		var zeroAmounts bool
		if err := rows.Scan(&profileID, &profileName, &budgetID, &budgetName, &quality, &source,
			&zeroAmounts, &asOf, &medical, &care); err != nil {
			return nil, err
		}
		issues := wellnessBudgetIssues(quality, zeroAmounts)
		if len(issues) == 0 {
			continue
		}
		findings = append(findings, Finding{
			Code: "wellness.budget_unconfirmed", Severity: SeverityWarning, Category: CategoryWellness,
			EntityType: "wellness_budget", EntityID: strconv.FormatInt(budgetID, 10), EntityName: budgetName,
			Message: "健康预算数据质量或金额需要用户确认",
			Detail: fmt.Sprintf("档案 #%d「%s」预算 #%d「%s」（来源 %s，基准日 %s，医疗 %s/月，长期照护 %s/月）：%s；仅作规划建议，不自动修改退休方案",
				profileID, profileName, budgetID, budgetName, source, asOf, medical, care, strings.Join(issues, "；")),
			NavigateTo: "/asset?tab=wellness",
		})
	}
	return findings, rows.Err()
}

// checkWellnessInsuranceGap 给出保险保障参考缺口（只读，不构成理赔或临床结论）。
func checkWellnessInsuranceGap(ctx context.Context, repo *Repository, scope AccessScope) ([]Finding, error) {
	cond, args := wellnessProfileScopeFilter("p", scope)
	rows, err := repo.query(ctx, `SELECT p.id, p.name, p.subject_id, b.id, b.name,
		(SELECT COUNT(*) FROM zzz_insurance_policy ip WHERE ip.deleted = false AND ip.status = 'active' AND ip.subject_id = p.subject_id)::int,
		(COALESCE((
			SELECT SUM(ip.coverage_amount) FROM zzz_insurance_policy ip
			WHERE ip.deleted = false AND ip.status = 'active' AND ip.subject_id = p.subject_id AND UPPER(ip.currency) = 'CNY'
		), 0) > 0),
		b.medical_expense_monthly::text, b.long_term_care_monthly::text
		FROM zzz_wellness_profile p
		JOIN LATERAL (
			SELECT * FROM zzz_wellness_budget b WHERE b.profile_id = p.id AND b.deleted = false
			ORDER BY b.as_of DESC, b.updated_at DESC, b.id DESC LIMIT 1
		) b ON true
		WHERE p.deleted = false AND p.subject_id IS NOT NULL
			AND (b.medical_expense_monthly > 0 OR b.long_term_care_monthly > 0) AND `+cond+`
		ORDER BY p.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	findings := make([]Finding, 0)
	for rows.Next() {
		var profileID, subjectID, budgetID int64
		var profileName, budgetName, medical, care string
		var activePolicies int
		var hasCNYCoverage bool
		if err := rows.Scan(&profileID, &profileName, &subjectID, &budgetID, &budgetName,
			&activePolicies, &hasCNYCoverage, &medical, &care); err != nil {
			return nil, err
		}
		if !wellnessInsuranceGap(activePolicies, hasCNYCoverage) {
			continue
		}
		findings = append(findings, Finding{
			Code: "wellness.insurance_coverage_gap", Severity: SeverityWarning, Category: CategoryWellness,
			EntityType: "wellness_profile", EntityID: strconv.FormatInt(profileID, 10), EntityName: profileName,
			Message: "健康规划预算缺少有效 CNY 保险保障记录（仅参考）",
			Detail: fmt.Sprintf("档案 #%d「%s」（主体 #%d）关联预算 #%d「%s」：医疗 %s/月、长期照护 %s/月；主体有效保单 %d 张、CNY 保障保额是否大于 0=%t；仅作规划参考，不代表实际理赔/诊断结论，不自动修改保单",
				profileID, profileName, subjectID, budgetID, budgetName, medical, care, activePolicies, hasCNYCoverage),
			NavigateTo: "/asset?tab=wellness",
		})
	}
	return findings, rows.Err()
}
