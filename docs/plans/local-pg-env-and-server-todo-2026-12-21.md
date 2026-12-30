# 本地 PostgreSQL 18 + pgvector / Redis 开发环境与服务器待办（2026-12-21）

> 适用主机：当前 Windows 开发机（用户 `Tom`）
> 服务器目标形态：PostgreSQL 18 + `vector` 扩展（pgvector）
> 约束：所有生产写入/清理仍需 `UATPROD-` 前缀并通过 API 清理；禁止直连生产库改业务数据。

## 1. 本地开发数据库

已安装便携版（不依赖管理员服务）：

| 项 | 值 |
|---|---|
| 版本 | PostgreSQL 18.7（x86_64-windows，MSVC 编译） |
| pgvector | 1.0.0（Windows 预编译扩展，`vector.dll`） |
| 安装目录 | `C:\Users\Tom\pgsql\18\pgsql` |
| 数据目录 | `C:\Users\Tom\pgsql\data` |
| 端口 | `5432`（仅监听 127.0.0.1/::1） |
| 超级用户 | `postgres` / `postgres` |
| 开发用户/库 | `GoBackendCoreDev` / `GoBackendCoreDev`（密码同名，`CREATEDB`） |
| 日志 | `C:\Users\Tom\pgsql\postgres.log` |
| 启动/停止脚本 | `C:\Users\Tom\pgsql\start-postgres.cmd` / `stop-postgres.cmd`（已放入用户启动目录，登录后自动启动） |

已验证：

```powershell
$env:TEST_DATABASE_URL='postgres://GoBackendCoreDev:GoBackendCoreDev@127.0.0.1:5432/GoBackendCoreDev?sslmode=disable'
go test ./internal/testutil -count=1 -v
# TestApplyMigrations PASS（本地临时 schema 全量迁移）
```

- 扩展验证：`CREATE EXTENSION vector;` 成功；`'[1,2,3]'::vector <=> '[3,2,1]'::vector` 计算正常。
- `TEST_DATABASE_URL` 已写入当前用户环境变量；`C:\Users\Tom\pgsql\18\pgsql\bin` 已加入用户 `PATH`。
- 本地测试使用 `internal/testutil.OpenPG` 自动创建并清理临时 schema，不会污染开发库业务数据。
- 多包并行跑 PG 迁移测试（未加 `-p 1`）可能触发 `out of shared memory`（max_locks 限制），建议统一加 `-p 1`；如需并行，可重启后在 `postgresql.conf` 调大 `max_locks_per_transaction`（如 256）。
- 注意：当前 shell 为非提权进程，未能注册 Windows 服务/计划任务；改用用户启动目录脚本 + `pg_ctl` 用户态启动。若需服务化，可由管理员执行 `pg_ctl register -N PostgreSQL18-Local -D C:\Users\Tom\pgsql\data`。
## 1.1 本地 Redis（2026-12-22 新增）

已安装便携版 Redis 8.12.2（Windows x64 msys2 构建，不依赖管理员服务）：

| 项 | 值 |
|---|---|
| 版本 | Redis 8.12.2 |
| 安装目录 | `C:\Users\Tom\redis` |
| 数据目录 | `C:\Users\Tom\redis\data` |
| 端口/绑定 | `6379`（仅 127.0.0.1） |
| 密码 | `Redis4177`（与服务器 `.env` 密码一致，用于本地开发验证认证路径） |
| 配置 | `C:\Users\Tom\redis\redis-local.conf` |
| 日志 | `C:\Users\Tom\redis\redis.log` |
| 启动/停止脚本 | `C:\Users\Tom\redis\start-redis.cmd` / `stop-redis.cmd`（启动脚本已放入用户启动目录） |
| 测试连接 | `TEST_REDIS_URL=redis://:Redis4177@127.0.0.1:6379/9`（已写入用户环境变量；`C:\Users\Tom\redis` 已加入用户 PATH） |

```powershell
& C:\Users\Tom\redis\redis-cli.exe -h 127.0.0.1 -p 6379 -a Redis4177 --no-auth-warning ping
# PONG；SET/GET/DEL 已验证
```

- RustFS：`rfs.hailong.site:443` 可连通（HTTPS 返回 S3 XML；未挂），本地可按 `.env` 的 S3 配置做只读/带 `UATPROD-` 前缀且清理后的对象存储验证；禁止向生产 bucket 写入非验收临时数据。
- 浏览器自动化/真实外部行情/通知投递链路仍无本地完整替代，相关用例保持 mock 或服务器/CI 验证。

