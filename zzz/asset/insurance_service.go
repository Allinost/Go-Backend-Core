package asset

import (
	"context"
	"fmt"
	"math/big"
	"strings"
	"time"
)

// ---------- 保单 ----------

func (s *Service) ListInsurancePolicies(ctx context.Context, req *ListInsurancePoliciesReq) ([]InsurancePolicy, error) {
	return s.repo.ListInsurancePolicies(ctx, req)
}

func (s *Service) GetInsurancePolicy(ctx context.Context, id int64) (*InsurancePolicy, error) {
	p, err := s.repo.GetInsurancePolicy(ctx, id)
	if isNotFound(err) {
		return nil, newErr(ErrPolicyNotFound)
	}
	return p, err
}

func (s *Service) CreateInsurancePolicy(ctx context.Context, req *CreateInsurancePolicyReq, actor string) (*InsurancePolicy, error) {
	if strings.TrimSpace(req.Name) == "" {
		return nil, newErrDetail(ErrParam, "保单名称不能为空")
	}
	freq := req.PaymentFrequency
	if freq == "" {
		freq = "yearly"
	}
	if !validPaymentFrequencies[freq] {
		return nil, newErrDetail(ErrInvalidType, "payment_frequency 非法")
	}
	coverage, err := parseMoneyOrZero(req.CoverageAmount)
	if err != nil {
		return nil, err
	}
	premium, err := parseMoneyOrZero(req.PremiumAmount)
	if err != nil {
		return nil, err
	}
	if coverage.Sign() < 0 || premium.Sign() < 0 {
		return nil, newErrDetail(ErrInvalidAmount, "保额/保费不能为负数")
	}
	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	if currency == "" {
		currency = "CNY"
	}
	start, err := parseOptionalDateString(req.StartDate)
	if err != nil {
		return nil, err
	}
	end, err := parseOptionalDateString(req.EndDate)
	if err != nil {
		return nil, err
	}
	next, err := parseOptionalDateString(req.NextPaymentDate)
	if err != nil {
		return nil, err
	}
	if next == nil {
		next = start
	}
	reminderDays := req.ReminderDays
	if reminderDays <= 0 {
		reminderDays = 30
	}
	status := req.Status
	if status == "" {
		status = "active"
	}
	countMode := req.CountMode
	if countMode == "" {
		countMode = "coverage"
	}
	if req.SubjectID != nil && *req.SubjectID > 0 {
		if _, err := s.GetSubject(ctx, *req.SubjectID); err != nil {
			return nil, err
		}
	}
	return s.repo.CreateInsurancePolicy(ctx, &InsurancePolicy{
		SubjectID: req.SubjectID, PolicyNo: req.PolicyNo, Name: req.Name, Insurer: req.Insurer,
		PolicyType: req.PolicyType, InsuredName: req.InsuredName, InsuredUserID: req.InsuredUserID,
		Beneficiary: req.Beneficiary, CoverageAmount: normalizeMoney(coverage), PremiumAmount: normalizeMoney(premium),
		Currency: currency, PaymentFrequency: freq, StartDate: start, EndDate: end, NextPaymentDate: next,
		IncludeInNetWorth: req.IncludeInNetWorth, CountMode: countMode, ReminderDays: reminderDays,
		Status: status, Note: req.Note, Attachments: req.Attachments, CreatedBy: actor,
	})
}

func (s *Service) UpdateInsurancePolicy(ctx context.Context, id int64, req *UpdateInsurancePolicyReq, actor string) (*InsurancePolicy, error) {
	p, err := s.GetInsurancePolicy(ctx, id)
	if err != nil {
		return nil, err
	}
	if req.SubjectID != nil {
		p.SubjectID = nil
		if *req.SubjectID > 0 {
			p.SubjectID = req.SubjectID
		}
	}
	if req.PolicyNo != nil {
		p.PolicyNo = *req.PolicyNo
	}
	if req.Name != nil {
		if strings.TrimSpace(*req.Name) == "" {
			return nil, newErrDetail(ErrParam, "保单名称不能为空")
		}
		p.Name = *req.Name
	}
	if req.Insurer != nil {
		p.Insurer = *req.Insurer
	}
	if req.PolicyType != nil {
		p.PolicyType = *req.PolicyType
	}
	if req.InsuredName != nil {
		p.InsuredName = *req.InsuredName
	}
	if req.InsuredUserID != nil {
		p.InsuredUserID = req.InsuredUserID
	}
	if req.Beneficiary != nil {
		p.Beneficiary = *req.Beneficiary
	}
	if req.CoverageAmount != nil {
		v, err := parseMoney(*req.CoverageAmount)
		if err != nil || v.Sign() < 0 {
			return nil, newErr(ErrInvalidAmount)
		}
		p.CoverageAmount = normalizeMoney(v)
	}
	if req.PremiumAmount != nil {
		v, err := parseMoney(*req.PremiumAmount)
		if err != nil || v.Sign() < 0 {
			return nil, newErr(ErrInvalidAmount)
		}
		p.PremiumAmount = normalizeMoney(v)
	}
	if req.Currency != nil {
		p.Currency = strings.ToUpper(strings.TrimSpace(*req.Currency))
	}
	if req.PaymentFrequency != nil {
		if !validPaymentFrequencies[*req.PaymentFrequency] {
			return nil, newErrDetail(ErrInvalidType, "payment_frequency 非法")
		}
		p.PaymentFrequency = *req.PaymentFrequency
	}
	if req.StartDate != nil {
		p.StartDate, err = parseOptionalDateString(*req.StartDate)
		if err != nil {
			return nil, err
		}
	}
	if req.EndDate != nil {
		p.EndDate, err = parseOptionalDateString(*req.EndDate)
		if err != nil {
			return nil, err
		}
	}
	if req.NextPaymentDate != nil {
		p.NextPaymentDate, err = parseOptionalDateString(*req.NextPaymentDate)
		if err != nil {
			return nil, err
		}
	}
	if req.IncludeInNetWorth != nil {
		p.IncludeInNetWorth = *req.IncludeInNetWorth
	}
	if req.CountMode != nil {
		p.CountMode = *req.CountMode
	}
	if req.ReminderDays != nil {
		p.ReminderDays = *req.ReminderDays
	}
	if req.Status != nil {
		p.Status = *req.Status
	}
	if req.Note != nil {
		p.Note = *req.Note
	}
	if req.Attachments != nil {
		p.Attachments = req.Attachments
	}
	if err := s.repo.UpdateInsurancePolicy(ctx, p); err != nil {
		if isNotFound(err) {
			return nil, newErr(ErrPolicyNotFound)
		}
		return nil, err
	}
	return s.GetInsurancePolicy(ctx, id)
}

