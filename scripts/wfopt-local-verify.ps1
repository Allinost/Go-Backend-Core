# WF-OPT 本地可执行验证（Windows PowerShell）
# 用法：powershell -ExecutionPolicy Bypass -File scripts/wfopt-local-verify.ps1
$ErrorActionPreference = 'Stop'

Write-Host '==> backend go build ./...'
go build ./...
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Write-Host '==> backend go test -short -count=1 -p 1 ./...'
go test -short -count=1 -p 1 -timeout 600s ./...
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

$frontend = Join-Path (Split-Path -Parent $PSScriptRoot) '..\Go-Frontend-Core'
if (Test-Path (Join-Path $frontend 'package.json')) {
    Push-Location $frontend
    try {
        Write-Host "==> frontend typecheck ($frontend)"
        npm run typecheck
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
        Write-Host "==> frontend build ($frontend)"
        npm run build
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    } finally {
        Pop-Location
    }
} else {
    Write-Host "==> skip frontend: package.json not found at $frontend"
}

Write-Host '==> wfopt local verify ok'
