# GBC 财务域 M0 设计与实施计划

> 来源：`codex-handoff-2026-12-03.zip`（OpenClaw 交接包，2026-12-02）
> 目标仓库：`Go-Backend-Core` / `Go-Frontend-Core` @ `feature-V3`
> 状态：**设计完成，M0-01 + M0-02 已开发并应用开发库**；主规划见 [gbc-finance-master-plan-2026-12-03.md](gbc-finance-master-plan-2026-12-03.md)
> 关联决策：D01–D24（已冻结：多主体、复式记账、双日期、统计口径、金额 decimal、回收站 30 天）
> 已确认：生产 schema=`public`；期初日=`2027-01-01`；存在美元账户，期初按汇率折算。

---

## 1. 范围与边界

### 本次 M0 范围

1. **F-43 主体模型**：主体树、成员、账户共享、统计口径。
2. **F-01 复式记账内核**：journal + posting、余额推导、双日期、退款、跨币种、回收站首版。
3. **F-02 账户增强**：ownership、统计开关、共享范围、信用卡账单币种、资金链去重。
4. **F-50 回收站完整版**：恢复、过期清理、权限。
5. **F-41 前端资产页拆分**：壳 + 9 Tab、ECharts 按需、金额 string。

### 本阶段不做

- 保险业务表与保单流程（M3，见 §8）。
- 投资分析券商接入/交易迁移（M5，只做只读规划）。
- 预算、规则、对账页（M1）。
- 不改 `zzz/ia` 表结构（M5 再挂 `subject_id`）。
- 不删除旧 `zzz_asset_ledger`，只保留只读兼容。

---

## 2. 仓库现状勘察（feature-V3）

| 项 | 现状 | 影响 |
|---|---|---|
| 最新迁移 | `019_role_permissions_unique.sql` | `020`/`021`/`022` 未被占用 |
| 资产路由 | 分类/账户/条目/估值/流水/报表/汇率/偏好/退休；**无 subjects、journals、trash** | 需新增路由 |
| 流水模型 | `Ledger{AccountID, Amount float64}`，单边 | 与复式 journal 不兼容，需兼容层 |
| 余额 | `zzz_asset_account.balance` 直接维护；流水写入不更新余额 | M0-02 改为 `SUM(posting.amount)` 推导，balance 降为缓存 |
| 账单 | `billSummary` 从 `zzz_asset_ledger` 直接按行求和 | 复式后必须按 expense/revenue 科目侧取数 |
| 金额 | asset 模型大量 `float64` | 新 journal 入参/存储用 decimal，旧接口 M0 期间保留 float 兼容 |
| 删除 | `DELETE FROM zzz_asset_ledger` 物理删除 | M0-02/M0-04 改为 trash + 30 天恢复 |
| 动作 | 14 个 MCP 动作，无 `ParamsSchema` | 后续可补，不阻塞 M0 |
| 前端资产页 | 单文件大页面，手写 SVG/div 图表，无 ECharts | M0-05 拆分 |
| 保险 | 后端/前端均无业务表 | M3 新建，不在 M0 |
| 投资分析 | `zzz/ia` 已有 13 张表、交易重放、CSV 导入，无 MCP 动作 | M0 不改；M5 做只读接入与 `subject_id` |

### 关键代码锚点

- `zzz/asset/module.go`：路由注册；M0-01 在此挂 subjects/shares。
- `zzz/asset/service.go` `buildOverview`：当前按 `account.balance` 求和，无主体/统计口径。
- `zzz/asset/service.go` `billSummary`：当前按 ledger 行求和。
- `zzz/asset/repository.go` `CreateLedger` / `DeleteLedger`：单边写入、物理删除。
- `zzz/asset/model.go`：金额 float64；M0-02 新增 string 请求结构，不改旧结构。
- `internal/services/fileref` + RustFS：保险/凭证附件直接复用，不新建存储。

---

## 3. 交接包必须先修正的问题

### 3.1 迁移 SQL 缺少语句分号（阻塞）

交接包 `sql/020~022` 的所有 DDL/DML 末尾**没有英文分号**，但仓库迁移器
`internal/services/migrate.SplitSQL` 按 `;` 拆分语句。直接使用会被当成一条
超大 SQL，PostgreSQL 扩展协议执行失败。

**处理**：落地迁移时由我们补齐分号；同时保留“注释/字符串内不出现分号”的约束。
这是交接包本身的笔误，不是决策变更。

### 3.2 schema 假设不一致

`020_fin_subject.sql` 有：

```sql
COMMENT ON SCHEMA gobackendcore IS ...
```

开发库 schema 为 `gobackendcore,public`，生产 `release/docker` 默认
`PG_SEARCH_PATH=public`。生产执行该语句会因 schema 不存在失败。

**处理**：迁移中删除该 schema 注释，或改为可配置；迁移主体不绑定 schema 名，
依赖连接 `search_path`。

### 3.3 期初迁移的外币 `amount_cny`

