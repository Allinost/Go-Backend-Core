# WF-OPT Webhook 通知路由专题与审计（2026-12-17）

> 关联提交：后端 `2c9e98c`。问题背景：用户反馈“有些资产告警消息发错了 Webhook（发了所有 Webhook）”。

## 1. 根因

`internal/modules/webhook/service.go` 的 `resolveWebhooks(ctx, ids, tags)` 语义：

1. `ids` 非空 → 仅按 ID 发送；
2. `ids` 为空且 `tags` 非空 → 按标签（OR 匹配任一标签）发送活跃 Webhook；
3. `ids` 与 `tags` 都为空 → **查询全部活跃 Webhook 并广播**。

本轮审计发现 `zzz/ia` 的 3 处自动通知调用 `s.webhook.Send(ctx, &webhook.SendReq{Source,Title,Content,MsgType})` 未设置 `Tags`/`WebhookIDs`，命中第 3 条，导致价格告警、投资到期提醒、风险巡检提醒广播到所有活跃 Webhook。

## 2. 修复内容

- 新增 `internal/modules/webhook/routing.go` 常量，集中定义标签约定：
  - `TagScheduler = "scheduler"`
  - `TagObservability = "observability"`
  - `TagIA = "ia"`、`TagIAPriceAlert = "price_alert"`、`TagIAMaturityAlert = "maturity_alert"`、`TagIARiskAlert = "risk_alert"`
  - `TagShopChecker = "shopchecker"`（既有事件标签如 `price_drop`、`login_expired` 保留）
  - 预留 `TagRetirement = "retirement"`、`TagWellness = "wellness"`（2026-12-18 落入 `routing.go`；当前退休/健康暂不发送自动通知，未来必须显式带事件标签）
- `zzz/ia/alerts_import.go`、`zzz/ia/tasks.go`：改为构造带 `Tags` 的请求：
  - 价格告警：`Tags: ["ia","price_alert"]`，`Source=zzz-ia`
  - 到期提醒：`Tags: ["ia","maturity_alert"]`，`Source=zzz-ia`
  - 风险巡检：`Tags: ["ia","risk_alert"]`，`Source=zzz-ia`
- `zzz/observability/service.go`、`internal/services/scheduler/alert.go`：改用常量（行为不变，标签仍为 `observability` / `scheduler`）。
- 新增 `TestIAAlertSendReqTags` 验证三类请求的 Tags/Source/Content。
- 未改变管理员手动 `POST /webhook/send` 语义：管理员在无目标时可显式广播（人工主动行为）；文档明确内部自动通知禁止依赖空目标。

## 3. 全仓内部发送调用点审计

| 调用点 | 目标方式 | 标签/ID | 结论 |
|---|---|---|---|
| `internal/services/scheduler/alert.go` | Tags | `scheduler` | 已改为常量，不会广播 |
| `zzz/observability/service.go` | Tags | `observability` | 已改为常量，不会广播 |
| `zzz/ia/tasks.go`（到期提醒） | Tags | `ia` + `maturity_alert` | 本轮修复 |
| `zzz/ia/alerts_import.go`（价格告警） | Tags | `ia` + `price_alert` | 本轮修复 |
| `zzz/ia/alerts_import.go`（风险巡检） | Tags | `ia` + `risk_alert` | 本轮修复 |
| `zzz/login3rd/service.go`（2 处） | `WebhookIDs` | 平台配置/通知账户的 WebhookIDs | 有 ID 时仅按 ID；未配置时不发送/走既有逻辑 |
| `zzz/shopchecker/service.go`（价格通知/登录失效） | 商品 `CustomWebhookIDs` 或 Tags | `shopchecker` + `notifyType`，登录失效为 `shopchecker`+`login_expired` | 不会空目标广播 |
| `internal/modules/webhook/handler.go`（管理接口 Send/TestSend） | 管理员手动 | 可空（全量活跃，仅手动广播） / 指定 ID | 保留管理语义 |

> 注意：`FindByTags` 当前是 **OR** 语义（`tags @> tag1 OR tags @> tag2`）。因此为 Webhook 配置标签时，应按“渠道需要接收哪些消息类型”来配置；例如只接收 IA 价格告警的渠道配置 `["ia","price_alert"]` 即可，若还配置其他标签也会匹配对应消息。不要把无关标签挂到所有渠道。

## 4. 推荐接收渠道标签矩阵

| 事件 | Source | Tags | 建议渠道配置 |
|---|---|---|---|
| 调度任务最终失败告警 | `scheduler` | `["scheduler"]` | 运维值班渠道配置 `scheduler` |
| 可观测性扫描告警（财务健康/失败备份） | `observability` | `["observability"]` | 运维/财务健康渠道配置 `observability` |
| IA 价格止盈止损告警 | `zzz-ia` | `["ia","price_alert"]` | 投资告警渠道配置 `ia`、`price_alert`（可只配其一或都配） |
| IA 投资到期提醒 | `zzz-ia` | `["ia","maturity_alert"]` | 投资提醒渠道配置 `ia`、`maturity_alert` |
| IA 风险巡检提醒 | `zzz-ia` | `["ia","risk_alert"]` | 投资风险渠道配置 `ia`、`risk_alert` |
| ShopChecker 价格/登录失效 | `shopchecker` | `["shopchecker", <notify_type>]` 或商品 WebhookIDs | 商品级或店铺级渠道 |
| Login3rd 平台登录/验证码 | `login3rd` | 配置 `WebhookIDs` | 平台配置指定 Webhook |
| 退休规划提醒（预留，当前未发送） | `zzz-retirement` | 建议 `["retirement", <event>]` | 未来新增标签常量并配置专属渠道；不得空目标广播 |
| 个人健康管理提醒（规划中，当前未发送） | `zzz-wellness` | 建议 `["wellness", <event>]` | 未来新增标签常量并配置专属渠道；不得空目标广播 |

## 5. 验证与后续

- 本地：`go test -short ./internal/modules/webhook ./internal/services/scheduler ./zzz/observability ./zzz/ia` 通过；全仓 `go test -short -p 1 ./...` 与 `go vet ./...` 通过。
- 生产现状（2026-12-18 复核并更新）：既有 `Gogs` 飞书 Webhook（id=`818834cb-dc00-4899-b4f0-d783c5fb6d50`，active）标签已通过生产管理 API 更新为 `["scheduler","observability","ia","price_alert","maturity_alert","risk_alert"]`，并回读确认；未发送测试消息（此前生产 Feishu 出网 DNS 偶发失败），IA 告警路由已有目标标签。未来退休/健康自动提醒上线前使用预留 `retirement`/`wellness` 标签并配置对应渠道。
- 建议在 Webhook 管理页保留标签说明，生产验证使用管理员显式 `POST /webhook/send`（`source=UATPROD-...`）或非真实告警测试，不宣称未配置标签的渠道已收到 IA 告警。
- 2026-12-18 退休重构与健康管理规划补充：退休模块当前不发送自动 Webhook 通知；未来退休/健康（`retirement` / `wellness`）自动提醒上线前必须在 `routing.go` 增加标签常量并显式传 Tags/IDs。财务健康退休分类 finding 沿用 `observability` 现有告警通道，不新增广播。
