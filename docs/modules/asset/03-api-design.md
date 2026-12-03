# asset API（M0-01）

> 路由前缀：`/api/v1/zzz-asset` ｜ 鉴权：登录中间件 + `asset.*` 权限。
> 金额：既有接口仍兼容 float；M0-02 新增 journal 接口使用 string。

## 1. 财务主体

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/subjects` | `asset.subject:read` | 主体列表 |
| POST | `/subjects` | `asset.subject:create` | 新建主体 |
| GET | `/subjects/:id` | `asset.subject:read` | 主体详情 |
| PUT | `/subjects/:id` | `asset.subject:update` | 更新主体 |
| DELETE | `/subjects/:id` | `asset.subject:delete` | 删除主体（有子主体/账户时拒绝） |
| GET | `/subjects/:id/members` | `asset.subject:read` | 成员列表 |
| POST | `/subjects/:id/members` | `asset.subject:update` | 添加/更新成员角色 |
| DELETE | `/subjects/:id/members/:user_id` | `asset.subject:update` | 移除成员 |

主体请求字段：`name`、`subject_type`、`parent_id`、`owner_user_id`、`currency`、`include_in_stats`、`sort_order`、`status`、`note`。

## 2. 账户共享

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/accounts/:id/shares` | `asset.share:read` | 共享列表 |
| POST | `/accounts/:id/shares` | `asset.share:create` | 新增共享 |
| DELETE | `/accounts/:id/shares/:subject_id` | `asset.share:delete` | 移除共享 |

请求字段：`subject_id`、`permission(read|write)`、`expire_at`（可选）。

## 3. 总览视图

`GET /overview?scope=&subject_id=`

- 不传 `scope`：保持旧行为，统计所有 `include_in_assets` 账户。
- `scope=person`：主体本人 own 账户，不含 joint/managed。
- `scope=family`：主体子树内可计数账户，含 joint，不含 managed。
- `scope=include_managed`：家庭视图 + managed/third_party 账户。
- `scope=include_hidden`：包含 `subject.include_in_stats=false` 的主体，标记为未计入。

## 4. 错误码

| 码 | 含义 |
|---|---|
| 44009 | 财务主体不存在 |
| 44010 | 主体层级成环 |
| 44011 | 主体仍有子主体 |
| 44012 | 主体仍有账户 |
| 44013 | 父主体非法 |
| 44014 | 主体成员不存在 |
| 44015 | 账户共享不存在 |
