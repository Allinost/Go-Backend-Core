# 退休规划模块重构进度记录（2026-12-17 启动，2026-12-18 收尾）

> 依据：`C:\Users\Tom\Downloads\go-core-retirement-complete-rewrite-prompt.md`
> 当前分支：后端 `feature-V3`（基于 `b0d909a`）、前端 `feature-V3`（基于 `65a5f4c`）。
> 状态：代码、迁移、测试、文档和本地真实页面验证已完成，**尚未提交/推送，生产未部署**（生产仍运行上一版本/迁移 44）。
> 无关工作区项未触碰：`deploy/runtime/openresty/opencode.hailong.site.conf` 删除、`zzz/ia/scheduler_handler.go` 行尾差异、`.tmp/`、`easytier-panic.log`。

---

## 1. 已完成

### 1.1 数据库迁移
- `migrations/postgres/046_retirement_plan.sql`：
  - 新表：`zzz_retirement_plan`、`zzz_retirement_stage`、`zzz_retirement_benefit`、`zzz_retirement_cashflow_event`、`zzz_retirement_asset_link`、`zzz_retirement_liability`、`zzz_retirement_scenario`、`zzz_retirement_simulation_run`、`zzz_retirement_migration_report`。
  - 旧表 `zzz_asset_retirement_plan` 转换后删除；不可无损映射字段写入 migration report；旧 pension 标记 `unverified`，旧 saving 作为收入-支出，旧 net_worth 作为 manual liquid cash。
- 开发库已应用到 **46/46**；生产库仍待应用 045/046（生产当前 44）。

### 1.2 后端
- 纯引擎 `zzz/retirement/engine`：`money.go`（int64 1e-4 + 128 位）、`model.go`、`defaults.go`、`schedule.go`、`engine.go`、`montecarlo.go`、`errors.go`；月度确定性、固定精度、多情景、压力、敏感性、风险门禁、FI 拆分、MC 默认 10000 paths + 固定种子/Cholesky/worker/cancel/stats。
- 业务包 `zzz/retirement`：`model.go`、`errors.go`、`providers.go`、`repository.go`、`service.go`、`handler.go`；CRUD/软删除/主体与 owner 隔离/子资源替换/份额约束/derive-baseline/simulate/compare/runs stale/CSV+JSON 导出/审计；`requirePlan` 已改为 `errors.Is(err, sql.ErrNoRows)`。
- 资产适配 `zzz/asset/retirement_providers.go` + `chart_pref.go`；旧 `zzz/asset/retirement.go`/测试删除，旧模型/仓库/handler/路由移除；`module.go` 挂载新 retirement 路由/Provider；`integration_actions.go` 新动作 `asset.retirement.plan.get`、`plan.create`、`baseline.derive`、`simulate`（新契约，拒绝旧参数与 save_run）、`compare`。
- FinanceHealth：新增 `CategoryRetirement` 与 `retirement_checks.go`（plan_incomplete/account_missing/share_exceeded/benefit_unconfirmed/premium_duplicate_risk/high_swr/latest_run），只读检查不自动修改财务假设。
- 真实 Provider 验证期间修复两处缺陷：
  1. `SpendingBaseline` SQL 中 posting join 的 `ON` 引用了后 join 的账户别名 `a`，PostgreSQL 报 `missing FROM-clause entry for table "a"`；已调整 join 顺序。
  2. `Money.MulDiv`/`mulDivUint` 在余数为 0 且分母为 1 时因 `r >= d/2`（0>=0）误进位，导致月缴 600 保险年化返回 7200.0001；已改为 `r >= (d+1)/2` 并新增 `TestMoneyMulDivExactDivisionAndRounding`。
- 价格展示 5 位小数（新增要求）：前端 `src/views/modules/zzz/ia/common/price.ts` `formatPrice` 默认 5 位，覆盖持仓成本/最新价、建议成本/最新/目标、告警目标/触发价、交易成交价、交易复盘买入价/均价变化、选股价格、标的实时行情价/涨跌额/昨收/开高低/涨跌停、批次单位成本、导入待复核解析价；后端 `zzz/ia/advice.go` 建议理由与 `zzz/ia/alerts_import.go` 报告价格改为 `%.5f`（存储 `NUMERIC(18,6)`/`round6` 不变）。

### 1.3 前端
- 新增 `src/types/retirement.ts`、`src/api/retirement.ts`、重写 `src/views/modules/zzz/asset/components/RetirementTab.vue`（7 页签：概览/方案与数据源/阶段与收支/延迟福利/资产与事件/情景对比/风险与记录；示例方案、基线派生与采用、模拟/保存快照/查看摘要/导出 CSV/JSON、响应式）。
- 已清理 `asset/index.vue` 旧退休 state/弹窗/imports/调用、`api/asset.ts` 旧退休函数、`types/asset.ts` 旧 Retirement 类型。
- 本地真实页面验证期间修复：
  1. 空态“创建示例方案/新建空白方案”无法进入新建表单（原表单被 `v-else-if="detail"` 隐藏）：增加 `creating` 状态，空态可新建并在保存后自动加载模拟；删除按钮仅在已有 detail 时展示。
  2. 基线 Goals 为空时后端返回 `goals: null` 导致渲染读取 `.length` 异常：模板空数组防护，且后端 `GoalsSnapshot` 初始化为空数组。
  3. viewer 可见“保存为快照”写按钮：已改为 `v-if="selectedId && canUpdate"`（写接口仍强制 403）。

### 1.4 文档
- 新增 `docs/modules/retirement/index.md`（定位、数据模型、引擎、API/MCP、Provider/联动、前端、FinanceHealth、校验状态）。
- 更新 `docs/modules/financehealth/index.md`（retirement 分类 + 7 检查器 + PG 验证记录）、`docs/modules/asset/index.md`（退休 API 指向新文档、旧表迁移说明、MCP 工具列表）、`docs/modules/ia/index.md`（价格 5 位小数）、`docs/modules/integration/mcp.md`（退休新动作）、`docs/testing/finance-uat/README.md`（WFO-BE-96..102 测试矩阵）。
- 更新 `docs/plans/gbc-module-architecture-plan-2026-12-17.md`：补个人健康管理（`zzz/wellness`）规划、与系统 `health`/`financehealth` 区分、`HealthRetirementRiskProvider` 契约与边界（不自动诊断/不改寿命/不阻塞退休）、数据模型/权限/通知预留、M0–M3 分期、跨模块联动矩阵；迁移编号更新为 046。
- 更新 `docs/plans/wf-opt-notification-routing-2026-12-17.md`：退休/健康规划通知仅预留标签策略，当前不发送自动 Webhook，禁止空目标广播。