## 2. 本地 PG 首轮发现并修复

- `zzz/developmentManager` 恢复项目链路：`DeleteProjectTx` 级联删除关联/资产的 SQL 使用 `?` 占位符但走 `*sql.Tx` 未经过 `dbutil.Rebind`，在 PG 上报 `syntax error at or near "=?"`；已改为 `dbutil.Rebind` 并通过 `TestRestoreProjectRestoresSameBatchChildrenPostgres` 与 `./zzz/developmentManager` PG 用例。

## 3. 仍需生产环境/服务器的事项（本地无法替代，按优先级）

### 3.1 部署与迁移（先做）
- [x] 部署后端最新 `feature-V3`（2026-12-30：`df1f418`，后续签名密钥轮换/Webhook 脱敏修复 `83aa9f0`）与前端最新 `feature-V3`（`7016346`）。
- [x] 生产/开发服务器应用迁移 `048_wellness.sql`、`049_finance_health_dismissal_scope.sql`、`050_remove_legacy_goodser_jd_config.sql`，核对 `/api/v1/migrate/schema/migrations` 与 `_migrations` 版本（生产 50/50、pending=0）。
- [x] 确认生产 `APP_CRYPTO_MASTER_KEY_HEX` 已注入（Backup manifest 签名/加密依赖）；启用后历史无签名 manifest 需重新导出或离线补签。
- [x] 同步生产 PM：`RQM-0015..0019`、`RET-14..18` 与本轮本地进度/缺陷修复记录（WFO-BE-116..148），补写状态与日志（2026-12-30 PM 总任务 153：WFO-BE-116..148 共 33 条全部 done）。

### 3.2 生产真实依赖与验收
- [x] 生产真实页面回归（关联 2026-12-30 9 例：admin/viewer × 390/1366/3840；覆盖 wellness 独立页/旧深链重定向、资产 `?tab=entities&sub=subjects`、IA `?tab=transactions&sub=lots`、旧 `/modules/zzz/financehealth` 重定向、viewer 只读无写按钮；控制台错误 0、HTTP 4xx/5xx 0、横向溢出 0）。
- [x] 真实脱敏券商样本终验历史已通过；生产真实汇率（USD/CNY=6.682169，open.er-api.com，stale=false）与腾讯行情 Provider 可用（Eastmoney 上游阻断，Tencent fallback 正常，全市场快照源待补）；真实远程登录 WebSocket 经 Nginx→后端→chrome-browser 链路验证通过（13 秒内 6 条 screenshot 消息，临时 UATPROD 账号清理为 0）。
- [x] 生产 Webhook 真实投递验收（2026-12-30）：飞书新签名（body timestamp+sign=HMAC-SHA256(timestamp+"\n"+secret, "")）与钉钉加签 URL（timestamp/sign=HMAC-SHA256(secret, timestamp+"\n"+secret)）均校验通过；失败（传输断开）后去重占位释放、同内容重试成功、第三次同内容命中 dedupe；投递日志记录 failed/success/deduped；配置列表脱敏（`UAT***`）与自定义头/Bearer 鉴权验证通过；UATPROD 临时配置与日志全部清理为 0。注：全部失败/全部 deduped 的 `/webhook/send` 当前返回 500/40201，属既有接口语义，详情见各 webhook 投递日志。
- [x] 生产作用域/API Key 验收：普通用户 Key 无法申请 `*:*`/`*`/`integration:manage`/`access=global`；Wellness/Goals/Rebalance/FinanceHealth MCP 按用户隔离；Backup 动作需管理员/全局 Key；Goodser 路径 inventory_id 覆盖与事务回滚验证通过（42 项）；临时用户/Key/业务数据清理为 0。
- [x] 生产备份导出/恢复 dry-run 演练（含 manifest/checksum/签名/模块汇总/产物清理）通过；2026-12-30 真实恢复演练通过（179 表/迁移 50/drop 无残留）；manifest 签名多密钥轮换（`crypto.old_keys` 旧密钥验签）已实现并随 `83aa9f0` 部署；生产备份/恢复演练未创建非允许数据，临时产物已清理。
- [x] 生产 `UATPROD-` 验收数据清理复查（通过 API 清理后残留为 0）；确认生产无遗留 `goodser.jd.username/password` 配置（迁移 050 已生效）。

