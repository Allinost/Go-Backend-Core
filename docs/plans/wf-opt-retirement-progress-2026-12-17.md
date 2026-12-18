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

## 3. 未完成 / 后续

1. **提交与推送**：后端/前端本轮改动仍未提交（提交时仅暂存相关文件，不使用 `git add -A`，排除 `.tmp/`、`easytier-panic.log`、既有无关项）。
2. **生产部署**：生产服务器仍不可达/未部署；需按 runbook 部署后端/前端，应用 `045_ia_insight_snapshot.sql` 与 `046_retirement_plan.sql`；注意生产 `/migrate/schema/migrations` 挂载仅列 001–027 的遗留问题；生产写入验收仅使用 `UATPROD-` 前缀并经 API 清理。
3. **生产 Webhook IA 标签**仍未配置（`ia` + `price_alert/maturity_alert/risk_alert`），上一轮文档已记录。
4. 真实券商脱敏对账单与专用 SQL/XSS 扫描器仍缺（历史遗留，非本轮阻塞项）。
5. 个人健康管理 `zzz/wellness` 仅完成规划文档与退休可选 Provider 预留，尚未实现代码（M1/M2/M3 待立项）。
