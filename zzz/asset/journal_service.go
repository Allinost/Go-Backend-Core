package asset

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/Allinost/go-backend-core/internal/pkg/logger"
	ia "github.com/Allinost/go-backend-core/zzz/ia"
)

const trashRetentionDays = 30

// CreateJournal 创建复式记账凭证。
func (s *Service) CreateJournal(ctx context.Context, req *CreateJournalReq, actor string) (*Journal, error) {
	return s.CreateJournalScoped(ctx, req, actor, AccessScope{All: true})
}

// CreateJournalScoped 创建复式记账凭证，并按账户主体校验分录账户写权限。
func (s *Service) CreateJournalScoped(ctx context.Context, req *CreateJournalReq, actor string, scope AccessScope) (*Journal, error) {
	if len(req.Postings) < 2 {
		return nil, newErrDetail(ErrJournalUnbalanced, "凭证至少需要两条分录")
	}
	entryType := req.EntryType
	if entryType == "" {
		entryType = JournalTypeExpense
	}
	if !validJournalTypes[entryType] {
		return nil, newErr(ErrInvalidType)
	}
	occurred := time.Now()
	if strings.TrimSpace(req.OccurredAt) != "" {
		t, err := parseDateTime(req.OccurredAt)
		if err != nil {
			return nil, newErr(ErrInvalidDate)
		}
		occurred = t
	}
	postedAt := occurred
	if strings.TrimSpace(req.PostedAt) != "" {
		t, err := parseDateTime(req.PostedAt)
		if err != nil {
			return nil, newErr(ErrInvalidDate)
		}
		postedAt = t
	}
	source := strings.TrimSpace(req.Source)
	if source == "" {
		source = "manual"
	}
	externalID := strings.TrimSpace(req.ExternalID)
	if externalID != "" {
		if existing, err := s.repo.GetJournalByExternal(ctx, source, externalID); err == nil {
			if err := s.ensureJournalAccess(ctx, existing, scope, true); err != nil {
				return nil, err
			}
			return existing, nil
		} else if !isNotFound(err) {
			return nil, err
		}
	}

	postings, subjectID, err := s.preparePostings(ctx, req.SubjectID, req.Postings, occurred)
	if err != nil {
		return nil, err
	}
	if err := s.ensureSubjectAccess(ctx, req.SubjectID, scope); err != nil {
		return nil, err
	}
	accountIDs := make([]int64, 0, len(postings))
	for _, p := range postings {
		accountIDs = append(accountIDs, p.AccountID)
	}
	if err := s.ensureAccountsAccess(ctx, accountIDs, scope, true); err != nil {
		return nil, err
	}
	if err := s.applyAutoRulesToPostings(ctx, subjectID, entryType, source, req.Vendor, req.Note, postings); err != nil {
		return nil, err
	}
	if err := validatePostings(postings); err != nil {
		return nil, err
	}
	tags := req.Tags
	if tags == nil {
		tags = []string{}
	}
	journal := &Journal{
		SubjectID: subjectID, EntryType: entryType, OccurredAt: occurred, PostedAt: &postedAt,
		CategoryID: req.CategoryID, Vendor: req.Vendor, Tags: tags, Note: req.Note,
		Source: source, ExternalID: externalID, Status: JournalStatusPosted, CreatedBy: actor,
	}
	return s.repo.CreateJournalWithPostings(ctx, journal, postings)
}

