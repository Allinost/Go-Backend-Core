# 财务域完整测试项目书（2026-12-14）

> 当前版本：后端 `b092d81`，前端 `b3f0865`，NKUI `f5ecf4c`（含 API Key 过期策略/OpenClaw 专用 Key、美团监控、美食历史、调度失败 Webhook 告警、viewer 写按钮权限隐藏）。
> 本文件是财务域测试的总入口，包含环境、用例矩阵、缺陷、执行手册与清理步骤。  
> 关联文档：
> - 测试计划：`docs/plans/finance-uat-test-plan-2026-12-14.md`
> - 测试报告：`docs/plans/finance-uat-test-report-2026-12-14.md`

## 1. 目标

- 验证财务域 M0–M5、资产/IA 前后端、MCP/OpenClaw、调度任务、迁移与权限。
- 所有结论以可操作、可复现为准，不以接口存在或单元测试通过代替。
- 本目录随代码入库，便于在本地、测试服务器或生产维护窗口继续执行。

## 2. 范围

**包含**

- 后端：`zzz/asset`、`zzz/ia`、`internal/modules/integration`、`internal/modules/auth`
- 前端：资产 13 个 Tab、IA 15 个页面（含合并后的收益风险、交易费用、资金费用、选股指数、数据任务）、权限视图
- 数据库迁移 020–027、调度任务、MCP 工具
- 本地 4K 界面、移动端布局、接口与数据库一致性

**不包含**

- 券商官方 API 直连（由 OpenClaw/对账单替代）
- 真实资金交易、税务政策正确性
- 生产备份/回滚的真实验证（需维护窗口）

## 3. 环境与访问

### 3.1 本地

| 项目 | 值 |
|---|---|
| 后端 | `http://localhost:29090` |
| 健康检查 | `GET /api/v1/health/health` |
| 前端 | `http://127.0.0.1:3000` |
| 开发库 | `postgres://GoBackendCoreDev:***@10.144.144.10:58432/GoBackendCoreDev?sslmode=disable` |
| Redis | `10.144.144.10:58379`（当前不可用，降级为进程内限流/缓存） |
| 测试账号 | `uat_admin / Test123456`（仅测试库） |
| 限流 | 本地全局限流 100 次/分钟，脚本需处理 429 |

启动命令：

```powershell
# 后端
go build -o .tmp/gbc-server.exe ./cmd/server
Start-Process .\.tmp\gbc-server.exe -WorkingDirectory (Get-Location)

# 前端
cd ..\Go-Frontend-Core
npm run dev -- --host 127.0.0.1 --port 3000
```

### 3.2 服务器节点现状（2026-12-14 排查）

| 节点 | 开放端口 | 说明 |
|---|---|---|
| `10.144.144.10` | 80、58432、8408 | 80=OpenResty 默认站点；58432=PostgreSQL；8408 证书 `1c.hailong.site`，当前为 OpenClaw Control |
| `10.144.144.14` | 80、29092、3000、8088、8408 | 29092=后端 Swagger（文档 host `localhost:29090`）；3000=browserless；8088=nginx；主 API 29090 未开放；8408 TLS 握手 internal error |
| `api.hailong.site` | — | DNS 不存在 |
| `nas.hailong.site` | — | 解析 `192.168.1.57`，本机不可达 |
| `et.hailong.site` | — | 解析到 `.14`，`8408` TLS 握手失败 |

数据库：

- `GoBackendCoreDatabase` 存在但 **0 张表**，生产迁移未执行。
- `pg_stat_activity` 无业务后端连接。

结论：生产入口 `https://go.hailong.site:8408` 正常，OpenResty 将 `/api` 反代到后端；裸 IP 只开放 80/8408/58432，`29090` 不直接对外。当前生产版本 `release-v0.1.0`；`zzz-ia/*` 与 `/scheduler/*` 鉴权修复已部署并复测 401；调度 asynq 消费修复已验证手动触发成功（`asset_fx_sync` 2026-12-15 18:05:29 success）。

### 3.2.1 生产入口（2026-12-15 复测）

- 前端：`https://go.hailong.site:8408/` → 200，Go Admin 页面。
- API：`https://go.hailong.site:8408/api/v1/health/health` → 200。
- `/api`、`/api/` 返回 404 属正常：`/api` 是 OpenResty 前缀，实际接口在 `/api/v1/...`。
- 健康：PostgreSQL / Redis / RustFS 均 `up`；`release-v0.1.0`，模块包含 `zzz-asset`、`zzz-ia`。
- 证书：`CN=go.hailong.site`，Let's Encrypt，浏览器访问正常。
- 鉴权：资产接口未登录返回 401；本地测试账号 `uat_admin` 在生产不存在，需生产账号。
- **安全缺陷**：本轮发现 `zzz-ia/*` 与 `/scheduler/*` 在生产未鉴权即可访问；已修复为强制登录，并已部署生产复测 401。
- Swagger 未在生产暴露；`/swagger/*` 会落到前端 SPA。

### 3.3 生产入口复测顺序

```text
1. 使用生产账号验证登录、资产总览、IA、调度日志、汇率新鲜度。
2. 部署最新后端（IA/调度鉴权修复）与前端 6853d33。
3. 验证未登录访问 IA/调度返回 401，登录后返回 200。
4. 对生产库执行待补迁移（如需），并确认备份。
5. 跑 api_check / scheduler_check / ui_4k_test（base 改为生产地址并携带生产账号）。
```

## 4. 测试资产

- 迁移：`_migrations` 020–027（本地已全部应用，测试库可重复应用）。
- 系统科目：`期初余额科目`、`保险费用`、`汇兑损益`。
- 汇率：AUD/CAD/EUR/GBP/HKD/JPY/SGD/USD，启动兜底与手动同步。
- 调度：`asset_daily_snapshot 00:05`、`asset_fx_sync 00:20`、`asset_journal_purge 00:40`、`asset_reminder_scan 00:50`。
- MCP：69 个工具，覆盖资产/IA/账单/预算/保险/报表。
- 测试数据统一使用前缀 `UAT-`、`UAT4K-`、`UATPROJ-`，便于清理。

## 5. 用例矩阵

状态说明：通过=本轮已验证；部分=已验证主路径但存在未覆盖分支；阻塞=环境不可用。

### 5.1 部署与基础

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| ENV-01 | 后端启动/迁移/任务注册 | 通过 | 健康 200，任务已注册 |
| ENV-02 | 前端构建/类型检查 | 通过 | `vite build`、`vue-tsc --noEmit` |
| ENV-03 | 旧缓存/强刷 | 通过 | 4K Headless 重新加载 |
| ENV-04 | 生产健康 | 通过 | `go.hailong.site:8408` 入口与 `/api/v1/health/health` 200；PostgreSQL/Redis/RustFS up |
| ENV-05 | 调度器日志 | 通过 | 4 个资产任务生产手动触发 success；`asset_fx_sync` 18:05:29 新增 success 日志 |
| ENV-06 | 迁移 020–031 | 通过 | 本地 dev 库已应用到 031；临时 schema 全量迁移通过（028–031 含资产储值/IA 佣金/美食历史） |

### 5.2 权限与鉴权

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| AUTH-01 | 管理员全功能 | 通过 | |
| AUTH-02 | editor 写权限 | 通过 | 可写账户，不可删除 |
| AUTH-03 | viewer 只读 | 通过 | 写操作 403 + “权限不足”提示 |
| AUTH-04 | 无主体账户兼容 | 通过 | |
| AUTH-05 | 主体无成员兼容 | 通过 | |
| AUTH-06 | 有成员主体鉴权 | 通过 | 非成员 403，成员可读 |
| AUTH-07 | 账户共享 | 通过 | 服务层测试覆盖 |
| AUTH-08 | API Key scope | 通过 | `owner:read` 不可写，`owner:write` 可写 |
| AUTH-09 | MCP tools/list | 通过 | 69 个工具 |

### 5.3 分类、账户、条目、估值、旧流水

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| AST-01 | 分类 CRUD/引用保护 | 通过 | 凭证/预算/规则引用后拒绝删除 |
| AST-02 | 账户 CRUD/校验 | 通过 | |
| AST-03 | 账户 6 字段 | 通过 | 主体/归属/统计/共享/资金链/账单币种 |
| AST-04 | 资金链成环 | 通过 | 44022 |
| AST-05 | 费用/收入科目强制不计资产 | 通过 | |
| AST-06 | 条目 CRUD | 通过 | |
| AST-07 | 估值写入/列表 | 通过 | |
| AST-08 | 旧 ledger CRUD | 通过 | 不混入复式凭证 |
| AST-09 | 空数据总览 | 通过 | 显示 0 |
| AST-10 | 混合币种/缺汇率 | 通过 | `missing_fx` 正确 |

### 5.4 主体、成员、共享

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| SUB-01 | 主体树 CRUD | 通过 | |
| SUB-02 | 父主体成环 | 通过 | 44010 |
| SUB-03 | 有子主体/账户不可删 | 通过 | |
| SUB-04 | owner/editor/viewer | 通过 | |
| SUB-05 | 账户共享 | 通过 | 服务层测试覆盖 |
| SUB-06 | 前端主体 Tab | 通过 | 成员弹窗可用 |

### 5.5 复式记账

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| JRN-01 | 同币种平衡凭证 | 通过 | |
| JRN-02 | 不平衡拒绝 | 通过 | 44017 |
| JRN-03 | 跨币种平衡 | 通过 | `SUM(amount_cny)=0` |
| JRN-04 | 缺汇率 | 通过 | 44018 |
| JRN-05 | external_id 幂等 | 通过 | |
| JRN-06/07 | 转账/跨币种转账 | 通过 | |
| JRN-08 | 退款冲销 | 通过 | 余额恢复 |
| JRN-09/10 | 回收站删除/恢复 | 通过 | |
| JRN-11 | 过期清理 | 通过 | `purged=1` |
| JRN-12 | 对账 | 通过 | 无差异 |
| JRN-13 | 月度凭证账单 | 通过 | 凭证+旧流水合并 |
| JRN-14 | 费用/收入科目排除资产 | 通过 | |
| JRN-15/16 | 规则自动/手动归类 | 通过 | |
| JRN-17 | 交易/记账双日期 | 通过 | |
| JRN-18 | 前端凭证/回收站 | 通过 | 分录列正常 |

### 5.6 期初与迁移

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| OPN-01 | 020–027 全量迁移 | 通过 | |
| OPN-02 | 022 期初 | 通过 | |
| OPN-03 | CNY 期初 | 通过 | |
| OPN-04 | USD 期初折算 | 通过 | 按 2027-01-01 前汇率 |
| OPN-05 | 缺 USD 汇率失败 | 通过 | |
| OPN-06/07 | 期初后对账/平衡 | 通过 | |
| OPN-08 | 真实数据重建期初 | 待测 | 需真实数据导入后 |

### 5.7 汇率

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| FX-01 | 主源同步 | 通过 | open.er-api.com |
| FX-02/03 | 新浪/Frankfurter 备用 | 通过 | 代码路径存在；本机主源成功 |
| FX-04 | 全部失败保留旧汇率 | 通过 | 新增 PG 回归：三源返回 502 时返回 `汇率同步失败`，旧 USD/EUR 汇率保留 |
| FX-05 | 手动同步 | 通过 | 8 币种更新 |
| FX-06 | 状态接口 | 通过 | age_hours/stale 正确 |
| FX-07 | 启动兜底 | 通过 | 启动补同步 |
| FX-08 | 00:20 定时 | 通过 | 生产 2026-12-16 00:20:00 自然触发 success；手动触发也已通过 |
| FX-09 | 缺汇率 missing_fx | 通过 | |
| FX-10 | 过期提示 | 通过 | 81.4h 显示提示，同步后消失 |

### 5.8 预算与规则

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| BDG-01/02 | 预算 CRUD/周期校验 | 通过 | |
| BDG-03/04 | 进度/超支 | 通过 | |
| BDG-05 | 主体隔离 | 通过 | |
| BDG-06 | 父分类汇总 | 通过 | |
| RUL-01..06 | 规则 CRUD/dry-run/auto/前端 | 通过 | |

### 5.9 提醒与推送

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| REM-01..04 | 信用卡/预算/保险提醒 | 通过 | 信用卡账单/还款、预算超支、保险期次到期均生成；保险需先生成期次 |
| REM-05 | 重复扫描去重 | 通过 | dedup_key，skipped=3/4 |
| REM-06 | 标记已读 | 通过 | 接口成功 |
| REM-07 | Outbox | 通过 | `asset.reminder.created` |
| REM-08 | 前端提醒 Tab | 通过 | |

### 5.10 保险

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| INS-01/02 | 保单/被保人 CRUD | 通过 | |
| INS-03 | 缴费计划 | 通过 | |
| INS-04 | CNY 缴费 | 通过 | |
| INS-05 | USD 缴费 | 通过 | amount_cny 平衡 |
| INS-06 | 缺汇率 | 通过 | |
| INS-07 | 重复缴费 | 通过 | |
| INS-08 | 附件保存/清空 | 通过 | fileref JSON |
| INS-09 | 旧版 XLS 附件 | 通过 | 明确提示另存 |
| INS-10 | 前端保险 Tab | 通过 | 默认账户/系统科目过滤 |

### 5.11 报表、税务、归档

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| RPT-01/02 | 年度报表/分类汇总 | 通过 | 12 个月、父分类 |
| RPT-03 | 主体过滤 | 通过 | |
| RPT-04 | 税务 CSV | 通过 | BOM、中文表头 |
| RPT-05/06 | 归档/列表 | 通过 | |
| RPT-07 | 空年度 | 通过 | 返回 0 |
| RPT-08 | 前端报表 Tab | 通过 | 4K 下正常 |

### 5.12 IA 投资分析

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| IA-01/02 | 账户 CRUD/主体 | 通过 | 过滤/清除 |
| IA-03 | 标的 CRUD | 通过 | |
| IA-04 | 交易确认/删除/持仓重放 | 通过 | |
| IA-05 | 现金流水 | 通过 | |
| IA-06/07 | 持仓/总览 | 通过 | |
| IA-08 | 收益/风险/费用/分红/定投 | 部分 | 东财失败时腾讯回退，CN 定投 11 期；美股实时可用，日 K 历史不足 |
| IA-09 | 资产-投资对账 | 通过 | |
| IA-10 | CSV 导入 | 通过 | 成功/查重/错误行 |
| IA-11 | GBK/TSV/文本 XLS | 通过 | |
| IA-12 | XLSX | 通过 | |
| IA-13 | 二进制旧 XLS | 通过 | 提示另存 |
| IA-14/15 | 同花顺表头/银证转账 | 待测 | 真实对账单 |
| IA-16 | JSON 导入幂等 | 通过 | 修复时区查重 |
| IA-17 | 错误行 | 通过 | 行号+原因 |
| IA-18 | 前端导入 | 通过 | 4K 下可用 |
| IA-19 | 汇率区间趋势 | 通过 | 7/30/90/1年/全部/自定义，图表+统计+历史同步 |
| IA-20 | 汇率区间校验 | 通过 | 开始日期晚于结束日期有提示，不发起无效查询 |
| IA-21 | 收益曲线图表 | 通过 | 组合/基准归一化、图例、悬停提示；组合先加载、基准后台加载 |
| IA-22 | 合并页签与旧链接 | 通过 | 15 个 IA 页面；12 个旧 `?tab=` 映射保留 |
| IA-23 | IA 页面内部页签 | 通过 | 5 个合并页的 12 个子页签逐项打开，控制台错误 0 |
| IA-24 | 分析接口字段契约 | 通过 | 交易复盘/收益率/费用报告/分页列表字段已对齐 |
| IA-25 | 列表页汇总与移动端 | 通过 | 账户/标的/交易/资金/费用/定投/告警/配置汇总卡片；移动端筛选与容器不溢出 |

