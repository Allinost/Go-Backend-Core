package asset

import (
	"encoding/json"
	"time"
)

const (
	PremiumStatusPending = "pending"
	PremiumStatusPaid    = "paid"
	PremiumStatusOverdue = "overdue"
)

var validPaymentFrequencies = map[string]bool{
	"monthly": true, "quarterly": true, "yearly": true, "once": true,
}
var validPremiumStatuses = map[string]bool{
	PremiumStatusPending: true, PremiumStatusPaid: true, PremiumStatusOverdue: true,
}

// InsurancePolicy 保单。
type InsurancePolicy struct {
	ID                int64           `json:"id"`
	SubjectID         *int64          `json:"subject_id,omitempty"`
	PolicyNo          string          `json:"policy_no"`
	Name              string          `json:"name"`
	Insurer           string          `json:"insurer"`
	PolicyType        string          `json:"policy_type"`
	InsuredName       string          `json:"insured_name"`
	InsuredUserID     *int64          `json:"insured_user_id,omitempty"`
	Beneficiary       string          `json:"beneficiary"`
	CoverageAmount    string          `json:"coverage_amount"`
	PremiumAmount     string          `json:"premium_amount"`
	Currency          string          `json:"currency"`
	PaymentFrequency  string          `json:"payment_frequency"`
	StartDate         *time.Time      `json:"start_date,omitempty"`
	EndDate           *time.Time      `json:"end_date,omitempty"`
	NextPaymentDate   *time.Time      `json:"next_payment_date,omitempty"`
	IncludeInNetWorth bool            `json:"include_in_net_worth"`
	CountMode         string          `json:"count_mode"`
	ReminderDays      int             `json:"reminder_days"`
	Status            string          `json:"status"`
	Note              string          `json:"note"`
	Attachments       json.RawMessage `json:"attachments,omitempty"`
	CreatedBy         string          `json:"created_by"`
	CreatedAt         time.Time       `json:"created_at"`
	UpdatedAt         time.Time       `json:"updated_at"`
	Deleted           bool            `json:"deleted"`
	DeletedAt         *time.Time      `json:"deleted_at,omitempty"`
}

type CreateInsurancePolicyReq struct {
	SubjectID         *int64          `json:"subject_id"`
	PolicyNo          string          `json:"policy_no"`
	Name              string          `json:"name" binding:"required"`
	Insurer           string          `json:"insurer"`
	PolicyType        string          `json:"policy_type"`
	InsuredName       string          `json:"insured_name"`
	InsuredUserID     *int64          `json:"insured_user_id"`
	Beneficiary       string          `json:"beneficiary"`
	CoverageAmount    string          `json:"coverage_amount"`
	PremiumAmount     string          `json:"premium_amount"`
	Currency          string          `json:"currency"`
	PaymentFrequency  string          `json:"payment_frequency"`
	StartDate         string          `json:"start_date"`
	EndDate           string          `json:"end_date"`
	NextPaymentDate   string          `json:"next_payment_date"`
	IncludeInNetWorth bool            `json:"include_in_net_worth"`
	CountMode         string          `json:"count_mode"`
	ReminderDays      int             `json:"reminder_days"`
	Status            string          `json:"status"`
	Note              string          `json:"note"`
	Attachments       json.RawMessage `json:"attachments"`
}

type UpdateInsurancePolicyReq struct {
	SubjectID         *int64          `json:"subject_id"`
	PolicyNo          *string         `json:"policy_no"`
	Name              *string         `json:"name"`
	Insurer           *string         `json:"insurer"`
	PolicyType        *string         `json:"policy_type"`
	InsuredName       *string         `json:"insured_name"`
	InsuredUserID     *int64          `json:"insured_user_id"`
	Beneficiary       *string         `json:"beneficiary"`
	CoverageAmount    *string         `json:"coverage_amount"`
	PremiumAmount     *string         `json:"premium_amount"`
	Currency          *string         `json:"currency"`
	PaymentFrequency  *string         `json:"payment_frequency"`
	StartDate         *string         `json:"start_date"`
	EndDate           *string         `json:"end_date"`
	NextPaymentDate   *string         `json:"next_payment_date"`
	IncludeInNetWorth *bool           `json:"include_in_net_worth"`
	CountMode         *string         `json:"count_mode"`
	ReminderDays      *int            `json:"reminder_days"`
	Status            *string         `json:"status"`
	Note              *string         `json:"note"`
	Attachments       json.RawMessage `json:"attachments"`
}

type ListInsurancePoliciesReq struct {
	SubjectID *int64 `form:"subject_id"`
	Status    string `form:"status"`
	Keyword   string `form:"keyword"`
}

type Insured struct {
	ID       int64  `json:"id"`
	PolicyID int64  `json:"policy_id"`
	Name     string `json:"name"`
	UserID   *int64 `json:"user_id,omitempty"`
	Relation string `json:"relation"`
	Note     string `json:"note"`
}

type AddInsuredReq struct {
	Name     string `json:"name" binding:"required"`
	UserID   *int64 `json:"user_id"`
	Relation string `json:"relation"`
	Note     string `json:"note"`
}

// InsurancePremium 缴费期次。
type InsurancePremium struct {
	ID        int64      `json:"id"`
	PolicyID  int64      `json:"policy_id"`
	PeriodNo  int        `json:"period_no"`
	DueDate   time.Time  `json:"due_date"`
	PaidDate  *time.Time `json:"paid_date,omitempty"`
	Amount    string     `json:"amount"`
	Currency  string     `json:"currency"`
	Status    string     `json:"status"`
	JournalID *int64     `json:"journal_id,omitempty"`
	Note      string     `json:"note"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

type GeneratePremiumsReq struct {
	Count     int    `json:"count"`
	StartDate string `json:"start_date"`
}

type PayPremiumReq struct {
	AccountID        int64  `json:"account_id" binding:"required"`
	ExpenseAccountID int64  `json:"expense_account_id"`
	PaidDate         string `json:"paid_date"`
	Note             string `json:"note"`
}

type ListPremiumsReq struct {
	PolicyID int64  `form:"policy_id"`
	Status   string `form:"status"`
}
