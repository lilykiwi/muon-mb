# makes an installer for testers in dist\. run .\build.ps1 first (it makes phazor.dll)
# needs inno setup 6: winget install JRSoftware.InnoSetup
# never deletes or overwrites: every run gets its own timestamped folder
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
if (-not (Test-Path build\phazor.dll)) { throw 'no build\phazor.dll, run .\build.ps1 first' }

# inno setup's compiler. checked first so a missing one fails before the slow build
$iscc = "${env:ProgramFiles(x86)}\Inno Setup 6\ISCC.exe", "$env:LOCALAPPDATA\Programs\Inno Setup 6\ISCC.exe" |
    Where-Object { Test-Path $_ } | Select-Object -First 1
if (-not $iscc) { throw 'no inno setup: winget install JRSoftware.InnoSetup' }

$env:Path = "$PSScriptRoot\build;C:\msys64\ucrt64\bin;$env:Path"
$env:CGO_ENABLED = '1'
$stamp = Get-Date -Format 'yyyy-MM-dd-HHmm'
$name = "muon-windows-$stamp"
# a release build takes its version from the tag (v0.2.0 -> 0.2.0)
$version = if ($env:GITHUB_REF_TYPE -eq 'tag') { $env:GITHUB_REF_NAME -replace '^v' } else { "0.0.0-$stamp" }
$out = "dist\$name\muon"
if (Test-Path "dist\$name") { throw "dist\$name already exists, wait a minute and retry" }
New-Item -ItemType Directory -Force "$out\licenses" | Out-Null

Push-Location src   # the go code lives here
# -trimpath keeps your C:\Users\... folder names out of the exe
# release builds get their version baked in, so they can tell you about newer ones
$stampVersion = if ($env:GITHUB_REF_TYPE -eq 'tag') { '-ldflags', "-X main.version=$version" }
& "$(go env GOPATH)\bin\wails.exe" build -trimpath -o muon-release.exe @stampVersion
if ($LASTEXITCODE) { throw 'wails build failed' }
Pop-Location
Copy-Item build\bin\muon-release.exe "$out\muon.exe"
Copy-Item build\phazor.dll $out

# the msys2 audio dlls phazor needs
$dlls = & C:\msys64\usr\bin\ldd.exe "$out\phazor.dll" |
    ForEach-Object { if ($_ -match '=> (?:/c/msys64)?/ucrt64/bin/(\S+)') { $Matches[1] } } | Sort-Object -Unique
if (-not $dlls) { throw 'found no audio dlls to copy' }

# copy each dll, and remember which msys2 package it came from
$packages = @{}
foreach ($d in $dlls) {
    Copy-Item "C:\msys64\ucrt64\bin\$d" $out
    $owner = & C:\msys64\usr\bin\pacman.exe -Qo "/ucrt64/bin/$d"
    if ($owner -notmatch 'owned by mingw-w64-ucrt-x86_64-(\S+) (\S+)') { throw "don't know which package $d is from" }
    $packages[$Matches[1]] = $Matches[2]
}

# licenses: muon itself is GPL-3.0 because phazor is
Copy-Item LICENSE $out
$lic = 'C:\msys64\ucrt64\share\licenses'
foreach ($p in $packages.Keys) {
    if (Test-Path "$lic\$p") {
        Copy-Item "$lic\$p" "$out\licenses\$p" -Recurse
    } elseif ($p -eq 'libvorbis') {
        # msys2 ships no file for it. same BSD text as libogg, different years
        New-Item -ItemType Directory "$out\licenses\$p" | Out-Null
        (Get-Content "$lic\libogg\COPYING") -replace '^Copyright \(c\).*Xiph.*', 'Copyright (c) 2002-2020 Xiph.org Foundation' |
            Set-Content "$out\licenses\$p\COPYING"
    } else { throw "no license file found for $p" }
}

# the go libraries inside the exe, go itself, and the fonts
Push-Location src
$modules = go list -deps -f '{{with .Module}}{{.Path}}|{{.Dir}}{{end}}' . | Sort-Object -Unique
Pop-Location
foreach ($m in $modules) {
    $path, $dir = $m -split '\|'
    if (-not $path -or $path -eq 'muon') { continue }
    $file = Get-ChildItem $dir -File | Where-Object Name -match '^(LICENSE|LICENCE|COPYING)' | Select-Object -First 1
    if (-not $file) { throw "no license file found for $path" }
    Copy-Item $file.FullName "$out\licenses\go-$($path -replace '[\\/]', '_').txt"
}
Copy-Item "$(go env GOROOT)\LICENSE" "$out\licenses\go.txt"
Copy-Item src\frontend\fonts\*OFL.txt "$out\licenses"
Copy-Item third_party\miniaudio\LICENSE "$out\licenses\miniaudio.txt"
Copy-Item third_party\kissfft\COPYING "$out\licenses\kissfft.txt"

$list = ($packages.Keys | Sort-Object | ForEach-Object { "  $_ $($packages[$_])" }) -join "`r`n"
@"
The dlls in this folder, other than phazor.dll, are unmodified MSYS2 (ucrt64) builds:

$list

Their source is at https://repo.msys2.org/mingw/sources/
Their licenses are in the licenses folder.
"@ | Set-Content "$out\THIRD-PARTY.txt"

# github has the source, so the readme links to the commit this was built from (gpl needs that)
$commit = git rev-parse HEAD
if (git status --porcelain) { Write-Warning 'uncommitted changes: the source link will not match this build' }
if (-not (git branch -r --contains $commit)) { Write-Warning 'this commit is not pushed: the source link will not work yet' }

@"
muon (test build $stamp)

1. run muon from the start menu. to remove it: Settings, Apps, muon
2. for downloads, m4a and waveforms, run this once in PowerShell, then restart muon:
     winget install yt-dlp.yt-dlp

what it touches:
- reads your Music folder, and Tauon's play stats if you have Tauon
- writes Music\.muon, and its settings in %APPDATA%\muon
- the tagging tools can change your music files, so keep a backup

muon is GPL-3.0 (see LICENSE). the source for this build:
https://github.com/lilykiwi/muon-mb/tree/$commit
(miniaudio and kissfft are linked from there, in third_party)
"@ | Set-Content "$out\README.txt"

& $iscc /Qp "/DVersion=$version" "/DSource=$PSScriptRoot\$out" "/O$PSScriptRoot\dist\$name" installer\muon.iss
if ($LASTEXITCODE) { throw 'inno setup failed' }
"ok: dist\$name\muon-setup-$version.exe ($($dlls.Count) audio dlls)"
