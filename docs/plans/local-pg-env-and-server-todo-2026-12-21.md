# 本地 PostgreSQL 18 + pgvector 开发环境与服务器待办（2026-12-21）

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
- 本地无 Redis / RustFS / 浏览器自动化环境；需要这些依赖的用例仍按需 mock 或留待服务器/CI。

## 2. 本地 PG 首轮发现并修复

- `zzz/developmentManager` 恢复项目链路：`DeleteProjectTx` 级联删除关联/资产的 SQL 使用 `?` 占位符但走 `*sql.Tx` 未经过 `dbutil.Rebind`，在 PG 上报 `syntax error at or near "=?"`；已改为 `dbutil.Rebind` 并通过 `TestRestoreProjectRestoresSameBatchChildrenPostgres` 与 `./zzz/developmentManager` PG 用例。

## 3. 需要服务器/生产环境的事项（本地已无法继续推进）

### 3.1 部署与迁移
- 部署后端最新 `feature-V3`（含 `2405af5`、`2f52ea7` 及后续提交）与前端最新 `feature-V3`。
- 生产/开发服务器应用迁移 `048_wellness.sql`、`049_finance_health_dismissal_scope.sql`（若后续新增迁移一并应用），核对 `/api/v1/migrate/schema/migrations` 与 `_migrations` 版本。
- 同步生产 PM：`RQM-0015..0019`、`RET-14..18` 及本轮新增本地进度/缺陷修复记录；需要时补写 `WFO-BE-*` 状态与日志。

### 3.2 真实外部依赖与验收
- 生产真实页面回归（390/844/1366/1920/3840，管理员 + viewer 权限/写接口 403/路由重定向），含新增管理员鉴权的 webhook/servicenav/ops 页面。
- 真实脱敏券商样本终验（`RET-17`/`RET-11` 历史真实样本）、真实汇率/行情 Provider 可用性验证。
- 生产 Webhook 真实投递验收（飞书/钉钉新签名格式、scheduler/observability/IA 告警路由、失败重试行为）。
- 生产作用域/API Key 验收：普通用户 Key 无法申请 `*:*`/`integration:manage`；Wellness/Goals/Rebalance/FinanceHealth MCP 按用户隔离；Backup 动作需管理员/全局 Key。
- 生产备份导出/恢复 dry-run 演练（含加密导出口令路径、manifest/checksum、产物下载）及密钥轮换（当前未实现）。
- 生产 `UATPROD-` 验收数据清理复查（API 清理后残留为 0）。

### 3.3 安全与 CI 环境
- Semgrep 扫描（本地无 Semgrep CLI；可在服务器/CI 执行 `make security-scan`）。
- Linux `make test-race` / CGO 竞态检测（Windows 本地无 gcc/CGO）。
- 在真实 Redis 下验证 Webhook 去重释放、限流与调度任务；在真实 RustFS/S3 下验证备份对象读写。
- CI 增加路由与 Swagger 差异检查、动作总数基线检查（当前实测 MCP 动作 145，含 `integration.ping`）。

## 4. 2026-12-22 本地完整验证结果

- go build ./...、go vet ./...、go test -short -count=1 -p 1 -timeout 600s ./... 全部通过。
- 本地 PG18 + pgvector 全量非短测通过（-count=1 -p 1）：
  - zzz/developmentManager 13.8s、zzz/asset 49.5s、zzz/goals 7.3s、zzz/rebalance 5.7s、zzz/wealth 2.9s、zzz/financehealth 7.9s、zzz/food 7.8s、zzz/retirement 8.6s、zzz/wellness 4.8s、zzz/observability 2.5s、zzz/login3rd 2.3s、zzz/shopchecker 2.3s、internal/modules/backup 2.8s、zzz/ia 45.1s。
- gosec（high/medium）0 issues；govulncheck ./... 代码可达漏洞 0。
- 前端 
pm run typecheck、
pm run build 通过（前端本轮无改动）。
- 需服务器/CI 的事项仍见第 3 节（生产部署、真实页面、脱敏样本、Semgrep、race、Redis/RustFS 实链路等）。