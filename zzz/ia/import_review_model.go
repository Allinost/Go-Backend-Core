package ia

import "time"

const (
	ImportBatchPendingReview = "pending_review"
	ImportBatchCompleted     = "completed"

	ImportRowNeedsReview = "needs_review"
	ImportRowImported    = "imported"
	ImportRowDuplicate   = "duplicate"
	ImportRowConfirmed   = "confirmed"
	ImportRowIgnored     = "ignored"
)

// ImportBatch 一次导入的批次与统计。
type ImportBatch struct {
	ID                int64     `json:"id"`
	AccountID         string    `json:"account_id"`
	Source            string    `json:"source"`
	Filename          string    `json:"filename,omitempty"`
	Status            string    `json:"status"`
	AutoCreate        bool      `json:"auto_create"`
	DefaultType       string    `json:"default_type,omitempty"`
	TotalRows         int       `json:"total_rows"`
	ImportedRows      int       `json:"imported_rows"`
	DuplicateRows     int       `json:"duplicate_rows"`
	PendingReviewRows int       `json:"pending_review_rows"`
	ConfirmedRows     int       `json:"confirmed_rows"`
	IgnoredRows       int       `json:"ignored_rows"`
	CreatedBy         string    `json:"created_by,omitempty"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

// ImportReviewRow 导入行原始数据、解析结果与复核状态。
type ImportReviewRow struct {
	ID            int64                 `json:"id"`
	BatchID       int64                 `json:"batch_id"`
	LineNo        int                   `json:"line_no"`
	Status        string                `json:"status"`
	RawRow        map[string]any        `json:"raw_row"`
	RawLine       string                `json:"raw_line,omitempty"`
	Parsed        ImportTransactionItem `json:"parsed"`
	Warnings      []string              `json:"warnings"`
	Errors        []string              `json:"errors"`
	TransactionID int64                 `json:"transaction_id,omitempty"`
	AssetID       string                `json:"asset_id,omitempty"`
	ReviewedBy    string                `json:"reviewed_by,omitempty"`
	ReviewedAt    *time.Time            `json:"reviewed_at,omitempty"`
	ReviewNote    string                `json:"review_note,omitempty"`
	CreatedAt     time.Time             `json:"created_at"`
	UpdatedAt     time.Time             `json:"updated_at"`
}

type ListImportBatchesReq struct {
	Status    string `form:"status"`
	AccountID string `form:"account_id"`
	Page      int    `form:"page"`
	PageSize  int    `form:"page_size"`
}

func (r *ListImportBatchesReq) Normalize() {
	if r.Page < 1 {
		r.Page = 1
	}
	if r.PageSize < 1 || r.PageSize > 100 {
		r.PageSize = 20
	}
}

func (r *ListImportBatchesReq) Offset() int { return (r.Page - 1) * r.PageSize }

type ImportBatchListResp struct {
	Items    []ImportBatch `json:"items"`
	HasMore  bool          `json:"has_more"`
	Total    int           `json:"total"`
	Page     int           `json:"page"`
	PageSize int           `json:"page_size"`
}

type ListImportReviewRowsReq struct {
	BatchID   int64  `form:"batch_id"`
	Status    string `form:"status"`
	AccountID string `form:"account_id"`
	Page      int    `form:"page"`
	PageSize  int    `form:"page_size"`
}

func (r *ListImportReviewRowsReq) Normalize() {
	if r.Page < 1 {
		r.Page = 1
	}
	if r.PageSize < 1 || r.PageSize > 100 {
		r.PageSize = 20
	}
}

func (r *ListImportReviewRowsReq) Offset() int { return (r.Page - 1) * r.PageSize }

type ImportReviewRowListResp struct {
	Items    []ImportReviewRow `json:"items"`
	HasMore  bool              `json:"has_more"`
	Total    int               `json:"total"`
	Page     int               `json:"page"`
	PageSize int               `json:"page_size"`
}

type ImportReviewConfirmReq struct {
	Note string `json:"note"`
}

type ImportReviewIgnoreReq struct {
	Note string `json:"note"`
}

// ImportReviewActionResp 复核操作结果（包含最新行与批次统计）。
type ImportReviewActionResp struct {
	Row   ImportReviewRow `json:"row"`
	Batch ImportBatch     `json:"batch"`
}

// BatchImportReviewReq 批量确认/忽略导入待复核行请求。
type BatchImportReviewReq struct {
	IDs    []int64 `json:"ids"`
	Action string  `json:"action"`
	Note   string  `json:"note"`
}

// BatchImportReviewItem 批量复核单行结果。
type BatchImportReviewItem struct {
	ID      int64            `json:"id"`
	OK      bool             `json:"ok"`
	Status  string           `json:"status,omitempty"`
	Message string           `json:"message,omitempty"`
	Row     *ImportReviewRow `json:"row,omitempty"`
}

// BatchImportReviewResp 批量复核汇总（单行失败不影响其他行）。
type BatchImportReviewResp struct {
	Action    string                  `json:"action"`
	Total     int                     `json:"total"`
	Succeeded int                     `json:"succeeded"`
	Failed    int                     `json:"failed"`
	Items     []BatchImportReviewItem `json:"items"`
}
