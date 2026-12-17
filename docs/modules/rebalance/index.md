# 资产配置与再平衡（WFO-25 后端）

> 代码：`zzz/rebalance`、`zzz/asset`（资产分类字段）
> 路由：`/api/v1/zzz-rebalance`
> 迁移：`migrations/postgres/041_rebalance.sql`
> 权限：`rebalance.read`、`rebalance.create`、`rebalance.update`、`rebalance.delete`（editor 默认全量，viewer 仅只读；管理员通配权限可用）
> 目标：为资产账户/条目增加统一的资产配置分类字段，并提供配置模型与目标权重模型（WFO-26 再平衡工作表/草案/CSV 导出将基于该模型实现）。

---

## 1. 资产分类字段（WFO-25）

迁移 041 为资产账户与条目增加 `asset_class` 字段：

- `zzz_asset_account.asset_class VARCHAR(32) NOT NULL DEFAULT ''`
- `zzz_asset_item.asset_class VARCHAR(32) NOT NULL DEFAULT ''`

使用方式：

- 资产账户 `POST/PUT /api/v1/zzz-asset/accounts` 支持 `asset_class` 字段；条目 `POST/PUT /api/v1/zzz-asset/items` 同样支持。
- 服务层自动去空格转小写；留空表示按账户/条目类型推导默认分类（再平衡计算阶段使用）。
- 建议分类值：`cash`、`fixed_income`、`equity`、`etf`、`fund`、`real_estate`、`commodity`、`other`；投资分析标的 `zzz_ia_assets.asset_class` 已由 WFO-15 canonical 元数据提供，无需重复设置。
- 账户/条目查询与详情响应均返回 `asset_class`。

---

## 2. 配置模型与目标权重 API

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/api/v1/zzz-rebalance/profiles?page=&page_size=&subject_id=&status=&keyword=` | `rebalance.read` | 分页列表，返回 `items/total/has_more/page/page_size`，每项含 `targets` |
| POST | `/api/v1/zzz-rebalance/profiles` | `rebalance.create` | 创建配置模型 |
| GET | `/api/v1/zzz-rebalance/profiles/:id` | `rebalance.read` | 配置模型详情（含目标权重） |
| PUT | `/api/v1/zzz-rebalance/profiles/:id` | `rebalance.update` | 更新配置模型 |
| DELETE | `/api/v1/zzz-rebalance/profiles/:id` | `rebalance.delete` | 软删除配置模型 |
| GET | `/api/v1/zzz-rebalance/profiles/:id/targets` | `rebalance.read` | 返回 `{items:[target]}` |
| PUT | `/api/v1/zzz-rebalance/profiles/:id/targets` | `rebalance.update` | 全量替换目标权重，返回配置模型详情 |

### 2.1 配置模型字段

`CreateProfileReq` / `UpdateProfileReq`：

- `name`：名称（必填，≤120 字符）
- `subject_id`：关联财务主体（可选；更新传 `0` 清空）
- `currency`：估值币种，当前仅支持 `CNY`
- `drift_threshold_percent`：默认绝对权重偏离容忍阈值，单位百分点（0–100，默认 5，即 5%）
- `status`：`active` / `paused` / `archived`（默认 active）
- `note`：备注

### 2.2 目标权重字段与校验

`PUT /profiles/:id/targets` 请求体：

```json
{
  "items": [
    {"asset_class": "equity", "target_percent": 60, "tolerance_percent": 5},
    {"asset_class": "fixed_income", "target_percent": 30, "tolerance_percent": 0},
    {"asset_class": "cash", "target_percent": 10, "tolerance_percent": 0}
  ]
}
```

- `asset_class`：必填，去空格转小写，不可重复，≤32 字符
- `target_percent`：0–100，保留 4 位小数；同一模型所有分类合计必须等于 100%（容差 0.01%）
- `tolerance_percent`：0–100 百分点；`0` 表示使用模型默认 `drift_threshold_percent`
- 目标替换在事务内完成；模型删除为软删除，关联目标随删除不再对外可见

### 2.3 访问控制

- 管理员可访问全部配置模型。
- 非管理员仅可访问 `owner_user_id=当前用户` 或关联 `subject_id` 财务主体（主体所有者或成员）的配置模型。
- 创建/更新时绑定 `subject_id` 需主体存在且当前用户可访问。

---

## 3. 测试状态

- 单元测试（`zzz/rebalance/rebalance_test.go`）：模型默认值与非法币种/阈值/状态校验、目标比例合计 100% 与重复分类校验、RBAC 权限播种（保留其他模块权限，viewer 只读，editor 全量）全部通过；`go build ./...`、`go test -short ./zzz/rebalance`、`go test -short ./zzz/asset` 通过。
- PG 测试（`zzz/rebalance/rebalance_pg_test.go`）：`TestRebalanceProfilesAndTargetsPostgres` 已编写，覆盖配置模型 CRUD、目标替换、目标合计校验、主体成员访问范围、软删除及迁移 041 的 `asset_class` 列存在性；受开发库网络中断影响尚未执行，待网络恢复后补跑并回写结果。
- 生产：迁移 `041_rebalance.sql` 与 `zzz-rebalance` 模块尚未部署；WFO-26 再平衡工作表计算/草案/CSV 导出待后续实现。
