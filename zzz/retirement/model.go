package retirement

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/Allinost/go-backend-core/zzz/retirement/engine"
)

const (
	StatusDraft    = "draft"
	StatusActive   = "active"
	StatusArchived = "archived"
)

var validPlanStatuses = map[string]bool{StatusDraft: true, StatusActive: true, StatusArchived: true}
var validAccountKinds = map[string]bool{"asset": true, "ia": true, "manual": true}
var validLiquidity = map[string]bool{"liquid": true, "short_term": true, "long_term": true, "fixed": true, "locked": true, "liability": true}
var validAssetClasses = map[string]bool{
	engine.AssetCash: true, engine.AssetFixedIncome: true, engine.AssetEquity: true,
	engine.AssetRealEstate: true, engine.AssetOther: true,
}

// Plan 退休规划方案主表。
type Plan struct {
	ID                        int64      `json:"id"`
	SubjectID                 *int64     `json:"subject_id,omitempty"`
	OwnerUserID               int64      `json:"owner_user_id"`
	Name                      string     `json:"name"`
	Description               string     `json:"description,omitempty"`
	BaseDate                  string     `json:"base_date"`
	BirthDate                 string     `json:"birth_date"`
	LifeExpectancyAge         int        `json:"life_expectancy_age"`
	BaseCurrency              string     `json:"base_currency"`
	TargetMode                string     `json:"target_mode"`
	PlannedTransitionDate     string     `json:"planned_transition_date,omitempty"`
	PlannedFullRetirementDate string     `json:"planned_full_retirement_date,omitempty"`
	SafeWithdrawalRate        float64    `json:"safe_withdrawal_rate"`
	CashBufferMonths          int        `json:"cash_buffer_months"`
	BaseInflationRate         float64    `json:"base_inflation_rate"`
	HousingMode               string     `json:"housing_mode"`
	ChildPlan                 string     `json:"child_plan"`
	ExpenseIncludesInsurance  bool       `json:"expense_includes_insurance"`
	InsurancePremiumsHandled  bool       `json:"insurance_premiums_handled"`
	MCSuccessThreshold        float64    `json:"mc_success_threshold"`
	WithdrawalStrategy        string     `json:"withdrawal_strategy"`
	RebalanceStrategy         string     `json:"rebalance_strategy"`
	RebalanceThreshold        float64    `json:"rebalance_threshold"`
	Status                    string     `json:"status"`
	AssumptionVersion         string     `json:"assumption_version"`
	EngineVersion             string     `json:"engine_version"`
	Note                      string     `json:"note,omitempty"`
	Deleted                   bool       `json:"-"`
	DeletedAt                 *time.Time `json:"-"`
	CreatedBy                 string     `json:"created_by,omitempty"`
	UpdatedBy                 string     `json:"updated_by,omitempty"`
	CreatedAt                 time.Time  `json:"created_at"`
	UpdatedAt                 time.Time  `json:"updated_at"`
}

// PlanDetail 方案完整配置与关系。
type PlanDetail struct {
	Plan
	Stages      []engine.Stage            `json:"stages"`
	Benefits    []engine.Benefit          `json:"benefits"`
	Events      []engine.CashflowEvent    `json:"events"`
	AssetLinks  []engine.AssetLink        `json:"asset_links"`
	Liabilities []engine.Liability        `json:"liabilities"`
	Scenarios   []engine.Scenario         `json:"scenarios"`
	DataSources []engine.DataSourceStatus `json:"data_sources,omitempty"`
	Warnings    []string                  `json:"warnings,omitempty"`
}

type CreatePlanReq struct {
	SubjectID                 *int64   `json:"subject_id"`
	Name                      string   `json:"name" binding:"required,max=120"`
	Description               string   `json:"description"`
	BaseDate                  string   `json:"base_date"`
	BirthDate                 string   `json:"birth_date"`
	LifeExpectancyAge         int      `json:"life_expectancy_age"`
	BaseCurrency              string   `json:"base_currency"`
	TargetMode                string   `json:"target_mode"`
	PlannedTransitionDate     string   `json:"planned_transition_date"`
	PlannedFullRetirementDate string   `json:"planned_full_retirement_date"`
	SafeWithdrawalRate        *float64 `json:"safe_withdrawal_rate"`
	CashBufferMonths          *int     `json:"cash_buffer_months"`
	BaseInflationRate         *float64 `json:"base_inflation_rate"`
	HousingMode               string   `json:"housing_mode"`
	ChildPlan                 string   `json:"child_plan"`
	ExpenseIncludesInsurance  *bool    `json:"expense_includes_insurance"`
	MCSuccessThreshold        *float64 `json:"mc_success_threshold"`
	WithdrawalStrategy        string   `json:"withdrawal_strategy"`
	RebalanceStrategy         string   `json:"rebalance_strategy"`
	RebalanceThreshold        *float64 `json:"rebalance_threshold"`
	Status                    string   `json:"status"`
	Note                      string   `json:"note"`
	// 可选：创建时一并写子资源
	Stages      []engine.Stage         `json:"stages,omitempty"`
	Benefits    []engine.Benefit       `json:"benefits,omitempty"`
	Events      []engine.CashflowEvent `json:"events,omitempty"`
	AssetLinks  []engine.AssetLink     `json:"asset_links,omitempty"`
	Liabilities []engine.Liability     `json:"liabilities,omitempty"`
	Scenarios   []engine.Scenario      `json:"scenarios,omitempty"`
}

