# 财务域本地功能测试报告（2026-12-14）

> 关联计划：`docs/plans/finance-uat-test-plan-2026-12-14.md`
> 完整测试项目书：`docs/testing/finance-uat/README.md`
> 环境：本地后端 `http://localhost:29090`，前端 `http://127.0.0.1:3000`，开发库 `10.144.144.10:58432/GoBackendCoreDev`。

## 1. 结果概览

| 项目 | 结果 |
|---|---|
| 后端代码 | `feature-V3` @ `b092d81`（含本轮修复、新增需求、调度告警与权限接口） |
| 前端代码 | `feature-V3` @ `b3f0865` |
| NKUI 代码 | `main` @ `f5ecf4c` |
| 接口自动化检查 | 全量 160 项通过、0 失败、1 项按环境跳过（在 `c1ab664` 执行）；账单与行情改动另做专项测试 |
| 前端类型检查 | `vue-tsc --noEmit` 通过 |
| 前端生产构建 | `vite build` 通过 |
| 4K 界面 | 3840×2160、DPR=1；15 个资产 Tab + 15 个 IA 页面，共 31 页，页面级横向溢出 0、控制台错误 0 |
| 移动端界面 | 390×844；31 个页面页面级溢出 0、控制台错误 0；表格与 IA 导航按需内部横向滚动 |
| 行情备用源 | 东财失败时回退腾讯（沪深/港/美）；定投模拟 11 期、行情刷新成功 |
| 调度任务 | 4 个资产任务手动触发均 success；2026-12-16 00:05/00:20/00:40/00:50 自然触发全部 success；暂停/恢复生效 |
| 资产页 13 个 Tab | 均可打开，无控制台错误 |
| 数据库一致性 | 测试账户余额=分录合计；已过账凭证 `SUM(amount_cny)=0` |
| 迁移 | `_migrations` 020–031 全部应用；测试库全量迁移可重复执行（031=美食历史） |
| 测试数据清理 | 已清理 `UAT*`、`UAT4K*` 测试主体/账户/凭证/IA/保单/预算/规则/用户/API Key |

原跳过项 `GET /zzz-ia/analytics/dca-simulate` 已通过新增腾讯备用源恢复：贵州茅台 2026-01 起按月定投返回 11 期、投入 11000、期末 12615.50。

## 2. 本轮发现并修复的缺陷

| # | 问题 | 影响 | 修复 |
|---|---|---|---|
| 1 | 凭证列表 `GET /zzz-asset/journals` 不返回 `postings`，前端“分录”列全为 `-` | P0，凭证不可核对 | `ListJournals` 补加载分录，并增加回归测试 |
| 2 | 账户可被直接删除，即使已有分录/被资金链引用/为系统科目 | P0，账务与资金链断裂 | 删除前校验系统科目、分录、资金链引用，返回明确错误码 44028–44030 |
| 3 | 月度/年度账单只读旧 `ledger`，新复式凭证不进入账单，页面显示支出 0；且凭证分支未按父分类汇总 | P1，账单与报表错误 | 账单同时汇总凭证与旧流水，并统一做父分类汇总；回归测试验证 100 凭证 + 30 旧流水 = 130，父分类 130 |
| 4 | 分类被凭证、预算、规则引用后仍可删除 | P1，分类引用悬空 | `CountCategoryRefs` 覆盖凭证/分录/预算/规则，删除时拒绝 |
| 5 | 已存在的 `viewer` 角色只含其他模块权限，资产只读全部 403 | P1，只读成员无法查看 | `SeedPermissions` 对已存在角色补齐缺失权限，保留其他模块授权 |
| 6 | IA JSON 对账单重复导入未查重（时区导致当日窗口错位） | P1，重复记账 | `TxTupleExists` 改为按时间参数做 `date_trunc` 比较 |
| 7 | 对账单 `shares/price/fee` 等非数字被静默当作 0 导入 | P1，脏数据入账 | 数字字段严格校验，错误返回“第 N 行 + 字段原因” |
| 8 | USD/CNY 保险缴费对话框默认选中“期初余额科目”，且包含系统科目 | P2，易错缴 | 默认按保费币种选择资产账户，过滤系统科目与期初科目 |
| 9 | 系统科目在账户 Tab 仍显示“编辑/删除” | P2，误操作 | 系统科目显示“系统科目”，隐藏操作按钮 |
| 10 | IA 对账单上传缺少 multipart 头，浏览器 400 | P1，导入不可用 | 上传请求显式设置 `multipart/form-data` |
| 11 | 前端 `OverviewTab` 存在隐式 `any` 类型错误 | P2，类型检查失败 | 补充类型标注 |
| 12 | 东财行情 EOF/熔断导致报价刷新、定投模拟失败 | P1，IA 行情不可用 | 新增腾讯实时行情与日 K 备用源，独立断路器；实测定投 11 期与报价刷新成功 |
| 13 | IA 移动端内容区宽于视口，表格/筛选被裁切 | P2，移动端不可用 | `ia-page__content` 增加 `overflow-x:auto`，390×844 下可横向滚动 |
| 14 | 生产 `zzz-ia/*` 与 `/scheduler/*` 未登录即可访问 | P0 安全，暴露券商账户/持仓/任务配置 | `15fe0f1` 强制登录；生产已复测 401 |
| 15 | 生产期初凭证与账户余额不一致 | P0 数据不一致，对账差 2000，总览漏计银行 2000 | 已在生产按方案 B 清理期初凭证并把两账户余额归 0；对账差异 0 |
| 16 | 生产调度任务不执行 | P1 定时任务失效 | 根因：asynq worker 未声明消费 `scheduler:tasks` 队列；`ff23c96` 修复，生产已部署，2026-12-16 四个定时任务自然触发 success |
| 17 | 生产前端新建主体失败（400 父主体非法） | P1 前端不可用 | 前端提交 `parent_id=0`，后端未按根主体处理；`a432083` 修复并加回归测试，生产已部署 |
| 18 | NKUI 下拉框箭头方向错误、展开方向相反，选项字号小于触发器 | P2 展示缺陷 | 箭头改为向下/展开向上旋转，选项字号按 size 与触发器一致（`f5ecf4c`） |
| 19 | 弹窗内下拉面板被 body `overflow` 裁切并撑出滚动条；Esc 直接关闭弹窗 | P1 弹窗不可用 | Select 下拉 Teleport 到 body + fixed 定位、视口约束、自动上翻、z-index 1050；Esc 先收起下拉（`f5ecf4c`） |
| 20 | 资产弹窗字段只有 placeholder，预选值导致字段含义丢失；底部只有“保存”无“取消” | P1 表单不可用 | 全部资产弹窗字段补 label；统一默认 footer `取消(outline) + 保存(solid)` 与 loading（`7dcb0e5`） |
| 21 | IA 弹窗取消与保存均为实心主按钮，按钮层级不清 | P2 展示缺陷 | 统一使用 NkDialog 默认 footer，取消为 outline、保存/创建为 solid（`7dcb0e5`） |
| 22 | 1366×768 下账户/保单等弹窗内容滚动；保单表单过长 | P2 弹窗滚动条 | 短屏紧凑间距 + 保单宽屏 3 列；资产 8 类弹窗在 1366×768/4K 均无 body 滚动条（`f5ecf4c`、`7dcb0e5`） |
| 23 | 移动端弹窗底部抽屉未贴边，左右被 overlay padding 压缩 | P2 移动端展示 | 全局样式改为 edge-to-edge bottom sheet，footer 适配 safe-area（`7dcb0e5`） |
| 24 | 弹窗 body 滚动条粗、FormItem 顶标签 30px 行高浪费空间 | P3 展示缺陷 | NKUI 细滚动条、`min-height:0`、`overflow-x:hidden`；标签行高紧凑（`f5ecf4c`） |
| 25 | 资金流水/定投计划分页对象被当作数组 | P1 页面脚本错误 | 兼容 `items` 分页结构（`45dd78e`） |
| 26 | 交易复盘仍读取旧字段，统计和明细为空 | P1 页面不可用 | 对齐 `assets + summary` 并重做复盘表（`45dd78e`） |
| 27 | 收益率字段 `period_* / modified_dietz` 与后端不一致 | P1 数据不显示 | 对齐 `start_date/end_date/money_weighted`（`45dd78e`） |
| 28 | 费用报告年度行字段 `standalone` 错误 | P2 数据为空 | 改为 `standalone_fees`（`45dd78e`） |
| 29 | 汇率自定义区间开始晚于结束无提示 | P3 体验 | 增加校验提示与自定义区间按钮（`45dd78e`） |
| 30 | 独立费用列表分页对象被当作数组 | P1 子页签脚本错误 | 兼容 `items` 分页结构（`4832d39`） |
| 31 | 美食优惠今日推荐/低价日历在 UTC+8 下为空 | P1 推荐/日历不可用 | PostgreSQL DATE 比较改为年月日序数，忽略时区（`04f1df5`） |
| 32 | 储值操作弹窗缺少字段标签/取消按钮/loading，付款来源含费用科目 | P2 展示与易用性 | 统一 NkDialog footer、补 label、过滤费用/收入/期初科目（`da41417`） |
| 33 | API Key `expires_in` 非法值静默变成永久 Key | P1 安全风险 | 显式解析 `never`/正时长，空串和非法值 400；新增回归测试（`ef4a9ac`） |
| 34 | ShopChecker 创建页移动端半宽字段超出视口 | P2 移动端溢出 | 640px 以下单列布局（`8b1483f`） |

