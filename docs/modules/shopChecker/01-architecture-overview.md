# ShopChecker 模块架构概览

## 1. 项目背景

ShopChecker 是一个**电商商品价格监控系统**，定期抓取京东、淘宝、拼多多等平台指定商品的价格，当价格低于预设阈值时，通过飞书 Webhook 发送降价通知。

### 1.1 关于"主动监控"的说明

京东、淘宝、拼多多等电商平台**不对外提供实时价格变更的 Webhook/Push 接口**，因此无法实现真正的"主动推送"式监控。唯一可行的方案是**定时轮询（Polling）**：按配置的检查周期，定时抓取商品页面解析最新价格，与历史价格对比后决定是否发送通知。

### 1.2 命名空间隔离策略

沿用项目统一规范：

| 层面 | 策略 | 示例 |
|------|------|------|
| 代码目录 | 存储至项目根 `zzz/` 目录下 | `zzz/shopchecker/` |
| 表名 | `zzz_{模块名}_{表名}` | `zzz_shopchecker_products` |
| Redis Key | 添加 `zzz:` 前缀 | `zzz:shopchecker:cache:...` |
| config 配置段 | 添加 `zzz_` 前缀 | `zzz_shopchecker.xxx` |

使用当前开发库 `go_backend_core`，不新建数据库。

---

## 2. 代码目录结构

```
go-backend-core/
├── zzz/
│   └── shopchecker/                  # ShopChecker 业务模块
│       ├── module.go                 # Module 接口实现（Name="shopchecker"）
│       ├── handler.go                # HTTP 处理器
│       ├── service.go                # 业务逻辑层
│       ├── repository.go             # 数据访问层
│       ├── model.go                  # 数据模型 / DTO
│       ├── errors.go                 # 模块级错误码
│       ├── collector/                # 价格采集器
│       │   ├── collector.go          # 采集器接口定义
│       │   ├── jd.go                 # 京东价格采集
│       │   ├── taobao.go             # 淘宝价格采集
│       │   └── pdd.go               # 拼多多价格采集
│       └── scheduler/                # 调度器
│           └── scheduler.go          # 定时任务调度 + 结果处理
├── docs/modules/shopChecker/         # 设计文档
├── migrations/postgres/
│   └── 017_shopchecker.sql            # V3 建表（jsonb / timestamptz / boolean）
└── config.yaml                       # 新增 zzz_shopchecker 配置段
```

---

## 3. 依赖关系

```
ShopChecker Module
  ├── internal/database           # DBManager 获取 PostgreSQL Pool
  ├── internal/services/scheduler # 框架定时任务调度器 (robfig/cron)
  ├── internal/pkg/response       # 统一响应格式
  ├── internal/pkg/errors         # 错误码体系
  ├── zzz/webhook                 # Webhook 公共模块（通知发送）
  ├── github.com/robfig/cron/v3   # 定时表达式解析
  └── net/http                    # HTTP 抓取
```

---

## 4. 核心业务流程

### 4.1 价格检查流程

```
定时触发 (按商品配置的 cron 表达式)
  → scheduler.NextCheck()
  → 遍历所有 active 商品
    → collector.FetchPrice(ctx, product)  // 调用对应平台采集器
    → 解析返回当前价格
    → repository.SavePriceRecord(ctx, productID, price)
    → 与上一次价格对比
      ├─ 价格下降 >= 阈值 → 调用 webhook 模块发送通知
      └─ 价格未达阈值 → 跳过，记录日志
  → 更新商品 next_check_at
```

### 4.2 Webhook 优先级规则

降价通知通过 **zzz/webhook 公共模块** 发送，不自行管理 Webhook 配置。

```
发送通知时判断使用哪个 Webhook:
  1. 商品是否配置了 custom_webhook_ids (非空)？
     ├─ 是 → 调用 webhook 模块，传入商品自定义的 webhook_id 列表
     └─ 否 → 调用 webhook 模块，按标签 "shopchecker" 匹配渠道级 Webhook
```

