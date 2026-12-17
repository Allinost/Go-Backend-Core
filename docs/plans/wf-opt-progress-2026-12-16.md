# WF-OPT（Wealthfolio 对标优化）进度与未写入记录

> 日期：2026-12-16
> 关联生产项目管理：Go-Backend-Core 项目，里程碑 `WF-OPT`（id=7），任务 `WFO-01..WFO-34`（id 177 起）。

## 1. 生产项目管理写入状态

- 已成功写入：
  - 创建里程碑 `WF-OPT`「Wealthfolio 对标优化（健康中心/成本批次/规划）」。
  - 通过 `POST /api/v1/developmentmanager/projects/1/tasks/import` 幂等导入 34 个任务 `WFO-01..WFO-34`（created=34）。
- 未能写入（原因：`go.hailong.site:8408` 连接超时，生产网络当前不可达）：
  - 原计划将 `WFO-01/02/03/04/06/07` 从 `todo` 更新为 `doing` 并写进度日志。
  - 待网络恢复后需补写的进度日志内容：

| 任务 | 目标状态 | 待补写日志 |
|---|---|---|
| WFO-01 | doing | 已实现 Checker 接口、Finding 模型、注册机制与 finance.health 权限（zzz/financehealth/checks.go、model.go、permissions.go）；短测通过。PG 集成待网络恢复后验证，尚未部署。 |
| WFO-02 | doing | 已实现 financehealth 模块与 GET /findings、POST /run、GET /dismissals、POST /findings/dismiss、POST /findings/fix；RBAC 权限播种、主体过滤与管理员专属检查隔离已完成；短测通过，PG/生产待验证。 |
| WFO-03 | doing | 已实现账务/汇率/账户检查器：凭证分录不足、同币种或跨币种不平衡、账户余额与已过账分录不一致、流水外部幂等键重复、缺汇率与超过 7 天过期汇率；短测通过，PG 待重试。 |
| WFO-04 | doing | 已实现扩展检查器：IA 负持仓与已确认流水重放不一致、美食储值桥接不一致、保险待缴保费逾期、调度最近一次失败、API Key 已过期/7 天内即将过期；短测通过，PG 待重试。 |
| WFO-05 | doing | 前端 `Go-Frontend-Core` `971c02e` 新增「财务健康」页面（`/modules/zzz/financehealth`，侧边栏配置 v7 迁移）与仪表盘健康摘要卡片：汇总/严重级别计数、分类/级别筛选、显示已忽略、findings 列表（详情/实体/忽略信息/跳转）、立即检查、忽略备注、自动修复按钮（按 `finance.health.update` 显隐）、忽略记录列表；仪表盘卡片按 `finance.health.read` 显隐；后续修复 `navigate_to` 旧短路径（`/asset`、`/ia` 等）到前端模块路由的映射并添加旧路径兼容重定向；本地 typecheck/build 通过（13.27s，1586 modules；修复后 17.13s，1590 modules）；真实页面回归待网络恢复。 |
| WFO-06 | doing | 已实现忽略项（finding_key + data_hash 绑定，数据变化自动失效）、fetch_fx 安全自动修复与修复日志表；dismiss/fix 重新校验当前 finding；短测通过，PG/真实修复待验证。 |
| WFO-07 | doing | 已编写检查器注册/hash/汇总/权限播种单测与 TestFinanceHealthCheckersPostgres；短测和 go build 通过；2026-12-16 网络恢复后 PG 测试 `./zzz/financehealth`（-p 1）通过 59.5s；真实页面待后续。 |
| WFO-08 | doing | 新增 internal/modules/backup、033_backup_job.sql、模块化导出 manifest/表与模块 checksum/RustFS(及 MinIO/内存降级)存储/异步任务 API；单测通过，PG/生产待验证。前端 `Go-Frontend-Core` 新增「备份与恢复演练」页面（`/modules/zzz/backup`，管理员可见，侧边栏配置 v11 迁移）：模块目录与模块选择/全量导出、任务列表筛选分页与详情报告、manifest/data 临时产物地址获取与复制；本地 typecheck/build 通过（17.99s，1608 modules）；真实页面回归待网络恢复。 |
| WFO-09 | doing | 实现只读恢复 dry-run（manifest/大小/SHA256/逐表校验/迁移版本/表字段兼容性报告），新增演练报告模板；单测通过，真实生产演练未执行。前端「备份与恢复演练」页面支持填入 export 任务的 manifest_key 执行 dry-run，展示 ok/checksum/migration 兼容/表行/归档大小/缺失表/字段差异/警告/问题报告；本地 typecheck/build 通过（17.99s，1608 modules）；真实页面与生产演练待网络恢复。 |
| WFO-10 | doing | 新增 internal/pkg/dataquality 统一契约；IA 收益/风险与资产-IA 对账结果增加 metrics/data_quality/warnings/as_of/method/na_reason、xirr_window、annualized_window、drawdown_detail；短测与构建通过，生产验收待执行。前端 `Go-Frontend-Core` 收益率/风险指标页展示指标质量契约（统一 `MetricQualityPanel`：data_quality/警告/N/A 原因/口径表）、XIRR 窗口、回撤与年化窗口明细；风险卡片对 N/A 指标显示原因而非 0 值；资产总览 IA 对账卡片同样展示 metrics/data_quality/warnings/口径及无关联账户 N/A 原因与未关联 IA 账户提示；本地 typecheck/build 通过（11.95s/1596 modules；对账展示 12.16s/1620 modules）；真实页面回归待网络恢复。 |
| WFO-11 | doing | 新增 `/zzz-ia/analytics/attribution`：投入/取出/划转/净外部流、分红/已实现/未实现/FX/费用/税/残差分项、分币种敞口与汇率明细、统一 metrics 质量契约、残差容差超限 partial 警告；短测通过，PG/生产待验证。前端 `Go-Frontend-Core` 新增「绩效归因」解释面板（收益与风险 → 绩效归因，`AttributionView.vue`：期初/期末资产、净外部流、总损益、残差校验、分项卡片与恒等式校验、分币种敞口/汇率/FX 明细表、指标质量契约表；本地 typecheck/build 通过（15.44s，1593 modules）；真实页面回归待网络恢复）。 |
| WFO-12 | doing | 新增 034 迁移与导入批次/逐行待复核表；CSV/JSON 行级宽松解析，问题行入待复核队列；新增批次/行列表、确认、忽略、修正重导 API；短测通过，2026-12-16 PG 套件 `./zzz/ia`（399.2s）通过，生产待部署。 |
| WFO-13 | doing | 前端 `Go-Frontend-Core` `631c348` 新增「导入待复核」页签（`ImportReviewView.vue`，支持批次/状态/账户筛选分页、复核明细、确认/忽略带备注、修正重导编辑解析字段、`duplicate` 提示）；`ImportView` 结果增加 `batch_id/pending_review` 展示与「去复核」跳转；本地 typecheck/build 通过（12.31s，1567 modules）；真实页面回归与 `UATPROD-` 联调验收待网络恢复后执行。 |
| WFO-14 | doing | 新增 internal/services/marketdata Provider 注册表（优先级/启用/独立断路器/健康快照）；资产 FX 同步与 IA quote Registry 接入并按优先级 fallback；新增 FX Provider 健康/更新 API 与 IA quote Provider 健康 API；FX Provider 启用/优先级通过配置中心 `system_config`（`marketdata.fx.providers`）持久化，启动加载并在保存失败时回滚（本地新增持久化/回滚单测通过，真实 PG 重启加载待验证）；短测通过，2026-12-16 `TestSyncFxRatesPostgres` PG 通过（65.1s），生产待验证。前端 `Go-Frontend-Core` 新增「市场数据源」页面（侧边栏配置 v9 迁移）：FX Provider 健康/熔断/统计展示与启用/优先级调整、IA 行情 Provider 健康展示、FX 解析器表单与结果解释（推导/路径/来源/过期/警告），汇率页提供入口并提示配置持久化；本地 typecheck/build 通过（14.91s，1600 modules；本轮主题变量同步后 12.06s/1624 modules）；真实页面回归待网络恢复。 |
| WFO-16 | doing | 新增 FXResolver：历史日期最近可用、直接/反向/传递推导、多日期合成告警、过期标记、GBp/GBX 归一化；新增 /zzz-asset/fx-rates/resolve 并接入记账/保险汇率查询；FX Provider 配置持久化与手动汇率优先已接入；短测通过，PG/生产待验证。前端「市场数据源」页面提供 FX 解析器交互（base/quote/date/max_stale_days）并展示归一化结果、推导路径、来源、过期标记与警告；本地 typecheck/build 通过（14.91s，1600 modules；本轮 12.06s/1624 modules）；真实页面回归待网络恢复。 |
| WFO-15 | doing | 新增 035 迁移：资产 canonical_ticker/MIC/asset_class/region/provider_symbols；创建/更新自动派生并保留自定义；行情与 K 线（定投模拟/MA 技术标志）均支持 provider symbol override，K 线优先使用 eastmoney 覆盖 secid 并支持多候选/去重/默认映射回退与非标准市场；手动汇率优先已落地；短测通过（含 `TestKlineSecidCandidatesProviderOverride`），2026-12-16 `./zzz/ia` PG 套件（含 035 迁移重放，399.2s）通过，生产待验证。前端 `Go-Frontend-Core` 标的编辑页新增规范标识/交易场所 MIC/统一资产分类/地区/Provider Symbol 覆盖编辑与列表展示，解析标的时自动回填规范化字段（仅空值回填、不覆盖自定义），保存时空值不发送以保留后端自动派生/自定义逻辑；本地 typecheck/build 通过（11.72s，1593 modules）；真实页面回归待网络恢复。 |
| WFO-17 | review | 新增 038 迁移（环境库已存在并行 036/037，顺延为 038）与 zzz_ia_lot：FIFO 重放生成/平仓批次、剩余份额/成本/已实现收益；新增 /lots 与 /tasks/backfill-lots 回填校验 API；短测与构建通过，2026-12-17 `TestFIFOLotsAndBackfillPostgres` PG 通过（58.06s），开发库已应用 038；生产部署/回填待后续。 |
| WFO-18 | doing | 扩展成本法 wa/wac/fifo/lifo/hifo 与批次消耗顺序；送转/拆股按比例调整批次份额与单位成本；DRIP 批次；新增 039 迁移与 `POST /zzz-ia/transfers` 账户间证券转移（配对流水、结转成本、无已实现收益、删除配对恢复）；短测与构建通过；2026-12-17 开发库已应用 039，`TestCostMethodsCorporateActionsTransferPostgres` 与 FIFO 回归通过（170.3s），完整 `./zzz/ia` PG 套件 567.0s 通过；生产待部署。 |
| WFO-19 | doing | 后端 `GET /zzz-ia/lots` 增强：LEFT JOIN 返回 `account_name/asset_code/asset_name`，summary 按 account/asset/method/status 过滤统计；前端 `Go-Frontend-Core` 新增「成本批次」Tab（`LotsView.vue`、类型与 API 封装，含筛选/汇总/分页/回填按钮权限隐藏）；本地后端 `go build`/`go test -short ./zzz/ia` 通过，前端 typecheck/build 通过；真实页面回归与 PG 待网络恢复后执行。 |
| WFO-20 | doing | 新增 `zzz-goals` 模块与 040 迁移：`zzz_goal` / `zzz_goal_account_share`；目标 CRUD、账户份额全量替换、资产与 IA 账户当前价值 CNY 估值（含汇率缺失告警、跨目标 100% 份额校验）、RBAC 权限 seed 与主体成员访问范围；本地单测/构建通过；2026-12-17 开发库已应用 040，`TestGoalsCRUDValuationProjectionPostgres` / 完整 `./zzz/goals` PG 包通过（57.8s）；生产待部署。 |
| WFO-21 | doing | Goals 三情景储蓄投影（保守/基准/乐观）、所需每月投入、25/50/75/100% 里程碑与基准月度曲线、`GET /zzz-goals/:id/projection` 与 `/export.csv` CSV 导出；本地单测通过；2026-12-17 PG 用例（含投影/CSV）通过；本地真实页面回归通过；生产待部署。 |
| WFO-23 | doing | 新增 `zzz-wealth` 模块与 `GET /zzz-wealth/overview`：资产账户/独立条目与投资分析账户统一 CNY 聚合，关联 IA 包装账户去重与余额差异对账（ok/diff/missing），缺汇率告警，统一 dataquality 指标；本地单测/构建通过；2026-12-17 `TestWealthOverviewAggregationPostgres` / 完整 `./zzz/wealth` PG 包通过（55.5s）；本地真实页面回归通过；生产待部署。 |
| WFO-22 | doing | 前端 `Go-Frontend-Core` `c823df7` 新增「理财目标」页面（`/modules/zzz/goals`，侧边栏默认配置 v5 迁移）：列表汇总/筛选/分页、新建/编辑/删除、目标详情（份额估值与账户份额编辑：资产账户/投资账户）、三情景投影（基准所需月投、里程碑、SVG 曲线、月度数据表、`as_of/months` 参数）、CSV 导出；按 `goals.read/create/update/delete` 控制按钮；本地 typecheck/build 通过（13.61s，1571 modules）；真实页面回归与 `UATPROD-` 联调待网络恢复。 |
| WFO-24 | doing | 前端 `Go-Frontend-Core` `820a309` 新增「财富总览」页面（`/modules/zzz/wealth`，侧边栏配置 v6 迁移）与仪表盘卡片：总资产/总负债/净资产/流动资产/投资市值，主体筛选，资产流动性/账户类型/币种拆分，关联对账（ok/diff/missing）与投资账户/指标质量下钻弹窗，`data_quality`/warnings 展示；仪表盘卡片按 `wealth.read` 权限显隐并链接详情；本地 typecheck/build 通过（12.84s，1575 modules）；真实页面回归待网络恢复。 |
| WFO-25 | doing | 新增 041 迁移与 `zzz-rebalance` 模块：资产账户/条目增加 `asset_class` 字段与 CRUD 透传；配置模型 CRUD、目标权重全量替换（合计 100%、重复分类/百分比校验、覆盖容忍阈值）、RBAC 与主体成员访问范围；本地单测/构建通过；2026-12-17 开发库已应用 041，PG 用例通过（完整 `./zzz/rebalance` 106.9s）；生产待部署。 |
| WFO-26 | doing | 新增 042 迁移 `zzz_rebalance_draft` 与再平衡工作表：按资产分类聚合资产账户/独立条目/IA 持仓与现金（关联 IA 包装账户去重、缺汇率告警），对比目标权重输出当前占比/偏离/容忍阈值/是否触发/买卖建议/交易金额；新增 `GET /profiles/:id/worksheet`、`/worksheet.csv`、`POST/GET /profiles/:id/drafts`、`GET/DELETE /drafts/:id`；2026-12-17 开发库已应用 042，`TestRebalanceWorksheetDraftPostgres` 通过（56.4s）；本地真实页面回归通过；生产待部署。 |
| WFO-27 | doing | 前端 `Go-Frontend-Core` `547f7eb` 新增「资产再平衡」三步工作区（`/modules/zzz/rebalance`，侧边栏配置 v8 迁移）：步骤1 配置模型列表/筛选/分页与 CRUD；步骤2 目标权重编辑（资产分类/目标比例/容忍阈值、合计 100% 校验、保存）；步骤3 工作表（`as_of` 计算、总资产/触发数/交易总额/数据质量、偏离/触发/买卖建议表、CSV 导出）与草案（保存当前、列表、详情快照、删除）；按 `rebalance.*` 权限控制操作；本地 typecheck/build 通过（13.82s，1590 modules）；真实页面回归与 `UATPROD-` 联调待网络恢复。 |
| WFO-31 | doing | 新增 financehealth/goals/wealth/rebalance/observability/backup 27 个 MCP/OpenClaw 集成动作；只读 `owner:read`、写动作 `owner:write` + `Mutating=true` 复用幂等与集成审计日志；单测/构建通过，生产 API Key/MCP 调用与审计验收待网络恢复后执行。前端集成管理新增「动作目录」页签：读取 `/integration/actions`，按名称/说明、作用域、只读/写入筛选，展示作用域、Mutating 标记、MCP 工具名与参数 Schema；本地 typecheck/build 通过（12.87s，1608 modules）；真实页面回归待网络恢复。 |
| WFO-28 | doing | 新增 043 迁移（预算组/分类项/单月覆盖）与接口：预算组 CRUD、分类项全量替换、单月覆盖替换/清除、月度计划计算（默认月预算/单月 override/未用预算结转 12 个月上限/实际支出/剩余/使用率/超支）、源月覆盖复制到目标月；本地单测/构建通过；2026-12-17 开发库已应用 043，`TestBudgetGroupPlanAndInsightsPostgres` 通过（59.2s，修正 rollover 结转预期），完整 `./zzz/asset` PG 包通过（884.2s）；生产待部署。 |
| WFO-29 | doing | 新增 `GET /zzz-asset/spending-insights`：窗口内总支出/月均/环比、Top 分类占比与环比、月度趋势（含每月最高分类）、最大单笔支出与摘要 highlights；复用已过账费用凭证口径；单测/构建通过；2026-12-17 PG 用例通过；本地真实页面回归通过；生产待部署。 |
| WFO-30 | doing | 前端 `Go-Frontend-Core` `59c1d45` 预算 Tab 升级：默认「预算组月度计划」（预算组 CRUD、主体/状态、分类项配置、单月覆盖保存/清除、月度计划汇总与结转/使用率表、复制月份）、「支出洞察」（主体/月份/月数/TopN 筛选、汇总卡片、摘要、Top 分类、月度趋势条、最大单笔）、并保留「旧版预算与分类规则」按需加载；类型/API 封装对齐 043 接口；本地 typecheck/build 通过（12.39s，1582 modules）；真实页面回归待网络恢复。 |
| WFO-32 | doing | 新增 044 迁移与 `zzz-observability` 模块：财务健康/调度/备份/导入待复核统一状态快照、Prometheus 指标、Webhook 告警扫描（critical/error findings + 近 24h 失败备份，tag=`observability`，12h 冷却去重）、`observability_alert_scan` 15m 调度任务、`observability.status/scan` 集成动作；本地单测/构建通过；2026-12-17 开发库已应用 044，`TestObservabilitySnapshotPostgres` / 完整 `./zzz/observability` PG 包通过（51.7s）。前端「可观测性」页面本地真实页面回归（390/1366/3840）通过；生产待部署（需 Webhook 标签 `observability`）。 |
| WFO-33 | doing | 本地可执行部分已完成：新增 `scripts/wfopt-local-verify.sh`/`.ps1` 与 `docs/plans/wf-opt-local-regression-2026-12-17.md`；最终复跑脚本确认后端 `go build ./...`、`go test -short -p 1 -timeout 600s ./...` 全仓库通过；前端 `npm run build` 通过（11.51s，1590 modules）；前端 `npm run typecheck` 在此前各提交均通过，但最终脚本复跑时被并行 `NKUI` 工作区未提交改动（`Tabs.vue` TS2345）阻塞，非本轮代码、未触碰 NKUI；PG 集成测试、真实页面回归、真实券商对账单与生产恢复演练仍待网络恢复/后续窗口执行。 |
| WFO-34 | doing | 发布说明与风险登记：`docs/plans/wf-opt-release-notes-2026-12-17.md`（范围、提交/迁移清单、风险登记 R-01..R-08、回滚/发布检查、验收摘要）已完成本地收尾；生产项目管理状态回写清单已整理，待网络恢复后按实际验证结果同步。 |