---

## 2. 验证证据（2026-12-18）

### 2.1 后端构建/静态检查/短测试
- `go build ./...` 通过；`go vet ./...` 通过；`go test -short ./...` 全部通过。
- `go test ./zzz/retirement/engine` 通过（含新增金额精度回归）。
- MC 性能：`TestMonteCarlo10000Paths100YearsPerformance`（10000 paths × 约 100 年/1200 月）约 **0.25–0.30s**（目标 p95<2s）；benchmark 单次总分配约 **55.5MB**、约 3 万次分配（低于 256MB 内存目标）。

### 2.2 PG 测试（开发库临时 schema 全量迁移）
- `TestRetirementPlanCRUDIsolationSimulateAndRunsPostgres`：PASS 71.7s
- `TestRetirementShareConflictWithGoalsPostgres`：PASS 63.9s
- `TestLegacyRetirementConversionMigrationPostgres`：PASS 61.7s
- `TestFinanceHealthRetirementCheckersPostgres`：PASS 62.74s（新增）
- `TestAssetRetirementProvidersPostgres`：PASS 60.34s（新增，覆盖 SpendingBaseline SQL/符号/精度、保险年化 7200.0000、USD 7000/7200 折算、缺汇率 MissingFX、Goals 空数组）

### 2.3 真实 API 全链路（真实 asset providers，本地 dev DB）
脚本 `.tmp/retire-api-verify.mjs`（临时脚本不入库）使用 `UATPROD-RETIRE-*` 前缀数据并经 API 清理，全部检查通过：
- create → derive-baseline：12 个月账本支出 4000/月（total 48000、平均/中位/P75 均 4000）、保险月缴 600 年化 7200.0000、数据源 wealth/ledger/insurance/ia/goals、建议生活支出事件 4000；
- Goals 50% + 退休方案 60% 份额冲突：409，detail `usage=50.00% + 60.00%`；
- 缺汇率账户 ZZZ：simulate 返回 `missing_fx` critical gap；
- 恢复链接：真实账户 FX 折算与份额（账本支出使 CNY 余额 52000，52000×0.4 + 1000×6.713031 = 27513.0310）、默认 MC 10000 paths、保存快照 input 含保险保费事件 600.0000；
- `expense_includes_insurance=true`：insurance 事件跳过并产生 `expense_includes_insurance=true` 警告；
- compare 4 情景、runs 列表/详情、修改方案后 run stale=true、CSV/JSON 导出均通过。

### 2.4 前端类型检查/构建/真实页面回归
- `npm run typecheck`、`npm run build` 通过。
- 本地真实页面 CDP 回归脚本 `.tmp/retire-ui-verify.mjs`（临时脚本不入库），结果与截图 `.tmp/retire-ui-verify/`：
  - 管理员 × 390×844 / 1366×768 / 3840×2160：空态创建示例方案→改名保存→概览/风险门禁→7 页签→派生 12 月基线→采用并写入事件/资产关联→保存为快照→查看摘要→导出 CSV/JSON→重新计算，全部无控制台错误、无接口 4xx/5xx、无横向溢出；
  - viewer × 三视口：共享主体下的方案详情可见，写按钮（含“保存为快照”）全部隐藏，直接调用创建写接口返回 **403**，无控制台/接口错误、无横向溢出；
  - 测试用户/方案/保单/目标/凭证/账户均已通过 API 清理/软删除。

---

## 3. 未完成 / 后续（初始重构轮）

1. **提交与推送**：初始重构已提交并推送（后端 `ea29f50`、前端 `ce2dfb4`，2026-12-18）；RET-OPT 后续改动已提交并推送（见 `feature-V3` 最新提交）。
2. **生产部署**：生产仍运行旧退休接口/旧前端；需按 runbook 部署后端/前端，应用 `045_ia_insight_snapshot.sql` 与 `046_retirement_plan.sql`；注意生产 `/migrate/schema/migrations` 挂载仅列 001–027 的遗留问题（当前 API 返回 total=27/applied=45/pending=-18）；生产写入验收仅使用 `UATPROD-` 前缀并经 API 清理。
3. **生产 Webhook IA 标签**仍未配置（`ia` + `price_alert/maturity_alert/risk_alert`），上一轮文档已记录。
4. 真实券商脱敏对账单与专用 SQL/XSS 扫描器仍缺（历史遗留，非本轮阻塞项）。
5. 个人健康管理 `zzz/wellness` 仅完成规划文档与退休可选 Provider 预留，尚未实现代码（M1/M2/M3 待立项）。

---

## 4. 2026-12-18 RET-OPT：剩余清单同步生产 PM 与继续开发

### 4.1 生产 PM 同步

- 生产 `go-backend-core`（project_id=1）创建里程碑 `RET-OPT`（id=8，名称「退休规划完善与个人健康管理（RET-OPT）」，状态 active，start 2026-12-18 / target 2027-06-30）。
- 导入 12 项任务 `RET-01..RET-12`（created=12，id 211–222）：
  - RET-01（blocked）生产部署退休重构、迁移 045/046 与 UATPROD 验收（含迁移目录挂载修复）。
  - RET-02..RET-06 本批已推进完成/复核（见下）。
  - RET-07 前端退休页后续优化（曲线采样消费/健康源展示/可访问性）。
  - RET-08/09 个人健康管理 `zzz/wellness` M1 基础档案与预算、M2 接入 `HealthRetirementRiskProvider`。
  - RET-10 生产 Webhook IA 标签配置与退休/健康预留标签落地。
  - RET-11 真实券商脱敏对账单与专用 SQL/XSS 扫描器补齐。
  - RET-12 退休 API/UI 回归脚本入库并接入验证脚本。

### 4.2 本批已完成（RET-02..RET-06）

