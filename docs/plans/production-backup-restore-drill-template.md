# 生产备份与恢复演练报告模板

- 演练日期：
- 操作人：
- 环境：生产 / 预发 / 本地
- 后端版本与迁移版本：
- 关联任务：WFO-08 / WFO-09 / WFO-33
- 测试数据规则：仅使用 `UATPROD-` 前缀；不得在生产直连数据库修改业务数据；演练结束经 API 清理并复查残留为 0。

## 1. 备份导出

| 项 | 结果 |
|---|---|
| 导出任务 ID | |
| 导出模块（全量/指定） | |
| 表数量 / 行数 / 归档大小 | |
| 归档 SHA256 | |
| manifest 键 | |
| data 键 | |
| 任务状态 | success / failed |
| 失败原因（如有） | |

## 2. 恢复 dry-run

| 项 | 结果 |
|---|---|
| manifest_key | |
| checksum_verified | true / false |
| migration_compatible | true / false |
| 目标库迁移版本 / 备份版本 | |
| total_tables / total_rows | |
| missing_tables | |
| column_diffs | |
| warnings | |
| issues | |
| report.ok | true / false |

## 3. 临时库恢复演练（如执行）

| 项 | 结果 |
|---|---|
| dump 文件与 sha256 | |
| 临时库名称 | |
| 迁移版本校验 | |
| 核心表行数校验（users 等） | |
| 临时库清理结果 | |
| 耗时 | |

## 4. 结论与后续

- 是否达到恢复演练目标：
- 发现的问题与整改任务：
- 遗留风险：
- 生产数据残留复查（`UATPROD-` 前缀）：0 / 非 0（说明）
