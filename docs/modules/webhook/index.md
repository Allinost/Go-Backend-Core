# Webhook 公共模块开发文档

## 文档目录

| 文件 | 内容 |
|------|------|
| [01-architecture-overview.md](01-architecture-overview.md) | 模块定位、架构总览、支持类型、核心能力、集成方式 |
| [02-data-model.md](02-data-model.md) | 数据表设计（zzz_webhook_configs / delivery_logs / rate_limits）、Go 模型、DTO |
| [03-api-design.md](03-api-design.md) | 配置管理 API、投递 API、日志查询、统计 |
| [04-module-structure.md](04-module-structure.md) | 模块文件组织、Sender/限流/去重实现、业务模块集成示例 |

## 关键设计决策

1. **公共模块定位**：Webhook 作为公共服务模块，所有业务模块统一通过它发送 Webhook，不自建配置
2. **多类型支持**：内置飞书、钉钉、企微、GitHub、通用 HTTP 五种 Sender，可扩展
3. **安全治理**：敏感字段自动脱敏展示，支持签名/HMAC/BasicAuth 多种鉴权
4. **频率控制**：Redis 滑动窗口限流 + 内容去重，防止重复投递和 Webhook 被封
5. **白名单过滤**：关键词匹配，只有满足条件的消息才投递
6. **模块间集成**：通过 `modules.Get("webhook")` 获取 Service 实例，或通过 EventBus 异步解耦
7. **自动通知路由约定（2026-12-17）**：内部自动通知必须显式指定 `WebhookIDs` 或 `Tags`，禁止空目标广播；`resolveWebhooks` 空 IDs+Tags 仅保留给管理员手动 `/webhook/send` 显式广播。标签常量在 `internal/modules/webhook/routing.go`：`scheduler`、`observability`、`ia` + `price_alert`/`maturity_alert`/`risk_alert`、`shopchecker`。标签匹配当前为 OR 语义，渠道按需配置；完整审计见 `docs/plans/wf-opt-notification-routing-2026-12-17.md`。
8. **页面入口整合**：Webhook 仍为独立基础模块页面，告警事件来源模块（调度/可观测性/IA 等）各自负责生成消息并显式指定路由标签。

## 对 ShopChecker 的影响

- ShopChecker 不再需要 `zzz_shopchecker_channels` 表，改用 `zzz_webhook_configs` + tags
- 商品自定义 Webhook 字段改为存储 `webhook_id` 数组，而非完整 URL
- ShopChecker 的降价通知通过 `webhook.Service.Send()` 实现，复用该模块的限流、重试、日志能力

## 2026-12-21 加固

- Webhook 模块路由统一挂管理员鉴权（uthMW + 全局 RBAC 权限）。
- URL 创建/更新仅允许 http/https、需含 host 且不允许 userinfo；所有 Sender 正确返回 NewRequestWithContext 错误，避免非法 URL 触发子协程 panic。
- 去重占位在发送失败时释放；飞书签名改为官方 body 内 	imestamp+sign（Base64），钉钉支持加签 query；今日统计按本地零点截断。