Webhook 的创建、编辑、测试、频率控制、投递日志等均在 `zzz/webhook` 模块中管理，见 `docs/modules/webhook/`。

### 4.3 采集器设计

每个平台实现 `Collector` 接口：

```go
type Collector interface {
    Platform() string           // "jd" | "taobao" | "pdd"
    FetchPrice(ctx context.Context, url string) (*PriceResult, error)
}

type PriceResult struct {
    CurrentPrice float64
    OriginalPrice float64       // 原价/划线价
    Title        string         // 商品标题
    Platform     string
    FetchedAt    time.Time
}
```

采集方式：
- **京东**: 解析商品页面 HTML / 调用开放 API
- **淘宝**: 解析商品页面 HTML / 调用开放 API
- **拼多多**: 解析商品页面 HTML / 调用开放 API

> 实际采集可能需要处理反爬、Cookie 登录等问题，初期可先用简单 HTML 解析 + User-Agent 伪装。

---

## 5. 调度策略

- 使用 `robfig/cron/v3` 表达式定义每个商品的检查周期（精确到分钟级别）
- 商品粒度调度：每个商品独立记录 `next_check_at`，调度器每秒轮询一次，到期即执行
- 并发控制：通过 `worker_concurrency` 限制同时抓取的商品数量
- 失败重试：单次抓取失败时，按指数退避策略最多重试 3 次，仍失败则跳过本轮

---

## 6. 国补与到手价（2026-10）

- 京东 `jd` / `jdm` / `qixian`、淘宝、天猫均支持国补/补贴计算；单笔补贴上限常见 500 元，比例常见 15%。
- `PriceResult` 包含 `BasePrice`、`SubsidyAmount`、`SubsidyRate`、`PriceSource`、`CurrentPrice`、`OriginalPrice`。
- 页面明确给出手价时优先采用页面价，避免用“最高减 X 元”等营销文案二次改价。
- 价格入库同时保存 `original_price` 与 `raw_data`，失败时保留上一次有效价格/库存。

---

## 7. 京东频控与备用价格源（2026-10）

京东 PC 商品页短时间多次访问会跳转 `pc-frequent-pro.pf.jd.com/?from=pc_item&reason=403`。当前策略：

- 京东采集器串行执行，同一采集器两次请求至少间隔 15 秒。
- 单个商品按 `check_interval` 调度，默认 1h；高频商品可单独设为 6h/12h。
- 检测到 PC 频控页时按“频率限制”处理，下次检查至少退避 6 小时，不标记登录失效。
- 登录态优先直接走浏览器，不再先等待 `p.3.cn` 超时。
- 可选京东联盟开放接口兜底：配置 `JD_UNION_APP_KEY` / `JD_UNION_APP_SECRET` 后，
  浏览器失败时调用 `jd.union.open.goods.promotiongoodsinfo.query` 获取展示价。
- 联盟价格通常不含国补/PLUS 叠加，浏览器采集仍是国补到手价的首选。

---

## 8. 京东购物车价格路径（2026-10）

- 购物车页 `https://cart.jd.com/cart_index` 由 `pcCart_jc_getCurrentCart` 接口驱动，
  请求需要页面 JS 生成 `h5st` 签名，直接用 Go 构造请求不可行。
- 采集器改为浏览器渲染购物车，**一次完整拉取全部购物车商品**，缓存 2 分钟，供同一检查周期内的多个商品复用；失败结果缓存 30 秒。
- 购物车找到 SKU 时直接返回 `PriceSource=jd_cart`、`CartStatus=hit`；未找到时在日志和 `PriceResult.CartNote` 中记录“购物车列表无此商品，已回退商品页”，再抓单独商品页，返回 `CartStatus=not_in_cart`。
- 未命中商品在详情页抓取成功后会自动调用 `cart.jd.com/gate.action` 补进购物车；成功时备注追加“已加入购物车”并更新当前购物车快照，避免同一周期重复加购；失败时备注记录失败原因，不影响本次价格结果。
- 购物车拉取失败时同样回退商品页，并在 `CartNote` 记录失败原因。
- 模式通过 `JD_CART_MODE` 控制：
  - `only`：购物车完整拉取优先，未命中再走商品页，默认值；
  - `fallback`：商品页失败（含频控）后回退购物车；
  - `off`：关闭购物车路径。
