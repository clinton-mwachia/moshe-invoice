[Setup]
AppName=Moshe Invoice
AppVersion=1.0.3
DefaultDirName={pf}\Moshe Invoice
DefaultGroupName=moshe-invoice
OutputDir=output
OutputBaseFilename=moshe-invoice
Compression=lzma
SolidCompression=yes
DisableDirPage=no
LicenseFile="LICENSE.txt"

[Files]
Source: "moshe-invoice.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "assets\*"; DestDir: "{app}\assets"; Flags: ignoreversion recursesubdirs createallsubdirs
Source: "README.txt"; DestDir: "{app}"; Flags: isreadme

[Icons]
Name: "{group}\Moshe Invoice"; Filename: "{app}\moshe-invoice.exe"
Name: "{group}\Uninstall Moshe Invoice"; Filename: "{uninstallexe}"
Name: "{commondesktop}\Moshe Invoice"; Filename: "{app}\moshe-invoice.exe"



