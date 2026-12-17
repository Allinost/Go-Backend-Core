package asset

import (
	"context"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"time"
)

func budgetMoneyAdd(a, b string) string {
	return normalizeMoney(new(big.Rat).Add(mustMoney(a), mustMoney(b)))
}

func budgetMoneySub(a, b string) string {
	return normalizeMoney(new(big.Rat).Sub(mustMoney(a), mustMoney(b)))
}

func budgetPercentValue(numer, denom string) float64 {
	d := mustMoney(denom)
	if d.Sign() <= 0 {
		return 0
	}
	pct := new(big.Rat).Quo(mustMoney(numer), d)
	pct.Mul(pct, big.NewRat(100, 1))
	v, _ := pct.Float64()
	return v
}

func budgetUsageText(spent, effective string) string {
	if mustMoney(effective).Sign() <= 0 {
		return "0.00"
	}
	pct := new(big.Rat).Quo(mustMoney(spent), mustMoney(effective))
	pct.Mul(pct, big.NewRat(100, 1))
	return pct.FloatString(2)
}

func budgetMonthAdd(period string, delta int) (string, error) {
	t, err := time.ParseInLocation("2006-01", strings.TrimSpace(period), time.Local)
	if err != nil {
		return "", newErrDetail(ErrInvalidDate, "period_key 应为 YYYY-MM")
	}
	return t.AddDate(0, delta, 0).Format("2006-01"), nil
}

func budgetMonthList(from, to string) ([]string, error) {
	f, err := time.ParseInLocation("2006-01", strings.TrimSpace(from), time.Local)
	if err != nil {
		return nil, newErrDetail(ErrInvalidDate, "period_key 应为 YYYY-MM")
	}
	t, err := time.ParseInLocation("2006-01", strings.TrimSpace(to), time.Local)
	if err != nil {
		return nil, newErrDetail(ErrInvalidDate, "period_key 应为 YYYY-MM")
	}
	if t.Before(f) {
		return []string{}, nil
	}
	out := make([]string, 0)
	for cur := f; !cur.After(t); cur = cur.AddDate(0, 1, 0) {
		out = append(out, cur.Format("2006-01"))
	}
	return out, nil
}

func validateBudgetGroupReq(g *BudgetGroup) error {
	g.Name = strings.TrimSpace(g.Name)
	if g.Name == "" {
		return newErrDetail(ErrParam, "预算组名称不能为空")
	}
	if len([]rune(g.Name)) > 128 {
		return newErrDetail(ErrParam, "预算组名称不能超过 128 个字符")
	}
	g.Currency = strings.ToUpper(strings.TrimSpace(g.Currency))
	if g.Currency == "" {
		g.Currency = "CNY"
	}
	if g.Currency != "CNY" {
		return newErrDetail(ErrInvalidType, "预算组币种当前仅支持 CNY")
	}
	g.Status = strings.ToLower(strings.TrimSpace(g.Status))
	if g.Status == "" {
		g.Status = BudgetGroupStatusActive
	}
	if !validBudgetGroupStatuses[g.Status] {
		return newErrDetail(ErrInvalidType, "预算组状态仅支持 active/paused/archived")
	}
	g.Note = strings.TrimSpace(g.Note)
	return nil
}

