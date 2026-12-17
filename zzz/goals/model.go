package goals

import "time"

const (
	GoalStatusActive   = "active"
	GoalStatusPaused   = "paused"
	GoalStatusArchived = "archived"

	GoalTypeCustom = "custom"

	AccountKindAsset = "asset"
	AccountKindIA    = "ia"
)

var validGoalStatuses = map[string]bool{
	GoalStatusActive: true, GoalStatusPaused: true, GoalStatusArchived: true,
}

var validAccountKinds = map[string]bool{
	AccountKindAsset: true, AccountKindIA: true,
}

// Goal 理财目标，对应 zzz_goal 表。
type Goal struct {
	ID                  int64      `json:"id" db:"id"`
	SubjectID           *int64     `json:"subject_id,omitempty" db:"subject_id"`
	OwnerUserID         int64      `json:"owner_user_id" db:"owner_user_id"`
	Name                string     `json:"name" db:"name"`
	Description         string     `json:"description,omitempty" db:"description"`
	GoalType            string     `json:"goal_type" db:"goal_type"`
	TargetAmount        float64    `json:"target_amount" db:"target_amount"`
	TargetDate          string     `json:"target_date" db:"target_date"`
	Currency            string     `json:"currency" db:"currency"`
	MonthlyContribution float64    `json:"monthly_contribution" db:"monthly_contribution"`
	ConservativeReturn  float64    `json:"conservative_return" db:"conservative_return"`
	BaseReturn          float64    `json:"base_return" db:"base_return"`
	OptimisticReturn    float64    `json:"optimistic_return" db:"optimistic_return"`
	Status              string     `json:"status" db:"status"`
	Note                string     `json:"note,omitempty" db:"note"`
	Deleted             bool       `json:"-" db:"deleted"`
	DeletedAt           *time.Time `json:"-" db:"deleted_at"`
	CreatedBy           string     `json:"created_by,omitempty" db:"created_by"`
	UpdatedBy           string     `json:"updated_by,omitempty" db:"updated_by"`
	CreatedAt           time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at" db:"updated_at"`
}

// GoalAccountShare 目标关联的账户份额。
type GoalAccountShare struct {
	ID              int64     `json:"id,omitempty" db:"id"`
	GoalID          int64     `json:"goal_id" db:"goal_id"`
	AccountKind     string    `json:"account_kind" db:"account_kind"`
	AccountID       string    `json:"account_id" db:"account_id"`
	SharePercent    float64   `json:"share_percent" db:"share_percent"`
	AccountName     string    `json:"account_name,omitempty" db:"-"`
	AccountCurrency string    `json:"account_currency,omitempty" db:"-"`
	CreatedAt       time.Time `json:"created_at,omitempty" db:"created_at"`
	UpdatedAt       time.Time `json:"updated_at,omitempty" db:"updated_at"`
}

// GoalShareValue 单个账户份额的估值明细。
type GoalShareValue struct {
	AccountKind     string  `json:"account_kind"`
	AccountID       string  `json:"account_id"`
	AccountName     string  `json:"account_name"`
	Currency        string  `json:"currency"`
	AccountValueCNY float64 `json:"account_value_cny"`
	SharePercent    float64 `json:"share_percent"`
	AllocatedValue  float64 `json:"allocated_value"`
	MissingRate     bool    `json:"missing_rate,omitempty"`
	Warning         string  `json:"warning,omitempty"`
}

// GoalView 目标详情视图：目标本体 + 账户份额估值 + 进度。
type GoalView struct {
	Goal
	Shares          []GoalAccountShare `json:"shares"`
	ShareBreakdown  []GoalShareValue   `json:"share_breakdown"`
	CurrentValue    float64            `json:"current_value"`
	ProgressPercent float64            `json:"progress_percent"`
	RemainingAmount float64            `json:"remaining_amount"`
	MonthsRemaining int                `json:"months_remaining"`
	Warnings        []string           `json:"warnings,omitempty"`
}

// GoalSharesResp 目标账户份额与估值明细响应。
type GoalSharesResp struct {
	Items        []GoalAccountShare `json:"items"`
	Breakdown    []GoalShareValue   `json:"breakdown"`
	CurrentValue float64            `json:"current_value"`
	Warnings     []string           `json:"warnings,omitempty"`
}

// GoalSummary 目标列表汇总。
type GoalSummary struct {
	Goals                  int     `json:"goals"`
	Active                 int     `json:"active"`
	Achieved               int     `json:"achieved"`
	TotalTargetAmount      float64 `json:"total_target_amount"`
	TotalCurrentValue      float64 `json:"total_current_value"`
	OverallProgressPercent float64 `json:"overall_progress_percent"`
}