## 3. 重点验证项

- 主体树：成环拒绝、有子主体不可删除、成员/角色弹窗可用。
- 账户：6 字段（主体、归属、计入统计、共享范围、资金链、账单币种）创建/更新/回读正确；资金链成环拒绝；父账户被引用不可删除；系统科目只读。
- 复式记账：不平衡拒绝、缺汇率拒绝、跨币种 `amount_cny` 平衡、`external_id` 幂等、转账、退款、回收站删除/恢复、双日期、对账无差异。
- 账单：复式凭证与旧流水合并汇总；父分类汇总；无数据时为 0。
- 规则：`dry_run` 命中、`auto` 规则手动应用到已有凭证并写入分类。
- 预算：非法 `period_key/period_type` 拒绝、超支与使用率、主体隔离。
- 保险：附件保存/清空、期次生成、CNY/USD 缴费、重复缴费拒绝、USD 缴费 `amount_cny` 平衡。
- 报表：年度 12 个月、空年度为 0、主体过滤、税务 CSV BOM/中文表头/内容。
- IA：账户/标的/交易/持仓/现金流水/费用 CRUD，确认与删除后持仓回滚，JSON/CSV/GBK/XLSX 导入，旧版 XLS 提示另存，分析接口，东财失败时腾讯行情回退。
- MCP：`initialize`、`tools/list`（69 个工具，含资产/IA）、`asset.fx.sync`、`asset.journal.create`、错误参数、1MB 限制、`owner:read`/`owner:write` 权限隔离。
- 鉴权：viewer 只读、写操作 403、非成员访问主体账户 403、成员可读；editor 成员可写、不可删除。
- 空数据：总览/账单/年报/对账均返回 0，不报错。

## 3.1 第二轮补充测试

### 4K 界面

- 方法：本机显示器 3840×2160（150% 缩放），用 Chrome Headless + CDP `Emulation.setDeviceMetricsOverride` 固定 `3840×2160, deviceScaleFactor=1`。
- 范围：资产 13 个 Tab、IA 账户/持仓/导入/总览，共 17 个页面；同时覆盖空数据与含主体/账户/凭证/预算/保单/IA 持仓的数据场景。
- 结果：每页 `document.scrollWidth = 3840`，页面级横向溢出 0，控制台错误 0；截图见本机 `.tmp/ui4k-final/`。
- 移动端：390×844 下 18 个页面 `docWidth=390`、页面级溢出 0、控制台错误 0；IA 账户/持仓内容区改为横向滚动，表格不再被裁切。
- 可复现脚本：`docs/testing/finance-uat/scripts/ui_4k_test.js`。
- 观察：4K 下表格、卡片、图表均正常；保险操作列三个按钮间距偏紧，属于样式优化项，不影响功能。

### 10.144.144.10 / 10.144.144.14 连通性

- `.10`：仅 `80`（OpenResty 默认站点，`/api` 404）、`58432`（PostgreSQL）、`8408`（OpenResty，证书 `1c.hailong.site`，当前服务 OpenClaw Control）开放；`22/443/3000/8080/29090/29092/58379` 均超时。
- `.14`：`80`（Go 404 服务）、`29092`（后端 Swagger，文档 host 为 `localhost:29090`）、`3000`（browserless）、`8408`（TLS 握手 internal error）、`8088`（nginx）开放；`29090` 主 API、`22`、`58432`、`58379` 均超时。
- 域名：`api.hailong.site` NXDOMAIN；`nas.hailong.site` 解析到 `192.168.1.57`，本机不可达；`et.hailong.site` 解析到 `.14`，`8408` TLS 握手失败；`allinist.hailong.site` 仅 IPv6，连接超时。
- 数据库：`GoBackendCoreDatabase` 存在但 **0 张表**；`pg_stat_activity` 无业务后端连接。
- 结论：`.14` 上后端进程/容器可能已启动（Swagger 可访问），但主 API `29090` 未对外发布或未监听；`.10` 未部署应用、生产库未迁移，`8408` 反代证书/配置异常。需要主机 1Panel/Docker 或 SSH 控制台修复端口发布与反代。

### 行情备用源

- 现有来源：东财实时行情/K 线、天天基金净值/估值；东财接口本机多次 EOF/熔断。
- 新增腾讯证券备用源：`qt.gtimg.cn` 实时行情、`web.ifzq.gtimg.cn` 日 K；支持沪深股票/ETF、港股、美股，GBK 名称解码，独立断路器，避免东财熔断影响备用源。
- 实测：`600519` 实时价 1539.80、日 K 228 根；东财失败后定投模拟成功（11 期）；报价刷新 `updated=1`、`failed=0`；`usAAPL` 实时价 338.65 可用，但腾讯美股日 K 仅少量近端数据，定投模拟提示“分析数据不足”。
- 新浪实时行情与日 K 也实测可达，暂未集成，可作为第三来源候选；场外基金仍仅天天基金。

### 调度任务

- 手动触发任务 `asset_daily_snapshot`、`asset_fx_sync`、`asset_journal_purge`、`asset_reminder_scan`，日志均为 `success`，时间 2026-12-14 17:10–17:11。
- 快照生成成功；汇率状态 8 个币种；任务暂停后状态 `paused`，恢复后 `active`。
- 说明：本地未等到 00:05/00:20 的自然触发点，已用管理端 `POST /scheduler/tasks/:id/run` 在可测试时间完成执行验证。

### 提醒场景

- 信用卡账单日（12-14）、还款日（12-16）、预算超支、保险期次到期（12-17）四类提醒均成功生成。
- 保险提醒依赖缴费期次：仅设置保单 `next_payment_date` 不生成，生成 premium 后扫描 `created=1`。
- 重复扫描返回 `skipped=3/4`，不重复生成；标记已读接口返回成功。

### 回收站清理

- 创建凭证并删除到回收站，将其 `purge_after` 改为过期后调用 `POST /zzz-asset/journals/trash/purge`，返回 `purged=1`，回收站不再显示该条。

### 汇率过期提示

- 将 USD 汇率日期改为 3 天前，状态接口返回 `stale=true, age_hours=81.4`，前端显示“汇率已过期：USD 81.4h”。
- 手动同步后 8 个币种恢复为 2026-12-14，过期提示消失。

### 权限视图

- 使用 `viewer` 用户登录，资产页可正常打开、只读数据可见。
- 点击“新建账户”由后端返回 403，前端提示“权限不足”，弹窗保留；符合计划中“403 提示”路径。
- 观察：`新建账户/编辑/删除/同步汇率` 等按钮对 viewer 仍显示，建议后续按权限隐藏或禁用，属于体验优化。

### 生产入口 go.hailong.site（2026-12-15）

