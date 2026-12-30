# Go-Backend-Core Release

- Commit: f03a42c
- Branch: feature-V3
- Built: 2026-12-30
- Binary: `./server`（linux/amd64，CGO disabled，已 strip，SHA256 `98da26abad6a41ccc57ec672da9fd1995791715d00c8cb038f9fd6f326395b1d`）

> 2026-12-30 增量（`83aa9f0` → `f03a42c`）：后端安全加固（`server.trusted_proxies` / `APP_SERVER_TRUSTED_PROXIES`、`health.expose_debug` 收敛 `/health/info` 与 `/health/metrics`、安全响应头中间件、CORS 可配置白名单）；IA 行情 Eastmoney 全市场快照降级（last-good 文件缓存/stale/cooldown/degraded_empty + `/zzz-ia/screen/snapshot/status`，Tencent 个股 fallback 保持）；CI 新增路由↔Swagger 与集成动作总数（145）一致性检查及基线（`scripts/ci/consistency`，接入 `verify.yml`/`ci.yml`/`scripts/verify.sh`/`Makefile`）。
> 生产部署前冷备份：`/backup/pre-f03a42c-20261230023121.dump`，SHA256 `f4e24a687de13df49fe987053b1f1ebadc7c2f2b17ccf086a440cbbf8e8b99fd`；生产配置已增加 `trusted_proxies: ["172.18.0.1/32"]`、CORS 白名单与 `health.expose_debug: true`（配合 OpenResty `/health/info|metrics` 公网 deny、内网白名单）。
> 前置 `df1f418`/`83aa9f0` 版本包含财务域迁移 020–050；部署后需执行一次 schema migrate。Backup manifest HMAC 签名支持 `crypto.old_keys` 旧密钥轮换验签；Webhook 脱敏响应修复；`scripts/pg-restore-drill.sh` 自动探测 schema（生产 `public`）。
> 新增迁移 049_finance_health_dismissal_scope（财务健康忽略项按 global/user scope 隔离）与 050_remove_legacy_goodser_jd_config（清理遗留 JD 通用配置）；生产/开发库均已应用至 50/50。
> 新增日历服务 `internal/services/calendar`、备份 manifest HMAC 签名与验签、Webhook/Redis 限流与幂等加固、本地 PG18/pgvector + Redis + RustFS 真实集成验证、IA 导入复核批量操作/重复摘要/CSV 导出、Wellness 独立模块与财务健康检查器扩展。
> 前端 `Go-Frontend-Core 7016346`：个人健康独立模块页面、IA 与资产导航/子页签深度整合及旧深链兼容、退休健康建议采用向导、导入复核批量操作与导出、预算报表更名与页面加载/路由规范化。
> 新增个人健康管理 M1（迁移 048_wellness.sql、`zzz/wellness` 档案/预算/健康寿命情景 CRUD 与退休健康风险适配）；补充脱敏券商对账单样例测试、SQL/XSS/依赖安全扫描与迁移状态 Status 合并修复。
> 修复完整 `-race -short ./...` 基线的数据竞争并补充安全扫描修复（`6a9fcaa`）：缓存原子计数、调度器内存存储并发锁、SQL/XSS 扫描通过。
> 修复旧退休方案迁移的阶段日期边界重叠（047_retirement_stage_boundary_fix），预留退休健康通知标签并配置生产 IA 路由；补充退休 API/UI 验收脚本与回归测试。
> 新增退休规划引擎重构与独立 retirement 模块（迁移 046_retirement_plan）、曲线采样分页、错误处理与 Swagger，财务健康接入退休规划检查器；前端重构退休规划 7 页签，价格格式统一为 5 位小数。
> 已包含 IA 定时洞察快照与缓存、Webhook 路由标签修复、财务模块导航合并、成本批次、目标规划、再平衡、财富规划、可观测性、预算洞察、FX Provider 配置与行情复用。
> 已保留流水余额回写、批量导入、分类/账户/流水 MCP 写工具、期初持仓与持仓快照导入、资产转账现金联动、账户 ETF/额外费率等能力。
> 新增管理员全局 OpenClaw Key（`/auth/api-keys/openclaw` 支持 `access=global` / `*:*`，仅管理员）；汇率自动同步调整为北京时间 08:20（UTC 00:20）。
> 新增调度任务最终失败 Webhook 告警、当前用户权限集合返回，前端 viewer 角色按权限隐藏资产写操作按钮。
> 新增美食历史记录与回顾（031_food_history）、永久 API Key、ShopChecker 美团团购/酒店价格监控，并修复优惠有效期时区误判。
> 已包含调度器消费 scheduler:tasks 队列修复，确保任务按队列执行。
> 已包含主体 parent_id=0 作为根主体的修复及最新资产/IA 回归测试文档。
> 已包含最新 IA 券商对账单导入：JSON / CSV / XLSX / XLS、GBK 表头兼容与 MCP 只读导入动作。
> 已包含最新资产汇率兜底/过期提示、财务 MCP 工具、Goodser 图鉴图片删除接口。
> 已包含 IA/调度路由强制登录鉴权、腾讯行情源与移动端 IA 横向滚动修复。
> 美食管理新增：厨具及功能管理、食材/调料及价格记录管理、储值卡编辑与赠金流水。
> 老模块检查：login3rd 会话过期文案/状态修正、ShopChecker/Goodser/集成/容器/项目台账回归；项目台账日期本地化。
> 资产条目：拆分为储值、续费、固定资产三个页签；储值可不设周期，储值/固定资产可选是否计入资产。
> 续费：支持付款来源、续费周期、下次续费、截止期（留空为长期）、分类绑定，以及每月/每年续费开销统计。
> 储值打通：资产储值可关联美食储值卡，两边查看、充值、消费并同步余额；加油卡/运营商储值保留在资产管理。
> 主体成员：添加成员改为选择用户，显示 ID + 用户名 + 昵称。
> 交易费率：投资账户支持佣金费率（万5等），交易录入可按账户费率自动计算手续费。
> 高分屏：仪表盘、文件存储、集成管理、Goodser、项目管理等页面取消固定最大宽度，适配 4K。
> 已补充美团团购 / 淘宝闪购外卖接入规划：docs/plans/food-delivery-integration.md。

