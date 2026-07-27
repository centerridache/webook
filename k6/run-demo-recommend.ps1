# 答辩演示：压 POST /articles/recommend（约 50 秒）
# 用法：在 k6 目录执行 .\run-demo-recommend.ps1
# 首次：Copy-Item config\local.example.json config\local.json 并填写测试账号

$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot

if (-not (Test-Path "config\local.json")) {
    Write-Host "请先复制配置: Copy-Item config\local.example.json config\local.json" -ForegroundColor Yellow
    Write-Host "并填写 testEmail / testPassword（专用测试账号）" -ForegroundColor Yellow
    exit 1
}

if (-not (Get-Command k6 -ErrorAction SilentlyContinue)) {
    Write-Host "未找到 k6，请先安装: https://k6.io/docs/get-started/installation/" -ForegroundColor Red
    exit 1
}

Write-Host "BASE_URL 默认 http://localhost:8080（见 config/local.json）" -ForegroundColor Cyan
Write-Host "确保 webook :8080 与 gRPC 子服务已启动" -ForegroundColor Cyan
k6 run recommend_demo.js
