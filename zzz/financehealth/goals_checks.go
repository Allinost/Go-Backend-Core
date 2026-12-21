package financehealth

import (
	"context"
	"fmt"
	"strconv"
)

// goalScopeFilter 与 goals 模块的 owner/主体成员隔离口径一致。
func goalScopeFilter(alias string, scope AccessScope) (string, []any) {
	if scope.All {
		return "TRUE", nil
	}
	cond := "((" + alias + ".owner_user_id = ?) OR (" + alias + ".subject_id IS NOT NULL AND EXISTS (" +
		"SELECT 1 FROM zzz_fin_subject s WHERE s.id = " + alias + ".subject_id AND s.deleted = false AND (" +
		"s.owner_user_id = ? OR EXISTS (SELECT 1 FROM zzz_fin_subject_member m WHERE m.subject_id = s.id AND m.user_id = ?)))))"
	return cond, []any{scope.UserID, scope.UserID, scope.UserID}
}

func goalOverdueMessage(days int) string {
	return fmt.Sprintf("已逾期 %d 天", days)
}

// checkGoalsTargetOverdue 提示活跃理财目标已过目标日期（只读提醒，不自动修改目标状态/金额）。
func checkGoalsTargetOverdue(ctx context.Context, repo *Repository, scope AccessScope) ([]Finding, error) {
	cond, args := goalScopeFilter("g", scope)
	rows, err := repo.query(ctx, `SELECT g.id, g.name, g.target_amount::text, g.target_date::text,
			(CURRENT_DATE - g.target_date)
		FROM zzz_goal g
		WHERE g.deleted = false AND g.status = 'active' AND g.target_date < CURRENT_DATE AND `+cond+`
		ORDER BY g.target_date, g.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	findings := make([]Finding, 0)
	for rows.Next() {
		var id int64
		var name, targetAmount, targetDate string
		var overdueDays int
		if err := rows.Scan(&id, &name, &targetAmount, &targetDate, &overdueDays); err != nil {
			return nil, err
		}
		findings = append(findings, Finding{
			Code: "goals.target_overdue", Severity: SeverityWarning, Category: CategoryGoals,
			EntityType: "goal", EntityID: strconv.FormatInt(id, 10), EntityName: name,
			Message: "理财目标已过目标日期但仍为活跃状态",
			Detail: fmt.Sprintf("理财目标「%s」(#%d) 目标金额 %s，目标日期 %s（%s）；请复核是否达成、调整日期或归档，本检查不自动修改目标",
				name, id, targetAmount, targetDate, goalOverdueMessage(overdueDays)),
			NavigateTo: "/asset?tab=goals",
		})
	}
	return findings, rows.Err()
}

// checkGoalsNoAccountShares 提示活跃理财目标尚未关联任何正份额账户，当前价值无法计算进度。
func checkGoalsNoAccountShares(ctx context.Context, repo *Repository, scope AccessScope) ([]Finding, error) {
	cond, args := goalScopeFilter("g", scope)
	rows, err := repo.query(ctx, `SELECT g.id, g.name, g.target_amount::text, g.target_date::text
		FROM zzz_goal g
		WHERE g.deleted = false AND g.status = 'active' AND `+cond+`
			AND NOT EXISTS (
				SELECT 1 FROM zzz_goal_account_share s WHERE s.goal_id = g.id AND s.share_percent > 0
			)
		ORDER BY g.target_date, g.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	findings := make([]Finding, 0)
	for rows.Next() {
		var id int64
		var name, targetAmount, targetDate string
		if err := rows.Scan(&id, &name, &targetAmount, &targetDate); err != nil {
			return nil, err
		}
		findings = append(findings, Finding{
			Code: "goals.no_account_shares", Severity: SeverityWarning, Category: CategoryGoals,
			EntityType: "goal", EntityID: strconv.FormatInt(id, 10), EntityName: name,
			Message: "理财目标尚未关联账户份额",
			Detail: fmt.Sprintf("理财目标「%s」(#%d) 目标金额 %s，目标日期 %s，但未设置任何正份额账户，无法计算当前价值与进度；请在目标份额中绑定资产账户或 IA 账户，本检查不自动写入",
				name, id, targetAmount, targetDate),
			NavigateTo: "/asset?tab=goals",
		})
	}
	return findings, rows.Err()
}
