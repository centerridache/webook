# 论文完整压测：推荐接口（约 2.5 分钟，50 VU）
Set-Location $PSScriptRoot

if (-not (Test-Path "config\local.json")) {
    Write-Host "请先: Copy-Item config\local.example.json config\local.json" -ForegroundColor Yellow
    exit 1
}

$env:K6_PROFILE = "full"
k6 run recommend.js
