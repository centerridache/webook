# 答辩演示：压 POST /users/login（约 50 秒）
Set-Location $PSScriptRoot

if (-not (Test-Path "config\local.json")) {
    Write-Host "请先: Copy-Item config\local.example.json config\local.json" -ForegroundColor Yellow
    exit 1
}

k6 run login_demo.js