- 2026-12-16 网络恢复后已复测：开发库 PG 测试通过（financehealth 59.5s、backup 50.6s、ia 399.2s、asset fx sync 65.1s），生产 Web/API `go.hailong.site:8408` 可达，服务已部署至 `8ba9a01`/迁移 035，健康检查与全部新增只读接口（financehealth/backup/providers/attribution/assets/import review）返回 200。
- 2026-12-17 已通过生产 API 补写项目任务状态与进度日志：WFO-01/02/03/04/06/08/09/10/11/12/14/15/16 → `review`；WFO-07、WFO-17 → `doing`；其余保持 `todo`。
- WFO-17 本地短测与构建通过；2026-12-17 开发库 `_migrations` 检查确认已应用至 38（并行 036_ia_account_fee_rates、037_ia_position_import_and_cash_link，加 038_ia_lot），并已执行 `TestFIFOLotsAndBackfillPostgres` 通过（58.06s）；尚未部署生产 038 与执行生产回填。
- 2026-12-17 结构与迁移检查：生产管理 API `/migrate/tables` 显示已有 `zzz_ia_opening_positions`、`zzz_ia_position_snapshots` 与账户 `etf_commission_rate/extra_fee_rate`（对应并行 036/037），但 `zzz_ia_lot` 尚不存在（038 未应用）；生产 `/migrate/schema/migrations` 当前只列出 001–027 文件，部署时需确认服务器迁移目录完整并包含 038/039 后再执行迁移与校验。
- WFO-18 本地短测（`go build ./...`、`go test -short ./zzz/ia`、批次顺序/拆股成本不变/成本法白名单/转移成本单测）通过；已编写 `TestCostMethodsCorporateActionsTransferPostgres`，开发库迁移 039 与 PG 定点测试待开发库网络恢复后执行；尚未部署生产。
- 2026-12-17 执行开发库迁移 039 时开发库连接再次超时（10.144.144.10:58432），待恢复后补执行迁移与 PG 测试，文档不提前标记通过。
- WFO-20/21 后端已实现：新增 `zzz/goals` 模块（路由 `/api/v1/zzz-goals`）与 `040_goals.sql`，覆盖目标 CRUD、账户份额、资产/IA 账户估值、三情景投影、里程碑与 CSV 导出；`go build ./...`、`go test -short ./zzz/goals` 通过（校验/默认值、零收益情景、里程碑、CSV、复利/所需月投、三情景顺序、RBAC 权限 seed）；已编写 `TestGoalsCRUDValuationProjectionPostgres`，迁移 040 与 PG 测试待开发库恢复后执行。生产 API 同步与部署仍待网络恢复。文档：`docs/modules/goals/index.md`。
- WFO-23 后端已实现：新增 `zzz/wealth` 模块（路由 `/api/v1/zzz-wealth`，权限 `wealth.read`）与 `GET /overview`，统一资产账户/独立条目与投资分析账户 CNY 口径，关联 IA 包装账户去重并输出对账差异/缺失与 `dataquality` 指标；`go build ./...`、`go test -short ./zzz/wealth` 通过（聚合去重与一致性、匹配无差异、权限 seed）；已编写 `TestWealthOverviewAggregationPostgres`，PG 测试待开发库恢复后执行；生产待部署。文档：`docs/modules/wealth/index.md`。
- WFO-25 后端已实现：新增 `041_rebalance.sql` 与 `zzz/rebalance` 模块（路由 `/api/v1/zzz-rebalance`，权限 `rebalance.read/create/update/delete`）：资产账户/条目增加 `asset_class` 字段并在创建/更新/查询透传；配置模型 CRUD 与目标权重全量替换（分类唯一、比例 0-100、合计必须 100%、默认偏离阈值与分类覆盖容忍阈值、主体成员访问范围）；`go build ./...`、`go test -short ./zzz/rebalance`、`go test -short ./zzz/asset` 通过；已编写 `TestRebalanceProfilesAndTargetsPostgres`，迁移 041 与 PG 测试待开发库恢复后执行；生产待部署。文档：`docs/modules/rebalance/index.md`。
- WFO-26 后端已实现：新增 `042_rebalance_draft.sql`（草案 JSON 快照）与工作表计算/草案/CSV：分类聚合去重关联 IA 包装账户、缺汇率告警、目标偏离与容忍阈值、买卖建议与交易金额、`dataquality` 指标；新增 worksheet/worksheet.csv/drafts 接口；`go build ./...`、`go test -short ./zzz/rebalance` 通过（新工作表用例含 CSV）；已编写 `TestRebalanceWorksheetDraftPostgres`，迁移 042 与 PG 测试待网络恢复后执行；生产待部署。
- WFO-31 后端已实现：为 financehealth（4）、goals（7）、wealth（1）、rebalance（8）、backup（5）注册 25 个 MCP/OpenClaw 集成动作；只读使用 `owner:read`，写动作 `owner:write` + `Mutating=true` 自动走幂等缓存；所有调用沿用 integration 网关的审计日志与 MCP 工具名转换；本地单测与构建通过（各模块 `integration_actions_test.go`），生产 API Key/MCP 与审计验收待网络恢复后执行。文档：`docs/modules/integration/wfo-tools.md`。
- WFO-28/29 后端已实现：新增 `043_budget_plan.sql` 与预算组/月度计划/单月覆盖/复制/支出洞察接口（`/zzz-asset/budget-groups*`、`/zzz-asset/spending-insights`）；单测 `TestBudgetMonthHelpers`、`TestComputeBudgetGroupPlanRolloverOverrideAndSpend`、`TestBuildSpendingInsights` 及 `go test -short ./zzz/asset`、`go build ./...` 通过；已编写 `TestBudgetGroupPlanAndInsightsPostgres`，迁移 043 与 PG 测试待网络恢复后执行；生产待部署。文档：`docs/modules/asset/09-budget-planning-insights.md`。
- WFO-32 后端已实现：新增 `044_observability.sql` 与 `zzz/observability` 模块（路由 `/api/v1/zzz-observability`）：`GET /status`、`GET /alerts`、`POST /alerts/scan`、`GET /metrics`；统一财务健康/调度/备份/导入待复核状态与 Prometheus 指标；告警扫描覆盖财务健康 critical/error findings 与近 24h 失败备份，通过 Webhook 标签 `observability` 发送并按 `alert_key+data_hash` 12h 冷却去重，无目标时静默跳过；注册 `observability_alert_scan` 15m 调度任务与 `observability.status/scan` 集成动作；单测/构建通过，已编写 `TestObservabilitySnapshotPostgres`，迁移 044 与 PG 测试待网络恢复后执行；生产待部署（需配置标签 `observability` 的活跃 Webhook 才能实际投递）。文档：`docs/modules/observability/index.md`。
- 生产更新执行步骤、构建/迁移/重启/验收/回滚命令已保存到 [`docs/plans/prod-update-runbook-2026-12-16.md`](prod-update-runbook-2026-12-16.md)；生产直接拉取 `feature-V3` 后按该手册执行即可。

