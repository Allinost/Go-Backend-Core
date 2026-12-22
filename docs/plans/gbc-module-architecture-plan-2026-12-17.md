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

导航分组（2026-12-22 页面整合，11 个导航项）：

| 分组 | 导航项 / 子页签 | 说明 |
|---|---|---|
| 组合总览 | 投资总览、持仓列表、持仓配置 | 当前组合、持仓与目标配置 |
| 交易情况 | 交易情况（交易记录 / 成本批次 / 定投计划 / 资金流水 / 独立费用） | 交易、成本与资金操作记录 |
| 分析报告 | 风险收益（收益曲线 / 收益率 / 风险指标 / 绩效归因）、报告汇总（交易复盘 / 分红报告 / 费用报告） | 指标质量契约、归因/回撤/费用报告 |
| 决策与监控 | 投资机会（买卖建议 / 个股筛选 / 指数分析）、价格告警 | 定时快照只读消费 + 告警规则 |
| 账户与数据 | 账户管理、汇率管理、数据管理（标的资料 / 数据导入 / 导入待复核 / 任务触发 / **市场数据源**） | 基础资料、数据导入复核与市场数据源 |

- 导航与子页签声明集中在 `src/views/modules/zzz/ia/navigation.ts`；所有复合页子页签使用 `ModuleSubTabs` 并经 `?tab=&sub=` 双向同步，旧 `tab=lots/dca/cash-fees/assets/advice/market-tools/screen/import/review/tasks/marketdata/risk/returns` 等深链由 `resolveIaRouteTab` 映射继续兼容。
- 交易记录/成本批次/定投计划/资金流水/独立费用合并为「交易情况」；买卖建议/个股筛选/指数分析合并为「投资机会」；标的资料与数据任务合并为「数据管理」；「资产配置」更名「持仓配置」；「收益与风险」更名「风险收益」；「交易与费用报告」更名「报告汇总」。
- `marketdata` 独立页面路由保留重定向，实际能力作为「投资分析 → 数据与任务 → 市场数据源」子页签；其共享 Provider/FX 解析能力在 `internal/services/marketdata`，页面不单独占用顶级菜单。
- 选股（潜力/质量）、指数分析、买卖建议改为**定时任务快照**，前端不再在打开页签/切换条件时调用外部行情接口。

### 2.2 资产管理（`/modules/zzz/asset`）

左侧二级导航按 5 组 11 项组织（2026-12-22 页面整合；导航声明集中在 `src/views/modules/zzz/asset/navigation.ts`）：

| 分组 | 导航项 / 子页签 | 归属能力 |
|---|---|---|
| 总览与诊断 | 财富总览（综合财富 / 资产总览）、财务健康 | 合并原资产总览与财富总览；IA 对账统一在综合财富页展示 |
| 规划与退休 | 理财目标、资产再平衡（配置模型 / 目标权重 / 再平衡工作表）、退休规划（7 页签） | 原 `goals`/`rebalance`/`retirement`；个人健康已独立为 `/modules/zzz/wellness` |
| 主体与资产 | 账户主体（账户 / 主体，默认账户在左）、资产条目（储值 / 续费 / 固定资产） | 财务账户主体与资产条目 |
| 账务与报表 | 账务管理（收支流水 / 记账凭证 / 凭证回收站）、预算与报表（预算组计划 / 支出洞察 / 预算与分类规则 / 月度账单 / 年度报表） | 复式账本、预算组与报表 |
| 保障与提醒 | 保险、提醒 | 保险与提醒规则 |

- 复合页子页签使用 `ModuleSubTabs` 并经 `?tab=&sub=` 双向同步；切换主 Tab 清理旧 `sub`。概览页与年度报表中的重复 IA 对账已移除，统一在综合财富页展示；旧 `overview/wealth/subjects/accounts/stored/renewal/fixed/ledger/journals/trash/budget/bills/report` 深链由 `resolveAssetRouteTab` 映射兼容。
- `goals`/`wealth`/`financehealth`/`rebalance` 保留独立后端 API 与模块包（便于 MCP/集成与后续独立演进），前端不再作为独立菜单；旧路径统一重定向到 `/modules/zzz/asset?tab=<name>`。

### 2.2.1 退休规划（`zzz/retirement`，2026-12-18）

