# muon 🍓

a small local music player for Windows. it plays what's in your Music folder, crossfades, looks albums up on MusicBrainz and downloads missing songs with yt-dlp.

it's early: expect rough edges.

## build it

you need [Go](https://go.dev/dl/) 1.27, [MSYS2](https://www.msys2.org/) in `C:\msys64`, and Wails.

get the code, with its two libraries:

```powershell
git clone --recurse-submodules https://github.com/lilykiwi/muon-mb.git muon
```

install the compiler and audio libraries (run this in the "MSYS2 UCRT64" terminal):

```bash
pacman -S mingw-w64-ucrt-x86_64-{gcc,pkgconf,libsamplerate,wavpack,opusfile,libvorbis,mpg123,flac,libopenmpt,libgme}
```

install Wails:

```powershell
go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.4
```

then, in the muon folder:

```powershell
.\build.ps1
```

```powershell
.\run.ps1
```

for downloads, m4a and waveforms you also need yt-dlp (it brings ffmpeg):

```powershell
winget install yt-dlp.yt-dlp
```

the strawberry icon is not in git. to draw it (needs Python with Pillow), run this before building:

```powershell
python tools\icon.py
```

## other scripts

| script | what it does |
| --- | --- |
| `.\install.ps1` | installs muon and adds it to the start menu |
| `.\package.ps1` | makes the installer in `dist\` (needs [Inno Setup](https://jrsoftware.org/isinfo.php): `winget install JRSoftware.InnoSetup`) |

tests (after a build):

```powershell
$env:Path = "$PWD\build;C:\msys64\ucrt64\bin;$env:Path"; cd src; go test ./...; cd ..
```

## folders

| folder | what's in it |
| --- | --- |
| `src\` | the app: Go code and `frontend\` (the window) |
| `third_party\` | `phazor\` (the audio engine, from Tauon), miniaudio and kissfft |
| `tools\` | draws the icon |
| `build\`, `dist\` | made by the scripts, not in git |

## license

GPL-3.0, see [LICENSE](LICENSE). the audio engine, phazor, comes from [Tauon](https://github.com/Taiko2k/Tauon) by Taiko2k.
