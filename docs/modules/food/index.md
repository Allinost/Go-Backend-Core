# 美食管理（food）

> 代码：`zzz/food`
> 路由：`/api/v1/zzz-food`
> 规划：[zzz-food-asset-v3-plan-2026-11-29.md](../../plans/zzz-food-asset-v3-plan-2026-11-29.md)
> 数据字典：[data-dictionary.md](data-dictionary.md)
> 当前范围：团购外卖 + 美食历史（已吃记录/评分/评价回顾）+ 储值 API + 私人厨房/菜谱构建器后端（主数据、图保存、DAG/关键路径）。

---

## Swagger / OpenAPI 覆盖

- `zzz/food` 注册在 `/api/v1/zzz-food` 下的 74 个操作（店铺/标签/分店/优惠/美食历史/储值/菜谱/厨具/食材调料）均已在 `zzz/food/handler.go` 补齐 Swagger 注释，统一标注 `@Security BearerAuth`，请求/响应模型与实际绑定类型一致。
- 关联模块 `geo`（12 个操作，含公开的瓦片代理 `/geo/tiles/{z}/{x}/{y}`）、`settings`（8 个操作）、`servicenav`（10 个操作）、`webhook`（13 个操作）、`ops`（38 个操作，含维护模式与主机台账）均已覆盖。
- 重建命令：`swag init -g cmd/server/docs.go -o api/swagger --parseDependency --parseInternal`，产物位于 `api/swagger/`（`swagger.json`、`swagger.yaml`、`docs.go`）。

---

## 1. 已实现

### 1.1 店铺/分店

```text
GET    /api/v1/zzz-food/merchants
POST   /api/v1/zzz-food/merchants
GET    /api/v1/zzz-food/merchants/:id
PUT    /api/v1/zzz-food/merchants/:id
DELETE /api/v1/zzz-food/merchants/:id

GET    /api/v1/zzz-food/branches?merchant_id=
POST   /api/v1/zzz-food/branches
PUT    /api/v1/zzz-food/branches/:id
DELETE /api/v1/zzz-food/branches/:id
```

- 店铺：名称、分类、5 分制评分、备注、默认地址、优缺点标签。
- 分店：省/市/区/地址、经纬度、电话、营业时间、排序。
- 店铺列表支持关键词、省/市/区筛选；分店删除/店铺删除为软删除，店铺删除级联分店/优惠。

### 1.2 团购/外卖/优惠

```text
GET    /api/v1/zzz-food/offers
POST   /api/v1/zzz-food/offers
GET    /api/v1/zzz-food/offers/:id
PUT    /api/v1/zzz-food/offers/:id
DELETE /api/v1/zzz-food/offers/:id
GET    /api/v1/zzz-food/offers/recommendations/today
GET    /api/v1/zzz-food/offers/calendar/low-price
```

- 渠道：`groupbuy` / `delivery` / `dinein`。
- 可用规则：周几（1=周一...7=周日）、餐段（breakfast/lunch/dinner/late_night）、工作日/周末/节假日、时段、有效期。
- 节假日判定复用基础日历 `docs/modules/calendar/index.md`（内置 2025/2026/2027 中国法定节假日与调休上班安排，未收录年份按工作日兜底）。
- 筛选：关键词、店铺/分店、渠道、平台、价格区间、省/市/区、指定日期、餐段、周几。
- 今日推荐：按评分降序、价格升序；返回未来 7 天可用日期。
- 低价日历：按天返回最低可用价；无可用优惠返回 `available=false`，并附带基础日历字段（`day_type`/`is_workday`/`is_holiday`/`holiday_name`）。
- 美食优惠支持有效期内/过期状态展示：已过 `valid_to` 但仍为 active 的优惠在列表标注「已过期」，并由 FinanceHealth `food.offer_expired_active` 只读提醒跳转 `/modules/zzz/food?tab=offers`（不自动修改优惠状态）。
- 规则语义：规则之间 OR；单规则内周几/餐段/工作日/周末/节假日/有效期 AND。
  - `workday`：法定工作日（含调休上班日，不含法定节假日）；
  - `weekend`：自然周六/周日；
  - `holiday`：法定节假日（已接入基础日历 `internal/services/calendar`，内置 2025/2026/2027 数据，未收录年份按周一至周五兜底）。

### 1.2.1 美食历史（已吃记录）

```text
GET    /api/v1/zzz-food/history?page=&page_size=&keyword=&kind=&merchant_id=&offer_id=&recipe_id=&min_rating=&max_rating=&from=&to=
GET    /api/v1/zzz-food/history/stats?keyword=&kind=&min_rating=&max_rating=&from=&to=
POST   /api/v1/zzz-food/history
POST   /api/v1/zzz-food/history/import
GET    /api/v1/zzz-food/history/:id
PUT    /api/v1/zzz-food/history/:id
DELETE /api/v1/zzz-food/history/:id
```