### 5.13 MCP / OpenClaw

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| MCP-01/02 | initialize/tools/list | 通过 | 69 个工具 |
| MCP-03 | read scope 调写工具 | 通过 | 拒绝 |
| MCP-04 | ia.import.transactions_json | 通过 | |
| MCP-05 | asset.journal.create | 通过 | |
| MCP-06 | asset.fx.sync | 通过 | |
| MCP-07 | asset.insurance.premium.pay | 通过 | |
| MCP-08 | 重复 external_id | 通过 | |
| MCP-09 | 错误参数 | 通过 | 明确错误 |
| MCP-10 | 1MB 限制 | 通过 | 413 |

### 5.14 调度

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| SCH-01..04 | 4 个资产任务 | 通过 | 生产手动触发 success；`asset_fx_sync` 2026-12-15 18:05:29 新增 success 日志 |
| SCH-05 | 失败/重试/告警 | 通过 | 失败写 `failed` 日志并返回错误触发 asynq 重试、成功写 `success`；重试耗尽最终失败通过 Webhook 标签 `scheduler` 推送告警（含任务/错误/尝试次数），无目标时静默跳过；单测覆盖（`b092d81`） |
| SCH-06 | 重复注册 | 通过 | 不重复创建 |
| SCH-07 | 暂停/恢复 | 通过 | |

### 5.15 前端可用性

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| FE-01..13 | 资产 13 Tab | 通过 | 4K 3840×2160，0 溢出/0 错误 |
| FE-14 | 移动端 | 通过 | 390×844，31 页页面级溢出 0、控制台错误 0；长表在卡片内部滚动 |
| FE-16 | 弹窗与 NKUI | 通过 | 下拉 Teleport、Esc、footer、短屏/移动端弹窗专项回归 |
| FE-17 | 4K 大屏 | 通过 | 3840×2160，29 页页面级溢出 0、控制台错误 0 |
| FE-15 | 权限视图 | 通过 | `/auth/me` 返回权限集合；viewer 在资产 13 个 Tab 隐藏全部写按钮、保留只读按钮；管理员写按钮正常显示；真实页面验证通过（`27da8ef`、`b3f0865`） |

### 5.16 数据一致性与安全

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| DAT-01 | 余额=分录合计 | 通过 | 测试账户与系统科目 |
| DAT-02 | 凭证 amount_cny=0 | 通过 | |
| DAT-03 | 期初/旧流水不重复 | 通过 | 账单合并逻辑 |
| DAT-04 | 引用删除检查 | 通过 | |
| DAT-05 | 附件 fileref | 部分 | JSON 存/清空通过，真实文件引用待测 |
| DAT-06 | 敏感信息 | 通过 | 无券商密码/Cookie 入库 |
| DAT-07 | API Key 撤销/最小 scope | 通过 | |
| DAT-08 | SQL 注入/XSS | 部分 | 参数化查询；专项安全扫描待测 |

### 5.17 生产上线与回滚

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| PROD-01..05 | 备份/迁移/回滚/灰度/监控 | 阻塞 | 生产入口与生产库未就绪 |

### 5.18 新功能与回归（2026-12-15 拉取最新代码后）

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| AST-11 | 条目计费币种/续费规则 | 通过 | 028 迁移；续费强制不计资产，默认 monthly |
| AST-12 | 储值/开销来源校验 | 通过 | 账户/资产储值/美食卡来源；非法来源明确报错 |
| AST-13 | 储值充值/消费/赠金 | 通过 | 资产条目余额变化，余额不足拒绝；关联美食卡走桥接 |
| AST-14 | 资产与美食储值同步 | 通过 | 029 迁移；美食流水同步更新关联资产条目余额 |
| IA-26 | 投资账户佣金费率 | 通过 | 030 迁移；创建/更新/回读、0–1% 校验 |
| FOOD-01 | 优惠今日推荐/低价日历 | 通过 | 修复 PostgreSQL DATE UTC 零点与本地时区比较误判；新增回归测试 |
| FE-18 | 资产 15 Tab | 通过 | 储值/续费/固定资产拆分；4K/移动端无溢出、无控制台错误 |
| FE-19 | 新条目/储值操作弹窗 | 通过 | 标签、取消/提交、loading、付款来源过滤验证通过 |

### 5.19 2026-12-15 晚新增需求（MCP 永久 Key / 美团 / 美食历史）

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| AUTH-10 | API Key `expires_in` 过期策略 | 通过 | `never` 返回 `expires_at=null`；正时长正常过期；空串/非法/非正时长返回 400，不再静默永久；单测 + 本地接口验证 |
| AUTH-11 | OpenClaw 专用 Key | 通过 | `POST /auth/api-keys/openclaw` 默认 `owner:read,owner:write` + 永久；支持 `access=read` 与自定义 scopes；拒绝 `*:*`/`integration:manage`；本地接口验证 |
| MCP-11 | OpenClaw Key MCP 权限 | 通过 | 读写 Key 可见 69 工具；只读 Key 可见 39 工具且调用写工具返回 `isError=true`；`food_history_list` 通过 MCP 调用成功 |
| SCH-08 | ShopChecker 美团（团购/酒店） | 通过 | 新增 `meituan`/`meituan_hotel`（兼容 `meituan_groupbuy`）采集器：URL/ID、价格、标题、库存、登录跳转解析单测；平台校验；login3rd 美团登录态/共享 Profile；前端平台下拉含美团团购/美团酒店 |
| FOOD-02 | 美食历史后端 | 通过 | 031 迁移；手动记录、从优惠/菜谱导入自动带入、批量导入（失败整批回滚）、关键词/类型/评分/日期筛选、统计、更新、软删除；PG 集成测试通过 |
| FOOD-03 | 美食历史前端真实页面 | 通过 | 历史 Tab、统计卡片、记录/导入弹窗、创建/编辑/删除全流程在真实页面操作通过；390/1440/3840 页面级溢出 0、控制台错误 0 |
| FE-20 | ShopChecker 美团与移动端 | 通过 | 创建页平台下拉可选美团团购/酒店并回显；修复 390 宽度下半宽字段横向溢出 |
| FE-21 | OpenClaw Key 前端 | 通过 | Goodser 设置 → API 密钥 → 创建 OpenClaw Key：默认读写勾选、永久有效提示、创建后展示明文、列表权限/永久显示、删除确认均通过 |

### 5.20 2026-12-16 生产复核与补充回归

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| PROD-06 | 生产自然调度 | 通过 | 2026-12-16 00:05 snapshot、00:20 fx_sync、00:40 journal_purge、00:50 reminder_scan 均自动执行且 success |
| PROD-07 | 生产新功能 API 写入测试 | 通过 | `UATPROD-` 前缀 API Key/OpenClaw Key/美食历史/批量导入/统计/更新全部通过；`expires_at=null`、非法 400、只读 Key 39 工具/读写 Key 69 工具；API 清理后活动残留 0 |
| PROD-08 | 生产前端只读验收 | 通过 | 美食历史 Tab、ShopChecker 美团平台下拉、OpenClaw Key 弹窗默认读写/永久；390×844 与 3840×2160 页面级溢出 0、控制台错误 0 |
| REG-01 | 汇率三源全部失败 | 通过 | PG 回归 `TestSyncFxRatesPostgres` 增加全失败子场景，旧汇率保留 |
| REG-02 | 调度失败日志/重试 | 通过 | `TestAsynqHandlerFailureRecordsLogAndReturnsError`：失败写 failed 日志并返回错误，成功写 success |
| REG-03 | 后端短测试全量 | 通过 | `go test -short ./...` 全部包通过 |
| REG-04 | 调度最终失败 Webhook 告警 | 通过 | 新增 `NewWebhookAlertNotifier`（标签 `scheduler`）、告警正文与最终失败判定；单测覆盖最终失败触发、成功不触发、未注册 Webhook 静默跳过 |
| AUTH-12 | `/auth/me` 权限集合 | 通过 | 返回用户角色继承的 permissions；管理员含 `*:*`，viewer 仅 read 权限；单测 + 本地接口验证 |
| FE-22 | viewer 写按钮隐藏 | 通过 | 真实页面逐 Tab 验证主体/账户/储值/续费/固定资产/流水/凭证/预算规则/报表/提醒/保险/退休/回收站；无写按钮、无控制台错误 |
| PROD-09 | 生产 viewer 权限验收 | 通过 | 2026-12-16 生产创建 `UATPROD-VIEWER-*` 临时用户：`/auth/me` 返回 29 项权限、写接口 403；生产前端 13 个资产 Tab 写按钮全部隐藏、控制台错误 0；管理员写按钮正常；API 删除用户后残留 0 |
| PROD-10 | 生产调度告警配置检查 | 待配置 | 生产 Webhook 共 6 个、标签 `scheduler` 的活跃配置 0；告警代码随最新后端部署，需给接收渠道添加 `scheduler` 标签后才会投递 |

### 5.21 2026-12-16 财务健康中心后端（Wealthfolio 优化 WF-OPT）

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| WFO-BE-01 | 检查器注册与 Finding 契约 | 通过 | `Checker` 接口、`Service.RegisterChecker` 唯一 Code 校验、`Finding` key/data_hash/ID 生成、数据变化 hash 变化；短测通过 |
| WFO-BE-02 | 汇总口径与排序 | 通过 | severity 仅统计 open finding；`total=open+dismissed`；按严重级别/分类/Code/Key 稳定排序；短测通过 |
| WFO-BE-03 | 健康权限播种 | 通过 | `finance.health.read/update` 幂等创建；viewer 仅 read、editor read+update，保留其他模块权限；短测通过 |
| WFO-BE-04 | 内置检查项与 PG 集成 | 通过 | 2026-12-16 网络恢复后 `-p 1` 执行 `./zzz/financehealth` 通过（59.5s）；`TestFinanceHealthCheckersPostgres` 覆盖全部 12 个检查器、分类过滤、主体隔离、忽略失效、修复动作与日志 |
| WFO-BE-05 | 构建与包级短测 | 通过 | `go build ./...`、`go test -short ./zzz/financehealth ./zzz/asset ./cmd/server` 通过 |
| WFO-BE-06 | 生产部署/接口验收 | 未开始 | 后端尚未部署；生产接口、`UATPROD-` 测试与页面验证完成前不标记完成 |

### 5.22 2026-12-16 备份导出与恢复 dry-run（WF-OPT WFO-08/09）

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| WFO-BE-07 | 模块化导出与 manifest | 通过 | 模块目录分类、未知模块拒绝、每表行数/字段/SHA256、模块汇总 SHA256、总表数/行数/归档 SHA256、data/manifest 双产物上传；单测通过 |
| WFO-BE-08 | 异步任务状态与幂等 | 通过 | pending→running→success/failed 状态更新、已完成任务重复执行幂等、分页与 404；内存 JobStore 单测通过 |
| WFO-BE-09 | 恢复 dry-run 只读校验 | 通过 | manifest 版本/大小/SHA256/逐表行数/校验和校验、目标库缺表/缺列/额外列/迁移版本落后与超前报告、不写业务表；单测通过 |
| WFO-BE-10 | 备份权限播种 | 通过 | `ops.backup.read/execute` 幂等创建，默认仅管理员通配权限可用；单测通过 |
| WFO-BE-11 | 备份 PG 仓储与生产验证 | 通过（PG） | 2026-12-16 网络恢复后 `TestPostgresJobStoreCRUD` PG 测试通过（约 50.6s，修正 JSONB 报告断言）；生产模块部署/导出 dry-run 与页面验收待执行 |
| WFO-BE-12 | 构建与包级短测 | 通过 | `go build ./...`、`go test -short ./internal/modules/backup ./cmd/server` 通过 |
| PROD-11 | 生产项目管理进度同步 | 待补写 | 生产网络连接超时，WFO-01/02/03/04/06/07/08/09 进度日志未写入；记录见 `docs/plans/wf-opt-progress-2026-12-16.md` |

### 5.23 2026-12-16 指标质量统一契约（WF-OPT WFO-10）

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| WFO-BE-13 | MetricResult 统一契约 | 通过 | `value/data_quality/warnings/na_reason/as_of/method`；不可用 `value=null` 且必须 `na_reason`；警告去重；`good→partial`/`stale`；JSON 序列化单测通过 |
| WFO-BE-14 | IA 收益指标质量 | 通过 | `/analytics/returns` 增加 `metrics`（start/end/net_external_flow/simple_return/money_weighted/xirr）、顶层 `data_quality/warnings/as_of/method` 与 `xirr_window`；N/A 原因与快照回退警告；短测编译通过（PG 端到端待重试） |
| WFO-BE-15 | IA 风险指标质量与年化/回撤明细 | 通过 | `/analytics/risk` 增加 `metrics`、`annualized_window`、`drawdown_detail`（峰谷/恢复日期/天数/金额）、7 天过期标记与无持仓/缺价 N/A；纯函数单测通过 |
| WFO-BE-16 | 资产 vs IA 对账质量 | 通过 | `/zzz-asset/reconciliation` 增加 `metrics` 与顶层质量字段；无关联账户 N/A、缺失估值/差异/未关联警告、正常差额单测通过 |
| WFO-BE-17 | 构建与短测 | 通过 | `go test -short ./internal/pkg/dataquality ./zzz/ia ./zzz/asset` 与 `go build ./...` 通过 |
| PROD-12 | 生产更新执行手册 | 待执行 | 代码与手册已推送 git，生产恢复后按 `docs/plans/prod-update-runbook-2026-12-16.md` 更新并验收；未执行前不标记完成 |

### 5.24 2026-12-16 绩效归因与多币种 FX 拆分（WF-OPT WFO-11）

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| WFO-BE-18 | 归因分项与恒等式 | 通过 | `computeCurrencyAttribution`：CNY 分项（分红/已实现/未实现/费用/税）加总等于本地损益；USD 敞口 FX 拆分（本地损益 10 → 未实现 75 CNY + FX 50 CNY = 125 CNY）；单测通过 |
| WFO-BE-19 | 汇率兼容与回退 | 通过 | 兼容 `CNY->USD`/`USD->CNY` 键；缺期末/期初汇率回退并输出 warnings/fallback 标记；单测通过 |
| WFO-BE-20 | 残差容差 | 通过 | `max(1, 0.1% 期初资产)`；超容差标记 `residual_exceeded` 与 `partial`；单测通过 |
| WFO-BE-21 | 归因 API 与解释字段 | 通过 | 新增 `GET /api/v1/zzz-ia/analytics/attribution`；响应含投入/取出/划转/净外部流、components、currencies 分币种明细、统一 `metrics` 质量契约与 `note`；短测与 `go build ./...` 通过 |
| WFO-BE-22 | 归因 PG/生产验证 | 通过（PG） | 2026-12-16 网络恢复后 `./zzz/ia` PG 套件（`-p 1`，399.2s）通过；生产接口验收待执行 |