// preparePostings 校验账户、补全币种与 CNY 金额，返回规范后的分录。
func (s *Service) preparePostings(ctx context.Context, subjectID *int64, inputs []PostingReq, occurred time.Time) ([]Posting, *int64, error) {
	postings := make([]Posting, 0, len(inputs))
	var inferredSubject *int64
	if subjectID != nil && *subjectID > 0 {
		if _, err := s.GetSubject(ctx, *subjectID); err != nil {
			return nil, nil, err
		}
		value := *subjectID
		inferredSubject = &value
	}
	for _, in := range inputs {
		if in.AccountID <= 0 {
			return nil, nil, newErrDetail(ErrParam, "account_id 不能为空")
		}
		acc, err := s.repo.GetAccount(ctx, in.AccountID)
		if err != nil {
			if isNotFound(err) {
				return nil, nil, newErr(ErrAccountNotFound)
			}
			return nil, nil, err
		}
		if acc.Deleted {
			return nil, nil, newErrDetail(ErrAccountNotFound, acc.Name+" 已删除")
		}
		amount, err := parseMoney(in.Amount)
		if err != nil {
			return nil, nil, err
		}
		if amount.Sign() == 0 {
			return nil, nil, newErrDetail(ErrInvalidAmount, "分录金额不能为 0")
		}
		currency := strings.ToUpper(strings.TrimSpace(in.Currency))
		if currency == "" {
			currency = strings.ToUpper(acc.Currency)
		}
		if currency == "" {
			currency = "CNY"
		}
		amountText := normalizeMoney(amount)
		var cnyText string
		if strings.TrimSpace(in.AmountCNY) != "" {
			cny, err := parseMoney(in.AmountCNY)
			if err != nil {
				return nil, nil, err
			}
			if currency == "CNY" && !moneyEqual(amountText, normalizeMoney(cny)) {
				return nil, nil, newErrDetail(ErrJournalUnbalanced, "CNY 分录的 amount_cny 必须等于 amount")
			}
			cnyText = normalizeMoney(cny)
		} else if currency == "CNY" {
			cnyText = amountText
		} else {
			rate, ok, err := s.latestFxRateResolved(ctx, currency, occurred)
			if err != nil {
				return nil, nil, err
			}
			if !ok {
				return nil, nil, newErrDetail(ErrMissingFxRate, "缺少 "+currency+" 在 "+occurred.Format("2006-01-02")+" 前的汇率")
			}
			rateRat, err := parseMoney(rate)
			if err != nil {
				return nil, nil, newErrDetail(ErrMissingFxRate, currency+" 汇率非法")
			}
			cnyText = normalizeMoney(new(big.Rat).Mul(amount, rateRat))
		}
		if inferredSubject == nil && acc.SubjectID != nil && *acc.SubjectID > 0 {
			value := *acc.SubjectID
			inferredSubject = &value
		}
		postings = append(postings, Posting{
			AccountID: in.AccountID, Amount: amountText, Currency: currency,
			AmountCNY: cnyText, CategoryID: in.CategoryID, Memo: in.Memo,
		})
	}
	return postings, inferredSubject, nil
}

// validatePostings 校验同币种 amount 平衡，或跨币种 amount_cny 平衡。
func validatePostings(postings []Posting) error {
	currencies := make(map[string]bool, len(postings))
	amountSum := new(big.Rat)
	cnySum := new(big.Rat)
	for _, p := range postings {
		currencies[p.Currency] = true
		amount, err := parseMoney(p.Amount)
		if err != nil {
			return err
		}
		amountSum.Add(amountSum, amount)
		cny, err := parseMoney(p.AmountCNY)
		if err != nil {
			return err
		}
		cnySum.Add(cnySum, cny)
	}
	if len(currencies) <= 1 {
		if amountSum.Sign() != 0 {
			return newErrDetail(ErrJournalUnbalanced, "同币种凭证借贷不平衡: "+normalizeMoney(amountSum))
		}
		return nil
	}
	if cnySum.Sign() != 0 {
		return newErrDetail(ErrJournalUnbalanced, "跨币种凭证折算后不平衡: "+normalizeMoney(cnySum))
	}
	return nil
}

// CreateTransfer 账户互转，支持跨币种。
func (s *Service) CreateTransfer(ctx context.Context, req *CreateTransferReq, actor string) (*Journal, error) {
	return s.CreateTransferScoped(ctx, req, actor, AccessScope{All: true})
}