`022_fin_opening.sql` 当前把 `a.balance` 同时写入 `amount` 和 `amount_cny`。
对非 CNY 账户，`amount_cny` 应使用期初日汇率折算，否则跨币种校验和净资产
会失真。

**处理**：
- CNY 账户：`amount_cny = amount`。
- 非 CNY 账户：取 `zzz_asset_fx_rate` 在 `as_of` 附近的汇率；无汇率则迁移失败并输出账户清单，禁止静默按 1:1。
- 期初日期改为配置/常量 `finance.opening_date`，默认取首次执行日，避免硬编码 2026-12-01。

### 3.4 交接包引用的主规划文档不在仓库

`docs/plans/gbc-finance-feature-plan-2026-12-02.md` 当前不存在。本计划以交接包
`context/02-decisions.md` 的 D01–D24 为决策基线；后续应把主规划归档到
`docs/plans/`，避免断链。

### 3.5 旧金额接口的兼容策略

M0-02 要求新 journal 金额全 string，但现有 `CreateLedgerReq.Amount` 是
`float64`，且旧 `/ledger` 仍被前端使用。M0 采用：

- 新 `/journals`、`/transfers`、`/journals/:id/refund`：金额 `string` + `currency`。
- 旧 `POST /ledger`：保留 float 入参，服务内转 decimal，自动补 expense/revenue 科目。
- 旧 `GET /ledger`：从 journal 展开为旧结构（一行一条 posting 视角）。
- 前端 M0-05 完成后再切新接口，避免中途页面不可用。

---

## 4. 数据模型设计（按交接包，含修正）

### 4.1 主体

- `zzz_fin_subject`：树、`include_in_stats`、软删除。
- `zzz_fin_subject_member`：subject + user + role（owner/editor/viewer）。
- `zzz_asset_account_share`：账户级共享（read/write、过期时间）。

### 4.2 账户增强（`zzz_asset_account` 追加列）

- `subject_id`、`ownership(own|joint|managed|third_party)`、`include_in_stats`、
  `share_scope(private|household|custom)`、`linked_account_id`、`bill_currency`。

### 4.3 复式记账

- `zzz_asset_journal`：凭证头，双日期、source/external_id 幂等、status。
- `zzz_asset_posting`：分录，有符号 `NUMERIC(20,4)`，`amount_cny` 固化。
- `zzz_asset_journal_trash`：JSONB 快照 + `purge_after`。
- `zzz_fin_opening`：期初记录，关联生成 journal。

### 4.4 科目账户

M0 用 `zzz_asset_account` 的 `account_type=expense|revenue` 承载费用/收入科目，
`include_in_assets=false`、`include_in_stats=false`；每个科目与 `zzz_asset_category`
一一对应。账单按 `posting.account.account_type='expense'|'revenue'` 取数，
不按凭证头 journal 求和。

### 4.5 统计口径唯一实现

`Countable(account, subject, scope)` 只实现一次：

```text
managed / third_party → 仅 include_managed 视图可见，恒不计入普通统计
account.include_in_stats=false → 不计
subject.include_in_stats=false → 其下全部不计
ownership=joint → 只进 family，不进 person
其余 own → 正常计入
```

`Scope`：`person` / `family` / `include_managed` / `include_hidden`。

---

## 5. M0 任务拆分与顺序

```text
M0-01 F-43 主体模型       ← 先做，020
  ↓
M0-02 F-01 复式记账内核    ← 021 + 022
  ↓
M0-03 F-02 账户增强  ┐
M0-04 F-50 回收站     ├ 可并行
M0-05 F-41 前端拆分   ┘
```

### M0-01 F-43 主体模型

**后端改动**
- `migrations/postgres/020_fin_subject.sql`（修正分号/schema 注释）
- `zzz/asset/subject_model.go`：Subject/SubjectMember/AccountShare/Ownership/Scope
- `zzz/asset/subject_repository.go`：subject/member/share CRUD、树查询
- `zzz/asset/subject_service.go`：`Countable`、`CanRead`、`CanWrite`、树环检测
- `zzz/asset/subject_handler.go` + `module.go` 路由：
  - `GET/POST /subjects`
  - `GET/PUT/DELETE /subjects/:id`
  - `GET/POST/DELETE /subjects/:id/members`
  - `GET/POST/DELETE /accounts/:id/shares`
- `service.go buildOverview`：按 `scope` + `Countable` 过滤；无 scope 时保持旧行为。

**测试**
- `subject_test.go`：Countable 8 种组合矩阵。
- 主体树自指/后代环检测。
- viewer/private 403、household 只读。
- linked_account_id 双向一致性。

**验收**
- 迁移连续执行两次无报错。
- 个人视图不含 joint/managed。
- 关闭家庭 `include_in_stats` 后其下账户消失。
- `make sop-check` 通过。

### M0-02 F-01 复式记账内核

**迁移**：`021_asset_double_entry.sql`、`022_fin_opening.sql`（修正分号、schema、外币折算、期初日期）。