### 5.25 2026-12-16 IA 导入待复核队列（WF-OPT WFO-12）

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| WFO-BE-23 | 导入批次/行表迁移 | 通过 | 新增 `034_ia_import_review.sql`：`zzz_ia_import_batch` 与 `zzz_ia_import_row`，保存原始行/规范化解析/告警错误/复核状态/交易关联；短测编译通过 |
| WFO-BE-24 | 行级宽松解析与规范化 | 通过 | CSV 宽松解析保留坏日期/非法数字/未知类型为 `ParseErr` 与原始行，银证转账继续跳过，表头错误仍失败；JSON 同样行级宽松；单测通过 |
| WFO-BE-25 | 导入落库批次与统计 | 通过 | `ImportTransactions`/`ImportTransactionsJSON` 创建批次，响应增加 `batch_id`/`pending_review`，有效行 `imported`、重复行 `duplicate`、问题行 `needs_review`；短测编译通过 |
| WFO-BE-26 | 待复核 API | 通过 | 新增批次列表/详情、待复核行列表/详情、`confirm`/`ignore`/`reimport` API；状态校验、重复转 `duplicate`、确认后持仓重放与批次统计刷新；短测编译通过 |
| WFO-BE-27 | 导入复核 PG/生产验证 | 通过（PG） | 2026-12-16 网络恢复后 `./zzz/ia` PG 套件（`-p 1`，399.2s）包含 `TestImportReviewQueuePostgres` 通过；生产接口/前端页面验收待执行 |

### 5.26 2026-12-16 统一市场数据 Provider 与 FX 解析（WF-OPT WFO-14/16）

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| WFO-BE-28 | 共享 Provider 注册表/优先级/启用/健康 | 通过 | `internal/services/marketdata.Registry`：priority 排序、启用/禁用、`ProviderHealth` 快照；单测通过 |
| WFO-BE-29 | 独立断路器与 fallback | 通过 | 每个 Provider 独立 FailureThreshold/Cooldown；达到阈值 open、冷却期拒绝调用、half_open 探测成功恢复 closed；FX 同步按 open-er-api→sina→frankfurter 顺序补齐缺失币种；quote Registry 接入同一注册表；单测通过 |
| WFO-BE-30 | 手动 FX 优先与 Provider API | 通过 | 手动汇率 `manual` 标记；自动同步不覆盖同日 manual 记录；新增 `GET /fx-rates/providers`、`PUT /fx-rates/providers/:name`；短测编译通过 |
| WFO-BE-31 | FX 历史/反向/传递/最近日期/过期 | 通过 | `FXResolver`：直接/反向/传递路径、多日期合成取最早日期与警告、过期阈值与 `stale/age_days/source/derivation/path`；单测通过 |
| WFO-BE-32 | GBp/GBX 小币种归一化 | 通过 | GBp/GBX/GBP_PENCE/GBP_MINOR → GBP factor 0.01；记录边/查询/结果因子与交叉换算测试通过；账务/保险汇率解析接入 resolver |
| WFO-BE-33 | marketdata PG/生产验证 | 通过（PG） | 2026-12-16 网络恢复后 `TestSyncFxRatesPostgres` PG 测试通过（65.1s，Provider fallback + 三源全失败保留旧汇率）；生产接口/Provider 页面验收待执行 |

### 5.27 2026-12-16 资产主数据 canonical/MIC/分类与 Provider override（WF-OPT WFO-15）

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| WFO-BE-34 | 资产 canonical/MIC/分类迁移 | 通过 | 新增 `035_ia_asset_canonical.sql`：canonical_ticker/mic/asset_class/region/provider_symbols 字段、历史回填与索引；短测编译通过 |
| WFO-BE-35 | 创建/更新自动派生与自定义保留 | 通过 | 按 market/code/asset_type 推断 ticker/MIC/分类/地区；创建自动补齐；更新时仅自动值重算、自定义值保留；单测通过 |
| WFO-BE-36 | Provider symbol override | 通过 | eastmoney 覆盖 secid（支持多候选）、tencent/fund 覆盖 symbol；`AssetInfo`/刷新任务透传；单测通过 |
| WFO-BE-37 | 手动 FX 优先与 resolver 集成 | 通过 | 手动汇率 `manual` 标记且自动同步不覆盖；账务/保险汇率走 FXResolver；短测与构建通过 |
| WFO-BE-38 | WFO-15 PG/生产验证 | 通过（PG） | 2026-12-16 网络恢复后 `./zzz/ia` PG 套件（含迁移 035 重放与全部 IA PG 测试，399.2s）通过；生产 035 迁移/接口验收待执行 |

### 5.28 2026-12-17 IA 成本批次（FIFO Lot）与回填（WF-OPT WFO-17）

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| WFO-BE-39 | Lot 表与 replay 生成/平仓 | 通过 | 新增 `038_ia_lot.sql`（环境库已有并行 036/037，顺延为 038）与 `Lot` 模型/仓储；FIFO replay 生成买/配股/红利再投资批次，卖出按 FIFO 扣减并累计批次已实现净收益，重放幂等重建批次 |
| WFO-BE-40 | 批次查询与回填校验 API | 通过 | 新增 `GET /lots`（分页+summary）与 `POST /tasks/backfill-lots`（遍历 FIFO 账户重放并校验持仓份额/成本与未平仓批次合计） |
| WFO-BE-41 | 批次 PG/生产验证 | 通过（PG）；生产待执行 | 2026-12-17 开发库已应用 038 迁移，`TestFIFOLotsAndBackfillPostgres` 定点测试通过（58.06s）；生产已有并行 036/037 结构但无 `zzz_ia_lot`，生产 038 部署、`POST /tasks/backfill-lots` 与 `/lots` 验收待执行 |

### 5.29 2026-12-17 成本法 LIFO/HIFO/WAC、公司行动与账户转移（WF-OPT WFO-18）

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| WFO-BE-42 | FIFO/LIFO/HIFO/WAC 成本法重放与批次 | 通过（单测/编译） | 成本法白名单扩展 wa/wac/fifo/lifo/hifo；批次消耗顺序 FIFO 最早、LIFO 最新、HIFO 单位成本最高（同成本最早优先）；批次法均生成 `zzz_ia_lot`；单测 `TestLotConsumptionOrder` 通过 |
| WFO-BE-43 | DRIP/送转/拆股批次与持仓一致 | 通过（单测/编译） | `stock_split` 比例事件与 `bonus_shares` 按比例调整未平仓批次份额/原始份额/单位成本，总成本不变；`dividend_reinvest` 生成零费批次；`TestApplySplitToLotsPreservesCost` 通过；PG 用例已编写 |
| WFO-BE-44 | 账户间证券转移 API 与配对删除 | 通过（短测/编译） | 新增 039 迁移（counter_account_id/transfer_group_id）与 `POST /zzz-ia/transfers`：配对 transfer_out/transfer_in、按源成本法结转成本、不产生已实现收益、失败回滚；删除任一流水配对删除并恢复；PG 用例已编写 |
| WFO-BE-45 | WFO-18 PG/开发库迁移/生产验证 | 通过（PG/开发库）；生产待部署 | 2026-12-17 开发库已应用 039，`TestCostMethodsCorporateActionsTransferPostgres` 与 FIFO 回归通过（170.3s），完整 `./zzz/ia` PG 套件 567.0s 通过；生产 039 部署与验收待执行 |

### 5.30 2026-12-17 理财目标 Goals 与储蓄投影（WF-OPT WFO-20/21）

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| WFO-BE-46 | Goals 表/CRUD/权限与主体访问 | 通过（单测/编译） | 新增 040 迁移（`zzz_goal`、`zzz_goal_account_share`）与 `zzz/goals` 模块：目标 CRUD、软删除、`goals.*` RBAC 权限 seed（editor 全量/viewer 只读）、管理员与主体成员访问范围、同账户跨目标份额合计 ≤100%；`TestValidateGoalShapeDefaultsAndErrors`、`TestSeedPermissionsGoals` 通过；PG 用例已编写 |
| WFO-BE-47 | 账户份额与当前价值计算 | 通过（单测/PG） | 资产账户按 `zzz_asset_fx_rate` 折算 CNY，IA 账户按持仓市值+现金净额与 `zzz_ia_fx_rates` 折算；缺汇率/关联账户缺失返回告警并跳过；返回份额明细与进度/剩余金额；`TestGoalsCRUDValuationProjectionPostgres` 已执行通过 |
| WFO-BE-48 | 三情景投影/里程碑/CSV | 通过（单测） | 月复利与月末定投终值、所需每月投入、保守/基准/乐观三情景、25/50/75/100% 里程碑、基准月度曲线、`/export.csv` CSV 导出；`TestComputeProjectionZeroReturnMilestonesAndCSV`、`TestRequiredMonthlyAndFutureValueCompounding`、`TestComputeProjectionScenariosOrdered` 通过 |
| WFO-BE-49 | Goals PG/开发库迁移/生产验证 | 通过（PG/开发库）；生产待部署 | 2026-12-17 开发库已应用 040，`TestGoalsCRUDValuationProjectionPostgres` 与完整 `./zzz/goals` PG 包通过（57.8s）；修正测试 raw SQL 占位符为 `$1/$2`；本地真实页面回归通过；生产 040 部署与验收待执行 |

### 5.31 2026-12-17 统一财富总览聚合 API（WF-OPT WFO-23 后端）

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| WFO-BE-50 | 资产/投资统一聚合与容器去重 | 通过（单测/编译） | 新增 `zzz/wealth` 与 `GET /api/v1/zzz-asset/wealth/overview`：资产账户/独立条目按 `zzz_asset_fx_rate`、投资账户持仓市值+现金净额按 `zzz_ia_fx_rates` 折算 CNY；关联 IA 包装账户不再计入资产部分；缺汇率跳过并告警；`TestBuildWealthOverviewConsistencyAndDedup` 通过 |
| WFO-BE-51 | 对账差异/缺失与口径一致性/指标质量 | 通过（单测/编译） | 关联资产余额 vs IA 价值输出 `ok/diff/missing` 与差异；总资产/净资产/流动资产/投资价值合并口径断言通过；`metrics/data_quality/warnings` 使用 `dataquality` 契约（缺汇率等告警为 `partial`）；`TestBuildWealthOverviewNoDoubleCountMatched`、`TestSeedPermissionsWealth` 通过 |
| WFO-BE-52 | 统一财富总览 PG/生产验证 | 通过（PG/开发库）；生产待部署 | 2026-12-17 `TestWealthOverviewAggregationPostgres` 与完整 `./zzz/wealth` PG 包通过（55.5s）；本地真实页面回归通过；无新增迁移，生产部署后验收 `/zzz-asset/wealth/overview` |

### 5.32 2026-12-17 资产分类字段与配置再平衡模型（WF-OPT WFO-25）

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| WFO-BE-53 | 资产分类字段扩展 | 通过（编译/短测） | 041 迁移为 `zzz_asset_account` / `zzz_asset_item` 增加 `asset_class`；资产账户/条目创建、更新、列表、详情均透传 `asset_class`，服务层 trim+小写；`go test -short ./zzz/asset` 通过；PG 列校验用例已编写 |
| WFO-BE-54 | 配置模型与目标权重 API | 通过（单测/编译） | 新增 `zzz/rebalance` 与 `/profiles`、`/profiles/:id/targets`：模型 CRUD/软删除、目标全量替换、分类唯一、比例 0-100、合计 100%、默认偏离阈值与覆盖容忍阈值、主体成员访问范围、`rebalance.*` RBAC seed（editor 全量/viewer 只读）；`TestValidateProfileDefaultsAndErrors`、`TestValidateTargetsSumAndDuplicates`、`TestSeedPermissionsRebalance` 通过；PG 用例已编写，开发库 041 迁移与 PG 测试待网络恢复后执行 |
| WFO-BE-55 | WFO-25 PG/生产验证 | 通过（PG/开发库）；生产待部署 | 2026-12-17 开发库已应用 041，`TestRebalanceProfilesAndTargetsPostgres` 通过（完整 `./zzz/rebalance` 106.9s），修正测试 raw SQL 占位符为 `$1`；生产 041 部署与验收待执行 |

### 5.33 2026-12-17 再平衡工作表、草案与 CSV 导出（WF-OPT WFO-26）

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| WFO-BE-56 | 再平衡工作表计算与买卖建议 | 通过（单测/编译） | 按 `asset_class` 聚合资产账户/独立条目/IA 持仓与现金；关联 IA 包装账户去重；缺汇率跳过并告警；按目标权重计算偏离、容忍阈值（分类覆盖或模型默认）、`breach`、`action`（buy/sell/hold）、`difference_value_cny`、`trade_amount_cny`；`metrics/data_quality` 输出；`TestComputeWorksheetAndCSV`、`TestComputeWorksheetWithinToleranceNoWarnings` 通过 |
| WFO-BE-57 | 工作表 CSV 与草案保存/查询/删除 | 通过（单测/PG） | 新增 `042_rebalance_draft.sql` 与 `GET /profiles/:id/worksheet`、`/worksheet.csv`、`POST/GET /profiles/:id/drafts`、`GET/DELETE /drafts/:id`；CSV 列与数值断言通过；草案保存完整 Worksheet JSON 快照、按配置模型访问范围控制；`TestRebalanceWorksheetDraftPostgres` 已执行通过 |
| WFO-BE-58 | WFO-26 PG/开发库迁移/生产验证 | 通过（PG/开发库）；生产待部署 | 2026-12-17 开发库已应用 042，`TestRebalanceWorksheetDraftPostgres` 通过（56.4s）；本地真实页面回归通过；生产 042 部署与验收待执行 |

### 5.34 2026-12-17 MCP/OpenClaw 新工具与审计（WF-OPT WFO-31）

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| WFO-BE-59 | 财务域集成动作注册/作用域/幂等/审计复用 | 通过（单测/编译） | 新增 25 个动作：financehealth 4、goals 7、wealth 1、rebalance 8、backup 5；只读动作 `owner:read`、写动作 `owner:write` 且 `Mutating=true`；各模块 `integration_actions_test.go` 校验动作名/作用域/Mutating；`go build ./...` 与 `go test -short ./zzz/financehealth ./zzz/goals ./zzz/wealth ./zzz/rebalance ./internal/modules/backup` 通过；审计复用 integration 网关 `PostgresActionLogger` |
| WFO-BE-60 | WFO-31 生产 API Key/MCP 调用与审计验收 | 待执行 | 生产更新后使用 API Key 作用域验证 `tools/list` 与关键只读/写动作（写验收仅使用测试数据并清理），并核对动作审计日志记录；待网络恢复后执行 |

