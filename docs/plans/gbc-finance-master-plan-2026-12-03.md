# GBC 财务域主规划（2026-12-03）

> 目标：以资产复式记账为底座，逐步接入保险、投资分析、预算/规则、税务导出与 OpenClaw 自动化。
> 基线：OpenClaw 交接包 D01–D24；生产 schema = `public`；业务上线日 = **2027-01-01**。
> 当前进度：**M0-01 主体模型、M0-02 复式记账内核已开发并应用到开发库**；生产 021/022 待备份与维护窗口。

---

## 1. 里程碑总览

| 阶段 | 主题 | 关键交付 | 依赖 |
|---|---|---|---|
| **M0** | 财务底座 | 主体、复式记账、账户增强、回收站、资产前端拆分 | — |
| M1 | 预算/规则/对账 | 预算、分类规则 dry_run/auto、对账页 | M0 |
| M2 | 自动化与提醒 | 定时刷新、信用卡/保险提醒、OpenClaw/Webhook 推送 | M0、M1 |
| M3 | 保险 | 保单、被保人、缴费计划、复式保费凭证、保单附件 | M0、M2 |
| M4 | 税务与报表 | 税务导出、年度报表、数据归档 | M0、M3 |
| M5 | 投资分析 | `zzz/ia` 挂 `subject_id`、券商只读接入、资产-投资对账 | M0、M3 |

---

## 2. M0 任务状态

| 任务 | 状态 | 说明 |
|---|---|---|
| M0-01 F-43 主体模型 | **done（开发库）** | 020 已应用；Subject/Member/Share/Countable/Overview scope |
| M0-02 F-01 复式记账内核 | **done（开发库）** | 021+022 已应用；journal/posting、转账、退款、回收站、对账、期初 USD 折算 |
| M0-03 F-02 账户增强 | **done** | 6 字段创建/更新与校验；前端表单已接；账户列表/详情/共享路由已接入主体与共享鉴权 |
| M0-03b 汇率每日同步 | **done** | open.er-api.com 主源 + Frankfurter 备用；每日 00:20 任务 |
| M0-04 F-50 回收站 | **done** | 021 表 + API + 每日 purge + 前端凭证/回收站 Tab |
| M0-05 F-41 前端拆分 | **done** | 壳 + 9 Tab 组件：总览/主体/账户/条目/流水/账单/退休/凭证/回收站 |

### 2.0 M1-M3 后端状态

| 任务 | 状态 | 说明 |
|---|---|---|
| M1 预算 | **done（后端）** | `zzz_fin_budget`，预算 CRUD、月度/年度执行进度 |
| M1 分类规则 | **done（后端）** | `zzz_fin_category_rule`，dry_run、auto、创建凭证自动归类 |
| M2 提醒 | **done（后端）** | `zzz_fin_reminder`，信用卡账单/还款、预算超支、保险保费；每日 00:50 扫描；`asset.reminder.created` 写入集成外盒 |
| M3 保险 | **done（后端+前端）** | 保单、被保人、缴费计划、复式缴费凭证、附件上传、CNY/USD 保费 |
| M1-M3 前端 | **done** | 预算规则、提醒、保险 Tab 已接入 |
| M4 税务与报表 | **done（后端+前端）** | 年度报表、税务 CSV、年度归档；报表 Tab 已接入 |
| M5 投资分析 | **partial（后端+前端主体）** | `zzz_ia_accounts.subject_id`、对账主体过滤、IA 账户主体表单；券商只读接入待做 |

### 2.1 M0-02 已实现（开发库）

- `zzz_asset_journal`：凭证头，支持双日期 `occurred_at/posted_at`、`source+external_id` 幂等、`status`。
- `zzz_asset_posting`：分录，同时存原币 `amount` 和 `amount_cny`，账户余额由分录维护。
- `zzz_asset_journal_trash`：删除凭证进回收站，30 天可恢复。
- 服务层：`CreateJournal`、`CreateTransfer`（跨币种）、`CreateRefund`（反向冲销）、`TrashJournal/Restore/Purge`、`JournalReconciliation`、`MonthlyJournalBill`。
- 金额校验：同币种 `SUM(amount)=0`；跨币种 `SUM(amount_cny)=0`；全量使用 `math/big.Rat`，新接口金额为 string。
- 022 期初：按账户余额生成 2027-01-01 凭证；USD 取 2027-01-01 前最新汇率；缺汇率直接失败并输出账户清单。
- 开发库已应用 021/022。执行时开发库无真实账户，仅创建系统“期初余额科目”。