### 3.3 安全与 CI 环境
- [x] Semgrep 扫描（历史已执行，gosec/govulncheck/semgrep 0 findings）。
- [x] Linux `make test-race` / CGO 竞态检测（历史已通过；2026-12-30 变更另跑 `go test -short` 全通过 + 定向 go vet）。
- [x] CI/服务器真实 Redis 与 RustFS 复核（本地真实 Redis/RustFS 集成测试通过；生产 health 显示 PG/Redis/RustFS 均 up，RustFS 运维接口与备份产物读写清理通过）。
- [x] CI 增加路由与 Swagger 差异检查（全库 Swagger paths 472/operations 665；代码路由 539 paths/776 operations，67 paths/111 operations 历史缺口已列入基线白名单，food/geo/ops 已补齐）、动作总数基线检查（实测 145，含 `integration.ping`）。实现：`scripts/ci/consistency` + `scripts/ci/baselines/`，接入 `verify.yml`/`ci.yml`/`scripts/verify.sh`/`Makefile`，说明见 `docs/development-plan.md`。

## 4. 2026-12-22 本地完整验证结果

- go build ./...、go vet ./...、go test -short -count=1 -p 1 -timeout 600s ./... 全部通过。
- 本地 PG18 + pgvector 全量非短测通过（-count=1 -p 1）：
  - zzz/developmentManager 13.8s、zzz/asset 49.5s、zzz/goals 7.3s、zzz/rebalance 5.7s、zzz/wealth 2.9s、zzz/financehealth 7.9s、zzz/food 7.8s、zzz/retirement 8.6s、zzz/wellness 4.8s、zzz/observability 2.5s、zzz/login3rd 2.3s、zzz/shopchecker 2.3s、internal/modules/backup 2.8s、zzz/ia 45.1s。
- gosec（high/medium）0 issues；govulncheck ./... 代码可达漏洞 0。
- 前端 
pm run typecheck、
pm run build 通过（前端本轮无改动）。
- 前端 IA/资产二级导航与子页签整理（WFO-BE-142）：`npm run typecheck`、`npm run build` 通过（1646 modules）；本地页面验证 IA/资产新分组、`?tab=&sub=` 同步、旧 `?tab=risk` 映射、资产统计卡片迁移、健康/再平衡/预算子页签交互均无控制台错误；详见 `docs/plans/ia-asset-subtab-ia-2026-12-22.md`。
- IA/资产本地批量优化（WFO-BE-148）：市场数据源嵌入重复标题、合并页加载骨架、旧链接规范化新 `?tab=&sub=`、财富总览统一统计区、资产头部操作按页面显示、分组更名「账户与资产」；前端 `npm run typecheck`/`build` 通过（1656 modules，12.81s），本地页面验证通过、控制台错误 0；详见 `docs/plans/ia-asset-local-batch-optimization-2026-12-22.md`。
- 预算页更名（WFO-BE-147）：资产「预算与报表」更名为「预算报表」；前端 `npm run typecheck`/`build` 通过（1656 modules，12.71s）。
- 页面命名与账户主体子页签调整（WFO-BE-146）：IA「交易情况 / 风险收益 / 报告汇总」，资产「账户主体」且子页签「账户 / 主体」默认账户在左；前端 `npm run typecheck`/`build` 通过（1656 modules，18.91s），本地页面验证无控制台错误。
- IA/资产页面功能整合（WFO-BE-145）：IA 16 入口整合为 11 项、资产 19 入口整合为 11 项，统一子页签与 `?tab=&sub=` 深链兼容，移除重复 IA 对账；前端 `npm run typecheck`/`build` 通过（1656 modules，17.33s），本地页面验证通过、控制台错误 0；详见 `docs/plans/ia-asset-page-integration-2026-12-22.md`。
- IA/资产功能分类再优化（WFO-BE-144）：IA 5 组、资产 7 组重构并统一命名；前端 `npm run typecheck`/`build` 通过（1646 modules，18.09s），本地页面分组与导航验证无控制台错误；详见 `docs/plans/ia-asset-navigation-refine-2026-12-22.md`。
- 个人健康独立业务模块（WFO-BE-143）：前端独立页面 `/modules/zzz/wellness` + 侧边栏 v13 + 旧链接重定向，资产页移除 Tab；后端重建重启，`go build ./...`、`go test -short ./zzz/financehealth ./zzz/wellness`、`TestFinanceHealthWellnessCheckersPostgres`、前端 `npm run typecheck`/`build`（1646 modules）通过；本地真实页面用 `UATPROD-WELLNESS-LOCAL-*` 预览数据验证 4 页签/统计/切换/建议与 CRUD 链路，控制台错误 0；详见 `docs/plans/wellness-standalone-module-2026-12-22.md`。
- 需服务器/CI 的事项仍见第 3 节（生产部署、真实页面、脱敏样本、Semgrep、race、Redis/RustFS 实链路等）。
## 5. Redis / RustFS 本地验证接入（2026-12-22 第二轮）

