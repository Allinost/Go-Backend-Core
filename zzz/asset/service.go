package asset

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/Allinost/go-backend-core/internal/services/configcenter"
	"github.com/Allinost/go-backend-core/internal/services/marketdata"
	"github.com/Allinost/go-backend-core/internal/services/outbox"
	ret "github.com/Allinost/go-backend-core/zzz/retirement"
)

const dateLayout = "2006-01-02"

type foodStoredValueBridge interface {
	AddStoredValueTxnByID(ctx context.Context, cardID int64, txnType string, amount float64, note string) error
}

type Service struct {
	repo            *Repository
	events          outbox.Emitter
	foodBridge      foodStoredValueBridge
	fxProviders     *marketdata.Registry
	fxResolver      *marketdata.FXResolver
	fxProviderStore configcenter.Store
	retireSvc       *ret.Service
}

func NewService(repo *Repository) *Service {
	return &Service{
		repo:        repo,
		fxProviders: newFxProviderRegistry(),
		fxResolver:  newFxResolver(repo),
	}
}

func (s *Service) SetFoodBridge(bridge foodStoredValueBridge) { s.foodBridge = bridge }

// SetRetirementService 注入独立退休规划领域服务。
func (s *Service) SetRetirementService(svc *ret.Service) { s.retireSvc = svc }

// ---------- 分类 ----------

func (s *Service) ListCategories(ctx context.Context, req *ListCategoriesReq) ([]Category, error) {
	return s.repo.ListCategories(ctx, req)
}

func (s *Service) CreateCategory(ctx context.Context, req *CreateCategoryReq) (*Category, error) {
	if strings.TrimSpace(req.Name) == "" {
		return nil, newErrDetail(ErrParam, "分类名称不能为空")
	}
	kind := req.Kind
	if kind == "" {
		kind = CategoryStoredValue
	}
	if !validCategoryKinds[kind] {
		return nil, newErr(ErrInvalidType)
	}
	include := true
	if req.IncludeInStats != nil {
		include = *req.IncludeInStats
	}
	return s.repo.CreateCategory(ctx, &Category{
		ParentID: req.ParentID, Kind: kind, Name: req.Name, SortOrder: req.SortOrder,
		Color: req.Color, IncludeInStats: include,
	})
}

func (s *Service) UpdateCategory(ctx context.Context, id int64, req *UpdateCategoryReq) (*Category, error) {
	c, err := s.repo.GetCategory(ctx, id)
	if err != nil {
		if isNotFound(err) {
			return nil, newErr(ErrCategoryNotFound)
		}
		return nil, err
	}
	if req.ParentID != nil {
		c.ParentID = req.ParentID
	}
	if req.Name != nil {
		if strings.TrimSpace(*req.Name) == "" {
			return nil, newErrDetail(ErrParam, "分类名称不能为空")
		}
		c.Name = *req.Name
	}
	if req.SortOrder != nil {
		c.SortOrder = *req.SortOrder
	}
	if req.Color != nil {
		c.Color = *req.Color
	}
	if req.IncludeInStats != nil {
		c.IncludeInStats = *req.IncludeInStats
	}
	if err := s.repo.UpdateCategory(ctx, c); err != nil {
		return nil, err
	}
	return s.repo.GetCategory(ctx, id)
}

func (s *Service) DeleteCategory(ctx context.Context, id int64) error {
	count, err := s.repo.CountCategoryRefs(ctx, id)
	if err != nil {
		return err
	}
	if count > 0 {
		return newErrDetail(ErrParam, "分类下仍有条目或流水，不能删除")
	}
	if err := s.repo.DeleteCategory(ctx, id); err != nil {
		if isNotFound(err) {
			return newErr(ErrCategoryNotFound)
		}
		return err
	}
	return nil
}

// ---------- 账户 ----------

func (s *Service) ListAccounts(ctx context.Context, req *ListAccountsReq) ([]Account, error) {
	return s.repo.ListAccounts(ctx, req)
}

func (s *Service) GetAccount(ctx context.Context, id int64) (*Account, error) {
	a, err := s.repo.GetAccount(ctx, id)
	if isNotFound(err) {
		return nil, newErr(ErrAccountNotFound)
	}
	return a, err
}

