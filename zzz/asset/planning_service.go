package asset

import (
	"context"
	"math/big"
	"strings"
	"time"
)

// ---------- 预算 ----------

func (s *Service) ListBudgets(ctx context.Context, req *ListBudgetsReq) ([]Budget, error) {
	return s.repo.ListBudgets(ctx, req)
}

func (s *Service) GetBudget(ctx context.Context, id int64) (*Budget, error) {
	b, err := s.repo.GetBudget(ctx, id)
	if isNotFound(err) {
		return nil, newErr(ErrBudgetNotFound)
	}
	return b, err
}

func (s *Service) CreateBudget(ctx context.Context, req *CreateBudgetReq, actor string) (*Budget, error) {
	periodType := req.PeriodType
	if periodType == "" {
		periodType = BudgetPeriodMonth
	}
	if !validBudgetPeriods[periodType] {
		return nil, newErrDetail(ErrInvalidType, "period_type 非法")
	}
	if _, _, err := budgetPeriodBounds(periodType, req.PeriodKey); err != nil {
		return nil, err
	}
	amount, err := parseMoney(req.Amount)
	if err != nil {
		return nil, err
	}
	if amount.Sign() < 0 {
		return nil, newErrDetail(ErrInvalidAmount, "预算金额不能为负数")
	}
	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	if currency == "" {
		currency = "CNY"
	}
	include := true
	if req.IncludeInStats != nil {
		include = *req.IncludeInStats
	}
	if err := s.validateBudgetRefs(ctx, req.SubjectID, req.CategoryID); err != nil {
		return nil, err
	}
	status := req.Status
	if status == "" {
		status = "active"
	}
	return s.repo.CreateBudget(ctx, &Budget{
		SubjectID: req.SubjectID, CategoryID: req.CategoryID, Name: req.Name, PeriodType: periodType,
		PeriodKey: req.PeriodKey, Amount: normalizeMoney(amount), Currency: currency, Rollover: req.Rollover,
		IncludeInStats: include, Status: status, Note: req.Note, CreatedBy: actor,
	})
}

func (s *Service) UpdateBudget(ctx context.Context, id int64, req *UpdateBudgetReq, actor string) (*Budget, error) {
	b, err := s.GetBudget(ctx, id)
	if err != nil {
		return nil, err
	}
	if req.SubjectID != nil {
		b.SubjectID = nil
		if *req.SubjectID > 0 {
			b.SubjectID = req.SubjectID
		}
	}
	if req.CategoryID != nil {
		b.CategoryID = nil
		if *req.CategoryID > 0 {
			b.CategoryID = req.CategoryID
		}
	}
	if req.Name != nil {
		if strings.TrimSpace(*req.Name) == "" {
			return nil, newErrDetail(ErrParam, "预算名称不能为空")
		}
		b.Name = *req.Name
	}
	if req.PeriodType != nil {
		if !validBudgetPeriods[*req.PeriodType] {
			return nil, newErrDetail(ErrInvalidType, "period_type 非法")
		}
		b.PeriodType = *req.PeriodType
	}
	if req.PeriodKey != nil {
		b.PeriodKey = *req.PeriodKey
	}
	if _, _, err := budgetPeriodBounds(b.PeriodType, b.PeriodKey); err != nil {
		return nil, err
	}
	if req.Amount != nil {
		amount, err := parseMoney(*req.Amount)
		if err != nil {
			return nil, err
		}
		if amount.Sign() < 0 {
			return nil, newErrDetail(ErrInvalidAmount, "预算金额不能为负数")
		}
		b.Amount = normalizeMoney(amount)
	}
	if req.Currency != nil {
		b.Currency = strings.ToUpper(strings.TrimSpace(*req.Currency))
	}
	if req.Rollover != nil {
		b.Rollover = *req.Rollover
	}
	if req.IncludeInStats != nil {
		b.IncludeInStats = *req.IncludeInStats
	}
	if req.Status != nil {
		b.Status = *req.Status
	}
	if req.Note != nil {
		b.Note = *req.Note
	}
	if err := s.validateBudgetRefs(ctx, b.SubjectID, b.CategoryID); err != nil {
		return nil, err
	}
	if err := s.repo.UpdateBudget(ctx, b); err != nil {
		if isNotFound(err) {
			return nil, newErr(ErrBudgetNotFound)
		}
		return nil, err
	}
	return s.GetBudget(ctx, id)
}

func (s *Service) DeleteBudget(ctx context.Context, id int64) error {
	if _, err := s.GetBudget(ctx, id); err != nil {
		return err
	}
	if err := s.repo.DeleteBudget(ctx, id); err != nil {
		if isNotFound(err) {
			return newErr(ErrBudgetNotFound)
		}
		return err
	}
	return nil
}

