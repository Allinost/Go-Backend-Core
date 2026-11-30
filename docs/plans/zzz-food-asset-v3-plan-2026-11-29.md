# zzz 业务组件 V3 规划：美食管理 + 资产管理 / 投资分析

> 版本：v1.1（已按 2026-11-29 确认项修订）
> 日期：2026-11-29
> 分支建议：`v3/food-asset-plan` → `feature-V3`
> 关联文档：
> - [V3 PostgreSQL 重构规划](./V3-postgres-refactor-2026-11-18.md)
> - [V3 SOP](../projects/go-backend-core/v3/SOP.md)
> - [V3 路线图](../projects/go-backend-core/v3/README.md)
> - [投资分析模块文档](../modules/ia/index.md)
> - [Goodser V3 迁移规划](./goodser-v3-migration-2026-11-26.md)
>
> 目标：在 V3 基座上新增「美食管理」业务模块，拆分并补齐「资产管理」，同时把现有「投资分析」迁移到 V3 并与资产管理建立关联；全部需求、里程碑、任务、依赖、风险同步登记进 developmentManager。

---

## 0. 一页纸结论

### 0.1 范围与路线

采用 **「新模块独立建库表 + V3 PM 全程台账 + 分阶段交付」**：

1. **美食管理（`zzz/food`）**：团购外卖 + 私人厨房，两条业务线共用一个模块，但数据表、权限、前端路由分域。
2. **资产管理（`zzz/asset`）**：从现有投资分析中拆分出资产总账 + 储值/续费 + 收支账单 + 可配置统计图表；投资类资产只做「总览与估值引用」，交易/持仓真值仍在投资分析。
3. **投资分析（`zzz/ia`）**：保留现有模块与 `/api/v1/zzz-ia` 契约，立即迁移到 V3 PG（当前未在使用，无停机压力），新增与资产管理的账户/标的关联；不把 ia 改造成资产总账。
4. **拆分边界**：资产管理回答「我有多少、在哪里、流动性如何、这个月收支多少」；投资分析回答「这笔投资赚没赚、仓位/收益/风险/建议如何」。
5. **美食 → 资产联动**：储值卡余额、续费条目可作为资产管理的数据来源；先通过适配器/事件同步，避免双写。
6. **地图/导航基础服务**：自用、非商用，目标 provider 是**自部署 OSM 栈**（Nominatim/OSRM/Overpass/Tiles），仍保留 `provider=none` 降级：只保留行政区划/地址 + 区域筛选 + 点击跳转手机/电脑导航软件；自部署不可用时自动降级，不依赖高德。
7. **食材 → Shopchecker 联动**：先做字段与适配器预留，等 Shopchecker V3 迁移完成后再启用实时价格。
8. **提前退休曲线**：放在资产管理最后阶段，前置条件是资产统计、年度/月度账单、OpenClaw MCP/API 接入完成。
9. **OpenClaw 接入方向**：Go-Backend-Core 作为 MCP Server 暴露工具/资源，同时提供带权限与审计的 REST API，让 OpenClaw 能查询资产/账单、写入分类账单、触发统计。

### 0.2 已确认原则

| # | 原则 |
|---|---|
| 1 | V3 只使用 PostgreSQL；新增表全部走 `migrations/postgres`，生产 `auto_migrate=false`。 |
| 2 | 路由保持 `/api/v1/zzz-food`、`/api/v1/zzz-asset`、`/api/v1/zzz-ia`；新增字段/端点保持向后兼容。 |
| 3 | 表前缀统一 `zzz_food_*`、`zzz_asset_*`，ia 继续 `zzz_ia_*`。 |
| 4 | 金额统一使用 `numeric(20,4)` + 币种；默认币种 CNY，支持 USD；时间统一 `timestamptz`；多值筛选条件优先结构化列/子表，不用逗号字符串。 |
| 5 | 所有写操作带 RBAC + 审计；用户自定义分类支持多级（建议最多 3 级），删除前必须检查子分类与条目。 |
| 6 | 资产「是否计入资产」是独立开关；信用卡等负债以 liability 参与净资产，不混入资产合计。 |
| 7 | 菜谱构建器必须做 DAG 校验、环检测、孤立节点检测、AND 汇合等待和关键路径耗时计算；前端只做交互，后端做最终校验。 |
| 8 | V2 资产管理功能内嵌在投资分析（ia）中，没有独立模块；拆分时先盘点 ia 的账户/资产/持仓/账单相关页面与表，再决定哪些进入 `zzz/asset`、哪些留在 ia。 |
| 9 | 投资分析当前未在使用，可随时迁移，不需要等待其它业务模块或停机窗口；优先完成 PG 迁移与回归。 |
| 10 | 地图/导航作为基础服务，不写死在美食模块；目标 `provider=osm`（自部署 Nominatim/OSRM/Overpass/Tiles），未部署或失败时降级 `none`：行政区划 + 直线距离 + 外部导航链接；不使用高德作为目标 provider。 |
| 11 | 菜谱画布使用 AntV X6；资产统计图表使用 AntV G2/ECharts，X6 只用于流程/关系/拓扑类自定义图，不拿它画常规统计图。 |
| 12 | 不在 V2 上新增功能；所有新需求进 V3 里程碑。 |
| 13 | 先规划、后开发；本文件与 DM 台账是后续任务拆分的单一事实源。 |

### 0.3 建议里程碑

| 项目 | 里程碑 | 目标 | 建议周期 |
|---|---|---|---|
| 美食管理 `food` | `FOOD-V1` | 团购外卖 + 私人厨房 MVP | 2026-12-21 → 2027-04-30 |
| 资产管理 `asset` | `ASSET-V1` | 从 ia 拆出资产总账 + 储值续费 + 账单统计 | 2026-12-21 → 2027-04-30 |
| 投资分析 `ia` | `IA-V3` | PG 迁移 + V2 功能对齐 + 资产关联 | 2026-12-01 → 2027-02-28 |
| 后端基座 `go-backend-core` | `GEO-V1` | 地图/导航基础服务（目标自部署 OSM，降级 none） | 2026-12-01 → 2027-01-15 |

> 实际排期以 developmentManager 中的任务日期和依赖为准；本表只表达建议窗口。投资分析可立即启动，资产关联任务等资产管理模型就绪后再接入。

---

## 1. 现状盘点与拆分结论

### 1.1 现有资产

| 资产 | 现状 | 位置 |
|---|---|---|
| V3 投资分析 | 已有完整 ia 模块：账户/标的/流水/交易/持仓/行情/分析/建议/告警/筛选 | `zzz/ia` |
| V3 投资分析前端 | 已有 17 个视图 + 公共组件 | `Go-Frontend-Core/src/views/modules/zzz/ia` |
| V3 项目管理 | developmentManager 已有项目/需求/里程碑/任务/依赖/风险/迭代/发布/资产 | `zzz/developmentManager` |
| V2 投资分析 | V2 分支同一套 ia 代码，MySQL 13 表 | `origin/feature-V2:zzz/ia` |
| V2 资产管理 | **没有独立模块，原资产管理功能内嵌在投资分析（ia）中**；账户/资产/持仓/前端 ia 视图承载相关数据 | `zzz/ia`、`Go-Frontend-Core/src/views/modules/zzz/ia` |
| 美食管理 | 未发现现成模块 | 新建 |
| 地图/导航 | 未发现统一基础服务 | 新建 `internal/services/geo`（规划） |

### 1.2 关键结论

1. **投资分析不重写**：ia 的记账、交易重放、WA/FIFO、行情、分析、建议、告警是成熟能力，迁移时保持行为等价；当前未使用，可立即迁移。
2. **资产管理从 ia 拆分**：资产管理不是 ia 的改名，而是把银行卡、信用卡、储值、续费、收支账单和净资产从 ia 中拆出；交易/持仓/收益仍留在 ia。
3. **两者通过关联键协作**：资产账户可关联 `zzz_ia_accounts`，资产条目可关联 `zzz_ia_assets`/持仓；估值读取 ia 的最新价，交易与收益仍由 ia 计算。
4. **拆分前先盘点 ia**：V2 的资产功能在 ia 里，需要先列出 ia 前端视图/表/接口中哪些属于资产管理，再迁移到 `zzz/asset`；不能在两边重复实现。
5. **美食管理的两条线可并行**：团购外卖偏 CRUD + 规则筛选/日历 + 地图距离；私人厨房偏图编辑器 + 图算法，技术风险集中在后者。
6. **地图是基础能力**：美食只依赖 `geo` 服务，后续房租/车位/店铺等也能复用。

---

## 2. 美食管理（`zzz/food`）

### 2.1 业务目标

把「今天吃什么、哪家店值得去、这个优惠今天能不能用、自己做饭要多久/花多少钱」变成可查询、可推荐、可复用的个人数据。

### 2.2 团购外卖

#### 2.2.1 功能需求