func (s *Service) CreateAccount(ctx context.Context, req *CreateAccountReq, actor string) (*Account, error) {
	if strings.TrimSpace(req.Name) == "" {
		return nil, newErrDetail(ErrParam, "账户名称不能为空")
	}
	accountType := req.AccountType
	if accountType == "" {
		accountType = AccountBankCard
	}
	if !validAccountTypes[accountType] {
		return nil, newErr(ErrInvalidType)
	}
	liquidity := req.LiquidityClass
	if liquidity == "" {
		if accountType == AccountCreditCard {
			liquidity = LiquidityLiability
		} else {
			liquidity = LiquidityLiquid
		}
	}
	if !validLiquidity[liquidity] {
		return nil, newErr(ErrInvalidType)
	}
	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	if currency == "" {
		currency = "CNY"
	}
	balance := 0.0
	if req.Balance != nil {
		balance = *req.Balance
	}
	if balance < 0 {
		return nil, newErrDetail(ErrInvalidAmount, "余额不能为负数")
	}
	include := true
	if req.IncludeInAssets != nil {
		include = *req.IncludeInAssets
	}
	// 费用/收入科目是复式记账对手方，强制不计入资产。
	if accountType == AccountExpense || accountType == AccountRevenue {
		include = false
		liquidity = LiquidityFixed
	}
	status := req.Status
	if status == "" {
		status = "active"
	}
	if req.BillDay != nil && (*req.BillDay < 1 || *req.BillDay > 31) {
		return nil, newErrDetail(ErrParam, "账单日必须在 1-31")
	}
	if req.RepayDay != nil && (*req.RepayDay < 1 || *req.RepayDay > 31) {
		return nil, newErrDetail(ErrParam, "还款日必须在 1-31")
	}
	ownership := req.Ownership
	if ownership == "" {
		ownership = OwnershipOwn
	}
	if !validOwnerships[ownership] {
		return nil, newErrDetail(ErrInvalidType, "ownership 非法")
	}
	shareScope := req.ShareScope
	if shareScope == "" {
		shareScope = ShareScopePrivate
	}
	if !validShareScopes[shareScope] {
		return nil, newErrDetail(ErrInvalidType, "share_scope 非法")
	}
	includeInStats := true
	if req.IncludeInStats != nil {
		includeInStats = *req.IncludeInStats
	}
	if accountType == AccountExpense || accountType == AccountRevenue {
		includeInStats = false
	}
	billCurrency := strings.ToUpper(strings.TrimSpace(req.BillCurrency))
	if billCurrency == "" {
		billCurrency = currency
	}
	var subjectID *int64
	if req.SubjectID != nil && *req.SubjectID > 0 {
		subjectID = req.SubjectID
	}
	var linkedAccountID *int64
	if req.LinkedAccountID != nil && *req.LinkedAccountID > 0 {
		linkedAccountID = req.LinkedAccountID
	}
	if err := s.validateAccountSubject(ctx, subjectID); err != nil {
		return nil, err
	}
	if err := s.validateLinkedAccount(ctx, 0, linkedAccountID); err != nil {
		return nil, err
	}
	return s.repo.CreateAccount(ctx, &Account{
		Name: req.Name, AccountType: accountType, Institution: req.Institution, Currency: currency,
		Last4: req.Last4, Balance: round4(balance), AvailableBalance: req.AvailableBalance,
		CreditLimit: req.CreditLimit, BillDay: req.BillDay, RepayDay: req.RepayDay,
		IncludeInAssets: include, LiquidityClass: liquidity, AssetClass: normalizeAssetClass(req.AssetClass), IAAccountID: req.IAAccountID,
		SubjectID: subjectID, Ownership: ownership, IncludeInStats: includeInStats,
		ShareScope: shareScope, LinkedAccountID: linkedAccountID, BillCurrency: billCurrency,
		Status: status, Note: req.Note, CreatedBy: actor, UpdatedBy: actor,
	})
}

func (s *Service) UpdateAccount(ctx context.Context, id int64, req *UpdateAccountReq, actor string) (*Account, error) {
	a, err := s.GetAccount(ctx, id)
	if err != nil {
		return nil, err
	}
	if req.Name != nil {
		if strings.TrimSpace(*req.Name) == "" {
			return nil, newErrDetail(ErrParam, "账户名称不能为空")
		}
		a.Name = *req.Name
	}
	if req.AccountType != nil {
		if !validAccountTypes[*req.AccountType] {
			return nil, newErr(ErrInvalidType)
		}
		a.AccountType = *req.AccountType
	}
	if req.Institution != nil {
		a.Institution = *req.Institution
	}
	if req.Currency != nil {
		a.Currency = strings.ToUpper(*req.Currency)
	}
	if req.Last4 != nil {
		a.Last4 = *req.Last4
	}
	if req.Balance != nil {
		if *req.Balance < 0 {
			return nil, newErrDetail(ErrInvalidAmount, "余额不能为负数")
		}
		a.Balance = round4(*req.Balance)
	}
	if req.AvailableBalance != nil {
		a.AvailableBalance = req.AvailableBalance
	}
	if req.CreditLimit != nil {
		a.CreditLimit = req.CreditLimit
	}
	if req.BillDay != nil {
		if *req.BillDay < 1 || *req.BillDay > 31 {
			return nil, newErrDetail(ErrParam, "账单日必须在 1-31")
		}
		a.BillDay = req.BillDay
	}
	if req.RepayDay != nil {
		if *req.RepayDay < 1 || *req.RepayDay > 31 {
			return nil, newErrDetail(ErrParam, "还款日必须在 1-31")
		}
		a.RepayDay = req.RepayDay
	}
	if req.IncludeInAssets != nil {
		a.IncludeInAssets = *req.IncludeInAssets
	}
	if req.LiquidityClass != nil {
		if !validLiquidity[*req.LiquidityClass] {
			return nil, newErr(ErrInvalidType)
		}
		a.LiquidityClass = *req.LiquidityClass
	}
	if req.AssetClass != nil {
		a.AssetClass = normalizeAssetClass(*req.AssetClass)
	}
	if req.IAAccountID != nil {
		a.IAAccountID = req.IAAccountID
	}
	if req.SubjectID != nil {
		if *req.SubjectID <= 0 {
			a.SubjectID = nil
		} else {
			a.SubjectID = req.SubjectID
		}
		if err := s.validateAccountSubject(ctx, a.SubjectID); err != nil {
			return nil, err
		}
	}
	if req.Ownership != nil {
		if !validOwnerships[*req.Ownership] {
			return nil, newErrDetail(ErrInvalidType, "ownership 非法")
		}
		a.Ownership = *req.Ownership
	}
	if req.IncludeInStats != nil {
		a.IncludeInStats = *req.IncludeInStats
	}
	if req.ShareScope != nil {
		if !validShareScopes[*req.ShareScope] {
			return nil, newErrDetail(ErrInvalidType, "share_scope 非法")
		}
		a.ShareScope = *req.ShareScope
	}
	if req.LinkedAccountID != nil {
		if *req.LinkedAccountID <= 0 {
			a.LinkedAccountID = nil
		} else {
			a.LinkedAccountID = req.LinkedAccountID
		}
	}
	if req.BillCurrency != nil {
		a.BillCurrency = strings.ToUpper(strings.TrimSpace(*req.BillCurrency))
	}
	if err := s.validateLinkedAccount(ctx, id, a.LinkedAccountID); err != nil {
		return nil, err
	}
	if a.BillCurrency == "" {
		a.BillCurrency = a.Currency
	}
	if a.AccountType == AccountExpense || a.AccountType == AccountRevenue {
		a.IncludeInAssets = false
		a.IncludeInStats = false
		a.LiquidityClass = LiquidityFixed
	}
	if req.Status != nil {
		a.Status = *req.Status
	}
	if req.Note != nil {
		a.Note = *req.Note
	}
	a.UpdatedBy = actor
	if err := s.repo.UpdateAccount(ctx, a); err != nil {
		return nil, err
	}
	return s.GetAccount(ctx, id)
}