// CreateTransferScoped 账户互转，并校验转出/转入账户写权限及主体访问权限。
func (s *Service) CreateTransferScoped(ctx context.Context, req *CreateTransferReq, actor string, scope AccessScope) (*Journal, error) {
	if req.FromAccount <= 0 || req.ToAccount <= 0 || req.FromAccount == req.ToAccount {
		return nil, newErrDetail(ErrParam, "转出与转入账户必须不同且有效")
	}
	amount, err := parseMoney(req.Amount)
	if err != nil {
		return nil, err
	}
	if amount.Sign() <= 0 {
		return nil, newErrDetail(ErrInvalidAmount, "转账金额必须大于 0")
	}
	occurred := time.Now()
	if strings.TrimSpace(req.OccurredAt) != "" {
		t, err := parseDateTime(req.OccurredAt)
		if err != nil {
			return nil, newErr(ErrInvalidDate)
		}
		occurred = t
	}
	from, err := s.repo.GetAccount(ctx, req.FromAccount)
	if err != nil {
		if isNotFound(err) {
			return nil, newErr(ErrAccountNotFound)
		}
		return nil, err
	}
	to, err := s.repo.GetAccount(ctx, req.ToAccount)
	if err != nil {
		if isNotFound(err) {
			return nil, newErr(ErrAccountNotFound)
		}
		return nil, err
	}
	if err := s.ensureSubjectAccess(ctx, req.SubjectID, scope); err != nil {
		return nil, err
	}
	if err := s.ensureAccountsAccess(ctx, []int64{from.ID, to.ID}, scope, true); err != nil {
		return nil, err
	}
	fromCurrency := strings.ToUpper(strings.TrimSpace(req.Currency))
	if fromCurrency == "" {
		fromCurrency = strings.ToUpper(from.Currency)
	}
	if fromCurrency == "" {
		fromCurrency = "CNY"
	}
	fromAmount := normalizeMoney(amount)
	var fromCNY string
	if fromCurrency == "CNY" {
		fromCNY = fromAmount
	} else {
		rate, ok, err := s.latestFxRateResolved(ctx, fromCurrency, occurred)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, newErrDetail(ErrMissingFxRate, "缺少 "+fromCurrency+" 汇率")
		}
		rateRat, err := parseMoney(rate)
		if err != nil {
			return nil, err
		}
		fromCNY = normalizeMoney(new(big.Rat).Mul(amount, rateRat))
	}
	toCurrency := strings.ToUpper(to.Currency)
	if toCurrency == "" {
		toCurrency = "CNY"
	}
	var toAmount string
	if strings.TrimSpace(req.ToAmount) != "" {
		toRat, err := parseMoney(req.ToAmount)
		if err != nil {
			return nil, err
		}
		toAmount = normalizeMoney(toRat)
	} else if toCurrency == fromCurrency {
		toAmount = fromAmount
	} else if toCurrency == "CNY" {
		toAmount = fromCNY
	} else {
		rate, ok, err := s.latestFxRateResolved(ctx, toCurrency, occurred)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, newErrDetail(ErrMissingFxRate, "缺少 "+toCurrency+" 汇率，请指定 to_amount")
		}
		rateRat, err := parseMoney(rate)
		if err != nil {
			return nil, err
		}
		cny, err := parseMoney(fromCNY)
		if err != nil {
			return nil, err
		}
		toAmount = normalizeMoney(new(big.Rat).Quo(cny, rateRat))
	}
	postings := []Posting{
		{AccountID: req.FromAccount, Amount: moneyNeg(fromAmount), Currency: fromCurrency, AmountCNY: moneyNeg(fromCNY), Memo: "转出"},
		{AccountID: req.ToAccount, Amount: toAmount, Currency: toCurrency, AmountCNY: fromCNY, Memo: "转入"},
	}
	if err := validatePostings(postings); err != nil {
		return nil, err
	}
	subjectID := req.SubjectID
	if subjectID == nil && from.SubjectID != nil {
		subjectID = from.SubjectID
	}
	source := strings.TrimSpace(req.Source)
	if source == "" {
		source = "manual"
	}
	journal := &Journal{
		SubjectID: subjectID, EntryType: JournalTypeTransfer, OccurredAt: occurred, PostedAt: &occurred,
		Tags: []string{}, Note: req.Note, Source: source, ExternalID: strings.TrimSpace(req.ExternalID),
		Status: JournalStatusPosted, CreatedBy: actor,
	}
	if journal.ExternalID != "" {
		if existing, err := s.repo.GetJournalByExternal(ctx, source, journal.ExternalID); err == nil {
			if err := s.ensureJournalAccess(ctx, existing, scope, true); err != nil {
				return nil, err
			}
			return existing, nil
		} else if !isNotFound(err) {
			return nil, err
		}
	}
	created, err := s.repo.CreateJournalWithPostings(ctx, journal, postings)
	if err != nil {
		return nil, err
	}
	s.syncTransferToIACash(ctx, from, to, created, req.Note)
	return created, nil
}