func (s *Service) validateBudgetRefs(ctx context.Context, subjectID, categoryID *int64) error {
	if subjectID != nil && *subjectID > 0 {
		if _, err := s.GetSubject(ctx, *subjectID); err != nil {
			return err
		}
	}
	if categoryID != nil && *categoryID > 0 {
		if _, err := s.repo.GetCategory(ctx, *categoryID); err != nil {
			if isNotFound(err) {
				return newErr(ErrCategoryNotFound)
			}
			return err
		}
	}
	return nil
}

func (s *Service) BudgetProgress(ctx context.Context, req *BudgetProgressReq) ([]BudgetProgress, error) {
	periodType := req.PeriodType
	if periodType == "" {
		periodType = BudgetPeriodMonth
	}
	if !validBudgetPeriods[periodType] {
		return nil, newErrDetail(ErrInvalidType, "period_type 非法")
	}
	periodKey := strings.TrimSpace(req.PeriodKey)
	if periodKey == "" {
		periodKey = currentPeriodKey(periodType)
	}
	from, to, err := budgetPeriodBounds(periodType, periodKey)
	if err != nil {
		return nil, err
	}
	budgets, err := s.repo.ListBudgets(ctx, &ListBudgetsReq{
		SubjectID: req.SubjectID, PeriodType: periodType, PeriodKey: periodKey,
	})
	if err != nil {
		return nil, err
	}
	subjectID := int64(0)
	if req.SubjectID != nil {
		subjectID = *req.SubjectID
	}
	spend, total, err := s.repo.CategoryExpenseSummary(ctx, subjectID, from, to)
	if err != nil {
		return nil, err
	}
	categories, err := s.repo.ListCategories(ctx, &ListCategoriesReq{})
	if err != nil {
		return nil, err
	}
	names := make(map[int64]string, len(categories))
	for _, c := range categories {
		names[c.ID] = c.Name
	}
	out := make([]BudgetProgress, 0, len(budgets))
	for _, b := range budgets {
		spent := total
		categoryName := "全部支出"
		if b.CategoryID != nil {
			spent = spend[*b.CategoryID]
			if spent == "" {
				spent = "0.0000"
			}
			categoryName = names[*b.CategoryID]
			if categoryName == "" {
				categoryName = "-"
			}
		}
		budgetAmount := mustMoney(b.Amount)
		spentAmount := mustMoney(spent)
		remaining := new(big.Rat).Sub(budgetAmount, spentAmount)
		usage := "0.00"
		if budgetAmount.Sign() > 0 {
			pct := new(big.Rat).Quo(spentAmount, budgetAmount)
			pct.Mul(pct, big.NewRat(100, 1))
			usage = pct.FloatString(2)
		}
		out = append(out, BudgetProgress{
			BudgetID: b.ID, Name: b.Name, CategoryID: b.CategoryID, CategoryName: categoryName,
			PeriodType: b.PeriodType, PeriodKey: b.PeriodKey, Budget: normalizeMoney(budgetAmount),
			Spent: normalizeMoney(spentAmount), Remaining: normalizeMoney(remaining), UsagePercent: usage,
			Exceeded: spentAmount.Cmp(budgetAmount) > 0,
		})
	}
	return out, nil
}

func currentPeriodKey(periodType string) string {
	now := time.Now()
	if periodType == BudgetPeriodYear {
		return now.Format("2006")
	}
	return now.Format("2006-01")
}

func budgetPeriodBounds(periodType, periodKey string) (time.Time, time.Time, error) {
	key := strings.TrimSpace(periodKey)
	switch periodType {
	case BudgetPeriodMonth:
		start, err := time.ParseInLocation("2006-01", key, time.Local)
		if err != nil {
			return time.Time{}, time.Time{}, newErrDetail(ErrInvalidDate, "period_key 应为 YYYY-MM")
		}
		return start, start.AddDate(0, 1, 0), nil
	case BudgetPeriodYear:
		start, err := time.ParseInLocation("2006", key, time.Local)
		if err != nil {
			return time.Time{}, time.Time{}, newErrDetail(ErrInvalidDate, "period_key 应为 YYYY")
		}
		return start, start.AddDate(1, 0, 0), nil
	default:
		return time.Time{}, time.Time{}, newErrDetail(ErrInvalidType, "period_type 非法")
	}
}

// ---------- 分类规则 ----------

func (s *Service) ListCategoryRules(ctx context.Context, req *ListCategoryRulesReq) ([]CategoryRule, error) {
	return s.repo.ListCategoryRules(ctx, req)
}