func (s *Service) DeleteAccount(ctx context.Context, id int64) error {
	account, err := s.GetAccount(ctx, id)
	if err != nil {
		return err
	}
	if account.AccountType == AccountExpense || account.AccountType == AccountRevenue || account.Name == "期初余额科目" {
		return newErrDetail(ErrSystemAccount, account.Name)
	}
	postings, err := s.repo.CountPostingsByAccount(ctx, id)
	if err != nil {
		return err
	}
	if postings > 0 {
		return newErrDetail(ErrAccountHasPostings, account.Name)
	}
	linked, err := s.repo.CountLinkedAccounts(ctx, id)
	if err != nil {
		return err
	}
	if linked > 0 {
		return newErrDetail(ErrAccountLinked, account.Name)
	}
	if err := s.repo.DeleteAccount(ctx, id); err != nil {
		if isNotFound(err) {
			return newErr(ErrAccountNotFound)
		}
		return err
	}
	return nil
}

// ---------- 条目 ----------

func (s *Service) ListItems(ctx context.Context, req *ListItemsReq) ([]Item, error) {
	return s.repo.ListItems(ctx, req)
}

func (s *Service) GetItem(ctx context.Context, id int64) (*Item, error) {
	it, err := s.repo.GetItem(ctx, id)
	if isNotFound(err) {
		return nil, newErr(ErrItemNotFound)
	}
	return it, err
}

func (s *Service) CreateItem(ctx context.Context, req *CreateItemReq, actor string) (*Item, error) {
	if strings.TrimSpace(req.Name) == "" {
		return nil, newErrDetail(ErrParam, "条目名称不能为空")
	}
	itemType := req.ItemType
	if itemType == "" {
		itemType = ItemStoredValue
	}
	if !validItemTypes[itemType] {
		return nil, newErr(ErrInvalidType)
	}
	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	if currency == "" {
		currency = "CNY"
	}
	var foodCard *FoodCardSnapshot
	if req.FoodCardID != nil && *req.FoodCardID > 0 {
		card, err := s.repo.GetFoodCardSnapshot(ctx, *req.FoodCardID)
		if err != nil {
			return nil, newErrDetail(ErrParam, "关联的美食储值卡不存在")
		}
		foodCard = card
		itemType = ItemStoredValue
		currency = card.Currency
	}
	if err := s.validateFunding(ctx, req.FundingType, req.FundingID); err != nil {
		return nil, err
	}
	amount, balance := 0.0, 0.0
	if req.Amount != nil {
		amount = *req.Amount
	}
	if req.Balance != nil {
		balance = *req.Balance
	}
	if amount < 0 || balance < 0 {
		return nil, newErr(ErrInvalidAmount)
	}
	cycle := strings.TrimSpace(req.Cycle)
	if itemType == ItemRenewal && cycle == "" {
		cycle = "monthly"
	}
	if cycle != "" && !validCycles[cycle] {
		return nil, newErr(ErrInvalidType)
	}
	liquidity := req.LiquidityClass
	if liquidity == "" {
		liquidity = LiquidityLiquid
	}
	if !validLiquidity[liquidity] {
		return nil, newErr(ErrInvalidType)
	}
	nextRenew, err := parseOptionalDate(req.NextRenewAt)
	if err != nil {
		return nil, newErr(ErrInvalidDate)
	}
	expire, err := parseOptionalDate(req.ExpireAt)
	if err != nil {
		return nil, newErr(ErrInvalidDate)
	}
	include := true
	if req.IncludeInAssets != nil {
		include = *req.IncludeInAssets
	}
	if itemType == ItemRenewal {
		include = false
	}
	auto := false
	if req.AutoRenew != nil {
		auto = *req.AutoRenew
	}
	source := req.SourceType
	if source == "" {
		source = "manual"
	}
	itemName := req.Name
	vendor := req.Vendor
	if foodCard != nil {
		itemName = foodCard.CardName
		vendor = foodCard.MerchantName
		amount = foodCard.Principal
		balance = foodCard.Balance
		cycle = ""
	}
	return s.repo.CreateItem(ctx, &Item{
		CategoryID: req.CategoryID, Name: itemName, ItemType: itemType, Currency: currency, AccountID: req.AccountID,
		FoodCardID: req.FoodCardID, FundingType: req.FundingType, FundingID: req.FundingID,
		Vendor: vendor, Amount: round4(amount), Balance: round4(balance), Cycle: cycle,
		NextRenewAt: nextRenew, ExpireAt: expire, AutoRenew: auto, IncludeInAssets: include,
		LiquidityClass: liquidity, AssetClass: normalizeAssetClass(req.AssetClass), SourceType: source, SourceRef: req.SourceRef, Note: req.Note,
		CreatedBy: actor, UpdatedBy: actor,
	})
}

