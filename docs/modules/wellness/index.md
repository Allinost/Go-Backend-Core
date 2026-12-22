# 个人健康管理（wellness）

> 模块：`zzz/wellness`（`Name() = "zzz-wellness"`，路由前缀 `/api/v1/zzz-wellness`）
> 迁移：`migrations/postgres/048_wellness.sql`
> 权限：`wellness.read / wellness.create / wellness.update / wellness.delete`
> 前端入口：`/modules/zzz/wellness`（独立业务模块，`src/views/modules/zzz/wellness/index.vue`；侧边栏「个人健康」，`CONFIG_VERSION = 13`）
> 消费方：`zzz/asset/wellness_adapter.go` 适配 `retirement.HealthRetirementRiskProvider`

## 1. 定位与边界

- 与系统健康检查 `internal/modules/health`、财务健康中心 `zzz/financehealth` 独立；本模块只保存个人健康规划所需的最小化信息与预算/健康寿命情景假设。
- 不做临床诊断、治疗建议或自动风险下调；不保存病历/影像原文；不自动修改退休方案、预期寿命、保险单、账户或目标。
- 健康预算/情景通过资产模块适配器只读提供给退休规划 `derive-baseline`（`HealthRisk` + `health_management` 数据源），仅作可选规划建议，用户显式确认后再通过退休/资产 API 写入。
- 不发送自动 Webhook；未来提醒使用 `internal/modules/webhook/routing.go` 的预留标签 `wellness`/`retirement` 并显式指定目标或标签。

## 2. 数据模型（迁移 048）

| 表 | 说明 |
|---|---|
| `zzz_wellness_profile` | 健康档案：主体/owner、名称、出生年（可选）、性别（可选）、基础保障备注、备注、软删除与审计字段 |
| `zzz_wellness_budget` | 医疗/长期照护预算：医疗月预算、长期照护月预算、长期照护起始年龄（0=未指定）、医疗/长期照护通胀率、基准日、数据质量（`user_confirmed`/`estimated`/`unverified`）、来源、备注 |
| `zzz_wellness_scenario` | 健康寿命情景：名称、健康寿命年限、失能/照护持续年数、启用、默认、备注 |

金额使用退休引擎固定精度 `engine.Money`（`NUMERIC(20,4)`，JSON 字符串固定 4 位小数）；收益/通胀率边界使用小数并校验范围；日期为 `YYYY-MM-DD`（请求可传 `YYYY-MM` 归一为首日）。写操作记录审计资源 `wellness_profile`/`wellness_budget`/`wellness_scenario`。

## 3. API

