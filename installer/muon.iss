; muon's windows installer (inno setup). package.ps1 runs this and passes:
;   Version = shown in "installed apps", Source = the folder of files to install
; no LicenseFile on purpose: gpl doesn't need anyone to click agree

[Setup]
; never change AppId, it's how an update finds the old install
AppId={{8F3A6C2E-5B1D-4E7A-9C40-2D7E1A9B4C63}
AppName=muon
AppVersion={#Version}
AppPublisher=lilykiwi
AppPublisherURL=https://github.com/lilykiwi/muon-mb
; just for you, no admin: %LOCALAPPDATA%\Programs\muon
PrivilegesRequired=lowest
; inno's guard would be handed on to the muon that "start muon" opens, which then can't
; follow winget's shortcut to yt-dlp. it only protects admin installs, and this isn't one
RedirectionGuard=no
DefaultDirName={autopf}\muon
DisableProgramGroupPage=yes
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
SetupIconFile=..\build\windows\icon.ico
UninstallDisplayIcon={app}\muon.exe
OutputBaseFilename=muon-setup-{#Version}
Compression=lzma2
SolidCompression=yes
WizardStyle=modern dark

[Files]
Source: "{#Source}\*"; DestDir: "{app}"; Flags: ignoreversion recursesubdirs createallsubdirs

[Icons]
Name: "{autoprograms}\muon"; Filename: "{app}\muon.exe"

[Run]
Filename: "{app}\muon.exe"; Description: "start muon"; Flags: nowait postinstall skipifsilent
