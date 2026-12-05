# Empaqueta la extensión «ZContable Accesos» en un .zip y deja una copia en frontend/public/downloads/ para que el ERP la ofrezca.
# Solo van los archivos de la extensión (no las pruebas).
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot

$files = 'manifest.json', 'background.js', 'erp-bridge.js', 'fill.js', 'filler.js'
New-Item -ItemType Directory -Force dist | Out-Null
$zip = Join-Path $PSScriptRoot 'dist\ZContableAccesos.zip'
if (Test-Path $zip) { Remove-Item $zip -Force }
Compress-Archive -Path $files -DestinationPath $zip

$dest = Join-Path $PSScriptRoot '..\..\frontend\public\downloads'
New-Item -ItemType Directory -Force $dest | Out-Null
Copy-Item $zip (Join-Path $dest 'ZContableAccesos.zip') -Force
Get-Item $zip | Select-Object Name, Length, LastWriteTime
