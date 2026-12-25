param(
    [switch]$RemoveConfig
)

$ErrorActionPreference = "Stop"

$InstallRoot = Join-Path $env:LOCALAPPDATA "CloudDrive"
$StartupDir = [Environment]::GetFolderPath("Startup")
$CmdFile = Join-Path $StartupDir "CloudDrive-Sync.cmd"

if (Test-Path $CmdFile) {
    Remove-Item -Path $CmdFile -Force
    Write-Host "Auto-start dihapus: $CmdFile"
}

Get-Process -Name "clouddrive" -ErrorAction SilentlyContinue | Stop-Process -Force

if ($RemoveConfig) {
    if (Test-Path $InstallRoot) {
        Remove-Item -Path $InstallRoot -Recurse -Force
        Write-Host "Binary & config dihapus: $InstallRoot"
    }
} else {
    $BinDir = Join-Path $InstallRoot "bin"
    if (Test-Path $BinDir) {
        Remove-Item -Path $BinDir -Recurse -Force
        Write-Host "Binary dihapus: $BinDir (config & folder sync tetap aman)."
    }
}

Write-Host "Uninstall selesai. Folder sinkronisasi pengguna tidak disentuh."
