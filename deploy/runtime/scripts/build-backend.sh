#!/bin/sh
# 在 golang:1.26-alpine 容器内执行，源码通过 /src 绑定挂载。
# 产物写到宿主机的 Go-Backend-Core/bin/。
set -eu

cd /src

# 静态编译：运行容器不需要 glibc / CGO
export CGO_ENABLED=0
export GOOS=linux
if [ -n "${TARGETARCH:-}" ]; then
  export GOARCH="$TARGETARCH"
else
  export GOARCH="$(go env GOARCH)"
fi

# 可选：修改了 Swagger 注解时再生成（需要网络拉取 swag）
# go run github.com/swaggo/swag/cmd/swag@v1.16.4 init \
#   -g cmd/server/docs.go -o api/swagger --parseDependency --parseInternal

mkdir -p bin

echo "==> 编译 server (${GOOS}/${GOARCH})"
# -buildvcs=false：源码目录带 .git 且属主不一致时，避免 Go 读取 VCS 失败
go build -trimpath -buildvcs=false -ldflags="-s -w" -o bin/server ./cmd/server/

echo "==> 编译 v3admin (${GOOS}/${GOARCH})"
go build -trimpath -buildvcs=false -ldflags="-s -w" -o bin/v3admin ./cmd/v3admin/

echo "==> 完成"
ls -lh bin/server bin/v3admin