type UpdatePlanReq struct {
	SubjectID                 *int64   `json:"subject_id"`
	Name                      *string  `json:"name"`
	Description               *string  `json:"description"`
	BaseDate                  *string  `json:"base_date"`
	BirthDate                 *string  `json:"birth_date"`
	LifeExpectancyAge         *int     `json:"life_expectancy_age"`
	BaseCurrency              *string  `json:"base_currency"`
	TargetMode                *string  `json:"target_mode"`
	PlannedTransitionDate     *string  `json:"planned_transition_date"`
	PlannedFullRetirementDate *string  `json:"planned_full_retirement_date"`
	SafeWithdrawalRate        *float64 `json:"safe_withdrawal_rate"`
	CashBufferMonths          *int     `json:"cash_buffer_months"`
	BaseInflationRate         *float64 `json:"base_inflation_rate"`
	HousingMode               *string  `json:"housing_mode"`
	ChildPlan                 *string  `json:"child_plan"`
	ExpenseIncludesInsurance  *bool    `json:"expense_includes_insurance"`
	MCSuccessThreshold        *float64 `json:"mc_success_threshold"`
	WithdrawalStrategy        *string  `json:"withdrawal_strategy"`
	RebalanceStrategy         *string  `json:"rebalance_strategy"`
	RebalanceThreshold        *float64 `json:"rebalance_threshold"`
	Status                    *string  `json:"status"`
	Note                      *string  `json:"note"`
}

type ReplaceStagesReq struct {
	Items []engine.Stage `json:"items" binding:"required"`
}
type ReplaceBenefitsReq struct {
	Items []engine.Benefit `json:"items" binding:"required"`
}
type ReplaceEventsReq struct {
	Items []engine.CashflowEvent `json:"items" binding:"required"`
}
type ReplaceAssetLinksReq struct {
	Items []engine.AssetLink `json:"items" binding:"required"`
}
type ReplaceLiabilitiesReq struct {
	Items []engine.Liability `json:"items" binding:"required"`
}
type ReplaceScenariosReq struct {
	Items []engine.Scenario `json:"items" binding:"required"`
}

type SimulateMonteCarloReq struct {
	Enabled          *bool    `json:"enabled"`
	Paths            int      `json:"paths"`
	Seed             int64    `json:"seed"`
	SuccessThreshold *float64 `json:"success_threshold"`
}

// CurveOptions 控制月度明细曲线采样/分页；未传时保持完整月曲线以兼容既有调用。
type CurveOptions struct {
	CurveSampling string `json:"curve_sampling"`  // monthly（默认）| yearly
	CurvePage     int    `json:"curve_page"`      // 从 1 开始，默认 1
	CurvePageSize int    `json:"curve_page_size"` // 默认不分页；启用分页且未传时为 240，最大 1200
}

type SimulateReq struct {
	ScenarioCode       string                 `json:"scenario_code"`
	SaveRun            bool                   `json:"save_run"`
	IncludeCurve       *bool                  `json:"include_curve"`
	IncludeMonteCarlo  *bool                  `json:"include_monte_carlo"`
	IncludeSensitivity *bool                  `json:"include_sensitivity"`
	MonteCarlo         *SimulateMonteCarloReq `json:"monte_carlo"`
	CurveOptions
}

type CompareReq struct {
	ScenarioCodes     []string               `json:"scenario_codes"`
	IncludeMonteCarlo *bool                  `json:"include_monte_carlo"`
	IncludeCurve      *bool                  `json:"include_curve"`
	MonteCarlo        *SimulateMonteCarloReq `json:"monte_carlo"`
	CurveOptions
}

type RunView struct {
	ID               int64           `json:"id"`
	PlanID           int64           `json:"plan_id"`
	ScenarioID       *int64          `json:"scenario_id,omitempty"`
	ScenarioCode     string          `json:"scenario_code"`
	EngineVersion    string          `json:"engine_version"`
	InputHash        string          `json:"input_hash"`
	AssumptionHash   string          `json:"assumption_hash,omitempty"`
	InputSnapshot    json.RawMessage `json:"input_snapshot,omitempty"`
	SourceSnapshot   json.RawMessage `json:"source_snapshot,omitempty"`
	ResultSummary    json.RawMessage `json:"result_summary,omitempty"`
	Stale            bool            `json:"stale"`
	CurrentInputHash string          `json:"current_input_hash,omitempty"`
	CreatedBy        string          `json:"created_by,omitempty"`
	CreatedAt        time.Time       `json:"created_at"`
}

type BaselineResp struct {
	PlanID              int64                     `json:"plan_id"`
	AsOf                string                    `json:"as_of"`
	DataQuality         string                    `json:"data_quality"`
	Warnings            []string                  `json:"warnings,omitempty"`
	DataSources         []engine.DataSourceStatus `json:"data_sources"`
	Wealth              *WealthSnapshot           `json:"wealth,omitempty"`
	Spending            *SpendingBaseline         `json:"spending,omitempty"`
	Insurance           *InsuranceSnapshot        `json:"insurance,omitempty"`
	Investment          *InvestmentSnapshot       `json:"investment,omitempty"`
	Goals               *GoalsSnapshot            `json:"goals,omitempty"`
	HealthRisk          *HealthRiskProfile        `json:"health_risk,omitempty"`
	SuggestedExpense    *engine.CashflowEvent     `json:"suggested_expense,omitempty"`
	SuggestedAssetLinks []engine.AssetLink        `json:"suggested_asset_links,omitempty"`
	SuggestedScenarios  []engine.Scenario         `json:"suggested_scenarios,omitempty"`
	Note                string                    `json:"note"`
}

type RetirementError struct {
	Code    string
	Message string
	Detail  string
}

func (e *RetirementError) Error() string {
	if e.Detail != "" {
		return fmt.Sprintf("%s: %s: %s", e.Code, e.Message, e.Detail)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func newErr(code, message, detail string) *RetirementError {
	return &RetirementError{Code: code, Message: message, Detail: detail}
}