- **RET-02 错误处理清理 + 可选健康 Provider 测试**：
  - `zzz/retirement/service.go` 中 UpdatePlan/SoftDelete/GetRun/validateSubresources 全部改用 `errors.Is(err, sql.ErrNoRows)`；`handler.go` 删除临时 `errContextCanceled` sentinel，改用 `sql.ErrNoRows`/`context.Canceled`/`context.DeadlineExceeded`。
  - `retirement_pg_test.go` 添加 `fakeProviders.RetirementHealthRisk` 与 baseline 测试：provider 正常时输出 health_risk 金额/寿命情景且不自动写入事件；provider 为 nil 和返回错误时仅 warning 不阻塞；`TestRetirementPlanCRUDIsolationSimulateAndRunsPostgres` 72.20s 通过。
- **RET-03 引擎性能/并发确定性/分配验证**：
  - `TestSimulatePlan100Years4ScenariosPerformance` 通过：约 100 年 × 4 情景 p95≈5.9ms（目标 <100ms）；`BenchmarkSimulatePlan100Years4Scenarios` ≈4.7ms、1.36MB 分配。
  - `TestMonteCarlo10000Paths100YearsPerformance` 实测约 0.25–0.65s（并行负载下 1.06s）、总分配 55.5MB（<256MB）；新增 `TestMonteCarloConcurrentDeterminism` 4 worker 并发结果一致。
  - `go test -race` 因本地 Windows 无 gcc/CGO 无法执行（报 `gcc not found`）；任务标记 review，Linux CI 可运行 `make test-race`。
- **RET-04 FinanceHealth 退休来源/基线检查**：
  - 新增 `retirement.spending_baseline_stale`（近 12 月已过账支出覆盖 <6 月或最新支出早于上月，仅主体绑定方案且有历史支出时提示）。
  - `checkRetirementLatestRun` 增加 `retirement.simulation_source_stale`（关联资产账户/账本/保险保单与期次/IA 账户/退休资产关联账户最近更新时间晚于最新快照），时间比较改用 time.Time 避免时区字符串误判。
  - `TestFinanceHealthRetirementCheckersPostgres` 58.80s 通过，覆盖新增两类 finding、`simulation_stale` 与 `simulation_source_stale` 区分、owner/主体过滤。
- **RET-05 月度曲线采样/分页**：
  - `engine.SimulationResult.CurveMeta` + `retirement.CurveOptions`（`curve_sampling` monthly/yearly、`curve_page`、`curve_page_size`<=1200）；`Simulate`/`Compare` 对基础与各情景月曲线同步采样/分页；未传参数保持完整曲线兼容；保存 run 的 summary 不含 curve/curve_meta。
  - 新增 `TestApplyCurveOptionsSamplingAndPagination`/`TestApplyCurveOptionsValidation` 单测；前端 `types/retirement.ts` 增加可选 `curve_meta` 与请求字段，`npm run typecheck` 通过。
- **RET-06 Swagger/OpenAPI**：
  - 为 18 个退休 handler 补 `@Summary/@Tags/@Security BearerAuth/@Param/@Success/@Router`；修复 `internal/modules/geo/handler.go` 旧 `geo.*` 注释为 `geosvc.*`/本地 `AuditRow`，使 `swag init -g cmd/server/docs.go -o api/swagger --parseDependency --parseInternal` 成功生成 `api/swagger/{docs.go,swagger.json,swagger.yaml}`（包含 `/zzz-asset/retirement/*` 全部路由；本次重新生成带来较大生成文件差异）。
- 校验：`go build ./...`、`go vet ./...`、`go test -short ./...` 通过；`TestFinanceHealthRetirementCheckersPostgres`（58.80s）与 `TestRetirementPlanCRUDIsolationSimulateAndRunsPostgres`（72.20s）通过。

### 4.3 待继续

