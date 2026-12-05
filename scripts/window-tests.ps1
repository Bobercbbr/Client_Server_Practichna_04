$root = Split-Path -Parent $PSScriptRoot
$Host.UI.RawUI.WindowTitle = 'DEVICE REGISTRY TESTS'
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
$OutputEncoding = [System.Text.Encoding]::UTF8
chcp 65001 > $null
$Host.UI.RawUI.BackgroundColor = 'Black'
$Host.UI.RawUI.ForegroundColor = 'Gray'
$Host.UI.RawUI.WindowSize = New-Object System.Management.Automation.Host.Size(118, 34)
$Host.UI.RawUI.BufferSize = New-Object System.Management.Automation.Host.Size(118, 500)
Clear-Host
Set-Location $root

Write-Host 'PS C:\ClientServer_Practichna_04> go vet ./...' -ForegroundColor White
go vet ./...
Write-Host 'PS C:\ClientServer_Practichna_04> go test -race -count=1 -cover ./...' -ForegroundColor White
go test -race -count=1 -cover ./...
Write-Host ''
Write-Host 'PS C:\ClientServer_Practichna_04> go test -race -count=1 ./...' -ForegroundColor White
go test -race -count=1 ./...
Write-Host ''
Read-Host 'Натисніть Enter, щоб закрити вікно'