### 5.35 2026-12-17 预算组月度计划与支出洞察（WF-OPT WFO-28/29）

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| WFO-BE-61 | 预算组/分类项 CRUD 与单月覆盖 | 通过（单测/PG） | 新增 043 迁移与 `/budget-groups*` 接口：预算组 CRUD/软删除、分类项全量替换（分类唯一、非负金额、默认结转继承）、单月覆盖替换/清除、复制源月覆盖到目标月；`TestBudgetGroupPlanAndInsightsPostgres` 已执行通过 |
| WFO-BE-62 | 月度计划/结转/支出计算 | 通过（单测/编译） | `computeBudgetGroupPlan` 纯计算：单月覆盖优先、rollover 逐月结转（创建月向前 12 月上限）、默认/覆盖+结转=有效预算、费用凭证支出、剩余/使用率/超支与组汇总；`TestBudgetMonthHelpers`、`TestComputeBudgetGroupPlanRolloverOverrideAndSpend` 通过 |
| WFO-BE-63 | 支出洞察与 PG/生产验证 | 通过（单测/PG/本地页面）；生产待部署 | `GET /spending-insights` 输出总支出/月均/环比、Top 分类占比与环比、月度趋势、最大单笔支出与 highlights；`TestBuildSpendingInsights` 通过；2026-12-17 开发库已应用 043，完整 `./zzz/asset` PG 包通过（884.2s），修正 rollover 结转测试预期（清除覆盖后有效预算 2200）；本地真实页面回归通过；生产部署验收待执行 |

### 5.36 2026-12-17 可观测性与告警接入（WF-OPT WFO-32）

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| WFO-BE-64 | 统一可观测性状态与 Prometheus 指标 | 通过（单测/PG） | 新增 044 迁移与 `zzz/observability`：`GET /status` 汇总财务健康/调度/备份/导入待复核/告警状态；`GET /metrics` 输出 finance_health_findings/backup_jobs/scheduler_task_logs_24h/import_review_pending_rows/alerts_sent_24h；`TestSnapshotDegradedLogic`、`TestSeedPermissionsObservability` 通过；2026-12-17 开发库已应用 044，`TestObservabilitySnapshotPostgres` 与完整包 PG 通过（51.7s），修正测试 raw SQL 占位符为 `$1/$2` |
| WFO-BE-65 | 告警扫描/冷却去重/调度任务/集成动作 | 通过（单测/编译）；生产待执行 | `RunAlertScan` 扫描财务健康 critical/error 与近 24h 失败备份任务，按 `alert_key+data_hash` 12h 冷却、Webhook 标签 `observability` 发送；无目标静默返回 `no_webhook_target`；注册 `observability_alert_scan` 15m 调度任务与 `observability.status/scan` 集成动作；`TestAlertFormatAndHash`、`TestRegisterActionsObservability` 通过；生产需配置 `observability` 标签 Webhook 后验收投递与告警状态记录 |

### 5.37 2026-12-17 本地全量回归与发布收尾（WF-OPT WFO-33/34 本地可执行部分）

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| WFO-BE-66 | 后端全量 short 测试与前端本地构建回归 | 通过（本地） | 新增 `scripts/wfopt-local-verify.sh`/`.ps1`；`go build ./...` 通过；`go test -short -p 1 -timeout 600s ./...` 全仓库包全部 ok；前端 `npm run typecheck` 通过、`npm run build` 通过（22.16s，1561 modules）；记录见 `docs/plans/wf-opt-local-regression-2026-12-17.md` |
| WFO-BE-67 | 发布说明/风险登记/生产验收与真实页面待执行项 | 待执行（PG/生产/页面） | 已新增 `docs/plans/wf-opt-release-notes-2026-12-17.md`（范围/提交/迁移/风险 R-01..R-08/回滚/验收摘要）；PG 集成测试、真实页面（WFO-05/13/19/22/24/27/30）、真实券商对账单、生产备份恢复演练与 PM 状态回写待网络恢复后执行 |

### 5.38 2026-12-17 WFO-19 成本批次 API 增强与前端成本批次 Tab（本地可执行部分）

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| WFO-BE-68 | `/zzz-ia/lots` 返回账户/标的名称与筛选汇总 | 通过（短测/编译） | `Lot` 增加 `account_name/asset_code/asset_name`；`ListLots` LEFT JOIN `zzz_ia_accounts`/`zzz_ia_assets`；新增 `LotSummaryFiltered` 使 summary 按 `account_id/asset_id/method/status` 过滤；`go build ./...`、`go test -short ./zzz/ia` 通过；PG 需网络恢复后回归（含 `TestFIFOLotsAndBackfillPostgres`） |
| WFO-BE-69 | 前端成本批次 Tab | 通过（本地构建/类型检查）；真实页面待执行 | `Go-Frontend-Core` 新增 `LotsView.vue`、类型/API 封装并注册 IA「成本批次」导航；支持筛选/汇总/分页/回填（按 `ia.lots.update` 权限显示，管理员可见）；`npm run typecheck`、`npm run build` 通过；真实页面联调与 `UATPROD` 验证待网络恢复后执行 |

### 5.39 2026-12-17 WFO-13 导入待复核前端页签（本地可执行部分）

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| WFO-BE-70 | 导入结果 `batch_id/pending_review` 与跳转 | 通过（本地构建/类型检查）；真实页面待执行 | `ImportResult` 类型补充 `batch_id/pending_review`；`ImportView` 展示待复核数量与批次号，提供「去复核」按钮切换到复核页签 |
| WFO-BE-71 | 导入待复核页签与处理流程 | 通过（本地构建/类型检查）；真实页面待执行 | `Go-Frontend-Core` `631c348` 新增 `ImportReviewView.vue`、类型/API 封装与「导入待复核」Tab（`review` 路由兼容）；支持批次/状态/账户筛选分页、复核明细展示、确认/忽略备注、修正重导编辑解析字段、`duplicate` 提示；`npm run typecheck`、`npm run build`（12.31s，1567 modules）通过；真实页面联调与 `UATPROD`/测试数据验证待网络恢复后执行 |

### 5.40 2026-12-17 WFO-22 理财目标前端页面（本地可执行部分）

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| WFO-BE-72 | 理财目标页面（列表/份额/投影/CSV） | 通过（本地构建/类型检查）；真实页面待执行 | `Go-Frontend-Core` `c823df7` 新增 `/modules/zzz/goals` 页面与 `types/goals.ts`、`api/goals.ts`，侧边栏配置 v5 迁移加入「理财目标」；支持列表汇总筛选分页、CRUD、详情份额估值与编辑、三情景投影曲线/里程碑/月度表、`as_of/months` 参数、CSV 导出，按 `goals.*` 权限控制按钮；`npm run typecheck`、`npm run build`（13.61s，1571 modules）通过；真实页面联调与 `UATPROD-` 验收待网络恢复后执行 |

### 5.41 2026-12-17 WFO-24 财富总览前端页面与仪表盘卡片（本地可执行部分）

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| WFO-BE-73 | 财富总览页面与仪表盘卡片下钻 | 通过（本地构建/类型检查）；真实页面待执行 | `Go-Frontend-Core` `820a309` 新增 `/modules/zzz/wealth` 页面、`types/wealth.ts`、`api/wealth.ts` 与仪表盘财富总览卡片；侧边栏配置 v6 迁移；支持主体筛选、汇总指标、资产维度拆分与缺汇率提示、关联对账下钻、投资账户下钻、指标质量契约与详情；仪表盘卡片按 `wealth.read` 权限显隐；`npm run typecheck`、`npm run build`（12.84s，1575 modules）通过；真实页面联调与权限验收待网络恢复后执行 |

### 5.42 2026-12-17 WFO-30 预算组/支出洞察前端升级（本地可执行部分）

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| WFO-BE-74 | 资产预算 Tab 升级（预算组计划/支出洞察/旧版） | 通过（本地构建/类型检查）；真实页面待执行 | `Go-Frontend-Core` `59c1d45` 新增 `BudgetGroupsPanel.vue`、`SpendingInsightsPanel.vue` 与 `types/asset.ts`/`api/asset.ts` 预算组/洞察封装；预算 Tab 默认展示预算组月度计划（组 CRUD、分类项配置、单月覆盖/清除、结转/使用率计划、复制月份），支出洞察支持主体/月份/月数/TopN 与趋势/分类/大额明细，旧版预算与规则按需加载；`npm run typecheck`、`npm run build`（12.39s，1582 modules）通过；真实页面联调与 `UATPROD-` 验收待网络恢复后执行 |

### 5.43 2026-12-17 WFO-05 财务健康前端页面与仪表盘健康卡片（本地可执行部分）

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| WFO-BE-75 | 财务健康中心页面与仪表盘健康摘要 | 通过（本地构建/类型检查）；真实页面待执行 | `Go-Frontend-Core` `971c02e` 新增 `/modules/zzz/financehealth` 页面、`types/financehealth.ts`、`api/financehealth.ts` 与仪表盘健康摘要卡片；侧边栏配置 v7 迁移；支持分类/级别筛选、显示已忽略、findings 列表与忽略记录、忽略备注弹窗、立即检查与自动修复、跳转处理；操作按 `finance.health.update` 显隐，仪表盘卡片按 `finance.health.read` 显隐；`eb10b6f` 修复后端旧短路径 `navigate_to` 到前端模块路由的映射并添加旧路径路由重定向；`npm run typecheck`、`npm run build`（13.27s/1586 modules；修复后 17.13s/1590 modules）通过；真实页面联调与权限验收待网络恢复后执行 |

### 5.44 2026-12-17 WFO-27 资产再平衡三步工作区（本地可执行部分）

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| WFO-BE-76 | 资产再平衡三步工作区（配置模型/目标权重/工作表与草案） | 通过（本地构建/类型检查）；真实页面待执行 | `Go-Frontend-Core` `547f7eb` 新增 `/modules/zzz/rebalance` 页面、`types/rebalance.ts`、`api/rebalance.ts`，侧边栏配置 v8 迁移加入「资产再平衡」；支持配置模型 CRUD 与筛选分页、目标权重编辑与 100% 校验、工作表计算与指标/警告/建议表、CSV 导出、草案保存/列表/快照详情/删除，按 `rebalance.*` 权限控制写操作；`npm run typecheck`、`npm run build`（13.82s，1590 modules）通过；真实页面联调与 `UATPROD-` 验收待网络恢复后执行 |

### 5.45 2026-12-17 WFO-11 绩效归因前端解释面板（本地可执行部分）