- 前端：`https://go.hailong.site:8408/` → 200（Go Admin），资源可加载。
- API：`https://go.hailong.site:8408/api/v1/health/health` → 200；PostgreSQL/Redis/RustFS 均 `up`，uptime 35h+，版本 `release-v0.1.0`。
- 证书：`CN=go.hailong.site`，Let's Encrypt，校验通过。
- `/api`、`/api/` 返回 404 正常：`/api` 是反代前缀，接口在 `/api/v1/...`。
- 资产接口未登录返回 401；本地测试账号 `uat_admin` 在生产不存在，登录返回 401，业务页面需生产账号。
- **安全缺陷**：`/api/v1/zzz-ia/accounts`、`/positions`、`/api/v1/scheduler/tasks` 未登录返回 200，暴露“中金公司/渤海证券”等真实账户与任务配置；已提交 `15fe0f1` 强制登录，本地未登录 401、登录后 200，待部署生产。
- Swagger 未暴露，`/swagger/*` 返回前端 SPA。
- 结论：入口与健康检查正常可用；当前生产为旧版本 `release-v0.1.0`，需部署最新后端与前端，并用生产账号复测业务。

### 生产复测（2026-12-15 15:00，已部署最新后端/前端）

- 后端 14:59:03 重启，前端资源更新为 `index-BywZYZro.js`；未登录访问 IA/调度/资产均返回 401，鉴权修复已生效。
- 使用 `goodser-integration`（生产 roles=["admin"]）登录成功，完成只读检查：资产 6 个账户、1 张期初凭证、汇率 8 币种新鲜（7.4h）、报表年度/归档、IA 2 个券商账户（中金/渤海）、分析接口、调度任务列表均 200。
- **缺陷 15（P0 数据不一致）**：期初凭证 2027-01-01：中国银行 +2000、期初余额科目 -2000，但两账户 balance 均为 0；对账返回 2 条差异（±2000），总览仅统计 50 元储值资产，漏计 2000 元银行余额。
- **缺陷 16（P1 调度未执行）**：asset_daily_snapshot 最后成功日志为 2026-12-01 08:05；asset_fx_sync/journal_purge/reminder_scan 创建于 12-03 且日志为 0；IA 维护日志停在 12-01 10:44。任务与 handler 均已注册且 active，需检查生产 scheduler 配置/循环并手动触发验证。
- 未做生产写操作；待确认是否允许触发任务与修复期初余额差异。

### 生产授权写测试（2026-12-15 15:30）

- 方案 B：`DELETE /zzz-asset/journals/1` 将占位期初凭证移入回收站；随后把中国银行、期初余额科目余额重置为 0。对账差异从 2 条降为 0，总览仍为 50，回收站保留 1 条审计记录。
- 调度：手动触发资产任务返回成功，但 12 秒后无新日志；定位为 asynq worker 配置未声明消费 `scheduler:tasks` 队列（默认只消费 `default`），已修复 `ff23c96`，待部署验证。
- 写测试：使用 `UATPROD-` 前缀完成主体/账户/分类/预算/规则/保单/IA 账户/IA 标的创建、更新、删除共 22 项全部通过，清理后残留 0。

### 生产前端联调（2026-12-15 15:40–16:00）

- 登录页表单登录成功（`goodser-integration`），跳转仪表盘正常。
- 资产页 15 个 Tab（生产为 储值/续费/固定资产 拆分版）与 IA 22 个功能页全部加载，无控制台错误、无 4xx/5xx 请求。
- 4K `3840×2160` 与移动端 `390×844` 各 20 个页面：页面级横向溢出 0、控制台错误 0。
- 前端表单实测：新建/删除账户、预算、规则、保单、IA 账户（含主体选择）全部通过；新建主体失败，原因 `parent_id=0` 被后端判为非法父主体，已由 `a432083` 修复，待部署。
- 数据清理：所有 `UATPROD-UI-*` 已删除；原测试分类已更名为“测试储值分类 / 测试储值分类-2”。
- 注意：生产前端为 15 Tab 拆分版本，与本地 `feature-V3` 的 13 Tab 版本不一致，需确认生产前端构建来源。

### 3.2 弹窗显示缺陷专项检查与修复（2026-12-15 16:00–17:00）

检查范围：资产模块 8 类表单弹窗（主体/账户/条目/流水/预算/规则/保险/退休）、成员/缴费列表弹窗，IA 模块 12 个弹窗，以及 NKUI `Dialog` / `Select` / `Input` / `Textarea` / `FormItem`。

| # | 检查项 | 缺陷 | 修复 |
|---|---|---|---|
| 1 | 下拉箭头 | 闭合显示左箭头 `<`，展开才向下，方向反了 | NKUI Select 闭合向下、展开向上旋转 |
| 2 | 下拉面板定位 | 绝对定位在 `.nk-dialog__body` 内，被弹窗 `overflow:auto` 裁切，并撑出弹窗滚动条 | Teleport 到 body + `position:fixed`，按视口约束宽度/高度、自动上翻、z-index 1050 |
| 3 | 弹窗内 Esc | 下拉展开时按 Esc 关闭整个弹窗 | Select 监听 Esc 先收下拉；Dialog 检测本弹窗内展开的下拉时不关闭 |
| 4 | 下拉可读性 | 选项字号 12px 小于触发器 14px；无 label 能力 | 按 size 同步选项字号/内边距；NkSelect 增加 `label` prop |
| 5 | 弹窗按钮管理 | 资产弹窗 footer 只有保存；IA 弹窗取消按钮与保存同为实心蓝色 | 统一 NkDialog 默认 footer：取消 outline + 确认/保存 solid；表单弹窗统一 `confirm-text` + `@confirm` + loading；成员/缴费/配比偏差弹窗 footer 提供“关闭” |
| 6 | 字段标签 | 资产弹窗仅 placeholder，账户/主体等预选默认值后看到“0/自有/私有/不关联”无法识别字段 | 资产 8 类弹窗全部字段补齐 label，必填/占位语义统一 |
| 7 | 弹窗滚动条 | 1366×768 下账户弹窗 body 524/602 滚动，保单 524/770 滚动 | 短屏紧凑间距；保单 760px + 宽屏 3 列；1366×768 与 4K 下 8 类资产弹窗均无 body 滚动条 |
| 8 | 大屏适配 | 保单 16 个字段 2 列过高；弹窗宽度固定偏窄 | 保单/账户等按内容调整宽度，宽屏保单 3 列 |
| 9 | 小屏适配 | 全局底部抽屉样式 `width:100vw` 被 overlay padding 挤压，左右留 12px；footer 未贴底 | `global.scss` 改为 edge-to-edge bottom sheet（overlay padding 0、width 100%、safe-area）；移动端 footer 按钮等宽 |
| 10 | 滚动条样式 | body 默认滚动条粗，FormItem 顶标签行高 30px | NKUI 细滚动条、`overflow-x:hidden`、`min-height:0`；顶标签行高 1.4 |

验证结果：

- NKUI `npm run typecheck`、`npm run build` 通过；前端 `npm run build` 通过。
- 本地 `1366×768` / `3840×2160` / `390×844` 三档对 8 类资产弹窗 + IA 账户弹窗检查：底部按钮可见、标签齐全、下拉面板在 body 且始终在视口内、打开下拉不增加弹窗 body 滚动高度、Esc 只收下拉不关弹窗、取消关闭弹窗、控制台错误 0。
- 桌面 `1366×768` 和 `4K` 下 8 类资产弹窗均无 body 滚动条；移动端账户/保单长表单仅 body 内部滚动，头尾固定、底部按钮固定可见；退休方案移动端由 644/651 优化为 635/635 无滚动。
- 本地 4K 与移动端全页回归：18 个页面通过，页面级横向溢出 0、控制台错误 0。
- 本地前端通过代理连接生产 API 实际新建并删除 `UATPROD-UI-DLG-1` 账户成功；复查生产 `UATPROD-` 前缀残留为 0。
- 待部署：生产需使用 NKUI `f5ecf4c` + 前端 `7dcb0e5` 重新构建；另需确认生产 15 Tab 前端来源与本地 13 Tab 分支的差异。

### 3.3 投资分析页面体验优化（2026-12-15 17:00–17:40）

#### 导航与页签整理