- 2026-11-02 实测：购物车完整拉取可用，华硕套装和七鲜酸奶均从购物车命中；此前 2026-10-31 的 403 频控已随登录态恢复而解除。

---

## 9. 淘宝/天猫购物车价格路径（2026-11）

- 购物车页 `https://cart.taobao.com/cart.htm` 是 React + mtop 接口，结构化商品数据来自 mtop；页面 DOM 仅用于补充国补价格文案（浏览器内 `innerText` 为正确 Unicode，终端排查时注意 GBK 解码）。
- 采集器通过页面内 `window.lib.mtop.request` 调用 `mtop.trade.query.bag`（v5.0）获取结构化购物车数据：
  - `fields.itemId`、`fields.sku.skuId`、`fields.quantity`、`fields.pay.total`（单位：分）、`fields.pay.origin`、`fields.valid`、`fields.sku.skuInvalid`。
- 首屏接口一次最多返回 50 条；其余商品由购物车前端滚动分页加载。采集器在页面内拦截 `query.bag` 响应，并滚动购物车页面收集后续分页，按 `itemId+skuId` 去重后形成完整快照。
- 快照缓存 2 分钟，淘宝与天猫共用同一份；失败结果缓存 30 秒。
- 淘宝同一链接可能对应多个 SKU。分享链接目标 URL 中的 `price` 参数（如淘宝 1690、天猫 2300）会作为规格线索：命中购物车中到手价/国补前基础价/原价等于该值的 SKU，避免同商品多规格时取错。
- 命中时返回 `PriceSource=taobao_cart`、`CartStatus=hit`；商品 URL 带 `skuId` 时精确匹配。命中后会把带 `skuId` 的规范 URL 回写，后续检查直接精确匹配。
- 国补价格从购物车商品行 DOM 读取“平台加补后”和“领政府补贴后约”金额（如天猫 `1733.72` → `1560.35`）。命中时返回 `PriceSource=taobao_cart_subsidy`，并写入 `BasePrice`、`SubsidyAmount`、`SubsidyRate`。
- 未命中时记录“购物车列表无此商品，已回退商品页”，再走商品详情页；详情页成功后尝试用 `mtop.trade.addBag`（v3.1）补进购物车。
- 加购需要具体 `skuId`：URL 已带则直接使用；否则通过商品页 `skuBase.skus` 与 `sku_properties` 匹配，只有唯一结果时才加购，避免加错规格。
- 模式通过 `TAOBAO_CART_MODE` 控制：`only`（默认）、`fallback`、`off`。

---

## 10. 浏览器 Profile 持久化（2026-10）

此前每次采集都用 `os.MkdirTemp` 新建 Chrome Profile，平台会把每次采集当成一台新设备，
同一账号短时间内在多台“新设备”上访问，容易触发风控。

- 现在默认复用固定 Profile：`<用户缓存目录>/go-backend-core/browser-profiles/<platform>`。
- `SHOPCHECKER_BROWSER_PROFILE_DIR` 可自定义根目录。
- `SHOPCHECKER_BROWSER_PROFILE=temp` 可退回临时 Profile（排查 Profile 锁问题时使用）。
- 京东/七鲜/京东移动版共用 `jd` Profile；淘宝/天猫共用 `taobao` Profile。
- 同一平台采集仍保持串行，避免多个 Chrome 实例争抢同一个 Profile。
