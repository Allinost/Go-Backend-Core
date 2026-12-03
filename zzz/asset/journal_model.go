package asset

import (
	"time"
)

const (
	JournalStatusPosted = "posted"
	JournalStatusVoid   = "void"
)

const (
	JournalTypeIncome   = "income"
	JournalTypeExpense  = "expense"
	JournalTypeTransfer = "transfer"
	JournalTypeRefund   = "refund"
	JournalTypeRevalue  = "revalue"
	JournalTypeFee      = "fee"
	JournalTypeInterest = "interest"
)

var validJournalTypes = map[string]bool{
	JournalTypeIncome: true, JournalTypeExpense: true, JournalTypeTransfer: true, JournalTypeRefund: true,
	JournalTypeRevalue: true, JournalTypeFee: true, JournalTypeInterest: true,
}

// Journal 记账凭证头。
type Journal struct {
	ID         int64      `json:"id"`
	SubjectID  *int64     `json:"subject_id,omitempty"`
	EntryType  string     `json:"entry_type"`
	OccurredAt time.Time  `json:"occurred_at"`
	PostedAt   *time.Time `json:"posted_at,omitempty"`
	CategoryID *int64     `json:"category_id,omitempty"`
	Vendor     string     `json:"vendor"`
	Tags       []string   `json:"tags"`
	Note       string     `json:"note"`
	Source     string     `json:"source"`
	ExternalID string     `json:"external_id"`
	Status     string     `json:"status"`
	VoidedAt   *time.Time `json:"voided_at,omitempty"`
	CreatedBy  string     `json:"created_by"`
	CreatedAt  time.Time  `json:"created_at"`
	Postings   []Posting  `json:"postings,omitempty"`
}

// Posting 记账分录。金额使用字符串，避免 float 精度问题。
type Posting struct {
	ID         int64     `json:"id"`
	JournalID  int64     `json:"journal_id"`
	AccountID  int64     `json:"account_id"`
	Amount     string    `json:"amount"`
	Currency   string    `json:"currency"`
	AmountCNY  string    `json:"amount_cny"`
	CategoryID *int64    `json:"category_id,omitempty"`
	Memo       string    `json:"memo"`
	CreatedAt  time.Time `json:"created_at"`
}

// PostingReq 创建分录请求。
type PostingReq struct {
	AccountID  int64  `json:"account_id" binding:"required"`
	Amount     string `json:"amount" binding:"required"`
	Currency   string `json:"currency"`
	AmountCNY  string `json:"amount_cny"`
	CategoryID *int64 `json:"category_id"`
	Memo       string `json:"memo"`
}

// CreateJournalReq 创建凭证请求。金额全部 string。
type CreateJournalReq struct {
	SubjectID  *int64       `json:"subject_id"`
	EntryType  string       `json:"entry_type" binding:"required"`
	OccurredAt string       `json:"occurred_at"`
	PostedAt   string       `json:"posted_at"`
	CategoryID *int64       `json:"category_id"`
	Vendor     string       `json:"vendor"`
	Tags       []string     `json:"tags"`
	Note       string       `json:"note"`
	Source     string       `json:"source"`
	ExternalID string       `json:"external_id"`
	Postings   []PostingReq `json:"postings" binding:"required"`
}

// CreateTransferReq 账户互转。
type CreateTransferReq struct {
	SubjectID   *int64 `json:"subject_id"`
	FromAccount int64  `json:"from_account_id" binding:"required"`
	ToAccount   int64  `json:"to_account_id" binding:"required"`
	Amount      string `json:"amount" binding:"required"`
	ToAmount    string `json:"to_amount"`
	Currency    string `json:"currency"`
	OccurredAt  string `json:"occurred_at"`
	Note        string `json:"note"`
	Source      string `json:"source"`
	ExternalID  string `json:"external_id"`
}

// RefundReq 退款：按原凭证生成反向分录。
type RefundReq struct {
	OccurredAt string `json:"occurred_at"`
	Note       string `json:"note"`
	Source     string `json:"source"`
	ExternalID string `json:"external_id"`
}

// ListJournalsReq 凭证查询。
type ListJournalsReq struct {
	SubjectID *int64 `form:"subject_id"`
	EntryType string `form:"entry_type"`
	From      string `form:"from"`
	To        string `form:"to"`
	Page      int    `form:"page"`
	PageSize  int    `form:"page_size"`
}

func (r *ListJournalsReq) Normalize() {
	if r.Page < 1 {
		r.Page = 1
	}
	if r.PageSize < 1 || r.PageSize > 100 {
		r.PageSize = 20
	}
}

func (r *ListJournalsReq) Offset() int { return (r.Page - 1) * r.PageSize }

// TrashEntry 回收站条目。
type TrashEntry struct {
	ID           int64     `json:"id"`
	JournalID    int64     `json:"journal_id"`
	Payload      []byte    `json:"-"`
	DeletedBy    string    `json:"deleted_by"`
	DeleteReason string    `json:"delete_reason"`
	DeletedAt    time.Time `json:"deleted_at"`
	PurgeAfter   time.Time `json:"purge_after"`
}

// JournalBillRow 复式账单聚合行。
type JournalBillRow struct {
	EntryType    string
	CategoryID   int64
	CategoryName string
	Source       string
	Amount       string
}
