#!/usr/bin/env sh
# 端到端冒烟：只读接口，不写入数据。
# 用法：
#   SMOKE_BASE_URL=http://localhost:29090 SMOKE_TOKEN='<JWT>' ./scripts/e2e-smoke.sh
# 也可使用 API Key（X-API-Key）：
#   SMOKE_API_KEY='<key>' ./scripts/e2e-smoke.sh
set -eu

BASE="${SMOKE_BASE_URL:-http://localhost:29090}"
TOKEN="${SMOKE_TOKEN:-}"
API_KEY="${SMOKE_API_KEY:-}"

if [ -z "$TOKEN" ] && [ -z "$API_KEY" ]; then
  echo "需要 SMOKE_TOKEN（JWT）或 SMOKE_API_KEY" >&2
  exit 2
fi

auth_header=""
if [ -n "$TOKEN" ]; then
  auth_header="Authorization: Bearer $TOKEN"
elif [ -n "$API_KEY" ]; then
  auth_header="X-API-Key: $API_KEY"
fi

fetch() {
  local path="$1"
  if command -v curl >/dev/null 2>&1; then
    curl -fsS -H "$auth_header" "$BASE$path"
  else
    wget -qO- --header="$auth_header" "$BASE$path"
  fi
}

check() {
  local path="$1"
  local body
  if ! body="$(fetch "$path" 2>/dev/null)"; then
    echo "FAIL $path (request failed)" >&2
    exit 1
  fi
  if ! printf '%s' "$body" | grep -q '"code":0'; then
    echo "FAIL $path (non-zero code)" >&2
    echo "$body" | head -c 300 >&2
    echo >&2
    exit 1
  fi
  echo "ok   $path"
}

check "/api/v1/geo/provider"
check "/api/v1/geo/metrics"
check "/api/v1/geo/regions"
check "/api/v1/geo/audit?limit=5"

check "/api/v1/zzz-food/merchants?page=1&page_size=5"
check "/api/v1/zzz-food/offers?page=1&page_size=5"
check "/api/v1/zzz-food/offers/recommendations/today"
check "/api/v1/zzz-food/offers/calendar/low-price"
check "/api/v1/zzz-food/stored-values"
check "/api/v1/zzz-food/recipes?page=1&page_size=5"
check "/api/v1/zzz-food/recipe-categories"
check "/api/v1/zzz-food/utensils"
check "/api/v1/zzz-food/items"

check "/api/v1/zzz-asset/overview"
check "/api/v1/zzz-asset/accounts"
check "/api/v1/zzz-asset/items"
check "/api/v1/zzz-asset/categories"
check "/api/v1/zzz-asset/ledger?page=1&page_size=5"
check "/api/v1/zzz-asset/bills/monthly"
check "/api/v1/zzz-asset/bills/yearly"
check "/api/v1/zzz-asset/snapshots"
check "/api/v1/zzz-asset/reconciliation"
check "/api/v1/zzz-asset/retirement/plans"

check "/api/v1/zzz-ia/overview"
check "/api/v1/zzz-ia/accounts"
check "/api/v1/zzz-ia/assets"
check "/api/v1/zzz-ia/positions"
check "/api/v1/zzz-ia/transactions?page=1&page_size=5"
check "/api/v1/zzz-ia/cash-flows?page=1&page_size=5"
check "/api/v1/zzz-ia/dca-plans"
check "/api/v1/zzz-ia/alerts"
check "/api/v1/zzz-ia/analytics/equity-curve"
check "/api/v1/zzz-ia/analytics/returns"
check "/api/v1/zzz-ia/analytics/risk"

check "/api/v1/developmentmanager/projects?page=1&page_size=5"

echo "all smoke checks passed"