- 本地 Redis 8.12.2 已接入 internal/testutil.OpenRedis(t)：读取 TEST_REDIS_URL，未设置自动 skip，测试 key 使用唯一前缀并通过 SCAN+DEL 清理（不 FLUSH 库）。
- 真实 Redis 集成测试覆盖：Webhook dedup（窗口/Release/TTL）、Webhook limiter（固定窗口/降级）、动作 Redis 幂等存储、Auth Redis 黑名单与 LoginGuard、Redis 速率限制、database/redis 客户端认证与跳 ping。
- 真实 Redis 验证发现并修复：LoginGuard 子秒锁定改用 PTTL/PExpire；RedisBlacklist 对已过期 token 与内存实现一致且修复内存 map 并发删除；webhook limiter 与 middleware Redis 限流改用 Lua 原子设置 TTL 并补无 TTL key 修复；修正 Webhook 文档为固定窗口语义。
- RustFS 真实链路：新增可选 TEST_RUSTFS_* / TEST_S3_* 集成测试（internal/database/rustfs、internal/services/storage），真实上传唯一 UATPROD-local-rustfs-<timestamp>- 对象并验证下载/Stat/Exists/前缀 List/SignedURL 后删除确认不存在；同时修复 S3Store.Download 惰性读取导致对象缺失/不可用无法降级 Redis 暂存的问题。
- Backup manifest 完整性：新增 HMAC-SHA256 签名（由 crypto.master_key_hex 做域分离派生签名密钥），导出自动签名、dry-run 验签（配置密钥后缺失/篡改/算法错误拒绝，旧无签名 manifest 未配置密钥时兼容并告警），报告增加 signature_verified；补单测与文档。
- 验证：go build ./...、go vet ./...、全量短测（带本地 PG+Redis）通过；新增 Redis/RustFS/S3/Backup 定向非短测通过；gosec/govulncheck 通过；真实 RustFS 集成测试通过并确认临时对象已清理。
## 6. 本地全栈启动、管理员账号与端到端验证（2026-12-22）

- 本地数据库 GoBackendCoreDev 已执行 001–050 全量迁移（public schema）；本地 Redis 8.12.2（127.0.0.1:6379/DB 9）与 RustFS 端点已接入。
- 本地管理员账号：
  - goodser-integration：写入与生产导出相同 bcrypt 密码哈希（与生产用户名密码一致，oles=admin，本地不保存明文密码）。
  - uat_admin / Test123456：本地自动化测试管理员（与 UAT 文档默认一致）。
- 本地后端启动：.local/start-server-local.cmd（基于 .env 并覆盖 APP_PROFILE=local、APP_DATABASE_POSTGRES_MAIN_* 指向 127.0.0.1:5432/public、APP_DATABASE_MYSQL_MAIN_ENABLED=false、APP_REDIS_MAIN_* 指向 127.0.0.1:6379/Redis4177/DB9，端口 29090，日志 .tmp/server-local.log）。
- 端到端验证（本地真实 PG + Redis + RustFS + 后端进程）：
  - health/ping/health 返回正常；登录 uat_admin 成功，/auth/me 为 dmin 通配权限。
  - docs/testing/finance-uat/scripts/api_check：**pass=114 fail=0 skip=1**（仅 DB 一致性检查因未传 -db 跳过）；覆盖资产/凭证/IA/导入复核/MCP/鉴权/调度；脚本断言已适配导入复核分批错误行响应格式。
  - docs/testing/finance-uat/scripts/scheduler_check：PASS（4 个资产任务注册、日志、暂停/恢复）。
  - 冒烟：/integration/actions 145 动作；/ops/observability/status、/zzz-asset/financehealth/findings（含 budget 分类）、/login3rd/platforms、/webhook/configs（非法 URL 400）、/servicenav/types、/zzz-food/merchants、/backup/modules、/developmentmanager/projects 均正常；/settings/config 不含 goodser.jd.*；/health/echo 不回显 Authorization/Cookie/X-API-Key；/ops/observability/alerts?limit=201 返回 400。