> 仓库内约定：Compose 文件和 Compose env 保持在 `release/docker/` 下。
> 部署到服务器时，再把这两个文件移动到 `release` 的同级目录使用。

## 1. 服务器最终目录

把 `release/` 放到 Compose 目录下，并把 `release/docker/` 里的两个文件移到 `release` 同级：

```text
/vol2/1000/Server/Docker/GoCore/
├── docker-compose.yml      # 从 release/docker/docker-compose.yml 移上来
├── .env                    # 从 release/docker/.env 移上来
├── data/                   # 运行时生成
├── logs/                   # 运行时生成
└── release/
    ├── server
    ├── config.yaml
    ├── .env                # 应用密钥，不要动
    ├── .env.example
    ├── migrations/postgres/
    ├── README.md
    └── docker/             # 传输用，移完后可删除
```

注意：

- `GoCore/.env` 是 **Compose 接线 env**（PG_USER、PG_PASSWORD、REDIS_* 等）。
- `GoCore/release/.env` 是 **应用密钥 env**（APP_JWT_SECRET、APP_CRYPTO_MASTER_KEY_HEX、RustFS 等）。
- 两份不要混。

## 2. 启动

```bash
cd /vol2/1000/Server/Docker/GoCore

docker compose config
docker compose up -d backend
docker compose logs -f backend
```

首次建表：

```bash
curl -X POST http://127.0.0.1:29090/api/v1/migrate/schema/migrate
```

健康检查：

```bash
curl http://127.0.0.1:29090/api/v1/health/ping
curl http://127.0.0.1:29090/api/v1/health/modules
```

## 3. 域名

- 前端：`https://app.example.com:8408`
- 后端：`https://api.example.com:8408`

## 4. 注意

- `GoCore/.env` 和 `GoCore/release/.env` 含密码/密钥，不要提交到 Git。
- 复用当前数据库时 `PG_SEARCH_PATH=public`；新建专用 schema 时用 `gobackendcore,public`。
- `1panel-network` 必须已存在。
- 二进制为 linux/amd64；ARM 服务器需要重新编译。
