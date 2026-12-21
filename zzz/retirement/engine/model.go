package engine

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

const (
	EngineVersion       = "retirement-engine-1.0.0"
	AssumptionVersion   = "v1"
	TargetModeCareer    = "career_transition"
	TargetModeSemi      = "semi_retirement"
	TargetModeFullFI    = "full_fi"
	StageCurrentJob     = "current_job"
	StagePromotion      = "promotion"
	StageWLB            = "wlb"
	StageSideBusiness   = "side_business"
	StageCareer         = "career_transition"
	StageSemiRetirement = "semi_retirement"
	StageFullRetire     = "full_retirement"

	BenefitStatePension      = "state_pension"
	BenefitEnterpriseAnnuity = "enterprise_annuity"
	BenefitHousingFund       = "housing_fund"
	BenefitCommercialAnnuity = "commercial_annuity"
	BenefitOther             = "other"

	PayoutLumpSum = "lump_sum"
	PayoutMonthly = "monthly"
	PayoutAnnual  = "annual"

	DirectionIncome  = "income"
	DirectionExpense = "expense"
	FreqOnce         = "once"
	FreqMonthly      = "monthly"
	FreqYearly       = "yearly"

	FundingCashflow        = "cashflow"
	FundingLiquidPortfolio = "liquid_portfolio"
	FundingSeparateGoal    = "separate_goal"

	AssetCash        = "cash"
	AssetFixedIncome = "fixed_income"
	AssetEquity      = "equity"
	AssetRealEstate  = "real_estate"
	AssetOther       = "other"

	WithdrawalFixedReal = "fixed_real"
	WithdrawalGuardrail = "guardrail"
	RebalanceNone       = "none"
	RebalanceAnnual     = "annual"
	RebalanceThreshold  = "threshold"

	DataQualityGood    = "good"
	DataQualityPartial = "partial"
	DataQualityMissing = "missing"

	SeverityCritical = "critical"
	SeverityWarning  = "warning"
	SeverityInfo     = "info"

	ScenarioConservative = "conservative"
	ScenarioBase         = "base"
	ScenarioOptimistic   = "optimistic"
	ScenarioStress       = "stress"
)

type Stage struct {
	ID                      int64   `json:"id,omitempty"`
	PlanID                  int64   `json:"plan_id,omitempty"`
	StageType               string  `json:"stage_type"`
	Name                    string  `json:"name"`
	StartDate               string  `json:"start_date"`
	EndDate                 string  `json:"end_date,omitempty"`
	MonthlyEmploymentIncome Money   `json:"monthly_employment_income"`
	MonthlySideIncome       Money   `json:"monthly_side_income"`
	MonthlyLivingExpense    Money   `json:"monthly_living_expense"`
	MonthlySocialInsurance  Money   `json:"monthly_social_insurance"`
	MonthlyOtherExpense     Money   `json:"monthly_other_expense"`
	IncomeGrowthRate        float64 `json:"income_growth_rate"`
	ExpenseGrowthMode       string  `json:"expense_growth_mode"`
	ExpenseGrowthRate       float64 `json:"expense_growth_rate"`
	WorkRequired            bool    `json:"work_required"`
	SortOrder               int     `json:"sort_order"`
	Note                    string  `json:"note,omitempty"`
}

type Benefit struct {
	ID                   int64   `json:"id,omitempty"`
	PlanID               int64   `json:"plan_id,omitempty"`
	BenefitType          string  `json:"benefit_type"`
	Name                 string  `json:"name"`
	CurrentBalance       Money   `json:"current_balance"`
	MonthlyContribution  Money   `json:"monthly_contribution"`
	EmployerContribution Money   `json:"employer_contribution"`
	VestingDate          string  `json:"vesting_date,omitempty"`
	VestingPercent       float64 `json:"vesting_percent"`
	AvailableDate        string  `json:"available_date,omitempty"`
	AvailableAge         int     `json:"available_age,omitempty"`
	PayoutMode           string  `json:"payout_mode"`
	PayoutAmount         Money   `json:"payout_amount"`
	GrowthRate           float64 `json:"growth_rate"`
	IndexationRate       float64 `json:"indexation_rate"`
	TaxRate              float64 `json:"tax_rate"`
	IncludeInFIPrincipal bool    `json:"include_in_fi_principal"`
	Source               string  `json:"source,omitempty"`
	SourceRef            string  `json:"source_ref,omitempty"`
	VerifiedAt           string  `json:"verified_at,omitempty"`
	DataQuality          string  `json:"data_quality"`
	Note                 string  `json:"note,omitempty"`
}