// syncTransferToIACash 将资产账户转账联动到 IA 现金流水：
// 银行→券商记为 deposit，券商→银行记为 withdraw；双方均为 IA 关联账户时记 transfer_out / transfer_in。
func (s *Service) syncTransferToIACash(ctx context.Context, from, to *Account, journal *Journal, note string) {
	iaSvc, ok := getIAService()
	if !ok || journal == nil || from == nil || to == nil || len(journal.Postings) < 2 {
		return
	}
	fromIA, toIA := "", ""
	if from.IAAccountID != nil {
		fromIA = strings.TrimSpace(*from.IAAccountID)
	}
	if to.IAAccountID != nil {
		toIA = strings.TrimSpace(*to.IAAccountID)
	}
	if fromIA == "" && toIA == "" {
		return
	}
	fromAmt := absMoneyFloat(journal.Postings[0].Amount)
	toAmt := absMoneyFloat(journal.Postings[1].Amount)
	if fromAmt <= 0 || toAmt <= 0 {
		return
	}
	date := journal.OccurredAt.Format(dateLayout)
	remark := strings.TrimSpace(note)
	if remark == "" {
		remark = fmt.Sprintf("资产转账 #%d %s → %s", journal.ID, from.Name, to.Name)
	}
	save := func(req *ia.CreateCashFlowReq) {
		if _, err := iaSvc.CreateCashFlow(ctx, req); err != nil {
			logger.Warn().Err(err).Str("account", req.AccountID).Str("external_id", req.ExternalID).Msg("asset: 联动 IA 现金流水失败")
		}
	}
	switch {
	case fromIA != "" && toIA != "":
		save(&ia.CreateCashFlowReq{
			AccountID: fromIA, FlowType: string(ia.CashFlowTransferOut), Amount: fromAmt,
			Currency: journal.Postings[0].Currency, FlowDate: date, CounterAcctID: toIA,
			Remark: remark, Source: "asset_transfer", ExternalID: fmt.Sprintf("asset-journal-%d-out", journal.ID),
			AssetAccountID: &from.ID,
		})
		save(&ia.CreateCashFlowReq{
			AccountID: toIA, FlowType: string(ia.CashFlowTransferIn), Amount: toAmt,
			Currency: journal.Postings[1].Currency, FlowDate: date, CounterAcctID: fromIA,
			Remark: remark, Source: "asset_transfer", ExternalID: fmt.Sprintf("asset-journal-%d-in", journal.ID),
			AssetAccountID: &to.ID,
		})
	case toIA != "":
		save(&ia.CreateCashFlowReq{
			AccountID: toIA, FlowType: string(ia.CashFlowDepositIn), Amount: toAmt,
			Currency: journal.Postings[1].Currency, FlowDate: date, Remark: remark,
			Source: "asset_transfer", ExternalID: fmt.Sprintf("asset-journal-%d-in", journal.ID),
			AssetAccountID: &to.ID,
		})
	default:
		save(&ia.CreateCashFlowReq{
			AccountID: fromIA, FlowType: string(ia.CashFlowWithdrawOut), Amount: fromAmt,
			Currency: journal.Postings[0].Currency, FlowDate: date, Remark: remark,
			Source: "asset_transfer", ExternalID: fmt.Sprintf("asset-journal-%d-out", journal.ID),
			AssetAccountID: &from.ID,
		})
	}
}

