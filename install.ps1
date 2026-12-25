# installs muon for you and adds it to the start menu. build first: .\build.ps1
# close muon before running this, windows can't replace a running exe
$ErrorActionPreference = 'Stop'
$dest = "$env:LOCALAPPDATA\Programs\muon"
New-Item -ItemType Directory -Force $dest | Out-Null
Copy-Item "$PSScriptRoot\build\bin\muon.exe", "$PSScriptRoot\build\bin\phazor.dll" $dest -Force

# copy the msys2 audio dlls next to muon, so an msys2 update can't break it
$env:Path = "C:\msys64\ucrt64\bin;$env:Path"
$dlls = & C:\msys64\usr\bin\ldd.exe "$dest\phazor.dll" |
    ForEach-Object { if ($_ -match '=> (?:/c/msys64)?/ucrt64/bin/(\S+)') { $Matches[1] } } | Sort-Object -Unique
if (-not $dlls) { throw 'found no audio dlls to copy' }
foreach ($d in $dlls) { Copy-Item "C:\msys64\ucrt64\bin\$d" $dest -Force }

$link = (New-Object -ComObject WScript.Shell).CreateShortcut("$env:APPDATA\Microsoft\Windows\Start Menu\Programs\muon.lnk")
$link.TargetPath = "$dest\muon.exe"
$link.WorkingDirectory = $dest
$link.Description = 'muon music player'
$link.Save()
"ok: muon installed to $dest with $($dlls.Count) audio dlls"
