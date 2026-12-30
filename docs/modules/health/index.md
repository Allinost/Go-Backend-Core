# Health 健康检查模块

路径前缀：`/api/v1/health`（调试引擎 `:29092` 同样挂载本模块）。用于存活/依赖健康检查、模块列表与内网调试观测。

## 端点与访问控制

| 端点 | 访问控制 | 说明 |
|---|---|---|
| `GET /api/v1/health/ping` | 公开 | 存活检查，返回 pong |
| `GET /api/v1/health/health` | 公开 | 聚合依赖健康状态；降级返回 503 |
| `GET /api/v1/health/modules` | 公开 | 已注册模块列表（保持 23 模块验收/排障入口） |
| `GET /api/v1/health/info` | 默认仅本机直连 | 服务/运行时/模块等调试信息 |
| `GET /api/v1/health/metrics` | 默认仅本机直连 | Prometheus 指标 |
| `GET /api/v1/health/echo` | 公开调试 | 回显请求信息；敏感请求头已脱敏 |

## 调试端点收敛

- 配置项：`health.expose_debug`，环境变量 `APP_HEALTH_EXPOSE_DEBUG`，默认 `false`。
- `false` 时 `/info`、`/metrics` 仅允许**无任何转发头**（`X-Forwarded-For` / `X-Real-IP` / `Forwarded` / `X-Forwarded-Proto` / `X-Forwarded-Host`）的本机回环直连；公网请求或经 OpenResty/反代进入的请求返回 `403`（统一错误响应）。
- `true` 时允许内网/公网访问，仅建议在调试端口 `29092` 仅内网可达时用于 Prometheus 等内部采集；公网反代仍应拒绝 `/api/v1/health/info`、`/metrics`、`/echo`。
- 生产启动时 `APP_HEALTH_EXPOSE_DEBUG` 保持 `false`；部署验证与 UAT 使用 `/health/ping`、`/health/health`、`/health/modules` 即可，不受收敛影响。

## 相关配置

TrustedProxies、CORS 与安全响应头见 [`docs/deployment.md`](../../deployment.md)；模块健康指标不依赖匿名暴露 `/health/info` 或 `/health/metrics`。
