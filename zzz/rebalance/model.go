package rebalance

import "time"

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
