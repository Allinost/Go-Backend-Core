# IA / 资产管理本地批量优化（2026-12-22）

> 针对页面整合后的体验与一致性问题做一轮本地可完成的批量优化；仅前端改动，后端 API、权限、Swagger、MCP 动作不变。

## 1. 本轮优化内容

1. **市场数据源嵌入标题修复**
   - `zzz/marketdata/index.vue` 增加 `embedded` 属性支持；在「数据管理 → 市场数据源」子页签中隐藏内层标题/副标题，仅保留「刷新 Provider」操作，避免与外层「数据管理」重复。
2. **合并页加载骨架修复**
   - 资产父壳 `embeddedTabs` 仅保留自加载页面（wealth/financehealth/goals/rebalance/retirement）；依赖父级数据的 entities/items/ledger/budget 使用父级 `NkLoading` 骨架。
   - 资产状态 `provide` 增加 `loading`；资产总览在数据未就绪时显示加载态。
3. **旧链接自动规范化为新 `?tab=&sub=`**
   - IA 与资产均在路由解析/挂载时计算规范地址并 `router.replace`：
     - `/modules/zzz/ia?tab=lots` → `?tab=transactions&sub=lots`
     - `/modules/zzz/ia?tab=cash-fees&sub=fees` → `?tab=transactions&sub=fees`
     - `/modules/zzz/ia?tab=advice` → `?tab=market-tools&sub=advice`
     - `/modules/zzz/asset?tab=stored` → `?tab=items&sub=stored`
     - `/modules/zzz/asset?tab=accounts` → `?tab=entities&sub=accounts`
     - `/modules/zzz/asset` → `?tab=wealth&sub=wealth`
   - 旧链接仍可访问，但地址栏规范为新格式，复制/刷新/history 一致。
4. **财富总览统一统计区**
   - `WealthHubTab` 顶部统一展示统计卡片区：综合财富视角显示 5 项（总资产含资产+投资拆分、总负债、净资产、流动资产、投资账户市值）；资产总览视角显示 4 项（总资产、总负债、净资产、账户/条目）。
   - `WealthTab` 增加 `hideStats`/`loaded` 事件并由 Hub 传递综合统计；`OverviewTab` 移除内部重复统计卡片，仅保留流动性/账户类型/币种/趋势；加载中显示骨架。
5. **资产头部操作按页面显示**
   - 刷新：始终显示。
   - 同步汇率：财富总览、账户主体、资产条目显示。
   - 生成快照：仅财富总览显示。
6. **分组命名统一**
   - 资产分组「主体与资产」更名为「账户与资产」，与「账户主体」「资产条目」一致（`?tab=entities/items` 路由值不变）。
7. **预算页更名同步**
   - 资产「预算与报表」更名为「预算报表」，导航与页面标题一致。

## 2. 验证

- 前端：`npm run typecheck` 通过；`npm run build` 通过（1656 modules，12.81s）。
- 本地页面验证（`http://127.0.0.1:3000`，`uat_admin`）：
  - 旧 `/ia?tab=lots` 规范化为 `?tab=transactions&sub=lots`，`交易情况 / 成本批次` 正确；
  - `/ia?tab=data-tools&sub=marketdata` 仅外层标题，无重复 `.md-title`；
  - `/modules/zzz/asset` 规范化为 `?tab=wealth&sub=wealth`，财富总览统一统计区 5 项，内部无重复 `.wealth-stats`；
  - `?tab=wealth&sub=overview` 统计区 4 项且无内部 `.asset-stats`；`?tab=insurance` 仅显示刷新按钮；`?tab=stored` 规范化为 `?tab=items&sub=stored` 并仅显示刷新/同步汇率；
  - 控制台错误 0。
- 本地前端 Vite 已热更新，无后端改动。

## 3. 后续可选（本轮未做）

- 投资机会内层筛选页签视觉降级为筛选控件；
- 资产父壳状态与弹窗拆分、资产数据按页签懒加载、子页面异步组件；
- 可访问性 `aria-label`/`aria-controls` 细化与跨模块快捷入口增强。
