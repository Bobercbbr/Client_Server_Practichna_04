$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$tmp = Join-Path $root 'docs\tmp\error.json'
New-Item -ItemType Directory -Force -Path (Split-Path $tmp) | Out-Null

function Show-Json {
    param([string]$Path)
    if ((Test-Path $Path) -and (Get-Item $Path).Length -gt 0) {
        & python -c "import json,sys,io; data=json.load(io.open(sys.argv[1], encoding='utf-8-sig')); print(json.dumps(data, ensure_ascii=False, indent=2))" $Path
    }
}

function Show-Curl {
    param([string]$Command, [string[]]$CurlArgs)
    Write-Host ''
    Write-Host $Command -ForegroundColor Cyan
    $code = & curl.exe @CurlArgs
    $color = if ([int]$code -ge 400) { 'Red' } else { 'Green' }
    Write-Host "HTTP $code $([System.Net.HttpStatusCode][int]$code)" -ForegroundColor $color
    Show-Json -Path $tmp
}

Write-Host '=== Стандартизовані помилки, CORS та захист від паніки ===' -ForegroundColor White

Show-Curl -Command 'curl.exe -s http://127.0.0.1:8080/api/v1/devices/dev-999' -CurlArgs @(
    '-s', '-o', $tmp, '-w', '%{http_code}', 'http://127.0.0.1:8080/api/v1/devices/dev-999'
)

Show-Curl -Command 'curl.exe -s -X POST http://127.0.0.1:8080/api/v1/devices -H "Content-Type: application/json" -d @docs/payloads/invalid.json' -CurlArgs @(
    '-s', '-o', $tmp, '-w', '%{http_code}', '-X', 'POST',
    '-H', 'Content-Type: application/json',
    '-d', "@$root\docs\payloads\invalid.json",
    'http://127.0.0.1:8080/api/v1/devices'
)

Show-Curl -Command 'curl.exe -s -X POST http://127.0.0.1:8080/api/v1/devices -H "Content-Type: application/json" -d "{name:"' -CurlArgs @(
    '-s', '-o', $tmp, '-w', '%{http_code}', '-X', 'POST',
    '-H', 'Content-Type: application/json',
    '-d', '{"name":',
    'http://127.0.0.1:8080/api/v1/devices'
)

Write-Host ''
Write-Host 'curl.exe -i -X OPTIONS http://127.0.0.1:8080/api/v1/devices -H "Origin: http://127.0.0.1:8081" -H "Access-Control-Request-Method: POST"' -ForegroundColor Cyan
& curl.exe -s -i -X OPTIONS 'http://127.0.0.1:8080/api/v1/devices' `
    -H 'Origin: http://127.0.0.1:8081' `
    -H 'Access-Control-Request-Method: POST' `
    -H 'Access-Control-Request-Headers: Content-Type' | Select-Object -First 11

Show-Curl -Command 'curl.exe -s http://127.0.0.1:8080/api/v1/_demo/panic (навмисна паніка в хендлері)' -CurlArgs @(
    '-s', '-o', $tmp, '-w', '%{http_code}', 'http://127.0.0.1:8080/api/v1/_demo/panic'
)
Write-Host ''
Write-Host 'Сервер залишився живим після паніки - перевіряємо healthz:' -ForegroundColor DarkGray
& curl.exe -s http://127.0.0.1:8080/healthz
Write-Host ''