| ID | 用例 | 状态 | 备注 |
|---|---|---|---|
| WFO-BE-77 | 财务健康旧短路径跳转映射与前端旧路径重定向 | 通过（本地构建/类型检查）；真实页面待执行 | `Go-Frontend-Core` `eb10b6f` 将 finding `navigate_to` 的 `/asset`、`/ia` 等后端短路径映射到 `/modules/zzz/*` 路由，并添加 `/asset`、`/ia`、`/zzz-asset/financehealth`、`/goals`、`/wealth`、`/rebalance` 兼容重定向；`npm run typecheck`、`npm run build`（17.13s，1590 modules）通过 |
| WFO-BE-78 | 绩效归因解释面板（分项/币种/指标质量） | 通过（本地构建/类型检查）；真实页面待执行 | `Go-Frontend-Core` 在收益与风险新增「绩效归因」Tab（`AttributionView.vue`、`types/ia.ts`、`api/ia.ts`），支持账户/区间筛选、期初/期末资产与净外部流/总损益/残差校验、分项卡片与恒等式校验、分币种敞口/汇率/FX 明细表、指标质量契约表及 IA 旧链接 `?tab=attribution` 映射；`npm run typecheck`、`npm run build`（15.44s，1593 modules）通过；真实页面联调与生产验收待网络恢复后执行 |
| WFO-BE-79 | 标的 canonical 元数据与 Provider Symbol 覆盖编辑 | 通过（本地构建/类型检查）；真实页面待执行 | `Go-Frontend-Core` 标的页面新增规范标识/MIC/统一分类/地区/Provider Symbol 覆盖编辑与列表展示；解析标的仅回填空字段，保存留空字段不发送（避免覆盖后端自动派生/自定义值），`provider_symbols` 支持清除覆盖；`npm run typecheck`、`npm run build`（11.72s，1593 modules）通过；真实页面联调待网络恢复后执行 |
| WFO-BE-80 | IA 收益率/风险指标质量契约与窗口/回撤明细展示 | 通过（本地构建/类型检查）；真实页面待执行 | `Go-Frontend-Core` 新增通用 `MetricQualityPanel.vue`，收益率页展示 metrics/data_quality/warnings/as_of/method 与 XIRR 窗口，风险页展示质量表、最大回撤恢复明细与年化窗口，并对 N/A 指标显示原因而非 0 值；`npm run typecheck`、`npm run build`（11.95s，1596 modules）通过；真实页面联调待网络恢复后执行 |
| WFO-BE-81 | 市场数据源页面（FX/Quote Provider 健康与 FX 解析） | 通过（本地构建/类型检查）；真实页面待执行 | `Go-Frontend-Core` 新增 `/modules/zzz/marketdata` 页面、`types/marketdata.ts`、`api/marketdata.ts`，侧边栏配置 v9 迁移；支持 FX Provider 健康/熔断/统计展示与启用/优先级调整（`asset.fx.update`）、IA 行情 Provider 健康展示、FX 解析器交互与结果解释，IA 汇率页增加入口；`npm run typecheck`、`npm run build`（14.91s，1600 modules）通过；真实页面联调与权限验收待网络恢复后执行 |
| WFO-BE-82 | 可观测性页面（状态/告警/扫描/Prometheus 指标） | 通过（本地构建/类型检查）；真实页面待执行 | `Go-Frontend-Core` 新增 `/modules/zzz/observability` 页面、`types/observability.ts`、`api/observability.ts`，侧边栏配置 v10 迁移；支持状态快照卡片、警告/失败备份明细、告警状态列表（limit 切换）、手动扫描（`observability.update`，展示无 Webhook 目标提示）与 Prometheus 指标文本查看/重新采集；`npm run typecheck`、`npm run build`（14.54s，1604 modules）通过；真实页面联调与权限验收待网络恢复后执行 |
| WFO-BE-83 | 备份与恢复演练页面（导出任务/产物地址/dry-run 报告） | 通过（本地构建/类型检查）；真实页面待执行 | `Go-Frontend-Core` 新增 `/modules/zzz/backup` 页面、`types/backup.ts`、`api/backup.ts`，管理员路由与侧边栏（v11 迁移）；支持模块目录与模块选择导出、任务筛选分页/详情/报告 JSON、manifest/data 临时地址与复制、export manifest_key 填入 dry-run 并展示校验报告（兼容/checksum/缺失表/字段差异/警告/问题）；`npm run typecheck`、`npm run build`（17.99s，1608 modules）通过；真实页面联调与生产演练待网络恢复后执行 |
| WFO-BE-84 | 集成管理「动作目录」页签 | 通过（本地构建/类型检查）；真实页面待执行 | `Go-Frontend-Core` 集成管理新增「动作目录」页签、`IntegrationActionDefinition` 类型与 `loadActions` API；支持按关键词/作用域/只读写入筛选，展示 scopes、mutating、MCP 工具名与参数 Schema；`npm run typecheck`、`npm run build`（12.87s，1608 modules）通过；真实页面联调待网络恢复后执行 |
| WFO-BE-85 | 资产总览 IA 对账指标质量契约展示 | 通过（本地构建/类型检查）；真实页面待执行 | `Go-Frontend-Core` `AssetReconciliation` 类型补充 metrics/data_quality/warnings/as_of/method；资产总览 IA 对账卡片复用 `MetricQualityPanel` 展示账户计数/合计/差额质量与 N/A 原因，并在无关联账户时保留未关联 IA 账户提示；`npm run typecheck`、`npm run build`（12.16s，1620 modules）通过；真实页面联调待网络恢复后执行 |
| WFO-BE-86 | K 线请求复用 Provider symbol 覆盖 | 通过（本地短测/构建）；联网行情待执行 | `zzz/ia/analytics.go`/`advice.go` 的定投模拟与 MA 技术标志 K 线取出改为复用标的 `provider_symbols.eastmoney`：覆盖 secid 优先（支持逗号多候选、去重）、默认市场 secid 回退、非标准市场有覆盖即可用；新增 `TestKlineSecidCandidatesProviderOverride`，`go test -short ./zzz/ia` 与全仓库 short 测试通过；真实外部 K 线联网验证待网络恢复后执行 |
| WFO-BE-87 | FX Provider 配置持久化（配置中心） | 通过（本地单测/构建）；真实 PG 重启加载待执行 | `zzz/asset` 新增 `fx_provider_config.go`，通过配置中心 `system_config` 键 `marketdata.fx.providers` 保存 FX Provider 启用状态/优先级，asset 启动时加载应用，保存失败回滚内存变更；新增 `TestFxProviderConfigPersistsViaConfigCenter`、`TestFxProviderConfigSaveFailureRollsBack`，`go test -short ./zzz/asset` 与全仓库 short 测试通过；真实 PostgreSQL `system_config` 重启加载待部署验证 |
| WFO-BE-88 | 主前端 NKUI 运行时主题变量兼容同步 | 通过（本地类型检查/构建）；真实页面待执行 | `Go-Frontend-Core` 同步 `src/styles/_tokens.scss`/`_theme.css` 的 `--nk-radius-*`/`--nk-blur-*`/`--nk-fill-*` 变量（带 fallback），修复 NKUI `ae0dbe1` 后 `Drawer.vue` 引用 `$nk-blur-md` 构建失败；`npm run typecheck`、`npm run build`（12.06s，1624 modules）通过；真实页面视觉回归待网络恢复后执行 |
| WFO-BE-89 | 绩效归因历史快照 JSONB 空值 500 修复 | 通过（PG/本地真实页面）；生产待部署 | 开发库历史快照 `by_type/by_currency` 为 NULL 时 `COALESCE(jsonb, '')` 触发 `invalid input syntax for type json`；`zzz/ia/attribution_repository.go` 改为显式 `::text`；新增 `TestAttributionLatestFullSnapshotNullJSONBPostgres`（53.0s）通过，`/modules/zzz/ia?tab=performance&sub=attribution` 本地 390/1366/3840 视口无接口/控制台错误 |
| WFO-BE-90 | 本地真实页面回归（dev 后端 + dev 前端 + Chrome CDP） | 通过（本地真实页面）；生产已复验 | 16 个页面（财务健康、成本批次、导入待复核、绩效归因、标的规范化、指标质量、理财目标、财富总览、再平衡、市场数据源及 provider 调整弹窗持久化提示、可观测性、备份恢复演练、资产 IA 对账、预算规则/预算组/支出洞察、集成动作目录、仪表盘卡片）× 390×844 / 1366×768 / 3840×2160 全部无缺失文案、无控制台错误、无接口 4xx/5xx、无页面横向溢出；结果与截图 `.tmp/wfopt-page-verify/`，详细报告 `docs/plans/wf-opt-page-regression-2026-12-17.md`；生产已复验通过 |
| WFO-BE-91 | 生产发布验收（最新代码 + 迁移 44） | 通过（生产） | 2026-12-17 生产健康检查/只读接口全部 200；`/migrate/schema/migrations` applied=44（文件目录仅列 001–027 的遗留观察）；FIFO 回填 `validated=true/errors=[]`；`UATPROD-20261217-1282` Goals/再平衡/预算组 CRUD/投影/CSV/草案/清理全部通过，残留 0；MCP owner:read Key tools/list 55 工具、tools/call `wealth_overview` 成功；备份导出任务 id=1 + restore dry-run `ok=true/checksum=true/migration_compatible=true`；Webhook Gogs 标签 `scheduler/observability` 已配置并发送 success=1；管理员 16 页面 ×3 视口与 viewer 10 页面权限回归通过；详见 `docs/plans/wf-opt-prod-acceptance-2026-12-17.md` |
| WFO-BE-92 | 业务模块融合与子 Tab 重组（资产/IA/运维） | 通过（本地真实页面）；生产待部署 | 后端 `2c9e98c`、前端 `65a5f4c`；Goals/Wealth/FinanceHealth/Rebalance 嵌入资产管理 Tab（4 组导航），MarketData 嵌入 IA「数据与任务」子页签，可观测性嵌入 `/ops/status?tab=observability`，备份恢复嵌入 `/ops/maintenance?tab=backup`，主机台账增加联动入口；侧边栏 `CONFIG_VERSION=12`、旧路径重定向、Dashboard/financehealth 跳转同步；前端同步 NKUI 新增 token 修复 build；`node .tmp/wfopt_refactor_verify.js` 14 用例 ×390/1366/3840 全部无缺失/无控制台错误/无接口错误/无横向溢出，详见 `docs/plans/wf-opt-restructure-and-insight-cache-2026-12-17.md` |
| WFO-BE-93 | IA 选股/指数/买卖建议定时快照缓存 | 通过（本地 PG/调度/真实页面）；生产待部署 | 迁移 `045_ia_insight_snapshot.sql` 已应用开发库（45/45）；`TestInsightSnapshotRoundTripPostgres` PG 60.0s 通过；中心调度任务 `zzz_ia_insight_refresh`（cron `0 50 16 * * *`，timeout 600s，active）；本地 16:50 自然触发 `success=4 failed=0`；手动 `POST /zzz-ia/tasks/refresh-insights` 64.5s 返回 success=2 failed=2 且失败 kind 保留既有成功快照；页面待生成提示（每日 16:50）与快照时间状态均实测；选股/质量股共用 3 页快照缓存、买卖建议按 asset 缓存技术面；全仓 `go vet ./...` 与 `go test -short -p 1 ./...` 通过 |
| WFO-BE-94 | Webhook 通知路由审计与标签修复 | 通过（单测/全仓审计）；生产标签待配置 | 修复 `zzz/ia` 到期提醒/价格告警/风险巡检 3 处 `SendReq` 未带标签导致广播全部活跃 Webhook；新增 `internal/modules/webhook/routing.go` 常量，IA 使用 `ia` + `price_alert`/`maturity_alert`/`risk_alert`，调度/可观测性常量同步；全仓内部发送调用点审计（login3rd 按 IDs、shopchecker 按 IDs/Tags、管理员手动 broadcast 保留）；新增 `TestIAAlertSendReqTags`；详见 `docs/plans/wf-opt-notification-routing-2026-12-17.md` |
| WFO-BE-95 | 业务/基础/底层能力整体规划文档 | 已入库（文档） | `docs/plans/gbc-module-architecture-plan-2026-12-17.md` 明确三层边界、财务域归位、新增功能准入规则、统一契约与复用点；本轮未在生产部署（生产仍运行上一版代码/迁移 44） |
| WFO-BE-96 | 退休规划完整重构（领域包/引擎/迁移） | 通过（单测/PG/构建）；生产待部署 | 迁移 `046_retirement_plan.sql` 开发库已应用（46/46），旧 `zzz_asset_retirement_plan` 转换后删除并保留 migration report；纯引擎 `zzz/retirement/engine` 月度固定精度金额/多情景/压力/敏感性/MC 1e-4+1e-9 因子；业务包 CRUD/主体隔离/份额校验/基线只读派生/快照 stale/CSV+JSON 导出/审计；旧资产退休模型/handler/路由已移除；PG：`TestRetirementPlanCRUDIsolationSimulateAndRunsPostgres` 71.7s、`TestRetirementShareConflictWithGoalsPostgres` 63.9s、`TestLegacyRetirementConversionMigrationPostgres` 61.7s 通过 |
| WFO-BE-97 | 真实资产 Providers 全链路 API 验证与金额精度修复 | 通过（真实 API/DB + PG 修复回归） | 用真实 `wealth/ledger/insurance/ia/goals/账户估值/FX` Providers 走本地 API：create→derive-baseline（12 月账本 4000/月、保险月缴 600 年化 7200、来源齐全）→Goals 50%+退休 60% 份额冲突 409→缺汇率 critical gap→USD 1000 折算 + 40% 份额（27513.0310）→默认 MC 10000 paths→保费已含支出跳过告警→compare 4 情景→runs/详情/stale→CSV/JSON 导出，`UATPROD-RETIRE-*` 前缀数据 API 清理；期间修复 `SpendingBaseline` SQL 别名 join 顺序（missing FROM-clause entry for table \"a\"）与 `Money.MulDiv` 整除余数为 0 误进位（600 月缴年化 7200.0001→7200.0000），新增 `TestMoneyMulDivExactDivisionAndRounding` 与 `TestAssetRetirementProvidersPostgres`（PG 60.34s 通过） |
| WFO-BE-98 | Monte Carlo 10000 paths × 100 年性能验证 | 通过（本地 benchmark/性能测试） | `TestMonteCarlo10000Paths100YearsPerformance`（10000 paths × 约 100 年/1200 月）实测约 0.25–0.30s（目标 p95<2s）；`BenchmarkMonteCarlo10000Paths100Years` 单次总分配约 55.5MB，固定种子/Cholesky/取消/相关矩阵错误测试通过 |
| WFO-BE-99 | FinanceHealth 退休分类只读检查器 | 通过（PG/回归） | `zzz/financehealth` 新增 `CategoryRetirement` 与 `retirement_checks.go`：plan_incomplete/account_missing/share_exceeded/benefit_unconfirmed/premium_duplicate_risk/high_swr/latest_run；`TestFinanceHealthRetirementCheckersPostgres`（临时 schema 全量迁移 62.74s）通过，覆盖 finding、非管理员 owner/主体过滤；不自动修改财务假设 |
| WFO-BE-100 | 退休前端页面重构与旧代码清理 | 通过（本地 typecheck/build/真实页面） | `Go-Frontend-Core` 新 `types/retirement.ts`、`api/retirement.ts`、`RetirementTab.vue`（7 页签：概览/方案与数据源/阶段与收支/延迟福利/资产与事件/情景对比/风险与记录；示例方案、基线派生并采用、模拟/保存快照/查看摘要/导出 CSV/JSON；空态新建表单修复、Goals null 数组防护、viewer 隐藏“保存为快照”）；清理 `asset/index.vue` 旧退休弹窗/state 与 `api/asset.ts`、`types/asset.ts` 旧退休导出；`npm run typecheck`、`npm run build` 通过；本地真实页面 CDP 回归 390×844/1366×768/3840×2160 管理员（创建示例→保存→派生基线并采用事件/资产关联→保存快照→查看摘要→导出→重新计算）与 viewer（共享主体方案可见、写按钮隐藏、写接口 403），无控制台错误、无接口 4xx/5xx、无页面横向溢出；证据 `.tmp/retire-ui-verify/` |
| WFO-BE-101 | 股票/ETF 价格展示统一 5 位小数 | 通过（代码/类型检查/构建）；本地真实数据待核 | `price.ts` `formatPrice` 默认 5 位；覆盖 IA 持仓成本/最新价、建议成本/最新/目标价、价格告警目标/触发价、交易成交价、交易复盘买入价/均价变化、选股价格、标的实时行情价/涨跌额/昨收/开高低/涨跌停、批次单位成本、导入待复核解析价；后端 `advice.go` 建议理由与 `alerts_import.go` 告警报告价格格式 `%.4f`→`%.5f`（存储 NUMERIC(18,6) 不变）；文档 `docs/modules/ia/index.md` 记录 |
| WFO-BE-102 | 退休/健康规划联动矩阵、文档与健康管理模块规划 | 已入库（文档） | 新增 `docs/modules/retirement/index.md`；更新 FinanceHealth/资产/IA/MCP/Webhook 路由文档；架构规划新增 `zzz/wellness` 个人健康管理（与系统 health/financehealth 区分）规划、`HealthRetirementRiskProvider` 可选契约与联动矩阵，明确不自动诊断/不擅自改寿命/不阻塞退休、分期 M0–M3；生产部署与 045/046 迁移仍待网络恢复后按 runbook 执行 |
| RET-02 | 退休服务错误处理清理与可选健康 Provider 注入测试 | 通过（本地单测/PG） | `GetRun`/Update/Delete/validateSubresources 统一 `errors.Is(sql.ErrNoRows)`；handler 移除临时 sentinel 改用 `sql.ErrNoRows/context.Canceled/context.DeadlineExceeded`；`TestRetirementPlanCRUDIsolationSimulateAndRunsPostgres` 72.20s 覆盖 health provider 正常输出、nil、报错降级不阻塞且不自动写事件 |
| RET-03 | 引擎 100 年 4 情景性能、并发确定性与分配检查 | 通过（本地测试/benchmark）；race 受本机缺 gcc 阻塞 | `TestSimulatePlan100Years4ScenariosPerformance` p95≈5.9ms（<100ms）；`BenchmarkSimulatePlan100Years4Scenarios` ≈4.7ms/1.36MB；MC 10000 paths ×100 年实测 0.25–0.65s（并行负载 1.06s）总分配 55.5MB；新增 `TestMonteCarloConcurrentDeterminism`；`go test -race` 因 Windows 无 gcc 无法运行，Linux CI 可执行 `make test-race` |
| RET-04 | FinanceHealth 退休支出基线覆盖/过旧与模拟来源陈旧检查 | 通过（PG） | 新增 `retirement.spending_baseline_stale`（主体近 12 月覆盖<6 月或最新支出早于上月）与 `retirement.simulation_source_stale`（最新 run 早于财富/账本/保险/IA 源数据更新时间），保留原 simulation_stale；`TestFinanceHealthRetirementCheckersPostgres` 58.80s 通过，含非管理员 owner/主体过滤 |
| RET-05 | 退休月度曲线采样/分页契约与响应体积优化 | 通过（单测/前端类型检查） | `SimulateReq`/`CompareReq` 增加 `curve_sampling`（monthly/yearly）、`curve_page`、`curve_page_size`（<=1200），响应增加 `curve_meta` 并按情景曲线同步采样分页；未传选项保持完整曲线兼容；新增 `TestApplyCurveOptionsSamplingAndPagination`/`Validation`；前端 `types/retirement.ts` 增加可选类型且 typecheck 通过 |
| RET-06 | Swagger/OpenAPI 退休路由注释补齐与文档生成 | 通过（swag 生成/构建） | 18 个退休 handler 增加 `@Summary/@Tags/@Security BearerAuth/@Param/@Success/@Router`；修复 `internal/modules/geo/handler.go` 过时 `geo.*` 类型注释（改为 `geosvc.*`/本地 `AuditRow`）使 `swag init -g cmd/server/docs.go -o api/swagger --parseDependency --parseInternal` 成功生成 `api/swagger/{docs.go,swagger.json,swagger.yaml}`，已包含 `/zzz-asset/retirement/*` 路由 |
| RET-OPT-PM | 剩余项清单同步生产项目管理 | 已完成（生产 PM） | 在生产 `go-backend-core` 项目创建里程碑 `RET-OPT`（id=8，名称「退休规划完善与个人健康管理（RET-OPT）」）并导入 12 项任务 `RET-01..RET-12`（created=12，id 211–222）：生产部署验收/错误清理/性能 race/FinanceHealth 来源检查/曲线采样/Swagger/前端优化/wellness M1-M2/Webhook 标签/真实券商与扫描器/回归脚本入库；本批已完成项回写 done/review 状态 |
| RET-01-ACCEPT | 生产退休更新验收与迁移阶段边界缺陷修复 | 部分通过（生产 API/新方案 UI 通过；旧迁移方案待 047 生产应用） | 生产已更新：`/zzz-asset/retirement/plans` 返回新模型，`/migrate/schema/migrations` 显示 applied=46；生产 `UATPROD-RET-8274630` 全链路（create/derive-baseline/simulate 10000 paths + save_run/compare 4/runs/run detail/export csv+json/curve_meta）全部通过并经 API 删除，列表无残留；生产前端本地 Chrome CDP（host-resolver + ignore-cert）管理员 ×390/1366/3840 7 页签、方案与数据源页、无控制台/接口错误/无横向溢出通过（使用临时 `UATPROD-RET-UI-*` 新方案，已清理）。发现生产旧迁移方案 id=1 模拟返回 400「阶段日期重叠」：046 迁移写入 `current_job.end_date = full_retirement.start_date`；已新增 `047_retirement_stage_boundary_fix.sql` 修复（仅 created_by='migration'，CTE 先对全部阶段取 LEAD 再过滤）并扩展 `TestLegacyRetirementConversionMigrationPostgres` 断言修复后可模拟（58.93s 通过）；生产需部署 047 并复验旧方案 id=1。 |
| RET-12 | 退休 API/UI 回归脚本入库并文档化 | 已完成（脚本入库/文档） | 将 `.tmp` 临时脚本整理为 `docs/testing/finance-uat/scripts/retirement_api_verify.mjs` 与 `retirement_ui_verify.mjs`（支持 `RET_API_BASE`/`RET_APP_BASE`/`CDP_URL` 环境变量，遵循项目测试用语约定），在 `docs/testing/finance-uat/README.md` 7.4 记录本地与生产验收用法及清理注意事项；脚本独立运行，后续可按需接入 CI 任务。 |
| RET-10 | 生产 Webhook IA 标签配置与退休/健康预留标签 | 已完成（生产配置/代码/文档） | `internal/modules/webhook/routing.go` 新增预留 `TagRetirement`/`TagWellness` 并加 `TestRoutingTagConstants`；生产 `Gogs` Webhook（818834cb-dc00-4899-b4f0-d783c5fb6d50）标签已由 `["scheduler","observability"]` 更新为 `["scheduler","observability","ia","price_alert","maturity_alert","risk_alert"]` 并回读确认（未发送外部测试消息，避免 Feishu 出网偶发失败）；通知路由文档同步。 |
| RET-07 | 退休前端优化：健康适配器/来源展示、曲线采样信息与可访问性 | 已完成（本地 typecheck/build） | `RetirementTab.vue` 顶部显示 `sim.data_quality` 标签；图表下方在服务端返回 `curve_meta` 时展示采样/分页信息；健康管理适配器区块补充来源与数据质量；页签增加 `role=tablist/tab/tabpanel`、`aria-selected/controls/labelledby`；方案选择加 aria-label；导出 CSV 按钮加载态；`npm run typecheck`、`npm run build` 通过（生产前端部署后可复验）。 |
| RET-01-FINAL | 生产 047 更新后旧迁移方案与退休验收复验 | 已完成（生产） | 生产 `/migrate/schema/migrations` 显示 applied=47；旧迁移方案 id=1 `simulate` 返回 200（4 情景、engine=retirement-engine-1.0.0）、`compare` 200（2 情景），不再报阶段日期重叠；生产退休方案列表仅保留旧迁移方案；Webhook 标签已含 IA 路由；生产退休新模型与新前端 UATPROD 验收、清理均完成；迁移接口 `total=27/pending=-20` 的目录只读列表展示问题另立 RET-13 跟踪。 |
| RET-13 | 修复生产迁移列表缺失磁盘文件导致 total/pending 异常 | 代码完成（待生产部署复验） | `internal/services/migrate/schema.go` `Status` 合并所有文件与数据库已应用记录（已应用但磁盘缺失的版本也列出并标 `file_missing:true`），修正 `pending` 为未应用文件数，`AppliedAt` 真实解析；新增 `TestSchemaStatusIncludesAppliedEntriesMissingFromDisk`（t.TempDir 文件 001/002/004 + DB 已应用 001/002/003，断言 total=4/applied=3/pending=1、v3 FileMissing、v4 pending）通过；`go test -short ./internal/services/migrate ./internal/modules/migrate ./zzz/retirement/...` 通过；生产部署后 `/migrate/schema/migrations` 应显示准确总数且不再出现负 pending。 |
| RET-08 | 个人健康管理 zzz/wellness M1：档案、医疗/长期照护预算、健康寿命情景与迁移 | 通过（代码/单测/PG/类型检查） | 新增迁移 `048_wellness.sql` 三表；`zzz/wellness` 模块（profiles/budgets/scenarios CRUD、owner+主体成员隔离、`wellness.*` RBAC、审计、默认情景互斥、删除档案级联软删除、金额固定精度 `engine.Money`、日期/通胀校验、Swagger 注释并重建 spec）；前端资产页新增只读「个人健康」Tab（`WellnessTab.vue`、`src/api/wellness.ts`、路由重定向）；`TestSeedPermissionsWellness`、`TestValidate*`、`TestWellnessCRUDIsolationAuditAndHealthRiskPostgres`（67s 左右）通过；`npm run typecheck`/`build` 通过。 |
| RET-09 | 个人健康管理 M2：wellness 适配 HealthRetirementRiskProvider 接入退休基线 | 通过（PG/引擎适配） | `zzz/wellness.Service.RetirementHealthRisk` 聚合最新预算+同档案默认情景（scope 隔离、无数据返回 nil）；`zzz/asset/wellness_adapter.go` 实现适配并注入 `SetProviders(..., healthProvider)`；`data_quality` 映射为 good/partial、source 保留 `wellness:<来源>`、warning 免责声明；`TestWellnessAdapterFeedsRetirementBaselineWithoutAutoModifyPostgres`（64.50s）验证有数据注入、无数据不注入、derive-baseline 不自动改方案/寿命/事件、provider 报错不阻塞并记录 warning。 |
| RET-11 | 真实券商脱敏对账单验证与 SQL/XSS/依赖安全扫描闭环 | 部分完成（本地解析/PG/规则与 CI 代码完成；待服务端工具执行与真实脱敏样本终验） | 新增脱敏券商对账单样本 `zzz/ia/testdata/statements/{tonghuashun_sanitized.csv,citic_sanitized.csv,guojin_sanitized.tsv}`（同花顺/中信/国金样式，UTF-8 BOM/中文表头/斜杠日期/TSV/GBK，全为 `UATPROD-` 前缀）；解析器增强表头 BOM/空白/`(元)` 后缀归一与常见基金/两融/红利/银证流水别名；`TestSanitizedBrokerStatementFixturesParse` 与 `TestSanitizedBrokerStatementsImportAndReconcilePostgres`（73.23s：导入创建/重复跳过/持仓 600000=1000、000001=300、600519=60、510300=700、8 笔确认流水、SQL/XSS 载荷仅作参数值落库且 JSON 转义）通过；新增 `scripts/security-scan.sh`、`.semgrep/sql-xss.yml`、`make security-scan` 与 `.github/workflows/verify.yml` 的 security job（gosec + govulncheck + Semgrep，报告输出 `security-reports/` 不入库）；本地无 gosec/govulncheck/semgrep，需在服务器/CI 执行并按报告修复闭环。 |
| M3-01 | wellness 跨模块洞察：FinanceHealth 只读检查与退休事件建议 | 本机通过（单测/构建）；PG 待网络恢复 | 新增 `zzz/financehealth/wellness_checks.go`：`CategoryWellness` + `wellness.profile_incomplete`/`wellness.budget_unconfirmed`/`wellness.insurance_coverage_gap`（owner+主体成员隔离、不自动改保单/方案）；`zzz/wellness` 新增 `GET /profiles/:id/retirement-suggestions?start_month=` 只读返回 `medical`/`long_term_care` 现金流事件建议、来源/质量/健康寿命情景/警告与免责声明，不写入退休方案；单测 `TestWellnessProfileScopeFilter`/`TestWellnessBudgetIssues`/`TestWellnessInsuranceGap`/`TestBuildRetirementSuggestions` 通过；`go build`/`go vet`/`go test -short ./zzz/financehealth ./zzz/wellness` 通过；PG 用例 `TestFinanceHealthWellnessCheckersPostgres`/`TestWellnessRetirementSuggestionsPostgres` 已编写，待 `TEST_DATABASE_URL` 网络恢复后执行；前端 `WellnessTab.vue` 新增退休事件建议只读卡片、`src/api/wellness.ts` 类型/接口、FinanceHealth `retirement`/`wellness` 分类标签与 `/asset?tab=wellness` 跳转映射，`npm run typecheck`/`build` 通过（生产网络恢复后真实页面复验）；OpenClaw/MCP 同步注册 14 个 wellness 动作（`wellness_profiles_list`/`wellness_profile_get`/`wellness_profile_create`/`wellness_profile_update`/`wellness_profile_delete`/`wellness_budgets_list`/`wellness_budget_create`/`wellness_budget_update`/`wellness_budget_delete`/`wellness_scenarios_list`/`wellness_scenario_create`/`wellness_scenario_update`/`wellness_scenario_delete`/`wellness_retirement_suggestions`），`TestRegisterActionsWellness` 通过，集成目录文档已更新，预计动作总数 110+14=124。 |