type CashflowEvent struct {
	ID            int64   `json:"id,omitempty"`
	PlanID        int64   `json:"plan_id,omitempty"`
	EventType     string  `json:"event_type"`
	Name          string  `json:"name"`
	Direction     string  `json:"direction"`
	Frequency     string  `json:"frequency"`
	StartDate     string  `json:"start_date"`
	EndDate       string  `json:"end_date,omitempty"`
	Amount        Money   `json:"amount"`
	GrowthRate    float64 `json:"growth_rate"`
	Essential     bool    `json:"essential"`
	FundingSource string  `json:"funding_source"`
	LinkedGoalID  *int64  `json:"linked_goal_id,omitempty"`
	Note          string  `json:"note,omitempty"`
}

type AssetLink struct {
	ID                           int64   `json:"id,omitempty"`
	PlanID                       int64   `json:"plan_id,omitempty"`
	AccountKind                  string  `json:"account_kind"`
	AccountID                    string  `json:"account_id"`
	SharePercent                 float64 `json:"share_percent"`
	LiquidityClass               string  `json:"liquidity_class"`
	IncludeInRetirementPrincipal bool    `json:"include_in_retirement_principal"`
	AssetClass                   string  `json:"asset_class"`
	OverrideValue                *Money  `json:"override_value,omitempty"`
	Currency                     string  `json:"currency"`
	Note                         string  `json:"note,omitempty"`
}

type AssetBucket struct {
	AssetClass     string  `json:"asset_class"`
	LiquidityClass string  `json:"liquidity_class"`
	Amount         Money   `json:"amount"`
	Liquid         bool    `json:"liquid"`
	TargetWeight   float64 `json:"target_weight"` // 0..1，用于再平衡
}

type Liability struct {
	ID             int64   `json:"id,omitempty"`
	PlanID         int64   `json:"plan_id,omitempty"`
	Name           string  `json:"name"`
	Balance        Money   `json:"balance"`
	MonthlyPayment Money   `json:"monthly_payment"`
	InterestRate   float64 `json:"interest_rate"`
	EndDate        string  `json:"end_date,omitempty"`
	Note           string  `json:"note,omitempty"`
}

type Scenario struct {
	ID                     int64              `json:"id,omitempty"`
	PlanID                 int64              `json:"plan_id,omitempty"`
	Code                   string             `json:"code"`
	Name                   string             `json:"name"`
	ReturnAssumptions      map[string]float64 `json:"return_assumptions"`
	InflationRate          *float64           `json:"inflation_rate,omitempty"`
	IncomeHaircut          float64            `json:"income_haircut"`
	ExpenseMultiplier      float64            `json:"expense_multiplier"`
	PartnerIncomeMode      string             `json:"partner_income_mode"`
	MarketShockPercent     float64            `json:"market_shock_percent"`
	ShockDate              string             `json:"shock_date,omitempty"`
	ShockAtRetirementMonth *int               `json:"shock_at_retirement_month,omitempty"`
	RecoveryYears          float64            `json:"recovery_years"`
	Overrides              map[string]any     `json:"overrides,omitempty"`
	IsBuiltin              bool               `json:"is_builtin"`
}

