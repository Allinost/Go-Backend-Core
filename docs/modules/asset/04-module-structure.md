# asset 模块结构（M0-01 / M0-02）

## 1. 文件组织

```text
zzz/asset/
├── module.go                  # 路由/权限/动作/调度注册
├── handler.go                 # 分类/账户/条目/估值/流水/报表
├── subject_handler.go         # 主体/成员/账户共享
├── subject_model.go           # Subject/Member/Share/Scope/Countable
├── subject_repository.go      # 主体/成员/共享 SQL
├── subject_service.go         # 主体 CRUD/环检测/访问判断/ScopedOverview
├── journal_handler.go         # 凭证/转账/退款/回收站/对账/账单
├── journal_model.go           # Journal/Posting/Trash/请求模型
├── journal_repository.go      # 凭证与分录 SQL、回收站、复式账单
├── journal_service.go         # 凭证校验、余额结转、转账、退款、对账
├── journal_decimal.go         # big.Rat 金额解析/4 位定点/平衡校验
├── fx_sync.go                 # 汇率主源/备用源与每日同步
├── fx_handler.go              # 手动触发汇率同步
├── account_enrichment.go      # 账户主体/资金链环检测
├── planning_model.go          # 预算/分类规则
├── planning_repository.go     # 预算进度/规则匹配 SQL
├── planning_service.go        # 预算进度、dry_run、auto 归类
├── planning_handler.go        # 预算/规则 API
├── reminder_model.go          # 提醒
├── reminder_repository.go     # 提醒去重/已读
├── reminder_service.go        # 信用卡/预算/保费扫描
├── reminder_handler.go        # 提醒 API
├── insurance_model.go         # 保单/被保人/缴费
├── insurance_repository.go    # 保单与缴费 SQL
├── insurance_service.go       # 缴费生成复式凭证
├── insurance_handler.go       # 保险 API
├── scheduler_handler.go       # 快照/汇率/回收站/提醒定时任务
├── service.go                 # 既有资产服务
├── repository.go              # 既有资产 SQL
└── model.go                   # 既有模型 + 账户新增列
```

## 2. 生命周期

- `Init` 取 PostgreSQL main、auth/RBAC、注册动作与回收站任务。
- 主体路由挂登录中间件，逐路由 `RequirePermission`。
- `buildOverview` 保持旧行为；`ScopedOverview` 在传入 `scope` 时加载主体树并按 `Countable` 过滤账户。
- 条目暂无 `subject_id`，M0 指定主体视图时不参与统计，避免错误归属。
- `CreateJournal` 在事务内写凭证头、分录并同步账户 `balance`；`source+external_id` 命中时返回原凭证。
- 新接口金额一律 string；旧 `/ledger` 仍为 float 兼容层，M0 不迁移旧流水。
- 021/022 不绑定 schema 名，生产 `public` 与开发 `gobackendcore` 均可运行。
- 汇率任务每天北京时间 08:20（UTC 00:20）同步；失败保留旧值，不影响资产总览。
- 回收站 purge 每天 00:40 清理 30 天前条目。

## 3. 已知限制

- 主体删除仅检查直接子主体与账户，不做跨主体资产迁移。
- 旧 `/bills/monthly` 仍走 legacy ledger；复式账单使用 `/journals/bills/monthly`，两者暂并存。
- 账户创建/更新请求与前端表单已暴露 `subject_id`、`ownership`、`include_in_stats`、`share_scope`、`linked_account_id`、`bill_currency`；带 `:id` 的账户详情/估值/共享/更新/删除路由已通过 `accountAccess` 接入 `CanReadAccount` / `CanWriteAccount`。
- 回收站 API、前端回收站 Tab、每日 purge 任务（`asset_journal_purge` 00:40）均已接入。
- FX Provider 启用/优先级持久化到配置中心 `system_config`（`marketdata.fx.providers`），配置中心不可用时降级为进程内配置；行情（quote）Provider 健康当前只读。
