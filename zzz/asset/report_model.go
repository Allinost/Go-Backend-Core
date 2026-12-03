package asset

import (
	"encoding/json"
	"time"
)

// ReportMonth 月度收支。
type ReportMonth struct {
	Month   string `json:"month"`
	Income  string `json:"income"`
	Expense string `json:"expense"`
	Net     string `json:"net"`
}

// ReportCategory 分类收支。
type ReportCategory struct {
	CategoryID   int64  `json:"category_id"`
	CategoryName string `json:"category_name"`
	EntryType    string `json:"entry_type"`
	Amount       string `json:"amount"`
}

// AnnualReport 年度报表。
type AnnualReport struct {
	Year       int              `json:"year"`
	SubjectID  *int64           `json:"subject_id,omitempty"`
	Income     string           `json:"income"`
	Expense    string           `json:"expense"`
	Net        string           `json:"net"`
	Months     []ReportMonth    `json:"months"`
	Categories []ReportCategory `json:"categories"`
}

// TaxRow 税务导出行。
type TaxRow struct {
	OccurredAt time.Time `json:"occurred_at"`
	EntryType  string    `json:"entry_type"`
	Category   string    `json:"category"`
	Vendor     string    `json:"vendor"`
	AmountCNY  string    `json:"amount_cny"`
	Currency   string    `json:"currency"`
	Source     string    `json:"source"`
	Note       string    `json:"note"`
}

// FinanceArchive 年度归档记录。
type FinanceArchive struct {
	ID        int64           `json:"id"`
	Year      int             `json:"year"`
	SubjectID *int64          `json:"subject_id,omitempty"`
	Scope     string          `json:"scope"`
	Summary   json.RawMessage `json:"summary,omitempty"`
	RowCount  int             `json:"row_count"`
	CreatedBy string          `json:"created_by"`
	CreatedAt time.Time       `json:"created_at"`
}

type AnnualReportReq struct {
	Year      int    `form:"year"`
	SubjectID *int64 `form:"subject_id"`
}

type ArchiveReportReq struct {
	Year      int    `json:"year"`
	SubjectID *int64 `json:"subject_id"`
}
