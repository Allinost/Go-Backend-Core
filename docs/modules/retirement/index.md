# 退休规划（retirement）

> 代码：纯引擎 `zzz/retirement/engine`，业务包 `zzz/retirement`，资产适配 `zzz/asset/retirement_providers.go`
> 路由前缀：`/api/v1/zzz-asset/retirement`（由资产模块挂载；领域逻辑不依赖 Gin/SQL 聚合）
> 迁移：`migrations/postgres/046_retirement_plan.sql`
> 权限：`asset.retirement.read / create / update / delete`
> 前端：`Go-Frontend-Core` `src/views/modules/zzz/asset/components/RetirementTab.vue`（资产管理 → 退休，7 个页签）

---

## 1. 定位与边界

退休规划是资产管理的规划子域，完整替换旧 `zzz_asset_retirement_plan` 单表/简单曲线模型：

- 不再保留旧接口、旧模型或双轨逻辑；`POST /zzz-asset/retirement/simulate` 旧接口已删除，旧 MCP 动作名称由新契约直接替换。
- 纯引擎与业务编排分离：`engine` 只做月度现金流、多情景、蒙特卡洛与敏感性；业务包负责 CRUD、权限/主体隔离、份额校验、Provider 编排、快照、导出与审计；资产模块只提供 Provider 适配和路由接线。
- 资产/投资/保险/Goals 数据通过消费方定义接口注入，不复制别家仓储实现；健康管理模块通过可选 `HealthRetirementRiskProvider` 接入：`zzz/asset/wellness_adapter.go` 适配 `zzz/wellness`（M2），无数据/provider 报错不阻塞基线/模拟，仅作建议不自动写入（见 [个人健康管理](../wellness/index.md)）。
- 金额核心使用 `int64` 固定精度 `1e-4`（每单位 = 0.0001 元）+ `math/bits` 128 位中间计算；收益率/比例边界转 `1e-9` 固定因子；JSON 金额字符串固定 4 位小数，不使用 `float64` 做核心金额加减/提款。
- 日期采用 `YYYY-MM`（月份）或 `YYYY-MM-DD`，输入输出参数化，不在业务代码散落硬编码规则。
- 旧方案迁移：046 先将旧表数据转换到新模型并写入 `zzz_retirement_migration_report`（记录不可无损映射字段；旧 pension 标记 `unverified`、旧 saving 作为收入-支出、旧 net_worth 作为 manual liquid cash），随后删除旧表。

---

## 2. 数据模型（迁移 046）

| 表 | 说明 |
|---|---|
| `zzz_retirement_plan` | 方案主表：主体/owner、名称/描述、基准日、出生年月、预期寿命、基准币种、目标模式、转轨/完全退休日期、SWR、现金缓冲、基准通胀、住房/子女、月支出已含保费、MC 阈值、提款/再平衡策略、状态、引擎/假设备注、软删除、时间戳 |
| `zzz_retirement_stage` | 阶段与收支：类型、起止月、月工资/副业/生活支出/社保/其他支出、收入增长、支出增长模式、是否需要工作 |
| `zzz_retirement_benefit` | 延迟福利：社保/企业年金/公积金/商业年金；账户余额、缴费/雇主缴费、归属日期/比例、领取日期/年龄、领取方式/金额、增长/指数化/税率、是否计入 FI 本金、来源与数据质量（默认 `unverified`） |
| `zzz_retirement_cashflow_event` | 一次性/周期性现金流事件：方向、频率、起止日期、金额、增长、必要/可选、资金来源、可选 Goals 链接 |
| `zzz_retirement_asset_link` | 资产关联：manual/asset/ia 账户、份额（小数 0–1）、流动性、是否计入退休本金、资产类别、手工估值覆盖、币种；唯一键 `(plan_id, account_kind, account_id, asset_class)` |
| `zzz_retirement_liability` | 负债：余额、月供、利率、到期月 |
| `zzz_retirement_scenario` | 情景假设：代码/名称、资产类别收益、通胀、收入折扣、支出倍数、市场冲击/时点/恢复期、overrides、内置标记 |
| `zzz_retirement_simulation_run` | 模拟快照：情景、引擎版本、`input_hash`、假设 hash、输入/来源/结果摘要 JSONB、创建人/时间 |
| `zzz_retirement_migration_report` | 旧方案一次性转换报告 |

关键约束：

