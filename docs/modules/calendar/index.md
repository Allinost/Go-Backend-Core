# 基础日历（calendar）

> 代码：`internal/services/calendar`（无状态服务） + `internal/modules/calendar`（HTTP/MCP 入口）
> 路由：`/api/v1/calendar`
> 内置数据：2025、2026、2027 年中国国务院办公厅法定节假日与调休上班安排
> 迁移：无（节假日数据随代码内置，不建表、不依赖数据库）

## 1. 定位

- 作为平台基础能力，为美食优惠规则、请假/值班、提醒路由、退休规划展示等提供统一的中国大陆节假日/调休/工作日判定，避免各业务模块自行维护日期表。
- 当前为只读查询：单日、整月、日期范围、节假日区间、元信息；支持 MCP 只读动作。
- 未收录年份（如 2027 及以后）自动按“周一至周五为工作日、周六周日为周末、无法定节假日”兜底，并在响应中返回 `supported=false`、`source=weekday_fallback`，便于调用方提示数据需年度更新。

## 2. 日期语义

| 字段 | 说明 |
|---|---|
| `date` | `YYYY-MM-DD` |
| `weekday` | `1`=周一 … `7`=周日 |
| `day_type` | `workday` 普通工作日 / `adjusted_workday` 调休上班日 / `weekend` 普通周末 / `holiday` 法定节假日 |
| `is_workday` | 实际工作日：普通工作日 + 调休上班日；法定节假日为 `false` |
| `is_weekend` | 自然周六/周日（调休上班的周六仍为 `true`，节假日落在周末也为 `true`） |
| `is_holiday` | 是否法定节假日 |
| `is_adjusted_workday` | 是否调休上班日（周末补班） |
| `holiday_name` | 节假日名称或调休说明（如 `国庆节`、`春节调休上班`） |
| `supported` / `source` | 该年份是否有内置数据及数据来源标识 |

- 日期按传入时间本身的年月日比较，不做时区偏移；建议调用方使用本地日期或 `YYYY-MM-DD` 字符串接口。
- 业务规则可将 `workday`、`weekend`、`holiday` 组合使用；语义由各业务模块明确声明。美食优惠规则的映射见 [美食管理](../food/index.md)。

## 3. HTTP API

前缀 `/api/v1/calendar`，需登录 BearerAuth（若 auth 模块未注册则跳过鉴权中间件，仅用于单测）。

| 方法 | 路径 | 参数 | 说明 |
|---|---|---|---|
| GET | `/day` | `date=YYYY-MM-DD` | 单日日历信息 |
| GET | `/month` | `year=2026&month=12` | 整月每天日历信息 |
| GET | `/range` | `from=YYYY-MM-DD&to=YYYY-MM-DD` | 日期范围（含首尾，最多 366 天） |
| GET | `/holidays` | `year=2026` | 该年法定节假日区间；未收录返回 `supported=false`、`items=[]` |
| GET | `/meta` | 无 | 数据源、内置支持年份、兜底规则、今日日历信息 |

参数错误返回统一参数错误（HTTP 400）；查询成功返回 `response.Response` 包装。Swagger 已包含 `/calendar/*` 全部路由。

## 4. 数据来源与维护

- 内置数据：`def2025`（2025 年放假安排）、`def2026`（国办发明电〔2025〕7 号，2026 年放假安排）、`def2027`（国办发明电〔2026〕10 号，2027 年放假安排）。
- 年度更新：新一年度放假安排发布后，在 `internal/services/calendar/calendar.go` 增加 `defYYYY` 并在 `NewChinaService` 中注册，同步补充测试与本文档。
- 不提供在线抓取，不依赖外部网络，确保离线/家庭服务器场景可用。

## 5. 美食优惠规则接入

`zzz/food/availability.go` 已接入 `calendar.Default()`：

- `day_scope=workday`：匹配 `IsWorkday`（含调休上班日，不含法定节假日）；
- `day_scope=weekend`：匹配自然周六/周日（`IsWeekend`）；
- `day_scope=holiday`：匹配法定节假日（`IsHoliday`），不再固定返回 `false`；
- 低价日历 `CalendarDay` 附加 `day_type`、`is_workday`、`is_holiday`、`holiday_name`，前端 `src/views/modules/zzz/food/index.vue` 对法定节假日显示名称标签、对调休上班日显示「调休上班」标签并区分卡片边框。

## 6. OpenClaw / MCP 动作

`internal/modules/calendar/integration_actions.go` 注册 5 个只读动作（`owner:read`，`mutating=false`）：

| 动作 | MCP 工具名 | 参数 | 说明 |
|---|---|---|---|
| `calendar.day` | `calendar_day` | `{date}` | 查询单日日历 |
| `calendar.month` | `calendar_month` | `{year, month}` | 查询整月日历 |
| `calendar.range` | `calendar_range` | `{from, to}` | 查询日期范围日历（最多 366 天） |
| `calendar.holidays` | `calendar_holidays` | `{year}` | 查询年度节假日区间 |
| `calendar.meta` | `calendar_meta` | 无 | 查询数据源、支持年份与今日日历 |

## 7. 测试

- 单元测试：`internal/services/calendar/calendar_test.go`（2026/2027 节假日/调休、普通工作日/周末、未收录年份兜底、月度/范围/节假日区间、参数校验）、`internal/modules/calendar/calendar_test.go`（HTTP handler、MCP 动作注册与调用）。
- 美食联动：`zzz/food/availability_test.go`（节假日规则、调休工作日、低价日历日历元数据）。
- 回归：`go test ./internal/services/calendar ./internal/modules/calendar ./zzz/food`、`go vet ./...`、`go build ./...`。
