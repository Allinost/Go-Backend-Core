package financehealth

import (
	"context"
	"fmt"
	"math"
	"strconv"
)

func rebalanceTargetIssue(targetCount int, targetSum float64) string {
	if targetCount == 0 {
		return "未配置目标权重"
	}
	if math.Abs(targetSum-100) > 0.01 {
		return fmt.Sprintf("目标权重合计为 %.2f%%（应以 100%% 为准）", targetSum)
	}
	return ""
}

// checkRebalanceTargetWeights 提示活跃再平衡模型缺少目标或目标权重合计不为 100%（只读提醒，不自动改目标）。
func checkRebalanceTargetWeights(ctx context.Context, repo *Repository, scope AccessScope) ([]Finding, error) {
	cond, args := goalScopeFilter("p", scope)
	rows, err := repo.query(ctx, `SELECT p.id, p.name, COUNT(t.id)::int, COALESCE(SUM(t.target_percent), 0)::float8
		FROM zzz_rebalance_profile p
		LEFT JOIN zzz_rebalance_target t ON t.profile_id = p.id
		WHERE p.deleted = false AND p.status = 'active' AND `+cond+`
		GROUP BY p.id, p.name
		ORDER BY p.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	findings := make([]Finding, 0)
	for rows.Next() {
		var id int64
		var name string
		var count int
		var sum float64
		if err := rows.Scan(&id, &name, &count, &sum); err != nil {
			return nil, err
		}
		issue := rebalanceTargetIssue(count, sum)
		if issue == "" {
			continue
		}
		findings = append(findings, Finding{
			Code: "rebalance.target_weight_invalid", Severity: SeverityWarning, Category: CategoryRebalance,
			EntityType: "rebalance_profile", EntityID: strconv.FormatInt(id, 10), EntityName: name,
			Message: "再平衡模型目标权重缺失或合计异常",
			Detail: fmt.Sprintf("再平衡模型「%s」(#%d) 有 %d 条目标，%s；请检查目标权重配置，本检查仅提示，不自动修改目标",
				name, id, count, issue),
			NavigateTo: "/asset?tab=rebalance",
		})
	}
	return findings, rows.Err()
}