- 同一方案资产份额：AssetLink 份额 ≤ 100%；同一账户在 Goals + 其他退休方案 + 当前方案合计 ≤ 100%（冲突返回 409 / `ErrShareExceeded`）。
- 方案/子资源按 owner 与财务主体隔离；非授权用户不可见且不可读写；删除为软删除。
- 子资源批量替换与主方案更新均在写操作后写审计；`simulate(save_run=true)` 需要 `asset.retirement.update`。

---

## 3. 引擎契约（`zzz/retirement/engine`）

### 3.1 模块

- `money.go`：固定精度金额、`MulFactor`/`MulDiv`/`RealValue`；half-up 舍入（已修复整数除法余数为 0 时因 `d/2=0` 误进位的问题）。
- `model.go`：完整 Input/Stage/Benefit/CashflowEvent/AssetLink/Liability/Scenario/结果 DTO；`InputHash` 仅哈希归一化后的稳定业务输入：排除 `DataSources`/`DataGaps`（含 AsOf/告警等易变元数据）、MC paths/seed 等模拟选项与派生标记 `SimplifiedReturnModel`，日期统一为年月口径；故可复现键为 `input_hash + engine_version + seed`，同一业务输入下不同 paths/seed、数据源 AsOf 变化都不会导致 run 误判 stale。
- `defaults.go`：集中默认值（SWR 0.03、通胀 0.03、现金缓冲 18 月、MC 10000 paths、默认资产类别收益/波动/相关矩阵、内置保守/基准/乐观/压力情景）。
- `schedule.go`：按月预计算现金流；阶段日期精确到月；福利可按日期或年龄领取、归属比例；月/季/年/一次性；利息/负债月供；事件 once/monthly/yearly；`separate_goal` 不扣退休本金；压力冲击按整个资产类别（默认 `equity`，可 `all`）并支持恢复期。`living`/`medical`/`long_term_care` 事件的 `growth_rate` 显式给出（0 表示固定不增长），其他事件 `growth_rate=0` 保持默认随基准通胀增长。
- `engine.go`：确定性月度引擎与多情景；FI 门槛拆分 `swr_target` / `bridge_target` / `cash_buffer_target` / `one_off_reserve` / `total_fi_target` / `gap` / `funded_ratio` / `locked` 单列；名义与不变价；风险门禁；敏感性；里程碑。
- `montecarlo.go`：资产类别期望收益/波动/相关矩阵；Cholesky 校验（非方阵/不对称/对角线非 1/非半正定返回明确错误）；固定 seed；有界 worker（≤8）；context cancel；成功率、耗尽年龄分布、退休资产/期末资产 P10/P50/P90、最大回撤分位；固定“成功率不构成保证”提示。

### 3.2 默认假设

| 项目 | 默认 |
|---|---|
| 预期寿命 | 90 岁 |
| SWR | 0.03 |
| 通胀 | 0.03 |
| 现金缓冲 | 18 个月 |
| MC paths / seed | 10000 / 20261217 |
| MC 成功率阈值 | 0.90 |
| 收益假设 | cash 1.5%、fixed_income 3%、equity 6%、real_estate 3%、other 4% |
| 波动假设 | cash 1%、fixed_income 4%、equity 18%、real_estate 8%、other 10% |
| 内置情景 | 保守 / 基准 / 乐观 / 压力（退休时权益 -40%、收入归零、支出 +20%） |

---

## 4. API

