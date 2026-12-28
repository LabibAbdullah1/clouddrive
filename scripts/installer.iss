#define MyAppName "CloudDrive"
#ifndef MyAppVersion
  #define MyAppVersion "5.0.0"
#endif
#define MyAppPublisher "LabibAbdullah1"
#define MyAppURL "https://github.com/LabibAbdullah1/clouddrive"
#define MyAppExeName "clouddrive-tray.exe"

[Setup]
AppId={{8E5F3A7B-4D1C-4B9E-9A2E-7C1D5F8A9B10}
AppName={#MyAppName}
AppVersion={#MyAppVersion}
AppPublisher={#MyAppPublisher}
AppPublisherURL={#MyAppURL}
DefaultDirName={localappdata}\CloudDrive\bin
DisableDirPage=yes
DefaultGroupName={#MyAppName}
PrivilegesRequired=lowest
CloseApplications=yes
RestartApplications=yes
OutputDir=..\dist
OutputBaseFilename=CloudDrive-Setup
SetupIconFile=..\assets\clouddrive.ico
UninstallDisplayIcon={app}\clouddrive.ico
Compression=lzma2
SolidCompression=yes
WizardStyle=modern

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "autostart"; Description: "Run CloudDrive automatically when Windows starts"; Flags: checkedonce
Name: "installdeps"; Description: "Install WinFsp & rclone via winget (required for virtual drive E:)"; Flags: checkedonce

[Files]
Source: "..\bin\clouddrive.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\bin\clouddrive-tray.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\assets\clouddrive.ico"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\client\configs\default.syncignore"; DestDir: "{userappdata}\CloudDrive"; DestName: "syncignore"; Flags: onlyifdoesntexist

[Icons]
Name: "{group}\CloudDrive Tray"; Filename: "{app}\{#MyAppExeName}"; IconFilename: "{app}\clouddrive.ico"
Name: "{group}\CloudDrive Account"; Filename: "{app}\{#MyAppExeName}"; Parameters: "-settings"; IconFilename: "{app}\clouddrive.ico"
Name: "{group}\Open Sync Folder"; Filename: "{%USERPROFILE}\CloudDrive"
Name: "{group}\Uninstall CloudDrive"; Filename: "{uninstallexe}"
Name: "{userstartup}\CloudDrive"; Filename: "{app}\{#MyAppExeName}"; IconFilename: "{app}\clouddrive.ico"; Tasks: autostart

[Run]
Filename: "winget"; Parameters: "install --id WinFsp.WinFsp -e --accept-package-agreements --accept-source-agreements --silent"; StatusMsg: "Installing WinFsp (virtual drive driver)..."; Flags: runhidden waituntilterminated; Tasks: installdeps
Filename: "winget"; Parameters: "install --id Rclone.Rclone -e --accept-package-agreements --accept-source-agreements --silent"; StatusMsg: "Installing rclone (streaming mount engine)..."; Flags: runhidden waituntilterminated; Tasks: installdeps
Filename: "{app}\{#MyAppExeName}"; Description: "Launch CloudDrive Tray now"; Flags: nowait postinstall skipifsilent

[UninstallRun]
; Safely stop tray & CLI WITHOUT touching unrelated rclone processes or deleting any server files.
Filename: "taskkill.exe"; Parameters: "/F /IM clouddrive-tray.exe"; Flags: runhidden waituntilterminated; RunOnceId: "KillTray"
Filename: "taskkill.exe"; Parameters: "/F /IM clouddrive.exe"; Flags: runhidden waituntilterminated; RunOnceId: "KillCli"
Filename: "powershell.exe"; Parameters: "-NoProfile -Command ""Get-CimInstance Win32_Process -Filter \""Name='rclone.exe'\"" | Where-Object {{ $_.CommandLine -match 'CloudDrive' } | ForEach-Object {{ Stop-Process -Id $_.ProcessId -Force }"""; Flags: runhidden waituntilterminated; RunOnceId: "KillCloudDriveRclone"

[InstallDelete]
Type: files; Name: "{%USERPROFILE}\CloudDrive\.syncignore"

[UninstallDelete]
Type: filesandordirs; Name: "{localappdata}\CloudDrive"
Type: filesandordirs; Name: "{userappdata}\CloudDrive"
Type: files; Name: "{userstartup}\CloudDrive.lnk"
Type: files; Name: "{userstartup}\CloudDrive-Sync.cmd"
Type: files; Name: "{%USERPROFILE}\CloudDrive\.syncignore"
Type: files; Name: "{%USERPROFILE}\CloudDrive\.clouddrive-state.db"
Type: files; Name: "{%USERPROFILE}\CloudDrive\.clouddrive-state.db-wal"
Type: files; Name: "{%USERPROFILE}\CloudDrive\.clouddrive-state.db-shm"

[Code]
var
  ServerPage: TInputQueryWizardPage;

procedure InitializeWizard;
begin
  ServerPage := CreateInputQueryPage(wpSelectTasks,
    'CloudDrive Server Connection',
    'Enter your CloudDrive server domain and account credentials.',
    'All files are streamed from the server (auto-cleaned local cache) so your PC storage stays free. Uninstalling will NEVER delete data on your server.');
  ServerPage.Add('Server URL (HTTPS):', False);
  ServerPage.Add('Username:', False);
  ServerPage.Add('Password:', True);
  ServerPage.Add('Preferred Drive Letter (e.g. E:):', False);

  ServerPage.Values[0] := '';
  ServerPage.Values[1] := '';
  ServerPage.Values[2] := '';
  ServerPage.Values[3] := 'E:';
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  ResultCode: Integer;
begin
  Result := '';
  // Stop running CloudDrive tray, CLI, and CloudDrive-owned rclone mount cleanly before overwriting binaries
  // so an update never creates a second duplicate virtual drive (e.g. E: and F:).
  Exec('taskkill.exe', '/F /IM clouddrive-tray.exe', '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
  Exec('taskkill.exe', '/F /IM clouddrive.exe', '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
  Exec('powershell.exe',
    '-NoProfile -Command "Get-CimInstance Win32_Process -Filter \"Name=''rclone.exe''\" | Where-Object { $_.CommandLine -match ''CloudDrive'' } | ForEach-Object { Stop-Process -Id $_.ProcessId -Force }"',
    '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
end;

function ShouldSkipPage(PageID: Integer): Boolean;
begin
  Result := False;
  // During an update (existing config.json found), skip the credentials page completely.
  if (ServerPage <> nil) and (PageID = ServerPage.ID) then
    Result := FileExists(ExpandConstant('{localappdata}\CloudDrive\config.json'));
end;

function NextButtonClick(CurPageID: Integer): Boolean;
begin
  Result := True;
  if CurPageID = ServerPage.ID then
  begin
    if Trim(ServerPage.Values[0]) = '' then
    begin
      MsgBox('Server URL is required.', mbError, MB_OK);
      Result := False;
    end
    else if Trim(ServerPage.Values[1]) = '' then
    begin
      MsgBox('Username is required.', mbError, MB_OK);
      Result := False;
    end;
  end;
end;

procedure CurStepChanged(CurStep: TSetupStep);
var
  CfgPath, SyncDir, Json, ServerUrl, Username, Password, DriveLetter, ClientId: String;
  ResultCode: Integer;
begin
  if CurStep = ssPostInstall then
  begin
    ServerUrl := Trim(ServerPage.Values[0]);
    Username := Trim(ServerPage.Values[1]);
    Password := ServerPage.Values[2];
    DriveLetter := Uppercase(Trim(ServerPage.Values[3]));
    if DriveLetter = '' then DriveLetter := 'E:';
    if (Length(DriveLetter) = 1) then DriveLetter := DriveLetter + ':';

    ClientId := Lowercase(GetComputerNameString());
    SyncDir := ExpandConstant('{%USERPROFILE}\CloudDrive');
    ForceDirectories(SyncDir);
    CfgPath := ExpandConstant('{localappdata}\CloudDrive\config.json');

    // Preserve existing user settings during updates.
    if not FileExists(CfgPath) then
    begin
      StringChangeEx(SyncDir, '\', '\\', True);
      Json := '{' + #13#10 +
              '  "server_url": "' + ServerUrl + '",' + #13#10 +
              '  "client_id": "' + ClientId + '",' + #13#10 +
              '  "sync_dir": "' + SyncDir + '",' + #13#10 +
              '  "poll_interval_seconds": 30,' + #13#10 +
              '  "debounce_ms": 800,' + #13#10 +
              '  "chunk_size_bytes": 4194304,' + #13#10 +
              '  "max_parallel_chunks": 2,' + #13#10 +
              '  "safety_guard": { "max_delete_percent": 20, "max_delete_count": 100, "max_upload_count": 5000 },' + #13#10 +
              '  "rate_limit": { "upload_kbps": 0, "download_kbps": 0 },' + #13#10 +
              '  "mount": {' + #13#10 +
              '    "enabled": true,' + #13#10 +
              '    "auto_mount": true,' + #13#10 +
              '    "drive_letter": "' + DriveLetter + '",' + #13#10 +
              '    "username": "' + Username + '",' + #13#10 +
              '    "cache_max_size": "1G",' + #13#10 +
              '    "cache_max_age": "10m",' + #13#10 +
              '    "sync_folder_enabled": false' + #13#10 +
              '  }' + #13#10 +
              '}' + #13#10;
      SaveStringToFile(CfgPath, Json, False);

      if Password <> '' then
      begin
        Exec(ExpandConstant('{app}\clouddrive.exe'),
          'mount-login -client-id "' + ClientId + '" -password "' + Password + '"',
          '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
        Exec(ExpandConstant('{app}\clouddrive.exe'),
          'login -server "' + ServerUrl + '" -username "' + Username + '" -password "' + Password + '" -client-id "' + ClientId + '"',
          '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
      end;
    end;
  end;
end;
