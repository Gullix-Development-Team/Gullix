#ifndef AppVersion
  #define AppVersion "0.7.5"
#endif
#ifndef AppArchitecture
  #define AppArchitecture "amd64"
#endif
#ifndef ReleaseRoot
  #define ReleaseRoot "..\..\dist\node\Gullix-TUI-" + AppVersion + "-windows-" + AppArchitecture
#endif
#ifndef OutputRoot
  #define OutputRoot "..\..\dist\node"
#endif

[Setup]
AppId={{89C70CD6-A52A-410D-B9A7-993A4874CD12}
AppName=Gullix TUI
AppVersion={#AppVersion}
AppPublisher=Gullix
DefaultDirName={localappdata}\Programs\Gullix TUI
DefaultGroupName=Gullix TUI
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
MinVersion=10.0
#if AppArchitecture == "arm64"
ArchitecturesAllowed=arm64
ArchitecturesInstallIn64BitMode=arm64
#elif AppArchitecture == "x86"
ArchitecturesAllowed=x86compatible
#else
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
#endif
OutputDir={#OutputRoot}
OutputBaseFilename=Gullix-TUI-{#AppVersion}-windows-{#AppArchitecture}-Setup
LicenseFile={#ReleaseRoot}\LICENSE
UninstallDisplayIcon={app}\gullix-tui.exe
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
ShowLanguageDialog=yes
CloseApplications=yes
RestartApplications=no

[Languages]
Name: "zh_CN"; MessagesFile: "languages\ChineseSimplified.isl"
Name: "en"; MessagesFile: "compiler:Default.isl"

[CustomMessages]
zh_CN.TuiLanguage=zh-CN
en.TuiLanguage=en
zh_CN.TuiLaunch=启动 Gullix TUI
en.TuiLaunch=Launch Gullix TUI
zh_CN.TuiUninstall=卸载 Gullix TUI
en.TuiUninstall=Uninstall Gullix TUI

[Files]
Source: "languages\Inno-Setup-LICENSE.txt"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#ReleaseRoot}\*"; DestDir: "{app}"; Flags: ignoreversion

[INI]
Filename: "{app}\gullix-tui.ini"; Section: "Terminal"; Key: "Language"; String: "{cm:TuiLanguage}"

[UninstallDelete]
Type: files; Name: "{app}\gullix-tui.ini"

[InstallDelete]
Type: files; Name: "{group}\Uninstall Gullix TUI.lnk"; Languages: zh_CN
Type: files; Name: "{group}\卸载 Gullix TUI.lnk"; Languages: en

[Icons]
Name: "{group}\Gullix TUI"; Filename: "{app}\gullix-tui.exe"; WorkingDir: "{app}"
Name: "{group}\{cm:TuiUninstall}"; Filename: "{uninstallexe}"

[Run]
Filename: "{app}\gullix-tui.exe"; WorkingDir: "{app}"; Description: "{cm:TuiLaunch}"; Flags: nowait postinstall skipifsilent