type MonteCarloConfig struct {
	Enabled          bool               `json:"enabled"`
	Paths            int                `json:"paths"`
	Seed             int64              `json:"seed"`
	SuccessThreshold float64            `json:"success_threshold"`
	AssetClasses     []string           `json:"asset_classes,omitempty"`
	ExpectedReturn   map[string]float64 `json:"expected_return,omitempty"`
	Volatility       map[string]float64 `json:"volatility,omitempty"`
	Correlation      [][]float64        `json:"correlation,omitempty"`
}

type DataGap struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
}

type DataSourceStatus struct {
	Source      string            `json:"source"`
	AsOf        string            `json:"as_of,omitempty"`
	DataQuality string            `json:"data_quality"`
	ItemCount   int               `json:"item_count"`
	Warnings    []string          `json:"warnings,omitempty"`
	Details     map[string]string `json:"details,omitempty"`
}

type AssumptionSummary struct {
	BaseDate              string             `json:"base_date"`
	BirthDate             string             `json:"birth_date"`
	LifeExpectancyAge     int                `json:"life_expectancy_age"`
	TargetMode            string             `json:"target_mode"`
	SafeWithdrawalRate    float64            `json:"safe_withdrawal_rate"`
	CashBufferMonths      int                `json:"cash_buffer_months"`
	BaseInflationRate     float64            `json:"base_inflation_rate"`
	WithdrawalStrategy    string             `json:"withdrawal_strategy"`
	RebalanceStrategy     string             `json:"rebalance_strategy"`
	RebalanceThreshold    float64            `json:"rebalance_threshold"`
	ReturnAssumptions     map[string]float64 `json:"return_assumptions"`
	ScenarioInflation     float64            `json:"scenario_inflation"`
	ScenarioName          string             `json:"scenario_name"`
	SimplifiedReturnModel bool               `json:"simplified_return_model"`
	BridgeDiscountRate    float64            `json:"bridge_discount_rate"`
	CashflowOrder         []string           `json:"cashflow_order"`
	Units                 map[string]string  `json:"units"`
}

type SimulationInput struct {
	BaseDate                  string             `json:"base_date"`
	BirthDate                 string             `json:"birth_date"`
	LifeExpectancyAge         int                `json:"life_expectancy_age"`
	BaseCurrency              string             `json:"base_currency"`
	TargetMode                string             `json:"target_mode"`
	PlannedTransitionDate     string             `json:"planned_transition_date,omitempty"`
	PlannedFullRetirementDate string             `json:"planned_full_retirement_date,omitempty"`
	SafeWithdrawalRate        float64            `json:"safe_withdrawal_rate"`
	CashBufferMonths          int                `json:"cash_buffer_months"`
	BaseInflationRate         float64            `json:"base_inflation_rate"`
	HousingMode               string             `json:"housing_mode"`
	ChildPlan                 string             `json:"child_plan"`
	ExpenseIncludesInsurance  bool               `json:"expense_includes_insurance"`
	MCSuccessThreshold        float64            `json:"mc_success_threshold"`
	WithdrawalStrategy        string             `json:"withdrawal_strategy"`
	RebalanceStrategy         string             `json:"rebalance_strategy"`
	RebalanceThreshold        float64            `json:"rebalance_threshold"`
	Stages                    []Stage            `json:"stages"`
	Benefits                  []Benefit          `json:"benefits"`
	Events                    []CashflowEvent    `json:"events"`
	AssetBuckets              []AssetBucket      `json:"asset_buckets"`
	Liabilities               []Liability        `json:"liabilities"`
	Scenarios                 []Scenario         `json:"scenarios"`
	MonteCarlo                MonteCarloConfig   `json:"monte_carlo"`
	DataSources               []DataSourceStatus `json:"data_sources,omitempty"`
	DataGaps                  []DataGap          `json:"data_gaps,omitempty"`
	SimplifiedReturnModel     bool               `json:"simplified_return_model,omitempty"`
}

