param(
    [ValidateSet('create', 'read', 'update', 'delete')]
    [string]$Stage = 'create'
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$tmp = Join-Path $root 'docs\tmp\response.json'
New-Item -ItemType Directory -Force -Path (Split-Path $tmp) | Out-Null

function Show-Json {
    param([string]$Path)
    if ((Test-Path $Path) -and (Get-Item $Path).Length -gt 0) {
        & python -c "import json,sys,io; data=json.load(io.open(sys.argv[1], encoding='utf-8-sig')); print(json.dumps(data, ensure_ascii=False, indent=2))" $Path
    }
    else {
        Write-Host '(тіло відповіді відсутнє)' -ForegroundColor DarkGray
    }
}

function Invoke-Api {
    param(
        [string]$Method,
        [string]$Path,
        [string]$Payload
    )

    $curlArgs = @('-s', '-o', $tmp, '-w', '%{http_code}', '-X', $Method, "http://127.0.0.1:8080$Path")
    if ($Payload) {
        $curlArgs += @('-H', 'Content-Type: application/json', '-d', "@$Payload")
    }

    $display = "curl.exe -s -X $Method http://127.0.0.1:8080$Path"
    if ($Payload) {
        $display += " -H `"Content-Type: application/json`" -d @$Payload"
    }
    Write-Host ''
    Write-Host $display -ForegroundColor Cyan

    $code = & curl.exe @curlArgs
    if ($LASTEXITCODE -ne 0) {
        Write-Host "curl завершився з кодом $LASTEXITCODE" -ForegroundColor Red
        return
    }
    $color = if ([int]$code -ge 400) { 'Red' } else { 'Green' }
    Write-Host "HTTP $code $([System.Net.HttpStatusCode][int]$code)" -ForegroundColor $color
    Show-Json -Path $tmp
}

switch ($Stage) {
    'create' {
        Write-Host '=== Етап 1: колекція до створення та POST /api/v1/devices ===' -ForegroundColor White
        Invoke-Api -Method GET -Path '/api/v1/devices?status=online&type=sensor'
        Invoke-Api -Method POST -Path '/api/v1/devices' -Payload 'docs/payloads/create.json'
    }
    'read' {
        Write-Host '=== Етап 2: читання створеного ресурсу ===' -ForegroundColor White
        Invoke-Api -Method GET -Path '/api/v1/devices/dev-006'
    }
    'update' {
        Write-Host '=== Етап 3: повна заміна ресурсу через PUT ===' -ForegroundColor White
        Invoke-Api -Method PUT -Path '/api/v1/devices/dev-006' -Payload 'docs/payloads/update.json'
    }
    'delete' {
        Write-Host '=== Етап 4: фільтр, DELETE та повторне читання ===' -ForegroundColor White
        Invoke-Api -Method GET -Path '/api/v1/devices?status=offline&type=sensor'
        Invoke-Api -Method DELETE -Path '/api/v1/devices/dev-006'
        Invoke-Api -Method GET -Path '/api/v1/devices/dev-006'
    }
}
