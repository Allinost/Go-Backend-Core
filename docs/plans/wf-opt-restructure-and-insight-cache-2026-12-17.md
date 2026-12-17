# WF-OPT 第二轮：模块融合、子 Tab 重组与 IA 定时快照（2026-12-17）

> 后端提交 `2c9e98c`（feature-V3），前端提交 `65a5f4c`（Go-Frontend-Core，已 rebase 合并并行提交 `b851c16` 账户费率/价格精度/全局 OpenClaw 密钥入口改动并重新 typecheck/build）。
> 本地验证全部通过；**生产尚未部署本轮改动**，待按文末步骤部署并应用迁移 045 后复验。

## 1. 需求对照（用户 8 点）

| # | 需求 | 本轮结果 |
|---|---|---|
| 1 | NKUI 已完成修复 | 前端同步 NKUI `0923df8` 新增的 `_tokens.scss`/`_theme.css` 变量（`--nk-fill-*`、`--nk-tooltip-*` 等），未修改 NKUI 仓库；`npm run typecheck`、`npm run build` 通过（16.72s，1634 modules） |
| 2 | 理财目标到市场数据源不要单独业务模块 | Goals/Wealth/FinanceHealth/Rebalance 嵌入资产管理页左侧分组 Tab；MarketData 嵌入投资分析「数据与任务 → 市场数据源」子页签；后端模块与 API 保留供 MCP/集成复用 |
| 3 | 可观测性/备份恢复融入系统状态/系统维护/主机台账 | `/ops/status?tab=observability` 嵌入可观测性与告警；`/ops/maintenance?tab=backup` 嵌入备份与恢复演练；`/ops/hosts` 增加两个快捷入口 |
| 4 | 充分融合现有功能 | 资产页 4 组导航（总览与规划/账户与资产/账务与预算/保障与提醒）；IA 页 5 组导航（资产与持仓/决策与洞察/交易与成本/分析报告/数据与工具）；旧路径全部重定向 |
| 5 | 选股/指数/买卖建议改定时任务缓存 | 新增迁移 `045_ia_insight_snapshot.sql` 与快照服务；中心调度任务 `zzz_ia_insight_refresh`（cron `0 50 16 * * *`）；GET 只读缓存，POST `tasks/refresh-insights` 可手动刷新；前端筛选纯本地 |
| 6 | 整理子 Tab 分布优化体验 | 旧独立菜单从侧边栏移除（`CONFIG_VERSION = 12`，迁移时忽略退役路径）；页面内二级导航分组/折叠职责清晰；旧路径兼容重定向 |
| 7 | 券商数据已通过 MCP/API 导入 | 本次未改动券商导入与 MCP/OpenClaw 权限模型；成本批次/导入待复核等仍在原位可用；市场数据源嵌入 IA 数据工具 |
| 8 | 整体规划 + Webhook 整体检查 | 新增模块分层规划文档与 Webhook 路由专题；修复 IA 3 处自动告警未带标签导致广播全部 Webhook 的缺陷，审计全仓内部发送调用点 |

## 2. 路径与 Tab 映射

| 旧路径 | 新地址 | 说明 |
|---|---|---|
| `/goals`、`/modules/zzz/goals` | `/modules/zzz/asset?tab=goals` | 嵌入资产管理「理财目标」Tab |
| `/wealth`、`/modules/zzz/wealth` | `/modules/zzz/asset?tab=wealth` | 嵌入「财富总览」Tab |
| `/financehealth`、`/modules/zzz/financehealth` | `/modules/zzz/asset?tab=financehealth` | 嵌入「财务健康」Tab |
| `/rebalance`、`/modules/zzz/rebalance` | `/modules/zzz/asset?tab=rebalance` | 嵌入「资产再平衡」Tab |
| `/marketdata`、`/modules/zzz/marketdata` | `/modules/zzz/ia?tab=data-tools&sub=marketdata` | 嵌入投资分析数据工具子页签 |
| `/observability`、`/modules/zzz/observability` | `/ops/status?tab=observability` | 嵌入系统状态 Tab |
| `/backup`、`/modules/zzz/backup` | `/ops/maintenance?tab=backup` | 嵌入系统维护 Tab（管理员权限） |

侧边栏 `CONFIG_VERSION` 从 11 升到 12；旧配置迁移时跳过上述退役路径，避免旧菜单被迁入「其他」分组。`financehealth` 的 `navigate_to` 旧短路径同步改为新地址；Dashboard 的财富总览/财务健康入口同步改为 `asset?tab=...`。

## 3. IA 定时快照设计

### 3.1 数据与接口

- 迁移 `migrations/postgres/045_ia_insight_snapshot.sql`：`zzz_ia_insight_snapshot(kind, scope_key, payload JSONB, status, error, generated_at, updated_at)`，主键 `(kind, scope_key)`。
- 快照种类：
  - `screen_potential`：潜力股 top50（3 页全市场快照池）。
  - `screen_quality`：质量股默认筛选（ROE≥10%、PE≤35、PB≤8、市值≥50 亿）top100。
  - `index_analysis`：10 个内置指数、近 3 年。
  - `advice`：全局买卖建议；按 `account_id` 过滤时在内存中过滤并重算计数。
- 接口：
  - `GET /api/v1/zzz-ia/screen/dynamic-potential`、`GET /zzz-ia/screen/quality-stocks`、`GET /zzz-ia/analytics/index-analysis`、`GET /zzz-ia/advice` 均只读快照；无快照返回 `status=pending`、空列表、`schedule=0 50 16 * * *`，不触发外部行情请求。
  - `POST /api/v1/zzz-ia/tasks/refresh-insights` 手动触发一次完整刷新，返回每类 `kind/status/generated_at/error` 汇总。
