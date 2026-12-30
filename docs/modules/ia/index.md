# 投资分析模块开发文档

## 文档目录

| 文件 | 内容 |
|------|------|
| [01-architecture-overview.md](01-architecture-overview.md) | 模块定位、架构总览、核心能力、命名空间、依赖关系 |
| [02-data-model.md](02-data-model.md) | 13 张 `zzz_ia_*` 表设计、Go 模型、DTO |
| [03-api-design.md](03-api-design.md) | 账户/标的/交易/持仓、分析报表、筛选、任务等全部 API |
| [04-module-structure.md](04-module-structure.md) | 文件组织、分层实现、定时任务、quote 子包、错误码 |

## 关键设计决策

1. **持仓重放引擎**：持仓不靠增量更新，而是由交易记录**全量重放**推导（`service.go` 的 `replay`）。删除/修改交易后重放修正持仓，保证账实一致；成本核算支持 **WA（加权平均）/ FIFO 双法**，按账户配置选择。
2. **双法已实现收益**：`zzz_ia_realized_pnl` 记录每笔卖出的已实现收益，FIFO 记录批次来源（`lot_transaction_id`）。
3. **统一迁移**：13 张 `zzz_ia_*` 表已收敛到 `migrations/postgres/014_ia.sql`，模块启动不再自建表；运行时只依赖 PostgreSQL `main`。
4. **原生 SQL 而非 GORM**：repository 层使用 `database/sql` + 手写 SQL，model 用 `db:`/`json:` tag（无 gorm tag）；`?` 占位符在仓库内统一 rebind 为 `$N`。
5. **前端工作台**：`Go-Frontend-Core/src/views/modules/zzz/ia` 按「组合总览 / 交易情况 / 分析报告 / 决策与监控 / 账户与数据」职责分组（11 个导航项）：组合总览含投资总览、持仓列表、持仓配置；交易情况合并交易记录 / 成本批次 / 定投计划 / 资金流水 / 独立费用；分析报告含风险收益、报告汇总；决策与监控含投资机会（买卖建议 / 个股筛选 / 指数分析）与价格告警；账户与数据含账户管理、汇率管理、数据管理（标的资料 / 数据导入 / 导入待复核 / 任务触发 / 市场数据源）。页面整合声明在 `src/views/modules/zzz/ia/navigation.ts`，使用 `ModuleSubTabs` 并经 `?tab=&sub=` 双向同步；旧 `tab=lots/dca/cash-fees/assets/advice/market-tools/screen/import/review/tasks/marketdata/risk/returns` 等深链由 `resolveIaRouteTab` 映射继续兼容。整合记录见 [ia-asset-page-integration-2026-12-22.md](../../plans/ia-asset-page-integration-2026-12-22.md)。
6. **行情源可插拔与降级**：`quote.Provider` 接口 + `Registry` 注册表，东方财富/腾讯/天天基金/免费汇率四类上游，全部经 `pkg/net` 带**重试与断路器**的 HTTP 客户端；主行情与全市场筛选使用**独立断路器**（互不拖累）。全市场筛选快照使用 `quote.ScreenProvider` 接口 + last-good 缓存（内存+`data/ia_screen_snapshot.json`），Eastmoney 被阻断时按 `ttl/stale_ttl` 返回带 `stale/degraded/fallback_reason` 的缓存快照或清晰空快照，失败冷却防风暴；配置见 `marketdata.ia_screen`（默认值即可工作），状态见 `GET /zzz-ia/screen/snapshot/status`。
7. **内部调度器 + 集中调度注册**：实际任务由模块内 ticker 驱动（工作日行情 30min、每日计息/快照/到期/风险巡检），同时向 centralized scheduler 注册占位任务；选股/指数/买卖建议由中心调度任务 `zzz_ia_insight_refresh`（cron `0 50 16 * * *`）生成快照，管理面可见并可手动刷新。
8. **可选依赖降级**：webhook、WebSocket Hub 未注册时不致命（仅告警日志），模块可独立运行。
9. **at-most-once 每日任务**：内存 `dailyDone` 标记当日已执行，任务 5 分钟超时 + panic recover，失败次日重试或手动触发（`/tasks/*` 接口）。
10. **价格精度展示（2026-12-18）**：股票/ETF 现价、成本价、目标价、止损/告警价、成交价、行情涨跌额、批次单位成本与导入待复核解析价等前端统一通过 `src/views/modules/zzz/ia/common/price.ts` `formatPrice` 保留 **5 位小数**；后端建议理由与告警导入报告的价格展示同步改为 5 位小数（存储仍为 `NUMERIC(18,6)` / `round6`，不损失精度）。

## 选股 / 指数 / 买卖建议定时快照

- 表：`zzz_ia_insight_snapshot(kind, scope_key, payload JSONB, status, error, generated_at, updated_at)`（迁移 `045_ia_insight_snapshot.sql`）。
- kind：`screen_potential`（潜力股 top50）、`screen_quality`（默认质量过滤 top100）、`index_analysis`（10 个内置指数近 3 年）、`advice`（全局买卖建议，接口可按 `account_id` 内存过滤）。
- 调度：`zzz_ia_insight_refresh`，cron `0 50 16 * * *`，timeout 600s；手动 `POST /api/v1/zzz-ia/tasks/refresh-insights`。
- `GET /zzz-ia/screen/dynamic-potential`、`/screen/quality-stocks`、`/analytics/index-analysis`、`/advice` 只读快照；无快照返回 `status=pending`、空列表、`schedule`，不触发外部行情请求；失败时保留已有成功快照。
- 全市场快照缓存降级：Eastmoney 上游被阻断时，缓存优先使用最近一次成功快照（`stale_ttl` 内，标记 `stale/degraded`），从未成功则返回清晰 `degraded_empty` 不阻塞启动；`GET /zzz-ia/screen/snapshot/status` 可查来源/年龄/降级原因与计数。详见 [ia-eastmoney-screen-fallback-2026-12-30.md](../../plans/ia-eastmoney-screen-fallback-2026-12-30.md)。
- 前端 `ScreenView.vue`/`IndexAnalysisView.vue`/`AdviceView.vue` 只拉一次缓存，数量/阈值/指数/账户/动作均为本地筛选，页面显示快照时间或待生成提示。
