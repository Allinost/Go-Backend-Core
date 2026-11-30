#!/bin/sh
# 使用已有 OpenResty（1panel-network）直接托管 dist 时的升级脚本。
# 只做：编译后端 + 构建前端 + 重启 backend + 同步 dist。
# OpenResty 的站点配置 / HTTPS 请在 1Panel 里自行维护。
#
# 本机默认站点目录：
#   /vol2/1000/Server/1Panel/1panel/www/sites/go.hailong.site/index
#
# 用法：
#   ./upgrade-openresty.sh
# 覆盖站点目录：
#   SITE_ROOT=/path/to/site/index ./upgrade-openresty.sh
# 如果三个仓库不在脚本上三级目录：
#   ALLINOST_ROOT=/path/to/parent ./upgrade-openresty.sh
set -eu

cd "$(dirname "$0")"

ROOT="${ALLINOST_ROOT:-$(cd ../../.. && pwd)}"
SITE_ROOT="${SITE_ROOT:-${1:-/vol2/1000/Server/1Panel/1panel/www/sites/go.hailong.site/index}}"
OPENRESTY_CONTAINER="${OPENRESTY_CONTAINER:-}"

if [ ! -d "$SITE_ROOT" ]; then
  echo "网站目录不存在: $SITE_ROOT" >&2
  exit 1
fi

echo "==> 编译后端"
docker compose --profile build run --rm backend-build

echo "==> 构建前端"
docker compose --profile build run --rm frontend-build

echo "==> 重启后端"
docker compose up -d --force-recreate backend

echo "==> 同步 dist -> $SITE_ROOT"
if command -v rsync >/dev/null 2>&1; then
  # 保留 .well-known（证书/ACME 校验）以及 1Panel 可能放入的 .user.ini/.htaccess
  rsync -a --delete \
    --exclude='.well-known' \
    --exclude='.user.ini' \
    --exclude='.htaccess' \
    "$ROOT/Go-Frontend-Core/dist/" "$SITE_ROOT/"
else
  echo "未找到 rsync，改为覆盖复制（旧的 hash 资源会保留）"
  (cd "$ROOT/Go-Frontend-Core/dist" && tar -cf - .) | (cd "$SITE_ROOT" && tar -xf -)
fi

echo "==> 完成"

# OpenResty 在 1panel-network，/api/ 应反代到 http://gobackendcore:29090。
# backend 是 --force-recreate，IP 可能变化；固定 proxy_pass 的配置需要 reload。
if [ -n "$OPENRESTY_CONTAINER" ]; then
  echo "==> reload OpenResty: $OPENRESTY_CONTAINER"
  docker exec "$OPENRESTY_CONTAINER" openresty -s reload
else
  echo "提醒：如果 OpenResty 用固定 proxy_pass http://gobackendcore:29090，请手动 reload："
  echo "    docker exec <openresty容器名> openresty -s reload"
  echo "    # 也可以：OPENRESTY_CONTAINER=<容器名> ./upgrade-openresty.sh"
fi
