#!/bin/sh
# 日常升级：拉好源码后执行本脚本。
#   - 重新编译后端二进制
#   - 重新构建前端 dist
#   - 重建/重启运行容器（挂载的产物立即生效）
set -eu

cd "$(dirname "$0")"

echo "==> 编译后端"
docker compose --profile build run --rm backend-build

echo "==> 构建前端"
docker compose --profile build run --rm frontend-build

echo "==> 重启运行容器"
docker compose --profile frontend-nginx up -d --force-recreate backend frontend

echo "==> 完成；查看状态：docker compose ps"
