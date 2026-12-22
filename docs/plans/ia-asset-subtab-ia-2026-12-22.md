# 投资分析（IA）与资产管理前端子 Tab / 子子 Tab 结构整理（2026-12-22）

> 后续变更：个人健康已从资产管理 Tab 独立为业务模块 `/modules/zzz/wellness`，本文中涉及资产「个人健康」Tab 的描述仅作当轮历史记录，当前结构见 [wellness-standalone-module-2026-12-22.md](wellness-standalone-module-2026-12-22.md)。
> 范围：仅前端 `Go-Frontend-Core` 信息架构与交互整理；后端 API、权限点、迁移与 MCP 动作不变。
> 本地验证通过；生产待部署前端后回归。

## 1. 问题

- IA 与资产页面左侧导航分组/命名不够贴合主流程：IA「决策与洞察」位于交易与分析之前；资产「总览与规划」堆叠 7 项。
- 复合页（收益与风险、交易与费用、资金与费用、选股与指数、数据与任务、资产再平衡、退休规划、个人健康、预算与规则）内部子页签各自维护状态，不写入 URL；刷新或深链会丢失子页签定位，部分跳转（如账单分类钻取）只改本地状态。
- 资产顶部 4 个统计卡片在理财目标/退休/健康等页面重复展示；资产页副标题与分组描述不一致。

## 2. 整理后的信息架构

### 2.1 投资分析 `/modules/zzz/ia`

主导航按「持有资产 → 交易成本 → 分析 → 决策 → 数据工具」排列，声明在 `src/views/modules/zzz/ia/navigation.ts`：

| 分组 | 子 Tab | 复合页内部子页签（`sub`） |
|---|---|---|
| 资产与持仓 | 资产总览 / 持仓列表 / 账户管理 / 标的管理 / 资产配置 | — |
| 交易与成本 | 交易记录 / 成本批次 / 资金与费用 / 定投计划 | 资金与费用：`cash` 资金流水、`fees` 独立费用 |
| 分析报告 | 收益与风险 / 交易与费用报告 | 收益与风险：`curve` 收益曲线、`returns` 收益率、`risk` 风险指标、`attribution` 绩效归因；交易与费用报告：`trades` 交易复盘、`dividends` 分红报告、`fees` 费用报告 |
| 决策与洞察 | 买卖建议 / 选股与指数 / 价格告警 | 选股与指数：`screen` 个股筛选、`index` 指数分析 |
| 数据与工具 | 汇率 / 数据与任务 | 数据与任务：`import` 数据导入、`review` 导入待复核、`tasks` 任务触发、`marketdata` 市场数据源 |

- 复合页改为受控 `sub` 属性 + `ModuleSubTabs`（统一 NKUI 分段样式），父页面统一写入 `?tab=&sub=`；切换主 Tab 清理旧 `sub`。
- 旧 `?tab=risk`、`equity-curve`、`returns`、`attribution`、`trades-review`、`dividends`、`fees-report`、`cash-flows`、`fees`、`screen`、`index-analysis`、`import`、`review`、`tasks`、`marketdata` 共 15 个映射继续解析到新页面与子页签。
- 数据导入页「去复核」跳转同步写入 `tab=data-tools&sub=review`。

### 2.2 资产管理 `/modules/zzz/asset`

主导航拆为 5 组，声明在 `src/views/modules/zzz/asset/navigation.ts`：

| 分组 | 子 Tab | 复合页内部子页签（`sub`） |
|---|---|---|
| 资产总览 | 资产总览 / 财富总览 / 财务健康 | — |
| 规划与健康 | 理财目标 / 资产再平衡 / 退休规划 / 个人健康 | 资产再平衡：`profiles` 配置模型、`targets` 目标权重、`worksheet` 再平衡工作表；退休规划：`overview`/`plan`/`stages`/`benefits`/`assets`/`scenarios`/`risk`；个人健康：`profiles` 健康档案、`budgets` 预算假设、`scenarios` 健康寿命情景、`suggestions` 退休事件建议 |
| 账户与资产 | 主体 / 账户 / 储值 / 续费 / 固定资产 | — |
| 账务与预算 | 流水 / 凭证 / 预算与规则 / 账单 / 报表 / 回收站 | 预算与规则：`groups` 预算组计划、`insights` 支出洞察、`legacy` 预算与分类规则（原「旧版预算与分类规则」更名） |
| 保障与提醒 | 保险 / 提醒 | — |

- 资产页总览 4 个统计卡片（总资产/总负债/净资产/账户与条目）移入「资产总览」子页，其他规划/健康/账务页不再重复展示。
- 个人健康由堆叠卡片改为 4 个子页签；点击档案「查看明细」自动切到「预算假设」并加载明细；未选档案时给出返回档案提示。
- 资产再平衡步骤、预算模式、退休 7 页签与个人健康子页签均与 `sub` 双向同步；旧 `?sub=2/3` 等数字定位对再平衡仍兼容。
- 账单分类钻取改用 `selectTab('ledger')`，同步写入 `tab`。

## 3. 实现文件

- 新增 `Go-Frontend-Core/src/views/modules/zzz/shared/ModuleSubTabs.vue`：统一分段子页签（NKUI `NkTabs` 封装，隐藏空内容区）。
- 新增 `Go-Frontend-Core/src/views/modules/zzz/ia/navigation.ts`、`.../asset/navigation.ts`：导航分组、子页签、旧链接映射与 `resolve*Sub` 校验。
- 更新 `ia/index.vue`、`ia/views/{PerformanceReportView,TradeReportsView,CashFeesView,MarketToolsView,DataToolsView}.vue`：统一使用 `ModuleSubTabs` 与 `sub` 受控同步，移除各页重复的手写分段 Tab CSS。
- 更新 `asset/index.vue`、`asset/components/{OverviewTab,RebalanceTab,BudgetTab,RetirementTab,WellnessTab}.vue`：新导航、统计卡片迁入总览、子页签 URL 同步与健康子页签。
- 路由兼容未变：`/ia`、`/asset`、`/goals`、`/wealth`、`/financehealth`、`/rebalance`、`/wellness`、`/marketdata` 及 `/modules/zzz/*` 旧入口继续重定向到对应 `?tab=`/`?sub=`。

## 4. 本地验证

- `npm run typecheck` 通过；`npm run build` 通过（1646 modules，15.36s）。
- 本地页面（`http://127.0.0.1:3000`，`uat_admin`）检查：
  - IA 导航 5 分组顺序与命名正确；点击「收益与风险」写入 `?tab=performance`，子页签 4 项，默认「收益曲线」；点击「风险指标」写入 `?tab=performance&sub=risk` 且高亮正确；旧 `?tab=risk` 解析到收益与风险/风险指标。
  - 资产导航 5 分组正确；统计卡片只出现在资产总览内；「个人健康」显示 4 个子页签，点击「预算假设」写入 `?tab=wellness&sub=budgets`；「资产再平衡」点击「目标权重」写入 `?tab=rebalance&sub=targets`；「预算与规则」3 个子页签，点击「预算与分类规则」写入 `?tab=budget&sub=legacy`；路由 `/goals`、`/wealth`、`/financehealth` 重定向正确。
  - 以上交互控制台错误 0。

## 5. 生产待办

- 部署最新前端（后端无需变更），按本文第 2 节结构在真实页面回归 IA / 资产导航、复合页子页签刷新与深链、旧路径重定向、管理员/viewer 权限与移动端布局。
- 生产验证涉及数据写入时仅使用 `UATPROD-` 前缀并通过 API 清理。
