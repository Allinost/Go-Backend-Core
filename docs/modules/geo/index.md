# 地图/导航基础服务（geo）

> 代码：`internal/services/geo`（能力层）+ `internal/modules/geo`（HTTP）
> 路由：`/api/v1/geo/*`
> 规划：[zzz-food-asset-v3-plan-2026-11-29.md](../../plans/zzz-food-asset-v3-plan-2026-11-29.md) §2.5
> 定位：自用、非商用；默认零地图 API 调用；行政区划筛选 + 外部导航跳转；高德可选。
> 故障排查：[troubleshooting.md](troubleshooting.md)
---

## 1. 设计原则

1. **默认 `provider=none`**：不请求外部地图服务，不产生费用。
2. **自部署 OSM 优先**：配置 `provider=osm` 后使用内网 Nominatim/OSRM/Overpass/Tiles，不依赖高德。
3. **行政区划离线字典**：内置中国省/市/区数据，支持级联筛选，不依赖网络。
4. **导航跳转不依赖 Key**：同时返回高德/百度/Apple/Google 链接，前端按平台选择。
5. **可选高德**：配置 `provider=amap` + `amap_key` 后启用；仅保留兼容。
6. **降级语义**：
   - OSRM/Nominatim 不可用：距离/路线回退 haversine；地理编码/POI 返回明确错误；
   - Overpass 不可用：POI 自动回退 Nominatim 文本搜索；
   - 导航：始终可用（地址或坐标外链）。

---

## 2. 配置

`config.yaml`：

```yaml
geo:
  provider: osm           # none / osm / amap（amap 仅兼容）
  default_city: ""
  timeout_seconds: 10
  cache_ttl_seconds: 300
  disable_fallback: false # 不推荐开启；true 时失败直接报错
  default_coordinate: "wgs84"
  osm_nominatim_url: "http://nominatim:8080"
  osm_osrm_url: "http://osrm-backend:5000"
  osm_overpass_url: "http://overpass-api/api/interpreter"
  osm_tile_url: "http://tile-server/tile/{z}/{x}/{y}.png"
  osm_user_agent: "go-backend-core-geo/1.0"
  osm_timeout_seconds: 15
```

环境变量：

```text
APP_GEO_PROVIDER=osm
APP_GEO_DEFAULT_CITY=
APP_GEO_TIMEOUT_SECONDS=10
APP_GEO_CACHE_TTL_SECONDS=300
APP_GEO_DISABLE_FALLBACK=false
APP_GEO_DEFAULT_COORDINATE=wgs84
APP_GEO_OSM_NOMINATIM_URL=http://nominatim:8080
APP_GEO_OSM_OSRM_URL=http://osrm-backend:5000
APP_GEO_OSM_OVERPASS_URL=http://overpass-api/api/interpreter
APP_GEO_OSM_TILE_URL=http://tile-server/tile/{z}/{x}/{y}.png
APP_GEO_OSM_USER_AGENT=go-backend-core-geo/1.0
APP_GEO_OSM_TIMEOUT_SECONDS=15
```

> 自部署 OSM 仅内网访问；Nominatim/Overpass 必须带可识别 User-Agent。OSRM 数据集只覆盖导入的 extract 区域，区域外坐标会吸附到最近道路。
>
> 生产 2026-12-30：`tile-server`（`overv/openstreetmap-tile-server:2.3.0`，容器名/DNS `tile-server`，`1panel-network`）已启动并验证 `/geo/tile-status` ready=true、瓦片返回 `image/png`。当前挂载 `region.osm.pbf`（河北 extract）与 `map_tile-db` 卷，覆盖河北/北京区域；范围外及 z0 为背景色，carto ocean/南极/低缩放边界为占位。容器限制 2 CPU / 4GiB 内存 / 512MiB shm，`restart=unless-stopped`；未创建 `planet-import-complete`，不参与增量更新。后续如需全国/全球底图需替换 PBF 重新导入。

---

