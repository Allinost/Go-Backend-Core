# Go-Backend-Core 业务模块 / 基础模块 / 底层能力整体规划（2026-12-17）

> 适用版本：后端 `2c9e98c`（feature-V3）、前端 `65a5f4c`（Go-Frontend-Core）。
> 本文档用于收敛“功能越来越多后模块边界与导航入口混乱”的问题：业务能力按领域融合，基础能力提供统一契约，底层能力只保留一套。新增功能默认先判断是否应融入既有模块，不轻易新增顶层模块/菜单。

## 1. 分层原则

| 层级 | 职责 | 典型模块/目录 | 约束 |
|---|---|---|---|
| 业务模块 | 面向用户价值的领域流程、页面入口、领域表（`zzz_*`） | `zzz/asset`、`zzz/ia`、`zzz/goals`、`zzz/wealth`、`zzz/financehealth`、`zzz/rebalance`、`zzz/marketdata`、`zzz/food`、`zzz/goodser`、`zzz/shopchecker`、`zzz/developmentManager` | 不重复实现认证、调度、Webhook、备份、审计；模块页面收敛到领域主入口 |
| 基础模块 | 跨业务复用的平台能力与运维后台 | `internal/modules/auth`、`auth` RBAC、`settings` 配置中心、`integration`（MCP/OpenClaw/动作目录）、`webhook`、`scheduler`（`internal/services/scheduler`）、`backup`、`migrate`、`ops`（主机台账/系统状态/维护）、`health`、`observability`、`storage`/`servicenav`、`geo`、`goodsercatalog` | 统一权限点、统一审计、统一配置；业务模块通过接口调用，不复制基础设施 |
| 底层能力 | 运行依赖与通用库 | PostgreSQL、Redis（可降级）、RustFS/S3、`pkg/net` HTTP 客户端（重试/熔断）、`internal/pkg/logger`、`tracing`、`eventbus`、`crypto`、`dataquality`、`internal/services/marketdata`（共享行情/FX Provider 包） | 只保留一套实现；业务模块只能通过服务/包复用，不直连外部 HTTP 或自建连接池 |

## 2. 财务域能力归位（本轮已完成）

不再是 7 个平级业务菜单，而是 **2 个业务入口 + 2 个运维入口 + 能力包复用**：

### 2.1 投资分析（`/modules/zzz/ia`）

导航分组（v12）：

| 分组 | 子页签 | 说明 |
|---|---|---|
| 资产与持仓 | 资产总览、持仓列表、账户管理、标的管理、资产配置 | 账户/持仓/标的/配置模型主流程 |
| 决策与洞察 | 买卖建议、选股与指数、价格告警 | 定时快照只读消费 + 告警规则 |
| 交易与成本 | 交易记录、成本批次、资金与费用、定投计划 | 复式成本法/批次/费用/定投 |
| 分析报告 | 收益与风险、交易与费用 | 指标质量契约、归因/回撤/费用报告 |
| 数据与工具 | 汇率、数据与任务 | 数据与任务子页签含：数据导入、导入待复核、任务触发、**市场数据源** |

- `marketdata` 独立页面路由保留重定向，实际能力作为「投资分析 → 数据与任务 → 市场数据源」子页签；其共享 Provider/FX 解析能力在 `internal/services/marketdata`，页面不单独占用顶级菜单。
- 选股（潜力/质量）、指数分析、买卖建议改为**定时任务快照**，前端不再在打开页签/切换条件时调用外部行情接口。

### 2.2 资产管理（`/modules/zzz/asset`）

左侧二级导航按 4 组组织：

| 分组 | 子页签 | 归属能力 |
|---|---|---|
| 总览与规划 | 资产总览、财富总览、财务健康、理财目标、资产再平衡 | 原 `wealth`/`financehealth`/`goals`/`rebalance` 能力，直接嵌入主页面 |
| 账户与资产 | 主体、账户、储值、续费、固定资产、退休 | 资产管理账户/资产/退休模拟 |
| 账务与预算 | 流水、凭证、预算与规则、账单、报表、回收站 | 复式账本、预算组与支出洞察、报表 |
| 保障与提醒 | 保险、提醒 | 保险与提醒规则 |