func absMoneyFloat(value string) float64 {
	r, err := parseMoney(value)
	if err != nil {
		return 0
	}
	f, _ := new(big.Rat).Abs(r).Float64()
	return round4(f)
}

// CreateRefund 按原凭证生成反向分录。
func (s *Service) CreateRefund(ctx context.Context, journalID int64, req *RefundReq, actor string) (*Journal, error) {
	return s.CreateRefundScoped(ctx, journalID, req, actor, AccessScope{All: true})
}

// CreateRefundScoped 按原凭证生成反向分录，并校验原凭证账户写权限。
func (s *Service) CreateRefundScoped(ctx context.Context, journalID int64, req *RefundReq, actor string, scope AccessScope) (*Journal, error) {
	original, err := s.GetJournal(ctx, journalID)
	if err != nil {
		return nil, err
	}
	if err := s.ensureJournalAccess(ctx, original, scope, true); err != nil {
		return nil, err
	}
	if original.Status != JournalStatusPosted {
		return nil, newErr(ErrJournalVoided)
	}
	occurred := time.Now()
	if strings.TrimSpace(req.OccurredAt) != "" {
		t, err := parseDateTime(req.OccurredAt)
		if err != nil {
			return nil, newErr(ErrInvalidDate)
		}
		occurred = t
	}
	source := strings.TrimSpace(req.Source)
	if source == "" {
		source = "manual"
	}
	externalID := strings.TrimSpace(req.ExternalID)
	if externalID == "" {
		externalID = fmt.Sprintf("refund-%d", original.ID)
	}
	if existing, err := s.repo.GetJournalByExternal(ctx, source, externalID); err == nil {
		if err := s.ensureJournalAccess(ctx, existing, scope, true); err != nil {
			return nil, err
		}
		return existing, nil
	} else if !isNotFound(err) {
		return nil, err
	}
	postings := make([]Posting, 0, len(original.Postings))
	for _, p := range original.Postings {
		postings = append(postings, Posting{
			AccountID: p.AccountID, Amount: moneyNeg(p.Amount), Currency: p.Currency,
			AmountCNY: moneyNeg(p.AmountCNY), CategoryID: p.CategoryID, Memo: "退款冲销",
		})
	}
	if err := validatePostings(postings); err != nil {
		return nil, err
	}
	note := req.Note
	if note == "" {
		note = fmt.Sprintf("退款冲销凭证 #%d", original.ID)
	}
	journal := &Journal{
		SubjectID: original.SubjectID, EntryType: JournalTypeRefund, OccurredAt: occurred, PostedAt: &occurred,
		CategoryID: original.CategoryID, Tags: []string{}, Note: note, Source: source, ExternalID: externalID,
		Status: JournalStatusPosted, CreatedBy: actor,
	}
	return s.repo.CreateJournalWithPostings(ctx, journal, postings)
}

func (s *Service) GetJournal(ctx context.Context, id int64) (*Journal, error) {
	journal, err := s.repo.GetJournal(ctx, id)
	if isNotFound(err) {
		return nil, newErr(ErrJournalNotFound)
	}
	return journal, err
}

