package asset

import "time"

const (
	BudgetGroupStatusActive   = "active"
	BudgetGroupStatusPaused   = "paused"
	BudgetGroupStatusArchived = "archived"
)

var validBudgetGroupStatuses = map[string]bool{
	BudgetGroupStatusActive: true, BudgetGroupStatusPaused: true, BudgetGroupStatusArchived: true,
}

type BudgetGroup struct {
	ID              int64      `json:"id"`
	SubjectID       *int64     `json:"subject_id,omitempty"`
	Name            string     `json:"name"`
	Currency        string     `json:"currency"`
	RolloverDefault bool       `json:"rollover_default"`
	Status          string     `json:"status"`
	Note            string     `json:"note"`
	Deleted         bool       `json:"deleted"`
	DeletedAt       *time.Time `json:"deleted_at,omitempty"`
	CreatedBy       string     `json:"created_by"`
	UpdatedBy       string     `json:"updated_by"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

type BudgetGroupItem struct {
	ID                   int64     `json:"id"`
	GroupID              int64     `json:"group_id"`
	CategoryID           *int64    `json:"category_id,omitempty"`
	Name                 string    `json:"name"`
	DefaultMonthlyAmount string    `json:"default_monthly_amount"`
	Rollover             bool      `json:"rollover"`
	IncludeInStats       bool      `json:"include_in_stats"`
	SortOrder            int       `json:"sort_order"`
	Status               string    `json:"status"`
	Note                 string    `json:"note"`
	Deleted              bool      `json:"deleted"`
	CreatedAt            time.Time `json:"created_at"`
	UpdatedAt            time.Time `json:"updated_at"`
}

type BudgetGroupView struct {
	BudgetGroup
	Items []BudgetGroupItem `json:"items"`
}

type BudgetMonthOverride struct {
	ID        int64     `json:"id"`
	GroupID   int64     `json:"group_id"`
	ItemID    int64     `json:"item_id"`
	PeriodKey string    `json:"period_key"`
	Amount    string    `json:"amount"`
	Note      string    `json:"note"`
	CreatedBy string    `json:"created_by,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type BudgetPlanItem struct {
	ItemID               int64  `json:"item_id"`
	CategoryID           *int64 `json:"category_id,omitempty"`
	CategoryName         string `json:"category_name"`
	Name                 string `json:"name"`
	DefaultMonthlyAmount string `json:"default_monthly_amount"`
	OverrideAmount       string `json:"override_amount,omitempty"`
	HasOverride          bool   `json:"has_override"`
	Rollover             bool   `json:"rollover"`
	RolloverCarryIn      string `json:"rollover_carry_in"`
	EffectiveBudget      string `json:"effective_budget"`
	Spent                string `json:"spent"`
	Remaining            string `json:"remaining"`
	UsagePercent         string `json:"usage_percent"`
	Exceeded             bool   `json:"exceeded"`
}

type BudgetGroupPlanResp struct {
	GroupID        int64            `json:"group_id"`
	GroupName      string           `json:"group_name"`
	PeriodKey      string           `json:"period_key"`
	Currency       string           `json:"currency"`
	TotalBudget    string           `json:"total_budget"`
	TotalSpent     string           `json:"total_spent"`
	TotalRemaining string           `json:"total_remaining"`
	Items          []BudgetPlanItem `json:"items"`
}

type CreateBudgetGroupReq struct {
	SubjectID       *int64 `json:"subject_id"`
	Name            string `json:"name" binding:"required,max=128"`
	Currency        string `json:"currency"`
	RolloverDefault *bool  `json:"rollover_default"`
	Status          string `json:"status"`
	Note            string `json:"note"`
}

type UpdateBudgetGroupReq struct {
	SubjectID       *int64  `json:"subject_id"`
	Name            *string `json:"name"`
	Currency        *string `json:"currency"`
	RolloverDefault *bool   `json:"rollover_default"`
	Status          *string `json:"status"`
	Note            *string `json:"note"`
}

type BudgetGroupItemReq struct {
	CategoryID           *int64 `json:"category_id"`
	Name                 string `json:"name"`
	DefaultMonthlyAmount string `json:"default_monthly_amount"`
	Rollover             *bool  `json:"rollover"`
	IncludeInStats       *bool  `json:"include_in_stats"`
	SortOrder            int    `json:"sort_order"`
	Status               string `json:"status"`
	Note                 string `json:"note"`
}

type ReplaceBudgetGroupItemsReq struct {
	Items []BudgetGroupItemReq `json:"items" binding:"required"`
}

type BudgetOverrideItemReq struct {
	ItemID int64  `json:"item_id"`
	Amount string `json:"amount"`
	Note   string `json:"note"`
}

type ReplaceBudgetMonthOverridesReq struct {
	Items []BudgetOverrideItemReq `json:"items" binding:"required"`
}

type CopyBudgetMonthReq struct {
	FromPeriodKey string `json:"from_period_key" binding:"required"`
	ToPeriodKey   string `json:"to_period_key" binding:"required"`
}

type CopyBudgetMonthResp struct {
	FromPeriodKey string               `json:"from_period_key"`
	ToPeriodKey   string               `json:"to_period_key"`
	Copied        int                  `json:"copied"`
	Plan          *BudgetGroupPlanResp `json:"plan"`
}

type SpendingInsightsReq struct {
	SubjectID *int64 `form:"subject_id"`
	AsOfMonth string `form:"as_of_month"`
	Months    int    `form:"months"`
	TopN      int    `form:"top_n"`
}

type SpendingInsightCategory struct {
	CategoryID          int64    `json:"category_id"`
	CategoryName        string   `json:"category_name"`
	Amount              string   `json:"amount"`
	SharePercent        float64  `json:"share_percent"`
	CurrentMonthAmount  string   `json:"current_month_amount"`
	PreviousMonthAmount string   `json:"previous_month_amount"`
	ChangePercent       *float64 `json:"change_percent,omitempty"`
}

type SpendingInsightMonth struct {
	Month             string `json:"month"`
	Total             string `json:"total"`
	TopCategory       string `json:"top_category"`
	TopCategoryAmount string `json:"top_category_amount"`
}

type SpendingInsightLargestExpense struct {
	JournalID    int64  `json:"journal_id"`
	OccurredDate string `json:"occurred_date"`
	Vendor       string `json:"vendor"`
	Note         string `json:"note"`
	CategoryName string `json:"category_name"`
	Amount       string `json:"amount"`
}

type SpendingInsightsResp struct {
	AsOfMonth            string                          `json:"as_of_month"`
	FromMonth            string                          `json:"from_month"`
	ToMonth              string                          `json:"to_month"`
	Months               int                             `json:"months"`
	TotalExpense         string                          `json:"total_expense"`
	MonthlyAverage       string                          `json:"monthly_average"`
	CurrentMonthExpense  string                          `json:"current_month_expense"`
	PreviousMonthExpense string                          `json:"previous_month_expense"`
	MoMChangePercent     *float64                        `json:"mom_change_percent,omitempty"`
	TopCategories        []SpendingInsightCategory       `json:"top_categories"`
	MonthlyTrend         []SpendingInsightMonth          `json:"monthly_trend"`
	LargestExpenses      []SpendingInsightLargestExpense `json:"largest_expenses"`
	Highlights           []string                        `json:"highlights"`
}

type budgetMonthExpenseRow struct {
	Month        string
	CategoryID   int64
	CategoryName string
	Amount       string
}

type budgetLargestExpenseRow struct {
	JournalID    int64
	OccurredDate string
	Vendor       string
	Note         string
	CategoryName string
	Amount       string
}
