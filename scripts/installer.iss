#define MyAppName "CloudDrive"
#define MyAppVersion "1.0.0"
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

[Files]
Source: "..\bin\clouddrive.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\bin\clouddrive-tray.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\assets\clouddrive.ico"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\client\configs\default.syncignore"; DestDir: "{%USERPROFILE}\CloudDrive"; DestName: ".syncignore"; Flags: onlyifdoesntexist

[Icons]
Name: "{group}\CloudDrive Tray"; Filename: "{app}\{#MyAppExeName}"; IconFilename: "{app}\clouddrive.ico"
Name: "{group}\Open Sync Folder"; Filename: "{%USERPROFILE}\CloudDrive"
Name: "{group}\Uninstall CloudDrive"; Filename: "{uninstallexe}"
Name: "{userstartup}\CloudDrive"; Filename: "{app}\{#MyAppExeName}"; IconFilename: "{app}\clouddrive.ico"; Tasks: autostart

[Run]
Filename: "{app}\{#MyAppExeName}"; Description: "Launch CloudDrive Tray now"; Flags: nowait postinstall skipifsilent

[Code]
procedure CurStepChanged(CurStep: TSetupStep);
var
  CfgPath: String;
  SyncDir: String;
  Json: String;
begin
  if CurStep = ssPostInstall then
  begin
    SyncDir := ExpandConstant('{%USERPROFILE}\CloudDrive');
    ForceDirectories(SyncDir);
    CfgPath := ExpandConstant('{localappdata}\CloudDrive\config.json');
    if not FileExists(CfgPath) then
    begin
      StringChangeEx(SyncDir, '\', '\\', True);
      Json := '{' + #13#10 +
              '  "server_url": "https://clouddrive.subly.my.id",' + #13#10 +
              '  "client_id": "' + Lowercase(GetComputerNameString()) + '",' + #13#10 +
              '  "sync_dir": "' + SyncDir + '",' + #13#10 +
              '  "poll_interval_seconds": 30,' + #13#10 +
              '  "debounce_ms": 800,' + #13#10 +
              '  "chunk_size_bytes": 4194304,' + #13#10 +
              '  "max_parallel_chunks": 2,' + #13#10 +
              '  "safety_guard": { "max_delete_percent": 20, "max_delete_count": 100 },' + #13#10 +
              '  "rate_limit": { "upload_kbps": 0, "download_kbps": 0 }' + #13#10 +
              '}' + #13#10;
      SaveStringToFile(CfgPath, Json, False);
    end;
  end;
end;