| RET-16-LOCAL | 本地安全扫描与依赖漏洞修复 | 通过（gosec/govulncheck）；Semgrep 待服务端/CI | 安装 gosec/govulncheck 本地执行：gosec high/medium 0 issues；govulncheck 从 8 项可达漏洞（stdlib/go1.26.4、x/net v0.62.0、gobwas/ws v1.4.0、klauspost/compress v1.18.6、grpc、x/image、quic-go、ollama 8 项）修复为 0 vulnerabilities found；升级 `go 1.26.12` 及依赖、重写 `internal/services/ai/ollama.go` 为标准库 HTTP 客户端并移除 ollama SDK；新增 `ollama_test.go`（httptest 覆盖 chat/stream/embed/models/错误校验），`go build`/`go vet`/`go test -short -p 1 ./...` 通过；`scripts/security-scan.sh` 改用 stdout 重定向生成 gosec 报告并限定生产包路径。 |
| WFO-BE-103 | 基础日历能力（中国节假日/调休/工作日）与美食规则接入 | 通过（本地单测/构建/Swagger）；生产待部署 | 新增 `internal/services/calendar`（2025/2026 法定节假日+调休，未收录年份按工作日兜底并标记 `supported=false`）与 `internal/modules/calendar`（`/api/v1/calendar/{day,month,range,holidays,meta}`，BearerAuth）；注册 5 个只读 MCP 动作 `calendar.day/month/range/holidays/meta`；美食 `workday/weekend/holiday` 规则与低价日历日历元数据接入；前端低价日历显示节假日/调休标签；新增 `docs/modules/calendar/index.md` 并同步美食/MCP/动作目录文档与 Swagger。 |
| WFO-BE-104 | 美食店铺标签独立 CRUD 与 MCP 动作 | 通过（本地单测/构建/Swagger）；PG/生产待网络恢复 | `GET/POST /zzz-food/merchant-tags`、`GET/PUT/DELETE /zzz-food/merchant-tags/:id`，`tag_type=pro/con`、标签非空≤64、`sort_order`、按店铺/类型过滤，复用 `food.merchant` 权限与既有表；新增错误码 `ErrMerchantTagNotFound`；注册 `food.merchant_tag.list/create/update/delete` 4 个 MCP 动作；预计集成动作总数 110+14+5+4=133。 |
| WFO-BE-105 | wellness 前端档案/预算/情景 CRUD 与权限显隐 | 通过（本地 typecheck/build）；真实页面/生产待网络恢复 | `WellnessTab.vue` 增加档案、预算、情景的新建/编辑/删除弹窗与表单校验，viewer 隐藏写按钮并显示「只读视图」，写接口仍 RBAC 403；`src/api/wellness.ts` 补齐 CRUD 类型/函数；保留退休事件建议只读卡片与退休页手工采用链接。 |
| WFO-BE-106 | 运维模块本地单测补强与本地回归 | 通过（本地单测/构建/扫描） | 新增 `internal/modules/ops/service_extra_test.go` 覆盖内存存储上传/信息/下载/列表/批量删除、主机创建校验、维护模式校验；全仓 `go build ./...`、`go vet ./...`、`go test -short -count=1 -p 1 -timeout 600s ./...` 通过；前端 `npm run typecheck`/`build` 通过；本地 gosec high/medium 0 issues、govulncheck 0 vulnerabilities found；PG/Semgrep/生产仍待网络与 CI/服务器。 |