---

## 3. 上线与期初口径

- **生产 schema**：`public`。迁移不得写死 `gobackendcore`，依赖连接 `search_path`。
- **期初日期**：`2027-01-01`（业务上线日），配置项建议 `finance.opening_date`。
- **期初来源**：Firefly `zzz_asset_account.balance`，生成 `zzz_fin_opening` + 期初 journal。
- **旧流水**：`zzz_asset_ledger` 不转分录，保留只读，避免与期初重复。
- **净资产验收**：迁移后期初口径净资产应为 `316,191.58 CNY`（以生产备份实测为准）。
- **46 个账户**：逐账户校验 `balance == SUM(posting.amount)`，差异必须为 0。

---

## 4. 美元/外币账户分析

### 4.1 现状

- 账户表已有 `currency` 字段，支持 USD 等币种。
- 汇率表 `zzz_asset_fx_rate` 记录 `1 单位 currency = rate_to_cny CNY`。
- 旧 `zzz_asset_ledger` 直接存原币金额，账单未统一折算；复式模型必须同时存 `amount` 与 `amount_cny`。

### 4.1.1 每日汇率同步

- 主源：`https://open.er-api.com/v6/latest/USD`，免费无 Key，每天更新，支持 CNY。
- 备用：`https://api.frankfurter.app/latest?from=USD&to=CNY`，ECB 参考汇率。
- 任务：`asset_fx_sync`，每天 00:20 执行；失败保留旧汇率。
- 手动：`POST /api/v1/zzz-asset/fx-rates/sync`。
- 详见 [05-fx-sync.md](../modules/asset/05-fx-sync.md)。

### 4.2 期初 USD 分录

以 USD 账户余额 `1000 USD`、期初汇率 `7.0000` 为例：

| 账户 | amount | currency | amount_cny |
|---|---:|---|---:|
| USD 账户 | +1000.0000 | USD | +7000.0000 |
| 期初余额科目 | -7000.0000 | CNY | -7000.0000 |

- `SUM(amount_cny) = 0`，满足跨币种平衡。
- 不要求同一币种分组各自为 0（USD 组只有 +1000，CNY 组只有 -7000）；校验规则是：
  - 全部同币种：`SUM(amount)=0`。
  - 跨币种：`SUM(amount_cny)=0`。
- 期初余额科目的 `currency` 固定 CNY，`amount = -SUM(amount_cny)`。

### 4.3 汇率缺失处理

- 取 `rate_date <= 2027-01-01` 的最新汇率。
- 找不到 USD 汇率时，**迁移失败**并输出账户 ID/名称/币种清单，不允许按 1:1 静默处理。
- 建议在上线前通过 `PUT /api/v1/zzz-asset/fx-rates` 写入 2027-01-01 的 USD 汇率。
- 业务确认：美元资产金额不大，允许四舍五入到分的差异；但汇率口径必须显式，不能用 1:1 掩盖。
- 当前无美元信用卡；`bill_currency` 已预留，后续接入双币种账单。

### 4.4 信用卡双币种

- `currency` = 消费币种，`bill_currency` = 账单币种。
- 账单展示用 `bill_currency`，净资产汇总统一用 `amount_cny`。
- 还款凭证：银行账户 `-A CNY`，信用卡账户 `+A`（按账单币种），`amount_cny` 平衡。

### 4.5 投资分析中的美元

- `zzz/ia` 已有 `currency` 字段与汇率表；M5 接 `subject_id` 后，美元持仓按同一 `amount_cny` 口径进入家庭/个人视图。
- 投资账户估值通过 `ia_bridge.go` 读取，不在资产模块重复计算汇率。

---

## 5. 保险设计（M3）

### 5.1 表

