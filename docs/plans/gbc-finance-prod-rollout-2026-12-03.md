# 财务域 M0 生产执行记录（2026-12-03）

> 数据库：`GoBackendCoreDatabase` @ `10.144.144.10:58432`，schema `public`
> 执行时间：2026-12-03 16:17 (+08:00)
> 结果：020、021、022 全部成功，内置校验通过。
> 注意：当前生产账户/期初为占位数据，真实数据后续由 OpenClaw 导入；导入后需按主规划第 9 节重建期初。

## 1. 执行前状态

- 迁移版本：019
- 业务表：127 张
- 数据库大小：约 55 MB
- 资产账户：5 个（全部 CNY，无非 CNY 账户）
- 旧流水：3 条
- 账户余额合计：2000.0000 CNY
- 最新汇率：USD 7.10000000（2026-11-29）
- 020/021/022 对应表均不存在

## 2. 备份

逻辑备份（JSON + gzip）：

```text
backups/prod-finance-20261203/GoBackendCoreDatabase-pre-020-021-022.dump.gz
size=112519 bytes
sha256=a876a51d40448dc345f37923d613627aa0270035bde01c6aa7d8453c3aa6a4dc
tables=127 rows=1952
```

服务端快照表：

```text
_bak_finance_20261203_zzz_asset_account
_bak_finance_20261203_zzz_asset_category
_bak_finance_20261203_zzz_asset_ledger
_bak_finance_20261203_zzz_asset_fx_rate
_bak_finance_20261203_zzz_asset_item
_bak_finance_20261203_zzz_asset_valuation
_bak_finance_20261203_zzz_asset_snapshot
_bak_finance_20261203__migrations
```

备份文件在本地 `backups/`（已被 `.gitignore` 忽略），未提交仓库。

## 3. 已应用迁移

| 版本 | 文件 | 结果 |
|---|---|---|
| 020 | `020_fin_subject.sql` | 成功 |
| 021 | `021_asset_double_entry.sql` | 成功 |
| 022 | `022_fin_opening.sql` | 成功 |

执行后：

- 表数量：142
- 资产账户：6 个（新增“期初余额科目”）
- 期初凭证：1 张
- 分录：2 条
- 期初记录：1 条

## 4. 校验结果

```text
balance_mismatches=0
unbalanced_journals=0
non_cny_accounts=0
legacy_ledger=3（未改动）
```

账户：

```text
工商银行     0.0000 CNY  subject=1
招商银行     0.0000 CNY  subject=1
农业银行     0.0000 CNY  subject=1
建行信用卡   0.0000 CNY  subject=1
中国银行     2000.0000 CNY subject=1
期初余额科目 -2000.0000 CNY subject=1  include_in_assets=false
```

- 只有中国银行余额非零，因此只生成 1 张期初凭证。
- 期初对手方为 -2000 CNY，`SUM(amount_cny)=0`。
- 净资产口径仍为 2000 CNY。

## 5. 回滚

优先级从高到低：

1. 恢复逻辑备份：
   `migrate.RestoreBackup` 或对应恢复工具。
2. 从 `_bak_finance_20261203_*` 快照表回写。
3. 仅在无业务写入时，才考虑删除 021/022 新表并回滚 020 列。

注意：022 已写入期初凭证和 `zzz_fin_opening`，不要只删表不回滚账户 `subject_id` 与余额。

## 5.1 M1-M3 结构迁移（2026-12-03 追加）

| 版本 | 文件 | 结果 |
|---|---|---|
| 023 | `023_fin_budget_rule.sql` | 成功 |
| 024 | `024_fin_reminder.sql` | 成功 |
| 025 | `025_fin_insurance.sql` | 成功 |

- 备份：`backups/prod-finance-20261203-m1m3/GoBackendCoreDatabase-pre-023-024-025.dump.gz`
- 142 张表，2007 行，116320 bytes
- SHA256：`73d1bfe6af304f44555b85e40fd866715ee998afd359c421cfac77f00288cc11`
- 只新增结构，未写入预算/规则/提醒/保险数据。
- 业务数据由 OpenClaw 后续写入。

## 5.2 M4-M5 结构迁移（2026-12-03 追加）

| 版本 | 文件 | 结果 |
|---|---|---|
| 026 | `026_fin_report_archive.sql` | 成功 |
| 027 | `027_ia_subject.sql` | 成功 |

- 备份：`backups/prod-finance-20261203-m4m5/GoBackendCoreDatabase-pre-026-027.dump.gz`
- 148 张表，2010 行，116743 bytes
- SHA256：`55aa9cbf39d1eb3e0ce6e9535ad3ea4174c665f607d70ccacacf43510aa69a42`
- 027 只给 `zzz_ia_accounts` 增加 `subject_id`，未改历史数据。

## 6. 后续

- 生产后端尚未重启/部署新代码，新的凭证 API、FX 同步任务、账户鉴权要等发布后生效。
- 生产 `asset_fx_sync` 首次运行前可手动触发一次：
  `POST /api/v1/zzz-asset/fx-rates/sync`
- 生产默认主体暂无成员，账户鉴权按兼容策略放行；补成员后自动启用。