- 类型：`groupbuy` 团购、`delivery` 外卖、`homemade` 自制菜、`dinein` 到店。
- 字段：标题、店铺/分店、日期 `eaten_at`、花费 `amount`、5 分制 `rating`、评价 `review`、标签 `tags`。
- 导入关联：
  - 传 `offer_id` 时可自动带入团购/外卖的标题、店铺、分店、金额，并按优惠渠道推断类型。
  - 传 `recipe_id` 时自动识别为自制菜，带入菜谱名与成本。
  - 也可手动填写类型与标题，不关联任何优惠/菜谱。
- 批量导入 `POST /history/import`：`{"items":[CreateFoodHistoryReq...]}`，单次最多 200 条；整批先校验再写入，任一条非法则整批不落库，并返回第 N 条错误原因。
- 回顾统计 `GET /history/stats`：总数、平均评分、累计花费、按类型分布；支持与列表相同的筛选条件。
- 列表支持关键词（标题/评价/店铺/优惠/菜谱）、类型、店铺/分店/优惠/菜谱、评分区间、日期区间筛选。
- 删除为软删除；不存在或已删除的记录返回 404。

### 1.3 储值

```text
GET    /api/v1/zzz-food/stored-values?merchant_id=&status=
POST   /api/v1/zzz-food/stored-values
GET    /api/v1/zzz-food/stored-values/:id
PUT    /api/v1/zzz-food/stored-values/:id
DELETE /api/v1/zzz-food/stored-values/:id
GET    /api/v1/zzz-food/stored-values/:id/transactions
POST   /api/v1/zzz-food/stored-values/:id/transactions
```

- 流水类型：`recharge` 充值、`consume` 消费、`refund` 退款、`withdraw` 退卡、`adjust` 调整。
- 充值同时增加余额/本金；消费/退卡校验余额；调整支持正负；余额不允许为负。
- 余额/本金/赠送、币种、有效期、状态、备注；`status` 仅支持 `active`/`inactive`（创建与更新均校验，大小写归一）。
- `PUT /stored-values/:id` 修改余额时在同一事务内锁定储值卡，按新旧余额差额写入一条 `adjust` 流水（正负差额即流水金额），并同步更新关联资产条目 `zzz_asset_item.balance`（按 `food_card_id`）；仅修改名称/状态等非余额字段不产生 0 金额流水，但仍同步资产余额。
- 前端储值卡卡片对 active 且余额 > 0 的卡片标注到期状态（已过期/今天到期/30 天内到期），并支持通过 FinanceHealth `food.stored_value_expiring` 只读提示跳转 `/modules/zzz/food?tab=stored`。
- 流水与卡片余额在同一数据库事务内更新；储值卡编辑与资产条目余额同步也在同一事务内完成。

### 1.4 标签

```text
GET    /api/v1/zzz-food/merchant-tags?merchant_id=&tag_type=
POST   /api/v1/zzz-food/merchant-tags
GET    /api/v1/zzz-food/merchant-tags/:id
PUT    /api/v1/zzz-food/merchant-tags/:id
DELETE /api/v1/zzz-food/merchant-tags/:id
```

- `zzz_food_merchant_tag` 支持独立标签 CRUD（优点 `pro` / 缺点 `con`），字段 `merchant_id`、`tag_type`、`tag`（非空、最多 64 字符）、`sort_order`。
- 按 `merchant_id` 查询时校验店铺存在且未删除；列表支持 `tag_type=pro/con` 过滤，按 `sort_order, id` 排序。
- 店铺创建/修改时的 `pros`/`cons` 仍作为整组标签替换入口，与标签 CRUD 共用同一张表；前端美食页店铺行增加「标签」入口，弹窗支持新增/编辑/删除并按类型展示。
- 权限复用 `food.merchant` 的 read/create/update/delete；标签不存在返回 404。

### 1.5 私人厨房 / 菜谱

```text
GET/POST      /api/v1/zzz-food/recipe-categories
PUT/DELETE    /api/v1/zzz-food/recipe-categories/:id

GET/POST      /api/v1/zzz-food/recipes
GET/PUT/DELETE /api/v1/zzz-food/recipes/:id
GET/PUT       /api/v1/zzz-food/recipes/:id/graph
POST          /api/v1/zzz-food/recipes/:id/copy
GET           /api/v1/zzz-food/recipes/:id/scale?target_servings=2
POST          /api/v1/zzz-food/recipes/:id/publish
GET           /api/v1/zzz-food/recipes/:id/versions
GET           /api/v1/zzz-food/recipes/:id/versions/:version_no
POST          /api/v1/zzz-food/recipes/:id/versions/:version_no/restore

GET/POST      /api/v1/zzz-food/utensil-categories
GET/POST      /api/v1/zzz-food/utensils
GET/POST      /api/v1/zzz-food/utensils/:id/functions

GET/POST      /api/v1/zzz-food/item-categories
GET/POST      /api/v1/zzz-food/items
GET/POST      /api/v1/zzz-food/items/:id/prices
```

画布语义：