func (s *Service) GetCategoryRule(ctx context.Context, id int64) (*CategoryRule, error) {
	rule, err := s.repo.GetCategoryRule(ctx, id)
	if isNotFound(err) {
		return nil, newErr(ErrRuleNotFound)
	}
	return rule, err
}

func (s *Service) CreateCategoryRule(ctx context.Context, req *CreateCategoryRuleReq) (*CategoryRule, error) {
	mode := req.Mode
	if mode == "" {
		mode = RuleModeDryRun
	}
	matchField := req.MatchField
	if matchField == "" {
		matchField = RuleMatchAny
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	rule := &CategoryRule{
		SubjectID: req.SubjectID, Name: req.Name, Priority: req.Priority, EntryType: req.EntryType,
		CategoryID: req.CategoryID, MatchField: matchField, Keyword: req.Keyword, MinAmount: req.MinAmount,
		MaxAmount: req.MaxAmount, Source: req.Source, Mode: mode, Enabled: enabled, Note: req.Note,
	}
	if err := s.validateCategoryRule(ctx, rule); err != nil {
		return nil, err
	}
	return s.repo.CreateCategoryRule(ctx, rule)
}

func (s *Service) UpdateCategoryRule(ctx context.Context, id int64, req *UpdateCategoryRuleReq) (*CategoryRule, error) {
	rule, err := s.GetCategoryRule(ctx, id)
	if err != nil {
		return nil, err
	}
	if req.SubjectID != nil {
		rule.SubjectID = nil
		if *req.SubjectID > 0 {
			rule.SubjectID = req.SubjectID
		}
	}
	if req.Name != nil {
		rule.Name = *req.Name
	}
	if req.Priority != nil {
		rule.Priority = *req.Priority
	}
	if req.EntryType != nil {
		rule.EntryType = *req.EntryType
	}
	if req.CategoryID != nil {
		rule.CategoryID = *req.CategoryID
	}
	if req.MatchField != nil {
		rule.MatchField = *req.MatchField
	}
	if req.Keyword != nil {
		rule.Keyword = *req.Keyword
	}
	if req.MinAmount != nil {
		rule.MinAmount = req.MinAmount
	}
	if req.MaxAmount != nil {
		rule.MaxAmount = req.MaxAmount
	}
	if req.Source != nil {
		rule.Source = *req.Source
	}
	if req.Mode != nil {
		rule.Mode = *req.Mode
	}
	if req.Enabled != nil {
		rule.Enabled = *req.Enabled
	}
	if req.Note != nil {
		rule.Note = *req.Note
	}
	if err := s.validateCategoryRule(ctx, rule); err != nil {
		return nil, err
	}
	if err := s.repo.UpdateCategoryRule(ctx, rule); err != nil {
		if isNotFound(err) {
			return nil, newErr(ErrRuleNotFound)
		}
		return nil, err
	}
	return s.GetCategoryRule(ctx, id)
}

func (s *Service) DeleteCategoryRule(ctx context.Context, id int64) error {
	if _, err := s.GetCategoryRule(ctx, id); err != nil {
		return err
	}
	if err := s.repo.DeleteCategoryRule(ctx, id); err != nil {
		if isNotFound(err) {
			return newErr(ErrRuleNotFound)
		}
		return err
	}
	return nil
}

func (s *Service) validateCategoryRule(ctx context.Context, rule *CategoryRule) error {
	if strings.TrimSpace(rule.Name) == "" {
		return newErrDetail(ErrParam, "规则名称不能为空")
	}
	if !validRuleModes[rule.Mode] {
		return newErrDetail(ErrInvalidType, "mode 非法")
	}
	if !validRuleMatchFields[rule.MatchField] {
		return newErrDetail(ErrInvalidType, "match_field 非法")
	}
	if rule.EntryType != "" && !validJournalTypes[rule.EntryType] {
		return newErrDetail(ErrInvalidType, "entry_type 非法")
	}
	if rule.Priority <= 0 {
		rule.Priority = 100
	}
	if rule.SubjectID != nil && *rule.SubjectID > 0 {
		if _, err := s.GetSubject(ctx, *rule.SubjectID); err != nil {
			return err
		}
	}
	if _, err := s.repo.GetCategory(ctx, rule.CategoryID); err != nil {
		if isNotFound(err) {
			return newErr(ErrCategoryNotFound)
		}
		return err
	}
	var min, max *big.Rat
	if rule.MinAmount != nil && strings.TrimSpace(*rule.MinAmount) != "" {
		r, err := parseMoney(*rule.MinAmount)
		if err != nil {
			return err
		}
		min = r
	}
	if rule.MaxAmount != nil && strings.TrimSpace(*rule.MaxAmount) != "" {
		r, err := parseMoney(*rule.MaxAmount)
		if err != nil {
			return err
		}
		max = r
	}
	if min != nil && max != nil && min.Cmp(max) > 0 {
		return newErrDetail(ErrParam, "min_amount 不能大于 max_amount")
	}
	return nil
}

// DryRunCategoryRules 返回命中的规则，不修改凭证。
func (s *Service) DryRunCategoryRules(ctx context.Context, input *RuleMatchInput) ([]CategoryRule, error) {
	rules, err := s.repo.ListCategoryRules(ctx, &ListCategoryRulesReq{SubjectID: input.SubjectID})
	if err != nil {
		return nil, err
	}
	out := make([]CategoryRule, 0)
	for _, rule := range rules {
		if ruleMatches(&rule, input) {
			out = append(out, rule)
		}
	}
	return out, nil
}

// ApplyRulesToJournal 对凭证中未分类的分录应用 auto 规则。
func (s *Service) ApplyRulesToJournal(ctx context.Context, journalID int64) (*Journal, error) {
	return s.ApplyRulesToJournalScoped(ctx, journalID, AccessScope{All: true})
}

// ApplyRulesToJournalScoped 对凭证应用 auto 规则，并校验凭证账户写权限。
func (s *Service) ApplyRulesToJournalScoped(ctx context.Context, journalID int64, scope AccessScope) (*Journal, error) {
	journal, err := s.GetJournal(ctx, journalID)
	if err != nil {
		return nil, err
	}
	if err := s.ensureJournalAccess(ctx, journal, scope, true); err != nil {
		return nil, err
	}
	if err := s.applyAutoRulesToPostings(ctx, journal.SubjectID, journal.EntryType, journal.Source,
		journal.Vendor, journal.Note, journal.Postings); err != nil {
		return nil, err
	}
	return s.GetJournal(ctx, journalID)
}

// applyAutoRulesToPostings 供创建凭证与手动应用共用。
func (s *Service) applyAutoRulesToPostings(ctx context.Context, subjectID *int64, entryType, source, vendor, note string, postings []Posting) error {
	rules, err := s.repo.ListCategoryRules(ctx, &ListCategoryRulesReq{SubjectID: subjectID, Mode: RuleModeAuto})
	if err != nil {
		return err
	}
	if len(rules) == 0 {
		return nil
	}
	for i := range postings {
		p := &postings[i]
		if p.CategoryID != nil {
			continue
		}
		input := &RuleMatchInput{
			SubjectID: subjectID, Vendor: vendor, Note: note, Memo: p.Memo,
			EntryType: entryType, Source: source, Amount: p.Amount,
		}
		for j := range rules {
			if !ruleMatches(&rules[j], input) {
				continue
			}
			categoryID := rules[j].CategoryID
			p.CategoryID = &categoryID
			if p.ID > 0 {
				if err := s.repo.UpdatePostingCategory(ctx, p.ID, categoryID); err != nil {
					return err
				}
			}
			_ = s.repo.IncrementRuleHit(ctx, rules[j].ID)
			break
		}
	}
	return nil
}

func ruleMatches(rule *CategoryRule, input *RuleMatchInput) bool {
	if rule == nil || input == nil || !rule.Enabled || rule.Deleted {
		return false
	}
	if rule.SubjectID != nil {
		if input.SubjectID == nil || *rule.SubjectID != *input.SubjectID {
			return false
		}
	}
	if rule.EntryType != "" && !strings.EqualFold(rule.EntryType, input.EntryType) {
		return false
	}
	if rule.Source != "" && !strings.EqualFold(rule.Source, input.Source) {
		return false
	}
	if rule.MinAmount != nil || rule.MaxAmount != nil {
		amount, err := parseMoney(input.Amount)
		if err != nil {
			return false
		}
		if rule.MinAmount != nil {
			min, err := parseMoney(*rule.MinAmount)
			if err != nil || amount.Cmp(min) < 0 {
				return false
			}
		}
		if rule.MaxAmount != nil {
			max, err := parseMoney(*rule.MaxAmount)
			if err != nil || amount.Cmp(max) > 0 {
				return false
			}
		}
	}
	keyword := strings.ToLower(strings.TrimSpace(rule.Keyword))
	if keyword == "" {
		return true
	}
	var haystack string
	switch rule.MatchField {
	case RuleMatchVendor:
		haystack = input.Vendor
	case RuleMatchNote:
		haystack = input.Note + " " + input.Memo
	default:
		haystack = input.Vendor + " " + input.Note + " " + input.Memo
	}
	return strings.Contains(strings.ToLower(haystack), keyword)
}
