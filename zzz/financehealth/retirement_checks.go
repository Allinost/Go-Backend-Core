package financehealth

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

func retirementPlanScopeFilter(alias string, scope AccessScope) (string, []any) {
	if scope.All {
		return "TRUE", nil
	}
	col := alias + ".subject_id"
	owner := alias + ".owner_user_id"
	cond := "((" + owner + " = ?) OR (" + col + " IS NOT NULL AND " + col + " IN (SELECT s.id FROM zzz_fin_subject s WHERE s.deleted = false AND (s.owner_user_id = ? OR EXISTS (SELECT 1 FROM zzz_fin_subject_member m WHERE m.subject_id = s.id AND m.user_id = ?)))))"
	return cond, []any{scope.UserID, scope.UserID, scope.UserID}
}

func checkRetirementPlanIncomplete(ctx context.Context, repo *Repository, scope AccessScope) ([]Finding, error) {
	cond, args := retirementPlanScopeFilter("p", scope)
	rows, err := repo.query(ctx, `SELECT p.id, p.name,
		(SELECT COUNT(*) FROM zzz_retirement_stage st WHERE st.plan_id = p.id) AS stages,
		COALESCE(to_char(p.planned_full_retirement_date, 'YYYY-MM-DD'), ''),
		COALESCE(to_char(p.planned_transition_date, 'YYYY-MM-DD'), '')
		FROM zzz_retirement_plan p
		WHERE p.deleted = false AND p.status = 'active' AND `+cond+`
		ORDER BY p.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	findings := make([]Finding, 0)
	for rows.Next() {
		var id int64
		var name, fullDate, transitionDate string
		var stages int
		if err := rows.Scan(&id, &name, &stages, &fullDate, &transitionDate); err != nil {
			return nil, err
		}
		issues := make([]string, 0)
		if stages == 0 {
			issues = append(issues, "未配置收入/支出阶段(stages)")
		}
		if fullDate == "" {
			issues = append(issues, "缺少计划完全退休日期(planned_full_retirement_date)")
		}
		if transitionDate == "" {
			issues = append(issues, "缺少职业转轨日期(planned_transition_date)")
		}
		if len(issues) == 0 {
			continue
		}
		severity := SeverityWarning
		if stages == 0 {
			severity = SeverityError
		}
		findings = append(findings, Finding{
			Code: "retirement.plan_incomplete", Severity: severity, Category: CategoryRetirement,
			EntityType: "retirement_plan", EntityID: strconv.FormatInt(id, 10), EntityName: name,
			Message:    "退休方案关键参数不完整",
			Detail:     "方案 #" + strconv.FormatInt(id, 10) + "：" + strings.Join(issues, "；"),
			NavigateTo: "/asset?tab=retirement",
		})
	}
	return findings, rows.Err()
}

func checkRetirementAccountLinks(ctx context.Context, repo *Repository, scope AccessScope) ([]Finding, error) {
	cond, args := retirementPlanScopeFilter("p", scope)
	rows, err := repo.query(ctx, `SELECT p.id, p.name, l.id, l.account_kind, l.account_id, l.asset_class
		FROM zzz_retirement_asset_link l
		JOIN zzz_retirement_plan p ON p.id = l.plan_id AND p.deleted = false
		WHERE l.account_kind IN ('asset', 'ia') AND `+cond+`
		  AND (
		    (l.account_kind = 'asset' AND (
		      CASE WHEN l.account_id ~ '^[0-9]+$' THEN NOT EXISTS (
		        SELECT 1 FROM zzz_asset_account a WHERE a.id = l.account_id::bigint AND a.deleted = false
		      ) ELSE true END))
		    OR (l.account_kind = 'ia' AND NOT EXISTS (
		      SELECT 1 FROM zzz_ia_accounts ia WHERE ia.id = l.account_id
		    ))
		  )
		ORDER BY p.id, l.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	findings := make([]Finding, 0)
	for rows.Next() {
		var planID, linkID int64
		var planName, kind, accountID, class string
		if err := rows.Scan(&planID, &planName, &linkID, &kind, &accountID, &class); err != nil {
			return nil, err
		}
		findings = append(findings, Finding{
			Code: "retirement.account_missing", Severity: SeverityError, Category: CategoryRetirement,
			EntityType: "retirement_asset_link", EntityID: strconv.FormatInt(linkID, 10),
			EntityName: planName,
			Message:    "退休方案引用了不存在的账户",
			Detail:     fmt.Sprintf("方案 #%d「%s」关联账户 %s:%s 不存在或已删除（资产类别 %s）", planID, planName, kind, accountID, class),
			NavigateTo: "/asset?tab=retirement",
		})
	}
	return findings, rows.Err()
}

func checkRetirementShareExceeded(ctx context.Context, repo *Repository, scope AccessScope) ([]Finding, error) {
	cond, args := retirementPlanScopeFilter("p", scope)
	rows, err := repo.query(ctx, `WITH usage AS (
			SELECT l.account_kind, l.account_id,
			       SUM(l.share_percent) AS retirement_share,
			       COALESCE((SELECT SUM(g.share_percent) / 100.0
			           FROM zzz_goal_account_share g JOIN zzz_goal gl ON gl.id = g.goal_id AND gl.deleted = false
			           WHERE g.account_kind = l.account_kind AND g.account_id = l.account_id), 0) AS goal_share
			FROM zzz_retirement_asset_link l
			JOIN zzz_retirement_plan p ON p.id = l.plan_id AND p.deleted = false
			WHERE l.account_kind IN ('asset', 'ia') AND `+cond+`
			GROUP BY l.account_kind, l.account_id
		)
		SELECT account_kind, account_id, retirement_share::float8, goal_share::float8
		FROM usage WHERE retirement_share + goal_share > 1.000001
		ORDER BY account_id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	findings := make([]Finding, 0)
	for rows.Next() {
		var kind, accountID string
		var retShare, goalShare float64
		if err := rows.Scan(&kind, &accountID, &retShare, &goalShare); err != nil {
			return nil, err
		}
		findings = append(findings, Finding{
			Code: "retirement.share_exceeded", Severity: SeverityError, Category: CategoryRetirement,
			EntityType: "account_share", EntityID: kind + ":" + accountID, EntityName: kind + ":" + accountID,
			Message: "账户在退休方案与 Goals 中的份额合计超过 100%",
			Detail: fmt.Sprintf("账户 %s:%s 退休方案占用 %.2f%% + Goals 占用 %.2f%% = %.2f%% > 100%%",
				kind, accountID, retShare*100, goalShare*100, (retShare+goalShare)*100),
			NavigateTo: "/asset?tab=retirement",
		})
	}
	return findings, rows.Err()
}

func checkRetirementBenefitUnconfirmed(ctx context.Context, repo *Repository, scope AccessScope) ([]Finding, error) {
	cond, args := retirementPlanScopeFilter("p", scope)
	rows, err := repo.query(ctx, `SELECT p.id, p.name, b.id, b.name, b.benefit_type,
		COALESCE(to_char(b.available_date, 'YYYY-MM'), ''), COALESCE(b.available_age, 0),
		COALESCE(to_char(b.vesting_date, 'YYYY-MM'), ''), b.data_quality
		FROM zzz_retirement_benefit b
		JOIN zzz_retirement_plan p ON p.id = b.plan_id AND p.deleted = false
		WHERE p.status <> 'archived' AND `+cond+`
		ORDER BY p.id, b.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	findings := make([]Finding, 0)
	for rows.Next() {
		var planID, benefitID int64
		var planName, name, btype, availDate, vestDate, quality string
		var availAge int
		if err := rows.Scan(&planID, &planName, &benefitID, &name, &btype, &availDate, &availAge, &vestDate, &quality); err != nil {
			return nil, err
		}
		issues := make([]string, 0)
		if availDate == "" && availAge == 0 {
			issues = append(issues, "领取日期/年龄缺失")
		}
		if btype == "enterprise_annuity" && vestDate == "" {
			issues = append(issues, "企业年金归属日期未确认")
		}
		if quality != "verified" {
			issues = append(issues, "数据质量标记为 "+quality+"（未核实）")
		}
		if len(issues) == 0 {
			continue
		}
		findings = append(findings, Finding{
			Code: "retirement.benefit_unconfirmed", Severity: SeverityWarning, Category: CategoryRetirement,
			EntityType: "retirement_benefit", EntityID: strconv.FormatInt(benefitID, 10),
			EntityName: name,
			Message:    "退休福利/养老金参数待核实",
			Detail:     fmt.Sprintf("方案 #%d「%s」福利 #%d「%s」(%s)：%s", planID, planName, benefitID, name, btype, strings.Join(issues, "；")),
			NavigateTo: "/asset?tab=retirement",
		})
	}
	return findings, rows.Err()
}

func checkRetirementPremiumDuplicateRisk(ctx context.Context, repo *Repository, scope AccessScope) ([]Finding, error) {
	cond, args := retirementPlanScopeFilter("p", scope)
	rows, err := repo.query(ctx, `SELECT p.id, p.name, COUNT(e.id)
		FROM zzz_retirement_plan p
		JOIN zzz_retirement_cashflow_event e ON e.plan_id = p.id AND e.direction = 'expense'
		  AND e.event_type IN ('insurance', 'insurance_premium')
		WHERE p.deleted = false AND p.expense_includes_insurance = true AND `+cond+`
		GROUP BY p.id, p.name ORDER BY p.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	findings := make([]Finding, 0)
	for rows.Next() {
		var id int64
		var name string
		var count int
		if err := rows.Scan(&id, &name, &count); err != nil {
			return nil, err
		}
		findings = append(findings, Finding{
			Code: "retirement.premium_duplicate_risk", Severity: SeverityWarning, Category: CategoryRetirement,
			EntityType: "retirement_plan", EntityID: strconv.FormatInt(id, 10), EntityName: name,
			Message:    "保险保费可能重复计入",
			Detail:     fmt.Sprintf("方案 #%d「%s」声明月生活支出已含保险保费(expense_includes_insurance=true)，但同时存在 %d 条保险缴费事件", id, name, count),
			NavigateTo: "/asset?tab=retirement",
		})
	}
	return findings, rows.Err()
}

func checkRetirementHighSWR(ctx context.Context, repo *Repository, scope AccessScope) ([]Finding, error) {
	cond, args := retirementPlanScopeFilter("p", scope)
	rows, err := repo.query(ctx, `SELECT p.id, p.name, p.safe_withdrawal_rate::float8, p.life_expectancy_age,
		EXTRACT(YEAR FROM age(p.base_date, p.birth_date))::int AS age_now
		FROM zzz_retirement_plan p
		WHERE p.deleted = false AND p.status <> 'archived' AND p.safe_withdrawal_rate > 0.04 AND `+cond+`
		ORDER BY p.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	findings := make([]Finding, 0)
	for rows.Next() {
		var id int64
		var name string
		var swr float64
		var lifeAge, ageNow int
		if err := rows.Scan(&id, &name, &swr, &lifeAge, &ageNow); err != nil {
			return nil, err
		}
		if lifeAge-ageNow <= 40 {
			continue
		}
		findings = append(findings, Finding{
			Code: "retirement.high_swr", Severity: SeverityWarning, Category: CategoryRetirement,
			EntityType: "retirement_plan", EntityID: strconv.FormatInt(id, 10), EntityName: name,
			Message:    "高提取率叠加长退休期风险偏高",
			Detail:     fmt.Sprintf("方案 #%d「%s」safe_withdrawal_rate=%.1f%% 且预计退休期约 %d 年（基准日年龄 %d，预期寿命 %d），建议谨慎评估长寿/顺序风险", id, name, swr*100, lifeAge-ageNow, ageNow, lifeAge),
			NavigateTo: "/asset?tab=retirement",
		})
	}
	return findings, rows.Err()
}

func checkRetirementSpendingBaseline(ctx context.Context, repo *Repository, scope AccessScope) ([]Finding, error) {
	cond, args := retirementPlanScopeFilter("p", scope)
	rows, err := repo.query(ctx, `SELECT p.id, p.name,
		(COUNT(DISTINCT date_trunc('month', j.occurred_at)) FILTER (
			WHERE j.occurred_at >= date_trunc('month', CURRENT_DATE) - INTERVAL '11 months'
		))::int AS covered_months,
		COALESCE(to_char(MAX(j.occurred_at), 'YYYY-MM'), '') AS latest_month,
		COALESCE(MAX(j.occurred_at) < date_trunc('month', CURRENT_DATE) - INTERVAL '1 month', false) AS stale
		FROM zzz_retirement_plan p
		LEFT JOIN zzz_asset_journal j ON j.subject_id = p.subject_id
			AND j.status = 'posted' AND j.entry_type = 'expense'
		WHERE p.deleted = false AND p.status = 'active' AND p.subject_id IS NOT NULL AND `+cond+`
		GROUP BY p.id, p.name
		ORDER BY p.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	findings := make([]Finding, 0)
	for rows.Next() {
		var planID int64
		var planName, latestMonth string
		var covered int
		var stale bool
		if err := rows.Scan(&planID, &planName, &covered, &latestMonth, &stale); err != nil {
			return nil, err
		}
		// 没有历史已过账支出时由 derive-baseline 给出覆盖 0 告警，这里不重复制造 finding。
		if latestMonth == "" {
			continue
		}
		if !stale && covered >= 6 {
			continue
		}
		issues := make([]string, 0, 2)
		if covered < 6 {
			issues = append(issues, fmt.Sprintf("近 12 个月仅覆盖 %d 个月（建议至少 6 个月）", covered))
		}
		if stale {
			issues = append(issues, fmt.Sprintf("最新已过账支出月份为 %s（已早于上月）", latestMonth))
		}
		findings = append(findings, Finding{
			Code: "retirement.spending_baseline_stale", Severity: SeverityWarning, Category: CategoryRetirement,
			EntityType: "retirement_plan", EntityID: strconv.FormatInt(planID, 10), EntityName: planName,
			Message:    "退休方案支出基线覆盖不足或过旧",
			Detail:     fmt.Sprintf("方案 #%d「%s」：%s；请补全近 12 个月已过账支出流水后重新派生基线（不会自动修改财务假设）", planID, planName, strings.Join(issues, "；")),
			NavigateTo: "/asset?tab=retirement",
		})
	}
	return findings, rows.Err()
}

func checkRetirementLatestRun(ctx context.Context, repo *Repository, scope AccessScope) ([]Finding, error) {
	cond, args := retirementPlanScopeFilter("p", scope)
	rows, err := repo.query(ctx, `SELECT p.id, p.name, p.updated_at,
		COALESCE(r.id, 0), COALESCE(r.created_at, TIMESTAMPTZ '1970-01-01 00:00:00+00'),
		COALESCE(r.result_summary::text, '{}'), sf.latest
		FROM zzz_retirement_plan p
		LEFT JOIN LATERAL (
			SELECT id, created_at, result_summary FROM zzz_retirement_simulation_run
			WHERE plan_id = p.id ORDER BY created_at DESC, id DESC LIMIT 1
		) r ON true
		LEFT JOIN LATERAL (
			SELECT MAX(src.ts) AS latest FROM (
				SELECT a.updated_at AS ts FROM zzz_asset_account a
				WHERE a.deleted = false AND a.subject_id = p.subject_id
				UNION ALL
				SELECT COALESCE(j.posted_at, j.created_at) AS ts FROM zzz_asset_journal j
				WHERE j.subject_id = p.subject_id AND j.status = 'posted'
				UNION ALL
				SELECT ip.updated_at FROM zzz_insurance_policy ip
				WHERE ip.deleted = false AND ip.subject_id = p.subject_id
				UNION ALL
				SELECT ipr.updated_at FROM zzz_insurance_premium ipr
				JOIN zzz_insurance_policy ip ON ip.id = ipr.policy_id AND ip.deleted = false
				WHERE ip.subject_id = p.subject_id
				UNION ALL
				SELECT ia.updated_at FROM zzz_ia_accounts ia
				WHERE ia.subject_id = p.subject_id
				UNION ALL
				SELECT la.updated_at FROM zzz_asset_account la
				JOIN zzz_retirement_asset_link l ON l.plan_id = p.id AND l.account_kind = 'asset' AND l.account_id = la.id::text
				WHERE la.deleted = false
				UNION ALL
				SELECT lia.updated_at FROM zzz_ia_accounts lia
				JOIN zzz_retirement_asset_link l ON l.plan_id = p.id AND l.account_kind = 'ia' AND l.account_id = lia.id
			) src
		) sf ON true
		WHERE p.deleted = false AND p.status = 'active' AND `+cond+`
		ORDER BY p.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	findings := make([]Finding, 0)
	for rows.Next() {
		var planID, runID int64
		var planName, summaryRaw string
		var updatedAt, runCreated time.Time
		var sourceLatest sql.NullTime
		if err := rows.Scan(&planID, &planName, &updatedAt, &runID, &runCreated, &summaryRaw, &sourceLatest); err != nil {
			return nil, err
		}
		if runID == 0 {
			continue
		}
		runAt := runCreated.Format("2006-01-02 15:04:05")
		var parsed struct {
			Summary struct {
				Depleted bool `json:"depleted"`
				RiskGate struct {
					Passed bool `json:"passed"`
					Checks []struct {
						Code    string `json:"code"`
						Passed  bool   `json:"passed"`
						Message string `json:"message"`
					} `json:"checks"`
				} `json:"risk_gate"`
			} `json:"summary"`
			ScenarioComparison []struct {
				ScenarioCode string `json:"scenario_code"`
				Summary      struct {
					Depleted       bool   `json:"depleted"`
					DepletionMonth string `json:"depletion_month"`
				} `json:"summary"`
			} `json:"scenario_comparison"`
		}
		_ = json.Unmarshal([]byte(summaryRaw), &parsed)
		// 1) 压力情景提前耗尽
		for _, sc := range parsed.ScenarioComparison {
			if sc.ScenarioCode == "stress" && sc.Summary.Depleted {
				findings = append(findings, Finding{
					Code: "retirement.stress_depleted", Severity: SeverityError, Category: CategoryRetirement,
					EntityType: "retirement_plan", EntityID: strconv.FormatInt(planID, 10), EntityName: planName,
					Message:    "退休方案压力情景下资产提前耗尽",
					Detail:     fmt.Sprintf("方案 #%d「%s」最新模拟快照 #%d（%s）压力情景在 %s 耗尽", planID, planName, runID, runAt, emptyDash(sc.Summary.DepletionMonth)),
					NavigateTo: "/asset?tab=retirement",
				})
				break
			}
		}
		// 2) 风险门禁未通过
		if !parsed.Summary.RiskGate.Passed {
			var failed []string
			for _, c := range parsed.Summary.RiskGate.Checks {
				if !c.Passed {
					failed = append(failed, c.Message)
				}
			}
			if len(failed) == 0 && parsed.Summary.Depleted {
				failed = append(failed, "基准情景资产提前耗尽")
			}
			findings = append(findings, Finding{
				Code: "retirement.risk_gate_failed", Severity: SeverityWarning, Category: CategoryRetirement,
				EntityType: "retirement_plan", EntityID: strconv.FormatInt(planID, 10), EntityName: planName,
				Message:    "退休方案最新模拟风险门禁未通过",
				Detail:     fmt.Sprintf("方案 #%d「%s」最新模拟快照 #%d（%s）：%s", planID, planName, runID, runAt, strings.Join(failed, "；")),
				NavigateTo: "/asset?tab=retirement",
			})
		}
		// 3) 模拟快照落后于方案更新
		if updatedAt.After(runCreated) {
			findings = append(findings, Finding{
				Code: "retirement.simulation_stale", Severity: SeverityInfo, Category: CategoryRetirement,
				EntityType: "retirement_plan", EntityID: strconv.FormatInt(planID, 10), EntityName: planName,
				Message: "退休方案在最新模拟快照后已修改",
				Detail: fmt.Sprintf("方案 #%d「%s」更新于 %s，最新快照 #%d 创建于 %s；请重新模拟并保存 run",
					planID, planName, updatedAt.Format("2006-01-02 15:04:05"), runID, runAt),
				NavigateTo: "/asset?tab=retirement",
			})
		}
		// 4) 模拟快照落后于关联财富/保险/账本/IA 源数据更新
		if sourceLatest.Valid && !sourceLatest.Time.IsZero() && runCreated.Before(sourceLatest.Time) {
			findings = append(findings, Finding{
				Code: "retirement.simulation_source_stale", Severity: SeverityInfo, Category: CategoryRetirement,
				EntityType: "retirement_plan", EntityID: strconv.FormatInt(planID, 10), EntityName: planName,
				Message: "退休方案模拟快照落后于关联源数据更新",
				Detail: fmt.Sprintf("方案 #%d「%s」最新快照 #%d 创建于 %s，但关联财富/账本/保险/IA 数据最近更新于 %s；请重新派生基线或重新计算以对齐最新数据",
					planID, planName, runID, runAt, sourceLatest.Time.Format("2006-01-02 15:04:05")),
				NavigateTo: "/asset?tab=retirement",
			})
		}
	}
	return findings, rows.Err()
}

func emptyDash(v string) string {
	if strings.TrimSpace(v) == "" {
		return "-"
	}
	return v
}