## 2. 明确不吸收的 Wealthfolio 部分

以下部分按已批准方案不吸收，后续阶段继续保持：

- 不引入 SQLite 本地数据库、Tauri 桌面壳、本地优先/离线同步架构。
- 不用 Activity 单表模型替代 Go-Core 复式记账凭证与分录账本。
- 不引入桌面 Addon SDK。
- 不自建云端券商账户聚合/券商直连，不替代现有券商对账单导入与 MCP/OpenClaw 权限模型。

继续保留：Go 模块化单体、PostgreSQL/Redis/RustFS、复式凭证、RBAC 财务主体隔离、MCP/OpenClaw scopes 与审计。

## 3. 当前 WF-OPT 代码阶段进展

- 2026-12-16 提交：
  - `9d3eb8b` feat(financehealth): add finance health center checkers and APIs
  - `8e6dae1` feat(backup): add modular export manifest and restore dry-run
  - `03aa3cd` feat(ia): add unified metric data quality contract
  - `0e0311d` feat(ia): add performance attribution with multi-currency FX split
  - `8ac6157` feat(ia): add import batch review queue and reimport APIs
  - `2328b46` feat(marketdata): add shared provider registry and FX resolver
  - `8ba9a01` feat(ia): add canonical asset metadata and provider symbol overrides
  - `809cb01` feat(ia): add FIFO cost lots and backfill validation
