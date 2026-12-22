package financehealth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// Checker 健康检查器接口。新增检查项只需实现该接口并通过 Service.RegisterChecker 注册。
type Checker interface {
	Code() string
	Category() string
	AdminOnly() bool
	Check(ctx context.Context, repo *Repository, scope AccessScope) ([]Finding, error)
}

type checkerFunc struct {
	code      string
	category  string
	adminOnly bool
	fn        func(ctx context.Context, repo *Repository, scope AccessScope) ([]Finding, error)
}

func (c checkerFunc) Code() string     { return c.code }
func (c checkerFunc) Category() string { return c.category }
func (c checkerFunc) AdminOnly() bool  { return c.adminOnly }
func (c checkerFunc) Check(ctx context.Context, repo *Repository, scope AccessScope) ([]Finding, error) {
	return c.fn(ctx, repo, scope)
}

func builtinCheckers() []Checker {
	return []Checker{
		checkerFunc{code: "ledger.journal_incomplete", category: CategoryLedger, fn: checkJournalsIncomplete},
		checkerFunc{code: "ledger.journal_imbalance", category: CategoryLedger, fn: checkJournalsImbalance},
		checkerFunc{code: "accounts.balance_mismatch", category: CategoryAccounts, fn: checkAccountBalanceMismatch},
		checkerFunc{code: "accounts.duplicate_external_id", category: CategoryAccounts, fn: checkDuplicateLedgerExternalID},
		checkerFunc{code: "fx.rate_freshness", category: CategoryFX, fn: checkFxRates},
		checkerFunc{code: "investments.ia_negative_position", category: CategoryInvestments, fn: checkIANegativePositions},
		checkerFunc{code: "investments.ia_position_mismatch", category: CategoryInvestments, fn: checkIAPositionMismatch},
		checkerFunc{code: "food.bridge_mismatch", category: CategoryFood, fn: checkFoodBridgeMismatch},
		checkerFunc{code: "food.stored_value_expiring", category: CategoryFood, fn: checkFoodStoredValueExpiring},
		checkerFunc{code: "food.offer_expired_active", category: CategoryFood, fn: checkFoodOfferExpiredActive},
		checkerFunc{code: "insurance.overdue_premium", category: CategoryInsurance, fn: checkInsuranceOverduePremium},
		checkerFunc{code: "retirement.plan_incomplete", category: CategoryRetirement, fn: checkRetirementPlanIncomplete},
		checkerFunc{code: "retirement.account_missing", category: CategoryRetirement, fn: checkRetirementAccountLinks},
		checkerFunc{code: "retirement.share_exceeded", category: CategoryRetirement, fn: checkRetirementShareExceeded},
		checkerFunc{code: "retirement.benefit_unconfirmed", category: CategoryRetirement, fn: checkRetirementBenefitUnconfirmed},
		checkerFunc{code: "retirement.premium_duplicate_risk", category: CategoryRetirement, fn: checkRetirementPremiumDuplicateRisk},
		checkerFunc{code: "retirement.high_swr", category: CategoryRetirement, fn: checkRetirementHighSWR},
		checkerFunc{code: "retirement.spending_baseline_stale", category: CategoryRetirement, fn: checkRetirementSpendingBaseline},
		checkerFunc{code: "retirement.latest_run", category: CategoryRetirement, fn: checkRetirementLatestRun},
		checkerFunc{code: "wellness.profile_incomplete", category: CategoryWellness, fn: checkWellnessProfileIncomplete},
		checkerFunc{code: "wellness.budget_unconfirmed", category: CategoryWellness, fn: checkWellnessBudgetUnconfirmed},
		checkerFunc{code: "wellness.insurance_coverage_gap", category: CategoryWellness, fn: checkWellnessInsuranceGap},
		checkerFunc{code: "goals.target_overdue", category: CategoryGoals, fn: checkGoalsTargetOverdue},
		checkerFunc{code: "goals.no_account_shares", category: CategoryGoals, fn: checkGoalsNoAccountShares},
		checkerFunc{code: "rebalance.target_weight_invalid", category: CategoryRebalance, fn: checkRebalanceTargetWeights},
		checkerFunc{code: "budget.group_exceeded", category: CategoryBudget, fn: checkBudgetGroupExceeded},
		checkerFunc{code: "scheduler.last_run_failed", category: CategoryScheduler, adminOnly: true, fn: checkSchedulerFailed},
		checkerFunc{code: "auth.api_key_expired", category: CategoryAuth, adminOnly: true, fn: checkAPIKeyExpired},
		checkerFunc{code: "auth.api_key_expiring", category: CategoryAuth, adminOnly: true, fn: checkAPIKeyExpiring},
	}
}

