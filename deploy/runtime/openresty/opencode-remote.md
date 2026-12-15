# OpenCode 远程访问配置（OpenResty 反代）

适用场景：OpenCode server 在 `10.144.144.10:58496`，需要通过固定域名从外部访问。

## 结论

推荐 **OpenResty 反向代理 + 独立子域名 + HTTPS**，比 OpenTunnel 稳定：

- OpenTunnel 当前 `*.opentunnel.xyz` 节点 TLS 握手异常，远端客户端无法连接。
- 自建反代与现有 `go.hailong.site:8408/api` 同一套 OpenResty，域名/证书可控。
- OpenCode 自身已提供密码保护，API 使用 Basic auth（用户名固定 `opencode`）。

**不要挂在 `/opencode/` 子路径**：Web 静态资源、`/api`、`/event` 都按站点根路径生成，子路径容易白屏/事件流断开。  
如果不能再加子域名，使用独立端口 `https://go.hailong.site:8443/`，不要用路径。

## 1. 固定 OpenCode 监听与密码

在 `10.144.144.10` 上执行：

```bash
opencode service set hostname 0.0.0.0
opencode service set port 58496
opencode service set password '换成强密码'
opencode service restart
opencode service status
```

如果是 `opencode serve` 前台/容器方式，使用固定环境变量：

```bash
OPENCODE_PASSWORD='换成强密码' opencode serve --hostname 0.0.0.0 --port 58496
```

验证本机：

```bash
curl -u opencode:'密码' http://127.0.0.1:58496/api/info
```

## 2. DNS 与证书

- 新增 `oc.hailong.site` 的 A/AAAA 记录，指向 OpenResty 节点（与 `go.hailong.site` 同一入口即可）。
- 在 1Panel 申请 Let's Encrypt 证书，或在现有证书中加入该域名。
- 不要复用 `et.hailong.site:8408`；该入口证书/反代当前异常。

## 3. OpenResty 配置

> 当前实测：`https://oc.hailong.site:8408` 证书和反代正常；`443` 未监听。  
> 如果 HTTP `8808` 跳转到 `https://oc.hailong.site/`，会指向不可用的 443。  
> 两种修复：开放 443 并转发到 58496；或把 8808 跳转改为 `https://oc.hailong.site:8408$request_uri` 并去掉 HSTS。

1Panel：网站 → 新建站点 → 域名 `oc.hailong.site` → 反向代理 `http://10.144.144.10:58496`。  
再按 `oc.hailong.site.conf` 补齐 WebSocket/SSE、超时和大请求配置。

关键点：

- `proxy_http_version 1.1`
- `Upgrade` / `Connection` 透传（WebSocket）
- `proxy_buffering off`（SSE/事件流）
- `proxy_read_timeout 3600s`
- `client_max_body_size 1024m`
- 保留原始 URI，不要改写 `/api`、`/auth`、`/event`

## 4. 访问方式

浏览器：

```text
https://oc.hailong.site:8408/
```

- 页面加载后按提示登录/配对。
- 或在服务器执行 `opencode pair`，把链接中的 `http://127.0.0.1:58496` 替换为 `https://oc.hailong.site:8408` 后打开。
- 配对链接 5 分钟有效，失效后重新生成。

OpenCode 客户端：

```text
服务器地址：https://oc.hailong.site:8408
密码：第 1 步设置的密码
```

## 5. 验收

```bash
# 前端
curl -I https://oc.hailong.site:8408/

# API 鉴权
curl -u opencode:'密码' https://oc.hailong.site:8408/api/info

# 未带密码应为 401
curl -i https://oc.hailong.site:8408/api/info
```

客户端连接后确认：

- 会话列表能加载
- 终端可输入/输出（WebSocket 正常）
- 事件流不断开（`/event` 正常）
- 刷新浏览器后会话仍在

## 6. 安全

OpenCode 可以执行本机命令，等同于远程管理员权限：

- 必须使用 HTTPS，禁止直接暴露 58496 明文端口。
- 必须设置强密码；不要使用默认/生成后未保存的密码。
- 如只从 EasyTier/办公网访问，在 OpenResty 增加：
  ```nginx
  allow 10.144.144.0/24;
  deny all;
  ```
- 建议在 OpenResty 增加访问日志与失败告警。
