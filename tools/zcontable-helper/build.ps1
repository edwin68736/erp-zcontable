# Compila el auxiliar de ZContable (Windows 64 bits), corre sus pruebas y deja una copia en
# frontend/public/downloads/ para que el ERP la ofrezca como descarga (botón PLAME de Claves SOL).
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot

go vet ./...
go test ./...

$env:GOOS = 'windows'; $env:GOARCH = 'amd64'; $env:CGO_ENABLED = '0'
New-Item -ItemType Directory -Force dist | Out-Null
# -H=windowsgui: sin ventana de consola. -s -w: sin símbolos de depuración.
go build -trimpath -ldflags '-H=windowsgui -s -w' -o dist/ZContableHelper.exe .

$dest = Join-Path $PSScriptRoot '..\..\frontend\public\downloads'
New-Item -ItemType Directory -Force $dest | Out-Null
Copy-Item dist/ZContableHelper.exe (Join-Path $dest 'ZContableHelper.exe') -Force
Get-Item dist/ZContableHelper.exe | Select-Object Name, Length, LastWriteTime
