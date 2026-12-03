package asset

import (
	"encoding/json"
	"time"
)

const (
	ReminderKindCreditBill  = "credit_card_bill"
	ReminderKindCreditRepay = "credit_card_repay"
	ReminderKindBudget      = "budget_overrun"
	ReminderKindInsurance   = "insurance_premium"
)

const (
	ReminderStatusOpen = "open"
	ReminderStatusRead = "read"
)

// Reminder 财务提醒。
type Reminder struct {
	ID        int64           `json:"id"`
	Kind      string          `json:"kind"`
	SubjectID *int64          `json:"subject_id,omitempty"`
	RefType   string          `json:"ref_type"`
	RefID     *int64          `json:"ref_id,omitempty"`
	Title     string          `json:"title"`
	Content   string          `json:"content"`
	DueDate   *time.Time      `json:"due_date,omitempty"`
	Priority  int             `json:"priority"`
	Status    string          `json:"status"`
	Channel   string          `json:"channel"`
	DedupKey  string          `json:"dedup_key"`
	Payload   json.RawMessage `json:"payload,omitempty"`
	ReadAt    *time.Time      `json:"read_at,omitempty"`
	CreatedAt time.Time       `json:"created_at"`
}

type ListRemindersReq struct {
	Status string `form:"status"`
	Kind   string `form:"kind"`
	Limit  int    `form:"limit"`
}

type ReminderScanResult struct {
	Created int `json:"created"`
	Skipped int `json:"skipped"`
}
