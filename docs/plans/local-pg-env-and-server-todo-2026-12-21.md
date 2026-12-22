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
- [ ] 部署后端最新 `feature-V3`（截至记录为 `785da99`，含 `2405af5`/`2f52ea7`/`9111feb`/`fb8e099`/`d456ca9` 等提交）与前端最新 `feature-V3`（`01edbe4`）。
- [ ] 生产/开发服务器应用迁移 `048_wellness.sql`、`049_finance_health_dismissal_scope.sql`、`050_remove_legacy_goodser_jd_config.sql`，核对 `/api/v1/migrate/schema/migrations` 与 `_migrations` 版本。
- [ ] 确认生产 `APP_CRYPTO_MASTER_KEY_HEX` 已注入（Backup manifest 签名/加密依赖）；启用后历史无签名 manifest 需重新导出或离线补签。
- [ ] 同步生产 PM：`RQM-0015..0019`、`RET-14..18` 与本轮本地进度/缺陷修复记录（WFO-BE-116..148），补写状态与日志。

### 3.2 生产真实依赖与验收
- [ ] 生产真实页面回归（390/844/1366/1920/3840，管理员 + viewer 权限/写接口 403/路由重定向），覆盖 Login3rd 第三方账号提示、Webhook 脱敏/日志、ShopChecker 时间筛选/周期、Backup manifest 验签展示、Rebalance warnings、FinanceHealth budget 分类、新增管理员鉴权的 webhook/servicenav/ops/ops 页面、IA/资产新二级导航与复合页 `?tab=&sub=` 深链/刷新保持（WFO-BE-142）、个人健康独立模块入口/4 页签/财务健康与退休规划联动（WFO-BE-143）、IA/资产分类再优化导航（WFO-BE-144）、IA/资产页面功能整合与旧深链兼容（WFO-BE-145）。
- [ ] 真实脱敏券商样本终验（`RET-17`/`RET-11` 历史真实样本）、真实汇率/行情 Provider 可用性验证、真实远程登录 WebSocket 经 Nginx/Chrome 代理链路验证（Upgrade/读超时）。
- [ ] 生产 Webhook 真实投递验收（飞书/钉钉新签名格式、scheduler/observability/IA 告警路由、失败重试/去重释放行为）。
- [ ] 生产作用域/API Key 验收：普通用户 Key 无法申请 `*:*`/`integration:manage`；Wellness/Goals/Rebalance/FinanceHealth MCP 按用户隔离；Backup 动作需管理员/全局 Key；Goodser 路径 inventory_id 覆盖与事务行为。
- [ ] 生产备份导出/恢复 dry-run 演练（含加密口令路径、manifest/checksum/签名、模块汇总、产物下载）及备份密钥轮换（当前未实现）；生产备份/恢复演练使用 `UATPROD-` 前缀临时对象并清理。
- [ ] 生产 `UATPROD-` 验收数据清理复查（通过 API 清理后残留为 0）；确认生产无遗留 `goodser.jd.username/password` 配置。

### 3.3 安全与 CI 环境
- [ ] Semgrep 扫描（本地无 Semgrep CLI；在服务器/CI 执行 `make security-scan`）。
- [ ] Linux `make test-race` / CGO 竞态检测（Windows 本地无 gcc/CGO；本地 Windows 仅能跑非 race 测试）。
- [ ] CI/服务器真实 Redis 与 RustFS 复核（本地已完成 Redis 8.12.2 + RustFS 真实集成测试，但生产网络/账号/bucket 配置需再验收一次）。
- [ ] CI 增加路由与 Swagger 差异检查（当前全库 paths 472/operations 665，food/geo/ops 已补齐）、动作总数基线检查（实测 145，含 `integration.ping`）。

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