- 左侧导航由 22 项精简为 15 项：
  - 分析报告：`风险指标 / 收益曲线 / 收益率 / 交易复盘 / 分红报告 / 费用报告` 合并为 `收益与风险`、`交易与费用` 两个入口，内部使用分段页签切换。
  - 交易与流水：`资金流水 + 独立费用` 合并为 `资金与费用`。
  - 工具：`个股筛选 + 指数分析` 合并为 `选股与指数`；`数据导入 + 任务触发` 合并为 `数据与任务`。
- 旧链接保持可用：`?tab=risk`、`equity-curve`、`returns`、`trades-review`、`dividends`、`fees-report`、`cash-flows`、`fees`、`screen`、`index-analysis`、`import`、`tasks` 自动映射到新页面和子页签。
- 桌面导航增加分组、选中态左侧高亮和更紧凑的卡片式样式；移动端导航改为单行横向滚动，不再占据大半屏。

#### 汇率页

- 新增币种对卡片：最新汇率、日变动、最新日期、来源、近 30 个数据点迷你走势。
- 新增汇率趋势折线图：支持近 7 天 / 近 30 天 / 近 90 天 / 近 1 年 / 全部，以及自定义起止日期。
- 增加区间统计：最新汇率、区间涨跌、区间最高/最低、数据点数量。
- 历史记录表统一为日期、汇率、较前一日、来源，并支持自动/手工来源标识。
- 折线图支持鼠标悬停显示日期、汇率和当日变动；数据为空时展示明确空状态。

#### 收益与风险

- `收益曲线` 从占位文案升级为真实 SVG 折线图：组合与基准按起点 100 归一化对比，支持账户、基准、日期区间、图例、悬停提示。
- 增加最新资产、累计盈亏、持仓成本、基准数据点等 KPI。
- 基准指数依赖外部行情（实测 CSI300 约 8.7s），改为先加载组合曲线，再后台加载基准并显示“基准加载中…”，避免整页长时间空白。
- `风险指标` 日期统一显示为 `YYYY-MM-DD`，无持仓分布时显示空状态文案。

#### 总览与持仓

- 资产总览重构为“总资产 / 持仓市值 / 总盈亏 / 现金余额”主卡片 + 成本、已实现、分红、利息、费用税费指标 + 账户分布 + 币种分布。
- 持仓列表增加持仓数量、持仓市值、浮动盈亏、盈利/亏损数量汇总卡片。
- 移动端筛选控件、日期范围选择器、汇率工具栏改为自适应换行/网格，避免日期与按钮溢出。

#### 验证

- 前端 `npm run typecheck`、`npm run build` 通过。
- 本地 4K `3840×2160` 与移动端 `390×844` 全页回归：29 个页面，页面级横向溢出 0、控制台错误 0。
- 汇率页区间切换实测：近7天 1 个点、近30天 2 个点、近90天 3 个点、近1年/全部 4 个点，图表和表格同步更新。
- 收益曲线使用模拟数据实测：组合 + 沪深300 双序列、归一化、悬停 tooltip 均正常。
- 旧链接 `?tab=risk`、`?tab=dividends` 等映射验证通过，导航高亮与实际页面一致。
- 待部署：前端需重新构建部署 `45dd78e`；生产前端 15 Tab 资产页与本地 13 Tab 分支差异仍需确认。

### 3.4 列表页与接口字段回归（2026-12-15 17:30–17:55）

继续用本地前端代理生产只读 API 逐页检查，发现并修复：

| # | 页面/接口 | 问题 | 修复 |
|---|---|---|---|
| 1 | 资金流水 / 定投计划 | `listCashFlows`、`listDcaPlans` 返回 `{items,total}` 分页对象，前端按数组赋值，新增汇总卡片后触发 `flows.value.filter is not a function` | 兼容数组与 `items` 分页结构 |
| 2 | 交易复盘 | 前端仍按旧的 `total_trades/win_trades/items` 结构读取；后端实际返回 `assets[] + summary`，导致统计全空、明细表为空 | 更新类型与页面：汇总加仓/减持、胜率、盈亏比、已实现盈亏；拆分减持复盘与加仓复盘表 |
| 3 | 收益率 | 后端字段为 `start_date/end_date/money_weighted`，前端使用 `period_start/period_end/modified_dietz`，日期和资金加权收益显示为空 | 对齐字段并补充期初/期末、净流入、提示说明 |
| 4 | 费用报告 | 年度行字段为 `standalone_fees`，前端读取 `standalone`，独立费用列为空 | 修正字段 |
| 5 | 账户/标的/流水/费用/预算目标/定投/告警 | 主表无容器，视觉层级弱；移动端筛选控件横向溢出 | 增加统一 `.ia-data-panel` 表格容器与列表汇总卡片；筛选控件设置固定宽度并允许换行，移动端全宽/双列日期 |
| 6 | 汇率自定义区间 | 开始日期晚于结束日期时静默显示空数据 | 增加“开始日期不能晚于结束日期”提示，新增“自定义”区间按钮高亮 |
| 7 | 独立费用子页签 | `listFees` 返回分页对象，`feeStats` 调用 `fees.value.reduce` 会抛错 | 兼容 `items` 分页结构，子页签与汇总卡片正常 |

验证结果：

- 前端 `npm run typecheck`、`npm run build` 通过。
- 15 个 IA 页面逐页检查：控制台错误 0，移动端内容区横向溢出 0；账户/标的/资金费用等长表在面板内部滚动。
- 4K `3840×2160` 与移动端 `390×844` 全页回归：29 个页面，页面级横向溢出 0、控制台错误 0。
- 生产只读接口实测：账户 2、交易复盘 summary 均为 0、收益率字段、汇率 8 条记录、费用报告字段均正常解析。
- 本轮仅执行只读检查，未写入生产数据。

### 3.5 历史清单复核与生产调度确认（2026-12-15 18:00）

已逐项阅读并复核 `docs/testing/finance-uat/README.md` 用例矩阵与 `docs/plans/finance-uat-test-plan-2026-12-14.md` 基线清单：

- 已更新基线：
  - 本地后端/前端/NKUI 版本匹配
  - 迁移 027、汇率新鲜度、管理员/editor/viewer/API Key 可用
  - 生产健康检查通过
- 继续保持未完成：
  - 自然调度 00:05/00:20/00:40/00:50 仍需跨过下一个时间点观察
  - 真实券商对账单（同花顺/渤海/中金）未测
  - 汇率三源全部失败、任务失败/重试告警、真实附件文件引用、SQL/XSS 专项扫描
  - 生产备份/恢复演练

新增生产调度验证：

- `GET /scheduler/tasks`：7 个任务 active；4 个资产任务均有历史 success 日志。
- 手动触发 `asset_fx_sync`：接口返回“任务已触发”。
- 6 秒后再次查询日志：新增 `asset_fx_sync` success 记录，开始时间 `2026-12-15T18:05:29.754365+08:00`，结束时间 `18:05:36.421073+08:00`。
- 说明生产 asynq worker 已消费 `scheduler:tasks` 队列，`ff23c96` 修复已生效；自然定时触发仍待 00:20 观察点确认。
- 生产健康：`release-v0.1.0`，uptime 约 2h25m，PostgreSQL/Redis/RustFS 均 up。

新增前端回归：

- IA 合并页 12 个内部子页签逐项打开，控制台错误 0。
- 独立费用子页签修复分页字段后，汇总与列表正常。
- 前端 `npm run typecheck`、`npm run build` 通过。
- 4K 与移动端 29 页回归：页面级横向溢出 0、控制台错误 0。

### 3.6 拉取最新代码后的新功能测试与修复（2026-12-15 19:00）

拉取最新提交：

- 后端 `a0031e3`：资产储值/续费/固定资产拆分、条目计费币种、资产与美食储值打通、IA 账户佣金费率、美食模块增强。新增迁移 028–030。
- 前端 `dfa675f`：资产 15 Tab、条目表单/储值操作、美食 Items/Utensils 页面、IA 佣金费率、账户/日期显示优化。

#### 新功能验证

