#!/bin/sh
# linux version of build.ps1: builds libphazor.so, then the window
set -eu
cd "$(dirname "$0")"
root=$PWD
mkdir -p build/bin

libs=$(pkg-config --cflags --libs samplerate wavpack opusfile vorbisfile libmpg123 flac libopenmpt libgme)

# -DMINI = use miniaudio for sound output
# $libs is unquoted on purpose so it splits into separate flags
gcc -shared -fPIC -std=gnu17 -O2 -DMINI -Ithird_party/phazor -Ithird_party \
    third_party/phazor/phazor.c third_party/kissfft/kiss_fft.c third_party/kissfft/kiss_fftr.c \
    -o build/libphazor.so $libs -lpthread -lm
cp build/libphazor.so build/bin/

export CGO_ENABLED=1
export CGO_LDFLAGS='-Wl,-rpath,$ORIGIN'          # muon finds the library next to itself
export LD_LIBRARY_PATH="$root/build"             # wails runs a temp copy while building
cd src
"$(go env GOPATH)/bin/wails" build -tags webkit2_41
echo "ok: build/bin/muon"
