package asset

import (
	"encoding/json"
	"time"
)

// 账户类型
const (
	AccountBankCard    = "bank_card"
	AccountCreditCard  = "credit_card"
	AccountCash        = "cash"
	AccountInvestment  = "investment"
	AccountStoredValue = "stored_value"
	AccountOther       = "other"
	AccountExpense     = "expense"
	AccountRevenue     = "revenue"
)

// 流动性分类
const (
	LiquidityLiquid    = "liquid"
	LiquidityShortTerm = "short_term"
	LiquidityLongTerm  = "long_term"
	LiquidityFixed     = "fixed"
	LiquidityLiability = "liability"
)

// 条目类型
const (
	ItemStoredValue = "stored_value"
	ItemRenewal     = "renewal"
	ItemFixed       = "fixed"
)

// 分类类型
const (
	CategoryStoredValue = "stored_value"
	CategoryRenewal     = "renewal"
	CategoryIncome      = "income"
	CategoryExpense     = "expense"
)

// 流水类型
const (
	EntryIncome   = "income"
	EntryExpense  = "expense"
	EntryTransfer = "transfer"
	EntryRevalue  = "revalue"
	EntryFee      = "fee"
	EntryInterest = "interest"
)

var validAccountTypes = map[string]bool{
	AccountBankCard: true, AccountCreditCard: true, AccountCash: true,
	AccountInvestment: true, AccountStoredValue: true, AccountOther: true,
	AccountExpense: true, AccountRevenue: true,
}
var validLiquidity = map[string]bool{
	LiquidityLiquid: true, LiquidityShortTerm: true, LiquidityLongTerm: true,
	LiquidityFixed: true, LiquidityLiability: true,
}
var validItemTypes = map[string]bool{ItemStoredValue: true, ItemRenewal: true, ItemFixed: true}
var validCategoryKinds = map[string]bool{
	CategoryStoredValue: true, CategoryRenewal: true, CategoryIncome: true, CategoryExpense: true,
}
var validEntryTypes = map[string]bool{
	EntryIncome: true, EntryExpense: true, EntryTransfer: true, EntryRevalue: true, EntryFee: true, EntryInterest: true,
}
var validCycles = map[string]bool{"monthly": true, "quarterly": true, "yearly": true, "once": true}