- 注意：主服务进程为本地后台进程；重启/停止可在任务管理器结束 server.exe 或对应 .local/start-server-local.cmd 进程，再重新启动。本地测试数据已用 cleanup -prefix UATPROD-LOCAL 清理。
## 7. 本地全栈当前访问方式（2026-12-22）

- 后端 API：http://127.0.0.1:29090（Swagger 调试：http://127.0.0.1:29092/swagger/index.html）。
- 前端 Vite 开发服务：http://127.0.0.1:3000/（代理 /api 到 http://localhost:29090，VITE_API_BASE_URL=http://localhost:29090，启动脚本 Go-Frontend-Core/.local/start-frontend-local.cmd，日志 Go-Frontend-Core/.local-dev.log）。
- 本地登录账号：
  - goodser-integration：与生产相同用户名/密码（数据库保存生产 bcrypt 哈希）；
  - uat_admin / Test123456：本地自动化测试用管理员，可直接用于页面登录查看。
- 健康检查：curl http://127.0.0.1:29090/api/v1/health/ping；PostgreSQL 5432、Redis 6379 均监听本机。
- 如需重置本地数据，建议只清理 UATPROD-LOCAL 前缀或重建 GoBackendCoreDev 开发库（不影响生产）。

## 8. 2026-12-30 生产部署与收口记录

### 8.1 部署与备份
- 生产后端：`df1f418`（2026-12-30 01:21 UTC 部署）→ `83aa9f0`（2026-12-30 02:04 UTC：备份 manifest 签名多密钥轮换 + Webhook 脱敏修复 + `pg-restore-drill.sh` schema 自动探测）→ `f03a42c`（2026-12-30 02:55 UTC：TrustedProxies/CORS/health 收敛/安全头 + IA Eastmoney 快照降级 + CI 一致性检查）；`f03a42c` 二进制 SHA256 `98da26abad6a41ccc57ec672da9fd1995791715d00c8cb038f9fd6f326395b1d`，旧二进制备份 `server.bak-f03a42c-20261230025500`、配置备份 `config.yaml.bak-f03a42c-20261230025500`；容器 `go-backend-core` healthy，health ok，23 模块，迁移 50/50。
- `f03a42c` 生产配置：`server.trusted_proxies: ["172.18.0.1/32"]`、CORS 允许来源 `https://go.hailong.site:8408`/`https://gc.hailong.site:8408`（含无端口形式）、`health.expose_debug: true`（配合 OpenResty 对 `/health/info|metrics` 公网 deny、内网白名单）。
- 生产部署前冷备份：`/backup/pre-f03a42c-20261230023121.dump`，大小 1,485,322 bytes，SHA256 `f4e24a687de13df49fe987053b1f1ebadc7c2f2b17ccf086a440cbbf8e8b99fd`；本地副本 `backups/prod/pre-f03a42c-20261230023121.dump` 及 `.sha256`。
- 此前部署前冷备份：`/backup/pre-83aa9f0-20261230020406.dump`，SHA256 `500a3bb35fdd3f2fe0ee529c6065cb2e89a3ddbcf0744a66f33fd2d4b30d65d5`；`pre-dec22-deploy-20261230012044.dump`，SHA256 `b6a7d176fbd70740bfe8be7997218da75e6e3cda3055dfcf1879f338fb415262`（已用于真实恢复演练：临时库恢复 778ms/179 表/迁移 50，drop 后无残留）。