func (s *Service) DeleteInsurancePolicy(ctx context.Context, id int64) error {
	if _, err := s.GetInsurancePolicy(ctx, id); err != nil {
		return err
	}
	if err := s.repo.DeleteInsurancePolicy(ctx, id); err != nil {
		if isNotFound(err) {
			return newErr(ErrPolicyNotFound)
		}
		return err
	}
	return nil
}

func (s *Service) ListInsured(ctx context.Context, policyID int64) ([]Insured, error) {
	if _, err := s.GetInsurancePolicy(ctx, policyID); err != nil {
		return nil, err
	}
	return s.repo.ListInsured(ctx, policyID)
}

func (s *Service) AddInsured(ctx context.Context, policyID int64, req *AddInsuredReq) (*Insured, error) {
	if _, err := s.GetInsurancePolicy(ctx, policyID); err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.Name) == "" {
		return nil, newErrDetail(ErrParam, "被保人姓名不能为空")
	}
	return s.repo.AddInsured(ctx, &Insured{
		PolicyID: policyID, Name: req.Name, UserID: req.UserID, Relation: req.Relation, Note: req.Note,
	})
}

func (s *Service) RemoveInsured(ctx context.Context, policyID, id int64) error {
	if _, err := s.GetInsurancePolicy(ctx, policyID); err != nil {
		return err
	}
	if err := s.repo.RemoveInsured(ctx, policyID, id); err != nil {
		if isNotFound(err) {
			return newErr(ErrParam)
		}
		return err
	}
	return nil
}

// ---------- 缴费 ----------

func (s *Service) ListPremiums(ctx context.Context, req *ListPremiumsReq) ([]InsurancePremium, error) {
	return s.repo.ListPremiums(ctx, req)
}

func (s *Service) GeneratePremiums(ctx context.Context, policyID int64, req *GeneratePremiumsReq) ([]InsurancePremium, error) {
	policy, err := s.GetInsurancePolicy(ctx, policyID)
	if err != nil {
		return nil, err
	}
	count := req.Count
	if count <= 0 {
		count = 1
	}
	if policy.PaymentFrequency == "once" {
		count = 1
	}
	if count > 120 {
		return nil, newErrDetail(ErrParam, "count 不能超过 120")
	}
	start := time.Now()
	if strings.TrimSpace(req.StartDate) != "" {
		t, err := parseDate(req.StartDate)
		if err != nil {
			return nil, newErr(ErrInvalidDate)
		}
		start = t
	} else if policy.NextPaymentDate != nil {
		start = *policy.NextPaymentDate
	} else if policy.StartDate != nil {
		start = *policy.StartDate
	}
	periodNo, err := s.repo.NextPremiumPeriod(ctx, policyID)
	if err != nil {
		return nil, err
	}
	created := make([]InsurancePremium, 0, count)
	for i := 0; i < count; i++ {
		due := addFrequency(start, policy.PaymentFrequency, i)
		item := &InsurancePremium{
			PolicyID: policyID, PeriodNo: periodNo + i, DueDate: due,
			Amount: policy.PremiumAmount, Currency: policy.Currency, Status: PremiumStatusPending,
		}
		ok, err := s.repo.CreatePremium(ctx, item)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		created = append(created, *item)
	}
	if len(created) > 0 {
		next := addFrequency(start, policy.PaymentFrequency, count)
		policy.NextPaymentDate = &next
		_ = s.repo.UpdateInsurancePolicy(ctx, policy)
	}
	return created, nil
}

