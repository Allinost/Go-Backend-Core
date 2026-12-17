package observability

import "time"

type FinanceHealthSummary struct {
	Critical  int `json:"critical"`
	Error     int `json:"error"`
	Warning   int `json:"warning"`
	Info      int `json:"info"`
	Total     int `json:"total"`
	Open      int `json:"open"`
	Dismissed int `json:"dismissed"`
}

type FinanceHealthSnapshot struct {
	Available  bool                 `json:"available"`
	Categories []string             `json:"categories,omitempty"`
	Summary    FinanceHealthSummary `json:"summary"`
}

type SchedulerSnapshot struct {
	TasksActive int `json:"tasks_active"`
	TasksPaused int `json:"tasks_paused"`
	LogsSuccess int `json:"logs_success_24h"`
	LogsFailed  int `json:"logs_failed_24h"`
	LogsTimeout int `json:"logs_timeout_24h"`
	LogsRunning int `json:"logs_running"`
}

type FailedBackupJob struct {
	ID         int64      `json:"id"`
	Type       string     `json:"type"`
	Error      string     `json:"error"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
}

type BackupSnapshot struct {
	Pending      int               `json:"pending"`
	Running      int               `json:"running"`
	Success      int               `json:"success"`
	Failed       int               `json:"failed"`
	RecentFailed []FailedBackupJob `json:"recent_failed"`
}

type ImportReviewSnapshot struct {
	NeedsReviewRows int `json:"needs_review_rows"`
	Batches         int `json:"batches"`
}

type AlertSnapshot struct {
	TrackedKeys int        `json:"tracked_keys"`
	Sent24h     int        `json:"sent_24h"`
	LastSentAt  *time.Time `json:"last_sent_at,omitempty"`
}

type Snapshot struct {
	GeneratedAt   string                `json:"generated_at"`
	Status        string                `json:"status"`
	FinanceHealth FinanceHealthSnapshot `json:"finance_health"`
	Scheduler     SchedulerSnapshot     `json:"scheduler"`
	Backups       BackupSnapshot        `json:"backups"`
	ImportReview  ImportReviewSnapshot  `json:"import_review"`
	Alerts        AlertSnapshot         `json:"alerts"`
	Warnings      []string              `json:"warnings,omitempty"`
}

type AlertState struct {
	ID          int64      `json:"id"`
	AlertKey    string     `json:"alert_key"`
	DataHash    string     `json:"data_hash"`
	Severity    string     `json:"severity"`
	Title       string     `json:"title"`
	Message     string     `json:"message"`
	WebhookSent bool       `json:"webhook_sent"`
	Attempts    int        `json:"attempts"`
	LastError   string     `json:"last_error,omitempty"`
	LastSentAt  *time.Time `json:"last_sent_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

type AlertScanResult struct {
	Scanned         int      `json:"scanned"`
	AlertsSent      int      `json:"alerts_sent"`
	Skipped         int      `json:"skipped"`
	Failed          int      `json:"failed"`
	NoWebhookTarget bool     `json:"no_webhook_target"`
	Errors          []string `json:"errors,omitempty"`
}