## 3. API

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/geo/provider` | 当前 provider、缓存/降级配置、瓦片代理地址 |
| GET | `/api/v1/geo/tiles/:z/:x/:y.png` | 瓦片代理（免鉴权，浏览器直接加载） |
| GET | `/api/v1/geo/tile-status` | 探测瓦片上游是否就绪（z0/x0/y0） |
| GET | `/api/v1/geo/metrics` | 调用次数、缓存命中、降级、provider 错误等运行指标 |
| GET | `/api/v1/geo/audit?limit=` | 最近调用审计（provider/操作/状态/耗时/错误） |
| GET | `/api/v1/geo/regions?parent=` | 行政区划级联；空=省级；`86` 为根 |
| GET | `/api/v1/geo/geocode?address=&city=` | 地理编码（需 osm/amap provider） |
| GET | `/api/v1/geo/reverse?lat=&lng=` | 逆地理编码（需 osm/amap provider） |
| GET | `/api/v1/geo/poi/search?keyword=&city=&limit=` | POI 搜索（需 osm/amap provider） |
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

`origins` 最多 100 个，超出返回 400 参数错误；坐标必须合法。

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

## 7. 自部署 OSM 状态与运维

已接入：

- **OSRM**：`/nearest`、`/route`、`/table`，距离/路线可用。
- **Nominatim**：`/search`、`/reverse`，地理编码/逆地理编码可用。
- **Overpass**：POI 附近搜索；不可用时自动回退 Nominatim 文本搜索。
- **Tile**：`/geo/provider` 返回 `tile_url`，前端可选底图。

检查项：

1. `provider=osm` 且至少配置 Nominatim/OSRM 地址，否则降级。
2. OSRM 数据集只覆盖导入的 extract 区域；区域外坐标会吸附到最近道路。
3. Overpass/Tile 首次导入可能耗时较长；导入完成前端口不监听，POI 会走 Nominatim 兜底。
4. `overv/openstreetmap-tile-server` 的 `import` 是一次性导入命令；导入完成后应把 `command` 改为 `run`（或移除后使用默认 run），服务路径为 `/tile/{z}/{x}/{y}.png`。
5. OSRM 当前数据集只准备了一个 profile（通常为 car）；`walking`/`cycling` 仍可能返回驾车距离/时间，需要真实步行/骑行请单独准备数据集。
6. 仅内网访问，不发布公网端口；由 Go-Backend-Core 统一代理/鉴权。

### 7.1 审计与指标

- `GET /geo/metrics`：进程内计数（调用/缓存/降级/错误）。
- `GET /geo/audit`：`zzz_geo_audit` 最近记录，异步写入，不阻塞地图请求。
- 审计字段：provider、operation（geocode/reverse/poi/distance/route）、status（success/cache/fallback/error）、latency_ms、error、created_at。
- 数据保留策略由运维按需清理；后续可加定时清理任务。

### 7.2 瓦片代理

浏览器无法直接访问 Docker 内网 `tile-server`，因此：

- `/geo/provider` 返回代理地址 `/api/v1/geo/tiles/{z}/{x}/{y}`
- `GET /api/v1/geo/tiles/:z/:x/:y.png` 由后端转发到 `OSM_TILE_URL`
- 该路由免 JWT（`<img>` 无法带请求头），仅允许数字 `z/x/y`，并校验瓦片范围
- 仅透传上游 `image/*` Content-Type，响应体上限 2 MiB，否则返回 502
- 响应带 `Cache-Control: public, max-age=86400` 与 `X-Content-Type-Options: nosniff`
- Tile Server 未启动/未渲染时返回 404，前端显示「瓦片暂不可用」

### 7.3 前端
美食管理新增「地图」页（`src/views/modules/zzz/food/GeoView.vue`）：

- 省/市/区三级联动（离线行政区划）
- POI 搜索（Overpass 优先，Nominatim 兜底）
- 逆地理编码
- 高德/百度/Apple/Google 导航跳转
- 显示当前 provider、瓦片代理地址与调用/缓存/降级指标
- 选中 POI 后显示该位置 z13 瓦片预览
- 优惠列表支持「定位并排序」：浏览器定位 → OSRM 距离 → 按距离排序并显示距离

API 层：`src/api/geo.ts`，类型：`src/types/geo.ts`。

---

## 8. 测试

```bash
go test -short ./internal/services/geo/ ./internal/modules/geo/
```

覆盖：行政区划级联、导航链接（地址/坐标）、距离降级、高德响应解析、错误状态、缓存。