func (s *Service) UpdateItem(ctx context.Context, id int64, req *UpdateItemReq, actor string) (*Item, error) {
	it, err := s.GetItem(ctx, id)
	if err != nil {
		return nil, err
	}
	if req.CategoryID != nil {
		it.CategoryID = req.CategoryID
	}
	if req.Name != nil {
		if strings.TrimSpace(*req.Name) == "" {
			return nil, newErrDetail(ErrParam, "条目名称不能为空")
		}
		it.Name = *req.Name
	}
	if req.ItemType != nil {
		if !validItemTypes[*req.ItemType] {
			return nil, newErr(ErrInvalidType)
		}
		it.ItemType = *req.ItemType
	}
	if req.Currency != nil {
		currency := strings.ToUpper(strings.TrimSpace(*req.Currency))
		if currency == "" {
			currency = "CNY"
		}
		it.Currency = currency
	}
	if req.FoodCardID != nil {
		if *req.FoodCardID > 0 {
			card, err := s.repo.GetFoodCardSnapshot(ctx, *req.FoodCardID)
			if err != nil {
				return nil, newErrDetail(ErrParam, "关联的美食储值卡不存在")
			}
			it.FoodCardID = req.FoodCardID
			it.ItemType = ItemStoredValue
			it.Name = card.CardName
			it.Vendor = card.MerchantName
			it.Currency = card.Currency
			it.Amount = round4(card.Principal)
			it.Balance = round4(card.Balance)
		} else {
			it.FoodCardID = nil
		}
	}
	fundingType := it.FundingType
	fundingID := it.FundingID
	if req.FundingType != nil {
		fundingType = strings.TrimSpace(*req.FundingType)
	}
	if req.FundingID != nil {
		if *req.FundingID > 0 {
			fundingID = req.FundingID
		} else {
			fundingID = nil
		}
	}
	if err := s.validateFunding(ctx, fundingType, fundingID); err != nil {
		return nil, err
	}
	it.FundingType = fundingType
	it.FundingID = fundingID
	if req.AccountID != nil {
		it.AccountID = req.AccountID
	}
	if req.Vendor != nil {
		it.Vendor = *req.Vendor
	}
	if req.Amount != nil {
		if *req.Amount < 0 {
			return nil, newErr(ErrInvalidAmount)
		}
		it.Amount = round4(*req.Amount)
	}
	if req.Balance != nil {
		if *req.Balance < 0 {
			return nil, newErr(ErrInvalidAmount)
		}
		if it.FoodCardID == nil {
			it.Balance = round4(*req.Balance)
		}
	}
	if req.Cycle != nil {
		cycle := strings.TrimSpace(*req.Cycle)
		if cycle != "" && !validCycles[cycle] {
			return nil, newErr(ErrInvalidType)
		}
		it.Cycle = cycle
	}
	if it.ItemType == ItemRenewal && it.Cycle == "" {
		it.Cycle = "monthly"
	}
	if req.NextRenewAt != nil {
		d, err := parseOptionalDate(req.NextRenewAt)
		if err != nil {
			return nil, newErr(ErrInvalidDate)
		}
		it.NextRenewAt = d
	}
	if req.ExpireAt != nil {
		d, err := parseOptionalDate(req.ExpireAt)
		if err != nil {
			return nil, newErr(ErrInvalidDate)
		}
		it.ExpireAt = d
	}
	if req.AutoRenew != nil {
		it.AutoRenew = *req.AutoRenew
	}
	if req.IncludeInAssets != nil {
		it.IncludeInAssets = *req.IncludeInAssets
	}
	if it.ItemType == ItemRenewal {
		it.IncludeInAssets = false
	}
	if req.LiquidityClass != nil {
		if !validLiquidity[*req.LiquidityClass] {
			return nil, newErr(ErrInvalidType)
		}
		it.LiquidityClass = *req.LiquidityClass
	}
	if req.AssetClass != nil {
		it.AssetClass = normalizeAssetClass(*req.AssetClass)
	}
	if req.SourceType != nil {
		it.SourceType = *req.SourceType
	}
	if req.SourceRef != nil {
		it.SourceRef = *req.SourceRef
	}
	if req.Note != nil {
		it.Note = *req.Note
	}
	it.UpdatedBy = actor
	if err := s.repo.UpdateItem(ctx, it); err != nil {
		return nil, err
	}
	return s.GetItem(ctx, id)
}

func (s *Service) DeleteItem(ctx context.Context, id int64) error {
	if err := s.repo.DeleteItem(ctx, id); err != nil {
		if isNotFound(err) {
			return newErr(ErrItemNotFound)
		}
		return err
	}
	return nil
}

func (s *Service) validateFunding(ctx context.Context, fundingType string, fundingID *int64) error {
	fundingType = strings.TrimSpace(fundingType)
	if fundingType == "" {
		return nil
	}
	if fundingID == nil || *fundingID <= 0 {
		return newErrDetail(ErrParam, "开销来源 ID 不能为空")
	}
	switch fundingType {
	case "account":
		if _, err := s.GetAccount(ctx, *fundingID); err != nil {
			return newErrDetail(ErrParam, "开销来源账户不存在")
		}
	case "asset_item":
		it, err := s.GetItem(ctx, *fundingID)
		if err != nil {
			return newErrDetail(ErrParam, "开销来源储值条目不存在")
		}
		if it.ItemType != ItemStoredValue {
			return newErrDetail(ErrParam, "开销来源必须是储值条目")
		}
	case "food_card":
		if _, err := s.repo.GetFoodCardSnapshot(ctx, *fundingID); err != nil {
			return newErrDetail(ErrParam, "开销来源美食储值卡不存在")
		}
	default:
		return newErrDetail(ErrParam, "funding_type 应为 account/asset_item/food_card")
	}
	return nil
}

// AddItemStoredValueTxn 对资产储值条目充值/消费；关联美食卡时走美食储值流水。
func (s *Service) AddItemStoredValueTxn(ctx context.Context, id int64, req *AssetStoredValueTxnReq, actor string) (*Item, error) {
	it, err := s.GetItem(ctx, id)
	if err != nil {
		return nil, err
	}
	if it.ItemType != ItemStoredValue {
		return nil, newErrDetail(ErrParam, "只有储值类型条目支持充值/消费")
	}
	if it.FoodCardID != nil {
		if s.foodBridge == nil {
			return nil, newErrDetail(ErrParam, "美食储值服务未就绪")
		}
		if err := s.foodBridge.AddStoredValueTxnByID(ctx, *it.FoodCardID, req.TxnType, req.Amount, req.Note); err != nil {
			return nil, err
		}
		return s.GetItem(ctx, id)
	}
	newBalance, err := applyAssetStoredValueTxn(it.Balance, req.TxnType, req.Amount)
	if err != nil {
		return nil, err
	}
	it.Balance = round4(newBalance)
	it.UpdatedBy = actor
	if err := s.repo.UpdateItem(ctx, it); err != nil {
		return nil, err
	}
	return s.repo.GetItem(ctx, id)
}

