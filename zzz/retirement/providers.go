package retirement

import (
	"context"
	"time"

	"github.com/Allinost/go-backend-core/zzz/retirement/engine"
)

// AccessScope 当前调用者访问范围。
type AccessScope struct {
	UserID int64
	All    bool
}

type WealthAccountValue struct {
	AccountKind      string       `json:"account_kind"`
	AccountID        string       `json:"account_id"`
	Name             string       `json:"name"`
	Currency         string       `json:"currency"`
	AssetClass       string       `json:"asset_class"`
	LiquidityClass   string       `json:"liquidity_class"`
	ValueCNY         engine.Money `json:"value_cny"`
	Linked           bool         `json:"linked"`
	SuggestedInclude bool         `json:"suggested_include"`
	Warning          string       `json:"warning,omitempty"`
}

type WealthSnapshot struct {
	AsOf          string               `json:"as_of"`
	DataQuality   string               `json:"data_quality"`
	TotalNetWorth engine.Money         `json:"total_net_worth"`
	LiquidAssets  engine.Money         `json:"liquid_assets"`
	LockedAssets  engine.Money         `json:"locked_assets"`
	Liabilities   engine.Money         `json:"liabilities"`
	Accounts      []WealthAccountValue `json:"accounts"`
	Warnings      []string             `json:"warnings,omitempty"`
	MissingFX     []string             `json:"missing_fx,omitempty"`
	Method        string               `json:"method"`
}

type MonthExpense struct {
	Month       string       `json:"month"`
	Expense     engine.Money `json:"expense"`
	Covered     bool         `json:"covered"`
	Transaction int          `json:"transaction_count"`
}

type CategoryExpense struct {
	CategoryID   int64        `json:"category_id"`
	CategoryName string       `json:"category_name"`
	Amount       engine.Money `json:"amount"`
	SharePercent float64      `json:"share_percent"`
}

type SpendingBaseline struct {
	AsOfMonth      string            `json:"as_of_month"`
	FromMonth      string            `json:"from_month"`
	ToMonth        string            `json:"to_month"`
	Months         int               `json:"months"`
	CoveredMonths  int               `json:"covered_months"`
	TotalExpense   engine.Money      `json:"total_expense"`
	MonthlyAverage engine.Money      `json:"monthly_average"`
	MonthlyMedian  engine.Money      `json:"monthly_median"`
	MonthlyP75     engine.Money      `json:"monthly_p75"`
	MonthlySeries  []MonthExpense    `json:"monthly_series"`
	TopCategories  []CategoryExpense `json:"top_categories"`
	Warnings       []string          `json:"warnings,omitempty"`
	Method         string            `json:"method"`
}

type InsurancePremiumCashflow struct {
	PolicyID   int64        `json:"policy_id"`
	PolicyName string       `json:"policy_name"`
	Amount     engine.Money `json:"amount"`
	Currency   string       `json:"currency"`
	Frequency  string       `json:"frequency"`
	StartDate  string       `json:"start_date,omitempty"`
	EndDate    string       `json:"end_date,omitempty"`
}

type InsuranceSnapshot struct {
	AsOf              string                     `json:"as_of"`
	DataQuality       string                     `json:"data_quality"`
	PolicyCount       int                        `json:"policy_count"`
	AnnualPremiums    engine.Money               `json:"annual_premiums"`
	Premiums          []InsurancePremiumCashflow `json:"premiums"`
	CashValueIncluded bool                       `json:"cash_value_included"`
	Warnings          []string                   `json:"warnings,omitempty"`
}

type InvestmentSnapshot struct {
	AsOf          string             `json:"as_of"`
	DataQuality   string             `json:"data_quality"`
	Allocation    map[string]float64 `json:"allocation,omitempty"`
	Concentration float64            `json:"concentration"`
	MissingQuotes int                `json:"missing_quotes"`
	Warnings      []string           `json:"warnings,omitempty"`
}

type GoalSummary struct {
	ID           int64        `json:"id"`
	Name         string       `json:"name"`
	GoalType     string       `json:"goal_type"`
	TargetAmount engine.Money `json:"target_amount"`
	TargetDate   string       `json:"target_date"`
	CurrentValue engine.Money `json:"current_value"`
}

type GoalsSnapshot struct {
	AsOf     string        `json:"as_of"`
	Goals    []GoalSummary `json:"goals"`
	Warnings []string      `json:"warnings,omitempty"`
}

// HealthRiskProfile 由可选的人体健康/长期照护业务域提供；
// 不根据体检数据自动诊断或擅自修改寿命，仅提供医疗/照护预算与健康寿命情景。
type HealthRiskProfile struct {
	AsOf                  string       `json:"as_of"`
	MedicalExpenseMonthly engine.Money `json:"medical_expense_monthly"`
	LongTermCareMonthly   engine.Money `json:"long_term_care_monthly"`
	LongTermCareStartAge  int          `json:"long_term_care_start_age,omitempty"`
	HealthSpanYears       int          `json:"health_span_years,omitempty"`
	Source                string       `json:"source"`
	DataQuality           string       `json:"data_quality"`
	Warnings              []string     `json:"warnings,omitempty"`
}

// Provider 接口放在消费方（retirement），由资产模块适配器实现，避免跨模块私有 SQL。
type WealthProvider interface {
	WealthSnapshot(ctx context.Context, subjectID *int64, scope AccessScope) (*WealthSnapshot, error)
}

type SpendingProvider interface {
	SpendingBaseline(ctx context.Context, subjectID *int64, months int, scope AccessScope) (*SpendingBaseline, error)
}

type InsuranceProvider interface {
	InsuranceSnapshot(ctx context.Context, subjectID *int64, scope AccessScope) (*InsuranceSnapshot, error)
}

type InvestmentProvider interface {
	InvestmentSnapshot(ctx context.Context, subjectID *int64, scope AccessScope) (*InvestmentSnapshot, error)
}

type GoalsProvider interface {
	GoalsSnapshot(ctx context.Context, subjectID *int64, scope AccessScope) (*GoalsSnapshot, error)
}

type HealthRetirementRiskProvider interface {
	RetirementHealthRisk(ctx context.Context, subjectID *int64, scope AccessScope) (*HealthRiskProfile, error)
}

// AccountValueProvider 解析方案 asset_link 的当前账户估值（asset / ia / manual）。
type AccountValueProvider interface {
	ResolveAccounts(ctx context.Context, links []engine.AssetLink, subjectID *int64, scope AccessScope) ([]ResolvedAccount, []engine.DataGap, []string, error)
}

type ResolvedAccount struct {
	AccountKind    string
	AccountID      string
	Name           string
	Currency       string
	ValueCNY       engine.Money
	LiquidityClass string
	AssetClass     string
	Source         string
	AsOf           time.Time
	Exists         bool
	MissingFX      bool
	Note           string
}