- RET-01 生产部署/验收：2026-12-18 生产已更新至新退休模型与前端；生产 API `UATPROD-RET-8274630` 全链路与前端管理员 ×390/1366/3840 通过（临时新方案已清理）。**发现并修复旧迁移方案边界缺陷**：046 产生 `current_job.end_date = full_retirement.start_date` 同月，生产旧方案 id=1 模拟返回 400「阶段日期重叠」；新增 `047_retirement_stage_boundary_fix.sql`（仅 created_by='migration'，先全阶段 LEAD 再过滤 end_date）与迁移测试断言（58.93s 通过）。生产还需部署/应用 047 并复验旧方案 id=1；迁移接口目录挂载仅列 001–027 的遗留问题仍需修复。
- RET-07 前端后续优化、RET-08/09 wellness M1/M2、RET-11 真实券商/扫描器待后续迭代；RET-12 已将 API/UI 回归脚本入库到 `docs/testing/finance-uat/scripts/` 并更新 README 7.4。
- RET-10 已完成：`routing.go` 新增 `TagRetirement`/`TagWellness` 与单测；生产 `Gogs` Webhook 标签更新为 `["scheduler","observability","ia","price_alert","maturity_alert","risk_alert"]` 并回读确认；未发送外部测试消息（Feishu 出网 DNS 历史偶发失败）。
- 2026-12-18 生产再次更新（迁移 047 已应用）后复验：旧迁移方案 id=1 `simulate` 200（4 情景，engine=retirement-engine-1.0.0）、`compare` 200（2 情景），不再报阶段日期重叠；生产方案列表仅含旧迁移方案；RET-01 生产验收闭环完成，迁移接口目录挂载显示问题新建 RET-13 跟踪。
- RET-07 已完成：前端 `RetirementTab.vue` 增加数据质量标签、`curve_meta` 采样分页提示、健康适配器来源/质量展示、页签 ARIA tablist/tab/tabpanel 与可选方案 aria-label、导出 CSV loading；`npm run typecheck`/`build` 通过。
- RET-13 代码修复：`internal/services/migrate/schema.go` 的 `Status` 改为合并迁移文件与数据库已应用记录（缺失文件的已应用版本也纳入列表并标记 `file_missing:true`），`Pending` 按未应用文件数计算，修复 `applied_at` 解析；新增 `TestSchemaStatusIncludesAppliedEntriesMissingFromDisk` 通过。待生产部署后复验 `/migrate/schema/migrations` 显示 total=47/applied=47/pending=0（或包含新增文件后的准确值）。
- 2026-12-18 后续推进（RET-08/09/11/13）：
  - **RET-08 wellness M1**：新增 `migrations/postgres/048_wellness.sql`（`zzz_wellness_profile`/`zzz_wellness_budget`/`zzz_wellness_scenario`）与 `zzz/wellness` 模块（profiles/budgets/scenarios CRUD、owner+主体成员隔离、`wellness.*` RBAC 角色种子、审计、默认情景互斥、删除档案级联软删除、固定精度 `engine.Money`、日期/通胀/金额校验、错误映射、Swagger 注释并重建 `api/swagger`）；`cmd/server/main.go` 注册 `zzz-wellness`；前端新增只读「个人健康」Tab（`WellnessTab.vue`、`src/api/wellness.ts`、路由 `/wellness` 重定向）；`TestSeedPermissionsWellness`/`TestValidate*`/`TestWellnessCRUDIsolationAuditAndHealthRiskPostgres`（67s 左右）通过，`npm run typecheck`/`build` 通过。
  - **RET-09 wellness M2**：`wellness.Service.RetirementHealthRisk` 聚合 scope 内最新预算与同档案默认/启用情景并生成规划建议与警告；`zzz/asset/wellness_adapter.go` 适配 `HealthRetirementRiskProvider` 并由 `asset.Module.Init` 注入 `SetProviders(..., healthProvider)`；`TestWellnessAdapterFeedsRetirementBaselineWithoutAutoModifyPostgres`（64.50s）验证无数据返回 nil、有数据进入 `derive-baseline` 的 `health_risk`/`health_management` 数据源、不自动修改方案/预期寿命/事件，provider 报错仅 warning 不阻塞。
  - **RET-11 脱敏券商对账单与安全扫描**：新增 3 份脱敏样本（同花顺/中信/国金，均 `UATPROD-` 前缀）与解析器表头归一/别名增强；`TestSanitizedBrokerStatementFixturesParse`、`TestSanitizedBrokerStatementsImportAndReconcilePostgres`（73.23s，含持仓对账、重复导入、SQL/XSS 载荷参数化/JSON 安全转义）通过；新增 `scripts/security-scan.sh`、`.semgrep/sql-xss.yml`、`make security-scan` 与 `.github/workflows/verify.yml` security job（gosec/govulncheck/Semgrep，报告 `security-reports/`），本地无工具需服务端/CI 执行后终验。
  - **验证**：`go build ./...`、`go vet ./...`、`go test -short -count=1 -p 1 ./...` 全通过；前端 typecheck/build 通过；生产力/CI 待办：在 Linux 跑 `make test-race`、部署 `58e979a` 后复验 RET-13 迁移列表、在 CI/服务器运行安全扫描与真实脱敏样本最终核验。
  - **2026-12-21 M3 本地开发（网络恢复前）**：`zzz/financehealth/wellness_checks.go` 新增只读分类 `wellness`（`wellness.profile_incomplete`/`wellness.budget_unconfirmed`/`wellness.insurance_coverage_gap`，owner+主体成员隔离）；`zzz/wellness` 新增 `GET /profiles/:id/retirement-suggestions?start_month=` 只读返回医疗/长期照护退休现金流事件建议（不自动写入退休方案，缺出生年回退当前起始月并 warning）；`api/swagger` 重建；前端 `WellnessTab.vue` 消费建议接口（只读事件表/警告/免责声明、旧后端降级），FinanceHealth 补 `retirement`/`wellness` 标签与跳转映射；单测 `TestWellnessProfileScopeFilter`/`TestWellnessBudgetIssues`/`TestWellnessInsuranceGap`/`TestBuildRetirementSuggestions` 及 `go build`/`go vet`/`go test -short -count=1 -p 1 ./...`、前端 typecheck/build 全通过；PG 用例 `TestFinanceHealthWellnessCheckersPostgres`/`TestWellnessRetirementSuggestionsPostgres` 已编写，因家庭服务器网络不可达（PG `10.144.144.10:58432`）待恢复后执行。
  - **2026-12-21 本地安全扫描与依赖修复**：安装 gosec/govulncheck（本地无 semgrep）；gosec high/medium 0 issues；govulncheck 修复至 **0 vulnerabilities found**：升级 `go 1.26.12`、`x/net@v0.64.0`、`gobwas/ws@v1.5.0`、`klauspost/compress@v1.20.3`、`grpc@v1.83.1`、`x/image@v0.47.0`、`quic-go@v0.64.1`；重写 `internal/services/ai/ollama.go` 为 `net/http` 客户端移除 `github.com/ollama/ollama` SDK 并补 `ollama_test.go`；`scripts/security-scan.sh` 修正 gosec JSON 输出与扫描路径；Semgrep 与服务端/生产验收仍待网络恢复。同日补同步 OpenClaw/MCP：`zzz/wellness/integration_actions.go` 注册 14 个 wellness 动作（只读 5 + 写入 9，`owner:read`/`owner:write`、写动作 `Mutating=true`），`module.go` 接入 integration 动作注册表，补 `TestRegisterActionsWellness`，更新 `docs/modules/integration/mcp.md`、`wfo-tools.md`、wellness 文档与测试矩阵；生产部署后复核 `/integration/actions` 与 MCP `tools/list` 数量。同步将 `deploy/docker/Dockerfile` 构建镜像与 `.github/workflows/{ci,verify}.yml` Go 版本固定为 `1.26.12`，与 `go.mod` 及安全修复后的标准库版本一致。

---

## 5. 2026-12-21 基础能力与可优化空间开发（网络仍不可达）

- **基础日历能力**：
  - 新增 `internal/services/calendar`：内置 2025/2026 中国法定节假日与调休上班安排（2026 为国务院办公厅国办发明电〔2025〕7 号），提供单日/月度/范围/节假日区间/支持年份/元数据查询；未收录年份按周一至周五工作日兜底并标记 `supported=false`、`source=weekday_fallback`；`DayInfo` 区分 `workday/adjusted_workday/weekend/holiday`。
  - 新增 `internal/modules/calendar`（`/api/v1/calendar/{day,month,range,holidays,meta}`，BearerAuth + Swagger 注释），并在 `cmd/server/main.go` 注册模块。
  - 注册 5 个 `owner:read` 只读 MCP 动作：`calendar.day/month/range/holidays/meta`（`calendar_*`）。
  - 美食优惠接入日历：`zzz/food/availability.go` 的 `workday` 使用法定工作日（含调休上班、排除法定节假日）、`weekend` 使用自然周末、`holiday` 使用法定节假日；低价日历 `CalendarDay` 增加 `day_type/is_workday/is_holiday/holiday_name`；前端低价日历标注法定节假日名称与「调休上班」。
  - 新增 `docs/modules/calendar/index.md`，更新美食/MCP/集成动作文档与 Swagger。