func (s *Service) normalizeBudgetGroupItems(ctx context.Context, group *BudgetGroup, reqs []BudgetGroupItemReq) ([]BudgetGroupItem, error) {
	if len(reqs) > 100 {
		return nil, newErrDetail(ErrParam, "单个预算组最多 100 个分类项")
	}
	seenCategories := map[int64]bool{}
	items := make([]BudgetGroupItem, 0, len(reqs))
	for i, req := range reqs {
		item := BudgetGroupItem{
			GroupID: group.ID, Name: strings.TrimSpace(req.Name),
			DefaultMonthlyAmount: "0.0000", Rollover: group.RolloverDefault,
			IncludeInStats: true, SortOrder: req.SortOrder, Status: BudgetGroupStatusActive,
			Note: strings.TrimSpace(req.Note),
		}
		if req.CategoryID != nil && *req.CategoryID > 0 {
			cat, err := s.repo.GetCategory(ctx, *req.CategoryID)
			if isNotFound(err) {
				return nil, newErr(ErrCategoryNotFound)
			}
			if err != nil {
				return nil, err
			}
			if seenCategories[cat.ID] {
				return nil, newErrDetail(ErrParam, "同一预算组内分类不能重复: "+cat.Name)
			}
			seenCategories[cat.ID] = true
			catID := cat.ID
			item.CategoryID = &catID
			if item.Name == "" {
				item.Name = cat.Name
			}
		}
		if item.Name == "" {
			return nil, newErrDetail(ErrParam, "第 "+strconv.Itoa(i+1)+" 个预算分类项名称不能为空")
		}
		if strings.TrimSpace(req.DefaultMonthlyAmount) != "" {
			r, err := parseMoney(req.DefaultMonthlyAmount)
			if err != nil {
				return nil, err
			}
			if r.Sign() < 0 {
				return nil, newErrDetail(ErrInvalidAmount, "默认月预算不能为负数")
			}
			item.DefaultMonthlyAmount = normalizeMoney(r)
		}
		if req.Rollover != nil {
			item.Rollover = *req.Rollover
		}
		if req.IncludeInStats != nil {
			item.IncludeInStats = *req.IncludeInStats
		}
		if strings.TrimSpace(req.Status) != "" {
			status := strings.ToLower(strings.TrimSpace(req.Status))
			if !validBudgetGroupStatuses[status] {
				return nil, newErrDetail(ErrInvalidType, "分类项状态非法: "+req.Status)
			}
			item.Status = status
		}
		items = append(items, item)
	}
	return items, nil
}

func (s *Service) ListBudgetGroups(ctx context.Context, subjectID *int64, status string) ([]BudgetGroupView, error) {
	groups, err := s.repo.ListBudgetGroups(ctx, subjectID, status)
	if err != nil {
		return nil, err
	}
	out := make([]BudgetGroupView, 0, len(groups))
	for i := range groups {
		view, err := s.buildBudgetGroupView(ctx, &groups[i])
		if err != nil {
			return nil, err
		}
		out = append(out, *view)
	}
	return out, nil
}

func (s *Service) buildBudgetGroupView(ctx context.Context, g *BudgetGroup) (*BudgetGroupView, error) {
	items, err := s.repo.ListBudgetGroupItems(ctx, g.ID)
	if err != nil {
		return nil, err
	}
	return &BudgetGroupView{BudgetGroup: *g, Items: items}, nil
}

func (s *Service) GetBudgetGroup(ctx context.Context, id int64) (*BudgetGroupView, error) {
	g, err := s.repo.GetBudgetGroup(ctx, id)
	if isNotFound(err) {
		return nil, newErr(ErrBudgetGroupNotFound)
	}
	if err != nil {
		return nil, err
	}
	return s.buildBudgetGroupView(ctx, g)
}

func (s *Service) CreateBudgetGroup(ctx context.Context, req *CreateBudgetGroupReq, actor string) (*BudgetGroupView, error) {
	rollover := false
	if req.RolloverDefault != nil {
		rollover = *req.RolloverDefault
	}
	subjectID := req.SubjectID
	if subjectID != nil && *subjectID <= 0 {
		subjectID = nil
	}
	if subjectID != nil {
		if _, err := s.GetSubject(ctx, *subjectID); err != nil {
			return nil, err
		}
	}
	g := &BudgetGroup{
		SubjectID: subjectID, Name: req.Name, Currency: req.Currency,
		RolloverDefault: rollover, Status: req.Status, Note: req.Note,
		CreatedBy: actor, UpdatedBy: actor,
	}
	if err := validateBudgetGroupReq(g); err != nil {
		return nil, err
	}
	created, err := s.repo.CreateBudgetGroup(ctx, g)
	if err != nil {
		return nil, err
	}
	return s.buildBudgetGroupView(ctx, created)
}