- 纯引擎 `zzz/retirement/engine` + 业务编排 `zzz/retirement`；资产模块 `zzz/asset/retirement_providers.go` 只做 Provider 适配与路由接线；迁移 `046_retirement_plan.sql` 旧表转换后删除旧表。
- 资产/保险/IA/Goals/账户估值通过消费方接口注入；FinanceHealth 新增 `retirement` 分类检查器；前端为资产管理「退休」Tab（7 页签，viewer 隐藏写按钮）。
- 个人健康管理（`zzz/wellness`）为独立业务模块：前端入口 `/modules/zzz/wellness`（4 个页签：健康档案 / 预算假设 / 健康寿命情景 / 退休事件建议），通过可选 `HealthRetirementRiskProvider` 只读提供医疗/长期照护预算与健康寿命情景，不自动诊断、不擅自修改寿命假设、不阻塞退休模块；旧 `/asset?tab=wellness` 与 `/wellness` 重定向到新模块。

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
3. 是否需要新的数据表？迁移编号顺延（当前已到 `046_retirement_plan.sql`），禁止改已应用迁移；环境库被仓库外并行迁移占用的编号不要回退或覆盖。
4. 是否使用共享调度/Webhook/配置中心/存储？禁止自建定时器、Webhook 发送逻辑、配置表或对象存储客户端。
5. 是否有前端旧路径兼容？旧路由保留重定向并同步侧边栏配置版本（当前 `CONFIG_VERSION = 12`）。

## 5. 跨模块联动矩阵（2026-12-18）

| 来源模块 | 规划消费方 | 共享方式（只读/约束） | 关键边界 |
|---|---|---|---|
| 资产管理（账户/复式账/估值/汇率） | 退休规划、财富总览 | `WealthProvider` / `SpendingProvider` / `AccountValueProvider`（资产模块内部实现，经公开 Service/Repository） | 支出基线取已过账 expense 凭证绝对额按月聚合，排除投资/转账/还款分类；账户估值实折算 CNY，缺失汇率产生 critical gap；退休不写资产账 |
| 保险管理（保单独有仓库） | 退休规划、财务健康 | `InsuranceProvider`：保单保费计划 -> 月/季（拆 4 次）/年/一次性现金流 | 保障额不计退休本金、现金价值不自动计入；月支出已含保费时跳过注入并告警；健康/退休不修改保单 |
| 投资分析（IA 公开 Service） | 退休规划、财务健康 | `InvestmentProvider`：持仓类别配置、集中度、缺行情计数；退休资产关联可引用 IA 账户估值 | 只读持仓与估值，退休不触发交易；缺行情/集中度仅警告或质量降级 |
| 理财目标（Goals） | 退休规划、资产规划 | `GoalsProvider`：目标列表供方案/事件链接；账户份额约束：Goals + 其他退休方案 + 当前方案 ≤100% | 目标独立性保留；份额冲突由退休写入拒绝（409），Goals 侧替换份额也校验；不重复扣减同一目标 |
| 退休规划（retirement） | 财务健康、前端资产管理、MCP/OpenClaw | 新动作 `asset.retirement.*`；`CategoryRetirement` 7 项只读检查 | 旧接口/旧表/旧模型已删除；模拟快照按 `input_hash + engine_version + seed` 复现；生产写入仅 UATPROD- 前缀验收并清理 |
| 个人健康管理（wellness） | 退休规划（可选） | `HealthRetirementRiskProvider`：医疗月预算、长期照护月预算/起始年龄、健康寿命情景、来源与质量 | 只提供规划建议，不自动诊断、不擅自改预期寿命或方案参数；provider 不可用/为空不阻塞退休；敏感数据最小权限与审计 |
| 财务健康中心（financehealth） | 运维可观测性、各业务域 | Finder 注册器与统一 Finding/忽略/修复机制；`retirement` 分类只读检查 | 不自动修改财务假设；忽略按 key+data_hash 失效；敏感项按主体隔离 |
| 通知/Webhook（平台） | 退休/健康规划未来提醒 | 统一内部发送必须指定 `WebhookIDs` 或 `Tags`；规划中退休/健康标签预留 `retirement_*` / `wellness_*`，当前未发送自动通知 | 禁止空目标广播；现有财务健康告警经 `observability` 标签；生产配置标签前不得宣称已送达 |

## 6. 个人健康管理（wellness）业务模块（2026-12-18 规划 / 2026-12-21 实现 / 2026-12-22 前端独立）