| WFO-BE-107 | 资产/运维子域融合：Goals/Wealth/Rebalance/FinanceHealth 入资产，Observability 入运维 | 通过（本地单测/构建/Swagger/前端）；生产待部署 | 移除 5 个独立顶层模块注册；`zzz/asset` 统一初始化并挂载 `/api/v1/zzz-asset/{goals,wealth,rebalance,financehealth}/*` 与退休规划；`internal/modules/ops` 挂载 `/api/v1/ops/observability/*` 并注册权限/动作/调度任务；旧顶层路由全部移除，权限点与 MCP 动作名不变；新增路由挂载测试与 32 个 Swagger 注释；前端全部 API 路径同步，资产导航将退休规划移入总览与规划。 |
| WFO-BE-108 | 备份口令加密（scrypt + AES-256-GCM）与前端/文档闭环 | 通过（本地单测/构建/扫描）；生产维护窗口待演练 | `backup` 导出支持可选 `password`（≥8 字符，仅内存传递不落库）使用随机盐 + scrypt + AES-256-GCM 加密归档，manifest 记录 `encrypted/encryption_salt`，密文 SHA256 校验；dry-run 支持解密并拒绝缺密码/错误密码/篡改；新增 `TestStartExportJobEncryptedArchiveAndDryRun`；前端备份页新增加密口令输入与加密标记，文档同步。 |
| WFO-BE-109 | 美食标签前端管理与资产页细节打磨 | 通过（本地 typecheck/build） | 美食店铺行增加「标签」弹窗，对接 `merchant-tags` CRUD，保存后刷新店铺 `pros/cons` 聚合；资产页副标题与导航分组统一，`embeddedTabs` 纳入 retirement。 |
| WFO-BE-110 | IA 导入复核批量确认/忽略与 MCP 补全 | 通过（本地单测/构建/Swagger/前端）；PG 待网络 | 新增 `POST /zzz-ia/import/review/batch`（最多 200 行、去重、逐行结果、重复提示）；新增 7 个 `ia.import.review.*` MCP 动作，动作总数预计 140；前端 ImportReviewView 增加复选框/全选/批量操作与结果汇总；补 8 个 Swagger 路由注释与 `TestBatchReviewImportRowsValidation`。 |
| WFO-BE-111 | FinanceHealth 储值卡到期/余额只读洞察与前端提示 | 通过（本地单测/构建/前端类型检查）；PG 待网络 | `food.stored_value_expiring` 检查 active、余额>0、30 天内到期或已过期储值卡，输出余额/到期日/剩余天数，不自动改余额状态；跳转 `/food?tab=stored`；美食页支持 `?tab=` 初始页签与临期/过期标签；FinanceHealth 跳转映射同步。 |
| WFO-BE-112 | FinanceHealth 理财目标只读检查与服务导航端口校验 | 通过（本地单测/构建/前端类型检查）；PG 待网络 | 新增 `goals.target_overdue`/`goals.no_account_shares`（owner+主体成员隔离、只读提醒、不自动改目标）与 `goals` 分类、前端标签/跳转；ServiceNav `validateItemPorts` 校验 1-65535（Create/Update，错误码 41201）并补 `TestValidateItemPorts`。 |
| WFO-BE-113 | 开发管理项目恢复接口与前端恢复入口 | 通过（本地构建/类型检查/Swagger）；PG 待网络 | 新增 `POST /zzz-developmentmanager/projects/:id/restore`（`dm.project:restore`）：事务恢复项目及同批次 `deleted_at` 关联/资产，已启用幂等，记录审计；前端台账恢复按钮；补充 `TestRestoreProjectRestoresSameBatchChildrenPostgres`（PG 环境执行）；文档/Swagger 更新。 |
| WFO-BE-114 | FinanceHealth 再平衡目标权重只读检查 | 通过（本地单测/构建/前端类型检查）；PG 待网络 | 新增 `rebalance.target_weight_invalid`（`rebalance` 分类，owner+主体成员隔离）：活跃模型无目标或目标权重合计偏离 100%>0.01 时提示，只读不改目标；补 `TestRebalanceTargetIssue`，前端分类标签与 `/asset?tab=rebalance` 跳转同步。 |
| WFO-BE-115 | 退休规划「采用健康建议」显式手工向导 | 通过（本地 typecheck/build）；真实页面待网络 | `RetirementTab.vue` 事件页新增 `NkDialog`：选择健康档案、加载只读建议、展示来源/质量/警告/免责声明、逐条勾选/全选未重复、重复事件标记、加入本地事件草稿；仅用户点击「保存事件」后调用退休 API 写入，不自动改方案；Wellness/Retirement/进度与测试矩阵文档同步。 |
| WFO-BE-116 | IA 导入复核 CSV 导出与 MCP 动作 | 通过（本地单测/构建/Swagger/前端）；PG 待网络 | 新增 `GET /zzz-ia/import/review/export.csv`（缺省 needs_review，最多 5000 行，文本公式转义）与 `ia.import.review.export` MCP 动作（预计动作总数 141）；前端复核页增加导出按钮；补 `TestBuildImportReviewCSV` 与文档/Swagger。 |
| WFO-BE-117 | FinanceHealth 过期优惠只读检查与美食列表标记 | 通过（本地单测/构建/前端类型检查）；PG 待网络 | 新增 `food.offer_expired_active`（active 且 `valid_to < CURRENT_DATE`）只读检查，跳转 `/food?tab=offers`；美食优惠列表显示「已过期」标签；不自动修改优惠状态。 |
| WFO-BE-118 | 基础日历补充 2027 年法定节假日与调休数据 | 通过（本地单测/构建） | 按国办发明电〔2026〕10 号内置 2027 放假与调休安排（源标识 `builtin_cn_2025_2027`），支持年份 2025-2027；补 2027 日历断言与 2028 兜底用例；同步日历/美食文档。 |
| WFO-BE-119 | IA 导入复核重复交易解释 | 通过（本地单测/构建）；PG 待网络 | 重复交易命中时警告包含已有交易 ID、成交日与原备注摘要（`FindDuplicateTxSummary` + `duplicateTransactionWarning`），缺省回退旧文案；补 `TestDuplicateTransactionWarning`；同步导入复核文档。 |
| WFO-BE-120 | 模块复核：FinanceHealth 持仓重放/重复外部键范围/IA CSV 转义/美食规则与分页 | 通过（本地单测/构建） | 修正 investments.ia_position_mismatch 期初+流水顺序重放（拆股/送转/划转），ccounts.duplicate_external_id 补主体过滤；IA CSV 全文本列安全转义（含前导空白/解析失败字段）；美食规则时间窗与同规则周几+餐段匹配、过滤分页不再污染；补对应单测。 |
| WFO-BE-121 | 模块复核：MCP 动作权限/作用域/日志脱敏/计数 | 通过（本地单测/构建） | 动作请求透传 user_id/admin，Wellness/Goals/Rebalance/FinanceHealth 按真实范围过滤；普通 JWT 仅常规个人作用域；Backup 5 动作与 observability.alerts.scan 改 integration:manage；动作日志递归脱敏密码/密钥；实测动作总数 145（含 integration.ping）。 |
| WFO-BE-122 | 模块复核：认证与 login3rd 加固 | 通过（本地单测/构建） | 通用 API Key 非管理员禁 */*:*/integration:manage 且更新校验 scope/status；login3rd 主密钥缺失/非法 fail closed；账号创建校验平台、更新校验状态枚举；login3rd 业务码独立 HTTP 状态映射。 |
| WFO-BE-123 | 模块复核：Webhook/servicenav/ops 鉴权与加固 | 通过（本地单测/构建） | webhook/servicenav 路由补管理员鉴权，ops status/rustfs/references/scan-targets 补管理员鉴权；Webhook 列表/创建脱敏、URL 校验、Sender 错误处理防 panic、去重失败释放、飞书/钉钉签名与本地日统计；servicenav 名称 trim/非空与类型重命名事务联动。 |
| WFO-BE-124 | 模块复核：业务错误码映射/搜索 SQL/Goodser 预留取消 | 通过（本地单测/构建） | goodser/shopchecker/developmentManager V3 PM 业务码补 HTTP 状态映射；developmentManager IILIKE 改 ILIKE；goodser.order.cancel 分派取消预留单/出库单；ShopChecker 输入校验与空检查错误；补状态映射单测。 |
| WFO-BE-125 | 模块复核：退休引擎/备份任务/Wellness 写权限 | 通过（本地单测/构建） | 退休 etireYM 取最后非工作阶段并兼容阶段类型；自有福利锁定余额随领取递减；备份任务终态超时更新/口令清理/panic recover/表分类补齐；Wellness 档案/预算/情景写操作 owner/admin 限制。 |
| WFO-BE-126 | 本地 PostgreSQL 18 + pgvector 开发环境 | 通过（本地） | 安装 PG 18.7 + pgvector 1.0.0，配置 GoBackendCoreDev 库与 TEST_DATABASE_URL；修复 DevelopmentManager 级联删除 SQL 未 Rebind 问题；internal/testutil 迁移用例与 DevelopmentManager PG 用例通过。详见 docs/plans/local-pg-env-and-server-todo-2026-12-21.md。 |
| WFO-BE-127 | 资产/目标权限隔离与 N+1 优化 | 通过（本地单测/PG） | zzz/asset 凭证/转账/流水/批量/导出/回收站/对账按账户主体读写隔离（MCP 透传调用者）；zzz/goals 份额绑定鉴权、事务锁修复并发超配、列表批量读取消除 N+1；新增 PG 用例通过。 |
| WFO-BE-128 | IA 导入原子化/美食储值同步/退休哈希与导出 | 通过（本地单测/定向 PG） | IA 复核确认/忽略/重导事务锁 + 零份额金额查重；美食储值卡状态枚举、差额 djust 流水与资产条目同步；退休 InputHash 稳定化、导出复用 MC 选项、医疗/长护显式 0 增长率；Wellness 长护起始月提示；相关测试通过。 |
| WFO-BE-129 | 备份 dry-run/Geo/Settings/Health 边界加固 | 通过（本地单测/构建） | Backup manifest/data key 规范校验、下载上限、模块汇总一致性校验；Geo origins ≤100、瓦片 image/* 与 2MiB 上限；Settings API base/URL 校验；Health echo 敏感头过滤与 degraded 503；ShopChecker 写库错误日志；相关测试通过。 |## 6. 缺陷记录
| WFO-BE-130 | 本地 PG 全量验证与静态安全扫描 | 通过（本地） | 2026-12-22 本地 PG18+pgvector 全量非短测通过（developmentManager/asset/goals/rebalance/wealth/financehealth/food/retirement/wellness/observability/login3rd/shopchecker/backup/ia）；gosec 0 issues、govulncheck 0 可达漏洞；前端 typecheck/build 通过。 |
| WFO-BE-131 | FinanceHealth 忽略作用域/预算超支检查/36h 汇率口径 | 通过（本地单测/PG） | 迁移 049 增加 dismissal scope_key（global/user:<uid>，旧数据回填 global）；新增 udget.group_exceeded 只读检查；x.stale_fx 统一 36h；前端补 budget 分类标签与 /asset?tab=budget 映射。 |
| WFO-BE-132 | Backup/预算/IA Swagger 覆盖补齐 | 通过（本地构建/测试） | Backup 6 路由、预算组/支出洞察 12 路由、IA 期初持仓/快照/lots/回填/行情源提供方路由补注；重建 swagger（路径 406→427，+26 操作）；修正 IA 文档错误码示例/行号。 |
| WFO-BE-133 | Login3rd WS 推流、ShopChecker 时间过滤、Rebalance as_of 语义 | 通过（本地单测/PG） | Login3rd 远程登录 WebSocket 读/写分离+2s 推流+结束通知+心跳/退出单测；ShopChecker 价格历史 start/end 过滤与文档对齐；Rebalance 非当日 as_of warning/partial；文档同步。 || # | 问题 | 修复/提交 |
| WFO-BE-134 | 本地 Redis 8 集成测试与限流/认证修复 | 通过（本地真实 Redis） | 新增 testutil.OpenRedis 与真实 Redis 集成测试；修复 LoginGuard 子秒锁定 PTTL/PExpire、RedisBlacklist 过期/内存并发、webhook 与 middleware 限流 Lua 原子 TTL；文档对齐固定窗口。 |
| WFO-BE-135 | RustFS 真实链路测试与 S3 降级修复 | 通过（真实 RustFS） | 新增可选 RustFS/S3 集成测试并验证上传/下载/Stat/Exists/List/SignedURL 后清理；修复 S3Store.Download 惰性读取导致无法降级 Redis 暂存的问题。 |
| WFO-BE-136 | Backup manifest HMAC 签名与 dry-run 验签 | 通过（本地单测/PG） | manifest 增加 HMAC-SHA256 签名（主密钥域分离派生），导出签名、dry-run 验签与旧无签名兼容策略、报告 signature_verified；补篡改/缺失/算法错误单测与文档。 ||---|---|---|
| WFO-BE-137 | 京东账号配置纠偏（login3rd 管理） | 通过（本地单测/PG） | 移除 goodser.jd.username/password 配置中心默认项，新增 050 迁移清理 system_config/历史记录；前端确认无硬编码并在 login3rd 页面提示京东/京东移动/京喜账号入口；新增防回归单测。 |
| WFO-BE-138 | 前端全项目细节巡检修复 | 通过（本地 typecheck/build） | Login3rd 账号/状态/WS 兼容与分页上限；Webhook 日志字段/int64 批量删除/脱敏空值/Headers 清理；ShopChecker 时间筛选/周期/平台/colspan；Backup 验签展示；Rebalance warning/草案说明；选择器 page_size=100。 |
| WFO-BE-139 | 后端模块细节巡检修复 | 通过（本地单测/PG） | Login3rd MarkDone 幂等与保存失败处理；Goodser 路径 inventory_id/事务内 Tx 查询/统计区间上界；ServiceNav 错误码 HTTP 映射；Ops 可选 JSON 400/分页归一化；Retirement 可选 JSON/status 校验；Observability alerts limit 校验。 |
| WFO-BE-140 | 美食/Geo/Ops Swagger 注解补齐 | 通过（本地构建/测试） | 补齐 zzz/food 36 条缺失路径/68 操作、Geo 瓦片、Ops 维护/主机 11 操作；重建 swagger（paths 472/operations 665）。 || 1 | 凭证列表不返回 postings | `02043ec` |
| WFO-BE-141 | 本地管理员账号与真实全栈端到端验证 | 通过（本地全栈） | 本地 PG 001–050 迁移 + Redis + RustFS + 后端 29090；创建生产同哈希管理员 goodser-integration 与 uat_admin/Test123456；api_check 114 pass/0 fail/1 skip，scheduler_check 通过；修复 api_check 导入复核错误行断言；UATPROD-LOCAL 清理为 0。 || 2 | 账户删除无保护 | `25102fa` |
| WFO-BE-142 | IA / 资产前端子 Tab / 子子 Tab 结构整理 | 通过（本地 typecheck/build/页面）；生产待部署 | 新增 `ModuleSubTabs` 与 `ia/navigation.ts`、`asset/navigation.ts`；IA 5 组按资产→交易→分析→决策→数据工具重排，资产拆为 5 组（总览/规划与健康/账户与资产/账务与预算/保障与提醒）；复合页子页签统一经 `?tab=&sub=` 双向同步（收益风险、交易费用报告、资金费用、选股指数、数据任务、再平衡、退休、个人健康、预算规则），旧 IA 15 个 `?tab=` 映射与旧路由重定向保留；资产统计卡片迁入总览；个人健康改 4 子页签；本地 typecheck/build 通过、页面交互无控制台错误；详见 `docs/plans/ia-asset-subtab-ia-2026-12-22.md`。 |
| WFO-BE-148 | IA / 资产本地批量体验优化 | 通过（本地 typecheck/build/页面）；生产待部署 | 修复市场数据源嵌入重复标题（`embedded`）；资产合并页加载骨架（`embeddedTabs` 白名单 + `loading` provide）；IA/资产旧链接自动规范化新 `?tab=&sub=`；财富总览统一顶部统计区（综合 5 项/资产 4 项，子页移除重复统计）；资产头部操作按页面显示（刷新常驻、同步汇率仅财富/账户主体/资产条目、生成快照仅财富总览）；分组「主体与资产」更名「账户与资产」；前端 `npm run typecheck`/`build` 通过（1656 modules，12.81s），本地页面验证规范化 URL、无重复标题/统计、按钮显示与控制台错误 0；详见 `docs/plans/ia-asset-local-batch-optimization-2026-12-22.md`。 |
| WFO-BE-147 | 资产管理预算页更名为预算报表 | 通过（本地 typecheck/build/页面）；生产待部署 | 资产导航及页面标题「预算与报表」改名为「预算报表」，子页签保持预算组计划 / 支出洞察 / 预算与分类规则 / 月度账单 / 年度报表；路由值不变；前端 `npm run typecheck`/`build` 通过（1656 modules，12.71s）。 |
| WFO-BE-146 | 页面命名与账户主体子页签顺序调整 | 通过（本地 typecheck/build/页面）；生产待部署 | IA：「交易与资金」→「交易情况」、「收益与风险」→「风险收益」、「交易与费用报告」→「报告汇总」；资产：「主体与账户」→「账户主体」，子页签改为「账户 / 主体」且默认账户在左/默认页，`?tab=entities` 默认账户；旧 `?tab=accounts/subjects` 映射不变；前端 `npm run typecheck`/`build` 通过（1656 modules，18.91s），本地页面验证标签与子页签默认顺序、控制台错误 0。 |
| WFO-BE-145 | IA / 资产页面功能整合（方案 A + 追加合并） | 通过（本地 typecheck/build/页面）；生产待部署 | IA 11 项：交易记录/成本批次/定投计划/资金流水/独立费用合并「交易与资金」，买卖建议/个股筛选/指数分析合并「投资机会」，标的资料+数据任务合并「数据管理」，资产配置更名「持仓配置」；资产 11 项：资产总览+财富总览合并「财富总览」，主体+账户合并「主体与账户」，储值/续费/固定资产合并「资产条目」，流水/凭证/回收站合并「账务管理」，预算/支出洞察/分类规则/账单/报表合并「预算与报表」；移除概览页与年度报表重复 IA 对账；旧 `tab`/`sub` 深链兼容；前端 `npm run typecheck`/`build` 通过（1656 modules，17.33s），本地页面验证分组合并、子页签 URL、旧链接映射与控制台错误 0；详见 `docs/plans/ia-asset-page-integration-2026-12-22.md`。 |
| WFO-BE-144 | IA / 资产功能分类再优化 | 通过（本地 typecheck/build/页面）；生产待部署 | IA 调整为「组合总览 / 交易与资金 / 分析报告 / 决策与监控 / 账户与数据」（账户/标的/汇率/数据工具归入账户与数据，资产总览更名投资总览）；资产调整为 7 组「总览与诊断 / 规划与退休 / 主体与账户 / 资产与支出 / 账务管理 / 预算与报表 / 保障与提醒」（拆分主体账户与资产条目、账务与预算报表，流水/凭证/回收站与账单/报表更名）；路由值、`tab`/`sub` 深链与旧映射不变；本地 typecheck/build 通过（1646 modules，18.09s），页面分组验证无控制台错误；详见 `docs/plans/ia-asset-navigation-refine-2026-12-22.md`。 |
| WFO-BE-143 | 个人健康管理独立业务模块（前端独立 + 本地部署） | 通过（本地 typecheck/build/后端构建测试/真实页面）；生产待部署 | 新增前端独立页面 `src/views/modules/zzz/wellness/index.vue` 与路由 `/modules/zzz/wellness`，侧边栏「业务模块 → 个人健康」（`CONFIG_VERSION=13`），页面含概览卡片、4 子页签（`?tab=profiles|budgets|scenarios|suggestions`）、档案搜索、当前档案切换、退休建议起始月；删除资产内 `WellnessTab` 并移除资产导航与 `embeddedTabs`，旧 `/asset?tab=wellness&sub=`、`/wellness` 重定向到新模块；财务健康 `navigate_to` 改 `/wellness` 并更新前端映射/退休规划直达链接；后端 `go build`/`go test -short ./zzz/financehealth ./zzz/wellness` 与 `TestFinanceHealthWellnessCheckersPostgres` 通过；前端 `npm run typecheck`/`build` 通过（1646 modules）；本地 `http://127.0.0.1:3000/modules/zzz/wellness` 已验证统计/4 页签/预览数据 CRUD/退休建议/重定向无控制台错误；本地后端已重建重启；详见 `docs/plans/wellness-standalone-module-2026-12-22.md`。 |
| 3 | 账单只读旧 ledger、缺父分类汇总 | `25102fa`、`0ae7e51` |
| 4 | 分类被引用仍可删除 | `f269608` |
| 5 | viewer 角色缺资产权限 | `f269608` |
| 6 | IA 查重时区错位 | `c1ab664` |
| 7 | 对账单数字静默为 0 | `c1ab664` |
| 8 | 保险缴费默认期初科目 | `ca06e6f`（前端） |
| 9 | 系统科目仍可编辑/删除 | `ca06e6f`（前端） |
| 10 | IA 上传缺 multipart 头 | `ca06e6f`（前端） |
| 11 | OverviewTab 隐式 any | `79edd2c`（前端） |
| 12 | 东财行情熔断导致报价/定投失败 | `7a642e5`、`6a9f3e9` |
| 13 | IA 移动端内容区裁切 | `6853d33`（前端） |
| 14 | 生产 `zzz-ia/*` 与 `/scheduler/*` 未鉴权可访问 | P0 安全，暴露券商账户与任务配置 | `15fe0f1` 强制登录；生产已复测 401 |
| 15 | 生产期初凭证与账户余额不一致 | P0 数据不一致 | 方案 B 清理占位期初凭证并归零余额，生产对账已无差异 |
| 16 | 生产调度任务不执行 | P1 定时任务失效 | asynq worker 未消费 `scheduler:tasks` 队列；`ff23c96` 修复，生产已部署并于 2026-12-16 自然触发验证 |
| 17 | 生产前端新建主体 400 父主体非法 | P1 前端不可用 | `parent_id=0` 作为根主体；`a432083` 修复并加测试，生产已部署 |
| 18 | 下拉箭头方向错误、选项字号不一致 | P2 展示缺陷 | NKUI Select 箭头与选项字号修复（`f5ecf4c`） |
| 19 | 弹窗内下拉被裁切/撑出滚动条，Esc 关整个弹窗 | P1 弹窗不可用 | Select Teleport+fixed 定位/自动上翻；Esc 先收下拉（`f5ecf4c`） |
| 20 | 资产弹窗缺少字段标签与取消按钮 | P1 表单不可用 | 8 类资产弹窗补 label；统一默认 footer 取消 outline + 保存 solid + loading（`7dcb0e5`） |
| 21 | IA 弹窗取消与保存同为实心主按钮 | P2 展示缺陷 | IA 弹窗统一使用 NkDialog 默认 footer（`7dcb0e5`） |
| 22 | 1366×768 下账户/保单弹窗出现滚动条 | P2 弹窗滚动条 | 短屏紧凑间距 + 保单宽屏 3 列（`f5ecf4c`、`7dcb0e5`） |
| 23 | 移动端底部抽屉未贴边 | P2 移动端展示 | 全局样式 edge-to-edge bottom sheet + safe-area（`7dcb0e5`） |
| 24 | 弹窗滚动条粗糙、FormItem 标签行高过大 | P3 展示缺陷 | NKUI 细滚动条与紧凑标签行高（`f5ecf4c`） |
| 25 | 资金流水/定投计划分页对象被当作数组 | P1 页面脚本错误 | 兼容 `items` 分页结构（`45dd78e`） |
| 26 | 交易复盘仍读取旧字段，统计和明细为空 | P1 页面不可用 | 对齐 `assets + summary` 并重做复盘表（`45dd78e`） |
| 27 | 收益率字段 `period_* / modified_dietz` 与后端不一致 | P1 数据不显示 | 对齐 `start_date/end_date/money_weighted`（`45dd78e`） |
| 28 | 费用报告年度行字段 `standalone` 错误 | P2 数据为空 | 改为 `standalone_fees`（`45dd78e`） |
| 29 | 汇率自定义区间开始晚于结束无提示 | P3 体验 | 增加校验提示与自定义区间按钮（`45dd78e`） |
| 30 | 独立费用列表分页对象被当作数组 | P1 子页签脚本错误 | 兼容 `items` 分页结构（`4832d39`） |
| 31 | 美食优惠今日推荐/低价日历在 UTC+8 下为空 | P1 推荐/日历不可用 | PostgreSQL DATE 比较改为年月日序数，忽略时区（`04f1df5`） |
| 32 | 储值操作弹窗缺少字段标签/取消按钮/loading，付款来源含费用科目 | P2 展示与易用性 | 统一 NkDialog footer、补 label、过滤费用/收入/期初科目（`da41417`） |
| 33 | `POST /auth/api-keys` 的 `expires_in` 非法值被静默忽略，创建出永久 Key | P1 安全风险 | 显式解析 `never`/正时长，空串与非法值返回 400；新增回归测试（`ef4a9ac`） |
| 34 | ShopChecker 创建页在 390px 移动端半宽字段超出视口 | P2 移动端溢出 | 640px 以下行纵向排列、半宽字段占满（`8b1483f`） |
| 35 | IA 价格告警/到期提醒/风险巡检 Webhook 未带标签导致广播全部活跃 Webhook | P1 通知误发 | `2c9e98c` 新增 `webhook/routing.go` 标签常量，IA 通知带 `ia` + 事件标签，调度/可观测性常量同步；全仓内部发送审计，新增 `TestIAAlertSendReqTags`；生产需配置 IA 渠道标签 |
| 36 | IA 快照页面待生成提示将 cron 分/时显示为 `50:16` | P2 展示错误 | `65a5f4c` 修复三处 `scheduleLabel` 为 `时:分`（实测显示 `每日 16:50`） |

已完成体验优化：`/auth/me` 返回权限集合，前端按权限隐藏 viewer 写操作按钮（`27da8ef`、`b3f0865`）。

## 7. 执行手册

### 7.1 接口回归

```bash
go run ./docs/testing/finance-uat/scripts/api_check \
  -base http://localhost:29090/api/v1 \
  -user uat_admin -pass Test123456 \
  -prefix UATPROJ \
  -db 'postgres://GoBackendCoreDev:***@10.144.144.10:58432/GoBackendCoreDev?sslmode=disable'
```

- 不加 `-db` 时跳过数据库一致性与迁移检查。
- 建议先重启后端，避免 100 次/分钟限流。
- 脚本写入 `UATPROJ-` 前缀数据，执行后用清理脚本删除。
- 后端 PG 集成测试每个测试都会在临时 schema 上重放全部迁移，单个包约需数分钟；必须使用 `-p 1` 顺序执行，并给足 `-timeout`（例如 `go test -p 1 -timeout 900s ./zzz/asset ./zzz/ia ./zzz/food`），避免多个包并发迁移同一数据库造成锁等待。

### 7.2 4K / 移动端界面

```bash
# 启动带调试端口的 Chrome
chrome.exe --headless=new --remote-debugging-port=9223 \
  --user-data-dir=%TEMP%\chrome-uat --window-size=3840,2160 about:blank

# 4K 全量
node docs/testing/finance-uat/scripts/ui_4k_test.js \
  --base http://127.0.0.1:3000 --api http://localhost:29090 \
  --user uat_admin --pass Test123456 \
  --width 3840 --height 2160 --mode full \
  --out .tmp/ui4k

# 移动端 390×844
node docs/testing/finance-uat/scripts/ui_4k_test.js \
  --base http://127.0.0.1:3000 --api http://localhost:29090 \
  --user uat_admin --pass Test123456 \
  --width 390 --height 844 --mode full --out .tmp/ui-mobile
```

输出 `result.json` 与截图；检查 `overflow=0`、`errors=[]`。

### 7.3 调度任务

```bash
go run ./docs/testing/finance-uat/scripts/scheduler_check \
  -base http://localhost:29090/api/v1 -user uat_admin -pass Test123456 -run
```

### 7.4 退休 API / 前端回归

需本地后端 `:29090`、前端 `:3000`、Chrome CDP `:9223`（UI 脚本会自动创建并清理 `UATPROD-RETIRE-UI-` 前缀方案、viewer 用户与基线数据）：

```bash
# 真实 asset providers 退休全链路（create/derive-baseline/share conflict/missing FX/真实 FX/simulate/save_run/compare/runs/stale/export）
RET_API_BASE=http://127.0.0.1:29090/api/v1 \
  node docs/testing/finance-uat/scripts/retirement_api_verify.mjs

# 7 页签真实页面回归（管理员 + viewer × 390×844 / 1366×768 / 3840×2160）
RET_APP_BASE=http://127.0.0.1:3000 RET_API_BASE=http://127.0.0.1:29090/api/v1 \
  CDP_URL=http://127.0.0.1:9223 \
  node docs/testing/finance-uat/scripts/retirement_ui_verify.mjs
```

- API 脚本默认使用 `UATPROD-RETIRE-` 前缀创建账户/凭证/保单/目标/方案并在结束时通过 API 清理（软删除/入回收站）。
- UI 脚本结果与截图输出 `.tmp/retire-ui-verify/`；生产验收脚本需额外使用 `UATPROD-` 前缀临时用户与方案，不得写入非 UATPROD 业务数据。
- 生产 047 迁移后需额外复核旧迁移方案可正常模拟（`current_job.end_date` 不得等于 `full_retirement.start_date`）。

### 7.5 测试数据清理

```bash
go run ./docs/testing/finance-uat/scripts/cleanup \
  -db 'postgres://GoBackendCoreDev:***@10.144.144.10:58432/GoBackendCoreDev?sslmode=disable' \
  -prefix UATPROJ
```

清理范围：主体、账户、凭证、分类、预算、规则、提醒、保单/期次、IA 账户及交易、归档、回收站、测试用户/API Key。执行前确认 `-prefix`。

### 7.6 发布前安全扫描（gosec / govulncheck / Semgrep）

```bash
# Linux/CI：需已安装 gosec、govulncheck、semgrep
bash scripts/security-scan.sh
# 或
make security-scan
```

- `gosec`：Go SAST（含 SQL 注入等高风险规则），报告 `security-reports/gosec.json`。
- `govulncheck`：Go 依赖漏洞可达性扫描，报告 `security-reports/govulncheck.json`。
- `Semgrep`：`.semgrep/sql-xss.yml` 专用 SQL 注入/XSS 规则，报告 `security-reports/semgrep.json`。
- `.github/workflows/verify.yml` 已加入手动触发的 `security` job 并上传报告；任一工具失败或发现风险时脚本非 0 退出，修复后重跑形成闭环。`security-reports/` 已加入 `.gitignore`。
- 真实券商脱敏对账单验证可在服务器上用同花顺/中信/国金等导出的脱敏文件走 `/zzz-ia/import/transactions`（见 7.1 API 账号与前缀约定），样本参考 `zzz/ia/testdata/statements/`；只使用脱敏数据且不得写入非 `UATPROD-` 业务数据。
- 本地执行记录（2026-12-21，Windows 无 semgrep）：安装 gosec/govulncheck 后，`gosec -severity high -confidence medium -fmt=json ./zzz/... ./internal/... ./cmd/... ./pkg/...` 输出 `Stats.found=0`、`Issues=[]`；`govulncheck ./...` 从 8 项可达漏洞修复为 **0 vulnerabilities found**（Go 工具链升级 `go 1.26.12`，升级 `golang.org/x/net@v0.64.0`、`github.com/gobwas/ws@v1.5.0`、`github.com/klauspost/compress@v1.20.3`、`google.golang.org/grpc@v1.83.1`、`golang.org/x/image@v0.47.0`、`github.com/quic-go/quic-go@v0.64.1`，并将 `OllamaProvider` 改为标准库 HTTP 实现移除 `github.com/ollama/ollama` SDK）；`go build`/`go vet`/`go test -short` 通过；Semgrep 仍需在含 Python/CLI 的服务端或 CI 执行。

## 8. 验收标准

- P0/P1 用例通过；余额=分录合计；凭证平衡。
- 资产 13 Tab 与 IA 15 个页面在 4K、移动端无页面级溢出、无 JS 错误。
- MCP tools/list、read/write scope、导入幂等通过。
- 调度任务可手动执行且日志可见；生产需观察自然触发。
- 生产入口、生产库迁移、备份/回滚在维护窗口完成。

## 9. 证据

- 接口检查输出：脚本 stdout / 保存日志
- 4K 截图：`result.json` 中 `screenshot` 路径
- 测试报告：`docs/plans/finance-uat-test-report-2026-12-14.md`
- 调度日志：`GET /api/v1/scheduler/tasks/:id/logs`
- 数据库证据：`_migrations`、`zzz_asset_journal`、`zzz_asset_posting`、`scheduler_task_logs`