- 节点：`start / end / step / item / subrecipe`。
- 边：`flow`（步骤先后）、`input`（食材/调料 → 步骤）、`subflow`（子流程）。
- 并行：同一节点多条 `flow` 出边；汇合：一个步骤多条 `flow` 入边时等待所有前置（AND）。
- 校验：唯一 start/end、DAG 无环、步骤可达、食材节点必须接入步骤、子流程必须有入边/出边、步骤必须有耗时。
- 耗时：关键路径最长路径；厨具步骤时间取 `duration_seconds`，范围取 `duration_max_seconds`。
- 子流程：节点 `ref_id` 指向子菜谱；未显式配置耗时时取子菜谱总耗时。
- 份量：菜谱 `base_servings` + `GET /scale?target_servings=N` 返回按比例缩放后的用量和成本。

> 画布前端使用 AntV X6；后端只做图校验、耗时、成本与持久化。

版本：

- `POST /publish` 将当前图/用量/元信息写入 `zzz_food_recipe_version`，状态改为 `published`，`version_no` 递增。
- `GET /versions` 返回版本列表（快照体省略，避免列表过大）。
- `GET /versions/:version_no` 返回完整快照。
- `POST /versions/:version_no/restore` 用快照恢复图与元信息，状态改为 `draft`，保留历史版本。
- 回滚不会覆盖/删除旧版本；下一次发布使用当前 `version_no`。

---

## 2. 迁移

`migrations/postgres/010_food.sql`

| 表 | 用途 |
|---|---|
| `zzz_food_merchant` | 店铺 |
| `zzz_food_branch` | 分店/地点 |
| `zzz_food_offer` | 团购/外卖/到店优惠 |
| `zzz_food_offer_rule` | 可用规则 |
| `zzz_food_stored_value` | 储值卡 |
| `zzz_food_stored_value_txn` | 储值流水 |
| `zzz_food_merchant_tag` | 优缺点/标签 |

`migrations/postgres/011_food_recipe.sql`

| 表 | 用途 |
|---|---|
| `zzz_food_recipe_category` | 菜谱多级分类 |
| `zzz_food_recipe` | 菜谱/模板/子流程/总耗时/成本 |
| `zzz_food_recipe_node` | 画布节点 |
| `zzz_food_recipe_edge` | 画布边 |
| `zzz_food_recipe_item` | 食材/调料用量与价格 |
| `zzz_food_recipe_version` | 菜谱版本快照 |
| `zzz_food_utensil_category` | 厨具多级分类 |
| `zzz_food_utensil` | 厨具/容量 |
| `zzz_food_utensil_function` | 厨具功能/精确或范围时间 |
| `zzz_food_item_category` | 食材/调料多级分类 |
| `zzz_food_item` | 食材/调料主数据 |
| `zzz_food_item_price` | 价格快照（manual/shopchecker） |

`migrations/postgres/031_food_history.sql`

| 表 | 用途 |
|---|---|
| `zzz_food_history` | 已吃记录：类型、标题、店铺/分店/优惠/菜谱关联、日期、金额、评分、评价、标签 |

---

## 3. 前端

Go-Frontend-Core 已接入：

- 路由：`/modules/zzz/food`
- API：`src/api/food.ts`
- 类型：`src/types/food.ts`
- 页面：`src/views/modules/zzz/food/index.vue`、`HistoryView.vue`
- Tab：今日推荐 / 低价日历 / 店铺 / 优惠 / 历史 / 储值 / 菜谱 / 厨具 / 食材调料 / 地图
- 支持：今日推荐、未来 30 天低价日历（标注法定节假日/调休上班日）、店铺/分店、优惠规则、美食历史、储值卡与流水抽屉、菜谱列表
- 美食历史：统计卡片（总数/平均评分/累计花费/来源分布）、关键词/类型/评分/日期筛选、卡片列表（星级、金额、评价、标签）、记录/导入弹窗（可选已有优惠或菜谱自动带入）、编辑/删除
- 菜谱列表：关键词搜索（菜名/食材/厨具）、分类筛选、模板筛选、复制、存为模板、从模板创建
- 菜谱构建器：`/modules/zzz/food/recipes/:id/builder`
  - AntV X6 画布
  - 添加厨具步骤/食材调料/子菜谱
  - flow/input/subflow 连线
  - 保存图、发布、版本列表、恢复
  - 显示总耗时/成本；旧图无坐标时自动排布
  - 点击节点打开属性面板：步骤厨具/功能/耗时、食材用量/单价、子菜谱
  - 节点复制/删除
  - 撤销/重做（Ctrl+Z / Ctrl+Shift+Z / Ctrl+Y）与自动布局
  - 点击连线打开属性面板：flow/input/subflow、标签、删除连线
  - 份量换算：1/2/3/4/6/8 人份，查看缩放后的用量与成本
  - 发布前校验并填写发布说明

---

## 4. 权限

资源 × 动作：

- `food.merchant` read/create/update/delete
- `food.offer` read/create/update/delete
- `food.stored_value` read/create/update/delete
- `food.recipe` read/create/update/delete
- `food.history` read/create/update/delete

默认角色：`editor`（除 delete）、`viewer`（只读）。初始化时幂等播种；已存在的 editor/viewer 角色只补齐缺失的默认权限，不覆盖管理员自定义授权。

---

## 5. 待办

- 与 geo 的区域筛选/导航按钮联动。
- 食材价格接 Shopchecker V3（字段/表已预留）。
- 浏览器端到端回归与性能基线。