- 2026-12-17 提交：
  - `44b12e7` docs(ia): record FIFO lot migration 038 and PG verification
  - `ce858fe` feat(ia): add LIFO/HIFO/WAC costs, corporate actions and transfers
  - `789c5f2` docs(deploy): update WFO-18 runbook and commit baseline
  - `969d240` feat(goals): add goals valuation projections and CSV export
  - `d7905c8` feat(wealth): add unified wealth overview with deduplication
  - `eb1afd4` feat(rebalance): add asset class fields and allocation profile model
  - `09a4547` feat(rebalance): add worksheet calculation drafts and CSV export
  - `4ee55a6` feat(integration): register finance MCP actions for new modules
  - `5288a0a` feat(budget): add budget groups monthly rollover and spending insights
  - `8e8d132` feat(observability): add unified status metrics and webhook alerts
  - `26d5f22` docs(verify): add WF-OPT local regression record and release notes
  - `4d350cc` feat(ia): enrich lots API and record server-network todo
  - 前端 `2e0da37` feat(ia): add cost lots tab and lot API types（Go-Frontend-Core）
  - 前端 `631c348` feat(ia): add import review tab and pending review flow（Go-Frontend-Core）
  - `c25cd73` docs(deploy): record server-network todo and WFO-19 local changes
  - `608e84c` docs(progress): record WFO-13 frontend import review implementation
  - 前端 `c823df7` feat(goals): add goals page with shares and projection（Go-Frontend-Core）
  - `1b4652a` docs(progress): record WFO-22 goals frontend implementation
  - 前端 `820a309` feat(wealth): add unified wealth overview page and dashboard card（Go-Frontend-Core）
  - `b0cbf0b` docs(progress): record WFO-24 wealth frontend implementation
  - 前端 `59c1d45` feat(asset): add budget groups plan and spending insights UI（Go-Frontend-Core）
  - `07706b1` docs(progress): record WFO-30 budget UI implementation
  - 前端 `971c02e` feat(financehealth): add health center page and dashboard card（Go-Frontend-Core）
  - `f23cacb` docs(progress): record WFO-05 finance health frontend implementation
  - 前端 `547f7eb` feat(rebalance): add three-step rebalance workspace page（Go-Frontend-Core）
  - `3fced98` docs(verify): record frontend task progress and NKUI WIP typecheck blocker
  - 前端 `eb10b6f` fix(financehealth): map legacy navigate paths and add route redirects（Go-Frontend-Core）
  - `613e034` fix(frontend-docs): record finance health navigation fix and refresh local status
  - 前端 `34da102` feat(ia): add performance attribution explanation panel（Go-Frontend-Core）
  - `90cee87` feat(ia-docs): record performance attribution frontend panel
  - 前端 `546ca0f` feat(ia): add canonical asset metadata and provider override editing（Go-Frontend-Core）
  - `629068a` feat(ia-docs): record canonical asset editing frontend
  - 前端 `b42698a` feat(ia): show data quality contract in returns and risk views（Go-Frontend-Core）
  - `fa80367` feat(ia-docs): record data quality frontend display
  - 前端 `50b9fe1` feat(marketdata): add provider health and FX resolver page（Go-Frontend-Core）
  - `e41882e` feat(marketdata-docs): record provider health and FX resolver frontend
  - 前端 `7175d6f` feat(observability): add observability status alerts and metrics page（Go-Frontend-Core）
  - `2fa5992` feat(observability-docs): record observability frontend page
  - 前端 `edf8043` feat(backup): add backup export and restore dry-run page（Go-Frontend-Core）
  - `4d8af46` feat(backup-docs): record backup and restore dry-run frontend page
  - 前端 `ff9ad13` feat(integration): add MCP action catalog tab（Go-Frontend-Core）
  - `f58be9f` feat(integration-docs): record MCP action catalog frontend
  - `83dd2d5` / `200d959` docs(verify): record local verify and NKUI baseline status
  - 前端 `6117dda` feat(asset): show reconciliation data quality contract（Go-Frontend-Core）
