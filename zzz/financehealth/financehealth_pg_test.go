package financehealth

import (
	"context"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/testutil"
)

type fakeFxRefresher struct {
	calls [][]string
	err   error
}

func (f *fakeFxRefresher) RefreshFxRates(_ context.Context, currencies []string) error {
	f.calls = append(f.calls, currencies)
	return f.err
}

func newPGHealthService(t *testing.T) (*Service, *Repository) {
	t.Helper()
	db := testutil.OpenPG(t)
	require.NoError(t, testutil.ApplyMigrations(t, db))
	repo := NewRepository(db)
	return NewService(repo), repo
}

func hasFinding(resp *CheckResponse, code, entityID string) bool {
	for _, item := range resp.Findings {
		if item.Code == code && (entityID == "" || item.EntityID == entityID) {
			return true
		}
	}
	return false
}

func findFinding(t *testing.T, resp *CheckResponse, code, entityID string) Finding {
	t.Helper()
	for _, item := range resp.Findings {
		if item.Code == code && item.EntityID == entityID {
			return item
		}
	}
	t.Fatalf("finding not found: code=%s entity_id=%s", code, entityID)
	return Finding{}
}

func TestFinanceHealthCheckersPostgres(t *testing.T) {
	ctx := context.Background()
	svc, repo := newPGHealthService(t)
	all := AccessScope{All: true}

	// 构造主体与两个账户，验证主体隔离过滤。
	var subject7, subject8 int64
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO zzz_fin_subject (name, subject_type, owner_user_id, status)
		VALUES ('主体A', 'person', 7, 'active') RETURNING id`).Scan(&subject7))
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO zzz_fin_subject (name, subject_type, owner_user_id, status)
		VALUES ('主体B', 'person', 8, 'active') RETURNING id`).Scan(&subject8))

	var accountMismatch int64
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO zzz_asset_account
		(name, account_type, currency, balance, status, deleted, subject_id)
		VALUES ('余额不一致账户', 'bank_card', 'CNY', 100, 'active', false, ?) RETURNING id`, subject7).Scan(&accountMismatch))
	var accountOther int64
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO zzz_asset_account
		(name, account_type, currency, balance, status, deleted, subject_id)
		VALUES ('其他主体账户', 'bank_card', 'CNY', 200, 'active', false, ?) RETURNING id`, subject8).Scan(&accountOther))

	// 缺汇率与过期汇率。
	var accountMissingFx int64
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO zzz_asset_account
		(name, account_type, currency, balance, status, deleted, subject_id)
		VALUES ('瑞士法郎账户', 'bank_card', 'CHF', 0, 'active', false, ?) RETURNING id`, subject7).Scan(&accountMissingFx))
	var accountStaleFx int64
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO zzz_asset_account
		(name, account_type, currency, balance, status, deleted, subject_id)
		VALUES ('美元账户', 'bank_card', 'USD', 0, 'active', false, ?) RETURNING id`, subject7).Scan(&accountStaleFx))
	_, err := repo.exec(ctx, `INSERT INTO zzz_asset_fx_rate (currency, rate_to_cny, rate_date) VALUES ('USD', 7.1, DATE '2000-01-01')`)
	require.NoError(t, err)
	_, err = repo.exec(ctx, `INSERT INTO zzz_asset_fx_rate (currency, rate_to_cny, rate_date) VALUES ('CNY', 1, CURRENT_DATE)`)
	require.NoError(t, err)

	// 凭证分录不足与不平衡。
	var journalIncomplete int64
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO zzz_asset_journal (subject_id, entry_type, occurred_at, note, status)
		VALUES (?, 'expense', now(), '缺分录凭证', 'posted') RETURNING id`, subject7).Scan(&journalIncomplete))
	var journalUnbalanced int64
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO zzz_asset_journal (subject_id, entry_type, occurred_at, note, status)
		VALUES (?, 'expense', now(), '不平衡凭证', 'posted') RETURNING id`, subject7).Scan(&journalUnbalanced))
	_, err = repo.exec(ctx, `INSERT INTO zzz_asset_posting (journal_id, account_id, amount, currency, amount_cny)
		VALUES (?, ?, 10, 'CNY', 10), (?, ?, -5, 'CNY', -5)`,
		journalUnbalanced, accountMismatch, journalUnbalanced, accountOther)
	require.NoError(t, err)

	// 流水重复外部幂等键。
	_, err = repo.exec(ctx, `INSERT INTO zzz_asset_ledger (account_id, entry_type, amount, currency, source, external_id)
		VALUES (?, 'income', 1, 'CNY', 'bank', 'dup-ext-1'), (?, 'income', 1, 'CNY', 'bank', 'dup-ext-1')`,
		accountMissingFx, accountMissingFx)
	require.NoError(t, err)

	// 美食储值桥接不一致。
	var merchantID, cardID int64
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO zzz_food_merchant (name) VALUES ('测试餐厅') RETURNING id`).Scan(&merchantID))
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO zzz_food_stored_value (merchant_id, card_name, balance)
		VALUES (?, '测试储值卡', 50) RETURNING id`, merchantID).Scan(&cardID))
	var foodItemID int64
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO zzz_asset_item (name, item_type, balance, food_card_id, deleted)
		VALUES ('测试储值条目', 'stored_value', 40, ?, false) RETURNING id`, cardID).Scan(&foodItemID))

	// 保险逾期保费。
	var policyID int64
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO zzz_insurance_policy (subject_id, name, status, deleted)
		VALUES (?, '测试保单', 'active', false) RETURNING id`, subject7).Scan(&policyID))
	var premiumID int64
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO zzz_insurance_premium (policy_id, period_no, due_date, amount, currency, status)
		VALUES (?, 1, CURRENT_DATE - 5, 1000, 'CNY', 'pending') RETURNING id`, policyID).Scan(&premiumID))

	// IA 负持仓与重放不一致。
	iaAccountID := "11111111-1111-1111-1111-111111111111"
	iaAssetID := "22222222-2222-2222-2222-222222222222"
	iaAsset2ID := "33333333-3333-3333-3333-333333333333"
	_, err = repo.exec(ctx, `INSERT INTO zzz_ia_accounts (id, name, type, currency, cost_method, status, subject_id)
		VALUES (?, '测试投资账户', 'broker', 'CNY', 'wa', 'active', ?)`, iaAccountID, subject7)
	require.NoError(t, err)
	_, err = repo.exec(ctx, `INSERT INTO zzz_ia_assets (id, code, name, asset_type, market, currency, status)
		VALUES (?, '600519', '测试股票A', 'stock', 'CN', 'CNY', 'active'),
		       (?, '000001', '测试股票B', 'stock', 'CN', 'CNY', 'active')`, iaAssetID, iaAsset2ID)
	require.NoError(t, err)
	_, err = repo.exec(ctx, `INSERT INTO zzz_ia_positions (account_id, asset_id, shares, available_shares, locked_shares, status)
		VALUES (?, ?, -5, -5, 0, 'holding'), (?, ?, 10, 10, 0, 'holding')`,
		iaAccountID, iaAssetID, iaAccountID, iaAsset2ID)
	require.NoError(t, err)
	_, err = repo.exec(ctx, `INSERT INTO zzz_ia_transactions (account_id, asset_id, trade_type, shares, price, amount, trade_at, status)
		VALUES (?, ?, 'buy', 8, 10, 80, now(), 'confirmed')`, iaAccountID, iaAsset2ID)
	require.NoError(t, err)

	// 调度失败、API Key 过期/即将过期。
	var schedulerTaskID int64
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO scheduler_tasks (name, type, expression, handler, status)
		VALUES ('health-test-task', 'cron', '0 * * * *', 'noop', 'active') RETURNING id`).Scan(&schedulerTaskID))
	_, err = repo.exec(ctx, `INSERT INTO scheduler_task_logs (task_id, task_name, status, error, started_at)
		VALUES (?, 'health-test-task', 'failed', 'boom', now())`, schedulerTaskID)
	require.NoError(t, err)
	var expiredKeyID, expiringKeyID int64
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO api_keys (name, key_prefix, key_hash, user_id, status, expires_at)
		VALUES ('过期Key', 'exp', 'hash-expired', 1, 'active', now() - interval '1 day') RETURNING id`).Scan(&expiredKeyID))
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO api_keys (name, key_prefix, key_hash, user_id, status, expires_at)
		VALUES ('即将过期Key', 'soon', 'hash-soon', 1, 'active', now() + interval '2 days') RETURNING id`).Scan(&expiringKeyID))

	resp, err := svc.Run(ctx, "", all)
	require.NoError(t, err)
	require.NotEmpty(t, resp.Categories)
	require.Greater(t, resp.Summary.Total, 0)

	require.True(t, hasFinding(resp, "accounts.balance_mismatch", ""))
	require.True(t, hasFinding(resp, "accounts.duplicate_external_id", "bank:dup-ext-1"))
	require.True(t, hasFinding(resp, "fx.missing_fx", "CHF"))
	require.True(t, hasFinding(resp, "fx.stale_fx", "USD"))
	require.True(t, hasFinding(resp, "ledger.journal_incomplete", ""))
	require.True(t, hasFinding(resp, "ledger.journal_imbalance", ""))
	require.True(t, hasFinding(resp, "food.bridge_mismatch", ""))
	require.True(t, hasFinding(resp, "insurance.overdue_premium", ""))
	require.True(t, hasFinding(resp, "investments.ia_negative_position", iaAccountID+":"+iaAssetID))
	require.True(t, hasFinding(resp, "investments.ia_position_mismatch", iaAccountID+":"+iaAsset2ID))
	require.True(t, hasFinding(resp, "scheduler.last_run_failed", strconv.FormatInt(schedulerTaskID, 10)))
	require.True(t, hasFinding(resp, "auth.api_key_expired", strconv.FormatInt(expiredKeyID, 10)))
	require.True(t, hasFinding(resp, "auth.api_key_expiring", strconv.FormatInt(expiringKeyID, 10)))

	// 按分类过滤。
	only, err := svc.Run(ctx, CategoryInsurance, all)
	require.NoError(t, err)
	require.NotEmpty(t, only.Findings)
	for _, item := range only.Findings {
		require.Equal(t, CategoryInsurance, item.Category)
	}
	_, err = svc.Run(ctx, "not-a-category", all)
	var he *HealthError
	require.ErrorAs(t, err, &he)
	require.Equal(t, ErrInvalidCategory, he.Code)

	// 非管理员按主体过滤，且不返回管理员专属检查项。
	user7 := AccessScope{UserID: 7}
	scoped, err := svc.Run(ctx, CategoryAccounts, user7)
	require.NoError(t, err)
	sawSubject7 := false
	for _, item := range scoped.Findings {
		if item.Code == "accounts.balance_mismatch" {
			require.Equal(t, "账户余额与已过账分录合计不一致", item.Message)
			// 主体B 的余额不一致账户不应出现；通过 detail 不含 200 间接确认。
			require.NotContains(t, item.Detail, "存储余额 200")
			sawSubject7 = true
		}
	}
	require.True(t, sawSubject7)
	adminOnly, err := svc.Run(ctx, CategoryAuth, user7)
	require.NoError(t, err)
	require.Empty(t, adminOnly.Findings)

	// 忽略 finding；数据变化后忽略自动失效。
	target := findFinding(t, resp, "insurance.overdue_premium", strconv.FormatInt(premiumID, 10))
	updated, err := svc.Dismiss(ctx, &DismissReq{Key: target.Key, DataHash: target.DataHash, Note: "已线下处理"}, "tester", all)
	require.NoError(t, err)
	require.Equal(t, target.Key, updated.FindingKey)
	afterDismiss, err := svc.Run(ctx, CategoryInsurance, all)
	require.NoError(t, err)
	dismissedFinding := findFinding(t, afterDismiss, "insurance.overdue_premium", strconv.FormatInt(premiumID, 10))
	require.True(t, dismissedFinding.Dismissed)
	require.Equal(t, "已线下处理", dismissedFinding.DismissNote)
	require.GreaterOrEqual(t, afterDismiss.Summary.Dismissed, 1)

	_, err = repo.exec(ctx, `UPDATE zzz_insurance_premium SET amount = 2000 WHERE id = ?`, premiumID)
	require.NoError(t, err)
	afterChange, err := svc.Run(ctx, CategoryInsurance, all)
	require.NoError(t, err)
	changedFinding := findFinding(t, afterChange, "insurance.overdue_premium", strconv.FormatInt(premiumID, 10))
	require.False(t, changedFinding.Dismissed, "数据变化后忽略应失效")
	require.NotEqual(t, target.DataHash, changedFinding.DataHash)

	// 伪造 data_hash 忽略应返回 NotFound 语义。
	_, err = svc.Dismiss(ctx, &DismissReq{Key: target.Key, DataHash: "forged"}, "tester", all)
	require.ErrorAs(t, err, &he)
	require.Equal(t, ErrFindingNotFound, he.Code)

	// 安全自动修复 fetch_fx：校验动作匹配并写日志。
	refresher := &fakeFxRefresher{}
	svc.SetFxRefresher(refresher)
	fxFinding := findFinding(t, resp, "fx.missing_fx", "CHF")
	_, err = svc.Fix(ctx, &FixReq{Key: fxFinding.Key, DataHash: fxFinding.DataHash, Action: "delete_all"}, "tester", all)
	require.ErrorAs(t, err, &he)
	require.Equal(t, ErrUnsupportedAction, he.Code)
	result, err := svc.Fix(ctx, &FixReq{Key: fxFinding.Key, DataHash: fxFinding.DataHash, Action: "fetch_fx"}, "tester", all)
	require.NoError(t, err)
	require.Equal(t, "success", result.Status)
	require.NotZero(t, result.LogID)
	require.Len(t, refresher.calls, 1)
	require.Equal(t, []string{"CHF"}, refresher.calls[0])

	// 没有 fix_action 的 finding 拒绝修复。
	_, err = svc.Fix(ctx, &FixReq{Key: target.Key, DataHash: changedFinding.DataHash, Action: "fetch_fx"}, "tester", all)
	require.ErrorAs(t, err, &he)
	require.Equal(t, ErrUnsupportedAction, he.Code)
}
