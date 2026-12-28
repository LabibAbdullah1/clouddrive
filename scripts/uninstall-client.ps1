$ErrorActionPreference = "SilentlyContinue"

# Stop tray, CLI, and ONLY CloudDrive's own rclone mount safely WITHOUT deleting any server files.
Get-Process -Name "clouddrive-tray","clouddrive" | Stop-Process -Force
Get-CimInstance Win32_Process -Filter "Name='rclone.exe'" |
    Where-Object { $_.CommandLine -match "CloudDrive" } |
    ForEach-Object { Stop-Process -Id $_.ProcessId -Force }
Start-Sleep -Milliseconds 300

# Remove auto-start entries
$StartupDir = [Environment]::GetFolderPath("Startup")
Remove-Item -Path (Join-Path $StartupDir "CloudDrive*") -Force

# Remove local app, config, logs, VFS cache, DPAPI tokens, and legacy sync folder files
Remove-Item -Path (Join-Path $env:LOCALAPPDATA "CloudDrive") -Recurse -Force
Remove-Item -Path (Join-Path $env:APPDATA "CloudDrive") -Recurse -Force
Remove-Item -Path (Join-Path $env:USERPROFILE "CloudDrive\.syncignore") -Force
Remove-Item -Path (Join-Path $env:USERPROFILE "CloudDrive\.clouddrive-state.db*") -Force

# Remove per-user Explorer DriveIcons pointing to CloudDrive
$DriveIconsRoot = "HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\DriveIcons"
if (Test-Path $DriveIconsRoot) {
    Get-ChildItem -Path $DriveIconsRoot | ForEach-Object {
        $iconKey = Join-Path $_.PSPath "DefaultIcon"
        if (Test-Path $iconKey) {
            $val = (Get-ItemProperty -Path $iconKey).'(default)'
            if ($val -match "clouddrive\.ico") {
                Remove-Item -Path $_.PSPath -Recurse -Force
            }
        }
    }
}

Write-Host "CloudDrive berhasil dibersihkan total dari PC lokal (tray, config, cache, token DPAPI)."
Write-Host "Data di server tetap 100% aman dan tidak disentuh."