### 8.2 验收摘要
- 生产 UI 回归 9 例（admin/viewer × 390/1366/3840）通过，控制台错误 0、HTTP 4xx/5xx 0、横向溢出 0。
- 作用域 API Key / MCP / Backup 权限 / Goodser 路径覆盖与事务 42 项通过；临时用户/Key/业务数据清理为 0。
- Login3rd 远程登录 WebSocket 经 Nginx→后端→chrome-browser 通过（wss open，13 秒内 6 条 screenshot；临时 UATPROD 账号清理 0）。
- Backup signed export/dry-run（job 7/8）通过：`ok/checksum_verified/signature_verified/migration_compatible=true`，无 warnings/issues，产物已清理删除。
- GEO 生产验收：provider=osm，行政区划/地理编码/逆地理/POI/距离/路线/导航链接通过；`tile-server` 容器已部署（`overv/openstreetmap-tile-server:2.3.0`，1panel-network，`tile-server` DNS）并复用河北 extract `region.osm.pbf` 与 `map_tile-db` 卷；`/geo/tile-status` ready=true、瓦片返回 200/image/png（河北/北京真实瓦片可渲染）；PM GEO-01..07 全部 done（7/7）、RQM-0014 done。
- 公网安全加固：OpenResty 站点/代理/主配置已备份（`.bak-20261230-102300` / `.bak-20261230025542`），补齐 HSTS/XCTO/XFO/Referrer-Policy/Permissions-Policy/CSP（后端与反代同名头已用 `proxy_hide_header` 去重），启用 `/api` 300r/m burst120 + 并发 20，XFF 固定 `$remote_addr`，公网 `/health/info|metrics` deny/内网白名单，删除错误 Alt-Svc，body 64m/128m；后端 `f03a42c` 配置 TrustedProxies 与 CORS 白名单并验证 XFF 伪造无效（client_ip 为真实来源）。`nginx -t`/reload 通过。
- Eastmoney 快照降级：新增 last-good 缓存/文件 `data/ia_screen_snapshot.json`、stale/cooldown/degraded_empty、`/zzz-ia/screen/snapshot/status` 与可插拔 `ScreenProvider`，Eastmoney 失败不再风暴式重试，Tencent 个股 fallback 保持；生产启动日志单次 warn（degraded_empty），接口返回 200。
- CI 一致性检查：`scripts/ci/consistency` + 基线（Swagger 472/665，路由 539/776，允许历史缺口 111，未允许 0；集成动作 145 含 `integration.ping`），接入 `verify.yml`/`ci.yml`/`scripts/verify.sh`/`Makefile`，`docs/development-plan.md` 已说明。
- Webhook 生产验收：飞书/钉钉签名、自定义头/Bearer、失败后去重释放重试、去重窗口命中与投递日志、配置脱敏通过；临时配置/日志清理为 0。
- 生产 PM：里程碑 6（V3.0）`done 56 / doing 3 / todo 2`（91.80%）；P8-01/P8-02/P8-06/P9-01 done，P0-01/P9-02/P9-05 doing（P9-02 7 天观察至 2027-01-06；P9-05 仅余宿主机端口暴露），P9-03/P9-04 todo；里程碑 4（GEO）7/7 done。

### 8.3 剩余事项
- V3-P9-05 剩余：宿主机 `pgvector` 58432、`chrome-browser` 58300 及历史管理服务（PGAdmin/DBeaver/CodeServer/OpenClaw/Bitwarden 等）0.0.0.0 暴露面需防火墙或改绑 `127.0.0.1` 收敛后复评审。
- 生产每日定时冷备份 cron、失败告警与 14 天清理验证待 ops 配置；历史手动 dump 缺少 `.dump.sha256` sidecar。
- V3-P0-01 需运维确认 V2 MySQL 物理快照位置/时间/保留策略；V3-P9-02 7 天观察/回滚演练、V3-P9-03 release notes/tag、V3-P9-04 V3.1+ 需求登记待后续。
- GEO-07 后续增强（非阻塞）：当前 tile 底图为河北 extract（覆盖河北/北京，范围外/z0 为纯背景色），carto ocean/南极/低缩放国家边界为占位；全国/全球覆盖需替换 PBF 重新导入并下载标准 external 数据。
- Eastmoney 上游仍阻断（TLS 正常但 `/api/qt/*` 连接关闭/EOF）；当前已有 last-good 缓存/降级与 Tencent 个股 fallback，后续如需完整全市场筛选需接入非 Eastmoney 的合规快照源。
- 备份密钥多密钥轮换已实现（`crypto.old_keys` 旧密钥仅用于 dry-run 验签，新导出仍用当前 `crypto.master_key_hex` 签名）；当前生产未配置 `old_keys`，本轮未执行真实主密钥轮换。