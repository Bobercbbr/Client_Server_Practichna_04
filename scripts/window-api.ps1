param(
    [ValidateSet('create', 'read', 'update', 'delete')]
    [string]$Stage = 'create'
)

$root = Split-Path -Parent $PSScriptRoot
$Host.UI.RawUI.WindowTitle = 'DEVICE REGISTRY ' + $Stage.ToUpper()
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
$OutputEncoding = [System.Text.Encoding]::UTF8
chcp 65001 > $null
$Host.UI.RawUI.BackgroundColor = 'Black'
$Host.UI.RawUI.ForegroundColor = 'Gray'
$Host.UI.RawUI.WindowSize = New-Object System.Management.Automation.Host.Size(118, 44)
$Host.UI.RawUI.BufferSize = New-Object System.Management.Automation.Host.Size(118, 500)
Clear-Host
Set-Location $root
& (Join-Path $root 'scripts\demo-api.ps1') -Stage $Stage
Write-Host ''
Read-Host 'Натисніть Enter, щоб закрити вікно'
