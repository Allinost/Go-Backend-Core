package financehealth

import (
	"context"
	"database/sql"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"
)

type budgetGroupRow struct {
	ID        int64
	SubjectID sql.NullInt64
	Name      string
	CreatedAt time.Time
}

type budgetItemRow struct {
	ID            int64
	CategoryKey   int64
	Name          string
	DefaultAmount string
	Rollover      bool
}

type budgetGroupUsage struct {
	TotalBudget   *big.Rat
	TotalSpent    *big.Rat
	OverAmount    *big.Rat
	ExceededItems []string
	Exceeded      bool
}

func budgetParseMoney(text string) *big.Rat {
	r, ok := new(big.Rat).SetString(strings.TrimSpace(text))
	if !ok {
		return new(big.Rat)
	}
	return r
}

func budgetFormatMoney(r *big.Rat) string {
	return r.FloatString(2)
}

func budgetMonthAdd(period string, delta int) string {
	t, err := time.ParseInLocation("2006-01", strings.TrimSpace(period), time.Local)
	if err != nil {
		return period
	}
	return t.AddDate(0, delta, 0).Format("2006-01")
}

func budgetMonthList(from, to string) []string {
	f, err := time.ParseInLocation("2006-01", strings.TrimSpace(from), time.Local)
	if err != nil {
		return nil
	}
	t, err := time.ParseInLocation("2006-01", strings.TrimSpace(to), time.Local)
	if err != nil || t.Before(f) {
		return nil
	}
	out := make([]string, 0)
	for cur := f; !cur.After(t); cur = cur.AddDate(0, 1, 0) {
		out = append(out, cur.Format("2006-01"))
	}
	return out
}

func budgetAddSpend(spendByMonth map[string]map[int64]*big.Rat, month string, categoryID int64, amount *big.Rat) {
	if spendByMonth[month] == nil {
		spendByMonth[month] = map[int64]*big.Rat{}
	}
	if cur := spendByMonth[month][categoryID]; cur != nil {
		spendByMonth[month][categoryID] = new(big.Rat).Add(cur, amount)
		return
	}
	spendByMonth[month][categoryID] = new(big.Rat).Set(amount)
}

func budgetSpendForMonth(spendByMonth map[string]map[int64]*big.Rat, month string, categoryKey int64) *big.Rat {
	if monthMap := spendByMonth[month]; monthMap != nil {
		if v := monthMap[categoryKey]; v != nil {
			return new(big.Rat).Set(v)
		}
	}
	return new(big.Rat)
}

// computeBudgetGroupUsage 按资产模块预算计划口径（单月覆盖、rollover 结转、分类支出）计算当前月超支情况。
func computeBudgetGroupUsage(groupCreatedMonth, periodKey string, items []budgetItemRow,
	overrides map[string]map[int64]*big.Rat, spendByMonth map[string]map[int64]*big.Rat) budgetGroupUsage {
	usage := budgetGroupUsage{
		TotalBudget: new(big.Rat),
		TotalSpent:  new(big.Rat),
		OverAmount:  new(big.Rat),
	}
	if groupCreatedMonth == "" || groupCreatedMonth > periodKey {
		groupCreatedMonth = periodKey
	}
	prevMonth := budgetMonthAdd(periodKey, -1)
	capStart := budgetMonthAdd(periodKey, -12)
	for _, item := range items {
		base := budgetParseMoney(item.DefaultAmount)
		if ov, ok := overrides[periodKey][item.ID]; ok {
			base = new(big.Rat).Set(ov)
		}
		carry := new(big.Rat)
		if item.Rollover {
			start := groupCreatedMonth
			if start < capStart {
				start = capStart
			}
			for _, month := range budgetMonthList(start, prevMonth) {
				baseMonth := budgetParseMoney(item.DefaultAmount)
				if ov, ok := overrides[month][item.ID]; ok {
					baseMonth = new(big.Rat).Set(ov)
				}
				available := new(big.Rat).Add(baseMonth, carry)
				spentMonth := budgetSpendForMonth(spendByMonth, month, item.CategoryKey)
				remaining := new(big.Rat).Sub(available, spentMonth)
				if remaining.Sign() > 0 {
					carry = remaining
				} else {
					carry = new(big.Rat)
				}
			}
		}
		effective := new(big.Rat).Add(base, carry)
		spent := budgetSpendForMonth(spendByMonth, periodKey, item.CategoryKey)
		usage.TotalBudget.Add(usage.TotalBudget, effective)
		usage.TotalSpent.Add(usage.TotalSpent, spent)
		if spent.Cmp(effective) > 0 {
			usage.ExceededItems = append(usage.ExceededItems, item.Name)
		}
	}
	if usage.TotalSpent.Cmp(usage.TotalBudget) > 0 {
		usage.Exceeded = true
		usage.OverAmount = new(big.Rat).Sub(usage.TotalSpent, usage.TotalBudget)
	}
	return usage
}

