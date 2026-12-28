param(
    [string]$BinarySource = ".\bin\clouddrive.exe",
    [string]$ServerUrl = "https://drive.example.com",
    [string]$ClientId = $env:COMPUTERNAME.ToLower(),
    [string]$SyncDir = (Join-Path $env:USERPROFILE "CloudDrive"),
    [switch]$EnableAutoStart
)

$ErrorActionPreference = "Stop"

if (-not (Test-Path $BinarySource)) {
    throw "Binary tidak ditemukan: $BinarySource. Build dulu dengan go build atau unduh dari release."
}

$InstallRoot = Join-Path $env:LOCALAPPDATA "CloudDrive"
$BinDir = Join-Path $InstallRoot "bin"
$ExeDest = Join-Path $BinDir "clouddrive.exe"
$ConfigPath = Join-Path $InstallRoot "config.json"

New-Item -ItemType Directory -Force -Path $BinDir, $SyncDir | Out-Null
Copy-Item -Path $BinarySource -Destination $ExeDest -Force

$IgnoreSrc = ".\client\configs\default.syncignore"
$AppDataDir = Join-Path $env:APPDATA "CloudDrive"
$IgnoreDst = Join-Path $AppDataDir "syncignore"
New-Item -ItemType Directory -Force -Path $AppDataDir | Out-Null
if ((Test-Path $IgnoreSrc) -and -not (Test-Path $IgnoreDst)) {
    Copy-Item -Path $IgnoreSrc -Destination $IgnoreDst -Force
}

if (-not (Test-Path $ConfigPath)) {
    $cfg = [ordered]@{
        server_url            = $ServerUrl
        client_id             = $ClientId
        sync_dir              = $SyncDir
        poll_interval_seconds = 30
        debounce_ms           = 800
        chunk_size_bytes      = 4194304
        max_parallel_chunks   = 2
        safety_guard          = [ordered]@{
            max_delete_percent = 20
            max_delete_count   = 100
        }
        rate_limit            = [ordered]@{
            upload_kbps   = 0
            download_kbps = 0
        }
    }
    $json = $cfg | ConvertTo-Json -Depth 4
    [System.IO.File]::WriteAllText($ConfigPath, $json, (New-Object System.Text.UTF8Encoding $false))
}

if ($EnableAutoStart) {
    $StartupDir = [Environment]::GetFolderPath("Startup")
    $CmdFile = Join-Path $StartupDir "CloudDrive-Sync.cmd"
    $content = "@echo off`r`nstart `"`" /min `"$ExeDest`" sync -config `"$ConfigPath`"`r`n"
    Set-Content -Path $CmdFile -Value $content -Encoding ASCII
    Write-Host "Auto-start terdaftar di: $CmdFile"
}

Write-Host "CloudDrive Client terpasang (user-scope)!"
Write-Host "  Binary  : $ExeDest"
Write-Host "  Config  : $ConfigPath"
Write-Host "  SyncDir : $SyncDir"
Write-Host ""
Write-Host "Langkah berikutnya:"
Write-Host "  1. Login (token disimpan terenkripsi DPAPI):"
Write-Host "     `"$ExeDest`" login -server `"$ServerUrl`" -username `"<USERNAME>`" -password `"<PASSWORD>`" -client-id `"$ClientId`""
Write-Host "  2. Jalankan sinkronisasi:"
Write-Host "     `"$ExeDest`" sync -config `"$ConfigPath`""