- 2026-12-17 本地继续完善（离线可执行项）：
  - `3a9b4f3` feat(finance): persist fx provider config and reuse kline symbol overrides；前端 `f561581` fix(theme): align NKUI runtime tokens and provider config hint（Go-Frontend-Core）
  - IA K 线请求复用 `provider_symbols.eastmoney` 覆盖（`zzz/ia/analytics.go`、`advice.go`，新增 `TestKlineSecidCandidatesProviderOverride`）；
  - 资产 FX Provider 启用/优先级持久化到配置中心 `system_config`（`zzz/asset/fx_provider_config.go`、模块启动加载、保存失败回滚；新增 `TestFxProviderConfigPersistsViaConfigCenter`、`TestFxProviderConfigSaveFailureRollsBack`）；
  - 主前端同步 NKUI 运行时主题变量（`src/styles/_tokens.scss`、`_theme.css`，修复 `$nk-blur-md` 等变量缺失导致的构建失败）并更新市场数据源页持久化提示；
  - 文档清理：IA 批次/成本法/公司行动、架构概览、导入待复核、asset 模块限制、FX 同步 Provider 行为、servicenav 前端状态等过期说明已更新。
  - `4452b37` fix(ia): handle null snapshot jsonb in attribution and fix pg test placeholders（真实页面回归发现的归因 500 修复；PG 测试占位符/预算结转预期修正；新增 `TestAttributionLatestFullSnapshotNullJSONBPostgres`）。
  - 网络恢复后（2026-12-17）：开发库迁移 039–044 应用完成（max=44），全部待跑与受影响包 PG 回归通过；本地真实页面回归 16 页面 × 390/1366/3840 通过（记录 `wf-opt-page-regression-2026-12-17.md`）；生产 PM 已按已验证结果补写日志（不提前标记 done）。
  - 生产验收完成（2026-12-17）：服务器拉取最新前后端（含 NKUI）并重启，生产数据库 applied=44；只读接口、FIFO 回填（validated=true/errors=[]）、`UATPROD-20261217-1282` Goals/再平衡/预算组 CRUD/投影/CSV/草案与清理残留 0、MCP owner:read Key tools/list 55 工具 + tools/call 成功、备份 auth 导出任务 id=1 + restore dry-run ok/checksum/migration 兼容通过、Webhook Gogs 标签 scheduler/observability + 实测发送 success=1、管理员 16 页面 ×3 视口与 viewer 10 页面权限回归全部通过；WFO-01..34 生产 PM 状态已推进 `done`。详见 [`wf-opt-prod-acceptance-2026-12-17.md`](wf-opt-prod-acceptance-2026-12-17.md)。遗留非阻塞：真实券商脱敏样本、专用 SQL/XSS 扫描、维护窗口全量导出、服务器迁移目录挂载修正（接口仅列 001–027 但 DB applied=44）。
