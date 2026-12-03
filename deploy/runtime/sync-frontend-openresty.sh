#!/bin/sh
# 只升级前端（方式 B：OpenResty 直接托管 dist）。
# 不编译后端、不重启 backend。
#
# 用法：
#   ./sync-frontend-openresty.sh
# 覆盖站点目录：
#   SITE_ROOT=/path/to/site/index ./sync-frontend-openresty.sh
# 三个仓库不在脚本上三级：
#   ALLINOST_ROOT=/path/to/parent ./sync-frontend-openresty.sh
set -eu

cd "$(dirname "$0")"

ROOT="${ALLINOST_ROOT:-$(cd ../../.. && pwd)}"
SITE_ROOT="${SITE_ROOT:-${1:-/vol2/1000/Server/1Panel/1panel/www/sites/app.example.com/index}}"

if [ ! -d "$SITE_ROOT" ]; then
  echo "网站目录不存在: $SITE_ROOT" >&2
  exit 1
fi

echo "==> 构建前端"
docker compose --profile build run --rm frontend-build

echo "==> 同步 dist -> $SITE_ROOT"
if command -v rsync >/dev/null 2>&1; then
  rsync -a --delete \
    --exclude='.well-known' \
    --exclude='.user.ini' \
    --exclude='.htaccess' \
    "$ROOT/Go-Frontend-Core/dist/" "$SITE_ROOT/"
else
  echo "未找到 rsync，改为覆盖复制（旧的 hash 资源会保留）"
  (cd "$ROOT/Go-Frontend-Core/dist" && tar -cf - .) | (cd "$SITE_ROOT" && tar -xf -)
fi

echo "==> 完成；静态文件已更新，浏览器强刷即可"