**代码**
- 新 `journal_model.go` / `journal_repository.go` / `journal_service.go`
- 金额解析：`math/big.Rat`（go.mod 无 decimal 依赖，不新增库）
- `CreateJournalWithPostings` 事务：先校验同币种 `SUM(amount)=0`、跨币种
  `SUM(amount_cny)=0`，再写库；失败不落任何行。
- `CreateTransfer` / `CreateRefund` / `VoidJournal` / `Trash` / `Restore`。
- `billSummary` 改为按 expense/revenue 科目侧 + `posting.category_id`。
- `buildOverview` 余额改 `SUM(posting.amount)`；`account.balance` 仅缓存。
- 兼容层 `GET/POST /ledger`。

**测试**
- 六类场景：消费/收入/互转/信用卡还款/退款/外币兑换。
- 负例：不平衡、缺汇率、被引用删除。
- 全账户 `余额 == SUM(posting.amount)`。
- 2026-01~11 月度账单与 Firefly 差 < 0.01。
- 幂等：同 source+external_id 重复提交。

### M0-03 F-02 账户增强

- 账户请求/响应加 6 字段。
- `joint` 必须挂 family 主体。
- `managed` 强制 `include_in_stats=false`。
- `linked_account_id` 非自指、双向自动补齐。
- `share_scope=custom` 至少一条 share。
- 信用卡 `bill_currency` 展示/汇总规则。

### M0-04 F-50 回收站

- `GET /trash`、`POST /trash/:id/restore`、`DELETE /trash/:id`。
- 删除快照 journal+postings 到 trash；恢复保留原 id/external_id。
- 被 `zzz_ia_cash_flows`、`zzz_insurance_premium`、`zzz_asset_ledger` 引用时 409。
- 定时任务 `asset_trash_purge` 每日 03:10；保留天数读 `system_config`。
- 权限：`finance:admin` + 主体 owner。

### M0-05 F-41 前端拆分

- `src/views/modules/zzz/asset/index.vue` 拆壳 + 9 Tab。
- 公共组件 `MoneyText` / `EntryTypeTag` / `CategoryPicker` / `AccountPicker` /
  `DateRangePicker` / `SubjectSwitcher`。
- ECharts 按需引入，首屏不加载图表。
- `src/types/asset.ts` 金额改 string，全链路无 number 金额。
- 删除提示“可在回收站恢复”。

---

## 6. 数据安全与上线顺序

1. **开发库先行**：备份 `zzz_asset_*` 与 `file_references`，执行 020 → 021 → 022，
   跑全量余额/账单/Firefly 对比。
2. **生产窗口**：停写 → 备份（pg_dump）→ 020 → 021 → 022 → 校验 → 启动。
3. **回滚开关**：
   - `finance.ledger_engine=legacy|journal`
   - `finance.subject_scope=false` 退回旧 overview
4. **旧数据**：`zzz_asset_ledger` 保留只读，不转分录，避免与期初重复。
5. **对账**：期初后净资产目标 `316,191.58 CNY`；46 个账户差异 0；月度差 < 0.01。

---

## 7. 主要风险

| 风险 | 应对 |
|---|---|
| 迁移分号/拆句失败 | 落地前补齐分号，单测 SplitSQL；020~022 连续执行两次 |
| 生产 schema 是 public | 迁移不绑定 schema 名，删除 schema 注释 |
| 外币期初折算错误 | 无汇率直接失败并输出账户清单 |
| 旧前端失效 | `/ledger` 兼容层 + M0-05 后切新接口 |
| 余额双写不一致 | 余额只读推导，balance 仅缓存；每日校验任务 |
| 统计口径散落 | Countable 唯一实现 + 8 组矩阵测试 |
| 生产数据误删 | 回收站 + 备份 + 维护窗口 |

---

## 8. 保险与投资分析（后续里程碑）

### 保险（M3）

- `zzz_insurance_policy`：保单、被保人、`subject_id`、`include_in_net_worth`、
  `count_mode`、保额、保费、缴费周期。
- `zzz_insurance_premium`：缴费计划/实缴，`journal_id` 关联复式凭证。
- 提醒：默认 90/30/7 天，policy 级覆盖；推送渠道 `jsonb{inapp,openclaw,webhook}`。
- 附件：复用 RustFS + fileref，不新建存储。
- D09：`PayPremium` 事务内写 journal（保险费用科目 + 银行/现金账户）。

### 投资分析（M5）

- 现有 `zzz/ia` 13 张表继续作为交易/持仓真值，M0 不改。
- M5 给 ia 相关表加 `subject_id`，并接入 `Countable` 统计口径。
- 券商接入只读：先做 provider 选型与只读同步，不自动交易。
- 资产模块通过 `ia_bridge.go` 读取持仓估值；保险/投资附件统一 filestore。

---

## 9. 已确认

1. 生产 schema：`public`；迁移不绑定 schema。
2. 期初日期：`2027-01-01`（业务上线日）。
3. 启动顺序：M0-01 已落地；下一步 M0-02，开发库先演练 021/022。

> M0-01 已应用开发库（020）。生产 020 可随下次发布执行；生产 022 必须等待备份与维护窗口。