- **美食店铺标签 CRUD**：
  - `zzz/food` 新增 `GET/POST /merchant-tags`、`GET/PUT/DELETE /merchant-tags/:id`，标签类型 `pro/con`、非空≤64 字符、支持 `sort_order` 与按店铺/类型过滤；复用 `food.merchant` 权限与既有 `zzz_food_merchant_tag` 表；新增错误码 `ErrMerchantTagNotFound`（404）。
  - 新增 4 个 MCP 动作：`food.merchant_tag.list/create/update/delete`；预计集成动作目录 110 + wellness 14 + calendar 5 + food 标签 4 = **133**（以部署后 `/integration/actions` 为准）。
- **wellness 前端补全 CRUD**：`WellnessTab.vue` 增加档案/预算/情景新建、编辑、删除弹窗与权限显隐（viewer 仍只读，写接口强制 403），保留退休事件建议只读卡片与手工采用链接；`src/api/wellness.ts` 增加完整 CRUD 类型与接口。
- **测试与质量**：新增日历服务/handler/MCP 测试、美食日历与标签测试、`internal/modules/ops/service_extra_test.go`（内存对象存储文件操作、主机创建校验、维护模式校验）提升运维模块本地覆盖；`go build ./...`、`go vet ./...`、`go test -short -count=1 -p 1 -timeout 600s ./...` 全通过；前端 `npm run typecheck`、`npm run build` 通过；本地 `gosec -severity high -confidence medium` 0 issues、`govulncheck ./...` 0 vulnerabilities found（Semgrep 仍缺 CLI）。
- **仍阻塞**：家庭服务器 API/PG 网络不可达，M3 PG 用例与生产部署/验收/PM 同步仍待网络恢复；本地无 Semgrep 与 gcc，`make security-scan`/`go test -race` 需服务端/CI 执行；本地 5432/5433 无 PG、`TEST_DATABASE_URL` 未设置。

---

## 6. 2026-12-21 模块融合与中长期优化（生产仍未恢复）

- **资产/运维模块融合**：
  - `zzz/goals`、`zzz/wealth`、`zzz/rebalance`、`zzz/financehealth` 改为 `zzz/asset` 子域，由资产模块统一 `Init`（Repository/Service/Handler、RBAC 权限播种、Outbox/集成动作注册）和 `RegisterRoutes`；`cmd/server/main.go` 移除 5 个独立模块注册，新路由为 `/api/v1/zzz-asset/{goals,wealth,rebalance,financehealth}/*`，旧 `/api/v1/zzz-goals|zzz-wealth|zzz-rebalance|financehealth` 路由删除。
  - `zzz/observability` 改为 `internal/modules/ops` 子域，挂载 `/api/v1/ops/observability/*`，由 ops 统一初始化/权限/动作/调度任务；财务健康服务通过资产宿主 `GetFinanceHealthService` 动态读取；旧 `/api/v1/zzz-observability` 路由删除。
  - 各子包移除 `Module`/`NewModule`，只保留领域 Service/Handler + `RegisterRoutes`；权限资源名保持不变，动作名称保持不变；新增资产/运维路由挂载测试（`zzz/asset/module_test.go`、`internal/modules/ops/module_routes_test.go`）。
  - 为上述子域 32 个 handler 补 Swagger 注释（`/zzz-asset/*`、`/ops/observability/*`），`swag init` 重建 `api/swagger`。
- **前端融合**：
  - 全部 API 路径同步到新宿主前缀（goals/wealth/rebalance/financehealth/observability）；资产导航「总览与规划」纳入退休规划并统一副标题，`embeddedTabs` 纳入 retirement；旧页面路径继续重定向到资产页 `?tab=`；管理/业务组件物理归位：`GoalsTab/WealthTab/FinanceHealthTab/RebalanceTab.vue` 移入 `asset/components/`，可观测性组件移入 `admin/ops/ObservabilityPanel.vue`。
- **备份加密（中长期优化）**：
  - 新增 `internal/modules/backup/crypto.go`：scrypt（N=32768,r=8,p=1）+ AES-256-GCM 口令加密，随机 16 字节盐/nonce；密码仅在内存临时传递并在任务执行后删除，不落库不写日志；清单记录 `encrypted/encryption_salt`；加密归档密文 SHA256 校验。
  - dry-run 支持加密归档：缺密码 400、错误密码/篡改/盐非法报 manifest invalid 并记录 failed；正确密码解密后按明文逐表校验。
  - 新增 `TestStartExportJobEncryptedArchiveAndDryRun`（短密码拒绝、密文非 JSON、缺/错/正确密码路径）；前端备份页增加可选加密口令输入、加密标记与 dry-run 提示；更新 `docs/modules/backup/index.md` 与集成动作文档。
- **其他优化**：
  - 美食店铺标签前端管理弹窗接入 `merchant-tags` API（新增/编辑/删除/排序、类型标签、刷新店铺聚合 `pros/cons`）；同步 `src/api/food.ts`、`src/types/food.ts`、美食文档。
- **本地验证**：`go build ./...`、`go vet ./...`、`go test -short -count=1 -p 1 -timeout 600s ./...` 通过；前端 `npm run typecheck`、`npm run build` 通过；`gosec -severity high -confidence medium` 0 issues；`govulncheck ./...` 0 vulnerabilities found。Semgrep/PG/生产部署仍待网络与 CI/服务器。

---

## 7. 2026-12-21 功能性优化（各模块阅读后补强）

