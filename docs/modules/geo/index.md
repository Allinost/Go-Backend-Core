# 地图/导航基础服务（geo）

> 代码：`internal/services/geo`（能力层）+ `internal/modules/geo`（HTTP）
> 路由：`/api/v1/geo/*`
> 规划：[zzz-food-asset-v3-plan-2026-11-29.md](../../plans/zzz-food-asset-v3-plan-2026-11-29.md) §2.5
> 定位：自用、非商用；默认零地图 API 调用；行政区划筛选 + 外部导航跳转；高德可选。

---

## 1. 设计原则

1. **默认 `provider=none`**：不请求高德/百度等外部服务，不产生费用。
2. **行政区划离线字典**：内置中国省/市/区数据，支持级联筛选，不依赖网络。
3. **导航跳转不依赖 Key**：同时返回高德/百度/Apple/Google 链接，前端按平台选择。
4. **可选高德**：配置 `provider=amap` + `amap_key` 后启用地理编码/POI/距离矩阵/路线；无 Key、配额不足、失败、熔断时自动降级。
5. **降级语义**：
   - 距离/路线：有坐标用 haversine 直线估算；
   - 地理编码/POI：返回明确错误，前端引导用户使用行政区划 + 地址；
   - 导航：始终可用（地址或坐标外链）。

---

## 2. 配置

`config.yaml`：

```yaml
geo:
  provider: none          # none / amap
  amap_key: ""            # 可选；高德 Web 服务 Key
  amap_base_url: "https://restapi.amap.com"
  default_city: ""
  timeout_seconds: 10
  cache_ttl_seconds: 300
  disable_fallback: false # 不推荐开启；true 时失败直接报错
  default_coordinate: "gcj02"
```

环境变量：

```text
APP_GEO_PROVIDER=none
APP_GEO_AMAP_KEY=
APP_GEO_AMAP_BASE_URL=https://restapi.amap.com
APP_GEO_DEFAULT_CITY=
APP_GEO_TIMEOUT_SECONDS=10
APP_GEO_CACHE_TTL_SECONDS=300
APP_GEO_DISABLE_FALLBACK=false
APP_GEO_DEFAULT_COORDINATE=gcj02
```

> 高德个人开发者有免费额度，但配额和条款以高德控制台/合同为准；商用需授权。因此默认不启用，只有显式配置 Key 才调用。

---

## 3. API

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/geo/provider` | 当前 provider、缓存/降级配置 |
| GET | `/api/v1/geo/regions?parent=` | 行政区划级联；空=省级；`86` 为根 |
| GET | `/api/v1/geo/geocode?address=&city=` | 地理编码（需 amap provider） |
| GET | `/api/v1/geo/reverse?lat=&lng=` | 逆地理编码（需 amap provider） |
| GET | `/api/v1/geo/poi/search?keyword=&city=&limit=` | POI 搜索（需 amap provider） |
| POST | `/api/v1/geo/distance` | 距离；无 provider 时直线估算 |
| POST | `/api/v1/geo/route` | 路线；无 provider 时直线估算 |
| GET | `/api/v1/geo/navigation-url` | 导航链接；支持坐标或地址 |

### 3.1 行政区划

```text
GET /api/v1/geo/regions
GET /api/v1/geo/regions?parent=110000
GET /api/v1/geo/regions?parent=110100
```

返回：

```json
[
  {"code":"110000","name":"北京市","level":"province","parent_code":"86","has_children":true}
]
```

### 3.2 导航链接（无坐标）

```text
GET /api/v1/geo/navigation-url?address=东城区天安门&city=北京市&name=天安门&platform=amap
```

返回 `links` 包含 `amap/baidu/apple/google`，`url` 为所选平台；无 Key 也可用。

### 3.3 导航链接（有坐标）

```text
GET /api/v1/geo/navigation-url?to_lat=39.9087&to_lng=116.3975&from_lat=39.9&from_lng=116.4&mode=driving&platform=amap
```

### 3.4 距离/路线

```json
POST /api/v1/geo/distance
{
  "origins": [{"lat":39.9,"lng":116.4}],
  "destination": {"lat":39.91,"lng":116.41},
  "mode": "driving"
}
```

无 provider 时返回：

```json
{
  "distance_meters": 1400,
  "duration_seconds": 126,
  "source": "fallback"
}
```

---

## 4. 行政区划数据

- 内置数据：`internal/services/geo/data/china-area-data.json`
- 来源：`china-area-data@5.0.1`（MIT），原始数据为中华人民共和国行政区划。
- 层级：省（`*0000`）→ 市（`*00`）→ 区/县。
- 直辖市会出现「市辖区」市级节点，前端可直接级联。
- 如后续需要街道/乡镇，可扩展数据文件或接业务表 DISTINCT。

---

## 5. 已知限制

1. 默认 `none` 时没有 POI/地理编码；只能按行政区划 + 地址文本筛选/导航。
2. 高德坐标默认 GCJ02；跨坐标系（WGS84）需要转换后再存。
3. 直线距离不是实际路线距离；前端需显示 `source=fallback`。
4. 行政区划数据为离线快照，区划调整后需要更新 JSON。
5. 缓存为进程内 TTL；多实例部署时各实例独立，后续可切 Redis。

---

## 6. 测试

```bash
go test -short ./internal/services/geo/ ./internal/modules/geo/
```

覆盖：行政区划级联、导航链接（地址/坐标）、距离降级、高德响应解析、错误状态、缓存。