- 生产更新执行手册：[`prod-update-runbook-2026-12-16.md`](prod-update-runbook-2026-12-16.md)。
- 2026-12-17 第二轮（本地完成、生产待部署）：
  - 后端 `2c9e98c` feat(ia): add scheduled insight snapshots and fix webhook routing tags；前端 `65a5f4c` feat(nav): merge finance modules into asset/ia/ops tabs and cache IA insights。
  - 导航融合：资产管理页 4 组导航嵌入 Goals/Wealth/FinanceHealth/Rebalance；IA 5 组导航 + 数据与任务子页签嵌入 MarketData；系统状态嵌入 Observability、系统维护嵌入 Backup、主机台账增加联动入口；侧边栏 v12、旧路径重定向。
  - IA 定时快照：迁移 045、快照服务与中心调度 `zzz_ia_insight_refresh`（cron `0 50 16 * * *`），GET 只读缓存 / POST 手动刷新 / 失败保留成功快照；前端三页本地筛选无刷新按钮。
  - Webhook 路由：修复 IA 3 处空标签广播；新增 `internal/modules/webhook/routing.go` 标签常量，全仓调用点审计。
  - 本地验证：`go vet ./...`、`go test -short -p 1 ./...`、PG `TestInsightSnapshotRoundTripPostgres`（60.0s）、开发库迁移 45/45、本地 16:50 调度 success=4/4、手动刷新 2/2 失败保留、真实页面 14 用例 × 390/1366/3840 全通过。
  - 文档：`gbc-module-architecture-plan-2026-12-17.md`、`wf-opt-restructure-and-insight-cache-2026-12-17.md`、`wf-opt-notification-routing-2026-12-17.md`；测试矩阵 WFO-BE-92..95。