// GoalListResp 目标分页列表响应。
type GoalListResp struct {
	Items    []GoalView  `json:"items"`
	HasMore  bool        `json:"has_more"`
	Total    int         `json:"total"`
	Page     int         `json:"page"`
	PageSize int         `json:"page_size"`
	Summary  GoalSummary `json:"summary"`
}

// CreateGoalReq 创建理财目标请求。
type CreateGoalReq struct {
	SubjectID           *int64   `json:"subject_id"`
	Name                string   `json:"name" binding:"required,max=120"`
	Description         string   `json:"description"`
	GoalType            string   `json:"goal_type"`
	TargetAmount        float64  `json:"target_amount" binding:"required,gt=0"`
	TargetDate          string   `json:"target_date" binding:"required"`
	Currency            string   `json:"currency"`
	MonthlyContribution float64  `json:"monthly_contribution"`
	ConservativeReturn  *float64 `json:"conservative_return"`
	BaseReturn          *float64 `json:"base_return"`
	OptimisticReturn    *float64 `json:"optimistic_return"`
	Status              string   `json:"status"`
	Note                string   `json:"note"`
}

// UpdateGoalReq 更新理财目标请求（字段缺省不修改）。
type UpdateGoalReq struct {
	SubjectID           *int64   `json:"subject_id"`
	Name                *string  `json:"name"`
	Description         *string  `json:"description"`
	GoalType            *string  `json:"goal_type"`
	TargetAmount        *float64 `json:"target_amount"`
	TargetDate          *string  `json:"target_date"`
	Currency            *string  `json:"currency"`
	MonthlyContribution *float64 `json:"monthly_contribution"`
	ConservativeReturn  *float64 `json:"conservative_return"`
	BaseReturn          *float64 `json:"base_return"`
	OptimisticReturn    *float64 `json:"optimistic_return"`
	Status              *string  `json:"status"`
	Note                *string  `json:"note"`
}

// ListGoalsReq 目标列表请求。
type ListGoalsReq struct {
	Page      int    `form:"page"`
	PageSize  int    `form:"page_size"`
	SubjectID *int64 `form:"subject_id"`
	Status    string `form:"status"`
	Keyword   string `form:"keyword"`
}

func (r *ListGoalsReq) Normalize() {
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

func (r *ListGoalsReq) Offset() int { return (r.Page - 1) * r.PageSize }

// GoalShareItem 账户份额输入项。
type GoalShareItem struct {
	AccountKind  string  `json:"account_kind"`
	AccountID    string  `json:"account_id"`
	SharePercent float64 `json:"share_percent"`
}

// ReplaceSharesReq 全量替换某目标的账户份额。
type ReplaceSharesReq struct {
	Items []GoalShareItem `json:"items" binding:"required"`
}

// ProjectionScenario 单情景投影结果。
type ProjectionScenario struct {
	Name              string  `json:"name"`
	AnnualReturn      float64 `json:"annual_return"`
	MonthlyRate       float64 `json:"monthly_rate"`
	FutureValue       float64 `json:"future_value"`
	Gap               float64 `json:"gap"`
	OnTrack           bool    `json:"on_track"`
	TargetReachedDate string  `json:"target_reached_date,omitempty"`
}

// ProjectionMilestone 目标进度里程碑。
type ProjectionMilestone struct {
	Percent       float64 `json:"percent"`
	Label         string  `json:"label"`
	TargetValue   float64 `json:"target_value"`
	Achieved      bool    `json:"achieved"`
	ProjectedDate string  `json:"projected_date,omitempty"`
	MonthsFromNow *int    `json:"months_from_now,omitempty"`
}

// ProjectionPoint 月度投影点（包含三情景）。
type ProjectionPoint struct {
	Month        int     `json:"month"`
	Date         string  `json:"date"`
	Conservative float64 `json:"conservative"`
	Base         float64 `json:"base"`
	Optimistic   float64 `json:"optimistic"`
}

// GoalProjection 目标储蓄投影响应。
type GoalProjection struct {
	GoalID                      int64                 `json:"goal_id"`
	AsOf                        string                `json:"as_of"`
	CurrentValue                float64               `json:"current_value"`
	TargetAmount                float64               `json:"target_amount"`
	ProgressPercent             float64               `json:"progress_percent"`
	MonthsRemaining             int                   `json:"months_remaining"`
	HorizonMonths               int                   `json:"horizon_months"`
	RequiredMonthlyContribution float64               `json:"required_monthly_contribution"`
	Scenarios                   []ProjectionScenario  `json:"scenarios"`
	Milestones                  []ProjectionMilestone `json:"milestones"`
	Curve                       []ProjectionPoint     `json:"curve"`
	Warnings                    []string              `json:"warnings,omitempty"`
}
