package financehealth

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestFinanceHealthBudgetGroupExceededPostgres(t *testing.T) {
	ctx := context.Background()
	svc, repo := newPGHealthService(t)
	all := AccessScope{All: true}
	owner7 := AccessScope{UserID: 7}
	owner8 := AccessScope{UserID: 8}

	var subject7, subject8 int64
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO zzz_fin_subject (name, subject_type, owner_user_id, status)
		VALUES ('预算健康主体7', 'person', 7, 'active') RETURNING id`).Scan(&subject7))
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO zzz_fin_subject (name, subject_type, owner_user_id, status)
		VALUES ('预算健康主体8', 'person', 8, 'active') RETURNING id`).Scan(&subject8))

	var categoryID int64
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO zzz_asset_category (kind, name, sort_order, include_in_stats)
		VALUES ('expense', '健康预算餐饮', 1, true) RETURNING id`).Scan(&categoryID))

	var expenseAccount7 int64
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO zzz_asset_account
		(name, account_type, currency, balance, status, deleted, subject_id)
		VALUES ('预算支出账户7', 'expense', 'CNY', 0, 'active', false, ?) RETURNING id`, subject7).Scan(&expenseAccount7))
	var expenseAccount8 int64
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO zzz_asset_account
		(name, account_type, currency, balance, status, deleted, subject_id)
		VALUES ('预算支出账户8', 'expense', 'CNY', 0, 'active', false, ?) RETURNING id`, subject8).Scan(&expenseAccount8))

	// 主体7：预算组本月预算 1000，实际支出 1500 -> 超支。
	var group7, item7 int64
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO zzz_budget_group
		(subject_id, name, currency, status, created_at)
		VALUES (?, '健康检查超支预算组', 'CNY', 'active', now() - interval '2 months') RETURNING id`, subject7).Scan(&group7))
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO zzz_budget_group_item
		(group_id, category_id, name, default_monthly_amount, rollover, include_in_stats, status)
		VALUES (?, ?, '餐饮', 1000, false, true, 'active') RETURNING id`, group7, categoryID).Scan(&item7))

	// 主体8：预算组预算充足，不应触发；用于验证主体隔离。
	var group8 int64
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO zzz_budget_group
		(subject_id, name, currency, status, created_at)
		VALUES (?, '健康检查正常预算组', 'CNY', 'active', now() - interval '2 months') RETURNING id`, subject8).Scan(&group8))
	_, err := repo.exec(ctx, `INSERT INTO zzz_budget_group_item
		(group_id, category_id, name, default_monthly_amount, rollover, include_in_stats, status)
		VALUES (?, ?, '餐饮', 5000, false, true, 'active')`, group8, categoryID)
	require.NoError(t, err)

	// 本月支出：主体7 1500；主体8 200。
	var journal7 int64
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO zzz_asset_journal
		(subject_id, entry_type, occurred_at, category_id, note, status)
		VALUES (?, 'expense', ?, ?, '超支支出', 'posted') RETURNING id`, subject7, time.Now(), categoryID).Scan(&journal7))
	_, err = repo.exec(ctx, `INSERT INTO zzz_asset_posting
		(journal_id, account_id, amount, currency, amount_cny, category_id)
		VALUES (?, ?, -1500, 'CNY', -1500, ?)`, journal7, expenseAccount7, categoryID)
	require.NoError(t, err)
	var journal8 int64
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO zzz_asset_journal
		(subject_id, entry_type, occurred_at, category_id, note, status)
		VALUES (?, 'expense', ?, ?, '正常支出', 'posted') RETURNING id`, subject8, time.Now(), categoryID).Scan(&journal8))
	_, err = repo.exec(ctx, `INSERT INTO zzz_asset_posting
		(journal_id, account_id, amount, currency, amount_cny, category_id)
		VALUES (?, ?, -200, 'CNY', -200, ?)`, journal8, expenseAccount8, categoryID)
	require.NoError(t, err)

	entity7 := strconv.FormatInt(group7, 10)
	entity8 := strconv.FormatInt(group8, 10)

	resp7, err := svc.Run(ctx, CategoryBudget, owner7)
	require.NoError(t, err)
	require.Contains(t, resp7.Categories, CategoryBudget)
	require.True(t, hasFinding(resp7, "budget.group_exceeded", entity7))
	require.False(t, hasFinding(resp7, "budget.group_exceeded", entity8))
	finding := findFinding(t, resp7, "budget.group_exceeded", entity7)
	require.Contains(t, finding.Detail, "有效预算 1000.00 CNY")
	require.Contains(t, finding.Detail, "已支出 1500.00 CNY")
	require.Contains(t, finding.Detail, "超出 500.00 CNY")
	require.Nil(t, finding.FixAction, "预算超支检查为只读提示，不提供自动修改动作")

	resp8, err := svc.Run(ctx, CategoryBudget, owner8)
	require.NoError(t, err)
	require.False(t, hasFinding(resp8, "budget.group_exceeded", entity7))
	require.False(t, hasFinding(resp8, "budget.group_exceeded", entity8))

	adminResp, err := svc.Run(ctx, CategoryBudget, all)
	require.NoError(t, err)
	require.True(t, hasFinding(adminResp, "budget.group_exceeded", entity7))
	require.False(t, hasFinding(adminResp, "budget.group_exceeded", entity8))

	// 数据变化后 finding 自动失效：补足预算至 2000 后不再超支。
	_, err = repo.exec(ctx, `INSERT INTO zzz_budget_month_override
		(group_id, item_id, period_key, amount)
		VALUES (?, ?, ?, 2000)`, group7, item7, time.Now().In(time.Local).Format("2006-01"))
	require.NoError(t, err)
	after, err := svc.Run(ctx, CategoryBudget, owner7)
	require.NoError(t, err)
	require.False(t, hasFinding(after, "budget.group_exceeded", entity7))
}
