$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
$webDir = Join-Path $root "web"
$targetDir = Join-Path $root "server\internal\webui\dist"

Push-Location $webDir
try {
    if (-not (Test-Path "node_modules")) {
        npm.cmd ci
    }
    npm.cmd run build
} finally {
    Pop-Location
}

if (Test-Path $targetDir) {
    Remove-Item -Recurse -Force $targetDir
}
Copy-Item -Recurse -Force (Join-Path $webDir "dist") $targetDir
Write-Host "Synced web/dist -> server/internal/webui/dist"
