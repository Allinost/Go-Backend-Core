# IA / 资产管理页面功能整合（2026-12-22）

> 后续本地批量优化见 [ia-asset-local-batch-optimization-2026-12-22.md](ia-asset-local-batch-optimization-2026-12-22.md)（市场数据源嵌入标题、加载骨架、旧链接规范化、财富总览统一统计区、上下文操作按钮、账户与资产分组更名等）。
> 后续更名：交易与资金 → 交易情况；收益与风险 → 风险收益；交易与费用报告 → 报告汇总；主体与账户 → 账户主体（子页签改为 账户 / 主体，默认账户在左）；预算与报表 → 预算报表。
> 方案 A + 两项追加合并：合并同源/低风险页面，保留「不建议合并」边界；仅前端信息架构与页面壳整合，后端 API、权限、Swagger、MCP 动作不变；路由 `tab`/`sub` 值保持旧链接兼容。

## 1. 整合结果

### 1.1 投资分析（16 个入口 → 11 个导航项）

| 分组 | 导航项 | 子页签 / 说明 |
|---|---|---|
| 组合总览 | 投资总览、持仓列表、持仓配置 | 原「资产配置」更名「持仓配置」 |
| 交易与资金 | 交易与资金 | 交易记录 / 成本批次 / 定投计划 / 资金流水 / 独立费用 |
| 分析报告 | 收益与风险 | 收益曲线 / 收益率 / 风险指标 / 绩效归因 |
| 分析报告 | 交易与费用报告 | 交易复盘 / 分红报告 / 费用报告 |
| 决策与监控 | 投资机会 | 买卖建议 / 个股筛选 / 指数分析 |
| 决策与监控 | 价格告警 | 保持独立 |
| 账户与数据 | 账户管理、汇率管理、数据管理 | 数据管理：标的资料 / 数据导入 / 导入待复核 / 任务触发 / 市场数据源 |

- 新增 `TradeFundsView.vue` 交易与资金页；`MarketToolsView.vue` 升级为投资机会；`DataToolsView.vue` 合并标的资料。
- `TransactionsView`/`LotsView`/`DcaPlansView`/`AssetsView`/`AdviceView` 增加 `embedded` 支持，隐藏重复标题保留操作按钮。
- 旧 `tab=transactions/lots/dca/cash-fees/cash-flows/fees/assets/advice/market-tools/screen/index-analysis/import/review/tasks/marketdata` 全部解析到新页面对应子页签；`resolveIaRouteTab` 同时处理旧 `sub`。

### 1.2 资产管理（19 个入口 → 11 个导航项）

| 分组 | 导航项 | 子页签 / 说明 |
|---|---|---|
| 总览与诊断 | 财富总览 | 综合财富（原财富总览）/ 资产总览（原资产总览）；IA 对账统一在综合财富页展示 |
| 总览与诊断 | 财务健康 | 保持独立 |
| 规划与退休 | 理财目标、资产再平衡、退休规划 | 保持独立 |
| 主体与资产 | 主体与账户 | 主体 / 账户 |
| 主体与资产 | 资产条目 | 储值 / 续费 / 固定资产 |
| 账务与报表 | 账务管理 | 收支流水 / 记账凭证 / 凭证回收站 |
| 账务与报表 | 预算与报表 | 预算组计划 / 支出洞察 / 预算与分类规则 / 月度账单 / 年度报表 |
| 保障与提醒 | 保险、提醒 | 保持独立 |

- 新增页面壳：`WealthHubTab.vue`、`SubjectAccountsTab.vue`、`AssetItemsTab.vue`、`AccountingHubTab.vue`、`BudgetReportsTab.vue`。
- 移除概览页与年度报表中的重复 IA 对账面板，保留综合财富页对账与下钻；`BudgetTab` 在预算与报表页内隐藏内部模式按钮，改由统一子页签控制。
- 旧 `tab=overview/wealth/subjects/accounts/stored/renewal/fixed/ledger/journals/trash/budget/bills/report` 解析到新页面对应子页签（`resolveAssetRouteTab`），`?sub=` 深链继续有效。
- 保留不合并边界：分析报告两页分离、资金与费用不并入交易、保险与提醒分离、退休规划/资产再平衡/个人健康独立。

## 2. 本地验证

- 前端：`npm run typecheck` 通过；`npm run build` 通过（1656 modules，17.33s）。
- 本地页面验证：
  - IA 5 组 11 项，点击「交易与资金」默认进入交易记录并显示 5 个子页签，切换「独立费用」写入 `?tab=transactions&sub=fees`；旧 `?tab=lots`、`cash-fees&sub=fees`、`advice`、`screen`、`assets`、`marketdata` 均落到正确页面与子页签。
  - 资产 5 组 11 项；默认进入「财富总览 / 综合财富」；点击「主体与账户」「资产条目」「账务管理」「预算与报表」子页签正确且 URL 保持；预算与分类规则子页签正常加载且不出现重复模式按钮；旧 `?tab=overview/accounts/stored/journals` 等映射正确。
  - 控制台错误 0。
- 清理：删除未再使用的 `CashFeesView.vue` 与资产壳中重复的 `reconciliation` 状态/请求；本地前端 Vite 已热更新，无后端改动无需重启服务。

## 3. 生产待办

- 部署前端后按新结构回归 IA/资产导航、旧链接重定向、子页签切换、预算/报表与财富/主体账户/资产条目页面、在 390/1366/3840 视口与 viewer 权限下复验。