- **IA 导入复核批量处理 + MCP 补全**：
  - 新增 `POST /api/v1/zzz-ia/import/review/batch`：`{ids, action:'confirm'|'ignore', note?}`，最多 200 行、重复 ID 去重、逐行复用单行确认/忽略逻辑，单行失败不阻断其他行，返回 `{action,total,succeeded,failed,items[]}`；重复交易确认明确返回未新增流水提示。
  - IA MCP 新增 7 个动作：`ia.import.review.batches/rows/row.get/confirm/ignore/reimport/batch`，补齐待复核队列读写闭环。
  - 前端 `ImportReviewView.vue` 复核明细增加复选框、全选/清空、批量确认导入/批量忽略按钮与结果汇总；Swagger 补全 8 个导入复核路由注释；文档/测试矩阵/动作目录同步。
- **FinanceHealth 储值卡到期/余额提示**：
  - 新增只读检查 `food.stored_value_expiring`（`zzz/financehealth/food_checks.go`）：余额 >0 且在 30 天内到期或已过期的 active 储值卡，输出余额/到期日/剩余天数（已过期/今天到期/N 天后到期），不自动修改余额或状态；`NavigateTo=/food?tab=stored`。
  - 前端 FinanceHealth 跳转映射补充 `/food?tab=stored`；美食页读取 `?tab=` 初始页签并展示储值卡临期/过期标签。
- **服务导航端口校验**：`intranet_port`/`easytier_port` 在 service 层补 1-65535 范围校验（`ErrInvalidPort` 41201、Create/Update 生效、nil 留空），补 `TestValidateItemPorts`。
- **FinanceHealth 理财目标只读检查**：新增 `goals` 分类 `goals.target_overdue`（活跃目标已过目标日期）与 `goals.no_account_shares`（活跃目标无任何正份额账户），owner+主体成员隔离、仅提醒不自动改目标；前端 FinanceHealth 增加「理财目标」分类标签与 `/asset?tab=goals` 跳转映射。
- **开发管理项目恢复**：补齐 `POST /api/v1/developmentmanager/projects/:id/restore`（`dm.project:restore`），事务恢复软删除项目并按同一 `deleted_at` 仅恢复同批关联/资产，已启用幂等返回，写审计；前端已删除筛选下提供「恢复」按钮；Swagger 与文档同步。
- **FinanceHealth 再平衡模型只读检查**：新增 `rebalance` 分类 `rebalance.target_weight_invalid`（无目标或合计偏离 100%），owner/主体成员隔离、只读提醒；前端 FinanceHealth 增加分类标签与 `/asset?tab=rebalance` 跳转映射。
- **Wellness 退休建议手工采用向导**：`RetirementTab.vue` 事件页新增「采用健康建议」弹窗，加载可访问健康档案与只读退休事件建议，支持勾选/全选未重复事件、重复检测标记、展示来源/质量/警告/免责声明；仅加入本地事件草稿并需用户点击「保存事件」后才通过退休 API 写入，不自动修改方案。
- **开发管理项目恢复 PG 用例**：新增 `TestRestoreProjectRestoresSameBatchChildrenPostgres`（`zzz/developmentManager/restore_pg_test.go`），验证恢复项目及同批关联/资产、提前删除子项不复生、已启用项目幂等返回；本地短测编译通过，PG 执行待 `TEST_DATABASE_URL`/网络恢复。
- **基础日历 2027 数据**：按国办发明电〔2026〕10 号补充 2027 元旦/春节/清明/劳动/端午/中秋/国庆及调休上班（1/31、2/14、5/8、9/26、10/9），内置支持年份更新为 2025-2027，源标识 `builtin_cn_2025_2027`；补 2027 单测并将未收录年份兜底用例切换到 2028。
- **IA 导入复核 CSV 导出**：新增 `GET /api/v1/zzz-ia/import/review/export.csv`（按当前批次/状态/账户筛选，最多 5000 行，公式前缀字符安全转义）与 `ia.import.review.export` MCP 动作；前端复核明细增加「导出 CSV」；新增 `TestBuildImportReviewCSV`；注册表实测动作总数（含 `integration.ping`）为 **145**（原文档基线少计 3 个，已统一修正）。
- **FinanceHealth 过期优惠提示**：新增 `food.offer_expired_active` 只读检查（已过 `valid_to` 仍为 active），跳转 `/food?tab=offers`；美食列表标注「已过期」标签；不自动修改优惠状态。
- **IA 导入复核重复交易解释**：确认/重导命中重复交易元组时，通过 `FindDuplicateTxSummary` 返回已有交易 ID、成交日与原备注摘要，写入行 `warnings`（缺省回退旧文案）；新增 `TestDuplicateTransactionWarning`。
- **模块阅读结论**：投资分析、资产、美食、健康、运维、服务导航等模块已按现有文档逐项核对，本轮继续补齐导入复核批量闭环、储值卡到期/理财目标只读洞察与服务导航端口校验，避免与 Observability 已有统计重复。
- **验证**：本地全量 `go build ./...`、`go vet ./...`、`go test -short -count=1 -p 1 -timeout 600s ./...`、前端 `npm run typecheck`/`build`、`gosec`/`govulncheck` 通过；PG/真实页面与生产部署仍待网络恢复。

---

## 8. 2026-12-21 全模块复核与加固

