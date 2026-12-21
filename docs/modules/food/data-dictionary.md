# 美食管理数据字典

> 迁移：`migrations/postgres/010_food.sql`、`011_food_recipe.sql`、`031_food_history.sql`
> 所有表均带 `created_at` / `updated_at`，业务表含软删除 `deleted` / `deleted_at`（如适用）。

## 1. 团购外卖

### zzz_food_merchant 店铺

| 列 | 类型 | 说明 |
|---|---|---|
| id | bigint | 主键 |
| name | varchar | 店铺/品牌名 |
| category | varchar | 分类 |
| rating | numeric(3,2) | 5 分制评分 |
| address_default | varchar | 默认地址 |
| status | varchar | active/inactive |
| note | text | 备注 |

### zzz_food_branch 分店

| 列 | 类型 | 说明 |
|---|---|---|
| id | bigint | 主键 |
| merchant_id | bigint | 店铺 |
| name | varchar | 分店名 |
| province / city / district | varchar | 行政区划 |
| address | varchar | 详细地址 |
| lat / lng | numeric | 经纬度（WGS84） |
| phone | varchar | 电话 |
| business_hours | jsonb | 营业时间 |

### zzz_food_offer 优惠

| 列 | 类型 | 说明 |
|---|---|---|
| id | bigint | 主键 |
| merchant_id | bigint | 店铺 |
| branch_id | bigint | 分店；空=全部门店 |
| title | varchar | 优惠标题 |
| channel | varchar | groupbuy/delivery/dinein |
| platform | varchar | 美团/饿了么等 |
| price / original_price | numeric | 团购价/原价 |
| purchase_url | varchar | 购买链接 |
| valid_from / valid_to | date | 有效期 |
| stock | int | 库存/限购 |
| status | varchar | active/inactive |

### zzz_food_offer_rule 可用规则

| 列 | 类型 | 说明 |
|---|---|---|
| offer_id | bigint | 优惠 |
| weekday | int[] | 周几（1-7） |
| day_part | text[] | breakfast/lunch/dinner/late_night |
| day_scope | varchar | any/workday/weekend/holiday |
| start_time / end_time | time | 具体时段 |
| valid_from / valid_to | date | 规则有效期 |

### zzz_food_merchant_tag 优缺点

| 列 | 类型 | 说明 |
|---|---|---|
| merchant_id | bigint | 店铺 |
| tag_type | varchar | pro/con |
| tag | varchar | 标签文本 |
| sort_order | int | 排序 |

### zzz_food_stored_value 储值卡

| 列 | 类型 | 说明 |
|---|---|---|
| id | bigint | 主键 |
| merchant_id / branch_id | bigint | 店铺/分店 |
| card_name | varchar | 卡名 |
| balance / principal / bonus | numeric | 余额/本金/赠送 |
| currency | varchar | 币种 |
| expire_at | date | 有效期 |
| status | varchar | active/inactive（API 创建/更新校验枚举） |

### zzz_food_stored_value_txn 储值流水

| 列 | 类型 | 说明 |
|---|---|---|
| card_id | bigint | 储值卡 |
| txn_type | varchar | recharge/bonus/consume/refund/withdraw/adjust |
| amount | numeric | 金额（编辑储值卡余额时写 adjust 差额） |
| balance_after | numeric | 交易后余额（编辑后同步 `zzz_asset_item.balance`） |
| occurred_at | timestamptz | 发生时间 |
| note | text | 备注 |

### zzz_food_history 美食历史（已吃记录）

| 列 | 类型 | 说明 |
|---|---|---|
| id | bigint | 主键 |
| kind | varchar | groupbuy/delivery/homemade/dinein |
| title | varchar | 菜名/优惠标题 |
| merchant_id / branch_id | bigint | 关联店铺/分店（可空） |
| offer_id | bigint | 关联吃过的团购/外卖优惠（可空） |
| recipe_id | bigint | 关联自制菜菜谱（可空） |
| eaten_at | date | 吃过的日期 |
| amount | numeric(12,2) | 花费 |
| rating | numeric(3,2) | 评分 0–5 |
| review | text | 评价 |
| tags | jsonb | 标签数组 |
| created_by / updated_by | varchar | 操作人 |

## 2. 私人厨房 / 菜谱

### zzz_food_recipe_category 菜谱分类

| 列 | 类型 | 说明 |
|---|---|---|
| id / parent_id | bigint | 多级分类 |
| name | varchar | 分类名 |
| sort_order | int | 排序 |

### zzz_food_recipe 菜谱

| 列 | 类型 | 说明 |
|---|---|---|
| id | bigint | 主键 |
| name | varchar | 菜名 |
| category_id | bigint | 分类 |
| description | text | 描述 |
| base_servings | int | 基准份数 |
| status | varchar | draft/published |
| is_template | boolean | 是否模板 |
| source_recipe_id | bigint | 复制/模板来源 |
| total_duration_seconds | int | 关键路径耗时 |
| total_cost | numeric | 总成本 |
| version_no | int | 当前版本 |

### zzz_food_recipe_node 画布节点

| 列 | 类型 | 说明 |
|---|---|---|
| recipe_id | bigint | 菜谱 |
| node_key | varchar | 画布内唯一 key |
| node_type | varchar | start/end/step/item/subrecipe |
| ref_id | bigint | 厨具步骤/食材/子菜谱引用 |
| name | varchar | 显示名 |
| x / y | numeric | 坐标 |
| config | jsonb | 耗时、厨具/功能、用量等 |

### zzz_food_recipe_edge 画布边

| 列 | 类型 | 说明 |
|---|---|---|
| recipe_id | bigint | 菜谱 |
| from_node_id / to_node_id | bigint | 起止节点 |
| edge_type | varchar | flow/input/subflow |
| label | varchar | 标签 |
| sort_order | int | 排序 |

### zzz_food_recipe_item 菜谱用量

| 列 | 类型 | 说明 |
|---|---|---|
| recipe_id | bigint | 菜谱 |
| node_id | bigint | 关联食材节点 |
| item_id | bigint | 食材/调料 |
| quantity / unit | numeric/varchar | 用量/单位 |
| price | numeric | 单价 |
| note | text | 备注 |

### zzz_food_recipe_version 版本快照

| 列 | 类型 | 说明 |
|---|---|---|
| recipe_id | bigint | 菜谱 |
| version_no | int | 版本号 |
| snapshot | jsonb | 图/用量快照 |
| note | text | 发布说明 |

### zzz_food_utensil_category / zzz_food_utensil / zzz_food_utensil_function

| 表 | 关键列 | 说明 |
|---|---|---|
| utensil_category | id, parent_id, name | 多级厨具分类 |
| utensil | category_id, name, capacity, unit | 厨具，capacity 空=不限 |
| utensil_function | utensil_id, name, duration_mode, duration_min_seconds, duration_max_seconds | 功能与精确/范围时间 |

### zzz_food_item_category / zzz_food_item / zzz_food_item_price

| 表 | 关键列 | 说明 |
|---|---|---|
| item_category | id, parent_id, kind, name | 食材/调料多级分类 |
| item | category_id, kind, name, unit, default_price, shopchecker_product_id | 主数据 |
| item_price | item_id, price, source, observed_at | 价格快照（manual/shopchecker） |
