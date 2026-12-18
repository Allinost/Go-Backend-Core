package financehealth

import (
	"context"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFinanceHealthRetirementCheckersPostgres(t *testing.T) {
	ctx := context.Background()
	svc, repo := newPGHealthService(t)
	all := AccessScope{All: true}

	var subjectID int64
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO zzz_fin_subject (name, subject_type, owner_user_id, status)
		VALUES ('退休健康主体', 'person', 7, 'active') RETURNING id`).Scan(&subjectID))

	var accountID int64
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO zzz_asset_account
		(name, account_type, currency, balance, status, deleted, subject_id)
		VALUES ('退休关联账户', 'investment', 'CNY', 100000, 'active', false, ?) RETURNING id`, subjectID).Scan(&accountID))

	// 方案 A：active + 缺阶段/缺日期 + SWR 5% + 长退休期 + 月支出含保费。
	var planID int64
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO zzz_retirement_plan
		(subject_id, owner_user_id, name, base_date, birth_date, life_expectancy_age,
		 safe_withdrawal_rate, expense_includes_insurance, status, updated_at)
		VALUES (?, 7, '退休检查方案', DATE '2026-01-01', DATE '1980-01-01', 90,
		 0.05, true, 'active', now()) RETURNING id`, subjectID).Scan(&planID))

	_, err := repo.exec(ctx, `INSERT INTO zzz_retirement_benefit
		(plan_id, benefit_type, name, data_quality, payout_mode, payout_amount)
		VALUES (?, 'enterprise_annuity', '企业年金', 'unverified', 'monthly', 1000)`, planID)
	require.NoError(t, err)

	_, err = repo.exec(ctx, `INSERT INTO zzz_retirement_cashflow_event
		(plan_id, event_type, name, direction, frequency, start_date, amount)
		VALUES (?, 'insurance', '医疗险保费', 'expense', 'yearly', DATE '2026-01-01', 6000)`, planID)
	require.NoError(t, err)

	// 关联不存在账户 + 账户份额与 Goals 合计超过 100%。
	_, err = repo.exec(ctx, `INSERT INTO zzz_retirement_asset_link
		(plan_id, account_kind, account_id, share_percent, asset_class)
		VALUES (?, 'asset', '999999', 0.5, 'equity'), (?, 'asset', ?, 0.6, 'equity')`,
		planID, planID, strconv.FormatInt(accountID, 10))
	require.NoError(t, err)

	var goalID int64
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO zzz_goal
		(subject_id, owner_user_id, name, target_date, status)
		VALUES (?, 7, '购房目标', DATE '2032-01-01', 'active') RETURNING id`, subjectID).Scan(&goalID))
	_, err = repo.exec(ctx, `INSERT INTO zzz_goal_account_share
		(goal_id, account_kind, account_id, share_percent)
		VALUES (?, 'asset', ?, 50)`, goalID, strconv.FormatInt(accountID, 10))
	require.NoError(t, err)

	// 最新快照：压力情景耗尽 + 风险门禁失败 + 快照早于方案更新时间。
	_, err = repo.exec(ctx, `INSERT INTO zzz_retirement_simulation_run
		(plan_id, scenario_code, engine_version, input_hash, result_summary, created_at)
		VALUES (?, 'base', 'retirement-engine-1.0.0', 'hash-retirement-health', CAST(? AS jsonb), now() - interval '10 days')`,
		planID, `{
			"summary": {
				"depleted": false,
				"risk_gate": {
					"passed": false,
					"checks": [{"code": "mc_success", "passed": false, "message": "成功率不足"}]
				}
			},
			"scenario_comparison": [
				{"scenario_code": "stress", "summary": {"depleted": true, "depletion_month": "2048-05"}}
			]
		}`)
	require.NoError(t, err)

	// 账本只有 5 个月前的 1 笔已过账支出：覆盖 1/12 且过旧，应触发 spending_baseline_stale。
	_, err = repo.exec(ctx, `INSERT INTO zzz_asset_journal
		(subject_id, entry_type, occurred_at, note, source, status)
		VALUES (?, 'expense', date_trunc('month', CURRENT_DATE) - interval '5 months', '历史支出', 'manual', 'posted')`, subjectID)
	require.NoError(t, err)

	// 方案 B：run 晚于方案更新但早于关联源数据更新，应触发 simulation_source_stale 而非 simulation_stale。
	var plan2ID int64
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO zzz_retirement_plan
		(subject_id, owner_user_id, name, base_date, birth_date, life_expectancy_age,
		 safe_withdrawal_rate, status, updated_at)
		VALUES (?, 7, '退休来源陈旧方案', DATE '2026-01-01', DATE '1980-01-01', 90, 0.03, 'active', now() - interval '2 hours')
		RETURNING id`, subjectID).Scan(&plan2ID))
	_, err = repo.exec(ctx, `INSERT INTO zzz_retirement_simulation_run
		(plan_id, scenario_code, engine_version, input_hash, result_summary, created_at)
		VALUES (?, 'base', 'retirement-engine-1.0.0', 'hash-retirement-source', CAST(? AS jsonb), now() - interval '1 hour')`,
		plan2ID, `{"summary":{"depleted":false,"risk_gate":{"passed":true,"checks":[]}},"scenario_comparison":[]}`)
	require.NoError(t, err)
	_, err = repo.exec(ctx, `UPDATE zzz_asset_account SET updated_at = now() - interval '30 minutes' WHERE id = ?`, accountID)
	require.NoError(t, err)

	resp, err := svc.Run(ctx, CategoryRetirement, all)
	require.NoError(t, err)
	require.NotEmpty(t, resp.Findings)

	planEntityID := strconv.FormatInt(planID, 10)
	plan2EntityID := strconv.FormatInt(plan2ID, 10)
	require.True(t, hasFinding(resp, "retirement.plan_incomplete", planEntityID))
	require.True(t, hasFinding(resp, "retirement.premium_duplicate_risk", planEntityID))
	require.True(t, hasFinding(resp, "retirement.high_swr", planEntityID))
	require.True(t, hasFinding(resp, "retirement.stress_depleted", planEntityID))
	require.True(t, hasFinding(resp, "retirement.risk_gate_failed", planEntityID))
	require.True(t, hasFinding(resp, "retirement.simulation_stale", planEntityID))
	require.True(t, hasFinding(resp, "retirement.simulation_source_stale", planEntityID))
	require.True(t, hasFinding(resp, "retirement.spending_baseline_stale", planEntityID))
	require.True(t, hasFinding(resp, "retirement.benefit_unconfirmed", ""))
	require.True(t, hasFinding(resp, "retirement.account_missing", ""))
	require.True(t, hasFinding(resp, "retirement.share_exceeded", "asset:"+strconv.FormatInt(accountID, 10)))
	require.True(t, hasFinding(resp, "retirement.simulation_source_stale", plan2EntityID))
	require.False(t, hasFinding(resp, "retirement.simulation_stale", plan2EntityID))

	// 非管理员按 owner/subject 过滤：其他用户不看到这些方案 finding。
	other, err := svc.Run(ctx, CategoryRetirement, AccessScope{UserID: 8})
	require.NoError(t, err)
	for _, item := range other.Findings {
		require.NotEqual(t, planEntityID, item.EntityID)
		require.NotEqual(t, plan2EntityID, item.EntityID)
		require.NotEqual(t, "asset:"+strconv.FormatInt(accountID, 10), item.EntityID)
	}
	owner, err := svc.Run(ctx, CategoryRetirement, AccessScope{UserID: 7})
	require.NoError(t, err)
	require.True(t, hasFinding(owner, "retirement.plan_incomplete", planEntityID))
	require.True(t, hasFinding(owner, "retirement.simulation_source_stale", plan2EntityID))
}