func (s *Service) GetJournalScoped(ctx context.Context, id int64, scope AccessScope) (*Journal, error) {
	journal, err := s.GetJournal(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := s.ensureJournalAccess(ctx, journal, scope, false); err != nil {
		return nil, err
	}
	return journal, nil
}

func (s *Service) ListJournals(ctx context.Context, req *ListJournalsReq) ([]Journal, bool, int, error) {
	return s.ListJournalsScoped(ctx, req, AccessScope{All: true})
}

// ListJournalsScoped 按账户主体可读范围过滤凭证列表。
func (s *Service) ListJournalsScoped(ctx context.Context, req *ListJournalsReq, scope AccessScope) ([]Journal, bool, int, error) {
	req.Normalize()
	if scope.All {
		return s.repo.ListJournals(ctx, req)
	}
	ids, err := s.readableAccountIDs(ctx, scope)
	if err != nil {
		return nil, false, 0, err
	}
	return s.repo.ListJournalsScoped(ctx, req, ids, true)
}

// TrashJournal 将凭证移入回收站，保留 30 天。
func (s *Service) TrashJournal(ctx context.Context, id int64, actor, reason string) error {
	return s.TrashJournalScoped(ctx, id, actor, reason, AccessScope{All: true})
}

func (s *Service) TrashJournalScoped(ctx context.Context, id int64, actor, reason string, scope AccessScope) error {
	journal, err := s.GetJournal(ctx, id)
	if err != nil {
		return err
	}
	if err := s.ensureJournalAccess(ctx, journal, scope, true); err != nil {
		return err
	}
	purgeAfter := time.Now().AddDate(0, 0, trashRetentionDays)
	if err := s.repo.TrashJournal(ctx, id, actor, reason, purgeAfter); err != nil {
		if isNotFound(err) {
			return newErr(ErrJournalNotFound)
		}
		return err
	}
	return nil
}

func (s *Service) ListTrash(ctx context.Context) ([]TrashEntry, error) {
	return s.ListTrashScoped(ctx, AccessScope{All: true})
}

func (s *Service) ListTrashScoped(ctx context.Context, scope AccessScope) ([]TrashEntry, error) {
	items, err := s.repo.ListTrash(ctx)
	if err != nil {
		return nil, err
	}
	if scope.All {
		return items, nil
	}
	out := make([]TrashEntry, 0, len(items))
	for _, item := range items {
		var j Journal
		if err := json.Unmarshal(item.Payload, &j); err != nil {
			continue
		}
		if err := s.ensureJournalAccess(ctx, &j, scope, false); err != nil {
			if ae, ok := err.(*AssetError); ok && (ae.Code == ErrForbidden || ae.Code == ErrAccountNotFound) {
				continue
			}
			return nil, err
		}
		out = append(out, item)
	}
	return out, nil
}

func (s *Service) RestoreJournal(ctx context.Context, trashID int64) (*Journal, error) {
	return s.RestoreJournalScoped(ctx, trashID, AccessScope{All: true})
}

func (s *Service) RestoreJournalScoped(ctx context.Context, trashID int64, scope AccessScope) (*Journal, error) {
	if !scope.All {
		entry, err := s.repo.GetTrashEntry(ctx, trashID)
		if isNotFound(err) {
			return nil, newErr(ErrTrashNotFound)
		}
		if err != nil {
			return nil, err
		}
		var j Journal
		if err := json.Unmarshal(entry.Payload, &j); err != nil {
			return nil, err
		}
		if err := s.ensureJournalAccess(ctx, &j, scope, true); err != nil {
			return nil, err
		}
	}
	journal, err := s.repo.RestoreJournal(ctx, trashID)
	if isNotFound(err) {
		return nil, newErr(ErrTrashNotFound)
	}
	return journal, err
}

func (s *Service) PurgeTrash(ctx context.Context) (int64, error) {
	return s.repo.PurgeExpiredTrash(ctx)
}

// ReconciliationRow 账户余额与分录推导余额的差异。
type ReconciliationRow struct {
	AccountID      int64  `json:"account_id"`
	AccountName    string `json:"account_name"`
	StoredBalance  string `json:"stored_balance"`
	DerivedBalance string `json:"derived_balance"`
	Diff           string `json:"diff"`
}

// JournalReconciliation 对比账户 balance 与已过账分录合计。
func (s *Service) JournalReconciliation(ctx context.Context) ([]ReconciliationRow, error) {
	return s.JournalReconciliationScoped(ctx, AccessScope{All: true})
}

func (s *Service) JournalReconciliationScoped(ctx context.Context, scope AccessScope) ([]ReconciliationRow, error) {
	accounts, err := s.repo.ListAccounts(ctx, &ListAccountsReq{})
	if err != nil {
		return nil, err
	}
	if !scope.All {
		accounts, err = s.FilterReadableAccounts(ctx, accounts, scope.UserID, false)
		if err != nil {
			return nil, err
		}
	}
	derived, err := s.repo.DerivedBalances(ctx)
	if err != nil {
		return nil, err
	}
	rows := make([]ReconciliationRow, 0)
	for _, acc := range accounts {
		stored := normalizeMoney(new(big.Rat).SetFloat64(acc.Balance))
		got, ok := derived[acc.ID]
		if !ok {
			got = "0.0000"
		}
		got = normalizeMoney(mustMoney(got))
		diff := new(big.Rat).Sub(mustMoney(got), mustMoney(stored))
		if diff.Sign() == 0 {
			continue
		}
		rows = append(rows, ReconciliationRow{
			AccountID: acc.ID, AccountName: acc.Name, StoredBalance: stored,
			DerivedBalance: got, Diff: normalizeMoney(diff),
		})
	}
	return rows, nil
}

func mustMoney(value string) *big.Rat {
	r, err := parseMoney(value)
	if err != nil {
		return new(big.Rat)
	}
	return r
}

// MonthlyJournalBill 复式账单聚合。
type MonthlyJournalBill struct {
	From    string           `json:"from"`
	To      string           `json:"to"`
	Income  string           `json:"income"`
	Expense string           `json:"expense"`
	Net     string           `json:"net"`
	Rows    []JournalBillRow `json:"rows"`
}

func (s *Service) MonthlyJournalBill(ctx context.Context, year, month int) (*MonthlyJournalBill, error) {
	return s.MonthlyJournalBillScoped(ctx, year, month, AccessScope{All: true})
}

func (s *Service) MonthlyJournalBillScoped(ctx context.Context, year, month int, scope AccessScope) (*MonthlyJournalBill, error) {
	if year <= 0 {
		year = time.Now().Year()
	}
	if month < 1 || month > 12 {
		month = int(time.Now().Month())
	}
	from := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.Local)
	to := from.AddDate(0, 1, 0)
	var (
		rows []JournalBillRow
		err  error
	)
	if scope.All {
		rows, err = s.repo.JournalBillRows(ctx, from, to)
	} else {
		ids, ierr := s.readableAccountIDs(ctx, scope)
		if ierr != nil {
			return nil, ierr
		}
		rows, err = s.repo.JournalBillRowsScoped(ctx, from, to, ids, true)
	}
	if err != nil {
		return nil, err
	}
	result := &MonthlyJournalBill{From: from.Format("2006-01-02"), To: to.Format("2006-01-02"), Rows: rows}
	income := new(big.Rat)
	expense := new(big.Rat)
	for _, row := range rows {
		amount := mustMoney(row.Amount)
		switch row.EntryType {
		case JournalTypeIncome:
			income.Add(income, amount)
		case JournalTypeExpense:
			expense.Add(expense, amount)
		}
	}
	result.Income = normalizeMoney(income)
	result.Expense = normalizeMoney(expense)
	result.Net = normalizeMoney(new(big.Rat).Sub(income, expense))
	return result, nil
}