type FIMetrics struct {
	SwrTarget                       Money    `json:"swr_target"`
	BridgeTarget                    Money    `json:"bridge_target"`
	CashBufferTarget                Money    `json:"cash_buffer_target"`
	OneOffReserve                   Money    `json:"one_off_reserve"`
	TotalFITarget                   Money    `json:"total_fi_target"`
	TotalFITargetReal               Money    `json:"total_fi_target_real"`
	SwrTargetReal                   Money    `json:"swr_target_real"`
	BridgeTargetReal                Money    `json:"bridge_target_real"`
	CashBufferTargetReal            Money    `json:"cash_buffer_target_real"`
	OneOffReserveReal               Money    `json:"one_off_reserve_real"`
	LiquidAssetsAtTargetDate        Money    `json:"liquid_assets_at_target_date"`
	LiquidAssetsAtTargetDateReal    Money    `json:"liquid_assets_at_target_date_real"`
	LockedAssetsAtTargetDate        Money    `json:"locked_assets_at_target_date"`
	LockedAssetsAtTargetDateReal    Money    `json:"locked_assets_at_target_date_real"`
	Gap                             Money    `json:"gap"`
	FundedRatio                     float64  `json:"funded_ratio"`
	TargetDate                      string   `json:"target_date"`
	EssentialMonthlyExpenseAtRetire Money    `json:"essential_monthly_expense_at_retire"`
	OneOffItemCount                 int      `json:"one_off_item_count"`
	BridgeMonths                    int      `json:"bridge_months"`
	BridgeDiscountRate              float64  `json:"bridge_discount_rate"`
	StatusNotes                     []string `json:"status_notes,omitempty"`
}

type StatusState struct {
	Code           string `json:"code"`
	Name           string `json:"name"`
	Date           string `json:"date,omitempty"`
	Status         string `json:"status"` // planned/funded/not_funded/not_applicable
	Funded         bool   `json:"funded"`
	LiquidAssets   Money  `json:"liquid_assets"`
	MonthlyIncome  Money  `json:"monthly_income"`
	MonthlyExpense Money  `json:"monthly_expense"`
	NetCashflow    Money  `json:"net_cashflow"`
	Note           string `json:"note,omitempty"`
}

type Summary struct {
	AsOf                     string         `json:"as_of"`
	CurrentAgeMonths         int            `json:"current_age_months"`
	HorizonMonths            int            `json:"horizon_months"`
	LifeExpectancyAge        int            `json:"life_expectancy_age"`
	LiquidAssetsAtBase       Money          `json:"liquid_assets_at_base"`
	LockedAssetsAtBase       Money          `json:"locked_assets_at_base"`
	TotalNetWorthAtBase      Money          `json:"total_net_worth_at_base"`
	LiquidAssetsAtRetirement Money          `json:"liquid_assets_at_retirement"`
	LockedAssetsAtRetirement Money          `json:"locked_assets_at_retirement"`
	FiTarget                 Money          `json:"fi_target"`
	FiTargetReal             Money          `json:"fi_target_real"`
	Gap                      Money          `json:"gap"`
	FundedRatio              float64        `json:"funded_ratio"`
	Depleted                 bool           `json:"depleted"`
	DepletionMonth           string         `json:"depletion_month,omitempty"`
	DepletionAge             float64        `json:"depletion_age,omitempty"`
	CareerTransition         StatusState    `json:"career_transition"`
	SemiRetirement           StatusState    `json:"semi_retirement"`
	FullFI                   StatusState    `json:"full_fi"`
	FIMetrics                FIMetrics      `json:"fi_metrics"`
	RiskGate                 RiskGateResult `json:"risk_gate"`
	FailureReasons           []string       `json:"failure_reasons,omitempty"`
	Method                   string         `json:"method"`
}