func applyAssetStoredValueTxn(balance float64, txnType string, amount float64) (float64, error) {
	balance = round4(balance)
	amount = round4(amount)
	switch strings.ToLower(strings.TrimSpace(txnType)) {
	case "recharge", "refund", "bonus":
		if amount <= 0 {
			return 0, newErrDetail(ErrParam, "金额必须大于 0")
		}
		balance += amount
	case "consume", "withdraw":
		if amount <= 0 {
			return 0, newErrDetail(ErrParam, "金额必须大于 0")
		}
		if balance < amount {
			return 0, newErrDetail(ErrParam, "余额不足")
		}
		balance -= amount
	case "adjust":
		if amount == 0 {
			return 0, newErrDetail(ErrParam, "调整金额不能为 0")
		}
		balance += amount
	default:
		return 0, newErrDetail(ErrParam, "txn_type 应为 recharge/bonus/consume/refund/withdraw/adjust")
	}
	if balance < 0 {
		return 0, newErrDetail(ErrParam, "余额不能为负数")
	}
	return round4(balance), nil
}

// ---------- 估值 ----------

func (s *Service) ListValuations(ctx context.Context, req *ListValuationsReq) ([]Valuation, error) {
	return s.repo.ListValuations(ctx, req)
}

func (s *Service) CreateValuation(ctx context.Context, req *CreateValuationReq) (*Valuation, error) {
	if req.AccountID == nil && req.ItemID == nil {
		return nil, newErrDetail(ErrParam, "account_id 或 item_id 至少填一个")
	}
	if req.AccountID != nil {
		if _, err := s.GetAccount(ctx, *req.AccountID); err != nil {
			return nil, err
		}
	}
	if req.ItemID != nil {
		if _, err := s.GetItem(ctx, *req.ItemID); err != nil {
			return nil, err
		}
	}
	if req.Value < 0 {
		return nil, newErr(ErrInvalidAmount)
	}
	date, err := parseDate(req.ValuationDate)
	if err != nil {
		return nil, newErr(ErrInvalidDate)
	}
	currency := strings.ToUpper(req.Currency)
	if currency == "" {
		currency = "CNY"
	}
	source := req.Source
	if source == "" {
		source = "manual"
	}
	return s.repo.CreateValuation(ctx, &Valuation{
		AccountID: req.AccountID, ItemID: req.ItemID, Value: round4(req.Value), Currency: currency,
		ValuationDate: date, Source: source, Note: req.Note,
	})
}

// ---------- 流水 ----------

func (s *Service) ListLedger(ctx context.Context, req *ListLedgerReq) ([]Ledger, bool, int, error) {
	return s.ListLedgerScoped(ctx, req, AccessScope{All: true})
}

// ListLedgerScoped 按账户主体可读范围过滤流水。
func (s *Service) ListLedgerScoped(ctx context.Context, req *ListLedgerReq, scope AccessScope) ([]Ledger, bool, int, error) {
	if scope.All {
		return s.repo.ListLedger(ctx, req)
	}
	ids, err := s.readableAccountIDs(ctx, scope)
	if err != nil {
		return nil, false, 0, err
	}
	return s.repo.ListLedgerScoped(ctx, req, ids, true)
}

func (s *Service) ExportLedger(ctx context.Context, req *ListLedgerReq) ([]Ledger, error) {
	return s.ExportLedgerScoped(ctx, req, AccessScope{All: true})
}

// ExportLedgerScoped 按账户主体可读范围过滤导出流水。
func (s *Service) ExportLedgerScoped(ctx context.Context, req *ListLedgerReq, scope AccessScope) ([]Ledger, error) {
	if scope.All {
		return s.repo.ExportLedger(ctx, req)
	}
	ids, err := s.readableAccountIDs(ctx, scope)
	if err != nil {
		return nil, err
	}
	return s.repo.ExportLedgerScoped(ctx, req, ids, true)
}

func (s *Service) GetLedger(ctx context.Context, id int64) (*Ledger, error) {
	return s.GetLedgerScoped(ctx, id, AccessScope{All: true})
}

// GetLedgerScoped 查询单条流水并按账户主体校验读权限。
func (s *Service) GetLedgerScoped(ctx context.Context, id int64, scope AccessScope) (*Ledger, error) {
	l, err := s.repo.GetLedger(ctx, id)
	if isNotFound(err) {
		return nil, newErr(ErrLedgerNotFound)
	}
	if err != nil {
		return nil, err
	}
	if err := s.ensureLedgerAccess(ctx, l, scope, false); err != nil {
		return nil, err
	}
	return l, nil
}

func (s *Service) CreateLedger(ctx context.Context, req *CreateLedgerReq) (*Ledger, error) {
	return s.CreateLedgerScoped(ctx, req, AccessScope{All: true})
}

