param(
    [string]$ServerUrl = "",
    [string]$Username = "",
    [string]$DriveLetter = "E:",
    [string]$CacheMaxSize = "1G",
    [string]$CacheMaxAge = "10m",
    [switch]$KeepSyncFolder
)

$ErrorActionPreference = "Stop"

if ([string]::IsNullOrWhiteSpace($ServerUrl)) {
    $ServerUrl = (Read-Host "Masukkan Server URL CloudDrive (contoh: https://drive.domainanda.com)").Trim()
}
if ([string]::IsNullOrWhiteSpace($Username)) {
    $Username = (Read-Host "Masukkan Username akun CloudDrive Anda").Trim()
}
if ([string]::IsNullOrWhiteSpace($ServerUrl) -or [string]::IsNullOrWhiteSpace($Username)) {
    throw "ServerUrl dan Username wajib diisi."
}

# 1. Install WinFsp & rclone via winget jika belum tersedia
if (-not (Get-Command winget -ErrorAction SilentlyContinue)) {
    throw "winget tidak tersedia. Install WinFsp & rclone secara manual dari https://winfsp.dev dan https://rclone.org."
}

Write-Host "Memeriksa / memasang WinFsp..."
winget install --id WinFsp.WinFsp -e --accept-package-agreements --accept-source-agreements --silent | Out-Null

Write-Host "Memeriksa / memasang rclone..."
winget install --id Rclone.Rclone -e --accept-package-agreements --accept-source-agreements --silent | Out-Null

# 2. Update config.json (UTF-8 tanpa BOM)
$AppDir = Join-Path $env:LOCALAPPDATA "CloudDrive"
$ConfigPath = Join-Path $AppDir "config.json"
$ClientId = $env:COMPUTERNAME.ToLower()
$SyncDir = Join-Path $env:USERPROFILE "CloudDrive"
New-Item -ItemType Directory -Force -Path $AppDir, $SyncDir | Out-Null

if (Test-Path $ConfigPath) {
    $raw = [System.IO.File]::ReadAllText($ConfigPath).TrimStart([char]0xFEFF)
    $cfg = $raw | ConvertFrom-Json
    if ($cfg.client_id) { $ClientId = $cfg.client_id }
    if ($cfg.server_url) { $ServerUrl = $cfg.server_url }
    if ($cfg.sync_dir) { $SyncDir = $cfg.sync_dir }
} else {
    $cfg = [pscustomobject]@{
        server_url            = $ServerUrl
        client_id             = $ClientId
        sync_dir              = $SyncDir
        poll_interval_seconds = 30
        debounce_ms           = 800
        chunk_size_bytes      = 4194304
        max_parallel_chunks   = 2
        safety_guard          = [pscustomobject]@{ max_delete_percent = 20; max_delete_count = 100 }
        rate_limit            = [pscustomobject]@{ upload_kbps = 0; download_kbps = 0 }
    }
}

$mountObj = [pscustomobject]@{
    enabled             = $true
    auto_mount          = $true
    drive_letter        = $DriveLetter.ToUpper()
    username            = $Username
    cache_max_size      = $CacheMaxSize
    cache_max_age       = $CacheMaxAge
    sync_folder_enabled = [bool]$KeepSyncFolder
}

if ($cfg.PSObject.Properties["mount"]) {
    $cfg.mount = $mountObj
} else {
    $cfg | Add-Member -NotePropertyName "mount" -NotePropertyValue $mountObj
}

$json = $cfg | ConvertTo-Json -Depth 5
[System.IO.File]::WriteAllText($ConfigPath, $json, (New-Object System.Text.UTF8Encoding $false))

# 3. Simpan password WebDAV terenkripsi dengan Windows DPAPI
$ExePath = Join-Path $AppDir "bin\clouddrive.exe"
if (-not (Test-Path $ExePath)) {
    $ExePath = ".\bin\clouddrive.exe"
}
$secPass = Read-Host "Masukkan password WebDAV untuk user '$Username'" -AsSecureString
$bstr = [System.Runtime.InteropServices.Marshal]::SecureStringToBSTR($secPass)
try {
    $plainPass = [System.Runtime.InteropServices.Marshal]::PtrToStringAuto($bstr)
    & $ExePath mount-login -client-id $ClientId -password $plainPass
    if ($LASTEXITCODE -ne 0) { throw "Gagal menyimpan password WebDAV via DPAPI" }
} finally {
    [System.Runtime.InteropServices.Marshal]::ZeroFreeBSTR($bstr)
}

Write-Host ""
Write-Host "=== Virtual Drive Stream Mode Siap! ==="
Write-Host "  Drive      : $DriveLetter (otomatis pindah jika sedang dipakai & diingat)"
Write-Host "  Cache max  : $CacheMaxSize (auto-clean setelah $CacheMaxAge)"
Write-Host "  Server     : $ServerUrl/webdav/"
Write-Host "  Config     : $ConfigPath"
Write-Host ""
Write-Host "Jalankan / restart clouddrive-tray.exe untuk langsung me-mount drive!"