type MonthPoint struct {
	Month            string  `json:"month"`
	Year             int     `json:"year"`
	AgeYears         float64 `json:"age_years"`
	AgeMonths        int     `json:"age_months"`
	LiquidAssets     Money   `json:"liquid_assets"`
	LiquidAssetsReal Money   `json:"liquid_assets_real"`
	LockedAssets     Money   `json:"locked_assets"`
	TotalAssets      Money   `json:"total_assets"`
	FiTarget         Money   `json:"fi_target"`
	FiTargetReal     Money   `json:"fi_target_real"`
	Income           Money   `json:"income"`
	Expense          Money   `json:"expense"`
	BenefitPayout    Money   `json:"benefit_payout"`
	Withdrawal       Money   `json:"withdrawal"`
	NetCashflow      Money   `json:"net_cashflow"`
	Depleted         bool    `json:"depleted"`
	ShockApplied     bool    `json:"shock_applied,omitempty"`
	BenefitBalance   Money   `json:"benefit_balance"`
}

type Milestone struct {
	Code     string  `json:"code"`
	Name     string  `json:"name"`
	Date     string  `json:"date,omitempty"`
	AgeYears float64 `json:"age_years,omitempty"`
	Status   string  `json:"status"`
	Funded   bool    `json:"funded"`
	Assets   Money   `json:"assets"`
	Target   Money   `json:"target"`
	Gap      Money   `json:"gap"`
	Note     string  `json:"note,omitempty"`
}

type RiskCheck struct {
	Code     string `json:"code"`
	Label    string `json:"label"`
	Passed   bool   `json:"passed"`
	Actual   string `json:"actual"`
	Required string `json:"required"`
	Message  string `json:"message"`
}

type RiskGateResult struct {
	Passed               bool        `json:"passed"`
	Checks               []RiskCheck `json:"checks"`
	Summary              string      `json:"summary"`
	CriticalDataGapCount int         `json:"critical_data_gap_count"`
}

type MonteCarloBucket struct {
	Label string `json:"label"`
	Count int    `json:"count"`
}

type MonteCarloResult struct {
	Enabled             bool               `json:"enabled"`
	Paths               int                `json:"paths"`
	Seed                int64              `json:"seed"`
	SuccessRate         float64            `json:"success_rate"`
	SuccessThreshold    float64            `json:"success_threshold"`
	RetirementAssetsP10 Money              `json:"retirement_assets_p10"`
	RetirementAssetsP50 Money              `json:"retirement_assets_p50"`
	RetirementAssetsP90 Money              `json:"retirement_assets_p90"`
	EndingAssetsP10     Money              `json:"ending_assets_p10"`
	EndingAssetsP50     Money              `json:"ending_assets_p50"`
	EndingAssetsP90     Money              `json:"ending_assets_p90"`
	MaxDrawdownP10      float64            `json:"max_drawdown_p10"`
	MaxDrawdownP50      float64            `json:"max_drawdown_p50"`
	MaxDrawdownP90      float64            `json:"max_drawdown_p90"`
	DepletionAgeDist    []MonteCarloBucket `json:"depletion_age_distribution"`
	Warnings            []string           `json:"warnings,omitempty"`
	ElapsedMS           int64              `json:"elapsed_ms"`
	CorrelationStatus   string             `json:"correlation_status"`
}

type SensitivityItem struct {
	Parameter           string  `json:"parameter"`
	Label               string  `json:"label"`
	Change              string  `json:"change"`
	ImpactOnGap         Money   `json:"impact_on_gap"`
	ImpactOnFundedRatio float64 `json:"impact_on_funded_ratio"`
	AssetsAtRetirement  Money   `json:"assets_at_retirement"`
	Depleted            bool    `json:"depleted"`
	Recommendation      string  `json:"recommendation"`
}

type ScenarioResult struct {
	ScenarioCode string            `json:"scenario_code"`
	ScenarioName string            `json:"scenario_name"`
	InputHash    string            `json:"input_hash"`
	DataQuality  string            `json:"data_quality"`
	Warnings     []string          `json:"warnings,omitempty"`
	Summary      Summary           `json:"summary"`
	Milestones   []Milestone       `json:"milestones"`
	MonthlyCurve []MonthPoint      `json:"monthly_curve,omitempty"`
	MonteCarlo   *MonteCarloResult `json:"monte_carlo,omitempty"`
	Sensitivity  []SensitivityItem `json:"sensitivity,omitempty"`
	Assumptions  AssumptionSummary `json:"assumptions"`
}