// CreateLedgerScoped 创建流水并对关联账户校验写权限。
func (s *Service) CreateLedgerScoped(ctx context.Context, req *CreateLedgerReq, scope AccessScope) (*Ledger, error) {
	entryType := req.EntryType
	if entryType == "" {
		entryType = EntryExpense
	}
	if !validEntryTypes[entryType] {
		return nil, newErr(ErrInvalidType)
	}
	if req.Amount < 0 {
		return nil, newErr(ErrInvalidAmount)
	}
	occurred := time.Now()
	if req.OccurredAt != nil && strings.TrimSpace(*req.OccurredAt) != "" {
		t, err := parseDateTime(*req.OccurredAt)
		if err != nil {
			return nil, newErr(ErrInvalidDate)
		}
		occurred = t
	}
	currency := strings.ToUpper(req.Currency)
	if currency == "" {
		currency = "CNY"
	}
	source := req.Source
	if source == "" {
		source = "manual"
	}
	if req.AccountID != nil {
		if _, err := s.repo.GetAccount(ctx, *req.AccountID); err != nil {
			if isNotFound(err) {
				return nil, newErr(ErrAccountNotFound)
			}
			return nil, err
		}
		if err := s.ensureAccountAccess(ctx, *req.AccountID, scope, true); err != nil {
			return nil, err
		}
	}
	created, err := s.repo.CreateLedger(ctx, &Ledger{
		AccountID: req.AccountID, ItemID: req.ItemID, EntryType: entryType, CategoryID: req.CategoryID,
		Amount: round4(req.Amount), Currency: currency, OccurredAt: occurred, Source: source,
		ExternalID: req.ExternalID, Note: req.Note,
	})
	if err != nil {
		return nil, err
	}
	// 幂等命中已有流水时也需确认该流水不在他人主体账户下。
	if err := s.ensureLedgerAccess(ctx, created, scope, true); err != nil {
		return nil, err
	}
	return created, nil
}

func (s *Service) UpdateLedger(ctx context.Context, id int64, req *UpdateLedgerReq) (*Ledger, error) {
	return s.UpdateLedgerScoped(ctx, id, req, AccessScope{All: true})
}

