# 美食管理（food）

> 代码：`zzz/food`
> 路由：`/api/v1/zzz-food`
> 规划：[zzz-food-asset-v3-plan-2026-11-29.md](../../plans/zzz-food-asset-v3-plan-2026-11-29.md)
> 数据字典：[data-dictionary.md](data-dictionary.md)
> 当前范围：团购外卖 + 储值 API + 私人厨房/菜谱构建器后端（主数据、图保存、DAG/关键路径）。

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
- 筛选：关键词、店铺/分店、渠道、平台、价格区间、省/市/区、指定日期、餐段、周几。
- 今日推荐：按评分降序、价格升序；返回未来 7 天可用日期。
- 低价日历：按天返回最低可用价；无可用优惠返回 `available=false`。
- 规则语义：规则之间 OR；单规则内周几/餐段/工作日周末/有效期 AND；`holiday` 暂未接节假日日历。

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
- 余额/本金/赠送、币种、有效期、状态、备注。
- 流水与卡片余额在同一数据库事务内更新。

### 1.4 标签

- `zzz_food_merchant_tag` 已建表；优缺点随店铺创建/修改时保存，暂未提供独立标签 CRUD。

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

---

## 3. 前端

Go-Frontend-Core 已接入：

- 路由：`/modules/zzz/food`
- API：`src/api/food.ts`
- 类型：`src/types/food.ts`
- 页面：`src/views/modules/zzz/food/index.vue`
- Tab：今日推荐 / 低价日历 / 店铺 / 优惠 / 储值 / 菜谱 / 地图
- 支持：今日推荐、未来 30 天低价日历、店铺/分店、优惠规则、储值卡与流水抽屉、菜谱列表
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

默认角色：`editor`（除 delete）、`viewer`（只读）。初始化时幂等播种。

---

## 5. 待办

- 与 geo 的区域筛选/导航按钮联动。
- 节日日历（`holiday` 规则）。
- 食材价格接 Shopchecker V3（字段/表已预留）。
- 浏览器端到端冒烟与性能基线。