- **FinanceHealth 持仓一致性检查修正**：investments.ia_position_mismatch 改为按期初持仓 + 确认流水顺序重放（buy/rights_issue/dividend_reinvest/bonus_shares/transfer_in 加、sell/transfer_out 减、stock_split 累乘），不再把拆股/划转/期初持仓误报为不一致；ccounts.duplicate_external_id 补主体范围过滤。
- **MCP 动作与作用域加固**：注册表实测动作总数 **145**（含 integration.ping）；动作网关向业务动作透传 user_id/dmin，Wellness/Goals/Rebalance/FinanceHealth 动作按真实用户/管理员范围过滤；普通 JWT 不再默认全量作用域；Backup 5 个动作与 observability.alerts.scan 改为要求 integration:manage；动作日志对 password/secret/signing_key/access_token/auth_value 等字段递归脱敏。
- **认证与凭据安全**：通用 /auth/api-keys 限制非管理员申请 */*:*/integration:manage（缺省 owner:read,owner:write），更新接口校验作用域与 status 枚举；login3rd 主密钥缺失/非法时 fail closed，不再退化为全零 AES 密钥；账号创建校验平台存在、更新校验状态枚举。
- **Webhook 加固**：路由补管理员鉴权；列表/创建脱敏返回；URL 仅允许 http/https 且需 host/禁止 userinfo；所有 Sender 正确处理 NewRequestWithContext 错误避免 panic；去重发送失败释放占位；飞书签名改为 body 内 	imestamp/sign（Base64），钉钉补加签；今日统计按本地零点。
- **服务导航/运维路由加固**：servicenav/webhook 路由挂管理员鉴权；ops 的 status/reinit/rustfs/references/scan-targets 挂管理员鉴权；服务导航类型/条目名称 trim 非空校验，类型重命名事务内联动更新条目 	ypes。
- **业务错误码映射**：goodser/shopchecker/developmentManager V3 PM 业务错误码补 HTTP 状态映射（404/409/400/502 等），login3rd 使用独立状态映射避免 1001-1008 与通用码冲突；修复 developmentManager 里程碑/任务关键词搜索 IILIKE 非法 SQL（改 ILIKE）。
- **IA 导入复核**：CSV 公式前缀转义覆盖所有文本列、前导空白/制表符/回车与解析失败原始字段；重复交易警告已补原流水摘要（前次提交）。
- **美食规则**：规则 start_time/end_time 在带具体时刻的评估中生效（支持跨午夜）；列表筛选周几+餐段要求同一规则同时满足；AllOffersForRecommendation 改为局部副本避免污染分页参数。
- **退休引擎**：etireYM 取最后一个非工作阶段并兼容未显式 work_required 的阶段类型；按月/按年领取福利的自有锁定余额随领取递减，避免“收入 + 总资产”重复计数。
- **备份任务**：ExecuteJob 结束/异常统一清理内存口令，失败/异常使用独立超时上下文更新终态并补 panic recover；classifyTable 补齐退休/再平衡/目标/预算/健康/wellness/webhook/ops/integration 归类。
- **Goodser / Wellness / ShopChecker**：goodser.order.cancel 按单据类型分派释放预留单或出库单；Wellness 档案/预算/情景写操作限制为 owner/admin（共享成员只读）；ShopChecker 商品名称/URL/价格阈值校验、手动检查空记录返回明确错误、关键写库错误记录日志。
- **验证**：本地 go build ./...、go vet ./...、go test -short -count=1 -p 1 -timeout 600s ./... 通过；安全扫描本地按可用工具执行；PG/真实页面/生产部署仍待网络恢复。
---

## 9. 2026-12-21 本地 PostgreSQL 18 + pgvector 与子智能体批量优化

- **本地开发环境**：安装 PostgreSQL 18.7 便携版 + pgvector 1.0.0（C:\Users\Tom\pgsql，5432，GoBackendCoreDev/GoBackendCoreDev，TEST_DATABASE_URL 已写入用户环境变量，启动脚本已放用户启动目录）；详见 docs/plans/local-pg-env-and-server-todo-2026-12-21.md。
- **本地 PG 首轮发现修复**：zzz/developmentManager 删除项目时级联软删关联/资产 SQL 未走 dbutil.Rebind，PG 报 syntax error at or near "=?"；已修复，TestRestoreProjectRestoresSameBatchChildrenPostgres 与 ./zzz/developmentManager PG 用例通过。
- **资产/目标/健康**：
  - zzz/asset 新增账户主体 AccessScope：凭证/转账/退款/规则应用/流水/批量导入/导出/回收站/对账/复式账单按 CanReadAccount/CanWriteAccount 隔离；MCP 资产动作透传 eq.UserID/Admin。
  - zzz/goals 份额绑定校验资产/IA 账户所属主体可访问，ReplaceShares 事务内锁目标与账户行并复核跨目标 100% 上限（无 TOCTOU/不泄露其他目标合计），ListGoals 批量读取消除 N+1。
  - 修复 TestFinanceHealthWellnessCheckersPostgres 夹具：档案 B 使用独立主体（避免被档案 C 的主体保单覆盖）。
- **IA/美食/退休/Wellness**：
  - IA 导入复核确认/忽略/重导事务化并锁导入行/批次；零份额股息/利息查重纳入金额，避免不同金额被误判重复；新增并发原子性 PG 用例。
  - 美食储值卡更新事务化：校验 status 枚举、按余额差额写 djust 流水并同步 zzz_asset_item.balance，资金字段变更与台账一致。
  - 退休 InputHash 排除数据源衍生日志并统一日期口径；导出复用默认 simulate 选项（含默认 MC，风险门禁不再恒失败）；medical/long_term_care 显式 0 增长率保留为 0；Wellness 长期照护保守 1 月起始提示人工确认。
