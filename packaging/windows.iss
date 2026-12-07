#ifndef AppVersion
  #define AppVersion "0.3.2"
#endif

[Setup]
AppId=FlowPort.Desktop
AppName=FlowPort
AppVersion={#AppVersion}
DefaultDirName={autopf}\FlowPort
DefaultGroupName=FlowPort
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
PrivilegesRequired=admin
WizardStyle=modern
DisableProgramGroupPage=yes
UninstallDisplayIcon={app}\FlowPort.exe
SetupIconFile=..\assets\flowport.ico
OutputDir=..\build\installers
OutputBaseFilename=FlowPort-{#AppVersion}-Windows-x64-Setup
Compression=lzma2
SolidCompression=yes
CloseApplications=yes

[Files]
Source: "..\build\FlowPort-Windows-x64\*"; DestDir: "{app}"; Flags: ignoreversion recursesubdirs createallsubdirs

[Icons]
Name: "{group}\FlowPort"; Filename: "{app}\FlowPort.exe"
