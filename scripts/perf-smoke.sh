#!/usr/bin/env sh
# 简易性能基线：对关键只读接口做 N 次串行请求，输出平均耗时。
# 注意：主服务全局限流 100 次/分钟，N 不要太大；默认 5，9 个接口共 45 次。
# 用法：
#   SMOKE_TOKEN='<JWT>' N=5 ./scripts/perf-smoke.sh
#   SMOKE_API_KEY='<key>' N=5 ./scripts/perf-smoke.sh
set -eu

BASE="${SMOKE_BASE_URL:-http://localhost:29090}"
N="${N:-5}"
TOKEN="${SMOKE_TOKEN:-}"
API_KEY="${SMOKE_API_KEY:-}"

if [ -z "$TOKEN" ] && [ -z "$API_KEY" ]; then
  echo "需要 SMOKE_TOKEN 或 SMOKE_API_KEY" >&2
  exit 2
fi
if [ -n "$TOKEN" ]; then
  auth_header="Authorization: Bearer $TOKEN"
else
  auth_header="X-API-Key: $API_KEY"
fi

measure() {
  path="$1"
  out=$(AUTH_HEADER="$auth_header" BASE="$BASE" REQ_PATH="$path" N="$N" \
    /usr/bin/time -f '%e' sh -c '
      i=0
      while [ "$i" -lt "$N" ]; do
        wget -qO /dev/null --header="$AUTH_HEADER" "$BASE$REQ_PATH" || exit 1
        i=$((i+1))
      done
    ' 2>&1) || { printf '%-42s FAILED\n' "$path"; return; }
  t=$(printf '%s\n' "$out" | awk 'END{print $NF}')
  avg=$(awk -v a="$t" -v n="$N" 'BEGIN{printf "%.2f", (a/n)*1000}')
  printf '%-42s avg %8s ms   (%s requests)\n' "$path" "$avg" "$N"
}

echo "perf baseline: N=$N base=$BASE"
measure "/api/v1/geo/provider"
measure "/api/v1/zzz-food/offers?page=1&page_size=20"
measure "/api/v1/zzz-food/recipes?page=1&page_size=20"
measure "/api/v1/zzz-asset/overview"
measure "/api/v1/zzz-asset/ledger?page=1&page_size=20"
measure "/api/v1/zzz-asset/bills/monthly"
measure "/api/v1/zzz-ia/overview"
measure "/api/v1/zzz-ia/positions"
measure "/api/v1/developmentmanager/projects?page=1&page_size=20"