// UpdateLedgerScoped 修改流水，校验原账户与新账户写权限。
func (s *Service) UpdateLedgerScoped(ctx context.Context, id int64, req *UpdateLedgerReq, scope AccessScope) (*Ledger, error) {
	l, err := s.GetLedger(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := s.ensureLedgerAccess(ctx, l, scope, true); err != nil {
		return nil, err
	}
	if req.AccountID != nil {
		l.AccountID = req.AccountID
	}
	if req.ItemID != nil {
		l.ItemID = req.ItemID
	}
	if req.EntryType != nil {
		if !validEntryTypes[*req.EntryType] {
			return nil, newErr(ErrInvalidType)
		}
		l.EntryType = *req.EntryType
	}
	if req.CategoryID != nil {
		l.CategoryID = req.CategoryID
	}
	if req.Amount != nil {
		if *req.Amount < 0 {
			return nil, newErr(ErrInvalidAmount)
		}
		l.Amount = round4(*req.Amount)
	}
	if req.Currency != nil {
		l.Currency = strings.ToUpper(*req.Currency)
	}
	if req.OccurredAt != nil {
		t, err := parseDateTime(*req.OccurredAt)
		if err != nil {
			return nil, newErr(ErrInvalidDate)
		}
		l.OccurredAt = t
	}
	if req.Source != nil {
		l.Source = *req.Source
	}
	if req.ExternalID != nil {
		l.ExternalID = *req.ExternalID
	}
	if req.Note != nil {
		l.Note = *req.Note
	}
	if l.AccountID != nil {
		if _, err := s.repo.GetAccount(ctx, *l.AccountID); err != nil {
			if isNotFound(err) {
				return nil, newErr(ErrAccountNotFound)
			}
			return nil, err
		}
		if err := s.ensureAccountAccess(ctx, *l.AccountID, scope, true); err != nil {
			return nil, err
		}
	}
	if err := s.repo.UpdateLedger(ctx, l); err != nil {
		return nil, err
	}
	return s.GetLedger(ctx, id)
}

func (s *Service) DeleteLedger(ctx context.Context, id int64) error {
	return s.DeleteLedgerScoped(ctx, id, AccessScope{All: true})
}

// DeleteLedgerScoped 删除流水并对关联账户校验写权限。
func (s *Service) DeleteLedgerScoped(ctx context.Context, id int64, scope AccessScope) error {
	l, err := s.GetLedger(ctx, id)
	if err != nil {
		return err
	}
	if err := s.ensureLedgerAccess(ctx, l, scope, true); err != nil {
		return err
	}
	if err := s.repo.DeleteLedger(ctx, id); err != nil {
		if isNotFound(err) {
			return newErr(ErrLedgerNotFound)
		}
		return err
	}
	return nil
}

// CreateLedgerBatch 批量导入旧版流水；每行独立校验，按 source+external_id 幂等去重。
func (s *Service) CreateLedgerBatch(ctx context.Context, req *BatchCreateLedgerReq) (*BatchCreateLedgerResult, error) {
	return s.CreateLedgerBatchScoped(ctx, req, AccessScope{All: true})
}

// CreateLedgerBatchScoped 批量导入流水，逐行按账户主体校验写权限。
func (s *Service) CreateLedgerBatchScoped(ctx context.Context, req *BatchCreateLedgerReq, scope AccessScope) (*BatchCreateLedgerResult, error) {
	if req == nil || len(req.Entries) == 0 {
		return nil, newErrDetail(ErrParam, "entries 不能为空")
	}
	if len(req.Entries) > 10000 {
		return nil, newErrDetail(ErrParam, "单次批量导入不能超过 10000 条")
	}
	res := &BatchCreateLedgerResult{
		Total: len(req.Entries), Items: make([]BatchLedgerItem, 0, len(req.Entries)), Errors: []string{},
	}
	for i := range req.Entries {
		entry := req.Entries[i]
		if entry.Source == "" && req.Source != "" {
			entry.Source = req.Source
		}
		if entry.Source == "" {
			entry.Source = "manual"
		}
		out := BatchLedgerItem{Index: i}
		if strings.TrimSpace(entry.ExternalID) != "" {
			if existing, err := s.repo.GetLedgerBySourceExternal(ctx, entry.Source, entry.ExternalID); err == nil {
				if aerr := s.ensureLedgerAccess(ctx, existing, scope, true); aerr != nil {
					out.Status = "failed"
					out.Error = aerr.Error()
					res.Failed++
					res.Errors = append(res.Errors, fmt.Sprintf("第 %d 行: %s", i+1, out.Error))
					res.Items = append(res.Items, out)
					continue
				}
				out.Status = "duplicate"
				out.ID = existing.ID
				res.Duplicates++
				res.Items = append(res.Items, out)
				continue
			} else if !isNotFound(err) {
				out.Status = "failed"
				out.Error = err.Error()
				res.Failed++
				res.Errors = append(res.Errors, fmt.Sprintf("第 %d 行: %s", i+1, out.Error))
				res.Items = append(res.Items, out)
				continue
			}
		}
		ledger, err := s.CreateLedgerScoped(ctx, &entry, scope)
		if err != nil {
			out.Status = "failed"
			out.Error = err.Error()
			res.Failed++
			res.Errors = append(res.Errors, fmt.Sprintf("第 %d 行: %s", i+1, out.Error))
			res.Items = append(res.Items, out)
			continue
		}
		out.Status = "created"
		out.ID = ledger.ID
		res.Created++
		res.Items = append(res.Items, out)
	}
	return res, nil
}

// ---------- 总览 ----------

func (s *Service) Overview(ctx context.Context) (*Overview, error) {
	accounts, err := s.repo.ListAccounts(ctx, &ListAccountsReq{})
	if err != nil {
		return nil, err
	}
	items, err := s.repo.ListItems(ctx, &ListItemsReq{})
	if err != nil {
		return nil, err
	}
	fx, err := s.repo.LatestFxRates(ctx)
	if err != nil {
		return nil, err
	}
	return buildOverview(accounts, items, fx), nil
}

func buildOverview(accounts []Account, items []Item, fx map[string]float64) *Overview {
	result := &Overview{}
	liquidity := map[string]float64{}
	accountTypes := map[string]float64{}
	currencies := map[string]float64{}
	missing := map[string]bool{}
	for _, a := range accounts {
		if !a.IncludeInAssets {
			continue
		}
		// 费用/收入科目是复式记账对手方，不属于资产。
		if a.AccountType == AccountExpense || a.AccountType == AccountRevenue {
			continue
		}
		cny, ok := toCNY(a.Balance, a.Currency, fx)
		if !ok {
			missing[a.Currency] = true
		}
		isLiability := a.AccountType == AccountCreditCard || a.LiquidityClass == LiquidityLiability
		if isLiability {
			result.TotalLiabilities += cny
		} else {
			result.TotalAssets += cny
		}
		liquidity[a.LiquidityClass] += cny
		accountTypes[a.AccountType] += cny
		currencies[a.Currency] += a.Balance
	}
	for _, it := range items {
		if !it.IncludeInAssets || it.AccountID != nil {
			continue
		}
		// 续费是消费，不属于资产。
		if it.ItemType == ItemRenewal {
			continue
		}
		amount := it.Balance
		if amount == 0 {
			amount = it.Amount
		}
		currency := it.Currency
		if currency == "" {
			currency = "CNY"
		}
		cny, ok := toCNY(amount, currency, fx)
		if !ok {
			missing[currency] = true
		}
		result.TotalAssets += cny
		liquidity[it.LiquidityClass] += cny
		accountTypes[it.ItemType] += cny
		currencies[currency] += amount
	}
	result.NetWorth = round4(result.TotalAssets - result.TotalLiabilities)
	for class, amount := range liquidity {
		result.ByLiquidity = append(result.ByLiquidity, LiquidityStat{Class: class, Amount: round4(amount)})
	}
	for key, amount := range accountTypes {
		result.ByAccountType = append(result.ByAccountType, CategoryStat{Key: key, Name: accountTypeName(key), Amount: round4(amount)})
	}
	for currency, amount := range currencies {
		rate := fx[currency]
		if currency == "CNY" {
			rate = 1
		}
		result.ByCurrency = append(result.ByCurrency, CurrencyStat{Currency: currency, Amount: round4(amount), InCNY: round4(amount * rate)})
	}
	for currency := range missing {
		result.MissingFx = append(result.MissingFx, currency)
	}
	sort.Slice(result.ByLiquidity, func(i, j int) bool { return result.ByLiquidity[i].Class < result.ByLiquidity[j].Class })
	sort.Slice(result.ByAccountType, func(i, j int) bool { return result.ByAccountType[i].Key < result.ByAccountType[j].Key })
	sort.Slice(result.ByCurrency, func(i, j int) bool { return result.ByCurrency[i].Currency < result.ByCurrency[j].Currency })
	return result
}

// MonthlyBill 月度账单。
func (s *Service) MonthlyBill(ctx context.Context, year, month int) (*BillSummary, error) {
	if year <= 0 || month < 1 || month > 12 {
		now := time.Now()
		year, month = now.Year(), int(now.Month())
	}
	from := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.Local)
	to := from.AddDate(0, 1, 0)
	return s.billSummary(ctx, from, to, from.Format("2006-01"))
}

// YearlyBill 年度账单。
func (s *Service) YearlyBill(ctx context.Context, year int) (*BillSummary, error) {
	if year <= 0 {
		year = time.Now().Year()
	}
	from := time.Date(year, 1, 1, 0, 0, 0, 0, time.Local)
	to := from.AddDate(1, 0, 0)
	return s.billSummary(ctx, from, to, from.Format("2006"))
}

