# 个人健康管理独立业务模块（2026-12-22）

> 范围：前端将原「资产管理 → 个人健康」Tab 独立为业务模块 `/modules/zzz/wellness`，前端完成模块化页面与侧边栏入口；后端 `zzz/wellness` 原本已为独立顶层模块（`/api/v1/zzz-wellness`），本次保持 API/权限/MCP 动作不变，仅同步财务健康跳转路径并重启本地服务。
> 本地已部署可访问；生产待部署前端与后端小改后回归。

## 1. 目标与问题

- 原个人健康仅是资产管理「规划与健康」下的一个 Tab，入口不独立，页面缺少模块级概览、档案搜索、跨子页签档案切换等独立模块体验。
- 个人健康属于长期规划与健康风险假设域，与资产账务边界不同，应作为业务模块独立入口，同时保留与退休规划、财务健康、资产适配器的只读联动。

## 2. 模块落位

### 2.1 后端

- `zzz/wellness` 保持独立顶层模块注册（`modules.Register(wellness.NewModule())`），路由前缀 `/api/v1/zzz-wellness`（profiles / budgets / scenarios CRUD + retirement-suggestions）。
- 权限 `wellness.read/create/update/delete`、owner + 财务主体隔离、审计、固定精度金额、数据质量、14 个 MCP 动作与 Swagger 文档保持不变。
- `zzz/asset/wellness_adapter.go` 继续以可选的 `HealthRetirementRiskProvider` 只读消费 wellness 摘要，不构成反向依赖或双轨接口。
- `zzz/financehealth/wellness_checks.go` 3 个 wellness finding 的 `navigate_to` 从 `/asset?tab=wellness` 改为 `/wellness`（前端路由映射到独立模块）。

### 2.2 前端

- 新增独立页面 `Go-Frontend-Core/src/views/modules/zzz/wellness/index.vue`（原 `asset/components/WellnessTab.vue` 已删除，无保留副本）。
- 路由：`/modules/zzz/wellness`，页面 `meta.title = 个人健康`；`/wellness` 重定向到新模块；旧 `/modules/zzz/asset?tab=wellness&sub=<tab>` 与 `/asset?tab=wellness&sub=<tab>` 由路由守卫重定向到 `/modules/zzz/wellness?tab=<tab>`。
- 侧边栏：`业务模块` 分组新增「个人健康」入口（`/modules/zzz/wellness`），`CONFIG_VERSION` 由 12 升级到 13，旧侧边栏配置自动迁移。
- 资产管理：移除「个人健康」Tab、组件引用与 `embeddedTabs` 项；规划组更名为「规划与退休」。
- 页面结构：
  - 模块头部：标题、说明、只读标签、新建档案（仅档案页签）、刷新。
  - 安全边界提示：仅规划假设/预算建议，不构成临床诊断/治疗建议，不保存病历影像，不自动写入退休方案。
  - 4 个概览卡片：健康档案数、当前档案年龄/性别、当前档案医疗/长期照护月预算与质量/基准日、健康寿命情景启用数/默认情景。
  - 4 个子页签（`?tab=profiles|budgets|scenarios|suggestions`，刷新/深链保持，兼容旧 `?sub=`）：健康档案 / 预算假设 / 健康寿命情景 / 退休事件建议。
  - 档案页签支持关键词搜索（现有 list API `keyword`）；非档案页签顶部显示当前档案摘要与切换下拉。
  - 退休事件建议支持选择起始月（`start_month`）重新读取只读建议，提供前往退休规划资产与事件页签的手工采用入口。
  - 保留全部 CRUD 弹窗与 viewer 只读隐藏写按钮逻辑；原「查看明细」自动切换预算假设并加载明细。
- 联动入口：
  - 财务健康页面 `navigateMap` 将 `/asset?tab=wellness`、`/wellness`、`/modules/zzz/wellness` 映射到 `/modules/zzz/wellness`。
  - 退休规划健康建议弹窗空态提供「个人健康模块」直达链接。

## 3. 本地部署与验证

- 本地环境：后端 `http://127.0.0.1:29090`（已重新构建 `.tmp/server.exe` 并重启）、前端 `http://127.0.0.1:3000`（Vite 热更新）。
- 前端：`npm run typecheck` 通过；`npm run build` 通过（1646 modules，17.43s）。
- 后端：`go build ./...` 通过；`go test -short ./zzz/financehealth ./zzz/wellness` 通过；`go test -run TestFinanceHealthWellnessCheckersPostgres ./zzz/financehealth` 通过（带本地 PG）。
- 本地页面验证（`http://127.0.0.1:3000/modules/zzz/wellness`，`uat_admin`）：
  - 侧边栏出现「个人健康」独立入口；资产页「个人健康」Tab 已移除，分组为「规划与退休」。
  - 使用 `UATPROD-WELLNESS-LOCAL-*` 预览数据创建档案/预算/情景并读取退休建议（2 条事件 + 3 条警告），页面统计、4 个子页签、当前档案切换、明细表均正常，控制台错误 0。
  - `/wellness`、`/modules/zzz/asset?tab=wellness&sub=scenarios`、`/asset?tab=wellness&sub=budgets` 均重定向到 `/modules/zzz/wellness?tab=...`。
- 本地保留一条 `UATPROD-WELLNESS-LOCAL-*` 预览数据供查看，可在页面删除或使用 API 清理。

## 4. 生产待办

- 部署最新后端（`zzz/financehealth` navigate_to 改动，无新增迁移/路由）与前端（`/modules/zzz/wellness` 独立页面、侧边栏 v13）。
- 生产真实页面回归：侧边栏「个人健康」入口、4 个子页签与刷新/深链、档案/预算/情景 CRUD、viewer 只读、财务健康跳转、退休规划采用健康建议、390/1366/3840 布局。
- 生产写入验证仅使用 `UATPROD-` 前缀并通过 API 清理。