| 编号 | 需求 | 说明 |
|---|---|---|
| FOOD-GB-01 | 店铺/分店 | 一家店可有多家分店；店名、分店名、地点、经纬度、营业时间、电话、备注；地点支持地图选点/地理编码 |
| FOOD-GB-02 | 团购/外卖条目 | 标题、原价、团购价、购买渠道/平台、购买链接、适用分店（可全部门店）、库存/限购、备注 |
| FOOD-GB-03 | 可用规则 | 特定周几、工作日/周末、节假日策略、早市/午市/晚市/夜宵、具体时段、有效期 |
| FOOD-GB-04 | 筛选 | 按店名/分店/地点/距离/渠道/价格区间/评分/储值/周几/餐段/是否今日可用/优缺点标签筛选；支持关键词搜索和按距离排序 |
| FOOD-GB-05 | 今日推荐 | 根据当前星期、时段、距离（可选）、评分、价格、储值、近期访问做排序；解释推荐理由 |
| FOOD-GB-06 | 低价日历 | 按日期展开未来 30/60 天，标出每天可用且价格最低的团购/外卖；支持价格区间和渠道过滤 |
| FOOD-GB-07 | 储值 | 储值卡名称、余额、本金/赠送、有效期、适用分店、充值/消费/退款流水 |
| FOOD-GB-08 | 评分 | 统一 5 分制（`numeric(3,2)`，0–5），可记录访问日期与备注；前端不提供 10 分制切换 |
| FOOD-GB-09 | 优缺点 | 优点/缺点分条记录，支持标签化、排序、筛选；优缺点可复用为店铺标签 |
| FOOD-GB-10 | 搜索 | 店铺、分店、地址、团购标题、优缺点、备注全文搜索；PG `ILIKE` + 可选 `pg_trgm` 索引 |

#### 2.2.2 数据模型（草案）

```text
zzz_food_merchant                 店铺（品牌/总店）
zzz_food_branch                   分店（地点、营业时间）
zzz_food_offer                    团购/外卖/到店优惠条目
zzz_food_offer_rule               可用规则（周几/餐段/工作日/周末/节假日/时段/有效期）
zzz_food_stored_value             储值卡/会员卡
zzz_food_stored_value_txn         储值流水（充值/消费/退款/调整）
zzz_food_merchant_tag             优缺点/标签（pro/con + tag）
zzz_food_visit                    访问/评分记录（可选，首期可并入 merchant）
```

关键字段：

| 表 | 关键字段 |
|---|---|
| `zzz_food_merchant` | `name, category, rating, note, address_default, status` |
| `zzz_food_branch` | `merchant_id, name, address, geo_lat, geo_lng, business_hours jsonb, phone` |
| `zzz_food_offer` | `merchant_id, branch_id nullable, title, price, original_price, channel, platform, purchase_url, valid_from, valid_to, status` |
| `zzz_food_offer_rule` | `offer_id, weekday smallint[]`（1–7，空=每天）`, day_part text[]`（breakfast/lunch/dinner/late_night）`, day_scope`（any/workday/weekend/holiday）`, start_time, end_time` |
| `zzz_food_stored_value` | `merchant_id, branch_id nullable, card_name, balance, principal, bonus, currency, expire_at, status` |
| `zzz_food_stored_value_txn` | `card_id, txn_type, amount, balance_after, occurred_at, note` |
| `zzz_food_merchant_tag` | `merchant_id, tag_type pro/con, tag, sort` |

规则语义：

- 一条 offer 可挂多条 rule；命中任意一条 rule 即可用（OR）。
- 单条 rule 内：周几 + 餐段 + 工作日/周末 + 时段 + 有效期同时满足（AND）。
- `weekday` 为空表示每天；`day_part` 为空表示全天；`day_scope=any` 表示不区分工作日/周末。
- 低价日历按「未来 N 天 × 可用 offer」计算，价格相同按评分/距离/储值排序。

#### 2.2.3 API 草案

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

GET    /api/v1/zzz-food/offers?keyword=&weekday=&day_part=&day_scope=&platform=&min_price=&max_price=&available_on=
POST   /api/v1/zzz-food/offers
PUT    /api/v1/zzz-food/offers/:id
DELETE /api/v1/zzz-food/offers/:id

GET    /api/v1/zzz-food/recommendations/today?at=
GET    /api/v1/zzz-food/calendar/low-price?from=&to=&channel=

GET    /api/v1/zzz-food/stored-values
POST   /api/v1/zzz-food/stored-values
POST   /api/v1/zzz-food/stored-values/:id/transactions
GET    /api/v1/zzz-food/stored-values/:id/transactions
```

### 2.3 私人厨房

#### 2.3.1 菜单

| 编号 | 需求 | 说明 |
|---|---|---|
| FOOD-MENU-01 | 菜谱列表 | 列出构建器保存的菜谱；卡片/列表视图 |
| FOOD-MENU-02 | 搜索 | 按菜名、食材、调料、厨具、标签搜索 |
| FOOD-MENU-03 | 分类筛选 | 用户自定义分类；支持多选、未分类 |
| FOOD-MENU-04 | 排序 | 最近编辑、总耗时、成本、评分、做过次数 |
| FOOD-MENU-05 | 快捷操作 | 复制、另存为模板、开始做菜、编辑、删除（软删除） |

#### 2.3.2 菜谱构建器（低代码流程画布）

| 编号 | 需求 | 说明 |
|---|---|---|
| FOOD-RB-01 | 画布 | 节点拖拽、连线、缩放、平移、框选、撤销/重做、自动布局 |
| FOOD-RB-02 | 节点类型 | 起点、终点、厨具步骤、食材、调料、子流程 |
| FOOD-RB-03 | 厨具步骤 | 从厨具库选择「厨具 + 功能」；一个步骤=一次功能执行；显示厨具、功能、时间、容量 |
| FOOD-RB-04 | 流程线 | 步骤之间用 flow 边连接；边上显示序号/时间；支持并行分支 |
| FOOD-RB-05 | 依赖/汇合 | 有依赖的步骤必须先完成前序；一个步骤有 ≥2 条入边时 AND 汇合，等待所有入边完成 |
| FOOD-RB-06 | 耗时 | 步骤时间支持精确值或范围；整体耗时按关键路径计算，范围取最大值 |
| FOOD-RB-07 | 子流程 | 其他菜谱可作为子流程节点嵌入；必须有入边和出边，不能悬空 |
| FOOD-RB-08 | 复制/模板 | 复制整份菜谱（含图/用量/价格）生成草稿；保存为模板；从模板创建 |
| FOOD-RB-09 | 校验 | DAG 无环、起点/终点可达、无孤立步骤、子流程已接入、食材/调料用量完整 |
| FOOD-RB-10 | 发布 | 草稿 → 已发布；已发布菜谱可被菜单/子流程引用；修改已发布菜谱生成新版本 |

#### 2.3.3 厨具

| 编号 | 需求 | 说明 |
|---|---|---|
| FOOD-UT-01 | 厨具分类 | 用户自定义分类，分类下添加厨具 |
| FOOD-UT-02 | 厨具 | 名称、分类、容量（默认不限）、单位、备注 |
| FOOD-UT-03 | 厨具功能 | 每个厨具可添加多个功能（焖饭、炒菜、蒸、煮、烤等） |
| FOOD-UT-04 | 功能时间 | 精确值或范围（min/max）；整体耗时按精确值或范围最大值统计 |
| FOOD-UT-05 | 容量 | 最大容量用于用量校验；未填=不限制；支持 g/ml/个/份等单位 |

#### 2.3.4 食材与调料

| 编号 | 需求 | 说明 |
|---|---|---|
| FOOD-IG-01 | 分类 | 食材、调料各自支持自定义分类 |
| FOOD-IG-02 | 主数据 | 名称、分类、默认单位、默认价格、备注 |
| FOOD-IG-03 | 菜谱用量 | 每个菜谱可设置食材/调料用量、单位、价格 |
| FOOD-IG-04 | 份量 | 菜谱有基准份数；允许切换 1 人份/2 人份/N 人份，用量按比例换算 |
| FOOD-IG-05 | 录入确认 | 输入用量时必须确认当前是几人份，避免把「2 人份用量」误存成「1 人份」 |
| FOOD-IG-06 | 成本 | 按用量 × 单价计算单份/整份成本；价格可手工覆盖 |
| FOOD-IG-07 | Shopchecker | 食材可关联 Shopchecker 商品；先预留字段/适配器，V3 Shopchecker 完成后再启用实时价格 |

#### 2.3.5 菜谱图模型

推荐把「厨具步骤」建成时间节点，把食材/调料建成输入资源：

```text
[start] ──flow──▶ [step: 电饭煲/焖饭 30min] ──flow──▶ [step: 炒锅/炒菜 8min] ──flow──▶ [end]
                        ▲                                  ▲
                        │ input                            │ input
                 [食材: 米 2杯]                     [食材: 青菜 300g]
                 [调料: 盐 2g]                      [调料: 油 10ml]