> 目标：规划个人健康管理业务域，仅作为财务/退休/保险规划的数据来源与情景输入；本轮不新增业务表、不实现代码。必须与系统健康检查 `internal/modules/health` 与财务健康中心 `zzz/financehealth` 区分。

### 6.1 概念区分

| 名称 | 代码/入口 | 职责 |
|---|---|---|
| 系统健康（health） | `internal/modules/health` | 平台存活/依赖健康检查，运维接口 |
| 财务健康（financehealth） | `zzz/financehealth` | 跨模块财务数据质量 finding/忽略/安全修复，含退休分类只读检查 |
| 个人健康管理（wellness，规划） | 建议 `zzz/wellness` | 个人/家庭健康档案、体检摘要、医疗与长期照护预算、健康寿命情景规划；不做临床诊断与治疗建议 |

### 6.2 业务边界与契约

- 域包：`zzz/wellness`（业务编排 + Repository + Handler）；前端已作为独立业务入口 `/modules/zzz/wellness`（不再占用资产管理 Tab），实施记录见 [wellness-standalone-module-2026-12-22.md](wellness-standalone-module-2026-12-22.md)。
- 与退休规划：退休模块已预留 `retirement.HealthRetirementRiskProvider` 接口（当前 nil）。未来 `zzz/wellness` 通过资产模块适配器实现：
  - `RetirementHealthRisk(ctx, subjectID, scope) (*retirement.HealthRiskProfile, error)`；
  - 字段：`as_of`、`medical_expense_monthly`、`long_term_care_monthly`、`long_term_care_start_age`、`health_span_years`、`data_quality`、`warnings`、来源说明（如存在）；
  - 语义：全部为规划假设/预算建议，允许用户手工覆盖；`provider` 失败或为空时退休 `derive-baseline` 仅返回 warning，不阻塞模拟；禁止根据体检指标自动诊断、自动下调寿命或直接写退休方案/保险单。
  - 退休基线派生中展示为「健康管理适配器（可选）」，采用需用户显式确认，不自动写入。
- 与保险/资产/投资/Goals：健康管理只读展示保险保障/保费缺口与预算建议（不修改保单/账户/目标）；医疗/长期照护预算可导出为退休事件建议或独立预算分类，但写入必须经对应模块 API + 权限 + 审计。
- 权限与审计：新增 `wellness.read/create/update/delete`，`viewer` 仅 read，`editor` 写（除 delete，按现有资产模式）；所有方案/档案按 owner + 财务主体隔离；写操作审计；敏感健康数据最小化存储，可考虑字段加密/脱敏展示与导出审计。
- 数据模型（M1 建议，未建表）：`zzz_wellness_profile`（主体/owner、出生年/性别可选、基础保障与备注）、`zzz_wellness_budget`（医疗/长期照护月预算、起始年龄、通胀/增长假设、数据质量与来源）、`zzz_wellness_scenario`（健康寿命情景、活动/失能持续时间假设、启用状态）、可选 `zzz_wellness_checkup_summary`（仅保存用户确认后的摘要指标与时间，不保存原始影像/病历正文；附件走既有文件引用）。金额使用固定精度/NUMERIC，日期 `YYYY-MM`/`YYYY-MM-DD` 参数化。
- 通知路由：未来 wellness/retirement 自动提醒必须使用 `internal/modules/webhook/routing.go` 常量并携带标签（如 `wellness`、`retirement` + 事件标签），禁止空目标广播；当前不新增通知发送逻辑。

### 6.3 分期计划

