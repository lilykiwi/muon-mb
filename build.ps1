# builds phazor.dll and the go test player. run from anywhere: .\build.ps1
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
$env:Path = "C:\msys64\ucrt64\bin;$env:Path"   # gcc, pkgconf and the audio dlls
New-Item -ItemType Directory -Force build | Out-Null

$kiss = 'third_party'                         # kissfft and miniaudio submodules
$libs = (pkgconf --cflags --libs samplerate wavpack opusfile vorbisfile libmpg123 flac libopenmpt libgme) -split '\s+' | Where-Object { $_ }

# -DMINI = use miniaudio for sound output
# -DWIN64 = windows file handling, needed for non-english file names
gcc -shared -std=c17 -O2 -DMINI -DWIN64 -Ithird_party/phazor "-I$kiss" third_party/phazor/phazor.c "$kiss/kissfft/kiss_fft.c" "$kiss/kissfft/kiss_fftr.c" -o build/phazor.dll @libs -lpthread
if ($LASTEXITCODE) { throw 'phazor build failed' }

$env:CGO_ENABLED = '1'   # lets go call C
Push-Location src   # the go code lives here
go build -o ../build/playtest.exe ./cmd/playtest
if ($LASTEXITCODE) { throw 'go build failed' }
"ok: build\playtest.exe"

# the window itself
# wails runs a temp copy of muon while building, so it has to find phazor.dll
$env:Path = "$PSScriptRoot\build;$env:Path"
& "$(go env GOPATH)\bin\wails.exe" build   # output goes to ..\build (see wails.json)
if ($LASTEXITCODE) { throw 'wails build failed' }
Pop-Location
Copy-Item build/phazor.dll build/bin/   # muon.exe needs it next to it
"ok: build\bin\muon.exe (start it with .\run.ps1)"