前缀 `/api/v1/zzz-wellness`，全部需 BearerAuth；`viewer` 仅有 `wellness.read`，`editor` 拥有全部权限，`delete` 仍按现有资产模式由 RBAC 控制。

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/profiles?page=&page_size=&subject_id=&keyword=` | wellness.read | 档案列表（owner + 财务主体成员隔离；管理员全量） |
| POST | `/profiles` | wellness.create | 创建档案 |
| GET | `/profiles/:id` | wellness.read | 档案详情 |
| GET | `/profiles/:id/retirement-suggestions?start_month=YYYY-MM` | wellness.read | 只读生成医疗/长期照护退休现金流事件建议（`start_month` 默认当前月）；不自动写入退休方案 |
| PUT | `/profiles/:id` | wellness.update | 更新档案 |
| DELETE | `/profiles/:id` | wellness.delete | 软删除档案并级联软删除预算/情景 |
| GET | `/budgets?profile_id=&subject_id=&page=&page_size=` | wellness.read | 预算列表（按基准日/更新时间倒序） |
| POST/GET/PUT/DELETE | `/budgets`、`/budgets/:id` | wellness.create/read/update/delete | 预算 CRUD |
| GET | `/scenarios?profile_id=&subject_id=&page=&page_size=` | wellness.read | 情景列表（默认优先） |
| POST/GET/PUT/DELETE | `/scenarios`、`/scenarios/:id` | wellness.create/read/update/delete | 情景 CRUD；设置 `is_default=true` 时自动清除同档案其他默认 |

业务错误使用稳定错误码并映射 HTTP：`wellness.profile_not_found`/`budget_not_found`/`scenario_not_found`/`subject_not_found` → 404，`profile_forbidden`/`subject_forbidden` → 403，参数校验错误统一 400。Swagger 注释已随 `api/swagger` 重新生成。

### 3.1 OpenClaw / MCP 集成动作（2026-12-21 同步）

`zzz/wellness/integration_actions.go` 已注册 14 个动作到 `integration` 动作网关，MCP 工具名将 `.` 转为 `_`：

- 只读（`owner:read`）：`wellness_profiles_list`、`wellness_profile_get`、`wellness_budgets_list`、`wellness_scenarios_list`、`wellness_retirement_suggestions`
- 写入（`owner:write`，`Mutating=true`）：`wellness_profile_create/update/delete`、`wellness_budget_create/update/delete`、`wellness_scenario_create/update/delete`
- 财务健康 `finance.health.findings` 可传 `category=wellness` 读取 M3 只读检查；`finance.health.dismissals/dismiss/fix` 继续处理 finding。
- 动作目录详见 [集成 MCP 文档](../integration/mcp.md) 与 [wfo-tools](../integration/wfo-tools.md)；生产部署后通过 `GET /api/v1/integration/actions` 或 MCP `tools/list` 复核动作数量（原 110 + wellness 14 + calendar 5 + food 标签 4，预计 133）。

## 4. 退休规划适配（M2）

- `wellness.Service.RetirementHealthRisk(ctx, subjectID, scope)` 聚合当前用户可访问档案中最新预算（按 `as_of DESC, updated_at DESC`）与同档案默认/最新启用情景，返回固定精度医疗/长期照护月预算、起始年龄、健康寿命年限、失重持续年数、来源、质量与警告；无数据返回 `(nil, nil)`。
- `zzz/asset/wellness_adapter.go` 的 `wellnessHealthProvider` 将摘要映射为 `retirement.HealthRiskProfile`：`data_quality` `user_confirmed → good`，`estimated/unverified → partial`，`source` 保留 `wellness:<来源>`；`asset.Module.Init` 通过 `SetProviders(..., healthProvider)` 注入。
- `derive-baseline` 展示 `health_risk` 与 `health_management` 数据源，仅输出规划建议/warning，不修改退休方案参数、预期寿命、阶段或事件；provider 报错时仅记录 warning 不阻塞基线/模拟。

## 4.1 退休事件建议与跨模块洞察（M3）

- `GET /profiles/:id/retirement-suggestions?start_month=YYYY-MM`（`wellness.read`，仅 owner/主体成员/管理员）读取该档案最新预算与默认启用情景，只读返回 `suggested_events`：
  - 医疗月预算 >0 → `event_type=medical`、`frequency=monthly`、起始月 `start_month`、增长率为医疗通胀率（可显式设为 0，退休引擎对 medical/long_term_care 事件按固定不增长处理）；
  - 长期照护月预算 >0 → `event_type=long_term_care`、起始月优先按 `出生年 + 长护起始年龄` 的 1 月保守估算（因档案仅有出生年，会附带 warning 提示人工确认具体月份），缺出生年回退 `start_month` 并给出 warning；
  - 返回来源/数据质量/健康寿命年限/照护持续年数/警告与免责声明；不写任何退休方案/事件/寿命假设，不修改档案/预算。
  - 手工采用仍须用户显式确认后调用退休 API `PUT /zzz-asset/retirement/plans/:id/events`（需 `asset.retirement.update`）并接受退休模块校验；退休页 `RetirementTab.vue` 提供「采用健康建议」弹窗：选择档案→读取只读建议→逐条勾选/全选未重复→「加入事件草稿」，仅修改本地草稿，仍需点击「保存事件」才落库；重复事件按类型/名称/起始月/金额去重并标记「已存在」，弹窗展示来源/质量/警告/免责声明。
- `zzz/financehealth` 新增只读分类 `wellness`（见 [财务健康中心](../financehealth/index.md)）：
  - `wellness.profile_incomplete`：档案缺预算或缺启用情景；
  - `wellness.budget_unconfirmed`：最新预算未由用户确认或医疗/长期照护月预算均为 0；
  - `wellness.insurance_coverage_gap`：有正预算且绑定主体的档案缺少有效 CNY 保险保障记录（仅规划参考，不代表实际理赔/临床结论，不自动修改保单）。
- 上述检查按 owner + 主体成员隔离，不自动诊断、不自动写入任何业务数据；PG 用例 `TestFinanceHealthWellnessCheckersPostgres`、`TestWellnessRetirementSuggestionsPostgres` 已编写，待生产/家庭服务器网络恢复后执行。

## 5. 前端

`Go-Frontend-Core/src/views/modules/zzz/wellness/index.vue` 为独立业务模块页面（2026-12-22 从资产管理 Tab 迁出，原 `asset/components/WellnessTab.vue` 已删除），路由 `/modules/zzz/wellness`，侧边栏「业务模块 → 个人健康」直接进入；`/wellness` 重定向到新模块，旧 `/modules/zzz/asset?tab=wellness&sub=<tab>` 与 `/asset?tab=wellness&sub=<tab>` 由路由守卫重定向到 `/modules/zzz/wellness?tab=<tab>`。

- 页面按 4 个子页签组织（`?tab=profiles|budgets|scenarios|suggestions`，刷新/深链保持，兼容旧 `?sub=`）：健康档案 / 预算假设 / 健康寿命情景 / 退休事件建议；顶部显示模块概览卡片（档案数、当前档案年龄/性别、当前档案医疗/长期照护月预算与质量、健康寿命情景启用数/默认情景）。
- 健康档案列表、创建/编辑/删除（软删除提示级联预算/情景），支持关键词搜索（`keyword`），出生年、性别、基础保障备注与备注；不保存病历/影像原文。点击档案「查看明细」自动切换到预算假设并加载该档案明细。
- 非档案页签顶部展示当前档案摘要与切换下拉；未选择档案时预算/情景/建议页签显示返回档案提示。
- 选中档案的医疗/长期照护预算列表与创建/编辑/删除，金额按字符串提交固定精度，支持基准日、数据质量、来源、通胀率与照护起始年龄。
- 健康寿命情景列表与创建/编辑/删除，支持启用、设为默认（后端保证同档案默认互斥）。
- 权限控制：`viewer` 等只读用户隐藏新建/编辑/删除按钮并显示「只读视图」标签；写接口仍强制 RBAC 403；`src/api/wellness.ts` 提供完整 CRUD 类型与函数。
- 「退休事件建议（只读）」子页签展示医疗/长期照护建议事件、起始月、金额、频率、增长率、警告与免责声明，支持选择建议起始月重新读取，并提供前往退休规划「资产与事件」页签手工采用的链接（退休方案事件页提供「采用健康建议」显式勾选向导，加入草稿后仍需保存事件确认；不自动写入）；旧后端无建议接口时自动降级为暂无建议，不影响档案/预算/情景展示。
- 跨模块入口：财务健康页面分类标签保留 `wellness`，`/asset?tab=wellness`、`/wellness`、`/modules/zzz/wellness` 统一映射到 `/modules/zzz/wellness`；后端 3 个 wellness finding 的 `navigate_to` 为 `/wellness`；退休规划健康建议弹窗空态提供个人健康模块直达链接。不修改 NKUI。
- 独立模块实施与本地部署记录见 [wellness-standalone-module-2026-12-22.md](../../plans/wellness-standalone-module-2026-12-22.md)。

## 6. 验证

- 单测：`zzz/wellness/wellness_test.go`（档案/预算/情景校验、默认值、权限种子、退休事件建议构造/起始月校验）。
- PG：`TestWellnessCRUDIsolationAuditAndHealthRiskPostgres`（72s 级全量迁移临时 schema：CRUD、owner/主体成员/外部用户隔离、默认情景互斥、级联删除、审计记录、健康风险摘要与质量映射）通过。
- PG：`TestWellnessAdapterFeedsRetirementBaselineWithoutAutoModifyPostgres`（真实 PG 迁移；adapter 无数据返回 nil、有数据注入退休 derive-baseline、不自动修改方案/事件/寿命；provider 报错不阻塞并产生 warning）通过。
- 回归：`go build ./...`、`go vet ./...`、`go test -short ./...`、前端 `npm run typecheck`、`npm run build`。
- 2026-12-22 独立模块验证：前端 `npm run typecheck`/`npm run build`（1646 modules，17.43s）通过；后端 `go build ./...`、`go test -short ./zzz/financehealth ./zzz/wellness` 与带本地 PG 的 `TestFinanceHealthWellnessCheckersPostgres` 通过；本地独立页面 `?tab=profiles|budgets|scenarios|suggestions`、统计卡片、档案搜索/切换、预览数据 CRUD、退休建议读取与旧链接重定向均验证通过，控制台错误 0。
- 2026-12-21 小修：长期照护建议保留 1 月保守估算并补充 warning；显式 0 通胀率保留在建议事件 `growth_rate=0`，退休引擎对 `medical`/`long_term_care` 事件将 0 视为固定不增长（其他事件仍默认随基准通胀）。新增单测断言。
- 生产/验收写入仅使用 `UATPROD-` 前缀测试数据并经 API 清理。
