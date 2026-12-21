#!/usr/bin/env bash
# 发布前安全扫描：gosec（含 SQL 注入等 SAST）+ govulncheck（依赖漏洞）+ Semgrep（SQL/XSS 专用规则）。
# 用法: bash scripts/security-scan.sh
# 报告输出到 security-reports/（默认不入库），任一工具失败或发现风险时脚本以非 0 退出。
set -uo pipefail

REPORT_DIR="${SECURITY_REPORT_DIR:-security-reports}"
mkdir -p "$REPORT_DIR"

status=0

echo "==> gosec SAST (SQL injection / unsafe patterns)"
if command -v gosec >/dev/null 2>&1; then
  rm -f "$REPORT_DIR/gosec.json" "$REPORT_DIR/gosec.stderr"
  # 直接将 JSON 写 stdout（-out 在无问题时可能不落盘），并显式限定生产包路径避免扫描 .tmp 临时脚本。
  if ! gosec -severity high -confidence medium -fmt=json ./zzz/... ./internal/... ./cmd/... ./pkg/... >"$REPORT_DIR/gosec.json" 2>"$REPORT_DIR/gosec.stderr"; then
    echo "gosec 发现高风险问题或执行失败，查看 $REPORT_DIR/gosec.json"
    status=1
  fi
else
  echo "缺少 gosec：请 go install github.com/securego/gosec/v2/cmd/gosec@latest"
  status=1
fi

echo "==> govulncheck dependency vulnerabilities"
if command -v govulncheck >/dev/null 2>&1; then
  rm -f "$REPORT_DIR/govulncheck.json"
  if ! govulncheck -format=json ./... >"$REPORT_DIR/govulncheck.json" 2>"$REPORT_DIR/govulncheck.stderr"; then
    echo "govulncheck 发现受影响漏洞或执行失败，查看 $REPORT_DIR/govulncheck.json"
    status=1
  fi
else
  echo "缺少 govulncheck：请 go install golang.org/x/vuln/cmd/govulncheck@latest"
  status=1
fi

echo "==> Semgrep SQL/XSS rules"
if command -v semgrep >/dev/null 2>&1; then
  rm -f "$REPORT_DIR/semgrep.json"
  if ! SEMGREP_SEND_METRICS=off semgrep scan --config .semgrep/sql-xss.yml --json --output "$REPORT_DIR/semgrep.json" --error --metrics=off --exclude .tmp --exclude security-reports --exclude reports --exclude backups .; then
    echo "Semgrep 发现 SQL/XSS 风险或执行失败，查看 $REPORT_DIR/semgrep.json"
    status=1
  fi
else
  echo "缺少 semgrep：请安装 Semgrep CLI 后重试（brew/pipx install semgrep 或官方安装脚本）"
  status=1
fi

if [ "$status" -ne 0 ]; then
  echo "安全扫描未通过，请修复后重新执行；报告目录: $REPORT_DIR"
  exit "$status"
fi
echo "安全扫描通过，报告目录: $REPORT_DIR"