```

- **节点**：`start / end / step / item / subrecipe`。
- **边**：`flow`（步骤先后/并行）、`input`（食材/调料 → 步骤）、`subflow`（子菜谱 → 主流程步骤）。
- **AND 汇合**：一个 step 的所有 `flow` 入边都完成后才开始；`input` 边不参与时间等待，只做资源校验。
- **并行**：同一 step 的多条出边默认并行；如果共用同一厨具且容量冲突，后端给出警告（首期不自动串行调度）。
- **关键路径**：`start=0`；`finish(step)=max(finish(所有 flow 前驱))+duration(step)`；总耗时=`max(finish(所有可达 end 的 step))`。范围时间取 `duration_max`。
- **子流程**：子菜谱本身是一张图，嵌入时作为一个 step 节点参与关键路径；子流程耗时取子图关键路径；必须接入主图（有入边和出边）。

#### 2.3.6 数据模型（草案）

```text
zzz_food_recipe                    菜谱主表（名称/分类/基准份数/状态/版本/模板/来源）
zzz_food_recipe_category           菜谱分类
zzz_food_recipe_node               节点（start/end/step/item/subrecipe + 坐标 + 配置）
zzz_food_recipe_edge               边（flow/input/subflow + 顺序 + 条件）
zzz_food_recipe_item               菜谱食材/调料用量（item_id/quantity/unit/price/servings）
zzz_food_recipe_version            已发布菜谱版本快照（可选，首期可用 JSONB 快照）

zzz_food_utensil_category          厨具分类
zzz_food_utensil                   厨具（容量/单位）
zzz_food_utensil_function          厨具功能（精确/范围时间）

zzz_food_item_category             食材/调料分类（kind=ingredient/seasoning）
zzz_food_item                      食材/调料主数据（kind/unit/default_price/shopchecker_product_id）
zzz_food_item_price                价格快照（source=manual/shopchecker，后续接入）
```

关键约束：

- `zzz_food_recipe_node.recipe_id + node_key` 唯一；坐标用 `numeric` 或 `double precision`。
- `zzz_food_recipe_edge` 唯一键 `(recipe_id, from_node_id, to_node_id, edge_type)`，防止重复连线。
- `zzz_food_recipe_edge` 增加 `CHECK (from_node_id <> to_node_id)`。
- `zzz_food_recipe_node.config jsonb` 存放 step 的 `utensil_id/function_id/duration_mode/duration_min_sec/duration_max_sec/capacity`，避免频繁加列；核心查询字段仍单独列。
- 食材/调料统一 `zzz_food_item` + `kind`，前端分为两个 Tab；分类表也用 `kind` 区分。
- 模板：`zzz_food_recipe.is_template=true` + `source_recipe_id`；复制生成新菜谱，不共享节点。

#### 2.3.7 API 草案

```text
GET    /api/v1/zzz-food/recipes?keyword=&category_id=&is_template=
POST   /api/v1/zzz-food/recipes
GET    /api/v1/zzz-food/recipes/:id
PUT    /api/v1/zzz-food/recipes/:id
DELETE /api/v1/zzz-food/recipes/:id
POST   /api/v1/zzz-food/recipes/:id/copy
POST   /api/v1/zzz-food/recipes/:id/template
POST   /api/v1/zzz-food/recipes/:id/validate
POST   /api/v1/zzz-food/recipes/:id/publish
GET    /api/v1/zzz-food/recipes/:id/duration

PUT    /api/v1/zzz-food/recipes/:id/graph        # 全量保存节点+边（事务）
GET    /api/v1/zzz-food/recipes/:id/graph

GET    /api/v1/zzz-food/utensils/categories
POST   /api/v1/zzz-food/utensils/categories
GET    /api/v1/zzz-food/utensils?category_id=
POST   /api/v1/zzz-food/utensils
POST   /api/v1/zzz-food/utensils/:id/functions
PUT    /api/v1/zzz-food/utensil-functions/:id

