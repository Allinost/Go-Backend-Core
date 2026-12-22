package financehealth

import "time"

const (
	SeverityCritical = "critical"
	SeverityError    = "error"
	SeverityWarning  = "warning"
	SeverityInfo     = "info"

	CategoryLedger      = "ledger"
	CategoryAccounts    = "accounts"
	CategoryFX          = "fx"
	CategoryInvestments = "investments"
	CategoryFood        = "food"
	CategoryInsurance   = "insurance"
	CategoryRetirement  = "retirement"
	CategoryWellness    = "wellness"
	CategoryGoals       = "goals"
	CategoryRebalance   = "rebalance"
	CategoryBudget      = "budget"
	CategoryScheduler   = "scheduler"
	CategoryAuth        = "auth"
)

// FixAction 健康 finding 对应的安全自动修复动作。
type FixAction struct {
	ID     string         `json:"id"`
	Label  string         `json:"label"`
	Params map[string]any `json:"params,omitempty"`
}

// Finding 单条财务健康检查结果。
type Finding struct {
	ID          string     `json:"id"`
	Key         string     `json:"key"`
	Code        string     `json:"code"`
	Severity    string     `json:"severity"`
	Category    string     `json:"category"`
	EntityType  string     `json:"entity_type"`
	EntityID    string     `json:"entity_id"`
	EntityName  string     `json:"entity_name,omitempty"`
	Message     string     `json:"message"`
	Detail      string     `json:"detail,omitempty"`
	FixAction   *FixAction `json:"fix_action,omitempty"`
	NavigateTo  string     `json:"navigate_to,omitempty"`
	DataHash    string     `json:"data_hash"`
	Dismissed   bool       `json:"dismissed"`
	DismissedBy string     `json:"dismissed_by,omitempty"`
	DismissedAt *time.Time `json:"dismissed_at,omitempty"`
	DismissNote string     `json:"dismiss_note,omitempty"`
}

// HealthSummary 健康检查汇总。
type HealthSummary struct {
	Critical  int `json:"critical"`
	Error     int `json:"error"`
	Warning   int `json:"warning"`
	Info      int `json:"info"`
	Total     int `json:"total"`
	Open      int `json:"open"`
	Dismissed int `json:"dismissed"`
}

// CheckResponse 健康检查完整响应。
type CheckResponse struct {
	CheckedAt  time.Time     `json:"checked_at"`
	DurationMS int64         `json:"duration_ms"`
	Categories []string      `json:"categories"`
	Findings   []Finding     `json:"findings"`
	Summary    HealthSummary `json:"summary"`
}

// Dismissal 已忽略 finding 记录。
type Dismissal struct {
	ID          int64     `json:"id"`
	FindingKey  string    `json:"finding_key"`
	DataHash    string    `json:"data_hash"`
	ScopeKey    string    `json:"scope_key"`
	Code        string    `json:"code"`
	EntityType  string    `json:"entity_type"`
	EntityID    string    `json:"entity_id"`
	Note        string    `json:"note"`
	DismissedBy string    `json:"dismissed_by"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// DismissReq 忽略 finding 请求。
type DismissReq struct {
	Key      string `json:"key" binding:"required"`
	DataHash string `json:"data_hash" binding:"required"`
	Note     string `json:"note"`
}

// FixReq 自动修复请求。
type FixReq struct {
	Key      string `json:"key" binding:"required"`
	DataHash string `json:"data_hash" binding:"required"`
	Action   string `json:"action" binding:"required"`
}

// FixResult 自动修复结果。
type FixResult struct {
	Action  string `json:"action"`
	Status  string `json:"status"`
	Message string `json:"message"`
	LogID   int64  `json:"log_id"`
}

// RunReq 检查运行参数。
type RunReq struct {
	Category string `form:"category" json:"category"`
}