func (s *Service) billSummary(ctx context.Context, from, to time.Time, period string) (*BillSummary, error) {
	// 复式凭证与旧版 ledger 互不重复写入，账单同时汇总两者，兼容迁移期数据。
	result := &BillSummary{Period: period}
	byCategory := map[string]*BillCategory{}
	bySource := map[string]*BillCategory{}
	add := func(entryType string, categoryID int64, categoryName, source string, amount float64) {
		switch entryType {
		case EntryIncome:
			result.Income += amount
		case EntryExpense:
			result.Expense += amount
		default:
			return
		}
		catKey := entryType + "|" + categoryName
		if _, ok := byCategory[catKey]; !ok {
			byCategory[catKey] = &BillCategory{CategoryID: categoryID, Name: categoryName, EntryType: entryType}
		}
		byCategory[catKey].Amount += amount
		srcKey := entryType + "|" + source
		if _, ok := bySource[srcKey]; !ok {
			bySource[srcKey] = &BillCategory{Name: source, EntryType: entryType}
		}
		bySource[srcKey].Amount += amount
	}

	journalRows, err := s.repo.JournalBillRows(ctx, from, to)
	if err != nil {
		return nil, err
	}
	for _, row := range journalRows {
		amountRat, err := parseMoney(row.Amount)
		if err != nil {
			continue
		}
		amount, _ := amountRat.Float64()
		add(row.EntryType, row.CategoryID, row.CategoryName, row.Source, amount)
	}
	rows, err := s.repo.BillRows(ctx, from, to)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		add(row.EntryType, row.CategoryID, row.CategoryName, row.Source, row.Amount)
	}

	result.Income = round4(result.Income)
	result.Expense = round4(result.Expense)
	result.Balance = round4(result.Income - result.Expense)
	for _, item := range byCategory {
		item.Amount = round4(item.Amount)
		result.ByCategory = append(result.ByCategory, *item)
	}
	for _, item := range bySource {
		item.Amount = round4(item.Amount)
		result.BySource = append(result.BySource, *item)
	}
	sort.Slice(result.ByCategory, func(i, j int) bool { return result.ByCategory[i].Amount > result.ByCategory[j].Amount })
	sort.Slice(result.BySource, func(i, j int) bool { return result.BySource[i].Amount > result.BySource[j].Amount })
	if cats, err := s.repo.ListCategories(ctx, &ListCategoriesReq{IncludeDeleted: true}); err == nil {
		result.CategoryRollup = rollupBillCategories(cats, result.ByCategory)
	}
	return result, nil
}

// rollupBillCategories 把直接分类金额向上汇总到父分类。
func rollupBillCategories(categories []Category, direct []BillCategory) []BillCategory {
	byID := make(map[int64]Category, len(categories))
	for _, c := range categories {
		byID[c.ID] = c
	}
	rollup := map[string]*BillCategory{}
	for _, item := range direct {
		if item.CategoryID == 0 {
			continue
		}
		cat, ok := byID[item.CategoryID]
		if !ok {
			continue
		}
		seen := map[int64]bool{}
		for {
			if seen[cat.ID] {
				break
			}
			seen[cat.ID] = true
			key := item.EntryType + "|" + cat.Name
			if _, ok := rollup[key]; !ok {
				rollup[key] = &BillCategory{CategoryID: cat.ID, Name: cat.Name, EntryType: item.EntryType}
			}
			rollup[key].Amount += item.Amount
			if cat.ParentID == nil {
				break
			}
			parent, ok := byID[*cat.ParentID]
			if !ok {
				break
			}
			cat = parent
		}
	}
	result := make([]BillCategory, 0, len(rollup))
	for _, v := range rollup {
		v.Amount = round4(v.Amount)
		result = append(result, *v)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Amount > result[j].Amount })
	return result
}

// ---------- 汇率 ----------

func (s *Service) ListFxRates(ctx context.Context) (map[string]float64, error) {
	return s.repo.LatestFxRates(ctx)
}

func (s *Service) UpsertFxRate(ctx context.Context, req *UpsertFxRateReq) error {
	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	if currency == "" {
		return newErrDetail(ErrParam, "currency 不能为空")
	}
	if req.RateToCNY <= 0 {
		return newErrDetail(ErrInvalidAmount, "汇率必须大于 0")
	}
	if req.RateDate != "" {
		if _, err := parseDate(req.RateDate); err != nil {
			return newErr(ErrInvalidDate)
		}
	}
	req.Currency = currency
	note := strings.TrimSpace(req.Note)
	if note == "" {
		note = "manual"
	} else if !strings.HasPrefix(strings.ToLower(note), "manual") {
		note = "manual: " + note
	}
	req.Note = note
	return s.repo.UpsertFxRate(ctx, req)
}

func (s *Service) Ping(ctx context.Context) error { return s.repo.Ping(ctx) }

// ---------- helpers ----------

func parseDate(value string) (time.Time, error) {
	return time.ParseInLocation(dateLayout, strings.TrimSpace(value), time.Local)
}

func parseOptionalDate(value *string) (*time.Time, error) {
	if value == nil || strings.TrimSpace(*value) == "" {
		return nil, nil
	}
	d, err := parseDate(*value)
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func parseDateTime(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05", dateLayout} {
		if t, err := time.ParseInLocation(layout, value, time.Local); err == nil {
			return t, nil
		}
	}
	return time.Time{}, newErr(ErrInvalidDate)
}

func round4(v float64) float64 { return math.Round(v*10000) / 10000 }

func normalizeAssetClass(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func toCNY(amount float64, currency string, fx map[string]float64) (float64, bool) {
	if currency == "" || currency == "CNY" {
		return amount, true
	}
	rate, ok := fx[currency]
	if !ok {
		return 0, false
	}
	return amount * rate, true
}

func accountTypeName(key string) string {
	switch key {
	case AccountBankCard:
		return "银行卡"
	case AccountCreditCard:
		return "信用卡"
	case AccountCash:
		return "现金"
	case AccountInvestment:
		return "投资账户"
	case AccountStoredValue:
		return "储值/储值账户"
	case AccountExpense:
		return "费用科目"
	case AccountRevenue:
		return "收入科目"
	case ItemRenewal:
		return "续费"
	case ItemFixed:
		return "固定资产"
	default:
		return key
	}
}