func (s *Service) UpdateBudgetGroup(ctx context.Context, id int64, req *UpdateBudgetGroupReq, actor string) (*BudgetGroupView, error) {
	g, err := s.repo.GetBudgetGroup(ctx, id)
	if isNotFound(err) {
		return nil, newErr(ErrBudgetGroupNotFound)
	}
	if err != nil {
		return nil, err
	}
	if req.SubjectID != nil {
		if *req.SubjectID <= 0 {
			g.SubjectID = nil
		} else {
			if _, err := s.GetSubject(ctx, *req.SubjectID); err != nil {
				return nil, err
			}
			v := *req.SubjectID
			g.SubjectID = &v
		}
	}
	if req.Name != nil {
		g.Name = *req.Name
	}
	if req.Currency != nil {
		g.Currency = *req.Currency
	}
	if req.RolloverDefault != nil {
		g.RolloverDefault = *req.RolloverDefault
	}
	if req.Status != nil {
		g.Status = *req.Status
	}
	if req.Note != nil {
		g.Note = *req.Note
	}
	g.UpdatedBy = actor
	if err := validateBudgetGroupReq(g); err != nil {
		return nil, err
	}
	if err := s.repo.UpdateBudgetGroup(ctx, g); err != nil {
		if isNotFound(err) {
			return nil, newErr(ErrBudgetGroupNotFound)
		}
		return nil, err
	}
	updated, err := s.repo.GetBudgetGroup(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.buildBudgetGroupView(ctx, updated)
}

func (s *Service) DeleteBudgetGroup(ctx context.Context, id int64, actor string) error {
	if _, err := s.GetBudgetGroup(ctx, id); err != nil {
		return err
	}
	if err := s.repo.DeleteBudgetGroup(ctx, id, actor); err != nil {
		if isNotFound(err) {
			return newErr(ErrBudgetGroupNotFound)
		}
		return err
	}
	return nil
}

func (s *Service) ReplaceBudgetGroupItems(ctx context.Context, groupID int64, req *ReplaceBudgetGroupItemsReq, actor string) (*BudgetGroupView, error) {
	g, err := s.repo.GetBudgetGroup(ctx, groupID)
	if isNotFound(err) {
		return nil, newErr(ErrBudgetGroupNotFound)
	}
	if err != nil {
		return nil, err
	}
	items, err := s.normalizeBudgetGroupItems(ctx, g, req.Items)
	if err != nil {
		return nil, err
	}
	if err := s.repo.ReplaceBudgetGroupItems(ctx, groupID, items); err != nil {
		return nil, err
	}
	g.UpdatedBy = actor
	_ = s.repo.UpdateBudgetGroup(ctx, g)
	return s.GetBudgetGroup(ctx, groupID)
}

func normalizeBudgetPeriodKey(periodKey string) (string, error) {
	key := strings.TrimSpace(periodKey)
	if key == "" {
		key = currentPeriodKey(BudgetPeriodMonth)
	}
	if _, _, err := budgetPeriodBounds(BudgetPeriodMonth, key); err != nil {
		return "", err
	}
	return key, nil
}

func spendForBudgetMonth(spendByMonth map[string]map[int64]string, month string, categoryID *int64) string {
	monthMap := spendByMonth[month]
	if monthMap == nil {
		return "0.0000"
	}
	key := int64(0)
	if categoryID != nil {
		key = *categoryID
	}
	if v, ok := monthMap[key]; ok && strings.TrimSpace(v) != "" {
		return normalizeMoney(mustMoney(v))
	}
	return "0.0000"
}

// computeBudgetGroupPlan 纯计算函数：计算预算组某月的单月覆盖、结转、实际支出与剩余。
func computeBudgetGroupPlan(group *BudgetGroup, items []BudgetGroupItem, periodKey string,
	overrides map[string]map[int64]BudgetMonthOverride, spendByMonth map[string]map[int64]string) *BudgetGroupPlanResp {
	resp := &BudgetGroupPlanResp{
		GroupID: group.ID, GroupName: group.Name, PeriodKey: periodKey,
		Currency: group.Currency, TotalBudget: "0.0000", TotalSpent: "0.0000", TotalRemaining: "0.0000",
		Items: make([]BudgetPlanItem, 0, len(items)),
	}
	groupCreatedMonth := group.CreatedAt.In(time.Local).Format("2006-01")
	if group.CreatedAt.IsZero() {
		groupCreatedMonth = periodKey
	}
	prevMonth, _ := budgetMonthAdd(periodKey, -1)
	capStart, _ := budgetMonthAdd(periodKey, -12)
	for _, item := range items {
		if item.Deleted {
			continue
		}
		currentOverride, hasOverride := overrides[periodKey][item.ID]
		overrideAmount := ""
		base := normalizeMoney(mustMoney(item.DefaultMonthlyAmount))
		if hasOverride {
			overrideAmount = normalizeMoney(mustMoney(currentOverride.Amount))
			base = overrideAmount
		}
		carry := "0.0000"
		if item.Rollover {
			start := groupCreatedMonth
			if start < capStart {
				start = capStart
			}
			if months, err := budgetMonthList(start, prevMonth); err == nil {
				for _, m := range months {
					baseM := normalizeMoney(mustMoney(item.DefaultMonthlyAmount))
					if ov, ok := overrides[m][item.ID]; ok {
						baseM = normalizeMoney(mustMoney(ov.Amount))
					}
					available := budgetMoneyAdd(baseM, carry)
					spentM := spendForBudgetMonth(spendByMonth, m, item.CategoryID)
					remainingM := budgetMoneySub(available, spentM)
					if mustMoney(remainingM).Sign() > 0 {
						carry = remainingM
					} else {
						carry = "0.0000"
					}
				}
			}
		}
		effective := budgetMoneyAdd(base, carry)
		spent := spendForBudgetMonth(spendByMonth, periodKey, item.CategoryID)
		remaining := budgetMoneySub(effective, spent)
		exceeded := mustMoney(spent).Cmp(mustMoney(effective)) > 0
		itemView := BudgetPlanItem{
			ItemID: item.ID, CategoryID: item.CategoryID, CategoryName: item.Name, Name: item.Name,
			DefaultMonthlyAmount: normalizeMoney(mustMoney(item.DefaultMonthlyAmount)),
			OverrideAmount:       overrideAmount, HasOverride: hasOverride,
			Rollover: item.Rollover, RolloverCarryIn: carry, EffectiveBudget: effective,
			Spent: spent, Remaining: remaining, UsagePercent: budgetUsageText(spent, effective),
			Exceeded: exceeded,
		}
		resp.Items = append(resp.Items, itemView)
		resp.TotalBudget = budgetMoneyAdd(resp.TotalBudget, effective)
		resp.TotalSpent = budgetMoneyAdd(resp.TotalSpent, spent)
		resp.TotalRemaining = budgetMoneyAdd(resp.TotalRemaining, remaining)
	}
	return resp
}

func (s *Service) GetBudgetGroupPlan(ctx context.Context, groupID int64, periodKey string) (*BudgetGroupPlanResp, error) {
	key, err := normalizeBudgetPeriodKey(periodKey)
	if err != nil {
		return nil, err
	}
	group, err := s.repo.GetBudgetGroup(ctx, groupID)
	if isNotFound(err) {
		return nil, newErr(ErrBudgetGroupNotFound)
	}
	if err != nil {
		return nil, err
	}
	items, err := s.repo.ListBudgetGroupItems(ctx, groupID)
	if err != nil {
		return nil, err
	}
	startMonth := group.CreatedAt.In(time.Local).Format("2006-01")
	if group.CreatedAt.IsZero() {
		startMonth = key
	}
	if capStart, err := budgetMonthAdd(key, -12); err == nil && startMonth < capStart {
		startMonth = capStart
	}
	if startMonth > key {
		startMonth = key
	}
	overrideRows, err := s.repo.ListBudgetMonthOverridesRange(ctx, groupID, startMonth, key)
	if err != nil {
		return nil, err
	}
	overrides := map[string]map[int64]BudgetMonthOverride{}
	for _, o := range overrideRows {
		if overrides[o.PeriodKey] == nil {
			overrides[o.PeriodKey] = map[int64]BudgetMonthOverride{}
		}
		overrides[o.PeriodKey][o.ItemID] = o
	}
	rangeStart, err := time.ParseInLocation("2006-01", startMonth, time.Local)
	if err != nil {
		return nil, newErr(ErrInvalidDate)
	}
	curStart, _ := time.ParseInLocation("2006-01", key, time.Local)
	rangeEnd := curStart.AddDate(0, 1, 0)
	subjectID := int64(0)
	if group.SubjectID != nil {
		subjectID = *group.SubjectID
	}
	expenseRows, err := s.repo.ExpenseMonthlyByCategory(ctx, subjectID, rangeStart, rangeEnd)
	if err != nil {
		return nil, err
	}
	spendByMonth := map[string]map[int64]string{}
	for _, row := range expenseRows {
		if spendByMonth[row.Month] == nil {
			spendByMonth[row.Month] = map[int64]string{}
		}
		spendByMonth[row.Month][row.CategoryID] = budgetMoneyAdd(spendByMonth[row.Month][row.CategoryID], row.Amount)
		spendByMonth[row.Month][0] = budgetMoneyAdd(spendByMonth[row.Month][0], row.Amount)
	}
	return computeBudgetGroupPlan(group, items, key, overrides, spendByMonth), nil
}

func (s *Service) ReplaceBudgetMonthOverrides(ctx context.Context, groupID int64, periodKey string, req *ReplaceBudgetMonthOverridesReq, actor string) (*BudgetGroupPlanResp, error) {
	key, err := normalizeBudgetPeriodKey(periodKey)
	if err != nil {
		return nil, err
	}
	if _, err := s.repo.GetBudgetGroup(ctx, groupID); isNotFound(err) {
		return nil, newErr(ErrBudgetGroupNotFound)
	} else if err != nil {
		return nil, err
	}
	items, err := s.repo.ListBudgetGroupItems(ctx, groupID)
	if err != nil {
		return nil, err
	}
	itemSet := map[int64]bool{}
	for _, it := range items {
		itemSet[it.ID] = true
	}
	if len(req.Items) > 100 {
		return nil, newErrDetail(ErrParam, "单月覆盖项不能超过 100 个")
	}
	seen := map[int64]bool{}
	rows := make([]BudgetMonthOverride, 0, len(req.Items))
	for _, in := range req.Items {
		if !itemSet[in.ItemID] {
			return nil, newErrDetail(ErrParam, "预算分类项不存在: "+strconv.FormatInt(in.ItemID, 10))
		}
		if seen[in.ItemID] {
			return nil, newErrDetail(ErrParam, "同一分类项不能重复设置单月覆盖: "+strconv.FormatInt(in.ItemID, 10))
		}
		seen[in.ItemID] = true
		r, err := parseMoney(in.Amount)
		if err != nil {
			return nil, err
		}
		if r.Sign() < 0 {
			return nil, newErrDetail(ErrInvalidAmount, "单月覆盖金额不能为负数")
		}
		rows = append(rows, BudgetMonthOverride{
			GroupID: groupID, ItemID: in.ItemID, PeriodKey: key,
			Amount: normalizeMoney(r), Note: strings.TrimSpace(in.Note), CreatedBy: actor,
		})
	}
	if err := s.repo.ReplaceBudgetMonthOverrides(ctx, groupID, key, rows); err != nil {
		return nil, err
	}
	return s.GetBudgetGroupPlan(ctx, groupID, key)
}

func (s *Service) DeleteBudgetMonthOverrides(ctx context.Context, groupID int64, periodKey string) (*BudgetGroupPlanResp, error) {
	key, err := normalizeBudgetPeriodKey(periodKey)
	if err != nil {
		return nil, err
	}
	if _, err := s.repo.GetBudgetGroup(ctx, groupID); isNotFound(err) {
		return nil, newErr(ErrBudgetGroupNotFound)
	} else if err != nil {
		return nil, err
	}
	if err := s.repo.DeleteBudgetMonthOverrides(ctx, groupID, key); err != nil {
		return nil, err
	}
	return s.GetBudgetGroupPlan(ctx, groupID, key)
}

func (s *Service) CopyBudgetMonth(ctx context.Context, groupID int64, req *CopyBudgetMonthReq, actor string) (*CopyBudgetMonthResp, error) {
	fromKey, err := normalizeBudgetPeriodKey(req.FromPeriodKey)
	if err != nil {
		return nil, err
	}
	toKey, err := normalizeBudgetPeriodKey(req.ToPeriodKey)
	if err != nil {
		return nil, err
	}
	if fromKey == toKey {
		return nil, newErrDetail(ErrParam, "源月份与目标月份不能相同")
	}
	if _, err := s.repo.GetBudgetGroup(ctx, groupID); isNotFound(err) {
		return nil, newErr(ErrBudgetGroupNotFound)
	} else if err != nil {
		return nil, err
	}
	copied, err := s.repo.CopyBudgetMonthOverrides(ctx, groupID, fromKey, toKey)
	if err != nil {
		return nil, err
	}
	plan, err := s.GetBudgetGroupPlan(ctx, groupID, toKey)
	if err != nil {
		return nil, err
	}
	return &CopyBudgetMonthResp{FromPeriodKey: fromKey, ToPeriodKey: toKey, Copied: copied, Plan: plan}, nil
}

func spendingInsightsMonthRange(asOfMonth string, months int) (time.Time, error) {
	t, err := time.ParseInLocation("2006-01", strings.TrimSpace(asOfMonth), time.Local)
	if err != nil {
		return time.Time{}, newErrDetail(ErrInvalidDate, "as_of_month 应为 YYYY-MM")
	}
	return t, nil
}

func buildSpendingInsights(rows []budgetMonthExpenseRow, largest []budgetLargestExpenseRow,
	asOf time.Time, months, topN int) *SpendingInsightsResp {
	from := asOf.AddDate(0, -(months - 1), 0)
	monthKeys := make([]string, 0, months)
	for i := 0; i < months; i++ {
		monthKeys = append(monthKeys, from.AddDate(0, i, 0).Format("2006-01"))
	}
	monthSet := map[string]bool{}
	for _, m := range monthKeys {
		monthSet[m] = true
	}
	totalByMonth := map[string]string{}
	catTotal := map[int64]string{}
	catName := map[int64]string{}
	byMonthCat := map[string]map[int64]string{}
	for _, m := range monthKeys {
		totalByMonth[m] = "0.0000"
		byMonthCat[m] = map[int64]string{}
	}
	for _, row := range rows {
		if !monthSet[row.Month] {
			continue
		}
		totalByMonth[row.Month] = budgetMoneyAdd(totalByMonth[row.Month], row.Amount)
		catTotal[row.CategoryID] = budgetMoneyAdd(catTotal[row.CategoryID], row.Amount)
		catName[row.CategoryID] = row.CategoryName
		byMonthCat[row.Month][row.CategoryID] = budgetMoneyAdd(byMonthCat[row.Month][row.CategoryID], row.Amount)
	}
	asOfKey := asOf.Format("2006-01")
	prevKey := ""
	if months >= 2 {
		prevKey = monthKeys[len(monthKeys)-2]
	}
	catIDs := make([]int64, 0, len(catTotal))
	for id := range catTotal {
		catIDs = append(catIDs, id)
	}
	sort.Slice(catIDs, func(i, j int) bool {
		cmp := mustMoney(catTotal[catIDs[i]]).Cmp(mustMoney(catTotal[catIDs[j]]))
		if cmp == 0 {
			return catIDs[i] < catIDs[j]
		}
		return cmp > 0
	})
	totalAll := "0.0000"
	for _, m := range monthKeys {
		totalAll = budgetMoneyAdd(totalAll, totalByMonth[m])
	}
	topCategories := make([]SpendingInsightCategory, 0, len(catIDs))
	for _, id := range catIDs {
		if len(topCategories) >= topN {
			break
		}
		amount := normalizeMoney(mustMoney(catTotal[id]))
		cur := "0.0000"
		prev := "0.0000"
		if v := byMonthCat[asOfKey][id]; v != "" {
			cur = normalizeMoney(mustMoney(v))
		}
		if prevKey != "" {
			if v := byMonthCat[prevKey][id]; v != "" {
				prev = normalizeMoney(mustMoney(v))
			}
		}
		item := SpendingInsightCategory{
			CategoryID: id, CategoryName: catName[id], Amount: amount,
			SharePercent:       budgetPercentValue(amount, totalAll),
			CurrentMonthAmount: cur, PreviousMonthAmount: prev,
		}
		if mustMoney(prev).Sign() > 0 {
			change := (budgetPercentValue(cur, prev) - 100)
			item.ChangePercent = &change
		}
		topCategories = append(topCategories, item)
	}
	trend := make([]SpendingInsightMonth, 0, len(monthKeys))
	for _, m := range monthKeys {
		topName := ""
		topAmount := "0.0000"
		for id, amount := range byMonthCat[m] {
			if mustMoney(amount).Cmp(mustMoney(topAmount)) > 0 {
				topAmount = amount
				topName = catName[id]
			}
		}
		trend = append(trend, SpendingInsightMonth{
			Month: m, Total: normalizeMoney(mustMoney(totalByMonth[m])),
			TopCategory: topName, TopCategoryAmount: normalizeMoney(mustMoney(topAmount)),
		})
	}
	largestOut := make([]SpendingInsightLargestExpense, 0, len(largest))
	for _, row := range largest {
		largestOut = append(largestOut, SpendingInsightLargestExpense{
			JournalID: row.JournalID, OccurredDate: row.OccurredDate, Vendor: row.Vendor,
			Note: row.Note, CategoryName: row.CategoryName, Amount: normalizeMoney(mustMoney(row.Amount)),
		})
	}
	current := totalByMonth[asOfKey]
	previous := "0.0000"
	if prevKey != "" {
		previous = totalByMonth[prevKey]
	}
	var mom *float64
	if mustMoney(previous).Sign() > 0 {
		v := budgetPercentValue(current, previous) - 100
		mom = &v
	}
	avgRat := new(big.Rat).Quo(mustMoney(totalAll), big.NewRat(int64(months), 1))
	highlights := make([]string, 0, 3)
	if len(topCategories) > 0 {
		highlights = append(highlights,
			"支出最高分类："+topCategories[0].CategoryName+"（"+topCategories[0].Amount+"，占比 "+
				strconv.FormatFloat(topCategories[0].SharePercent, 'f', 1, 64)+"%）")
	}
	if mom != nil {
		dir := "上升"
		val := *mom
		if val < 0 {
			dir = "下降"
			val = -val
		}
		highlights = append(highlights, "当前月支出较上月"+dir+" "+strconv.FormatFloat(val, 'f', 1, 64)+"%")
	}
	if len(largestOut) > 0 {
		label := largestOut[0].Vendor
		if label == "" {
			label = largestOut[0].Note
		}
		if label == "" {
			label = "未命名支出"
		}
		highlights = append(highlights,
			"最大单笔支出："+label+" "+largestOut[0].Amount+"（分类："+largestOut[0].CategoryName+"）")
	}
	return &SpendingInsightsResp{
		AsOfMonth: asOfKey, FromMonth: monthKeys[0], ToMonth: monthKeys[len(monthKeys)-1], Months: months,
		TotalExpense: normalizeMoney(mustMoney(totalAll)), MonthlyAverage: normalizeMoney(avgRat),
		CurrentMonthExpense:  normalizeMoney(mustMoney(current)),
		PreviousMonthExpense: normalizeMoney(mustMoney(previous)),
		MoMChangePercent:     mom, TopCategories: topCategories, MonthlyTrend: trend,
		LargestExpenses: largestOut, Highlights: highlights,
	}
}

func (s *Service) SpendingInsights(ctx context.Context, req *SpendingInsightsReq) (*SpendingInsightsResp, error) {
	if req == nil {
		req = &SpendingInsightsReq{}
	}
	months := req.Months
	if months == 0 {
		months = 6
	}
	if months < 1 || months > 24 {
		return nil, newErrDetail(ErrParam, "months 应在 1-24 之间")
	}
	topN := req.TopN
	if topN == 0 {
		topN = 10
	}
	if topN < 1 || topN > 50 {
		return nil, newErrDetail(ErrParam, "top_n 应在 1-50 之间")
	}
	asOfMonth := strings.TrimSpace(req.AsOfMonth)
	if asOfMonth == "" {
		asOfMonth = currentPeriodKey(BudgetPeriodMonth)
	}
	asOf, err := spendingInsightsMonthRange(asOfMonth, months)
	if err != nil {
		return nil, err
	}
	from := asOf.AddDate(0, -(months - 1), 0)
	to := asOf.AddDate(0, 1, 0)
	subjectID := int64(0)
	if req.SubjectID != nil && *req.SubjectID > 0 {
		subjectID = *req.SubjectID
	}
	rows, err := s.repo.ExpenseMonthlyByCategory(ctx, subjectID, from, to)
	if err != nil {
		return nil, err
	}
	largest, err := s.repo.ListLargestExpenses(ctx, subjectID, from, to, topN)
	if err != nil {
		return nil, err
	}
	return buildSpendingInsights(rows, largest, asOf, months, topN), nil
}
