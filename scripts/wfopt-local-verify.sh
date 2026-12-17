#!/usr/bin/env bash
# WF-OPT 本地可执行验证（离线可用）：
# 1) 后端构建 + 全量 short 测试（-p 1 避免共享开发库 PG 锁竞争；short 不依赖 TEST_DATABASE_URL）
# 2) 如存在相邻前端仓库，执行前端 typecheck 与 build
# 说明：PG 集成测试、真实页面回归与生产恢复演练需网络恢复后按生产更新手册执行。
set -euo pipefail

echo "==> backend go build ./..."
go build ./...

echo "==> backend go test -short -count=1 -p 1 ./..."
go test -short -count=1 -p 1 -timeout 600s ./...

FRONTEND_DIR="${FRONTEND_DIR:-../Go-Frontend-Core}"
if [[ -f "$FRONTEND_DIR/package.json" ]]; then
  echo "==> frontend typecheck ($FRONTEND_DIR)"
  (cd "$FRONTEND_DIR" && npm run typecheck)
  echo "==> frontend build ($FRONTEND_DIR)"
  (cd "$FRONTEND_DIR" && npm run build)
else
  echo "==> skip frontend: package.json not found at $FRONTEND_DIR"
fi

echo "==> wfopt local verify ok"
