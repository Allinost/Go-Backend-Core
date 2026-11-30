#!/bin/sh
# 在 node:22-alpine 容器内执行。
# /app   = Go-Frontend-Core（绑定挂载）
# /nkui-src = NKUI（只读绑定挂载）
# /NKUI  = 容器内临时副本，用于满足 package.json 的 file:../NKUI/Vue3
set -eu

cd /app

echo "==> 准备 NKUI 源码（file:../NKUI/Vue3）"
rm -rf /NKUI/Vue3
mkdir -p /NKUI/Vue3
# 不复制宿主机的 node_modules / dist，保证构建干净
tar -C /nkui-src/Vue3 \
  --exclude='node_modules' \
  --exclude='./node_modules' \
  --exclude='dist' \
  --exclude='./dist' \
  -cf - . | tar -C /NKUI/Vue3 -xf -

echo "==> 安装前端依赖"
if [ -f package-lock.json ]; then
  npm ci --no-audit --no-fund
else
  npm install --no-audit --no-fund
fi

# NKUI 以源码方式被引用，让它内部的 vue / marked 解析到前端自己的依赖，
# 避免出现两份 Vue。该软链只在当前一次性容器内有效，不会污染宿主机。
ln -sfn /app/node_modules /NKUI/Vue3/node_modules

echo "==> 构建 dist"
npm run build

echo "==> 完成"
ls -lh dist/index.html