// subjectFilter 生成主体访问过滤条件，非管理员仅能查看自己拥有或作为成员的主体。
func subjectFilter(column string, scope AccessScope) (string, []any) {
	if scope.All {
		return "TRUE", nil
	}
	cond := "((" + column + " IS NOT NULL) AND (" + column + " IN (SELECT id FROM zzz_fin_subject WHERE deleted = false AND owner_user_id = ?) OR " +
		column + " IN (SELECT m.subject_id FROM zzz_fin_subject_member m JOIN zzz_fin_subject s ON s.id = m.subject_id AND s.deleted = false WHERE m.user_id = ?)))"
	return cond, []any{scope.UserID, scope.UserID}
}

func checkJournalsIncomplete(ctx context.Context, repo *Repository, scope AccessScope) ([]Finding, error) {
	cond, args := subjectFilter("j.subject_id", scope)
	rows, err := repo.query(ctx, `SELECT j.id, COALESCE(j.note, ''), COUNT(p.id)
		FROM zzz_asset_journal j
		LEFT JOIN zzz_asset_posting p ON p.journal_id = j.id
		WHERE j.status = 'posted' AND `+cond+`
		GROUP BY j.id
		HAVING COUNT(p.id) < 2
		ORDER BY j.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	findings := make([]Finding, 0)
	for rows.Next() {
		var id int64
		var note string
		var postingCount int
		if err := rows.Scan(&id, &note, &postingCount); err != nil {
			return nil, err
		}
		findings = append(findings, Finding{
			Code: "ledger.journal_incomplete", Severity: SeverityError, Category: CategoryLedger,
			EntityType: "journal", EntityID: strconv.FormatInt(id, 10),
			EntityName: "凭证 #" + strconv.FormatInt(id, 10),
			Message:    "记账凭证分录不足两条",
			Detail:     fmt.Sprintf("凭证 #%d 仅有 %d 条分录，备注：%s", id, postingCount, note),
			NavigateTo: "/asset",
		})
	}
	return findings, rows.Err()
}

func checkJournalsImbalance(ctx context.Context, repo *Repository, scope AccessScope) ([]Finding, error) {
	cond, args := subjectFilter("j.subject_id", scope)
	rows, err := repo.query(ctx, `SELECT j.id, COALESCE(j.note, ''), COUNT(p.id), COUNT(DISTINCT p.currency),
			COALESCE(SUM(p.amount), 0)::text, COALESCE(SUM(p.amount_cny), 0)::text
		FROM zzz_asset_journal j
		JOIN zzz_asset_posting p ON p.journal_id = j.id
		WHERE j.status = 'posted' AND `+cond+`
		GROUP BY j.id
		HAVING COUNT(p.id) >= 2 AND (
			(COUNT(DISTINCT p.currency) <= 1 AND ABS(SUM(p.amount)) > 0.0001)
			OR (COUNT(DISTINCT p.currency) > 1 AND ABS(SUM(p.amount_cny)) > 0.0001)
		)
		ORDER BY j.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	findings := make([]Finding, 0)
	for rows.Next() {
		var id int64
		var note, amountSum, cnySum string
		var postingCount, currencyCount int
		if err := rows.Scan(&id, &note, &postingCount, &currencyCount, &amountSum, &cnySum); err != nil {
			return nil, err
		}
		detail := fmt.Sprintf("同币种分录合计 %s 不为 0", amountSum)
		if currencyCount > 1 {
			detail = fmt.Sprintf("跨币种折算合计 %s 不为 0", cnySum)
		}
		findings = append(findings, Finding{
			Code: "ledger.journal_imbalance", Severity: SeverityCritical, Category: CategoryLedger,
			EntityType: "journal", EntityID: strconv.FormatInt(id, 10),
			EntityName: "凭证 #" + strconv.FormatInt(id, 10),
			Message:    "记账凭证借贷不平衡",
			Detail:     detail + "，备注：" + note,
			NavigateTo: "/asset",
		})
	}
	return findings, rows.Err()
}

func checkAccountBalanceMismatch(ctx context.Context, repo *Repository, scope AccessScope) ([]Finding, error) {
	cond, args := subjectFilter("a.subject_id", scope)
	rows, err := repo.query(ctx, `SELECT a.id, a.name, a.balance::text, COALESCE(d.total, 0)::text,
			(a.balance - COALESCE(d.total, 0))::text
		FROM zzz_asset_account a
		LEFT JOIN (
			SELECT p.account_id, SUM(p.amount) AS total
			FROM zzz_asset_posting p
			JOIN zzz_asset_journal j ON j.id = p.journal_id
			WHERE j.status = 'posted'
			GROUP BY p.account_id
		) d ON d.account_id = a.id
		WHERE a.deleted = false AND ABS(a.balance - COALESCE(d.total, 0)) > 0.0001 AND `+cond+`
		ORDER BY a.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	findings := make([]Finding, 0)
	for rows.Next() {
		var id int64
		var name, stored, derived, diff string
		if err := rows.Scan(&id, &name, &stored, &derived, &diff); err != nil {
			return nil, err
		}
		findings = append(findings, Finding{
			Code: "accounts.balance_mismatch", Severity: SeverityError, Category: CategoryAccounts,
			EntityType: "asset_account", EntityID: strconv.FormatInt(id, 10), EntityName: name,
			Message:    "账户余额与已过账分录合计不一致",
			Detail:     fmt.Sprintf("存储余额 %s，分录合计 %s，差额 %s", stored, derived, diff),
			NavigateTo: "/asset",
		})
	}
	return findings, rows.Err()
}

func checkDuplicateLedgerExternalID(ctx context.Context, repo *Repository, scope AccessScope) ([]Finding, error) {
	cond, args := subjectFilter("a.subject_id", scope)
	rows, err := repo.query(ctx, `SELECT COALESCE(l.source, ''), COALESCE(l.external_id, ''), COUNT(*)
		FROM zzz_asset_ledger l
		LEFT JOIN zzz_asset_account a ON a.id = l.account_id
		WHERE COALESCE(l.source, 'manual') <> 'manual' AND COALESCE(l.external_id, '') <> '' AND `+cond+`
		GROUP BY 1, 2
		HAVING COUNT(*) > 1
		ORDER BY 1, 2`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	findings := make([]Finding, 0)
	for rows.Next() {
		var source, externalID string
		var count int
		if err := rows.Scan(&source, &externalID, &count); err != nil {
			return nil, err
		}
		findings = append(findings, Finding{
			Code: "accounts.duplicate_external_id", Severity: SeverityWarning, Category: CategoryAccounts,
			EntityType: "ledger_external_id", EntityID: source + ":" + externalID,
			EntityName: source + ":" + externalID,
			Message:    "流水外部幂等键重复",
			Detail:     fmt.Sprintf("source=%s external_id=%s 共出现 %d 条流水", source, externalID, count),
			NavigateTo: "/asset",
		})
	}
	return findings, rows.Err()
}

const fxRateStaleAfter = 36 * time.Hour

// fxRateStale 与资产模块 FxRateStatuses 保持一致：最新汇率日期距现在超过 36 小时视为过期。
func fxRateStale(rateDate, now time.Time) bool {
	return now.Sub(rateDate) > fxRateStaleAfter
}

func checkFxRates(ctx context.Context, repo *Repository, scope AccessScope) ([]Finding, error) {
	rows, err := repo.query(ctx, `SELECT c.currency, f.rate_date, COALESCE(f.rate_to_cny::text, '')
		FROM (
			SELECT DISTINCT UPPER(currency) AS currency FROM (
				SELECT currency FROM zzz_asset_account WHERE deleted = false AND COALESCE(currency, '') <> ''
				UNION ALL
				SELECT currency FROM zzz_asset_item WHERE deleted = false AND COALESCE(currency, '') <> ''
			) x WHERE UPPER(currency) <> 'CNY'
		) c
		LEFT JOIN LATERAL (
			SELECT rate_date, rate_to_cny FROM zzz_asset_fx_rate f
			WHERE f.currency = c.currency
			ORDER BY rate_date DESC, id DESC LIMIT 1
		) f ON true
		ORDER BY c.currency`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	now := time.Now()
	findings := make([]Finding, 0)
	for rows.Next() {
		var currency, rate string
		var rateDate sql.NullTime
		if err := rows.Scan(&currency, &rateDate, &rate); err != nil {
			return nil, err
		}
		if !rateDate.Valid {
			code := "fx.missing_fx"
			findings = append(findings, Finding{
				Code: code, Severity: SeverityError, Category: CategoryFX,
				EntityType: "currency", EntityID: currency, EntityName: currency,
				Message:    "缺少 " + currency + " 汇率",
				Detail:     "存在 " + currency + " 币种账户或条目，但汇率表中没有该币种记录",
				FixAction:  &FixAction{ID: "fetch_fx", Label: "同步汇率", Params: map[string]any{"currency": currency}},
				NavigateTo: "/asset",
			})
			continue
		}
		if fxRateStale(rateDate.Time, now) {
			findings = append(findings, Finding{
				Code: "fx.stale_fx", Severity: SeverityWarning, Category: CategoryFX,
				EntityType: "currency", EntityID: currency, EntityName: currency,
				Message: currency + " 汇率已过期",
				Detail: fmt.Sprintf("最新汇率日期 %s（1 %s = %s CNY），已超过 36 小时未更新",
					rateDate.Time.Format("2006-01-02"), currency, rate),
				FixAction:  &FixAction{ID: "fetch_fx", Label: "同步汇率", Params: map[string]any{"currency": currency}},
				NavigateTo: "/asset",
			})
		}
	}
	return findings, rows.Err()
}

func checkIANegativePositions(ctx context.Context, repo *Repository, scope AccessScope) ([]Finding, error) {
	cond, args := subjectFilter("acc.subject_id", scope)
	rows, err := repo.query(ctx, `SELECT p.account_id, p.asset_id, COALESCE(a.code, ''), COALESCE(a.name, ''),
			p.shares::text, p.available_shares::text, p.locked_shares::text
		FROM zzz_ia_positions p
		LEFT JOIN zzz_ia_assets a ON a.id = p.asset_id
		LEFT JOIN zzz_ia_accounts acc ON acc.id = p.account_id
		WHERE p.status = 'holding' AND (p.shares < 0 OR p.available_shares < 0 OR p.locked_shares < 0) AND `+cond+`
		ORDER BY p.account_id, p.asset_id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	findings := make([]Finding, 0)
	for rows.Next() {
		var accountID, assetID, code, name, shares, available, locked string
		if err := rows.Scan(&accountID, &assetID, &code, &name, &shares, &available, &locked); err != nil {
			return nil, err
		}
		findings = append(findings, Finding{
			Code: "investments.ia_negative_position", Severity: SeverityError, Category: CategoryInvestments,
			EntityType: "ia_position", EntityID: accountID + ":" + assetID,
			EntityName: strings.TrimSpace(code + " " + name),
			Message:    "投资持仓份额为负数",
			Detail:     fmt.Sprintf("持仓份额 %s，可用 %s，锁定 %s", shares, available, locked),
			NavigateTo: "/ia",
		})
	}
	return findings, rows.Err()
}

type iaShareFlow struct {
	tradeType string
	shares    float64
}

// deriveIAPositionShares 按 IA 回放口径推导持仓份额：期初持仓 + 已确认流水（含送转/拆股/划转）。
func deriveIAPositionShares(openingShares float64, flows []iaShareFlow) float64 {
	shares := openingShares
	for _, f := range flows {
		switch f.tradeType {
		case "buy", "rights_issue", "dividend_reinvest", "bonus_shares", "transfer_in":
			shares += f.shares
		case "sell", "transfer_out":
			shares -= f.shares
		case "stock_split":
			if f.shares > 0 {
				shares *= f.shares
			}
		}
		if math.Abs(shares) < 1e-6 {
			shares = 0
		}
	}
	if shares <= 0 {
		return 0
	}
	return math.Round(shares*1e6) / 1e6
}

func checkIAPositionMismatch(ctx context.Context, repo *Repository, scope AccessScope) ([]Finding, error) {
	cond, args := subjectFilter("acc.subject_id", scope)
	rows, err := repo.query(ctx, `SELECT p.account_id, p.asset_id, COALESCE(a.code, ''), COALESCE(a.name, ''), p.shares::text
		FROM zzz_ia_positions p
		LEFT JOIN zzz_ia_assets a ON a.id = p.asset_id
		LEFT JOIN zzz_ia_accounts acc ON acc.id = p.account_id
		WHERE `+cond+`
		ORDER BY p.account_id, p.asset_id`, args...)
	if err != nil {
		return nil, err
	}
	type posRow struct {
		accountID, assetID, code, name, storedText string
		stored                                     float64
	}
	positions := make([]posRow, 0)
	for rows.Next() {
		var pos posRow
		if err := rows.Scan(&pos.accountID, &pos.assetID, &pos.code, &pos.name, &pos.storedText); err != nil {
			rows.Close()
			return nil, err
		}
		pos.stored, _ = strconv.ParseFloat(strings.TrimSpace(pos.storedText), 64)
		positions = append(positions, pos)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	findings := make([]Finding, 0)
	for _, pos := range positions {
		var opening float64
		openRow := repo.queryRow(ctx, `SELECT shares FROM zzz_ia_opening_positions WHERE account_id = ? AND asset_id = ?`,
			pos.accountID, pos.assetID)
		var openingText string
		if err := openRow.Scan(&openingText); err == nil {
			opening, _ = strconv.ParseFloat(strings.TrimSpace(openingText), 64)
		} else if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}

		txRows, err := repo.query(ctx, `SELECT trade_type, shares::text FROM zzz_ia_transactions
			WHERE account_id = ? AND asset_id = ? AND status = 'confirmed'
			ORDER BY trade_at ASC, id ASC`, pos.accountID, pos.assetID)
		if err != nil {
			return nil, err
		}
		flows := make([]iaShareFlow, 0)
		for txRows.Next() {
			var f iaShareFlow
			var sharesText string
			if err := txRows.Scan(&f.tradeType, &sharesText); err != nil {
				txRows.Close()
				return nil, err
			}
			f.shares, _ = strconv.ParseFloat(strings.TrimSpace(sharesText), 64)
			flows = append(flows, f)
		}
		if err := txRows.Err(); err != nil {
			txRows.Close()
			return nil, err
		}
		txRows.Close()

		derived := deriveIAPositionShares(opening, flows)
		if math.Abs(pos.stored-derived) <= 0.000001 {
			continue
		}
		findings = append(findings, Finding{
			Code: "investments.ia_position_mismatch", Severity: SeverityError, Category: CategoryInvestments,
			EntityType: "ia_position", EntityID: pos.accountID + ":" + pos.assetID,
			EntityName: strings.TrimSpace(pos.code + " " + pos.name),
			Message:    "投资持仓与已确认流水重放结果不一致",
			Detail: fmt.Sprintf("持仓份额 %s，期初/流水推导 %.6f，差额 %.6f",
				pos.storedText, derived, pos.stored-derived),
			NavigateTo: "/ia",
		})
	}
	return findings, nil
}

func checkFoodBridgeMismatch(ctx context.Context, repo *Repository, scope AccessScope) ([]Finding, error) {
	rows, err := repo.query(ctx, `SELECT i.id, i.name, i.balance::text, sv.id, sv.card_name, sv.balance::text, sv.deleted
		FROM zzz_asset_item i
		JOIN zzz_food_stored_value sv ON sv.id = i.food_card_id
		WHERE i.deleted = false AND (sv.deleted = true OR ABS(i.balance - sv.balance) > 0.0001)
		ORDER BY i.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	findings := make([]Finding, 0)
	for rows.Next() {
		var itemID, cardID int64
		var itemName, itemBalance, cardName, cardBalance string
		var cardDeleted bool
		if err := rows.Scan(&itemID, &itemName, &itemBalance, &cardID, &cardName, &cardBalance, &cardDeleted); err != nil {
			return nil, err
		}
		findings = append(findings, Finding{
			Code: "food.bridge_mismatch", Severity: SeverityWarning, Category: CategoryFood,
			EntityType: "asset_item", EntityID: strconv.FormatInt(itemID, 10), EntityName: itemName,
			Message: "资产条目与美食储值卡余额不一致",
			Detail: fmt.Sprintf("资产条目余额 %s，储值卡「%s」(#%d) 余额 %s，卡片已删除=%t",
				itemBalance, cardName, cardID, cardBalance, cardDeleted),
			NavigateTo: "/asset",
		})
	}
	return findings, rows.Err()
}

func checkInsuranceOverduePremium(ctx context.Context, repo *Repository, scope AccessScope) ([]Finding, error) {
	cond, args := subjectFilter("pol.subject_id", scope)
	rows, err := repo.query(ctx, `SELECT pr.id, pr.policy_id, pol.name, pr.period_no, pr.due_date::text,
			pr.amount::text, pr.currency, (CURRENT_DATE - pr.due_date)
		FROM zzz_insurance_premium pr
		JOIN zzz_insurance_policy pol ON pol.id = pr.policy_id
		WHERE pol.deleted = false AND pr.status = 'pending' AND pr.due_date < CURRENT_DATE AND `+cond+`
		ORDER BY pr.due_date, pr.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	findings := make([]Finding, 0)
	for rows.Next() {
		var premiumID, policyID int64
		var policyName, dueDate, amount, currency string
		var periodNo, overdueDays int
		if err := rows.Scan(&premiumID, &policyID, &policyName, &periodNo, &dueDate, &amount, &currency, &overdueDays); err != nil {
			return nil, err
		}
		findings = append(findings, Finding{
			Code: "insurance.overdue_premium", Severity: SeverityWarning, Category: CategoryInsurance,
			EntityType: "insurance_premium", EntityID: strconv.FormatInt(premiumID, 10), EntityName: policyName,
			Message: "保险保费已逾期",
			Detail: fmt.Sprintf("保单「%s」(#%d) 第 %d 期保费 %s %s 应于 %s 缴纳，已逾期 %d 天",
				policyName, policyID, periodNo, amount, currency, dueDate, overdueDays),
			NavigateTo: "/asset",
		})
	}
	return findings, rows.Err()
}

func checkSchedulerFailed(ctx context.Context, repo *Repository, scope AccessScope) ([]Finding, error) {
	rows, err := repo.query(ctx, `SELECT t.id, t.name, l.status, COALESCE(l.error, ''), l.started_at
		FROM scheduler_tasks t
		JOIN LATERAL (
			SELECT status, error, started_at FROM scheduler_task_logs
			WHERE task_id = t.id ORDER BY started_at DESC, id DESC LIMIT 1
		) l ON true
		WHERE t.status = 'active' AND l.status = 'failed' AND l.started_at >= now() - interval '24 hours'
		ORDER BY t.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	findings := make([]Finding, 0)
	for rows.Next() {
		var id int64
		var name, status, errText string
		var startedAt time.Time
		if err := rows.Scan(&id, &name, &status, &errText, &startedAt); err != nil {
			return nil, err
		}
		findings = append(findings, Finding{
			Code: "scheduler.last_run_failed", Severity: SeverityError, Category: CategoryScheduler,
			EntityType: "scheduler_task", EntityID: strconv.FormatInt(id, 10), EntityName: name,
			Message: "调度任务最近一次执行失败",
			Detail:  fmt.Sprintf("任务 %s 于 %s 执行失败：%s", name, startedAt.Format(time.RFC3339), truncateRunes(errText, 300)),
		})
	}
	return findings, rows.Err()
}

func checkAPIKeyExpired(ctx context.Context, repo *Repository, scope AccessScope) ([]Finding, error) {
	rows, err := repo.query(ctx, `SELECT k.id, k.name, k.key_prefix, k.expires_at
		FROM api_keys k
		WHERE k.deleted_at IS NULL AND k.status = 'active' AND k.expires_at IS NOT NULL AND k.expires_at <= now()
		ORDER BY k.expires_at, k.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	findings := make([]Finding, 0)
	for rows.Next() {
		var id int64
		var name, prefix string
		var expiresAt time.Time
		if err := rows.Scan(&id, &name, &prefix, &expiresAt); err != nil {
			return nil, err
		}
		findings = append(findings, Finding{
			Code: "auth.api_key_expired", Severity: SeverityError, Category: CategoryAuth,
			EntityType: "api_key", EntityID: strconv.FormatInt(id, 10), EntityName: name,
			Message: "API Key 已过期但仍处于启用状态",
			Detail:  fmt.Sprintf("Key「%s」(#%d, 前缀 %s) 已于 %s 过期，请吊销或轮换", name, id, prefix, expiresAt.Format(time.RFC3339)),
		})
	}
	return findings, rows.Err()
}

func checkAPIKeyExpiring(ctx context.Context, repo *Repository, scope AccessScope) ([]Finding, error) {
	rows, err := repo.query(ctx, `SELECT k.id, k.name, k.key_prefix, k.expires_at
		FROM api_keys k
		WHERE k.deleted_at IS NULL AND k.status = 'active' AND k.expires_at IS NOT NULL
			AND k.expires_at > now() AND k.expires_at <= now() + interval '7 days'
		ORDER BY k.expires_at, k.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	findings := make([]Finding, 0)
	for rows.Next() {
		var id int64
		var name, prefix string
		var expiresAt time.Time
		if err := rows.Scan(&id, &name, &prefix, &expiresAt); err != nil {
			return nil, err
		}
		findings = append(findings, Finding{
			Code: "auth.api_key_expiring", Severity: SeverityWarning, Category: CategoryAuth,
			EntityType: "api_key", EntityID: strconv.FormatInt(id, 10), EntityName: name,
			Message: "API Key 将在 7 天内过期",
			Detail:  fmt.Sprintf("Key「%s」(#%d, 前缀 %s) 将于 %s 过期", name, id, prefix, expiresAt.Format(time.RFC3339)),
		})
	}
	return findings, rows.Err()
}

func truncateRunes(value string, max int) string {
	runes := []rune(value)
	if len(runes) <= max {
		return value
	}
	return string(runes[:max]) + "…"
}
