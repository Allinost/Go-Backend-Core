# WF-OPT 本地真实页面回归记录（2026-12-17）

> 环境：本地后端（`cmd/server` 连接已迁移至 044 的开发库 `10.144.144.10:58432/GoBackendCoreDev`，Redis 不可用按设计降级）+ 本地前端 Vite dev server（`127.0.0.1:3000`，代理 `/api` 到 `127.0.0.1:29090`）+ Chrome Headless CDP。
> 账号：开发库测试管理员 `uat_admin`。
> 说明：本记录仅代表本地真实页面操作结果；生产前端仍为旧版本，生产部署后的权限/`UATPROD-` 验收仍待执行。

## 1. 覆盖页面与检查项

测试脚本：`.tmp/wfopt-page-verify.js`（临时脚本，不入库）；结果与截图输出：`.tmp/wfopt-page-verify/`。

检查项：

- 页面必须包含的关键文案（页面正常渲染与接口数据加载）
- 浏览器控制台错误 / 未捕获异常
- `/api/v1/*` 请求返回 4xx/5xx
- 页面横向溢出（`document.documentElement.scrollWidth > innerWidth + 1`）
- 截图留档

视口：`390×844`（移动端）、`1366×768`（桌面）、`3840×2160`（4K）。

| 页面 | 路由/操作 | 关键校验 | 结果 |
|---|---|---|---|
| 财务健康 | `/modules/zzz/financehealth` | 财务健康、立即检查 | 通过 |
| IA 成本批次 | `/modules/zzz/ia?tab=lots` | 成本批次、批次明细、未平仓批次 | 通过 |
| IA 导入待复核 | `/modules/zzz/ia?tab=review` | 导入待复核、待复核 | 通过 |
| IA 绩效归因 | `/modules/zzz/ia?tab=performance&sub=attribution` | 绩效归因（首次回归发现接口 500，修复后通过） | 通过 |
| IA 标的规范化 | `/modules/zzz/ia?tab=assets` | 规范标识、编辑 | 通过 |
| IA 指标质量 | `/modules/zzz/ia?tab=performance&sub=returns` | 指标质量 | 通过 |
| 理财目标 | `/modules/zzz/goals` | 理财目标 | 通过 |
| 财富总览 | `/modules/zzz/wealth` | 财富总览 | 通过 |
| 资产再平衡 | `/modules/zzz/rebalance` | 资产再平衡 | 通过 |
| 市场数据源 | `/modules/zzz/marketdata` + 调整 FX Provider 弹窗 | 市场数据源、FX 解析器、配置中心/system_config 提示 | 通过 |
| 可观测性 | `/modules/zzz/observability` | 可观测性、告警 | 通过 |
| 备份与恢复演练 | `/modules/zzz/backup` | 备份与恢复演练、导出 | 通过 |
| 资产总览对账 | `/modules/zzz/asset` | IA 对账 | 通过 |
| 资产预算规则 | `/modules/zzz/asset` → 预算规则 Tab | 预算组月度计划、支出洞察 | 通过 |
| 集成动作目录 | `/modules/zzz/integration` → 动作目录 Tab | 动作目录、observability | 通过 |
| 仪表盘 | `/` | 财务健康、财富总览 | 通过 |

合计 16 个页面 × 3 个视口 = 48 次页面检查：**全部通过**，无缺失文案、无控制台错误、无接口 4xx/5xx、无页面横向溢出。

## 2. 回归发现与修复

- `GET /api/v1/zzz-ia/analytics/attribution` 在开发库存在 `zzz_ia_portfolio_snapshots.by_type/by_currency = NULL` 的历史快照时返回 500：`invalid input syntax for type json (SQLSTATE 22P02)`。
  - 原因：`zzz/ia/attribution_repository.go` 使用 `COALESCE(by_type, '')` / `COALESCE(by_currency, '')`，PostgreSQL 会把空字符串按 JSONB 解析。
  - 修复：改为 `COALESCE(by_type::text, '')` / `COALESCE(by_currency::text, '')`。
  - 回归测试：新增 `zzz/ia/attribution_pg_test.go` 的 `TestAttributionLatestFullSnapshotNullJSONBPostgres`（开发库 53.0s 通过）；修复后本地真实页面回归全通过。
- 首次脚本中的 3 个断言/点击误差（成本批次卡文案、标的表格无 MIC 列、资产预算 Tab 名称为「预算规则」）已修正为页面实际文案，非产品缺陷。

## 3. 未覆盖/待生产环境执行

- 生产前端部署后的真实页面回归（含管理员/viewer 权限显隐、`UATPROD-` 创建/清理流程、截图与生产接口数据一致性）。
- 生产环境备份导出 + 恢复 dry-run 演练、真实券商对账单导入、SQL/XSS 专项扫描。
