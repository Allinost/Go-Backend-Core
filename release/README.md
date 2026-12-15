# Go-Backend-Core Release

- Commit: 31f91be + working tree（本地资产/美食/高分屏等改动）
- Branch: feature-V3
- Built: 2026-12-15
- Binary: `./server`（linux/amd64，CGO disabled，已 strip）

> 本次包含财务域迁移 020–030；部署后需执行一次 schema migrate。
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