- 迁移 028–030 在临时 schema 全量迁移通过。
- 资产新功能（新增测试 `TestItemCurrencyFundingAndFoodBridgePostgres`）：
  - 条目币种创建与回读
  - 续费强制不计资产、默认 `monthly`
  - 付款来源校验（账户 / 资产储值 / 美食卡），非法来源返回参数错误
  - 储值充值/消费余额更新，余额不足拒绝
  - 关联美食储值卡后名称/币种/余额取卡快照；储值操作通过桥接调用美食流水
- 美食与资产联动：`TestRepositoryFoodPostgres` 补充关联资产条目后，美食储值充值/消费同步更新资产条目余额，通过。
- IA 账户佣金：`TestRepositoryIAMutationsPostgres` 增加 0.0005 创建、0.00025 更新、2% 拒绝断言，通过。
- 前端资产 15 Tab（储值/续费/固定资产）与 IA 15 页面：4K 与移动端 31 页回归，页面级横向溢出 0、控制台错误 0。
- 新弹窗交互实测：新建储值/续费/固定资产、储值操作弹窗标签与 footer 正常，无控制台错误、无 4xx/5xx。

#### 发现并修复

- **缺陷 31（P1）**：美食优惠 `valid_from/valid_to` 来自 PostgreSQL DATE，驱动解析为 UTC 零点；本机 UTC+8 查询日期为本地零点，比较时被误判为区间外，导致今日推荐、低价日历为空，`TestRepositoryFoodPostgres` 失败。已改为仅比较年月日序数，并增加 `TestOfferValidRangeIgnoresTimezone` 回归测试。
- **缺陷 32（P2）**：新储值操作弹窗只有“提交”按钮、表单无 label、无 loading；付款来源列表包含费用/收入/期初科目。已统一 NkDialog 默认 footer、补字段标签、增加 loading，并过滤非付款账户。
- 测试执行注意：资产/美食/IA 的 PG 集成测试每个用例都会在临时 schema 重放全部迁移，单个包需数分钟；必须使用 `-p 1` 顺序执行并给足 timeout，并行执行曾导致迁移锁等待超时。

#### 测试结果

- 后端 `go build ./...` 通过。
- 前端 `npm run typecheck`、`npm run build` 通过。
- 后端定向 PG 测试通过：
  - `TestItemCurrencyFundingAndFoodBridgePostgres`（47s）
  - `TestRepositoryFoodPostgres`（61s）
  - `TestRepositoryIAMutationsPostgres`（60s）
  - 美食时区单测通过
- 测试清单已补充 AST-11..14、IA-26、FOOD-01、FE-18/19；基线版本更新为后端 `04f1df5`、前端 `da41417`。

### 3.7 新增需求实现与验证（2026-12-15 晚：MCP 永久 Key / 美团 / 美食历史）

#### 1. API Key 过期策略与 OpenClaw 专用 Key

- 后端提交 `ef4a9ac`：
  - `POST /api/v1/auth/api-keys`：`expires_in` 显式支持 `never`，响应固定包含 `expires_at`，`never` 时为 `null`；正时长按当前时间计算；空串、`abc`、`0s`、`-1h` 等返回 400，不再静默创建永久 Key；未传字段保持历史兼容。
  - `POST /api/v1/auth/api-keys/openclaw`：创建 OpenClaw 专用永久 Key，默认名称「OpenClaw 集成」、默认读写 `owner:read,owner:write`；支持 `access=read` 只读预设与自定义 `scopes`；拒绝 `*:*`、`integration:manage` 等越权范围；返回 `client=openclaw` 与 `expires_at=null`。
  - 单测新增 `TestCreateAPIKeyExpiresNever`、`TestCreateAPIKeyExpiresDuration`、`TestCreateAPIKeyInvalidExpiresIn`、`TestCreateOpenClawAPIKey`。
- 本地接口实测（`localhost:29091`，开发库迁移 031 后）：
  - `never` → 200 且 `expires_at: null`；`720h` → 200 且有过期时间；`not-a-duration`/空串 → 400。
  - OpenClaw 默认 Key scopes=`owner:read,owner:write`、`expires_at=null`；只读 Key scopes=`owner:read`；`*:*` 创建返回 400。
  - MCP 实测：读写 Key `tools/list` 69 个工具；只读 Key 39 个工具且不含写工具；只读 Key 调 `food_history_create` 返回 `isError=true`；读写 Key 调 `food_history_list` 返回测试数据。
- 前端提交 `8b1483f`：设置 → API 密钥新增「创建 OpenClaw Key」入口与读写/只读预设；通用密钥永久有效改为显式提交 `never`。

#### 2. ShopChecker 美团（团购、酒店）

- 后端提交 `f42fc4d`：
  - 新增平台 `meituan`（美团团购）、`meituan_hotel`（美团酒店），兼容 `meituan_groupbuy`；注册采集器并纳入平台校验。
  - `collector/meituan.go` 支持美团 URL/分享文本解析、团购 deal/meishi ID 与酒店 ID 规范化、HTTP 快路径（JSON/meta/文案价格、标题、库存、登录跳转识别）、浏览器降级（注入 login3rd 会话、DOM/meta/HTML 解析）。
  - login3rd 新增美团 Provider、平台 seed、`meituan*` 登录态别名与共享浏览器 Profile。
  - 单测覆盖 `TestExtractMeituanURL`、`TestParseMeituanTarget`、团购/酒店价格解析、标题、库存、登录跳转、共享 Profile、平台支持校验、登录态别名。
- 前端 `8b1483f`：ShopChecker 列表/创建/编辑/详情/仪表盘补美团平台筛选与中文标签；修复 640px 以下创建/编辑表单字段横向溢出。

#### 3. 美食历史

- 后端提交 `1c24fe5`：
  - 迁移 `031_food_history.sql` 新增 `zzz_food_history`（类型/标题/店铺/分店/优惠/菜谱关联/日期/金额/评分/评价/标签，软删除）。
  - API：`GET/POST /zzz-food/history`、`GET /history/stats`、`POST /history/import`、`GET/PUT/DELETE /history/:id`。
  - 支持团购/外卖/自制菜/到店；传 `offer_id` 自动带入标题/店铺/金额并推断类型，传 `recipe_id` 识别自制菜并带入菜谱名/成本；批量导入最多 200 条，先整批校验再事务写入，任一条非法整批不落库；列表支持关键词/类型/店铺/评分/日期筛选；统计返回总数/平均评分/累计花费/来源分布。
  - 新增权限 `food.history` read/create/update/delete，已有 editor/viewer 角色按缺失权限补齐；注册 MCP 动作 `food.history.list/create/import`。
  - PG 集成测试 `TestRepositoryFoodHistoryPostgres` 覆盖手动记录、优惠/菜谱导入、批量导入、筛选、统计、更新、非法参数、批量失败不落库与软删除；测试中修正软删除详情未过滤 `deleted=false` 的问题。
- 前端 `8b1483f`：美食管理新增「历史」Tab 与 `HistoryView.vue`：统计卡片、筛选工具栏、卡片列表（评分/金额/评价/标签）、记录/导入弹窗（可关联优惠或菜谱自动带入）、编辑/删除、分页。

#### 4. 真实页面与测试结果

- 后端 `go build ./...`、Auth/MCP/ShopChecker/Login3rd/Food 单元与定向测试通过；`TestRepositoryFoodHistoryPostgres`（`-p 1`，约 49s）通过；临时 schema 迁移 001–031 通过。
- 前端 `npm run typecheck`、`npm run build` 通过。
- 真实页面操作（本地前端代理 `localhost:29091`，Chrome CDP）：
  - 美食历史：切到「历史」→ 记录/导入弹窗填写标题/花费/评分/标签/评价 → 保存后卡片出现 → 编辑评价并保存 → 删除并确认；全部通过。
  - ShopChecker：创建页打开平台下拉，选项含「美团团购」「美团酒店」，选择「美团团购」正确回显。
  - Goodser 设置 → API 密钥：创建 OpenClaw Key 弹窗默认勾选 owner:read + owner:write、显示永久有效（expires_at=null），创建后展示 `gbk_` 明文及列表永久/权限信息，删除确认后列表移除。
  - 视口覆盖 390×844、1440×1000、3840×2160：页面级横向溢出 0、控制台错误 0；移动端修复 ShopChecker 半宽字段溢出。