- `goals`/`wealth`/`financehealth`/`rebalance` 保留独立后端 API 与模块包（便于 MCP/集成与后续独立演进），前端不再作为独立菜单；旧路径统一重定向到 `/modules/zzz/asset?tab=<name>`。

### 2.3 运维入口（平台/多机管理）

| 入口 | 融合能力 | 说明 |
|---|---|---|
| `/ops/hosts` 主机台账 | 多机台账（云服务器/L1/L2 备份机），提供「系统可观测性」「备份与恢复演练」快捷入口 | 多机台账作为运维主索引 |
| `/ops/status` 系统状态 | Tab1 运行状态与依赖（原 `/ops/status`）；Tab2 **可观测性与告警**（原独立 `observability` 页面，`?tab=observability`） | 统一系统状态视图 |
| `/ops/maintenance` 系统维护 | Tab1 维护模式与历史（L1/L2 手动切换）；Tab2 **备份与恢复演练**（原独立 `backup` 页面，`?tab=backup`，仍要求管理员权限） | 维护/恢复演练合并入口 |

- `observability`、`backup` 保留独立后端 API/权限点（`observability.*`、`ops.backup.*`），页面嵌入对应 Tab；旧路径重定向：`/modules/zzz/observability` → `/ops/status?tab=observability`，`/modules/zzz/backup` → `/ops/maintenance?tab=backup`。

## 3. 统一契约与复用点

- **指标质量契约**：`internal/pkg/dataquality` 的 `MetricResult{value,data_quality,warnings,na_reason,as_of,method}`，收益/风险/归因/对账页面统一展示，N/A 必须带原因。
- **共享市场数据包**：`internal/services/marketdata` 提供 `quote.Registry`/FX Provider 注册、健康快照、历史最近可用与传递汇率、GBp/GBX 归一化、手动 FX 优先；`zzz/asset` 与 `zzz/ia` 只消费，不各自新建 Provider。
- **中心调度**：`internal/services/scheduler` 管理所有周期任务；业务模块启动时注册任务（如 `zzz_ia_insight_refresh`、`observability_alert_scan`），任务失败告警统一经 Webhook 标签 `scheduler`。
- **Webhook 统一路由**：`internal/modules/webhook` 负责发送、限流、去重、日志；内部自动通知必须显式指定 `WebhookIDs` 或 `Tags`，禁止空目标广播（详见通知路由专题文档）。
- **备份/恢复演练**：`internal/modules/backup` 复用 `internal/services/migrate` 的 dump/adapter/迁移版本检查，页面只做入口整合，不复制导出实现。
- **权限与审计**：RBAC 权限点按领域命名（`asset.*`、`ia.*`、`goals.*`、`wealth.read`、`rebalance.*`、`finance.health.*`、`observability.*`、`ops.backup.*`、`asset.budget.*`）；前端仅隐藏按钮，后端接口必须校验；写操作保留审计与主体隔离。

## 4. 后续新增功能准入规则（Gate）

新需求进入前先回答：
1. 是否可直接扩展现有业务模块的 Tab/API/动作（优先）？
2. 是否需要新的权限点？若需要，必须同时补齐 RBAC 种子、viewer 只读、审计与 MCP/Integration 动作目录。
3. 是否需要新的数据表？迁移编号顺延（当前已到 `045_ia_insight_snapshot.sql`），禁止改已应用迁移；环境库被仓库外并行迁移占用的编号不要回退或覆盖。
4. 是否使用共享调度/Webhook/配置中心/存储？禁止自建定时器、Webhook 发送逻辑、配置表或对象存储客户端。
5. 是否有前端旧路径兼容？旧路由保留重定向并同步侧边栏配置版本（当前 `CONFIG_VERSION = 12`）。

## 5. 相关文档

- 本轮重构实施与验证记录：[`wf-opt-restructure-and-insight-cache-2026-12-17.md`](wf-opt-restructure-and-insight-cache-2026-12-17.md)
- Webhook 标签路由审计与矩阵：[`wf-opt-notification-routing-2026-12-17.md`](wf-opt-notification-routing-2026-12-17.md)
- 生产更新状态与待办：[`wf-opt-server-network-todo-2026-12-17.md`](wf-opt-server-network-todo-2026-12-17.md)
- 测试矩阵：[`docs/testing/finance-uat/README.md`](../testing/finance-uat/README.md)