### 3.1 WFO-08 / WFO-09 备份导出与恢复 dry-run

- 新增迁移 `033_backup_job.sql`：持久化导出与恢复 dry-run 任务。
- 新增模块 `internal/modules/backup`（路由 `/api/v1/backup`）：
  - `GET /modules` 逻辑模块目录（asset/finance/ia/food/development/auth/login3rd/shopchecker/geo/goodser/system）。
  - `POST /exports` 创建异步模块化导出任务；`GET /jobs`、`GET /jobs/:id`、`GET /jobs/:id/artifact` 查询任务与签名地址。
  - `POST /restore/dry-run` 只读校验 manifest、大小、SHA256、逐表行数/校验和、目标库迁移版本与表字段差异，返回可解释报告。
  - 权限 `ops.backup.read`、`ops.backup.execute` 幂等播种（默认仅管理员通配权限可用）。
- 复用 `internal/services/migrate` 的 dump/DBAdapter，不新增重复导出器；导出产物写入 RustFS（无 RustFS 时降级 MinIO，本地/测试降级内存存储）。
- 新增文档：`docs/modules/backup/index.md`、`docs/plans/production-backup-restore-drill-template.md`。
- 校验：
  - `go build ./...` 通过。
  - `go test -short ./internal/modules/backup ./cmd/server` 通过（服务导出/dry-run/篡改检测/迁移与字段漂移/模块目录与权限单测）。
  - `TestPostgresJobStoreCRUD` 与 `TestFinanceHealthCheckersPostgres` 已编写，受 `10.144.144.10:58432` 连接超时影响尚未执行通过。
