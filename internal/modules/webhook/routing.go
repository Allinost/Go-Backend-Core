package webhook

// 自动通知路由标签约定。
// 规则：内部自动告警/提醒必须显式指定 WebhookIDs 或 Tags，禁止依赖空目标广播到全部活跃 Webhook；
// 空 WebhookIDs 且空 Tags 仅保留给管理员在 Webhook 管理接口中显式手动发送。
const (
	// 调度任务最终失败告警（中心调度器）
	TagScheduler = "scheduler"
	// 可观测性告警扫描（财务健康 critical/error + 最近 24h 失败备份）
	TagObservability = "observability"
	// 投资分析（IA）通知：需同时带具体事件标签
	TagIA              = "ia"
	TagIAPriceAlert    = "price_alert"
	TagIAMaturityAlert = "maturity_alert"
	TagIARiskAlert     = "risk_alert"
	// 店铺/比价通知（shopchecker 可使用 shopchecker + notify_type 或商品指定 WebhookIDs）
	TagShopChecker = "shopchecker"
	// 退休规划/个人健康管理未来自动通知预留标签（当前退休不发送自动 Webhook；上线前需显式带事件标签）
	TagRetirement = "retirement"
	TagWellness   = "wellness"
)
