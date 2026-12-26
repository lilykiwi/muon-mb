// Package audio is muon's only door into phazor, so the C glue lives here.
package audio

/*
#cgo LDFLAGS: -L${SRCDIR}/../../../build -lphazor
#include <stdlib.h>
int init(void);
void config_set_dev_name(char *device);
void config_set_fade_duration(int ms);
int start(char *filename, int start_ms, int fade, float rg);
int pause(void);
int resume(void);
int seek(int ms_absolute, int flag);
int set_volume(int percent);
int get_status(void);
int get_position_ms(void);
int get_length_ms(void);
int phazor_shutdown(void);
void set_callbacks(void *start, void *read, void *close, void *device_unavailable);
// written in go, see ffmpeg.go
extern int muonFFStart(char *uri, int startMs, int rate);
extern int muonFFRead(char *buf, int n);
extern void muonFFClose(void);
*/
import "C"

import (
	"sync"
	"unsafe"
)

// these match "enum status" in phazor.c
const (
	playing = 0
	paused  = 1
	stopped = 2
	ending  = 4 // playing out the last of the buffer
)

// the window can call us from several goroutines, phazor wants one at a time
var mu sync.Mutex

// State is what the window needs to draw itself.
type State struct {
	Playing  bool `json:"playing"`
	Stopped  bool `json:"stopped"`
	Position int  `json:"position"` // milliseconds
	Length   int  `json:"length"`
}

// Init starts the engine on the windows default output.
func Init() {
	name := C.CString("Default")
	defer C.free(unsafe.Pointer(name))
	C.config_set_dev_name(name)
	C.set_callbacks(C.muonFFStart, C.muonFFRead, C.muonFFClose, nil)
	C.init()
	C.config_set_fade_duration(3000)
}

// Play starts a file. fade crossfades from whatever is already playing.
func Play(path string, crossfade bool) {
	mu.Lock()
	defer mu.Unlock()

	name := C.CString(path)
	defer C.free(unsafe.Pointer(name))

	fade := C.int(0)
	if s := C.get_status(); crossfade && (s == playing || s == ending) {
		fade = 1
	}
	C.start(name, 0, fade, 1) // last number: loudness, 1 = unchanged
}

// Toggle switches between pause and resume.
func Toggle() {
	mu.Lock()
	defer mu.Unlock()

	switch C.get_status() {
	case playing:
		C.pause()
	case paused:
		C.resume()
	}
}

// Seek jumps to a position in milliseconds.
func Seek(ms int) {
	mu.Lock()
	defer mu.Unlock()
	C.seek(C.int(ms), 0)
}

// SetVolume takes 0 to 100.
func SetVolume(percent int) {
	mu.Lock()
	defer mu.Unlock()
	C.set_volume(C.int(percent))
}

// Status reads where playback is right now.
func Status() State {
	mu.Lock()
	defer mu.Unlock()
	return State{
		Playing:  C.get_status() == playing || C.get_status() == ending,
		Stopped:  C.get_status() == stopped,
		Position: int(C.get_position_ms()),
		Length:   int(C.get_length_ms()),
	}
}

// Close shuts the engine down.
func Close() {
	mu.Lock()
	defer mu.Unlock()
	C.phazor_shutdown()
	muonFFClose()
}