// Category 资产分类。
type Category struct {
	ID             int64      `json:"id"`
	ParentID       *int64     `json:"parent_id,omitempty"`
	Kind           string     `json:"kind"`
	Name           string     `json:"name"`
	SortOrder      int        `json:"sort_order"`
	Color          string     `json:"color"`
	IncludeInStats bool       `json:"include_in_stats"`
	Deleted        bool       `json:"deleted"`
	DeletedAt      *time.Time `json:"deleted_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

// Account 资产账户。
type Account struct {
	ID               int64      `json:"id"`
	Name             string     `json:"name"`
	AccountType      string     `json:"account_type"`
	Institution      string     `json:"institution"`
	Currency         string     `json:"currency"`
	Last4            string     `json:"last4"`
	Balance          float64    `json:"balance"`
	AvailableBalance *float64   `json:"available_balance,omitempty"`
	CreditLimit      *float64   `json:"credit_limit,omitempty"`
	BillDay          *int       `json:"bill_day,omitempty"`
	RepayDay         *int       `json:"repay_day,omitempty"`
	IncludeInAssets  bool       `json:"include_in_assets"`
	LiquidityClass   string     `json:"liquidity_class"`
	AssetClass       string     `json:"asset_class"`
	IAAccountID      *string    `json:"ia_account_id,omitempty"`
	SubjectID        *int64     `json:"subject_id,omitempty"`
	Ownership        string     `json:"ownership"`
	IncludeInStats   bool       `json:"include_in_stats"`
	ShareScope       string     `json:"share_scope"`
	LinkedAccountID  *int64     `json:"linked_account_id,omitempty"`
	BillCurrency     string     `json:"bill_currency"`
	Status           string     `json:"status"`
	Note             string     `json:"note"`
	Deleted          bool       `json:"deleted"`
	DeletedAt        *time.Time `json:"deleted_at,omitempty"`
	CreatedBy        string     `json:"created_by"`
	UpdatedBy        string     `json:"updated_by"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

// Item 储值/续费/固定资产条目。
type Item struct {
	ID              int64      `json:"id"`
	CategoryID      *int64     `json:"category_id,omitempty"`
	Name            string     `json:"name"`
	ItemType        string     `json:"item_type"`
	Currency        string     `json:"currency"`
	AccountID       *int64     `json:"account_id,omitempty"`
	FoodCardID      *int64     `json:"food_card_id,omitempty"`
	FundingType     string     `json:"funding_type"`
	FundingID       *int64     `json:"funding_id,omitempty"`
	Vendor          string     `json:"vendor"`
	Amount          float64    `json:"amount"`
	Balance         float64    `json:"balance"`
	Cycle           string     `json:"cycle"`
	NextRenewAt     *time.Time `json:"next_renew_at,omitempty"`
	ExpireAt        *time.Time `json:"expire_at,omitempty"`
	AutoRenew       bool       `json:"auto_renew"`
	IncludeInAssets bool       `json:"include_in_assets"`
	LiquidityClass  string     `json:"liquidity_class"`
	AssetClass      string     `json:"asset_class"`
	SourceType      string     `json:"source_type"`
	SourceRef       string     `json:"source_ref"`
	Note            string     `json:"note"`
	Deleted         bool       `json:"deleted"`
	DeletedAt       *time.Time `json:"deleted_at,omitempty"`
	CreatedBy       string     `json:"created_by"`
	UpdatedBy       string     `json:"updated_by"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// Valuation 估值历史。
type Valuation struct {
	ID            int64     `json:"id"`
	AccountID     *int64    `json:"account_id,omitempty"`
	ItemID        *int64    `json:"item_id,omitempty"`
	Value         float64   `json:"value"`
	Currency      string    `json:"currency"`
	ValuationDate time.Time `json:"valuation_date"`
	Source        string    `json:"source"`
	Note          string    `json:"note"`
	CreatedAt     time.Time `json:"created_at"`
}

// Ledger 收支/转账/调整流水。
type Ledger struct {
	ID         int64     `json:"id"`
	AccountID  *int64    `json:"account_id,omitempty"`
	ItemID     *int64    `json:"item_id,omitempty"`
	EntryType  string    `json:"entry_type"`
	CategoryID *int64    `json:"category_id,omitempty"`
	Amount     float64   `json:"amount"`
	Currency   string    `json:"currency"`
	OccurredAt time.Time `json:"occurred_at"`
	Source     string    `json:"source"`
	ExternalID string    `json:"external_id"`
	Note       string    `json:"note"`
	CreatedAt  time.Time `json:"created_at"`
}

// FxRate 汇率：1 单位 currency = RateToCNY CNY。
type FxRate struct {
	ID        int64     `json:"id"`
	Currency  string    `json:"currency"`
	RateToCNY float64   `json:"rate_to_cny"`
	RateDate  time.Time `json:"rate_date"`
	Note      string    `json:"note"`
	CreatedAt time.Time `json:"created_at"`
}

// Overview 资产总览。
type Overview struct {
	TotalAssets      float64         `json:"total_assets"`
	TotalLiabilities float64         `json:"total_liabilities"`
	NetWorth         float64         `json:"net_worth"`
	ByLiquidity      []LiquidityStat `json:"by_liquidity"`
	ByAccountType    []CategoryStat  `json:"by_account_type"`
	ByCurrency       []CurrencyStat  `json:"by_currency"`
	MissingFx        []string        `json:"missing_fx,omitempty"`
}

type LiquidityStat struct {
	Class  string  `json:"class"`
	Amount float64 `json:"amount"`
}

type CategoryStat struct {
	Key    string  `json:"key"`
	Name   string  `json:"name"`
	Amount float64 `json:"amount"`
}

type CurrencyStat struct {
	Currency string  `json:"currency"`
	Amount   float64 `json:"amount"`
	InCNY    float64 `json:"in_cny"`
}

// BillCategory 账单分类统计。
type BillCategory struct {
	CategoryID int64   `json:"category_id,omitempty"`
	Name       string  `json:"name"`
	EntryType  string  `json:"entry_type,omitempty"`
	Amount     float64 `json:"amount"`
}

// BillSummary 月度/年度账单。
type BillSummary struct {
	Period         string         `json:"period"`
	Income         float64        `json:"income"`
	Expense        float64        `json:"expense"`
	Balance        float64        `json:"balance"`
	ByCategory     []BillCategory `json:"by_category"`
	CategoryRollup []BillCategory `json:"category_rollup,omitempty"`
	BySource       []BillCategory `json:"by_source"`
}

// ChartPreference 用户图表偏好。
type ChartPreference struct {
	ID        int64          `json:"id"`
	UserID    int64          `json:"user_id"`
	ChartKey  string         `json:"chart_key"`
	Config    map[string]any `json:"config"`
	UpdatedAt time.Time      `json:"updated_at"`
}

// RetirementPlan 提前退休方案。
type RetirementPlan struct {
	ID             int64     `json:"id"`
	Name           string    `json:"name"`
	CurrentAge     int       `json:"current_age"`
	RetireAge      int       `json:"retire_age"`
	NetWorth       float64   `json:"net_worth"`
	MonthlyExpense float64   `json:"monthly_expense"`
	MonthlySaving  float64   `json:"monthly_saving"`
	ExpectedReturn float64   `json:"expected_return"`
	Inflation      float64   `json:"inflation"`
	Pension        float64   `json:"pension"`
	Scenario       string    `json:"scenario"`
	Note           string    `json:"note"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// RetirementPoint 退休曲线单年数据。
type RetirementPoint struct {
	Age           int     `json:"age"`
	Assets        float64 `json:"assets"`
	AnnualExpense float64 `json:"annual_expense"`
	AnnualPension float64 `json:"annual_pension"`
	NetWithdrawal float64 `json:"net_withdrawal"`
	Sustainable   bool    `json:"sustainable"`
}

// RetirementSimulation 退休模拟结果。
type RetirementSimulation struct {
	PlanID             int64             `json:"plan_id,omitempty"`
	Name               string            `json:"name"`
	CurrentAge         int               `json:"current_age"`
	RetireAge          int               `json:"retire_age"`
	LifeExpectancy     int               `json:"life_expectancy"`
	TargetAmount       float64           `json:"target_amount"`
	AssetsAtRetirement float64           `json:"assets_at_retirement"`
	Gap                float64           `json:"gap"`
	SustainableYears   int               `json:"sustainable_years"`
	Curve              []RetirementPoint `json:"curve"`
	Warnings           []string          `json:"warnings,omitempty"`
}

// AssetSnapshot 每日资产快照。
type AssetSnapshot struct {
	ID               int64           `json:"id"`
	SnapDate         time.Time       `json:"snap_date"`
	TotalAssets      float64         `json:"total_assets"`
	TotalLiabilities float64         `json:"total_liabilities"`
	NetWorth         float64         `json:"net_worth"`
	ByLiquidity      json.RawMessage `json:"by_liquidity,omitempty"`
	ByAccountType    json.RawMessage `json:"by_account_type,omitempty"`
	ByCurrency       json.RawMessage `json:"by_currency,omitempty"`
	CreatedAt        time.Time       `json:"created_at"`
	UpdatedAt        time.Time       `json:"updated_at"`
}

// TrendPoint 图表趋势点（按月）。
type TrendPoint struct {
	Period           string  `json:"period"`
	TotalAssets      float64 `json:"total_assets"`
	TotalLiabilities float64 `json:"total_liabilities"`
	NetWorth         float64 `json:"net_worth"`
	Income           float64 `json:"income"`
	Expense          float64 `json:"expense"`
	Net              float64 `json:"net"`
}

// ChartTrendResp 趋势图数据。
type ChartTrendResp struct {
	Months int          `json:"months"`
	Points []TrendPoint `json:"points"`
}

// PaginatedResp 分页响应。
type PaginatedResp[T any] struct {
	Items   []T  `json:"items"`
	HasMore bool `json:"has_more"`
	Total   int  `json:"total"`
}

// ---------- 请求 ----------

type ListCategoriesReq struct {
	Kind           string `form:"kind"`
	IncludeDeleted bool   `form:"include_deleted"`
}

type CreateCategoryReq struct {
	ParentID       *int64 `json:"parent_id"`
	Kind           string `json:"kind"`
	Name           string `json:"name" binding:"required"`
	SortOrder      int    `json:"sort_order"`
	Color          string `json:"color"`
	IncludeInStats *bool  `json:"include_in_stats"`
}

type UpdateCategoryReq struct {
	ParentID       *int64  `json:"parent_id"`
	Name           *string `json:"name"`
	SortOrder      *int    `json:"sort_order"`
	Color          *string `json:"color"`
	IncludeInStats *bool   `json:"include_in_stats"`
}

type ListAccountsReq struct {
	Keyword        string `form:"keyword"`
	AccountType    string `form:"account_type"`
	Liquidity      string `form:"liquidity"`
	IncludeDeleted bool   `form:"include_deleted"`
}

type CreateAccountReq struct {
	Name             string   `json:"name" binding:"required"`
	AccountType      string   `json:"account_type"`
	Institution      string   `json:"institution"`
	Currency         string   `json:"currency"`
	Last4            string   `json:"last4"`
	Balance          *float64 `json:"balance"`
	AvailableBalance *float64 `json:"available_balance"`
	CreditLimit      *float64 `json:"credit_limit"`
	BillDay          *int     `json:"bill_day"`
	RepayDay         *int     `json:"repay_day"`
	IncludeInAssets  *bool    `json:"include_in_assets"`
	LiquidityClass   string   `json:"liquidity_class"`
	AssetClass       string   `json:"asset_class"`
	IAAccountID      *string  `json:"ia_account_id"`
	SubjectID        *int64   `json:"subject_id"`
	Ownership        string   `json:"ownership"`
	IncludeInStats   *bool    `json:"include_in_stats"`
	ShareScope       string   `json:"share_scope"`
	LinkedAccountID  *int64   `json:"linked_account_id"`
	BillCurrency     string   `json:"bill_currency"`
	Status           string   `json:"status"`
	Note             string   `json:"note"`
}

type UpdateAccountReq struct {
	Name             *string  `json:"name"`
	AccountType      *string  `json:"account_type"`
	Institution      *string  `json:"institution"`
	Currency         *string  `json:"currency"`
	Last4            *string  `json:"last4"`
	Balance          *float64 `json:"balance"`
	AvailableBalance *float64 `json:"available_balance"`
	CreditLimit      *float64 `json:"credit_limit"`
	BillDay          *int     `json:"bill_day"`
	RepayDay         *int     `json:"repay_day"`
	IncludeInAssets  *bool    `json:"include_in_assets"`
	LiquidityClass   *string  `json:"liquidity_class"`
	AssetClass       *string  `json:"asset_class"`
	IAAccountID      *string  `json:"ia_account_id"`
	SubjectID        *int64   `json:"subject_id"`
	Ownership        *string  `json:"ownership"`
	IncludeInStats   *bool    `json:"include_in_stats"`
	ShareScope       *string  `json:"share_scope"`
	LinkedAccountID  *int64   `json:"linked_account_id"`
	BillCurrency     *string  `json:"bill_currency"`
	Status           *string  `json:"status"`
	Note             *string  `json:"note"`
}

type ListItemsReq struct {
	CategoryID     int64  `form:"category_id"`
	ItemType       string `form:"item_type"`
	Keyword        string `form:"keyword"`
	IncludeDeleted bool   `form:"include_deleted"`
}

type CreateItemReq struct {
	CategoryID      *int64   `json:"category_id"`
	Name            string   `json:"name" binding:"required"`
	ItemType        string   `json:"item_type"`
	Currency        string   `json:"currency"`
	AccountID       *int64   `json:"account_id"`
	FoodCardID      *int64   `json:"food_card_id"`
	FundingType     string   `json:"funding_type"`
	FundingID       *int64   `json:"funding_id"`
	Vendor          string   `json:"vendor"`
	Amount          *float64 `json:"amount"`
	Balance         *float64 `json:"balance"`
	Cycle           string   `json:"cycle"`
	NextRenewAt     *string  `json:"next_renew_at"`
	ExpireAt        *string  `json:"expire_at"`
	AutoRenew       *bool    `json:"auto_renew"`
	IncludeInAssets *bool    `json:"include_in_assets"`
	LiquidityClass  string   `json:"liquidity_class"`
	AssetClass      string   `json:"asset_class"`
	SourceType      string   `json:"source_type"`
	SourceRef       string   `json:"source_ref"`
	Note            string   `json:"note"`
}

type UpdateItemReq struct {
	CategoryID      *int64   `json:"category_id"`
	Name            *string  `json:"name"`
	ItemType        *string  `json:"item_type"`
	Currency        *string  `json:"currency"`
	AccountID       *int64   `json:"account_id"`
	FoodCardID      *int64   `json:"food_card_id"`
	FundingType     *string  `json:"funding_type"`
	FundingID       *int64   `json:"funding_id"`
	Vendor          *string  `json:"vendor"`
	Amount          *float64 `json:"amount"`
	Balance         *float64 `json:"balance"`
	Cycle           *string  `json:"cycle"`
	NextRenewAt     *string  `json:"next_renew_at"`
	ExpireAt        *string  `json:"expire_at"`
	AutoRenew       *bool    `json:"auto_renew"`
	IncludeInAssets *bool    `json:"include_in_assets"`
	LiquidityClass  *string  `json:"liquidity_class"`
	AssetClass      *string  `json:"asset_class"`
	SourceType      *string  `json:"source_type"`
	SourceRef       *string  `json:"source_ref"`
	Note            *string  `json:"note"`
}

type ListValuationsReq struct {
	AccountID int64  `form:"account_id"`
	ItemID    int64  `form:"item_id"`
	From      string `form:"from"`
	To        string `form:"to"`
}

// FoodCardSnapshot 美食储值卡快照（用于资产条目关联）。
type FoodCardSnapshot struct {
	ID           int64   `json:"id"`
	CardName     string  `json:"card_name"`
	MerchantName string  `json:"merchant_name"`
	Balance      float64 `json:"balance"`
	Principal    float64 `json:"principal"`
	Bonus        float64 `json:"bonus"`
	Currency     string  `json:"currency"`
}

// AssetStoredValueTxnReq 资产条目储值充值/消费请求。
type AssetStoredValueTxnReq struct {
	TxnType string  `json:"txn_type" binding:"required"`
	Amount  float64 `json:"amount"`
	Note    string  `json:"note"`
}

type CreateValuationReq struct {
	AccountID     *int64  `json:"account_id"`
	ItemID        *int64  `json:"item_id"`
	Value         float64 `json:"value"`
	Currency      string  `json:"currency"`
	ValuationDate string  `json:"valuation_date" binding:"required"`
	Source        string  `json:"source"`
	Note          string  `json:"note"`
}

type ListLedgerReq struct {
	Page       int    `form:"page"`
	PageSize   int    `form:"page_size"`
	From       string `form:"from"`
	To         string `form:"to"`
	CategoryID int64  `form:"category_id"`
	AccountID  int64  `form:"account_id"`
	EntryType  string `form:"entry_type"`
	Source     string `form:"source"`
	Keyword    string `form:"keyword"`
}

func (r *ListLedgerReq) Normalize() {
	if r.Page < 1 {
		r.Page = 1
	}
	if r.PageSize < 1 || r.PageSize > 100 {
		r.PageSize = 20
	}
}
func (r *ListLedgerReq) Offset() int { return (r.Page - 1) * r.PageSize }

type CreateLedgerReq struct {
	AccountID  *int64  `json:"account_id"`
	ItemID     *int64  `json:"item_id"`
	EntryType  string  `json:"entry_type"`
	CategoryID *int64  `json:"category_id"`
	Amount     float64 `json:"amount"`
	Currency   string  `json:"currency"`
	OccurredAt *string `json:"occurred_at"`
	Source     string  `json:"source"`
	ExternalID string  `json:"external_id"`
	Note       string  `json:"note"`
}

type UpdateLedgerReq struct {
	AccountID  *int64   `json:"account_id"`
	ItemID     *int64   `json:"item_id"`
	EntryType  *string  `json:"entry_type"`
	CategoryID *int64   `json:"category_id"`
	Amount     *float64 `json:"amount"`
	Currency   *string  `json:"currency"`
	OccurredAt *string  `json:"occurred_at"`
	Source     *string  `json:"source"`
	ExternalID *string  `json:"external_id"`
	Note       *string  `json:"note"`
}

// BatchCreateLedgerReq 批量导入流水请求。
type BatchCreateLedgerReq struct {
	Source  string            `json:"source,omitempty"` // 默认 source，条目未指定时继承
	Entries []CreateLedgerReq `json:"entries" binding:"required,min=1"`
}

// BatchLedgerItem 批量导入单行结果。
type BatchLedgerItem struct {
	Index  int    `json:"index"`
	Status string `json:"status"` // created / duplicate / failed
	ID     int64  `json:"id,omitempty"`
	Error  string `json:"error,omitempty"`
}

// BatchCreateLedgerResult 批量导入结果。
type BatchCreateLedgerResult struct {
	Total      int               `json:"total"`
	Created    int               `json:"created"`
	Duplicates int               `json:"duplicates"`
	Failed     int               `json:"failed"`
	Items      []BatchLedgerItem `json:"items"`
	Errors     []string          `json:"errors,omitempty"`
}

type OverviewReq struct {
	Currency string `form:"currency"`
}

type BillsReq struct {
	Year  int `form:"year"`
	Month int `form:"month"`
}

type UpsertFxRateReq struct {
	Currency  string  `json:"currency" binding:"required"`
	RateToCNY float64 `json:"rate_to_cny"`
	RateDate  string  `json:"rate_date"`
	Note      string  `json:"note"`
}

type UpsertChartPrefReq struct {
	ChartKey string         `json:"chart_key" binding:"required"`
	Config   map[string]any `json:"config"`
}

type CreateRetirementPlanReq struct {
	Name           string  `json:"name" binding:"required"`
	CurrentAge     int     `json:"current_age"`
	RetireAge      int     `json:"retire_age"`
	NetWorth       float64 `json:"net_worth"`
	MonthlyExpense float64 `json:"monthly_expense"`
	MonthlySaving  float64 `json:"monthly_saving"`
	ExpectedReturn float64 `json:"expected_return"`
	Inflation      float64 `json:"inflation"`
	Pension        float64 `json:"pension"`
	Scenario       string  `json:"scenario"`
	Note           string  `json:"note"`
}

type UpdateRetirementPlanReq struct {
	Name           *string  `json:"name"`
	CurrentAge     *int     `json:"current_age"`
	RetireAge      *int     `json:"retire_age"`
	NetWorth       *float64 `json:"net_worth"`
	MonthlyExpense *float64 `json:"monthly_expense"`
	MonthlySaving  *float64 `json:"monthly_saving"`
	ExpectedReturn *float64 `json:"expected_return"`
	Inflation      *float64 `json:"inflation"`
	Pension        *float64 `json:"pension"`
	Scenario       *string  `json:"scenario"`
	Note           *string  `json:"note"`
}

type SimulateRetirementReq struct {
	CurrentAge     int     `json:"current_age"`
	RetireAge      int     `json:"retire_age"`
	LifeExpectancy int     `json:"life_expectancy"`
	NetWorth       float64 `json:"net_worth"`
	MonthlyExpense float64 `json:"monthly_expense"`
	MonthlySaving  float64 `json:"monthly_saving"`
	ExpectedReturn float64 `json:"expected_return"`
	Inflation      float64 `json:"inflation"`
	Pension        float64 `json:"pension"`
	SafeWithdrawal float64 `json:"safe_withdrawal"`
}
