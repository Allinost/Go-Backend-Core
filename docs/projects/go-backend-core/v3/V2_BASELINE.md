# V2 冻结基线（V3-P0-01）

> 冻结日期：2026-12-03
> 状态：**进行中**（分支/tag、迁移行数已登记；MySQL 物理快照待运维确认）

## 1. 代码基线

| 项 | 值 |
|---|---|
| 分支 | `feature-V2` |
| 最新提交 | `a182ab0`（feat(config): 构建配置去隐私化并支持纯前端项目） |
| 冻结 tag | `v2-freeze-2026-12-03` |
| V3 关系 | `feature-V3` 已包含 `feature-V2` 全部提交（`git rev-list --count feature-V3..feature-V2` = 0） |
| V2 迁移脚本 | 17 个，位于 `feature-V2:migrations/mysql/001`–`017`，V3 已移除 |

V2 分支只允许安全修复/数据修复，不再新增功能。

## 2. 数据迁移记录

V3 已通过 `cmd/v3migrate` 完成 V2 → PostgreSQL 的数据导入：

| 范围 | 记录 |
|---|---|
| 业务模块 | goodser 181 行 + 默认系列；shopchecker 222 行；login3rd 13 行；ia 18 行；均 `verify` 通过 |
| 核心 | users 5→6、roles 4、permissions 35→116、role_permissions 32→48、user_roles 有效 4→5、api_keys 5→6、file_references 66 |
| 公共 | outbox 33、webhook_configs 6、webhook_delivery_logs 89、servicenav_type 6、servicenav_item 10、action_logs 2→5、connectors 0 |
| PM | 不迁移 V2 PM 业务数据；V3 PM 为权威数据（V2 资产/接入点多与 V3 ID 重叠或已删除） |

详细记录：

- [core-public-v2-to-v3.md](../../../migrations/core-public-v2-to-v3.md)
- [business-modules-v2-to-v3.md](../../../migrations/business-modules-v2-to-v3.md)
- [goodser-v2-to-v3.md](../../../migrations/goodser-v2-to-v3.md)

## 3. 快照与回滚

- 导入前 V3 备份位于 `.gitignore` 的 `backups/`：`v3_core_before_load.json`、`v3_public_before_load.json`、`v3_all.json`、`ia_v3_before_load.json`。
- V2 MySQL 只读快照需运维在旧机器确认保留 ≥ 7 天；当前仓库不保存数据库快照本体。
- V2 服务在 V3 稳定前保持运行；V3 稳定 7 天后按 P9 任务评估下线。

## 4. 待办（关闭 P0-01 前）

- [ ] 确认 V2 MySQL 物理快照位置/时间/保留策略
- [ ] 记录快照后 V2 行数清单（与迁移记录对齐）
- [ ] 将 tag 与快照信息回填到任务台账并关闭 P0-01

## 5. 校验命令

```bash
# 确认 V3 包含 V2 全部提交
git rev-list --count feature-V3..feature-V2   # 期望 0

# 查看 V2 基线与迁移文件
git log --oneline --decorate -1 feature-V2
git ls-tree -r --name-only feature-V2 migrations/mysql

# 数据迁移校验（需要 V2 MySQL + V3 PG 环境）
go run ./cmd/v3migrate verify -scope core
go run ./cmd/v3migrate verify -scope public
go run ./cmd/v3migrate verify -scope business
```