- 数据清理：所有 `UAT-HIST-*`、`UAT-UI-*` 记录/Key/店铺/优惠/菜谱通过 API 删除或软删除；复查活动列表残留 0。

### 3.8 2026-12-16 生产复核与补充回归

#### 生产自然调度

- 健康检查：`https://go.hailong.site:8408/api/v1/health/health` 返回 200，PostgreSQL/Redis/RustFS 均 up。
- 7 个调度任务 active；查询 2026-12-16 当日日志：
  - `asset_daily_snapshot`：00:05:00 success
  - `asset_fx_sync`：00:20:00 success
  - `asset_journal_purge`：00:40:00 success
  - `asset_reminder_scan`：00:50:01 success

#### 生产新功能写入测试（UATPROD- 前缀，API 清理）

- API Key：`expires_in=never` 返回 `expires_at=null`；`abc` 与空串返回 400。
- OpenClaw：默认 Key `owner:read,owner:write` + 永久；只读 Key `owner:read`；`*:*` 返回 400；MCP `tools/list` 读写 69 / 只读 39，只读调用写工具 `isError=true`。
- 美食历史：手动记录、2 条批量导入、列表/统计、更新、MCP `food_history_list` 全部通过；删除后复查 `UATPROD-HIST-` 活动记录 0、`UATPROD-` Key 0。

#### 生产前端只读验收

- 使用生产账号 `goodser-integration` 注入登录态，在真实生产页面操作：
  - 美食管理 → 历史 Tab：显示统计与「记录 / 导入美食」。
  - ShopChecker 创建页平台下拉：包含「美团团购」「美团酒店」。
  - Goodser 设置 → API 密钥 → 创建 OpenClaw Key：弹窗显示永久有效（`expires_at=null`）且默认勾选 owner:read + owner:write，取消关闭。
- 视口 390×844 与 3840×2160：上述页面页面级横向溢出 0、控制台错误 0。

#### 本地补充回归

- `go test -short ./...`：全部包通过。
- `zzz/asset/TestSyncFxRatesPostgres`（PG，`-p 1`，46s）：增加三源全部 502 场景，返回「汇率同步失败」且旧费率保留。
- `internal/services/scheduler`：新增 `TestAsynqHandlerFailureRecordsLogAndReturnsError`，验证失败写 `failed` 日志并返回错误触发重试、成功写 `success`；提交 `d6f64f8`。
- 仍未完成：真实券商对账单、生产备份恢复演练；调度失败 Webhook 告警与 viewer 写按钮隐藏已在下节完成实现。

### 3.9 未完成功能实现（调度失败告警 / viewer 按钮隐藏）

#### 调度任务最终失败 Webhook 告警（后端 `b092d81`）

- 新增 `internal/services/scheduler/alert.go`：
  - `TaskFailure` + `AlertNotifier` 接口。
  - `NewWebhookAlertNotifier()` 通过公共 Webhook 模块发送 Markdown 告警，匹配 tag=`scheduler` 的活跃 Webhook；无目标时静默跳过，不阻塞任务重试。
  - 告警内容包含任务 ID/名称、处理器、尝试次数/总次数、任务日志 ID、发生时间和错误信息。
- asynq 执行路径：
  - `asynqPayload` 增加 `TaskName`、`MaxRetries`。
  - 任务最终失败（asynq retry 耗尽）时调用告警通知器；重试过程中仍写任务日志并上报 `task_failed_total`。
  - asynq 不可用的直接执行路径（`RunTaskNow` / `executeTask`）失败时同样告警。
- 测试：
  - `TestAsynqHandlerFailureRecordsLogAndReturnsError`：失败写 failed 日志并返回错误触发重试、成功写 success。
  - `TestAsynqHandlerSendsFinalFailureAlert`：最终失败触发通知器，字段与 Markdown 正文正确；成功不触发。
  - `TestWebhookAlertNotifierWithoutWebhookModuleNoops`：未注册 Webhook 模块时静默跳过。
  - `TestMeIncludesPermissions`：`/auth/me` 返回权限集合且管理员含通配权限。
- 说明：实际渠道投递沿用 Webhook 模块（已存在测试与投递日志）；使用前在 Webhook 配置中给接收渠道添加 `scheduler` 标签。

#### viewer 写操作按钮隐藏（后端 `27da8ef` + 前端 `b3f0865`）

- 后端 `/auth/me` 增加 `permissions`（当前用户通过角色继承的权限点），管理员返回 `*:*`。
- 前端 `auth` store 增加 `permissions` 与 `hasPermission(resource, action)`；管理员直接放行。
- 资产页通过 `provide('assetTabState', ...)` 注入 `can()`，按权限隐藏：
  - 顶部：同步汇率、生成快照；
  - 主体/成员：新建/编辑/删除/成员添加移除；
  - 账户/条目：新建/编辑/删除/储值充值消费；
  - 流水/凭证/回收站：记一笔/删除/恢复/清理；
  - 预算规则/报表/提醒/保险/退休：新建/编辑/删除/归档/扫描/已读/生成缴费/缴费。
- 真实页面验证（本地开发库，创建 `UATPROJ-VIEWER-*` 临时 viewer 用户并通过 API 删除）：
  - `/auth/me` 权限 29 项，含 `asset.account.read`，不含 create/delete。
  - viewer 在 13 个资产 Tab 中所有写按钮均隐藏，只读按钮（刷新/搜索/导出 CSV/试跑/成员查看）保留；控制台错误 0。
  - 管理员仍显示同步汇率/生成快照/新建账户等写按钮。
  - 前端 `npm run typecheck`、`npm run build` 通过；后端 `go test -short ./...` 57 个包通过。

### 3.10 生产环境验收（2026-12-16：调度告警 / viewer 按钮隐藏）

- 生产健康检查 200，uptime 约 12 分钟（已包含最新后端重启）；`GET /api/v1/auth/me` 返回 `permissions`，确认 `27da8ef` 已部署。
- 生产创建临时用户 `UATPROD-VIEWER-<ts>` 并分配 `viewer` 角色：
  - `/auth/me` 返回 29 项权限，包含 `asset.account.read`，不含 create/delete。
  - `POST /zzz-asset/accounts` 使用 viewer token 返回 403。
  - 生产前端资产管理 13 个 Tab 逐页真实操作：所有写按钮隐藏，只读按钮（刷新/搜索/导出 CSV/试跑/成员查看）保留，控制台错误 0；管理员仍显示同步汇率/生成快照/新建账户。
  - 清理：API 删除临时用户返回 200，`UATPROD-VIEWER-` 搜索残留 0。
- 生产确认最新前端已部署（viewer 按钮隐藏生效，对应 `b3f0865`）。
- 调度失败告警：生产 Webhook 配置共 6 个，其中标签 `scheduler` 的活跃配置 0；告警代码已随后端部署，需在 Webhook 中为接收渠道添加 `scheduler` 标签后才会实际投递。未在生产注入失败任务或向现有生产 Webhook 发送测试告警。

### 3.11 2026-12-16 Wealthfolio 对标优化启动：财务健康中心后端

- 生产项目管理：在 Go-Backend-Core 项目创建里程碑 `WF-OPT`「Wealthfolio 对标优化（健康中心/成本批次/规划）」并导入 34 个任务 `WFO-01..WFO-34`，覆盖 Phase 0–6（健康中心、备份恢复、指标质量、导入复核、统一行情/FX、LOT/归因、Goals/财富总览、配置再平衡、预算洞察、集成与上线）。
- 后端新增模块 `zzz/financehealth`（路由前缀 `/api/v1/financehealth`）与迁移 `032_finance_health.sql`：
  - `Checker` 接口与注册机制；`Finding` 含严重级别/分类/实体/修复动作/`data_hash`/忽略信息。
  - API：`GET /findings`、`POST /run`、`GET /dismissals`、`POST /findings/dismiss`、`POST /findings/fix`。
  - 权限 `finance.health.read/update` 幂等播种（viewer 仅 read、editor read+update，保留其他模块授权）。
  - 内置 12 个检查器：凭证分录不足/不平衡、账户余额与分录不一致、流水外部幂等键重复、缺汇率/过期汇率、IA 负持仓/流水重放不一致、美食储值桥接不一致、保险逾期保费、调度最近一次失败、API Key 过期/即将过期。
  - 忽略项按 `finding_key + data_hash` 绑定，数据变化自动失效；自动修复当前支持 `fetch_fx` 并写修复日志；非管理员按主体归属过滤且不返回管理员专属检查项。
  - 文档：`docs/modules/financehealth/index.md`。