func (s *Service) PayPremium(ctx context.Context, premiumID int64, req *PayPremiumReq, actor string) (*Journal, error) {
	premium, err := s.repo.GetPremium(ctx, premiumID)
	if isNotFound(err) {
		return nil, newErr(ErrPremiumNotFound)
	}
	if err != nil {
		return nil, err
	}
	if premium.Status == PremiumStatusPaid {
		return nil, newErrDetail(ErrParam, "该期保费已缴")
	}
	policy, err := s.GetInsurancePolicy(ctx, premium.PolicyID)
	if err != nil {
		return nil, err
	}
	premiumCurrency := strings.ToUpper(premium.Currency)
	account, err := s.GetAccount(ctx, req.AccountID)
	if err != nil {
		return nil, err
	}
	accountCurrency := strings.ToUpper(account.Currency)
	if accountCurrency != premiumCurrency && accountCurrency != "CNY" {
		return nil, newErrDetail(ErrParam, "付款账户币种必须与保费币种一致或为 CNY")
	}
	expenseAccountID := req.ExpenseAccountID
	if expenseAccountID <= 0 {
		acc, err := s.ensureInsuranceExpenseAccount(ctx, actor)
		if err != nil {
			return nil, err
		}
		expenseAccountID = acc.ID
	} else if _, err := s.GetAccount(ctx, expenseAccountID); err != nil {
		return nil, err
	}
	paidDate := time.Now()
	if strings.TrimSpace(req.PaidDate) != "" {
		t, err := parseDate(req.PaidDate)
		if err != nil {
			return nil, newErr(ErrInvalidDate)
		}
		paidDate = t
	}
	amountCNY := premium.Amount
	if premiumCurrency != "CNY" {
		rate, ok, err := s.latestFxRateResolved(ctx, premiumCurrency, paidDate)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, newErrDetail(ErrMissingFxRate, "缺少 "+premiumCurrency+" 汇率")
		}
		amountCNY = normalizeMoney(new(big.Rat).Mul(mustMoney(premium.Amount), mustMoney(rate)))
	}
	payAmount := moneyNeg(premium.Amount)
	payCurrency := premiumCurrency
	if accountCurrency != premiumCurrency {
		payAmount = moneyNeg(amountCNY)
		payCurrency = accountCurrency
	}
	note := req.Note
	if note == "" {
		note = fmt.Sprintf("保险缴费 %s 第 %d 期", policy.Name, premium.PeriodNo)
	}
	journal, err := s.CreateJournal(ctx, &CreateJournalReq{
		SubjectID: policy.SubjectID, EntryType: JournalTypeExpense, OccurredAt: paidDate.Format("2006-01-02"),
		Vendor: policy.Insurer, Note: note, Source: "insurance",
		ExternalID: fmt.Sprintf("premium-%d", premium.ID),
		Postings: []PostingReq{
			{AccountID: req.AccountID, Amount: payAmount, Currency: payCurrency, AmountCNY: moneyNeg(amountCNY)},
			{AccountID: expenseAccountID, Amount: amountCNY, Currency: "CNY", AmountCNY: amountCNY},
		},
	}, actor)
	if err != nil {
		return nil, err
	}
	if err := s.repo.MarkPremiumPaid(ctx, premium.ID, journal.ID, paidDate); err != nil {
		if isNotFound(err) {
			return journal, nil
		}
		return nil, err
	}
	return journal, nil
}

func (s *Service) ensureInsuranceExpenseAccount(ctx context.Context, actor string) (*Account, error) {
	accounts, err := s.repo.ListAccounts(ctx, &ListAccountsReq{})
	if err != nil {
		return nil, err
	}
	for _, acc := range accounts {
		if acc.Name == "保险费用" && acc.AccountType == AccountExpense && !acc.Deleted {
			return &acc, nil
		}
	}
	return s.repo.CreateAccount(ctx, &Account{
		Name: "保险费用", AccountType: AccountExpense, Currency: "CNY", LiquidityClass: LiquidityFixed,
		IncludeInAssets: false, IncludeInStats: false, Ownership: OwnershipOwn, ShareScope: ShareScopePrivate,
		BillCurrency: "CNY", Status: "active", CreatedBy: actor, UpdatedBy: actor,
	})
}

func addFrequency(start time.Time, frequency string, index int) time.Time {
	switch frequency {
	case "monthly":
		return start.AddDate(0, index, 0)
	case "quarterly":
		return start.AddDate(0, index*3, 0)
	case "yearly":
		return start.AddDate(index, 0, 0)
	default:
		return start
	}
}

func parseOptionalDateString(value string) (*time.Time, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	t, err := parseDate(value)
	if err != nil {
		return nil, newErr(ErrInvalidDate)
	}
	return &t, nil
}

func parseMoneyOrZero(value string) (*big.Rat, error) {
	if strings.TrimSpace(value) == "" {
		return new(big.Rat), nil
	}
	return parseMoney(value)
}