前缀：`/api/v1/zzz-asset/retirement`

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/plans?subject_id=&status=` | read | 方案列表（按 owner/主体隔离） |
| POST | `/plans` | create | 创建方案，可同时写 stages/benefits/events/asset_links/liabilities/scenarios |
| GET | `/plans/:id` | read | 方案详情与子资源 |
| PUT | `/plans/:id` | update | 更新方案参数 |
| DELETE | `/plans/:id` | delete | 软删除方案与子资源（审计） |
| PUT | `/plans/:id/stages` | update | 批量替换阶段 |
| PUT | `/plans/:id/benefits` | update | 批量替换延迟福利 |
| PUT | `/plans/:id/events` | update | 批量替换现金流事件 |
| PUT | `/plans/:id/asset-links` | update | 批量替换资产关联（份额校验） |
| PUT | `/plans/:id/liabilities` | update | 批量替换负债 |
| PUT | `/plans/:id/scenarios` | update | 批量替换情景 |
| POST | `/plans/:id/derive-baseline?months=6\|12\|24` | read | 只读派生数据基线：财富/账本支出中位数/保险缴费/IA 配置/Goals/可选健康风险；不自动写入 |
| POST | `/plans/:id/simulate` | read；`save_run=true` 需 update | 新契约模拟：月度确定性多情景 + 默认 MC 10000 paths + 敏感性 + 风险门禁；`save_run=true` 保存询证快照；可选 `curve_sampling=monthly\|yearly`、`curve_page`、`curve_page_size`（<=1200）返回 `curve_meta` 与分页月曲线 |
| POST | `/plans/:id/compare` | read | 多情景对比（可按 scenario_codes 过滤；同样支持 `curve_sampling`/`curve_page`/`curve_page_size`） |
| GET | `/plans/:id/runs?limit=` | read | 模拟快照列表；返回 `stale` 标记（当前 InputHash 与快照不一致） |
| GET | `/plans/:id/runs/:run_id` | read | 快照详情（输入/来源/结果摘要） |
| GET | `/plans/:id/export.csv` | read | 月度曲线 CSV（含 engine/assumption 版本） |
| GET | `/plans/:id/export.json` | read | 方案 + 模拟结果 JSON（含 engine/assumption 版本） |

导出与响应均包含 `engine_version` / `assumption_version` 以及可解释的 `warnings`、`data_gaps`、`data_sources`、`assumptions`、`methods`、`risk_gate`、`sensitivity`、`scenario_comparison`。导出复用默认 simulate 的模拟选项（含默认蒙特卡洛与来源 warnings），不会因跳过 MC 导致 `risk_gate.monte_carlo_success` 恒为「未执行」失败，并与 simulate 使用同一风险门禁语义。

MCP/Integration 动作（在 `zzz/asset/integration_actions.go` 注册，名称 `asset.retirement.*`）：

- `asset.retirement.plan.get`（owner:read）
- `asset.retirement.plan.create`（owner:write，mutating，支持 `request_id` 幂等）
- `asset.retirement.baseline.derive`（owner:read）
- `asset.retirement.simulate`（owner:read，新契约 `plan_id` 必填，拒绝旧参数与 `save_run=true`）
- `asset.retirement.compare`（owner:read）

---

## 5. Provider 与联动

资产适配器 `zzz/asset/retirement_providers.go` 实现：

| Provider | 真实来源 | 口径与质量 |
|---|---|---|
| Wealth | `wealth.Service.Overview` + 资产账户/IA 账户公开列表 | FI 流动本金 = 资产流动项 + 投资总市值 CNY；锁定资产 = 非流动资产；负债单列；IA 合并账户不重复计入，账户明细带建议关联；缺失汇率标记 critical gap |
| Spending | 资产复式账本已过账 expense 凭证（费用账户分录） | 按月聚合 `ABS(amount_cny)`，排除投资/转账/还款分类；输出月均/中位数/P75/覆盖月数/主要分类；覆盖不足/无记录告警 |
| Insurance | 保单与缴费计划 | 保障额不计退休本金、现金价值不自动计入；月缴/季缴拆 4 次年缴/年缴/一次性生成保费事件；货币折算 CNY；缺少缴费日期/无法解析保费/缺汇率告警；当月支出已含保费时跳过注入并告警避免重复 |
| Investment | IA 公开 Service 账户/持仓 | 资产类别配置、集中度（按单账户最大持仓近似）、缺行情计数 |
| Goals | `goals.Service.ListGoals` | 返回目标列表供方案事件链接/展示；Goals 服务不可用返回空数组警告 |
| AccountValue | 资产账户/IA 账户估值 + 共享 FX 解析 | 真实余额/估值折算 CNY；缺失汇率返回 MissingFX（业务层转 `missing_fx` critical gap）；账户不存在/ID 非法产生 critical gap；资产账户信用/负债类提示核对余额符号 |
| HealthRisk | 可选 `HealthRetirementRiskProvider`（`zzz/asset/wellness_adapter.go` 接入 `zzz/wellness`） | `wellnessHealthProvider` 读取当前用户可访问健康档案的最新医疗/长期照护预算与健康寿命情景，映射为 `retirement.HealthRiskProfile`（`data_quality` `user_confirmed→good`，`estimated/unverified→partial`，`source=wellness:<来源>`）；不自动诊断、不擅自改寿命/方案/事件，无数据返回 nil，provider 报错仅 warning 不阻塞退休 |

`derive-baseline` 输出 `data_sources`（每项含 source/as_of/data_quality/item_count/warnings/details）、`warnings` 与总体 `data_quality`；对账本基线以中位数为建议生活支出事件，采用动作由前端调用子资源接口写入。

---

## 6. 前端（RetirementTab）

`Go-Frontend-Core/src/views/modules/zzz/asset/components/RetirementTab.vue` 为自包含 7 页签组件，已清理旧 `asset/index.vue` 的退休弹窗/旧 state 与旧 API/类型：

1. 概览：职业转轨/半退休/完全 FI、FI 目标/缺口/达标率/SWR/桥接/一次性准备/锁定资产/MC 成功率、名义与不变价曲线、风险门禁、警告与数据缺口。
2. 方案与数据源：方案参数编辑（SWR/通胀/策略/主体/日期）、保存/删除（按权限）、派生 6/12/24 月基线并按需“采用并写入事件/资产关联”。
3. 阶段与收支：阶段列表增删改与保存（仅 update 权限）。
4. 延迟福利：福利编辑、领取日期/年龄、归属、数据质量标记。
5. 资产与事件：资产关联份额/类别/流动性、事件、负债与保存；事件卡片提供「采用健康建议」弹窗（选择健康档案→只读建议→勾选未重复事件→加入本地草稿→手动保存事件），不自动写入退休方案。
6. 情景对比：情景假设编辑与多情景对比表。
7. 风险与记录：MC 分位/耗尽年龄分布、敏感性排名、方法与假设、模拟快照列表/stale/查看摘要/刷新。

- 支持示例方案填充/空白方案新建；空态可直接进入新建表单并保存。
- viewer 不渲染写按钮（创建/删除/保存参数/阶段/福利/事件/关联/负债/情景/采用基线/保存为快照），后端写接口仍强制校验 403。
- 支持导出 CSV/JSON；写操作成功后自动刷新详情/模拟。
- 响应式适配 390×844 / 1366×768 / 3840×2160，无页面横向溢出。

---

## 7. FinanceHealth 集成

`zzz/financehealth` 新增 `CategoryRetirement = "retirement"`，检查器见 `retirement_checks.go`：

- `retirement.plan_incomplete`（缺阶段为 error，缺转轨/完全退休日期为 warning）
- `retirement.account_missing`（关联资产/IA 账户不存在或已删除，error）
- `retirement.share_exceeded`（退休方案份额 + Goals 份额 >100%，error）
- `retirement.benefit_unconfirmed`（领取日期/年龄缺失、企业年金归属日期缺失、data_quality 未核实，warning）
- `retirement.premium_duplicate_risk`（`expense_includes_insurance=true` 且存在保险缴费事件，warning）
- `retirement.high_swr`（SWR>4% 且预计退休期 >40 年，warning）
- `retirement.spending_baseline_stale`（方案绑定主体近 12 个月已过账支出覆盖 <6 个月或最新支出月份早于上月，warning）
- `retirement.latest_run`（压力情景耗尽 error、风险门禁未通过 warning、快照落后于方案更新为 info；`retirement.simulation_source_stale` info 表示关联财富/账本/保险/IA 源数据更新时间晚于最新快照；同一检查项可返回多条 finding）

非管理员按 owner/主体成员过滤，不自动修改财务假设。

---

## 8. 校验状态（2026-12-18）

- 引擎单测：`go test ./zzz/retirement/engine` 通过（含零收益耗尽月、SWR 3%→2000000、锁定分离、养老金领取月、一次性事件、压力权益冲击、实际金额、校验、hash、MC 可复现/相关矩阵错误/取消，新增 `TestMoneyMulDivExactDivisionAndRounding`）。
- MC 性能：`go test ./zzz/retirement/engine -run TestMonteCarlo10000Paths100YearsPerformance` 通过，10000 paths × 约 100 年（1200 月）约 0.25–0.65s（并行负载下约 1.06s，目标 p95<2s）；benchmark 单次总分配约 55.5MB、约 3 万次分配（目标 <256MB，`BenchmarkMonteCarlo10000Paths100Years`）；新增 `TestMonteCarloConcurrentDeterminism` 4 worker 并发结果一致。
- 确定性性能：`TestSimulatePlan100Years4ScenariosPerformance` 通过，约 100 年 × 4 情景 p95 约 5.9ms（目标 <100ms）；`BenchmarkSimulatePlan100Years4Scenarios` 单次约 4.7ms、约 1.36MB 分配。当前 Windows 本地无 gcc 导致 `-race` 无法运行（`CGO_ENABLED=1` 报 gcc 缺失）；并发一致性与取消测试已由单测覆盖，Linux CI 可执行 `make test-race`。
- 测试矩阵补充（2026-12-18 RET-OPT）：新增 `TestApplyCurveOptionsSamplingAndPagination`/`TestApplyCurveOptionsValidation`（曲线采样/分页/校验）、可选 HealthRiskProvider 注入与失败降级测试（baseline 有/无/报错三种场景）、`TestMonteCarloConcurrentDeterminism` 与确定性 100 年 4 情景性能测试；`go test -race` 受 Windows 本地缺 gcc 阻塞但 `go build ./...`/`go vet ./...`/`go test -short ./...` 通过。
- 后端：`go build ./...`、`go vet ./...`、`go test -short ./...` 通过。
- PG 测试（临时 schema 全量迁移）：`TestRetirementPlanCRUDIsolationSimulateAndRunsPostgres`（72.20s，含健康 Provider 注入/降级）、`TestRetirementShareConflictWithGoalsPostgres`、`TestLegacyRetirementConversionMigrationPostgres`、`TestFinanceHealthRetirementCheckersPostgres`（58.80s，含新增 spending_baseline_stale / simulation_source_stale）、`TestAssetRetirementProvidersPostgres`（60.34s，验证账本支出 SQL/符号/精度、保险年化 7200.0000、USD 汇率折算、缺汇率 MissingFX、Goals 空数组）全部通过。
- Swagger：退休 18 个 handler 已补 `@Router`/模型/`@Security BearerAuth` 注释，并修复 `internal/modules/geo` 过时注释使 `swag init -g cmd/server/docs.go -o api/swagger --parseDependency --parseInternal` 可生成 `api/swagger/{docs.go,swagger.json,swagger.yaml}`（含全部退休路由）。
- 错误处理清理：`service.go` 中 Update/Delete/GetRun/validateSubresources 全部改用 `errors.Is(err, sql.ErrNoRows)`；`handler.go` 移除临时 `errContextCanceled` sentinel，改用 `errors.Is(err, sql.ErrNoRows/context.Canceled/context.DeadlineExceeded)`。
- 本地真实 API 全链路（真实 asset providers，`UATPROD-RETIRE-*` 前缀数据并经 API 清理）：create → derive-baseline（12 月账本 4000/月、保险 600/月年化 7200、来源 wealth/ledger/insurance/ia/goals）→ share conflict 409（Goals 50% + 退休 60%）→ 缺汇率 critical gap → 恢复关联后真实账户 FX 折算与份额合计（52000×0.4 + 1000×6.713031 = 27513.0310）→ 默认 MC 10000 paths → 保费已含月支出跳过告警 → compare 4 情景 → runs/详情/stale → CSV/JSON 导出均通过。
- 前端：`npm run typecheck`、`npm run build` 通过；本地真实页面 CDP 回归 390/1366/3840 × 管理员（示例方案创建、保存、7 页签、派生基线并采用事件/资产关联、保存快照、查看摘要、导出 CSV/JSON、重新计算）与 viewer（共享主体方案可见、写按钮隐藏、写接口 403），无控制台错误、无接口 4xx/5xx、无横向溢出；结果与截图 `.tmp/retire-ui-verify/`。
- 生产状态（2026-12-18 更新后复核）：后端新退休模型已上线（`/zzz-asset/retirement/plans` 返回新字段），迁移 applied=46（迁移接口仍受目录挂载仅 001–027 影响显示 total=27/pending=-19）；生产 `UATPROD-RET-8274630` 全链路 create/derive-baseline/simulate(10000 paths + curve_meta + save_run)/compare/runs/详情/CSV+JSON 导出全部通过并由 API 删除；生产前端管理员 ×390/1366/3840 7 页签真实页面无错误通过（临时 `UATPROD-RET-UI-*` 方案已清理）。
- 生产旧迁移方案 id=1 模拟曾返回 400「阶段日期重叠」（046 将 current_job.end_date 与 full_retirement.start_date 写成同月）；已新增 `migrations/postgres/047_retirement_stage_boundary_fix.sql`（仅修正 `created_by='migration'` 方案，先对全部阶段计算 LEAD 再过滤 end_date 非空），`TestLegacyRetirementConversionMigrationPostgres` 已扩展断言 047 后旧迁移方案可模拟（58.93s 通过）。生产应用 047 后需重新验证旧方案 id=1 与迁移接口列表。