- 本地校验：
  - `go build ./...` 通过。
  - `go test -short ./zzz/financehealth ./zzz/asset ./cmd/server` 通过（检查器注册、hash、汇总、权限播种单测）。
  - `TestFinanceHealthCheckersPostgres` 已编写；2026-12-16 网络恢复后使用 `-p 1` 执行 `./zzz/financehealth` 通过（59.5s）。
- 生产状态：未部署、未写入 `UATPROD-` 测试数据；生产项目管理中对应任务仅标记为 code review/待验证，不标记完成。

### 3.12 2026-12-16 Wealthfolio 优化下一阶段：备份导出与只读恢复演练（WFO-08/09）

- 明确不吸收项并记录：SQLite/Tauri/本地优先架构、Activity 替代复式账本、桌面 Addon SDK、自建云端券商聚合；继续沿用 Go 模块化单体、PostgreSQL/Redis/RustFS、复式凭证、RBAC 主体隔离与 MCP/OpenClaw 权限模型。
- 未写入生产项目管理记录：因 `go.hailong.site:8408` 连接超时，`WFO-01/02/03/04/06/07` 状态与日志、`WFO-08/09` 进度未能写入生产 PM；已在 `docs/plans/wf-opt-progress-2026-12-16.md` 记录待补写内容与原因。
- 后端新增 `internal/modules/backup`、迁移 `033_backup_job.sql`：
  - 路由 `/api/v1/backup`：`GET /modules`、`POST /exports`、`GET /jobs`、`GET /jobs/:id`、`GET /jobs/:id/artifact`、`POST /restore/dry-run`。
  - 权限 `ops.backup.read/execute` 幂等播种（默认仅管理员通配权限可用）。
  - 模块化导出：按逻辑模块分组（asset/finance/ia/food/development/auth/login3rd/shopchecker/geo/goodser/system），复用 `internal/services/migrate` JSON dump；输出至 RustFS（降级 MinIO；本地/测试内存存储），生成表级行数/字段/校验和、模块汇总校验和、归档大小/SHA256 与 manifest。
  - 异步任务持久化 `zzz_backup_job`，状态 pending/running/success/failed，支持任务分页、详情、幂等执行与产物短期签名 URL。
  - 只读恢复 dry-run：读取 manifest/归档，校验大小、SHA256、逐表行数/校验和、未声明表、汇总一致性，以及目标库迁移版本、缺表、缺列/额外列；不写入业务数据。
- 新增文档：`docs/modules/backup/index.md`、`docs/plans/production-backup-restore-drill-template.md`、`docs/plans/wf-opt-progress-2026-12-16.md`。
- 本地校验：
  - `go build ./...` 通过。
  - `go test -short ./internal/modules/backup ./cmd/server` 通过（导出/dry-run/篡改检测/迁移与字段漂移/任务幂等/权限单测）。
  - 2026-12-16 网络恢复后 PG 复测：`./zzz/financehealth` 通过（59.5s）；`TestPostgresJobStoreCRUD` 通过（约 50.6s，修正 JSONB 报告断言为反序列化校验）。
- 生产状态：未部署、未执行生产导出/dry-run 与页面验收，未写入 `UATPROD-` 数据；不标记完成。

### 3.13 2026-12-16 指标质量统一契约（WFO-10）

- 新增统一包 `internal/pkg/dataquality`：`MetricResult` 包含 `value/data_quality/warnings/na_reason/as_of/method`；不可用值为 `null` 且必须给出 N/A 原因；支持 `good/partial/stale/unavailable`、警告去重与整体质量聚合。
- IA 收益接口 `/api/v1/zzz-ia/analytics/returns`：
  - 保留原字段兼容前端，新增 `metrics`（`start_value/end_value/net_external_flow/simple_return/money_weighted/xirr`）、顶层 `data_quality/warnings/as_of/method`。
  - 新增 `xirr_window`（年化区间起止日期、天数、外部资金流笔数）。
  - N/A 原因覆盖起始资产为 0、Modified Dietz 分母无效、无外部资金流/现金流不足/无解；快照回退与实时估值写入警告并标记 `partial`。
- IA 风险接口 `/api/v1/zzz-ia/analytics/risk`：
  - 新增 `metrics`（最大回撤、年化波动率、总市值、Top1/Top5/HHI）、顶层质量字段。
  - 新增 `annualized_window`（年化区间与样本数）和 `drawdown_detail`（峰值/谷值日期与金额、回撤幅度、下跌天数、恢复日期/天数/是否恢复）。
  - 快照超过 7 天未更新标记 `stale`；快照不足/无持仓给出 N/A 原因；缺最新价回退成本估值给出警告并标记 `partial`。
- 资产 vs IA 对账接口 `/api/v1/zzz-asset/reconciliation`：
  - 新增 `metrics`（关联/匹配/差异/缺失计数、资产合计、IA 合计、差额）与顶层质量字段。
  - 无关联账户时合计/差额为 N/A 并说明原因；缺失 IA 估值、余额差异、未关联 IA 账户写入警告。
- 新增文档：`docs/modules/ia/05-data-quality.md`。
- 本地校验：
  - `go test -short ./internal/pkg/dataquality ./zzz/ia ./zzz/asset` 通过（契约、警告/聚合、回撤恢复明细、对账质量等单测）。
  - `go build ./...` 通过。
- 生产状态：未部署；生产更新步骤与验收命令已写入 `docs/plans/prod-update-runbook-2026-12-16.md` 并推送 git，待生产恢复后执行。

### 3.14 2026-12-16 绩效归因与多币种 FX 拆分（WFO-11）

- 新增接口 `GET /api/v1/zzz-ia/analytics/attribution`（参数 `account_id/start/end`）：
  - 期间拆分为投入 `deposits_cny`、取出 `withdrawals_cny`、划转净额 `transfers_net_cny`、净外部流 `net_external_flow_cny`、总损益 `total_pnl_cny`；
  - 分项 `components`：`dividends/realized/unrealized/fx/fees/taxes/residual`，满足分项与残差加总等于 `total_pnl_cny`；
  - 分币种 `currencies[]`：期初/期末原币敞口、期初/期末汇率、本地损益、折 CNY 分项与 FX 影响；
  - 统一 `metrics` 质量契约（11 个指标）、`data_quality/warnings/as_of/method` 与 `note` 口径说明；
  - 残差容差 `max(1, 0.1% 期初资产)`，超容差标记 `residual_exceeded=true` 并对相关指标标记 `partial`。
- 计算口径：
  - 起止 CNY 资产值复用 `ReturnsAnalytics`；本地币种敞口由快照 `by_currency` 持仓市值与现金流还原现金敞口组成；FX 影响按期初本地敞口 × 汇率变动；
  - 分红取期间确认 `dividend_cash` 税前金额，已实现取期间 `realized_pnl.gross_pnl`，费用为期间交易费用+独立费用（负），税为期间交易税费/红利税（负），未实现为本地总损益扣减上述分项并加回费用/税后的余额（含价格变动、利息、费用资本化等）；
  - 汇率兼容 `CNY->ccy` 与 `ccy->CNY` 键，缺失汇率回退并写入警告；起始/结束快照缺失、缺分币种持仓、缺最新价、期间划转均给出警告并标记 `partial`。
- 新增文档：`docs/modules/ia/06-attribution.md`。
- 本地校验：
  - `go test -short ./zzz/ia` 通过（CNY 分项恒等式、USD FX 拆分、汇率键兼容与回退警告、残差容差单测）。
  - `go build ./...` 通过。
- 生产状态：未部署；待生产恢复后按更新手册补验 `/zzz-ia/analytics/attribution`，前端解释面板后续接入。

### 3.15 2026-12-16 IA 导入待复核队列（WFO-12）

