; CQUPT C++ 题库客户端 Inno Setup 6 安装脚本。
; 版本通过 /DAppVersion=<version> 注入；Nightly 使用 /DBuildSuffix=-nightly-<date>-<sha>。

#ifndef AppVersion
  #define AppVersion "0.1.0"
#endif

#ifndef BuildSuffix
  #define BuildSuffix ""
#endif

#define AppName "CQUPT C++ 题库"
#define AppPublisher "CloudSwordSage"
#define AppExeName "cqupt-qb.exe"
#define ProjectRoot ".."

[Setup]
AppId={{B5E7E3E4-2C8F-4A4B-9D6B-5C5E6F7A8B9C}
AppName={#AppName}
AppVersion={#AppVersion}
AppVerName={#AppName} v{#AppVersion}
AppPublisher={#AppPublisher}
AppPublisherURL=https://github.com/CloudSwordSage/CQUPT-CPP-Question-Bank
AppSupportURL=https://github.com/CloudSwordSage/CQUPT-CPP-Question-Bank
AppUpdatesURL=https://github.com/CloudSwordSage/CQUPT-CPP-Question-Bank
DefaultDirName={autopf}\CQUPT-CPP-Question-Bank
DefaultGroupName={#AppName}
DisableProgramGroupPage=yes
PrivilegesRequired=admin
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
OutputDir={#ProjectRoot}\dist
OutputBaseFilename=CQUPT-CPP-Question-Bank-Setup-v{#AppVersion}{#BuildSuffix}
SetupIconFile=assets\cpp.ico
UninstallDisplayIcon={app}\{#AppExeName}
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
ShowLanguageDialog=auto
MinVersion=10.0.17763

[Languages]
Name: "chinesesimplified"; MessagesFile: "languages\ChineseSimplified.isl"
Name: "english"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"; Flags: unchecked

[Files]
Source: "{#ProjectRoot}\bin\{#AppExeName}"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#ProjectRoot}\bin\onnxruntime.dll"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#ProjectRoot}\bin\models\*"; DestDir: "{app}\models"; Flags: ignoreversion recursesubdirs createallsubdirs
Source: "{#ProjectRoot}\LICENSE"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#ProjectRoot}\NOTICE"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#ProjectRoot}\README.md"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{group}\{#AppName}"; Filename: "{app}\{#AppExeName}"
Name: "{autodesktop}\{#AppName}"; Filename: "{app}\{#AppExeName}"; Tasks: desktopicon

[Run]
Filename: "{app}\{#AppExeName}"; Description: "{cm:LaunchProgram,{#StringChange(AppName, '&', '&&')}}"; Flags: nowait postinstall skipifsilent

[Code]
function VCRuntimeInstalled(): Boolean;
begin
  Result := FileExists(ExpandConstant('{sys}\MSVCP140.dll')) and
            FileExists(ExpandConstant('{sys}\VCRUNTIME140.dll'));
end;

function InitializeSetup(): Boolean;
begin
  Result := True;
  if not VCRuntimeInstalled() then
  begin
    if MsgBox('未检测到 Microsoft Visual C++ 2015-2022 Redistributable (x64)。' + #13#10 +
      '应用依赖该运行库，建议先安装后继续。是否仍继续安装？' + #13#10#13#10 +
      '下载地址：https://aka.ms/vs/17/release/vc_redist.x64.exe',
      mbConfirmation, MB_YESNO) = IDNO then
    begin
      Result := False;
    end;
  end;
end;
