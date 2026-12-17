package rebalance

import (
	"encoding/json"
	"time"

	"github.com/Allinost/go-backend-core/internal/pkg/dataquality"
)

const (
	ProfileStatusActive   = "active"
	ProfileStatusPaused   = "paused"
	ProfileStatusArchived = "archived"
)

var validProfileStatuses = map[string]bool{
	ProfileStatusActive: true, ProfileStatusPaused: true, ProfileStatusArchived: true,
}

type Profile struct {
	ID                    int64      `json:"id" db:"id"`
	SubjectID             *int64     `json:"subject_id,omitempty" db:"subject_id"`
	OwnerUserID           int64      `json:"owner_user_id" db:"owner_user_id"`
	Name                  string     `json:"name" db:"name"`
	Currency              string     `json:"currency" db:"currency"`
	DriftThresholdPercent float64    `json:"drift_threshold_percent" db:"drift_threshold_percent"`
	Status                string     `json:"status" db:"status"`
	Note                  string     `json:"note,omitempty" db:"note"`
	Deleted               bool       `json:"-" db:"deleted"`
	DeletedAt             *time.Time `json:"-" db:"deleted_at"`
	CreatedBy             string     `json:"created_by,omitempty" db:"created_by"`
	UpdatedBy             string     `json:"updated_by,omitempty" db:"updated_by"`
	CreatedAt             time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt             time.Time  `json:"updated_at" db:"updated_at"`
}

type Target struct {
	ID               int64     `json:"id" db:"id"`
	ProfileID        int64     `json:"profile_id" db:"profile_id"`
	AssetClass       string    `json:"asset_class" db:"asset_class"`
	TargetPercent    float64   `json:"target_percent" db:"target_percent"`
	TolerancePercent float64   `json:"tolerance_percent" db:"tolerance_percent"`
	CreatedAt        time.Time `json:"created_at" db:"created_at"`
	UpdatedAt        time.Time `json:"updated_at" db:"updated_at"`
}

type ProfileView struct {
	Profile
	Targets []Target `json:"targets"`
}

type TargetListResp struct {
	Items []Target `json:"items"`
}

type ListProfilesReq struct {
	Page      int    `form:"page"`
	PageSize  int    `form:"page_size"`
	SubjectID *int64 `form:"subject_id"`
	Status    string `form:"status"`
	Keyword   string `form:"keyword"`
}

func (r *ListProfilesReq) Normalize() {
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

func (r *ListProfilesReq) Offset() int { return (r.Page - 1) * r.PageSize }

type ProfileListResp struct {
	Items    []ProfileView `json:"items"`
	HasMore  bool          `json:"has_more"`
	Total    int           `json:"total"`
	Page     int           `json:"page"`
	PageSize int           `json:"page_size"`
}

type CreateProfileReq struct {
	SubjectID             *int64   `json:"subject_id"`
	Name                  string   `json:"name" binding:"required,max=120"`
	Currency              string   `json:"currency"`
	DriftThresholdPercent *float64 `json:"drift_threshold_percent"`
	Status                string   `json:"status"`
	Note                  string   `json:"note"`
}

type UpdateProfileReq struct {
	SubjectID             *int64   `json:"subject_id"`
	Name                  *string  `json:"name"`
	Currency              *string  `json:"currency"`
	DriftThresholdPercent *float64 `json:"drift_threshold_percent"`
	Status                *string  `json:"status"`
	Note                  *string  `json:"note"`
}

type TargetItem struct {
	AssetClass       string  `json:"asset_class"`
	TargetPercent    float64 `json:"target_percent"`
	TolerancePercent float64 `json:"tolerance_percent"`
}

type ReplaceTargetsReq struct {
	Items []TargetItem `json:"items" binding:"required"`
}

// WorksheetRow 单个资产分类的再平衡工作表行。
type WorksheetRow struct {
	AssetClass         string  `json:"asset_class"`
	CurrentValueCNY    float64 `json:"current_value_cny"`
	CurrentPercent     float64 `json:"current_percent"`
	TargetPercent      float64 `json:"target_percent"`
	DeviationPercent   float64 `json:"deviation_percent"`
	TolerancePercent   float64 `json:"tolerance_percent"`
	Breach             bool    `json:"breach"`
	DifferenceValueCNY float64 `json:"difference_value_cny"`
	Action             string  `json:"action"` // buy / sell / hold
	TradeAmountCNY     float64 `json:"trade_amount_cny"`
}

// WorksheetResp 再平衡工作表计算结果。
type WorksheetResp struct {
	ProfileID             int64                               `json:"profile_id"`
	ProfileName           string                              `json:"profile_name"`
	AsOf                  string                              `json:"as_of"`
	Currency              string                              `json:"currency"`
	DriftThresholdPercent float64                             `json:"drift_threshold_percent"`
	TotalValueCNY         float64                             `json:"total_value_cny"`
	Rows                  []WorksheetRow                      `json:"rows"`
	Metrics               map[string]dataquality.MetricResult `json:"metrics,omitempty"`
	DataQuality           string                              `json:"data_quality,omitempty"`
	Warnings              []string                            `json:"warnings,omitempty"`
	Method                string                              `json:"method,omitempty"`
}

// Draft 再平衡工作表草案。
type Draft struct {
	ID          int64           `json:"id"`
	ProfileID   int64           `json:"profile_id"`
	OwnerUserID int64           `json:"owner_user_id"`
	Name        string          `json:"name"`
	AsOf        string          `json:"as_of"`
	Payload     json.RawMessage `json:"payload"`
	CreatedBy   string          `json:"created_by,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
}

type DraftListResp struct {
	Items []Draft `json:"items"`
}

type CreateDraftReq struct {
	Name string `json:"name" binding:"required,max=120"`
	AsOf string `json:"as_of"`
}

// 工作表内部聚合输入行（仅包内使用）。
type worksheetAssetAccount struct {
	ID              int64
	Name            string
	AccountType     string
	Currency        string
	LiquidityClass  string
	AssetClass      string
	IAAccountID     string
	Balance         float64
	IncludeInAssets bool
}

type worksheetAssetItem struct {
	Name            string
	ItemType        string
	Currency        string
	AssetClass      string
	Amount          float64
	Balance         float64
	IncludeInAssets bool
}

type worksheetIAHolding struct {
	AccountID  string
	Currency   string
	AssetClass string
	AssetType  string
	Value      float64
}

type worksheetIACash struct {
	AccountID string
	Currency  string
	Balance   float64
}

type worksheetInput struct {
	Profile    *Profile
	Targets    []Target
	AsOf       time.Time
	Accounts   []worksheetAssetAccount
	Items      []worksheetAssetItem
	AssetFx    map[string]float64
	IAExists   map[string]bool
	IAHoldings []worksheetIAHolding
	IACash     []worksheetIACash
	IAFx       map[string]float64
}