- 新增迁移 `034_ia_import_review.sql`：`zzz_ia_import_batch`（账户/来源/文件/状态/导入选项与各状态计数）与 `zzz_ia_import_row`（原始行、原始 CSV 行、规范化 `ImportTransactionItem`、warnings/errors、transaction_id/asset_id、复核人/时间/备注）。
- 导入流程升级：
  - 结构性问题（CSV 语法、缺表头、空数据）仍直接报错；行级问题（坏日期、非法数字、未知交易类型、缺标的、写入失败等）保存为 `needs_review` 行并进入批次，不再整批丢弃。
  - 有效行 `imported`，重复行 `duplicate`，问题行 `needs_review`；批次统计按行状态聚合刷新，批次状态 `pending_review`/`completed`。
  - `ImportResult` 新增 `batch_id`、`pending_review`，保留原有 `total_rows/created/duplicates/failed/assets_added/errors`。
  - CSV 上传保留文件名与 actor；JSON 导入同样走批次与待复核。
- 新增 API（`/api/v1/zzz-ia`）：
  - `GET /import/review/batches`、`GET /import/review/batches/:id`
  - `GET /import/review/rows`（默认 `status=needs_review`，可按 `batch_id/account_id/status` 过滤）、`GET /import/review/rows/:id`
  - `POST /import/review/rows/:id/confirm`、`POST /import/review/rows/:id/ignore`、`POST /import/review/rows/:id/reimport`
  - 确认/修正重导复用批次 `auto_create/default_type`，重复交易转 `duplicate` 不重复写入；写入成功记录交易/标的并持仓重放，失败保存错误保持 `needs_review`；忽略记录备注与复核人。
- 新增文档：`docs/modules/ia/07-import-review.md`。
- 本地校验：
  - `go test -short ./zzz/ia` 通过（宽松解析、JSON 宽松解析、规范化、错误码单测）。
  - `go build ./...` 通过。
  - 2026-12-16 网络恢复后 `./zzz/ia` PG 套件（`-p 1`，399.2s）全通过，包含 `TestImportReviewQueuePostgres` 与迁移 034 重放验证。
- 生产状态：未部署；生产执行需新增应用迁移 034，接口验收命令待更新至生产更新手册。

### 3.16 2026-12-16 统一市场数据 Provider 与 FX 解析（WFO-14/16）

- 新增共享包 `internal/services/marketdata`：
  - `Registry`：按 `kind/name` 注册 Provider，支持优先级、启用状态、稳定排序、独立断路器（FailureThreshold/Cooldown/open→half_open→closed）、健康统计与快照。
  - `FXResolver`：基于 RateLoader 构建汇率图，支持历史日期查询、直接/反向/传递（最多 3 跳）推导、多日期合成取最早日期告警、过期阈值标记、来源与推导路径；支持 `GBp/GBX/GBP_PENCE/GBP_MINOR` 归一化为 GBP（factor 0.01）。
- 资产模块接入：
  - FX 同步改用 marketdata Provider 注册表按优先级 fallback（open-er-api→sina→frankfurter），各源独立熔断；缺失币种由后续源补齐；全失败仍返回 `ErrFxSyncFailed` 并保留旧汇率。
  - 手动汇率标记 `manual`；自动同步 `auto:*` 不覆盖同日 manual 记录；手动写入可覆盖任意来源。
  - 新增 `GET /api/v1/zzz-asset/fx-rates/providers`、`PUT /fx-rates/providers/:name`、`GET /fx-rates/resolve?base=&quote=&date=&max_stale_days=`。
  - 记账凭证/跨币种转账/保险缴费的汇率查询改走 `latestFxRateResolved`（内部 FXResolver）。
- IA 行情接入：
  - `zzz/ia/quote.Registry` 使用共享 marketdata 注册表管理 eastmoney/tencent/fund 的优先级、启用、独立断路器与健康状态，失败自动 fallback；新增 `GET /api/v1/zzz-ia/quotes/providers`。
- 新增文档：`docs/modules/asset/08-marketdata-providers.md`。
- 本地校验：
  - `go test -short ./internal/services/marketdata ./zzz/asset ./zzz/ia/quote ./zzz/ia` 通过。
  - `go build ./...` 通过。
  - 2026-12-16 网络恢复后 PG 复测：`TestSyncFxRatesPostgres` 通过（65.1s，含 Provider fallback 与三源全失败保留旧汇率）；`./zzz/ia` PG 套件（`-p 1`，399.2s）全通过（含迁移 034/035、导入复核、归因与数据质量）。
- 尚未实现：WFO-15（canonical ticker/MIC、资产分类与 provider symbol override）；Provider 优先级/启用为进程内配置，重启恢复默认。

### 3.17 2026-12-16 资产主数据规范化与 Provider override（WFO-15）

- 新增迁移 `035_ia_asset_canonical.sql`：`zzz_ia_assets` 增加 `canonical_ticker`、`mic`、`asset_class`、`region`、`provider_symbols` JSONB，回填历史数据并建立索引。
- 标的创建/更新/解析：
  - 自动派生 canonical ticker（`CN-SH->.SH`、`CN-SZ->.SZ`、`HK->.HK`、`US->.US`）、MIC（XSHG/XSHE/XHKG）、asset_class（equity/etf/fund/cash/fixed_income）、region（CN/HK/US）；
  - 更新时只重算自动派生值，保留用户自定义值；`provider_symbols` 规范化 key/value，传 `{}` 可清空；
  - `/assets/resolve` 返回 canonical_ticker/mic/asset_class/region。
- 行情覆盖：
  - `quote.AssetInfo` 增加 CanonicalTicker/MIC/ProviderSymbols，刷新任务透传资产覆盖映射；
  - eastmoney 支持覆盖 secid（逗号多候选）、tencent 支持覆盖代码、fund 支持覆盖基金代码并允许非 OTC 基金通过覆盖启用；
  - 继续使用 WFO-14 的 Provider 优先级/启用/断路器/健康状态。
- 手动 FX 优先（关联项）：手动汇率 `manual` 标记，自动同步不覆盖同日 manual 记录；账务/保险汇率查询接入 FXResolver。
- 新增文档：`docs/modules/ia/08-asset-canonical.md`。
- 本地校验：
  - `go test -short ./zzz/ia ./zzz/ia/quote` 通过。
  - `go build ./...` 通过。
- 2026-12-16 网络恢复后 `./zzz/ia` PG 套件（`-p 1`，399.2s）全通过，包含迁移 035 重放与 IA 资产相关 PG 测试。
- 生产状态：未部署；迁移 035 与接口验收待按更新手册在生产执行。

## 4. 环境限制与未完成项

1. **生产状态**：`go.hailong.site:8408` 入口可用；生产已包含最新后端/前端功能（美食历史接口、美团入口、OpenClaw Key UI 均已实测），健康版本字段仍为 `release-v0.1.0`。裸 IP `29090` 不直接对外，OpenResty 通过 `/api` 反代。
2. **Redis 地址差异**：生产健康检查显示 Redis `up`；本地配置的 `10.144.144.10:58379` 从本机拒绝连接，本地限流/幂等降级为进程内。
3. **行情源**：东财不稳定，已增加腾讯备用源（沪深/港实时、美股实时；CN K 线完整）；基金仍依赖天天基金，新浪可作第三来源候选，美股历史 K 线需补源。
4. **真实券商对账单**：按用户要求暂存，后续测试；当前使用构造 CSV/GBK/XLSX 样例。
5. **限流**：本地全局限流 100 次/分钟，连续全量检查会触发 429；已通过重启后端与分批执行规避，不代表业务缺陷。
6. **生产数据核对**：需生产账号登录后核对资产/IA/调度数据；外部 `58432` 库与生产容器内部库可能不是同一实例。

## 5. 后续步骤

1. 用生产账号复测 `go.hailong.site:8408` 的登录、资产总览、IA、调度日志、汇率状态。
2. 部署后端 `15fe0f1`、前端 `6853d33`，确认 IA/调度未登录 401。
3. 按用户安排补测真实券商对账单（渤海/中金/同花顺）。
4. 恢复本地 Redis 后复测分布式限流与幂等缓存。
5. 生产迁移前完成备份/回滚演练（PROD-01–03）。