- **备份/平台边界**：
  - Backup dry-run 限制 manifest_key/data_key 为导出目录规范键，manifest 4MiB/归档 1GiB 下载上限，校验 modules/module_summaries/tables 一致性与模块级 SHA256；新增相关单测。
  - Geo distance origins ≤100 校验；瓦片代理仅透传 image/* 且响应 ≤2MiB、加 
osniff；Settings rontend_api_base_url 拒绝 ///反斜杠，URL 拒绝 userinfo；Health /echo 过滤敏感头，/health degraded 返回 503；ShopChecker 写库错误记录日志。
- **验证（本地）**：go build ./...、go vet ./...、go test -short -count=1 -p 1 -timeout 600s ./... 通过；本地 PG 下 zzz/developmentManager、zzz/asset、zzz/goals、zzz/rebalance、zzz/financehealth、zzz/food、zzz/retirement/...、zzz/wellness 等包全量用例通过；子智能体已运行 IA 新增原子性/美食储值/退休/Wellness PG 定向用例。全量 IA PG/生产验收/真实页面/Semgrep/race 仍待服务器/CI/后续时间。
---

## 10. 2026-12-22 本地优化与完整验证（第二轮）

- **FinanceHealth 忽略作用域与预算检查**：新增  49_finance_health_dismissal_scope.sql，忽略记录按 global / user:<uid> 隔离（旧数据回填 global，个人记录优先于全局）；新增只读检查 udget.group_exceeded（按预算组计划口径计算超支，只读提示不自动改数据）；x.stale_fx 统一为 36 小时口径；前端 FinanceHealth 增加 udget 分类标签与 /asset?tab=budget 跳转。
- **Swagger 覆盖**：Backup 6 路由、预算组/支出洞察 12 路由、IA 期初持仓/快照/批次/行情源提供方等补齐注解，重建 pi/swagger（路径 406→427，新增 26 个操作）；修正 IA 文档错误码示例/行号。
- **Login3rd / ShopChecker / Rebalance**：远程登录 WebSocket 读/写分离，2s 定时推流、结束通知、读写 deadline/心跳与安全退出，新增 WS 单测；ShopChecker 价格历史支持 start/end 过滤并修正平台/响应/数据模型文档；Rebalance 非当日 s_of 增加“估值标签日” warning 与 data_quality=partial 并同步文档。
- **验证**：本地 PG 全量（此前一晚）+ 本轮变更包 -count=1 -p 1 通过（financehealth/rebalance/login3rd/shopchecker/backup）；全量短测、go build、go vet、gosec/govulncheck 通过；前端 typecheck/build 通过（FinanceHealth 分类映射）。
- **需服务器/生产**：部署最新提交、应用 049 迁移、真实 WebSocket/Chrome 代理链路验证、前端真实页面回归、生产 PM 同步与 UATPROD 清理、真实脱敏样本/Semgrep/race 等，仍以 docs/plans/local-pg-env-and-server-todo-2026-12-21.md 为准。
---

## 11. 2026-12-22 本地 Redis/RustFS 接入与备份签名

- 安装本地 Redis 8.12.2（便携版，127.0.0.1:6379，密码 Redis4177，TEST_REDIS_URL），接入 internal/testutil.OpenRedis 并补齐真实 Redis 集成测试（webhook dedup/limiter、动作幂等、auth 黑名单/LoginGuard、middleware 限流、redis 客户端）。修复 LoginGuard 子秒锁定、RedisBlacklist 过期语义与内存并发、限流 TTL 原子化等真实 Redis 暴露问题。
- RustFS 端点可用：新增真实 RustFS 可选集成测试并运行通过（UATPROD-local-rustfs- 前缀上传/下载/Stat/Exists/List/SignedURL 后清理），修复 S3Store.Download 惰性读取无法降级 Redis 暂存的问题。
- Backup manifest 增加 HMAC-SHA256 签名与 dry-run 验签（主密钥域分离派生，兼容旧无签名 manifest，报告 signature_verified），补测试与文档。
- 验证：本地 PG+Redis 下全量短测、build/vet、定向非短测、真实 RustFS 集成测试与 gosec/govulncheck 通过。需服务器：生产注入主密钥并接受旧备份重新导出策略、部署最新提交、真实页面/Semgrep/race 等仍见本地环境文档。
---

## 12. 2026-12-22 前后端细节巡检与京东账号配置修正

- **京东账号配置修正**：从配置中心默认项移除 goodser.jd.username/goodser.jd.password（京东/京东移动/京喜账号统一由 login3rd /accounts 管理并远程登录抓 Cookie）；新增  50_remove_legacy_goodser_jd_config.sql 清理遗留 system_config/历史键；补 TestDefaultSpecsDoNotExposeThirdPartyLoginCredentials。
- **前端细节修复**：login3rd 账号字段/状态/平台名/调度任务状态补全、远程登录 WS 新协议兼容、分页上限修复；Webhook 日志字段（response_code/error_msg/retry_count）、批量删除 int64、脱敏空数组崩溃与提交清空问题修复；ShopChecker 价格历史时间筛选、空状态 colspan、周期 24h/168h、meituan_groupbuy；Backup 展示 signature_verified；Rebalance 草案 warnings/估值标签日说明；IA/资产选择器 page_size 统一 100。
- **后端细节修复**：Login3rd RemoteManager.MarkDone 幂等防重复 close/Result 并发安全，远程会话平台/保存失败处理；Goodser REST 路径 inventory_id 覆盖、事务内查询改 Tx 方法、统计自定义区间上界；ServiceNav 错误码 HTTP 状态映射与格式化修复；Ops 可选 JSON 非法请求 400、分页归一化；Retirement/Goodser 可选 JSON 兼容 chunked 绑定与 ListPlans status 校验；Observability alerts limit 1-200 校验。
- **Swagger 覆盖补齐**：美食全部缺失路由（36 路径/68 操作）、Geo 瓦片、Ops 维护/主机接口补注；重建后全库 paths 472、operations 665。
- **验证**：带本地 PG+Redis 全量短测、build/vet、定向非短测（goodser/login3rd/retirement/observability/ops/servicenav/configcenter/settings）通过；前端 typecheck/build 通过；gosec/govulncheck 通过。需部署最新提交与应用 050 迁移。
---

## 13. 2026-12-22 本地全栈与管理员账号验收

- 本地 PostgreSQL 初始化 001–050 迁移与 public schema；创建与生产同用户名同密码哈希的管理员 goodser-integration（bcrypt 哈希与生产导出一致），另建测试管理员 uat_admin/Test123456。
- 本地后端已连接本地 PG + Redis + RustFS 启动于 29090，完成真实 API 全链路验证：pi_check pass=114/fail=0/skip=1，scheduler_check 通过；修正 pi_check 对导入复核“错误行行号进入 pending_review errors”的过期断言。
- 冒烟验证集成动作 145、FinanceHealth budget 分类、Login3rd 平台/账号、Webhook URL 校验、Observability limit 校验、Echo 敏感头过滤、Settings 无 legacy JD 配置、Backup modules、DevelopmentManager 项目均正常；UATPROD-LOCAL 数据清理为 0。
---

## 14. 2026-12-22 本地全栈运行与生产待办归档

- 本地前端 Vite 开发服务已启动于 http://127.0.0.1:3000/（后端 127.0.0.1:29090，API 代理到本地后端），本地 PG 5432 / Redis 6379 / RustFS 可用；本地账号 uat_admin/Test123456 可直接页面登录，goodser-integration 与生产同哈希密码。
- 已在 docs/plans/local-pg-env-and-server-todo-2026-12-21.md 第 3 节登记仍需生产环境/服务器的完整清单：部署最新提交与 048/049/050 迁移、主密钥、PM 同步、真实页面/UATPROD 清理、脱敏样本、WebSocket 代理、Webhook 真实投递、API Key 作用域、备份演练/密钥轮换、Semgrep/race/CI 检查等。