type SimulationResult struct {
	AsOf               string             `json:"as_of"`
	EngineVersion      string             `json:"engine_version"`
	AssumptionVersion  string             `json:"assumption_version"`
	InputHash          string             `json:"input_hash"`
	AssumptionHash     string             `json:"assumption_hash"`
	ScenarioCode       string             `json:"scenario_code"`
	ScenarioName       string             `json:"scenario_name"`
	DataSources        []DataSourceStatus `json:"data_sources"`
	DataGaps           []DataGap          `json:"data_gaps"`
	DataQuality        string             `json:"data_quality"`
	Warnings           []string           `json:"warnings"`
	Assumptions        AssumptionSummary  `json:"assumptions"`
	Summary            Summary            `json:"summary"`
	MonthlyCurve       []MonthPoint       `json:"monthly_curve"`
	CurveMeta          *CurveMeta         `json:"curve_meta,omitempty"`
	Milestones         []Milestone        `json:"milestones"`
	ScenarioComparison []ScenarioResult   `json:"scenario_comparison,omitempty"`
	MonteCarlo         *MonteCarloResult  `json:"monte_carlo,omitempty"`
	Sensitivity        []SensitivityItem  `json:"sensitivity,omitempty"`
	Methods            []string           `json:"methods,omitempty"`
}

// CurveMeta 描述按月明细曲线的采样与分页结果（默认不采样、不分页时省略）。
type CurveMeta struct {
	Sampling       string `json:"sampling"`
	OriginalMonths int    `json:"original_months"`
	SampledMonths  int    `json:"sampled_months"`
	Page           int    `json:"page"`
	PageSize       int    `json:"page_size"`
	ReturnedMonths int    `json:"returned_months"`
	HasMore        bool   `json:"has_more"`
}

// InputHash 稳定输入哈希（map 键由 encoding/json 排序）。
// 仅哈希归一化后的稳定业务输入：排除数据源/缺口告警等随抓取时点变化的信息、
// 蒙特卡洛 paths/seed 等模拟选项以及由场景派生的简化模型标记；
// 日期统一为年月口径，避免等价的 YYYY-MM / YYYY-MM-DD 输入产生不同哈希。
func InputHash(in SimulationInput) string {
	base := cloneInput(in)
	stripVolatileHashFields(&base)
	cp := cloneInput(base)
	if normalized, err := normalizeInput(cp); err == nil {
		cp = normalized
	} else {
		cp = base
	}
	stripVolatileHashFields(&cp)
	cp.BaseDate = normalizeHashMonth(cp.BaseDate)
	cp.BirthDate = normalizeHashMonth(cp.BirthDate)
	cp.PlannedTransitionDate = normalizeHashMonth(cp.PlannedTransitionDate)
	cp.PlannedFullRetirementDate = normalizeHashMonth(cp.PlannedFullRetirementDate)
	b, _ := json.Marshal(cp)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func stripVolatileHashFields(in *SimulationInput) {
	in.MonteCarlo = MonteCarloConfig{}
	in.DataSources = nil
	in.DataGaps = nil
	in.SimplifiedReturnModel = false
}

func normalizeHashMonth(value string) string {
	if value == "" {
		return ""
	}
	if ym, err := parseMonth(value); err == nil {
		return formatYearMonth(ym)
	}
	return value
}

// NormalizeInput 暴露统一校验/归一化入口，供 service 校验配置与子资源配置。
func NormalizeInput(in SimulationInput) (SimulationInput, error) {
	return normalizeInput(in)
}

func assumptionHash(in SimulationInput, sc *Scenario) string {
	payload := struct {
		Input    SimulationInput `json:"input"`
		Scenario *Scenario       `json:"scenario,omitempty"`
	}{Input: in, Scenario: sc}
	b, _ := json.Marshal(payload)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