| 阶段 | 范围 | 验收 |
|---|---|---|
| M0 规划与契约（本轮） | 本文档 + `HealthRetirementRiskProvider` 接口预留 + 联动矩阵/通知路由预留 | 退休模块 provider 可选、nil 不阻塞；契约评审通过 |
| M1 基础档案与预算（2026-12-18 已实现） | `zzz/wellness` CRUD、owner/主体隔离、权限/审计、医疗/长期照护预算与情景、迁移 `048_wellness.sql`、前端只读「个人健康」Tab | 单测 + PG 测试（`TestWellnessCRUDIsolationAuditAndHealthRiskPostgres`）；`wellness.*` RBAC；生产用 UATPROD- 前缀并清理；详情见 `docs/modules/wellness/index.md` |
| M2 退休风险适配（2026-12-18 已实现） | `zzz/asset/wellness_adapter.go` 接入 `SetProviders(..., healthProvider)`，`derive-baseline` 展示可选健康风险；用户显式采用才写退休事件 | `TestWellnessAdapterFeedsRetirementBaselineWithoutAutoModifyPostgres` 覆盖 provider 可用/不可用及不自动修改寿命/方案；不自动修改寿命假设 |
| M3 跨模块洞察（2026-12-21 本机实现，PG 待网络恢复） | 财务健康新增 wellness 分类建议（只读）、保险保障缺口参考、预算/事件手工采用联动 | 不自动诊断；不突破各模块写入权限；文档/测试矩阵更新；实现见 `docs/modules/wellness/index.md` 4.1 与 `zzz/financehealth/wellness_checks.go`、`GET /zzz-wellness/profiles/:id/retirement-suggestions` |
| M4 前端独立业务模块（2026-12-22 本地部署） | 前端 `/modules/zzz/wellness` 独立页面、侧边栏「个人健康」、4 页签、概览卡片、档案搜索/切换、建议起始月；资产页移除 Tab 并重定向旧链接；财务健康 navigate_to 改 `/wellness` | `npm run typecheck`/`build` 通过；本地真实页面与 API 预览数据验证；生产待部署；详情见 `docs/plans/wellness-standalone-module-2026-12-22.md` |

## 7. 相关文档

- 本轮重构实施与验证记录：[`wf-opt-restructure-and-insight-cache-2026-12-17.md`](wf-opt-restructure-and-insight-cache-2026-12-17.md)
- Webhook 标签路由审计与矩阵：[`wf-opt-notification-routing-2026-12-17.md`](wf-opt-notification-routing-2026-12-17.md)
- 生产更新状态与待办：[`wf-opt-server-network-todo-2026-12-17.md`](wf-opt-server-network-todo-2026-12-17.md)
- 测试矩阵：[`docs/testing/finance-uat/README.md`](../testing/finance-uat/README.md)

## 8. 2026-12-21 模块融合落位（资产 / 运维宿主）

- **资产宿主 `zzz/asset`**：`zzz/goals`、`zzz/wealth`、`zzz/rebalance`、`zzz/financehealth` 与 `zzz/retirement` 一起由资产模块统一初始化、权限播种、集成动作注册与路由挂载；`cmd/server/main.go` 不再注册 5 个独立顶层模块。
  - 路由统一：`/api/v1/zzz-asset/goals/*`、`/api/v1/zzz-asset/wealth/overview`、`/api/v1/zzz-asset/rebalance/*`、`/api/v1/zzz-asset/financehealth/*`、`/api/v1/zzz-asset/retirement/*`；旧顶层路由已移除（无双轨）。
  - 前端资产页「资产总览 / 规划与退休」等 Tab 融合总览/财富/财务健康/目标/再平衡/退休规划；个人健康已独立为 `/modules/zzz/wellness`（2026-12-22）。旧 `goals/wealth/financehealth/rebalance` 页面路由仅重定向到资产页 `?tab=`，不重复注册。
  - Swagger 已补全 goals/wealth/rebalance/financehealth 32 个路由注释并重建。
- **运维宿主 `internal/modules/ops`**：`zzz/observability` 作为 ops 子域挂载于 `/api/v1/ops/observability/*`（旧 `/api/v1/zzz-observability/*` 已移除），权限播种、2 个集成动作与 `observability_alert_scan` 调度任务由 ops 统一注册；状态聚合通过资产宿主导出的 `GetFinanceHealthService` 动态读取财务健康服务，避免反向模块依赖。
- **契约一致性**：MCP 动作名称保持不变；注册表实测共 145 个动作（含 `integration.ping`；asset 46 / goodser 20 / ia 18 / food 14 / wellness 14 / rebalance 8 / goals 7 / backup 5 / calendar 5 / financehealth 4 / observability 2 / wealth 1 / integration 1）；RBAC 权限点保持 `goals.*`、`wealth.read`、`rebalance.*`、`finance.health.*`、`observability.*` 不变，已有授权无需迁移；数据库迁移编号不变。
- **前端融合打磨**：资产导航将退休规划移入「总览与规划」，统一副标题；`embeddedTabs` 纳入退休规划；备份页面与 `backup` API 增加导出加密口令与加密标记展示；美食店铺增加标签管理弹窗与 `merchant-tags` API 封装。