GET    /api/v1/zzz-food/items?kind=ingredient|seasoning&category_id=
POST   /api/v1/zzz-food/items
POST   /api/v1/zzz-food/items/categories
GET    /api/v1/zzz-food/recipes/:id/items
PUT    /api/v1/zzz-food/recipes/:id/items
```

### 2.4 前端规划

| 页面 | 路由建议 | 说明 |
|---|---|---|
| 美食总览 | `/modules/zzz/food` | 今日推荐、低价日历、储值提醒 |
| 团购外卖 | `/modules/zzz/food/offers` | 店铺/分店/优惠列表、筛选、搜索 |
| 店铺详情 | `/modules/zzz/food/merchants/:id` | 分店、优惠、评分、优缺点、储值 |
| 低价日历 | `/modules/zzz/food/calendar` | 月历 + 每日最低价 |
| 菜单 | `/modules/zzz/food/recipes` | 菜谱卡片、分类、搜索 |
| 菜谱构建器 | `/modules/zzz/food/recipes/:id/builder` | 画布、节点面板、属性面板、耗时面板 |
| 厨具/食材/调料 | `/modules/zzz/food/catalog` | 三个 Tab 的主数据管理 |

画布实现建议：

- **已确认使用 AntV X6**（`@antv/x6` + `@antv/x6-vue-shape`），不选 Vue Flow/自研 SVG。
- X6 负责流程/关系/拓扑图；资产统计图表用 AntV G2 或 ECharts，不用 X6 画饼图/柱状图/趋势图。
- 前端维护图编辑状态，保存时调用 `PUT /graph`；后端负责 DAG/关键路径/引用校验。
- 节点属性面板与画布解耦，便于后续复用到其他低代码流程。

### 2.5 地图/导航基础服务（`internal/services/geo`）

> 定位：**自用、非商用、默认零地图 API 调用**。核心能力不是“在线地图”，而是“行政区划筛选 + 地址导航跳转”。

| 编号 | 需求 | 说明 |
|---|---|---|
| GEO-01 | Provider 抽象与配置 | 统一接口：地理编码、逆地理编码、距离矩阵、路线规划、导航链接；目标 `osm`（自部署），降级 `none`；`amap` 仅保留兼容，不作为目标；URL/密钥走配置中心/Secret |
| GEO-02 | 地理编码/逆地理/POI | 地址→坐标、坐标→地址、POI 搜索；仅 provider 可用时调用；无 Key/失败返回明确错误 |
| GEO-03 | 距离/路线/导航跳转 | 距离矩阵、路线；生成高德/百度/Apple/Google 链接；无 provider 时 haversine + 外部导航 |
| GEO-04 | 缓存/配额/熔断/降级/审计 | 结果缓存、QPS/日配额、限流/重试/熔断、降级计数、失败率与审计 |
| GEO-05 | 前端行政区划/导航/距离排序 | NKUI 级联选择、地址输入、可选地图选点、导航按钮、距离筛选/排序 |
| GEO-06 | 行政区划字典与区域筛选 | 内置省/市/区离线字典；`/geo/regions` 级联；业务表也可 DISTINCT 生成选项 |
| GEO-07 | 自部署 OSM provider | 已接 Nominatim（地理编码）、OSRM（路线/距离）、Overpass（POI，失败回退 Nominatim）、Tile（`tile_url`）；容器需完成数据导入 |

API 草案：

```text
GET  /api/v1/geo/geocode?address=&city=          # 可选；provider=none 时返回 502/降级提示
GET  /api/v1/geo/reverse?lat=&lng=               # 可选
GET  /api/v1/geo/poi/search?keyword=&city=       # 可选
POST /api/v1/geo/distance                        # 有坐标时可用；无 provider 返回直线
POST /api/v1/geo/route                           # 有坐标时可用；无 provider 返回直线
GET  /api/v1/geo/navigation-url?address=&city=&name=&platform=   # 无坐标，直接跳转
GET  /api/v1/geo/navigation-url?to_lat=&to_lng=&from_lat=&from_lng=&platform=
GET  /api/v1/geo/provider                        # 当前 provider / 降级状态
```

实现约束：

- **目标 `provider=osm`**：自部署 Nominatim/OSRM/Overpass/Tiles；未部署时 `provider=none`，不产生任何外部调用/费用。
- **自部署代替高德**：地理编码走 Nominatim，路线/距离走 OSRM，POI 走 Overpass，底图走 Tile；高德适配仅保留兼容，不作为默认/目标。
- **失败降级**：自部署服务不可用、超时、熔断打开时，距离/路线降级 haversine；地理编码/POI 返回明确错误，前端引导用户用行政区划+地址。
- 导航链接同时返回 `amap/baidu/apple/google`，这是“打开外部导航软件”的链接，不代表后端调用高德 API；前端按平台或用户偏好选择，不内嵌地图 SDK。
- 美食地点字段必须保存 `province/city/district/address`，即使没有经纬度也能按区域筛选和导航。
- 地图服务是基座能力，不放进 `zzz/food`；美食只调用 `/api/v1/geo/*`。

#### 2.5.1 自部署 OSM（目标 provider）

目标是用自部署 OSM 栈代替高德；用户后续会部署以下服务，部署完成后再实现 `provider=osm`，在此之前保持 `provider=none` + 降级：

| 服务 | 用途 | 规划配置 |
|---|---|---|
| Nominatim | 地理编码 / 逆地理编码 | `osm_nominatim_url`、`osm_user_agent` |
| OSRM | 路线 / 距离矩阵 | `osm_osrm_url` |
| Overpass | POI 搜索 | `osm_overpass_url` |
| Tile server | 前端地图底图（栅格/矢量） | `osm_tile_url`（前端使用） |

约束：

- 自部署服务默认只在内网/本机访问，不暴露公网；API 由后端代理，前端不直连。
- Nominatim/Overpass 有使用频率与 User-Agent 要求；后端做缓存、限流、批量合并。
- 数据更新（OSM extract/导入）与磁盘/内存容量另立运维任务，不阻塞美食功能。
- `provider=osm` 时，地理编码/POI/路线优先走自部署；不可用再降级到 `none` 行为。
- 配置项先落在 `GeoConfig` 与 `config.yaml`，占位不调用；接好后再补 `OSMProvider`。

任务：`GEO-07`（已接入；Overpass/Tile 数据导入完成前自动降级）。

---

## 3. 资产管理 + 投资分析

### 3.1 拆分后的职责

| 能力 | 资产管理 `zzz/asset` | 投资分析 `zzz/ia` |
|---|---|---|
| 账户 | 银行卡、信用卡、现金、储值、续费账户 | 券商/基金/银行投资账户 |
| 资产 | 存款、理财、基金、股票、房产/车辆等 | 存款/理财/基金/股票/ETF 标的与持仓 |
| 交易 | 只记录影响资产总额的收支/估值 | 买卖/分红/利息/送转/配股全量交易 |
| 收益 | 资产变动、月度/年度收支 | 已实现/未实现收益、XIRR、回撤、波动 |
| 建议 | 流动性/配置/续费提醒 | 买卖建议、目标价、止损、筛选 |
| 数据真值 | 资产总账、负债、净资产 | 投资交易与持仓真值 |

> 关键规则：同一笔基金/股票不在两个模块重复记账。资产管理只保存「账户/条目 + 关联 ia 账户/标的 + 估值引用」；交易流水由 ia 产生，资产模块读取汇总。

### 3.2 资产管理

#### 3.2.1 账户与条目

| 编号 | 需求 | 说明 |
|---|---|---|
| ASSET-AC-01 | 银行卡 | 银行、卡号后四位、余额、币种、是否计入资产、流动性分类 |
| ASSET-AC-02 | 信用卡 | 额度、已用额度、账单日、还款日、负债余额、是否计入净资产 |
| ASSET-AC-03 | 理财/基金/股票 | 可作为资产账户/条目；关联 ia 账户/标的；估值可手工或读 ia 最新价 |
| ASSET-AC-04 | 储值 | 分类可自定义（美食、运营商、加油站、水电费等），**分类支持多级**，分类下添加条目；余额、到期、自动续费 |
| ASSET-AC-05 | 续费 | 分类可自定义（房租、车位费、OpenCode/Command Code、保险等），**分类支持多级**，分类下添加条目；周期、下次续费日、金额 |
| ASSET-AC-06 | 计入资产 | 每个账户/条目独立开关；关闭后不计入总资产/净资产，但保留历史 |
| ASSET-AC-07 | 流动性分类 | `liquid` 流动性资产、`short_term` 短期活钱、`long_term` 长线投资、`fixed` 固定资产、`liability` 负债 |
| ASSET-AC-08 | 自定义分类 | 储值/续费/收支分类均支持多级（默认最多 3 级，可配置）；支持新增/改名/排序/移动；删除前必须迁移子分类与条目 |
| ASSET-AC-09 | 搜索/筛选 | 按名称、机构、类型、分类（含子分类）、流动性、币种、是否计入资产筛选 |
| ASSET-AC-10 | 币种 | 默认人民币 CNY，支持美元 USD；账户/条目可单独设币种 |

#### 3.2.2 资产统计与图表

| 编号 | 需求 | 说明 |
|---|---|---|
| ASSET-ST-01 | 总资产/总负债/净资产 | 默认折算为 CNY；支持 USD 原币展示；汇率来自 ia `zzz_ia_fx_rates` 或手工，记录汇率日期 |
| ASSET-ST-02 | 流动性统计 | 流动性资产、短期活钱、长线投资、固定资产、负债五类汇总 |
| ASSET-ST-03 | 分类统计 | 按账户类型、机构、自定义分类（递归汇总子分类）、币种统计 |
| ASSET-ST-04 | 图表可选 | 用户可选饼图/柱状图/趋势图/桑基图等；保存图表偏好；使用 AntV G2/ECharts |
| ASSET-ST-05 | 资产趋势 | 按日/月快照展示总资产、净资产、分类占比变化 |
| ASSET-ST-06 | 对账 | 与 ia 的投资账户/持仓汇总对账，差异提示 |
| ASSET-ST-07 | 自定义图表 | 允许用户选择维度/指标/图表类型并保存；X6 仅用于关系/拓扑型自定义图 |

#### 3.2.3 年度/月度账单

| 编号 | 需求 | 说明 |
|---|---|---|
| ASSET-BL-01 | 收支分类 | 收入/支出分类支持多级（默认最多 3 级）、排序、颜色、是否计入统计 |
| ASSET-BL-02 | 账单流水 | 收入/支出/转账/估值调整；来源 manual/food/ia/openclaw/import |
| ASSET-BL-03 | 月度账单 | 每月收入、支出、结余、分类占比、环比 |
| ASSET-BL-04 | 年度账单 | 年度汇总、月度趋势、分类排行、储蓄率 |
| ASSET-BL-05 | 分类统计 | 按分类/子分类（递归）/账户/来源统计；支持钻取到流水 |
| ASSET-BL-06 | 导出 | CSV/Excel；图表导出图片（后续） |
| ASSET-BL-07 | OpenClaw MCP/API 接入 | Go-Backend-Core 作为 MCP Server 暴露工具/资源，同时提供 REST API；OpenClaw 可查询资产/账单、写入分类账单、触发统计；需 scopes + 审计 + 幂等 |
| ASSET-BL-08 | 储值/续费联动 | 储值消费、续费扣款自动生成账单流水（可配置） |

#### 3.2.4 提前退休曲线（后置）

| 编号 | 需求 | 说明 |
|---|---|---|
| ASSET-RE-01 | 参数 | 当前年龄、目标退休年龄、当前净资产、月支出、月储蓄、预期收益率、通胀率、养老金 |
| ASSET-RE-02 | 曲线 | 资产随年龄增长曲线、目标线、缺口、退休可支撑年限 |
| ASSET-RE-03 | 情景 | 保守/基准/乐观三档；可保存方案 |
| ASSET-RE-04 | 前置 | 资产统计 + 年度/月度账单 + OpenClaw MCP/API 接入完成后再开发 |

#### 3.2.5 数据模型（草案）

```text
zzz_asset_category                自定义分类（parent_id 多级；kind=stored_value/renewal/income/expense）
zzz_asset_account                 账户（银行卡/信用卡/现金/投资账户/储值账户；currency 默认 CNY）
zzz_asset_item                    条目（储值/续费/固定资产等）
zzz_asset_valuation               估值历史（账户/条目/日期/价值/来源）
zzz_asset_ledger                  收支/转账/调整流水
zzz_asset_bill_period             月/年账单快照（可选，先从 ledger 聚合）
zzz_asset_chart_pref              用户图表偏好
zzz_asset_retirement_plan         提前退休方案（后置）
zzz_asset_source_link             外部来源关联（food/ia/openclaw/import）
```

关键字段：

| 表 | 关键字段 |
|---|---|
| `zzz_asset_category` | `parent_id nullable, kind, name, sort, color, include_in_stats, path（物化路径，递归查询用）` |
| `zzz_asset_account` | `name, account_type, institution, currency（CNY/USD）, last4, balance, available_balance, credit_limit, bill_day, repay_day, include_in_assets, liquidity_class, ia_account_id nullable, status` |
| `zzz_asset_item` | `category_id, name, item_type stored_value/renewal/fixed, account_id nullable, vendor, amount, balance, cycle, next_renew_at, expire_at, auto_renew, include_in_assets, liquidity_class, source_type, source_ref` |
| `zzz_asset_valuation` | `account_id nullable, item_id nullable, value, currency, valuation_date, source manual/ia/openclaw` |
| `zzz_asset_ledger` | `account_id nullable, item_id nullable, entry_type income/expense/transfer/revalue/fee/interest, category_id, amount, currency, occurred_at, source, external_id` |
| `zzz_asset_chart_pref` | `user_id, chart_key, config jsonb` |
| `zzz_asset_retirement_plan` | `name, current_age, retire_age, net_worth, monthly_expense, monthly_saving, expected_return, inflation, pension, scenario` |

#### 3.2.6 API 草案

```text
GET    /api/v1/zzz-asset/overview
GET    /api/v1/zzz-asset/accounts?type=&liquidity=&include_in_assets=
POST   /api/v1/zzz-asset/accounts
PUT    /api/v1/zzz-asset/accounts/:id
DELETE /api/v1/zzz-asset/accounts/:id

GET    /api/v1/zzz-asset/categories?kind=&tree=1
POST   /api/v1/zzz-asset/categories
PUT    /api/v1/zzz-asset/categories/:id
POST   /api/v1/zzz-asset/categories/:id/move
DELETE /api/v1/zzz-asset/categories/:id

GET    /api/v1/zzz-asset/items?category_id=&item_type=&include_in_assets=
POST   /api/v1/zzz-asset/items
PUT    /api/v1/zzz-asset/items/:id
DELETE /api/v1/zzz-asset/items/:id

GET    /api/v1/zzz-asset/valuations?account_id=&item_id=&from=&to=
POST   /api/v1/zzz-asset/valuations

GET    /api/v1/zzz-asset/ledger?from=&to=&category_id=&source=
POST   /api/v1/zzz-asset/ledger
PUT    /api/v1/zzz-asset/ledger/:id
DELETE /api/v1/zzz-asset/ledger/:id

GET    /api/v1/zzz-asset/stats/liquidity
GET    /api/v1/zzz-asset/stats/categories
GET    /api/v1/zzz-asset/stats/trend
GET    /api/v1/zzz-asset/bills/monthly?month=YYYY-MM
GET    /api/v1/zzz-asset/bills/yearly?year=YYYY
GET    /api/v1/zzz-asset/charts/preferences
PUT    /api/v1/zzz-asset/charts/preferences

GET    /api/v1/zzz-asset/retirement/plans
POST   /api/v1/zzz-asset/retirement/plans
POST   /api/v1/zzz-asset/retirement/plans/:id/simulate
```

### 3.3 投资分析（ia）V3

#### 3.3.1 迁移目标

| 编号 | 需求 | 说明 |
|---|---|---|
| IA-MG-01 | PG 迁移 | 13 张 `zzz_ia_*` 表迁到 PostgreSQL，运行时不再依赖 MySQL（已实现，`014_ia.sql`） |
| IA-MG-02 | 模块接入 | `feature-V3` 注册 ia，保留 `/api/v1/zzz-ia`（已实现，独立于 LegacyModulesEnabled） |
| IA-MG-03 | 数据迁移 | V2 MySQL 快照 → `cmd/v3migrate` → PG，行数/主键/金额/时间/FK 校验 |
| IA-MG-04 | 功能对齐 | 账户/标的/流水/交易/持仓/定投/费用/分红/告警/筛选/建议/分析报表全部对齐 V2 |
| IA-MG-05 | 行情 | 东方财富/基金/汇率/K 线 provider 迁移，保留熔断与缓存 |
| IA-MG-06 | 定时任务 | 行情/计息/快照/到期/告警/汇率任务迁移，接 V3 scheduler |
| IA-MG-07 | 前端 | 17 个 ia 视图迁移到 V3，API 层保持契约 |
| IA-MG-08 | 资产关联 | 资产账户关联 `zzz_ia_accounts`，资产条目关联 ia 标的/持仓；资产总览读 ia 估值 |
| IA-MG-09 | 拆分边界 | 不在 ia 内实现银行卡/信用卡/储值/续费/账单；这些归资产管理 |
| IA-MG-10 | 回归 | V2 关键流程逐项回归，差异记录并确认 |

#### 3.3.2 与资产管理的关联

```text
zzz_asset_account.ia_account_id ─────▶ zzz_ia_accounts.id
zzz_asset_item.ia_asset_id      ─────▶ zzz_ia_assets.id
zzz_asset_valuation.source=ia   ─────▶ 读取 ia 最新价/持仓市值
zzz_asset_ledger.source=ia      ─────▶ 读取 ia 交易/分红/费用汇总（只读）
```

原则：

- ia 是投资交易/持仓的唯一真值；资产模块不复制交易表。
- 资产模块的「理财/基金/股票」条目在未关联 ia 时允许手工估值；关联后以 ia 估值为准，可手工覆盖但需标注来源。
- 信用卡账单还款若来自投资账户卖出，资产模块只记录转账/支出，不重复计算收益。

---

## 4. 分阶段计划与任务

> 任务编号与 developmentManager seed 一致；依赖均为 FS（前置完成后开始）。
> 工时单位：人日；`blocked` 表示等待外部前置。

### 4.1 地图/导航基础服务 `GEO-V1`（go-backend-core）

| 编号 | 任务 | 类型 | 优先级 | 工时 | 依赖 | 状态 |
|---|---|---|---|---:|---|---|
| GEO-01 | 地图 Provider 抽象与配置（目标 osm，降级 none） | feature | P1 | 2 | — | todo |
| GEO-02 | 地理编码/逆地理编码/POI 搜索（可选 provider） | feature | P1 | 2 | GEO-01 | todo |
| GEO-03 | 距离矩阵、路线与多平台导航链接 | feature | P1 | 2 | GEO-01 | todo |
| GEO-04 | 缓存、配额、限流、熔断、降级与审计 | feature | P1 | 2 | GEO-02, GEO-03 | done |
| GEO-05 | 前端行政区划级联/地址/导航按钮/距离排序 | feature | P1 | 3 | GEO-03, GEO-06 | done |
| GEO-06 | 行政区划字典与区域筛选（离线/可配置） | feature | P1 | 2 | GEO-01 | todo |
| GEO-07 | 自部署 OSM provider（Nominatim/OSRM/Overpass/Tiles） | feature | P2 | 4 | GEO-01 | done |

> 美食任务 FOOD-01-01、FOOD-01-04、FOOD-01-07 依赖 GEO 能力；跨项目依赖在 PM 中用项目关联/描述表达，不建跨项目 task_dependency。

### 4.2 美食管理 `FOOD-V1`

| 编号 | 任务 | 类型 | 优先级 | 工时 | 依赖 | 状态 |
|---|---|---|---|---:|---|---|
| FOOD-00-01 | V2 需求盘点与美食领域建模 | feature | P0 | 2 | — | todo |
| FOOD-00-02 | `zzz_food_*` 迁移、模型与 PG 集成测试 | migration | P0 | 3 | FOOD-00-01 | todo |
| FOOD-00-03 | 模块骨架、权限、审计、路由 | feature | P0 | 2 | FOOD-00-02 | todo |
| FOOD-01-01 | 店铺/分店/地图地点/营业时间 | feature | P1 | 2 | FOOD-00-03 | todo |
| FOOD-01-02 | 团购/外卖条目与购买渠道 | feature | P1 | 3 | FOOD-01-01 | todo |
| FOOD-01-03 | 可用规则与筛选（周几/餐段/工作日/周末） | feature | P1 | 2 | FOOD-01-02 | todo |
| FOOD-01-04 | 今日推荐 + 低价日历 + 距离排序 | feature | P1 | 3 | FOOD-01-03 | todo |
| FOOD-01-05 | 储值卡与充值/消费流水 | feature | P1 | 2 | FOOD-01-01 | todo |
| FOOD-01-06 | 评分（5 分制）/优缺点/全文搜索 | feature | P2 | 2 | FOOD-01-01 | todo |
| FOOD-01-07 | 团购外卖前端工作台 | feature | P1 | 4 | FOOD-01-02..06 | todo |
| FOOD-02-01 | 菜谱/菜单/分类/模板/搜索 | feature | P1 | 3 | FOOD-00-03 | todo |
| FOOD-02-02 | 菜谱构建器画布（AntV X6：节点/连线/撤销/自动布局） | feature | P0 | 5 | FOOD-02-01 | todo |
| FOOD-02-03 | 厨具步骤、并行、AND 汇合、DAG 校验 | feature | P0 | 5 | FOOD-02-02 | todo |
| FOOD-02-04 | 关键路径与整体耗时计算 | feature | P0 | 2 | FOOD-02-03 | todo |
| FOOD-02-05 | 子流程、复制、模板 | feature | P1 | 4 | FOOD-02-03 | todo |
| FOOD-02-06 | 厨具多级分类/厨具/功能/容量 | feature | P1 | 3 | FOOD-00-03 | todo |
| FOOD-02-07 | 食材/调料多级分类与主数据 | feature | P1 | 3 | FOOD-00-03 | todo |
| FOOD-02-08 | 份量换算、用量、价格与成本 | feature | P1 | 3 | FOOD-02-06, FOOD-02-07 | todo |
| FOOD-02-09 | 菜谱构建器前端（X6） | feature | P0 | 5 | FOOD-02-03..05, FOOD-02-08 | todo |
| FOOD-02-10 | 食材关联 Shopchecker 价格 | feature | P2 | 3 | FOOD-02-09 | blocked |
| FOOD-03-01 | 集成测试、验收、模块文档 | test | P1 | 3 | FOOD-01-07, FOOD-02-09 | todo |

### 4.3 资产管理 `ASSET-V1`

| 编号 | 任务 | 类型 | 优先级 | 工时 | 依赖 | 状态 |
|---|---|---|---|---:|---|---|
| ASSET-00-01 | 从 ia 盘点资产功能并确定拆分边界 | feature | P0 | 3 | — | todo |
| ASSET-00-02 | `zzz_asset_*` 迁移、模型与 PG 集成测试 | migration | P0 | 3 | ASSET-00-01 | todo |
| ASSET-00-03 | 模块骨架、权限、审计、路由 | feature | P0 | 2 | ASSET-00-02 | todo |
| ASSET-01-01 | 银行卡/信用卡/现金账户 | feature | P1 | 3 | ASSET-00-03 | todo |
| ASSET-01-02 | 理财/基金/股票账户与估值关联 | feature | P1 | 3 | ASSET-01-01 | todo |
| ASSET-01-03 | 储值/续费多级分类与条目 | feature | P1 | 4 | ASSET-00-03 | todo |
| ASSET-01-04 | 计入资产开关、流动性分类与 CNY/USD 折算 | feature | P0 | 3 | ASSET-01-01..03 | todo |
| ASSET-01-05 | 资产总览、统计与可配置图表 | feature | P1 | 4 | ASSET-01-04 | todo |
| ASSET-01-06 | 资产管理前端工作台 | feature | P1 | 4 | ASSET-01-05 | todo |
| ASSET-02-01 | 收支多级分类与账单流水模型 | feature | P1 | 3 | ASSET-00-03 | todo |
| ASSET-02-02 | 年度/月度账单与分类统计（递归子分类） | feature | P1 | 4 | ASSET-02-01 | todo |
| ASSET-02-03 | 图表、钻取、导出 | feature | P2 | 3 | ASSET-02-02 | done |
| ASSET-02-04 | OpenClaw MCP Server + REST API 接入 | feature | P1 | 4 | ASSET-02-02 | todo |
| ASSET-03-01 | 提前退休曲线 | feature | P3 | 5 | ASSET-02-02, ASSET-02-04 | todo |
| ASSET-03-02 | 与 ia 的账户/持仓对账 | feature | P1 | 3 | ASSET-01-02 | todo |
| ASSET-04-01 | 集成测试、验收、模块文档 | test | P1 | 3 | ASSET-01-06, ASSET-02-03, ASSET-03-01, ASSET-03-02 | todo |

### 4.4 投资分析 `IA-V3`

| 编号 | 任务 | 类型 | 优先级 | 工时 | 依赖 | 状态 |
|---|---|---|---|---:|---|---|
| IA-00-01 | V2 ia 13 表、API 与前端盘点 | feature | P0 | 2 | — | todo |
| IA-00-02 | PG 迁移与模块接入 | migration | P0 | 3 | IA-00-01 | todo |
| IA-01-01 | 账户/标的/流水/交易迁移 | migration | P1 | 4 | IA-00-02 | todo |
| IA-01-02 | 持仓重放 WA/FIFO 与已实现收益校验 | test | P0 | 3 | IA-01-01 | todo |
| IA-02-01 | 行情/汇率 provider 迁移 | feature | P1 | 3 | IA-00-02 | todo |
| IA-02-02 | 收益/风险/费用/分红分析报表 | feature | P1 | 4 | IA-01-02 | todo |
| IA-02-03 | 建议/告警/筛选/定投 | feature | P1 | 4 | IA-02-01 | todo |
| IA-02-04 | 前端 ia 17 视图迁移 | feature | P1 | 5 | IA-01-01 | todo |
| IA-03-01 | 资产账户/条目关联与估值读取 | feature | P1 | 3 | ASSET-01-02, IA-01-02 | todo |
| IA-03-02 | V2 parity 回归与验收 | test | P0 | 3 | IA-02-02, IA-02-03, IA-02-04, IA-03-01 | todo |

### 4.5 关键路径

```text
geo:      GEO-01 → GEO-02/03/06 → GEO-04 → GEO-05 → FOOD-01-01/04/07
food:     FOOD-00-01 → 00-02 → 00-03 → 02-01 → 02-02 → 02-03 → 02-04 → 02-09 → 03-01
asset:    ASSET-00-01 → 00-02 → 00-03 → 01-01 → 01-02 → 01-04 → 01-05 → 01-06 → 04-01
          ASSET-00-03 → 02-01 → 02-02 → 02-04/03-01（后置）
ia:       IA-00-01 → 00-02 → 01-01 → 01-02 → 02-04 → 03-02（可立即启动）
联动:     ASSET-01-02 + IA-01-02 → IA-03-01 → ASSET-03-02
```

> 跨项目联动（GEO ↔ FOOD、ASSET ↔ IA）通过项目关联和描述表达，不在 developmentManager 中建跨项目 `task_dependency`（PM 依赖仅限同项目）；同项目内仍按上表建依赖。

---

## 5. 验收标准（DoD）

### 5.1 通用

- [ ] `go build ./...`、`go test -short -count=1 ./...`、`golangci-lint` 通过。
- [ ] 新增表有 PG 迁移、索引、FK、注释、数据字典登记。
- [ ] 新增 API 有 Swagger/模块文档，错误码统一。
- [ ] 写操作有 RBAC 权限点 + 审计日志。
- [ ] 金额/时间/JSONB 类型符合 V3 规范；无 MySQL 方言。
- [ ] 前端 typecheck/build 通过；移动端窄屏可用。
- [ ] 任务日志、周报、资产索引同步更新。

### 5.2 美食管理

- [ ] 一家店可建多个分店；分店保存省/市/区/街道/地址，可按行政区划级联筛选与关键词搜索。
- [ ] 没有经纬度时仍可按区域筛选，并可点击跳转到高德/百度/Apple/Google 导航。
- [ ] 配置可选地图 provider 时支持地图选点/地理编码；未配置时自动降级，不影响使用。
- [ ] 团购/外卖可按周几、餐段、工作日/周末、日期、渠道、价格筛选。
- [ ] 今日推荐可解释排序理由（含距离）；低价日历可看到未来 30 天每日最低价。
- [ ] 储值卡可充值/消费/退款，余额与流水一致。
- [ ] 评分统一 5 分制；优缺点可分条维护并按标签筛选。
- [ ] 菜谱可复制、保存模板、从模板创建。
- [ ] 画布使用 AntV X6；支持并行步骤；AND 汇合等待所有前置；整体耗时与关键路径一致。
- [ ] 厨具功能时间支持精确值/范围；范围耗时取最大值。
- [ ] 厨具/食材/调料/菜谱分类支持多级。
- [ ] 食材/调料支持多级分类、每菜谱用量/价格、1/N 人份切换。
- [ ] 子流程必须接入主流程，悬空/环/孤立节点保存时被拒绝。
- [ ] Shopchecker 未启用时功能可用，价格字段显示手工价；启用后可按适配器刷新。
- [ ] 地图 provider 不可用时降级为直线距离/文本地址，不阻塞主流程。

### 5.3 资产管理

- [ ] 银行卡、信用卡、理财、基金、股票、储值、续费均可建条目。
- [ ] 储值/续费/收支分类支持多级，分类下条目可增删改。
- [ ] 每个账户/条目可设置是否计入资产。
- [ ] 总资产、总负债、净资产、流动性四类统计正确。
- [ ] 默认 CNY，支持 USD；总资产默认折算回 CNY，记录汇率日期。
- [ ] 图表可由用户选择并保存偏好；统计图使用 G2/ECharts。
- [ ] 月度/年度账单可按分类（含子分类递归）统计、钻取、导出。
- [ ] 信用卡不混入资产合计，但计入净资产/负债。
- [ ] 与 ia 关联后估值读取一致；未关联时可手工估值。
- [ ] Go-Backend-Core 作为 MCP Server 暴露资产/账单工具与资源；OpenClaw 可通过 MCP/REST API 查询与写入分类账单。
- [ ] OpenClaw 写操作有 scopes、审计、幂等；未接入时使用 manual/import。
- [ ] 提前退休曲线在账单稳定后可用，参数/情景可保存。

### 5.4 投资分析

- [ ] V2 13 表迁移到 PG，行数/主键/金额/时间/FK 校验通过。
- [ ] 账户/标的/流水/交易/持仓/定投/费用/分红/告警/筛选/建议/分析报表与 V2 行为一致。
- [ ] WA/FIFO、已实现/未实现收益、XIRR/Dietz/回撤/波动率回归通过。
- [ ] 行情/汇率 provider 熔断、缓存、定时任务正常。
- [ ] 前端 17 视图可用，契约不变。
- [ ] 资产模块能读取 ia 账户/标的估值，不重复记账。

---

## 6. 风险与开放问题

| 风险 | 影响 | 应对 |
|---|---|---|
| 菜谱图语义复杂 | 耗时/依赖计算错误，返工 | FOOD-00-01 先定图语义；纯函数单测覆盖并行/汇合/子流程/范围时间 |
| AntV X6 画布性能 | 节点多时卡顿 | X6 节点上限/虚拟渲染/分层；属性面板与画布解耦 |
| 可选地图 provider 配额/失败 | 高级地图能力不可用 | 默认 provider=none 零调用；Geocode/POI 失败时引导行政区划+地址；距离/路线降级；缓存+熔断 |
| 自部署 OSM 运维/数据更新成本 | 地图质量与可用性 | Nominatim/OSRM/Overpass/Tiles 仅内网；缓存/限流/User-Agent；数据更新与容量单独立运维任务；失败降级 none |
| Shopchecker V3 未完成 | 食材实时价格阻塞 | 适配器 + 手工价兜底；FOOD-02-10 标记 blocked |
| ia 资产功能拆分边界不清 | 重复实现/重复记账 | ASSET-00-01 盘点 ia 视图/表；明确迁移清单；对账任务 |
| 资产/投资重复记账 | 净资产/收益失真 | 明确 ia 为交易真值；资产只存账户/条目/估值引用；对账任务 |
| OpenClaw MCP/API 权限过大 | 误写/越权 | OAuth/API Key + scopes + 审计 + 幂等 + 只读默认；写操作二次确认 |
| 自定义分类多级被删除 | 条目丢失/统计断档 | 删除前检查子分类与条目；迁移到「未分类」；软删除 |
| 多币种汇率 | 总资产口径不一致 | 复用 ia `zzz_ia_fx_rates`；默认 CNY；显示原币+折算币；记录汇率日期 |
| 信用卡/负债符号 | 净资产计算错误 | 统一 `liability` 类型，金额存正数，汇总时按类型取负 |
| 提前退休曲线参数敏感 | 误导决策 | 标注假设；情景对比；不给出绝对投资建议 |

### 6.1 已确认决策（2026-11-29）

| # | 决策 |
|---|---|
| 1 | 没有独立资产管理模块；原资产管理功能在投资分析中，拆分时先盘点 ia。 |
| 2 | 美食地点需要区域筛选/导航跳转；目标 `provider=osm`（自部署 Nominatim/OSRM/Overpass/Tiles），未部署时 `provider=none` 零调用，按行政区划筛选 + 外部导航链接；自部署代替高德。 |
| 3 | 评分统一 5 分制。 |
| 4 | 分类需要多级（默认最多 3 级，可配置）。 |
| 5 | 菜谱画布使用 AntV X6；常规资产图表用 G2/ECharts，X6 只用于流程/关系/拓扑图。 |
| 6 | 支持 CNY/USD，默认折算回 CNY。 |
| 7 | Go-Backend-Core 作为 MCP Server 接入 OpenClaw，同时提供 API 让 OpenClaw 操作；写操作需 scopes/审计/幂等。 |
| 8 | 投资分析当前未使用，可立即迁移，无 V2 停机窗口依赖。 |
| 9 | Windows 与 Linux 都要继续开发/测试；路径兼容测试需在两端通过。 |

### 6.2 仍需确认

1. 自部署 OSM 栈的内网地址、数据更新频率与容量；行政区划字典是否要扩展到街道/乡镇。
2. 多级分类最大层级是否固定 3 级，还是按模块可配置。
3. USD 汇率来源是否只用 ia `zzz_ia_fx_rates`，还是允许手工覆盖。
4. OpenClaw 的 MCP 客户端配置、认证方式与可写工具白名单。

---

## 7. developmentManager 登记映射

本规划已同步到 developmentManager seed（`zzz/developmentManager/seed.go` + `seed_business.go`）：

| 数据 | 内容 |
|---|---|
| 项目 | `food`（美食管理）、`asset`（资产管理）；`ia` 复用现有投资分析项目；地图服务登记在 `go-backend-core` |
| 关联 | food/asset → go-backend-core `uses_base`；asset → ia `related`；asset → food `related`；food → shopchecker `related` |
| 需求 | 团购外卖、私人厨房、资产管理、资产管理/投资分析拆分、投资分析 V3 迁移、提前退休曲线、OpenClaw MCP/API 接入、地图/导航基础服务 |
| 里程碑 | `FOOD-V1`、`ASSET-V1`、`IA-V3`、`GEO-V1` |
| 任务 | 上述 54 个任务（美食 21 + 资产 16 + 投资分析 10 + 地图 7），含依赖、工时、优先级、状态 |
| 风险 | 菜谱图语义、X6 性能、自部署 OSM 运维/数据更新、Shopchecker 前置、ia 资产拆分边界、重复记账、OpenClaw MCP 权限、分类删除、多币种、负债符号、退休曲线假设 |
| 资产索引 | 本文件登记到 food / asset 项目 |

幂等规则：

- 项目按 `project_key`；关联按 `(from,to,type)`；需求按 `(project,title)`。
- 里程碑按 `(project,version)`；任务按 `(project,code)`；依赖按 `(task,depends_on)`；风险按 `(project,title)`。
- seed 只创建缺失项，不覆盖人工修改的状态/负责人/日期。

---

## 8. 实施进度（2026-11-29）

| 任务 | 状态 | 说明 |
|---|---|---|
| GEO-01 Provider 抽象与配置 | ✅ 后端 | `internal/services/geo`；`osm`/`none`/`amap`；OSM provider 已接入 |
| GEO-02 地理编码/逆地理/POI | ✅ 后端 | Nominatim `/search`、`/reverse`；Overpass POI + Nominatim 兜底 |
| GEO-03 距离/路线/导航链接 | ✅ 后端 | OSRM `/table`、`/route`；haversine 降级；多平台外链 |
| GEO-04 缓存/配额/熔断/审计 | ✅ 后端 | TTL 缓存、重试/熔断、`/geo/metrics`、`zzz_geo_audit` 异步审计；配额告警为可选运维增强 |
| GEO-05 前端行政区划/导航组件 | ✅ 后端+前端 | 美食「地图」页：省市区级联、POI 搜索、逆地理、导航跳转 |
| GEO-06 行政区划字典 | ✅ 后端 | 内置 `china-area-data`（MIT），`/api/v1/geo/regions` |
| GEO-07 自部署 OSM | ✅ 后端 | Nominatim/OSRM 已实测；Overpass/Tile 导入完成后自动可用 |
| FOOD-00-01 领域建模 | ✅ 后端 | `zzz/food` 模型：店铺/分店/优惠/规则/储值/标签 |
| FOOD-00-02 迁移与模型 | ✅ 后端 | `010_food.sql` + `011_food_recipe.sql` 已在 PG 实际执行 |
| FOOD-00-03 模块骨架 | ✅ 后端 | `/api/v1/zzz-food`、RBAC/审计；前端待开发 |
| FOOD-01-01/02/03 | ✅ 后端 | 店铺/分店/优惠 CRUD + 区域/关键词/价格/渠道筛选 |
| FOOD-01-04 今日推荐/低价日历 | ✅ 后端 | `/offers/recommendations/today`、`/offers/calendar/low-price` |
| FOOD-01-05 储值 | ✅ | 储值卡 CRUD + 流水 + 前端创建/充值/消费/流水 |
| FOOD-01-06 评分/优缺点/搜索 | ✅ | 5 分制/优缺点标签/搜索已建；前端店铺列表/编辑已接 |
| FOOD-01-07 团购外卖前端工作台 | ✅ 基础版 | `/modules/zzz/food`：今日推荐/低价日历/店铺/优惠/储值/菜谱列表 |
| FOOD-02-01 菜谱/菜单/分类/模板 | ✅ 后端 | 菜谱 CRUD、分类、模板字段、复制、份量缩放 |
| FOOD-02-02/03/04 画布/依赖/耗时 | ✅ 后端 | `011_food_recipe.sql`、节点/边保存、DAG/AND 汇合、关键路径耗时 |
| FOOD-02-05 子流程/复制/模板 | 🟡 部分 | 复制、子流程耗时、模板字段、发布/版本/回滚已建；X6 构建器已接子菜谱节点 |
| FOOD-02-06/07 厨具/食材调料主数据 | ✅ 后端 | 多级分类、厨具功能、精确/范围时间、食材/调料、价格快照 |
| FOOD-02-08 份量/成本 | ✅ 后端 | `/recipes/:id/scale` 缩放用量与成本 |
| FOOD-02-09 X6 菜谱构建器前端 | ✅ 基础版 | `/modules/zzz/food/recipes/:id/builder`：节点/连线/保存/发布/版本/恢复 + 属性面板 + 节点复制/删除 + 份量换算 |
| ASSET-00-01 从 ia 盘点资产 | ⬜ 待做 | 需要 ia 迁移/源码盘点 |
| ASSET-00-02/03 资产迁移/骨架 | ✅ 后端 | `012_asset.sql` 已在 PG 执行；`/api/v1/zzz-asset`、RBAC |
| ASSET-01-01/02/03 账户/投资/储值续费 | ✅ 后端 | 账户、条目、多级分类、CNY/USD、计入资产/流动性 |
| ASSET-01-04/05 统计/图表 | ✅ 后端 | 总览/流动性/币种/汇率 + 图表偏好 + 资产快照 + 组合/趋势数据 + 每日快照任务 |
| ASSET-01-06 资产前端工作台 | ✅ 基础版 | `/modules/zzz/asset`：总览/账户/条目/流水/账单/退休曲线；图表前端待增强 |
| ASSET-02-01/02 账单 | ✅ 后端 | 流水、月度/年度账单、分类/来源统计 + 子分类递归汇总 |
| ASSET-02-04 OpenClaw MCP/API | ✅ 后端 | 资产查询/账单/退休模拟 + 写入账单工具；API Key + scopes + 幂等 |
| ASSET-03-01 提前退休 | ✅ 前后端 | 方案 CRUD + 模拟曲线/缺口/可支撑年限；前端方案编辑/删除已接 |

### 8.1 剩余开发任务（2026-11-30 盘点）

#### 美食管理

| 编号 | 剩余内容 | 优先级 | 说明 |
|---|---|---|---|
| FOOD-02-10 | Shopchecker 实时价格 | P2 | 已留 `shopchecker_product_id` + 价格快照，阻塞于 Shopchecker V3 |
| FOOD-03-01 | 端到端冒烟/性能基线/数据字典 | P1 | PG 集成测试已补；浏览器交互与性能基线待补 |

#### 资产管理

| 编号 | 剩余内容 | 优先级 | 说明 |
|---|---|---|---|
| ASSET-04-01 | 端到端验收/性能/文档 | P1 | PG 集成测试已补；剩余验收清单与性能基线 |

#### 投资分析（ia）

| 编号 | 剩余内容 | 优先级 | 说明 |
|---|---|---|---|
| IA-01-01 | V2 数据迁移 | — | 用户确认 ia 无历史数据，已标记取消 |
| IA-03-02 | 最终 parity 验收 | P1 | PG 集成测试已覆盖主要 CRUD/导入/计息/WA-FIFO/报表；剩余前端浏览器回归与文档 |

---

## 9. 变更记录

| 日期 | 变更 | 作者 |
|---|---|---|
| 2026-11-29 | 初版：美食管理 + 资产管理/投资分析拆分 + DM 台账映射 | AI |
| 2026-11-29 | v1.1：确认资产管理原属 ia、地图/距离、5 分制、多级分类、AntV X6、CNY/USD、OpenClaw MCP/API、IA 立即迁移；新增 GEO 里程碑与任务；修复 Windows/Linux 路径测试 | AI |
| 2026-11-29 | v1.2：地图改为自用/非商用默认 `none` 零调用；行政区划筛选 + 多平台导航跳转；新增 GEO-06 | AI |
| 2026-11-29 | v1.3：目标 provider 改为自部署 OSM（Nominatim/OSRM/Overpass/Tiles），自部署代替高德，保留 `none` 降级；高德仅兼容；新增 GEO-07 | AI |
| 2026-11-29 | v1.4：GEO 后端基础落地（provider/行政区划/导航/降级）；FOOD-00/01 后端基础落地（迁移/店铺/分店/优惠/规则/推荐/低价日历）；菜谱/储值 API/前端后续 | AI |
| 2026-11-29 | v1.5：储值卡 CRUD + 充值/消费/退款/退卡/调整流水 + 余额校验落地；下一步菜谱迁移/前端 | AI |
| 2026-11-29 | v1.6：`011_food_recipe.sql`、菜谱/画布/厨具/食材调料主数据、DAG/AND 汇合/关键路径/份量成本后端落地；前端待做 | AI |
| 2026-11-29 | v1.7：菜谱版本快照、发布、版本列表/详情、回滚 API 落地；等 PG 可跑迁移后补集成测试 | AI |
| 2026-11-29 | v1.8：资产管理后端落地（`012_asset.sql`、分类/账户/条目/估值/流水/总览/月度年度账单/汇率）；图表偏好/退休曲线/OpenClaw 待做 | AI |
| 2026-11-29 | v1.9：PG 实际迁移 001–012；启动服务并完成 geo/food/recipe/asset 冒烟；修复菜谱图节点 key 回填、优惠列表非今日筛选 | AI |
| 2026-11-29 | v1.10：资产图表偏好、退休方案 CRUD + 模拟曲线/缺口/可支撑年限落地；已用 PG 冒烟 | AI |
| 2026-11-29 | v1.11：资产/美食 MCP 工具注册；OpenClaw 可查询资产/账单并写入分类账单；API Key + scopes + 幂等已验证 | AI |
| 2026-11-29 | v1.12：`013_asset_snapshot.sql`；资产快照、组合数据、近 N 月资产/收支趋势 API；PG 冒烟通过 | AI |
| 2026-11-29 | v1.13：每日资产快照调度任务 `asset_daily_snapshot`；账单子分类递归汇总 `category_rollup`；已触发验证 | AI |
| 2026-11-29 | v1.14：资产管理前端工作台（总览/账户/条目/流水/账单/退休曲线）；路由/侧边栏/API 类型接入；前端 build 通过 | AI |
| 2026-11-29 | v1.15：美食前端工作台（今日推荐/低价日历/店铺/分店/优惠/储值/菜谱列表）；前端 typecheck/build 通过 | AI |
| 2026-11-29 | v1.16：AntV X6 菜谱构建器前端（节点/连线/步骤/食材/子菜谱/保存/发布/版本/恢复）；浏览器实测保存成功 | AI |
| 2026-11-30 | v1.17：构建器节点属性面板（步骤/食材/子菜谱）、连线属性编辑、修复重绘丢失新增连线 | AI |
| 2026-11-30 | v1.18：构建器节点复制/删除、校验面板、发布备注、份量换算（1/2/3/4/6/8 人份） | AI |
| 2026-11-30 | v1.19：OpenClaw MCP 增加资产账户/条目/汇率/快照写入和美食储值流水写入；补齐 geo 数据 LICENSE | AI |
| 2026-11-30 | v1.20：每日快照改 00:05 cron；美食储值流水抽屉；资产退休方案编辑/删除 | AI |
| 2026-11-30 | v1.21：ia 投资分析迁移到 PostgreSQL（014_ia.sql，13 表）；ia 不再依赖 MySQL 并独立注册；新增 PG 集成测试；构建器右键/快捷键、优惠编辑、资产图表增强 | AI |
| 2026-11-30 | v1.22：ia 前端 22 个页面整理为分组侧边导航并支持 `?tab=` 深链；修复 ia 告警/费用/分红查询的 PG 方言；goodser 全量纳入 PG 集成测试 CI | AI |
| 2026-11-30 | v1.23：ia PG 集成测试扩展到更新/删除/确认/配比/告警/费率/CSV 导入/计息/到期；修复 `COALESCE(date,'')` 与费用 period 非空问题 | AI |
| 2026-11-30 | v1.24：资产账户 `ia_account_id` 改为 UUID 字符串并新增 015 迁移；资产前端支持关联 ia 账户；新增资产 PG 集成测试 | AI |
| 2026-11-30 | v1.25：菜谱搜索覆盖节点/食材/厨具；菜谱复制/存为模板/从模板创建/分类筛选；资产流水 CSV 导出；新增 food PG 集成测试；修复 FIFO 剩余持仓成本；更新开发任务状态与剩余任务清单 | AI |
| 2026-11-30 | v1.26：菜谱构建器撤销/重做/自动布局；资产账户读取 ia 估值与 ia 对账接口/页面；账单分类点击钻取流水；任务状态更新 | AI |
| 2026-11-30 | v1.27：接入自部署 OSM（Nominatim/OSRM/Overpass，Tile 地址暴露）；本地 `provider=osm` 实测地理编码/逆地理/路线/距离/POI；新增 OSM provider 单测 | AI |
| 2026-11-30 | v1.28：美食前端新增「地图」页（省市区级联、POI 搜索、逆地理、导航跳转）；GEO-05 完成 | AI |
| 2026-11-30 | v1.29：GEO-04 增加运行指标 `/geo/metrics`；优惠列表支持定位 + OSRM 距离排序；地图页显示指标 | AI |
| 2026-11-30 | v1.30：资产退休曲线/12 月趋势支持导出 SVG；ASSET-02-03 完成 | AI |
| 2026-11-30 | v1.31：补充美食/资产数据字典；文档链接与表结构核对 | AI |
| 2026-11-30 | v1.32：GEO-04 增加 `zzz_geo_audit` 异步审计与 `/geo/audit`；GEO-04 完成 | AI |
| 2026-11-30 | v1.33：新增瓦片代理 `/geo/tiles/:z/:x/:y.png`，浏览器无需访问内网 tile-server；地图页增加瓦片预览 | AI |
| 2026-11-30 | v1.34：新增只读端到端冒烟脚本 `scripts/e2e-smoke.sh`，覆盖 geo/food/asset/ia/developmentManager | AI |
| 2026-11-30 | v1.35：补充 OSM/Tile 故障排查文档（renderd layer default 加载失败） | AI |
| 2026-11-30 | v1.36：新增 `/geo/tile-status` 探测瓦片上游就绪状态 | AI |
| 2026-11-30 | v1.37：PG 集成测试扩展到资产分类/条目/估值/图表偏好/汇率/退休，美食厨具/食材价格/版本恢复，ia 分红/费用/风险报表 | AI |
| 2026-11-30 | v1.38：新增只读性能基线脚本 `scripts/perf-smoke.sh` | AI |