- `zzz_insurance_policy`：`subject_id`、保单号、险种、被保人、保额、保费、缴费周期、起止日、
  `include_in_net_worth`、`count_mode`、提醒提前天数、附件引用。
- `zzz_insurance_premium`：保单、期次、应缴/实缴日期、金额、`journal_id`、状态。
- 附件：RustFS + `fileref`，不新建对象存储。

### 5.2 记账

`PayPremium` 事务：

1. 写 `zzz_insurance_premium`（状态 paid）。
2. 写 journal：保险费用科目 `+amount`，银行/现金账户 `-amount`。
3. `journal.source='insurance'`，`external_id='premium-<id>'` 幂等。
4. 推送提醒渠道 `jsonb{inapp,openclaw,webhook}`。

### 5.3 统计

- 保单是否计入净资产由 `include_in_net_worth` + `count_mode` 控制。
- 家人保单独立 `subject_id`，家庭视图按 `Countable` 规则合并。
- 默认提醒 90/30/7 天，policy 级覆盖（D20）。

---

## 6. 投资分析设计（M5）

- 保留 `zzz/ia` 作为交易/持仓真值；M5 只加 `subject_id` 与只读接入，不重写交易逻辑。
- 券商接入只读：provider 选型 + 持仓/成交同步，不自动交易（D11）。
- 资产模块通过 `ia_bridge.go` 读取投资账户估值；保险/投资附件统一 fileref。
- 美元持仓统一按 `amount_cny` 进入净资产；汇率缺失时标记 `missing_fx`，不静默按 1:1。

---

## 7. 数据安全

1. 开发库先执行 020 → 021 → 022，跑余额/账单/Firefly 对比（已完成）。
2. 生产预检：执行 `scripts/finance-m0-02-preflight.sql`，确认非 CNY 账户都有 2027-01-01 前汇率（已完成，无非 CNY 账户）。
3. 生产窗口：备份 → 迁移 → 022 内置校验 → 抽查净资产/账户明细（**2026-12-03 已执行**，见 [生产执行记录](gbc-finance-prod-rollout-2026-12-03.md)）。
4. 回滚开关：`finance.ledger_engine=legacy|journal`、`finance.subject_scope=false`。
5. 所有金额 `NUMERIC(20,4)`；新接口 string；旧接口 float 兼容仅限 M0。
6. 删除凭证进回收站，30 天可恢复；被保险/投资引用时 409。

---

## 8. 下一步

1. **OpenClaw 导入准备**：真实数据导入后重建期初（见第 9 节）。
2. **M1-M3 前端已完成**：预算规则、提醒、保险 Tab。
3. **M2 推送已完成**：提醒写入 `asset.reminder.created` 外盒事件，由集成分发器投递。
4. **M5 收尾**：券商只读接入。
5. 生产后端/前端发布后，手动触发一次汇率同步并检查调度任务。

---

## 9. OpenClaw 真实数据导入

当前生产 020–022 已执行，但账户/流水/期初仍是占位数据，后续由 OpenClaw 导入真实数据。

推荐流程：

1. 暂停财务域写入，备份 `zzz_asset_*`、`zzz_fin_*`。
2. OpenClaw 导入账户、分类、余额和必要的历史流水。
3. 删除旧的迁移期初：
   - `zzz_asset_posting` 中属于 `source='migration' AND external_id LIKE 'opening-%'` 的分录
   - 对应 `zzz_asset_journal`
   - `zzz_fin_opening` 中 `as_of='2027-01-01'` 的记录
4. 重新执行 `022_fin_opening.sql`，按导入后的账户余额生成期初。
5. 校验 `balance = SUM(posting.amount)` 与 `SUM(amount_cny)=0`。
6. 恢复写入。

约束：

- 旧 `zzz_asset_ledger` 不直接转复式分录，避免与期初重复。
- OpenClaw 历史流水如要进复式账，必须写 `source='openclaw'` + `external_id`，保证幂等。
- 美元账户导入后必须有 2027-01-01 前汇率，否则 022 会失败。
- OpenClaw 导入完成后应调用一次 `POST /zzz-asset/fx-rates/sync`。