- 调度任务：`zzz_ia_insight_refresh`（cron `0 50 16 * * *`，timeout 600s，active），与既有 `zzz_ia_daily_maintenance` 并存。
- 失败处理：刷新失败时若已有历史成功快照，保留成功快照不覆盖为空；若从未成功过，则写入 `status=error` 供页面展示错误，不阻塞其他 kind。
- 快照优化：选股与质量股均使用 3 页快照，`screenSnapshotCache` 增加页数校验并复用新鲜缓存，避免同一轮刷新重复请求外部接口；买卖建议技术面 K 线按 `asset_id` 单次计算缓存，避免跨账户重复请求。

### 3.2 前端行为

- `ScreenView.vue`：进入页面只拉一次缓存接口；显示数量/ROE/PE 全部为本地筛选；显示快照时间或「暂无快照：每日 16:50 自动生成，也可在数据与任务 → 任务触发中手动刷新」；去除「刷新」按钮，不因切换条件发起外部请求。
- `IndexAnalysisView.vue`：只拉一次全部指数缓存；指数选择本地按 secid 过滤；移除年数切换/刷新按钮（快照固定近 3 年），只显示状态/快照时间。
- `AdviceView.vue`：只拉一次全局建议缓存；账户选择/动作 Tab 本地过滤计数；显示快照/待生成提示。

### 3.3 验证证据（本地开发环境）

- `go vet ./...` 通过；`go test -short -count=1 -p 1 ./...` 全部通过（含新增 `TestInsightSnapshotRoundTripPostgres`、`TestIAAlertSendReqTags`、`TestFilterAdviceItemsCounts`、`TestApplyInsightMetaPendingAndSuccess`）。
- PG 测试 `TestInsightSnapshotRoundTripPostgres`（`TEST_DATABASE_URL` 指向开发库，临时 schema 全量重放 45 个迁移）：**PASS，60.0s**。
- 开发库迁移：使用 `SchemaMigrator.ApplyAll` 应用 `045_ia_insight_snapshot.sql`，`before: total=45 applied=44 pending=1` → `after: total=45 applied=45 pending=0`。
- 调度任务：`GET /api/v1/scheduler/tasks` 返回 `zzz_ia_insight_refresh | cron | 0 50 16 * * * | active | 600`。
- **自然调度验证**：本地后端运行期间 16:50 定时触发成功，日志 `success=4 failed=0`，四类快照 `status=success`（`screen_potential=50` 条、`index_analysis=10` 条、`quality=0`、`advice=0`，后两者受开发库数据与上游返回影响但快照生成成功）。
- **手动刷新验证**：删除 `advice` 快照后页面正确显示待生成提示（`每日 16:50 自动生成`）；调用 `POST /zzz-ia/tasks/refresh-insights` 耗时 64.5s，返回 `success=2 failed=2`（外部行情本轮返回 42303/42304 错误），`screen_potential/screen_quality` 保留 16:50 的历史成功快照未被清空，`index_analysis` 更新为 17:03:38；页面恢复显示快照时间。
- **真实页面回归**：`node .tmp/wfopt_refactor_verify.js` 覆盖 14 个用例 × 390×844 / 1366×768 / 3840×2160，全部 `missing=[] / consoleErrors=0 / apiErrors=0 / pageOverflow=false`，侧边栏确认无退役独立菜单且保留 IA/资产/系统状态/系统维护/主机台账入口；证据目录 `.tmp/wfopt-refactor-verify/`（每个视口结果 `result-<vp>-0-14.json` 与截图）。
  - 用例包含：资产页新分组与所有嵌入 Tab、7 个旧路径重定向、主机台账联动跳转、IA 导航 5 分组、选股/指数/买卖建议缓存页（每页对应 GET 接口请求 ≤1 次且无刷新按钮）。
  - 测试过程中发现并修复：前端 cron 展示把 `分`/`时` 顺序写反（导致显示 `50:16`），已改为 `16:50` 并用待生成页面实测确认。
- 说明：本地全局 API 限流 100 次/分钟，回归脚本在请求预算约 68 次时暂停 62 秒再继续，最终无 429。
- 并行提交合并复验：前端远端并行提交 `b851c16`（账户费率/全局 OpenClaw 密钥入口/价格精度）与本地提交无冲突 rebase 合并为 `65a5f4c`；合并后重新 `npm run typecheck`、`npm run build` 通过，并重跑 1366×768 全部 14 页面用例通过（无缺失/无控制台错误/无接口错误/无横向溢出）。

## 4. 生产待办（本轮未在生产执行）

1. 部署后端 `2c9e98c` 与前端 `65a5f4c`，重启后端；确认前端构建通过。
2. 修正服务器 `migrations/postgres` 目录挂载（历史遗留只暴露 001–027），然后调用迁移接口或按流程应用 `045_ia_insight_snapshot.sql`；确认 `_migrations` 最大版本 45。
3. 检查 `GET /api/v1/scheduler/tasks` 包含 `zzz_ia_insight_refresh`（cron `0 50 16 * * *` active）；可等待自然触发或调用 `POST /api/v1/zzz-ia/tasks/refresh-insights` 生成首批快照。
4. 按 `docs/plans/wf-opt-notification-routing-2026-12-17.md` 为需要接收 IA 告警的 Webhook 配置 `ia` 与事件标签（`price_alert`/`maturity_alert`/`risk_alert`），不要留空标签。
5. 生产真实页面复验：新 Tab 结构、旧路径重定向、缓存状态（pending/快照时间）、管理员/viewer 权限（备份页仍仅管理员），使用 `UATPROD-` 前缀测试数据并清理。
