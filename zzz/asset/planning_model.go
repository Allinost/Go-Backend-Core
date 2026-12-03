package asset

import "time"

const (
	BudgetPeriodMonth = "month"
	BudgetPeriodYear  = "year"
)

const (
	RuleModeDryRun = "dry_run"
	RuleModeAuto   = "auto"
)

const (
	RuleMatchAny    = "any"
	RuleMatchVendor = "vendor"
	RuleMatchNote   = "note"
)

var validBudgetPeriods = map[string]bool{BudgetPeriodMonth: true, BudgetPeriodYear: true}
var validRuleModes = map[string]bool{RuleModeDryRun: true, RuleModeAuto: true}
var validRuleMatchFields = map[string]bool{RuleMatchAny: true, RuleMatchVendor: true, RuleMatchNote: true}

// Budget 预算。
type Budget struct {
	ID             int64      `json:"id"`
	SubjectID      *int64     `json:"subject_id,omitempty"`
	CategoryID     *int64     `json:"category_id,omitempty"`
	Name           string     `json:"name"`
	PeriodType     string     `json:"period_type"`
	PeriodKey      string     `json:"period_key"`
	Amount         string     `json:"amount"`
	Currency       string     `json:"currency"`
	Rollover       bool       `json:"rollover"`
	IncludeInStats bool       `json:"include_in_stats"`
	Status         string     `json:"status"`
	Note           string     `json:"note"`
	Deleted        bool       `json:"deleted"`
	DeletedAt      *time.Time `json:"deleted_at,omitempty"`
	CreatedBy      string     `json:"created_by"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

type BudgetProgress struct {
	BudgetID     int64  `json:"budget_id"`
	Name         string `json:"name"`
	CategoryID   *int64 `json:"category_id,omitempty"`
	CategoryName string `json:"category_name"`
	PeriodType   string `json:"period_type"`
	PeriodKey    string `json:"period_key"`
	Budget       string `json:"budget"`
	Spent        string `json:"spent"`
	Remaining    string `json:"remaining"`
	UsagePercent string `json:"usage_percent"`
	Exceeded     bool   `json:"exceeded"`
}

type CreateBudgetReq struct {
	SubjectID      *int64 `json:"subject_id"`
	CategoryID     *int64 `json:"category_id"`
	Name           string `json:"name" binding:"required"`
	PeriodType     string `json:"period_type"`
	PeriodKey      string `json:"period_key" binding:"required"`
	Amount         string `json:"amount" binding:"required"`
	Currency       string `json:"currency"`
	Rollover       bool   `json:"rollover"`
	IncludeInStats *bool  `json:"include_in_stats"`
	Status         string `json:"status"`
	Note           string `json:"note"`
}

type UpdateBudgetReq struct {
	SubjectID      *int64  `json:"subject_id"`
	CategoryID     *int64  `json:"category_id"`
	Name           *string `json:"name"`
	PeriodType     *string `json:"period_type"`
	PeriodKey      *string `json:"period_key"`
	Amount         *string `json:"amount"`
	Currency       *string `json:"currency"`
	Rollover       *bool   `json:"rollover"`
	IncludeInStats *bool   `json:"include_in_stats"`
	Status         *string `json:"status"`
	Note           *string `json:"note"`
}

type ListBudgetsReq struct {
	SubjectID  *int64 `form:"subject_id"`
	PeriodType string `form:"period_type"`
	PeriodKey  string `form:"period_key"`
	IncludeAll bool   `form:"include_all"`
}

type BudgetProgressReq struct {
	SubjectID  *int64 `form:"subject_id"`
	PeriodType string `form:"period_type"`
	PeriodKey  string `form:"period_key"`
}

// CategoryRule 分类规则。
type CategoryRule struct {
	ID         int64      `json:"id"`
	SubjectID  *int64     `json:"subject_id,omitempty"`
	Name       string     `json:"name"`
	Priority   int        `json:"priority"`
	EntryType  string     `json:"entry_type"`
	CategoryID int64      `json:"category_id"`
	MatchField string     `json:"match_field"`
	Keyword    string     `json:"keyword"`
	MinAmount  *string    `json:"min_amount,omitempty"`
	MaxAmount  *string    `json:"max_amount,omitempty"`
	Source     string     `json:"source"`
	Mode       string     `json:"mode"`
	Enabled    bool       `json:"enabled"`
	HitCount   int        `json:"hit_count"`
	LastHitAt  *time.Time `json:"last_hit_at,omitempty"`
	Note       string     `json:"note"`
	Deleted    bool       `json:"deleted"`
	DeletedAt  *time.Time `json:"deleted_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

type CreateCategoryRuleReq struct {
	SubjectID  *int64  `json:"subject_id"`
	Name       string  `json:"name" binding:"required"`
	Priority   int     `json:"priority"`
	EntryType  string  `json:"entry_type"`
	CategoryID int64   `json:"category_id" binding:"required"`
	MatchField string  `json:"match_field"`
	Keyword    string  `json:"keyword"`
	MinAmount  *string `json:"min_amount"`
	MaxAmount  *string `json:"max_amount"`
	Source     string  `json:"source"`
	Mode       string  `json:"mode"`
	Enabled    *bool   `json:"enabled"`
	Note       string  `json:"note"`
}

type UpdateCategoryRuleReq struct {
	SubjectID  *int64  `json:"subject_id"`
	Name       *string `json:"name"`
	Priority   *int    `json:"priority"`
	EntryType  *string `json:"entry_type"`
	CategoryID *int64  `json:"category_id"`
	MatchField *string `json:"match_field"`
	Keyword    *string `json:"keyword"`
	MinAmount  *string `json:"min_amount"`
	MaxAmount  *string `json:"max_amount"`
	Source     *string `json:"source"`
	Mode       *string `json:"mode"`
	Enabled    *bool   `json:"enabled"`
	Note       *string `json:"note"`
}

type ListCategoryRulesReq struct {
	SubjectID *int64 `form:"subject_id"`
	Enabled   *bool  `form:"enabled"`
	Mode      string `form:"mode"`
}

// RuleMatchInput dry_run 或凭证应用规则时的匹配输入。
type RuleMatchInput struct {
	SubjectID *int64 `json:"subject_id"`
	Vendor    string `json:"vendor"`
	Note      string `json:"note"`
	Memo      string `json:"memo"`
	EntryType string `json:"entry_type"`
	Source    string `json:"source"`
	Amount    string `json:"amount"`
	JournalID *int64 `json:"journal_id"`
}
