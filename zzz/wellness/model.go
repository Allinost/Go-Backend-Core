package wellness

import (
	"time"

	"github.com/Allinost/go-backend-core/zzz/retirement/engine"
)

const (
	GenderUnspecified = "unspecified"
	GenderMale        = "male"
	GenderFemale      = "female"
	GenderOther       = "other"

	DataQualityUserConfirmed = "user_confirmed"
	DataQualityEstimated     = "estimated"
	DataQualityUnverified    = "unverified"
)

var validGenders = map[string]bool{
	GenderUnspecified: true, GenderMale: true, GenderFemale: true, GenderOther: true,
}

var validDataQualities = map[string]bool{
	DataQualityUserConfirmed: true, DataQualityEstimated: true, DataQualityUnverified: true,
}

// Profile 个人健康档案（敏感数据最小化：不保存病历/影像原文）。
type Profile struct {
	ID                int64      `json:"id"`
	SubjectID         *int64     `json:"subject_id,omitempty"`
	OwnerUserID       int64      `json:"owner_user_id"`
	Name              string     `json:"name"`
	BirthYear         int        `json:"birth_year,omitempty"`
	Gender            string     `json:"gender"`
	BasicCoverageNote string     `json:"basic_coverage_note,omitempty"`
	Note              string     `json:"note,omitempty"`
	Deleted           bool       `json:"-"`
	DeletedAt         *time.Time `json:"-"`
	CreatedBy         string     `json:"created_by,omitempty"`
	UpdatedBy         string     `json:"updated_by,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

// Budget 医疗/长期照护预算假设。
type Budget struct {
	ID                        int64        `json:"id"`
	ProfileID                 int64        `json:"profile_id"`
	Name                      string       `json:"name"`
	MedicalExpenseMonthly     engine.Money `json:"medical_expense_monthly"`
	LongTermCareMonthly       engine.Money `json:"long_term_care_monthly"`
	LongTermCareStartAge      int          `json:"long_term_care_start_age,omitempty"`
	MedicalInflationRate      float64      `json:"medical_inflation_rate"`
	LongTermCareInflationRate float64      `json:"long_term_care_inflation_rate"`
	AsOf                      string       `json:"as_of"`
	DataQuality               string       `json:"data_quality"`
	Source                    string       `json:"source"`
	Note                      string       `json:"note,omitempty"`
	Deleted                   bool         `json:"-"`
	DeletedAt                 *time.Time   `json:"-"`
	CreatedBy                 string       `json:"created_by,omitempty"`
	UpdatedBy                 string       `json:"updated_by,omitempty"`
	CreatedAt                 time.Time    `json:"created_at"`
	UpdatedAt                 time.Time    `json:"updated_at"`
}

// Scenario 健康寿命情景假设。
type Scenario struct {
	ID                int64      `json:"id"`
	ProfileID         int64      `json:"profile_id"`
	Name              string     `json:"name"`
	HealthSpanYears   int        `json:"health_span_years"`
	CareDurationYears int        `json:"care_duration_years"`
	Enabled           bool       `json:"enabled"`
	IsDefault         bool       `json:"is_default"`
	Note              string     `json:"note,omitempty"`
	Deleted           bool       `json:"-"`
	DeletedAt         *time.Time `json:"-"`
	CreatedBy         string     `json:"created_by,omitempty"`
	UpdatedBy         string     `json:"updated_by,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

// RetirementSuggestionResp 健康预算转退休现金流事件的只读建议（不自动写入退休方案）。
type RetirementSuggestionResp struct {
	ProfileID         int64                  `json:"profile_id"`
	BudgetID          int64                  `json:"budget_id,omitempty"`
	ScenarioID        int64                  `json:"scenario_id,omitempty"`
	AsOf              string                 `json:"as_of"`
	Source            string                 `json:"source"`
	DataQuality       string                 `json:"data_quality"`
	StartMonth        string                 `json:"start_month"`
	HealthSpanYears   int                    `json:"health_span_years,omitempty"`
	CareDurationYears int                    `json:"care_duration_years,omitempty"`
	SuggestedEvents   []engine.CashflowEvent `json:"suggested_events"`
	Warnings          []string               `json:"warnings,omitempty"`
	Note              string                 `json:"note"`
}

// HealthRiskSummary 供资产/退休适配器消费的健康风险摘要（仅预算/规划建议，不自动写入退休方案）。
type HealthRiskSummary struct {
	ProfileID             int64        `json:"profile_id"`
	BudgetID              int64        `json:"budget_id,omitempty"`
	ScenarioID            int64        `json:"scenario_id,omitempty"`
	AsOf                  string       `json:"as_of"`
	MedicalExpenseMonthly engine.Money `json:"medical_expense_monthly"`
	LongTermCareMonthly   engine.Money `json:"long_term_care_monthly"`
	LongTermCareStartAge  int          `json:"long_term_care_start_age,omitempty"`
	HealthSpanYears       int          `json:"health_span_years,omitempty"`
	CareDurationYears     int          `json:"care_duration_years,omitempty"`
	Source                string       `json:"source"`
	DataQuality           string       `json:"data_quality"`
	Warnings              []string     `json:"warnings,omitempty"`
}

type ProfileListReq struct {
	Page      int    `form:"page"`
	PageSize  int    `form:"page_size"`
	SubjectID *int64 `form:"subject_id"`
	Keyword   string `form:"keyword"`
}

func (r *ProfileListReq) Normalize() {
	if r.Page <= 0 {
		r.Page = 1
	}
	if r.PageSize <= 0 {
		r.PageSize = 20
	}
	if r.PageSize > 100 {
		r.PageSize = 100
	}
}

type ProfileListResp struct {
	Items    []Profile `json:"items"`
	Total    int       `json:"total"`
	Page     int       `json:"page"`
	PageSize int       `json:"page_size"`
	HasMore  bool      `json:"has_more"`
}

type CreateProfileReq struct {
	SubjectID         *int64 `json:"subject_id"`
	Name              string `json:"name" binding:"required,max=120"`
	BirthYear         *int   `json:"birth_year"`
	Gender            string `json:"gender"`
	BasicCoverageNote string `json:"basic_coverage_note"`
	Note              string `json:"note"`
}

type UpdateProfileReq struct {
	SubjectID         *int64  `json:"subject_id"`
	Name              *string `json:"name"`
	BirthYear         *int    `json:"birth_year"`
	Gender            *string `json:"gender"`
	BasicCoverageNote *string `json:"basic_coverage_note"`
	Note              *string `json:"note"`
}

type BudgetListReq struct {
	Page      int    `form:"page"`
	PageSize  int    `form:"page_size"`
	ProfileID *int64 `form:"profile_id"`
	SubjectID *int64 `form:"subject_id"`
}

func (r *BudgetListReq) Normalize() {
	if r.Page <= 0 {
		r.Page = 1
	}
	if r.PageSize <= 0 {
		r.PageSize = 20
	}
	if r.PageSize > 100 {
		r.PageSize = 100
	}
}

type BudgetListResp struct {
	Items    []Budget `json:"items"`
	Total    int      `json:"total"`
	Page     int      `json:"page"`
	PageSize int      `json:"page_size"`
	HasMore  bool     `json:"has_more"`
}

type CreateBudgetReq struct {
	ProfileID                 int64        `json:"profile_id"`
	Name                      string       `json:"name"`
	MedicalExpenseMonthly     engine.Money `json:"medical_expense_monthly"`
	LongTermCareMonthly       engine.Money `json:"long_term_care_monthly"`
	LongTermCareStartAge      *int         `json:"long_term_care_start_age"`
	MedicalInflationRate      *float64     `json:"medical_inflation_rate"`
	LongTermCareInflationRate *float64     `json:"long_term_care_inflation_rate"`
	AsOf                      string       `json:"as_of"`
	DataQuality               string       `json:"data_quality"`
	Source                    string       `json:"source"`
	Note                      string       `json:"note"`
}

type UpdateBudgetReq struct {
	Name                      *string       `json:"name"`
	MedicalExpenseMonthly     *engine.Money `json:"medical_expense_monthly"`
	LongTermCareMonthly       *engine.Money `json:"long_term_care_monthly"`
	LongTermCareStartAge      *int          `json:"long_term_care_start_age"`
	MedicalInflationRate      *float64      `json:"medical_inflation_rate"`
	LongTermCareInflationRate *float64      `json:"long_term_care_inflation_rate"`
	AsOf                      *string       `json:"as_of"`
	DataQuality               *string       `json:"data_quality"`
	Source                    *string       `json:"source"`
	Note                      *string       `json:"note"`
}

type ScenarioListReq struct {
	Page      int    `form:"page"`
	PageSize  int    `form:"page_size"`
	ProfileID *int64 `form:"profile_id"`
	SubjectID *int64 `form:"subject_id"`
}

func (r *ScenarioListReq) Normalize() {
	if r.Page <= 0 {
		r.Page = 1
	}
	if r.PageSize <= 0 {
		r.PageSize = 20
	}
	if r.PageSize > 100 {
		r.PageSize = 100
	}
}

type ScenarioListResp struct {
	Items    []Scenario `json:"items"`
	Total    int        `json:"total"`
	Page     int        `json:"page"`
	PageSize int        `json:"page_size"`
	HasMore  bool       `json:"has_more"`
}

type CreateScenarioReq struct {
	ProfileID         int64  `json:"profile_id"`
	Name              string `json:"name" binding:"required,max=120"`
	HealthSpanYears   int    `json:"health_span_years"`
	CareDurationYears int    `json:"care_duration_years"`
	Enabled           *bool  `json:"enabled"`
	IsDefault         bool   `json:"is_default"`
	Note              string `json:"note"`
}

type UpdateScenarioReq struct {
	Name              *string `json:"name"`
	HealthSpanYears   *int    `json:"health_span_years"`
	CareDurationYears *int    `json:"care_duration_years"`
	Enabled           *bool   `json:"enabled"`
	IsDefault         *bool   `json:"is_default"`
	Note              *string `json:"note"`
}