// checkBudgetGroupExceeded 提示活跃预算组当前月支出超出有效预算（只读提醒，不自动修改预算/流水）。
func checkBudgetGroupExceeded(ctx context.Context, repo *Repository, scope AccessScope) ([]Finding, error) {
	cond, args := subjectFilter("g.subject_id", scope)
	rows, err := repo.query(ctx, `SELECT g.id, g.subject_id, g.name, g.created_at
		FROM zzz_budget_group g
		WHERE g.deleted = false AND g.status = 'active' AND `+cond+`
		ORDER BY g.id`, args...)
	if err != nil {
		return nil, err
	}
	groups := make([]budgetGroupRow, 0)
	for rows.Next() {
		var g budgetGroupRow
		if err := rows.Scan(&g.ID, &g.SubjectID, &g.Name, &g.CreatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		groups = append(groups, g)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	now := time.Now().In(time.Local)
	periodKey := now.Format("2006-01")
	curStart, err := time.ParseInLocation("2006-01", periodKey, time.Local)
	if err != nil {
		return nil, err
	}
	rangeEnd := curStart.AddDate(0, 1, 0)
	findings := make([]Finding, 0)
	for _, group := range groups {
		itemRows, err := repo.query(ctx, `SELECT id, category_id, name, default_monthly_amount::text, rollover
			FROM zzz_budget_group_item
			WHERE group_id = ? AND deleted = false
			ORDER BY sort_order ASC, id ASC`, group.ID)
		if err != nil {
			return nil, err
		}
		items := make([]budgetItemRow, 0)
		for itemRows.Next() {
			var item budgetItemRow
			var categoryID sql.NullInt64
			if err := itemRows.Scan(&item.ID, &categoryID, &item.Name, &item.DefaultAmount, &item.Rollover); err != nil {
				itemRows.Close()
				return nil, err
			}
			if categoryID.Valid {
				item.CategoryKey = categoryID.Int64
			}
			items = append(items, item)
		}
		if err := itemRows.Err(); err != nil {
			itemRows.Close()
			return nil, err
		}
		itemRows.Close()
		if len(items) == 0 {
			continue
		}

		groupCreatedMonth := periodKey
		if !group.CreatedAt.IsZero() {
			groupCreatedMonth = group.CreatedAt.In(time.Local).Format("2006-01")
		}
		startMonth := groupCreatedMonth
		if capStart := budgetMonthAdd(periodKey, -12); startMonth < capStart {
			startMonth = capStart
		}
		if startMonth > periodKey {
			startMonth = periodKey
		}
		rangeStart, err := time.ParseInLocation("2006-01", startMonth, time.Local)
		if err != nil {
			return nil, err
		}

		overrides := map[string]map[int64]*big.Rat{}
		overrideRows, err := repo.query(ctx, `SELECT item_id, period_key, amount::text
			FROM zzz_budget_month_override
			WHERE group_id = ? AND period_key >= ? AND period_key <= ?`,
			group.ID, startMonth, periodKey)
		if err != nil {
			return nil, err
		}
		for overrideRows.Next() {
			var itemID int64
			var overridePeriod, amount string
			if err := overrideRows.Scan(&itemID, &overridePeriod, &amount); err != nil {
				overrideRows.Close()
				return nil, err
			}
			if overrides[overridePeriod] == nil {
				overrides[overridePeriod] = map[int64]*big.Rat{}
			}
			overrides[overridePeriod][itemID] = budgetParseMoney(amount)
		}
		if err := overrideRows.Err(); err != nil {
			overrideRows.Close()
			return nil, err
		}
		overrideRows.Close()

		subjectID := int64(0)
		if group.SubjectID.Valid {
			subjectID = group.SubjectID.Int64
		}
		spendByMonth := map[string]map[int64]*big.Rat{}
		expenseRows, err := repo.query(ctx, `SELECT to_char(j.occurred_at, 'YYYY-MM'),
				COALESCE(p.category_id, j.category_id, 0), SUM(ABS(p.amount_cny))::text
			FROM zzz_asset_journal j
			JOIN zzz_asset_posting p ON p.journal_id = j.id
			JOIN zzz_asset_account a ON a.id = p.account_id
			WHERE j.status = 'posted' AND j.entry_type = 'expense' AND a.account_type = 'expense'
				AND j.occurred_at >= ? AND j.occurred_at < ?
				AND (? = 0 OR j.subject_id = ?)
			GROUP BY 1, 2
			ORDER BY 1, 2`, rangeStart, rangeEnd, subjectID, subjectID)
		if err != nil {
			return nil, err
		}
		for expenseRows.Next() {
			var month string
			var categoryID int64
			var amount string
			if err := expenseRows.Scan(&month, &categoryID, &amount); err != nil {
				expenseRows.Close()
				return nil, err
			}
			parsed := budgetParseMoney(amount)
			budgetAddSpend(spendByMonth, month, categoryID, parsed)
			budgetAddSpend(spendByMonth, month, 0, parsed)
		}
		if err := expenseRows.Err(); err != nil {
			expenseRows.Close()
			return nil, err
		}
		expenseRows.Close()

		usage := computeBudgetGroupUsage(groupCreatedMonth, periodKey, items, overrides, spendByMonth)
		if !usage.Exceeded {
			continue
		}
		exceededItems := "无"
		if len(usage.ExceededItems) > 0 {
			exceededItems = strings.Join(usage.ExceededItems, "、")
		}
		findings = append(findings, Finding{
			Code: "budget.group_exceeded", Severity: SeverityWarning, Category: CategoryBudget,
			EntityType: "budget_group", EntityID: strconv.FormatInt(group.ID, 10), EntityName: group.Name,
			Message: "预算组本月支出已超出预算",
			Detail: fmt.Sprintf("预算组「%s」(#%d) %s 有效预算 %s CNY，已支出 %s CNY，超出 %s CNY（超支分类项：%s）；本检查仅提示，不自动修改预算或流水",
				group.Name, group.ID, periodKey, budgetFormatMoney(usage.TotalBudget),
				budgetFormatMoney(usage.TotalSpent), budgetFormatMoney(usage.OverAmount), exceededItems),
			NavigateTo: "/asset?tab=budget",
		})
	}
	return findings, nil
}
