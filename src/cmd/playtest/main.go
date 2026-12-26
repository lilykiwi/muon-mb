// playtest: the smallest possible muon. plays a song, seeks, then crossfades.
// usage: playtest <song1> [song2]
//        playtest devices   (lists sound outputs)
package main

/*
// this comment block is real C code. "cgo" lets go call it.
#cgo LDFLAGS: -L${SRCDIR}/../../../build -lphazor
#include <stdlib.h>
int init(void);
int start(char *filename, int start_ms, int fade, float rg);
void wait_for_command(void);
int get_result(void);
int seek(int ms_absolute, int flag);
int get_position_ms(void);
int get_length_ms(void);
int set_volume(int percent);
void config_set_fade_duration(int ms);
int phazor_shutdown(void);
float get_level_peak_l(void);
int scan_devices(void);
char *get_device(int n);
void config_set_dev_name(char *device);
*/
import "C"

import (
	"fmt"
	"os"
	"strconv"
	"time"
	"unsafe"
)

// play starts a file. fade=true crossfades from whatever is already playing.
func play(path string, fade bool) {
	name := C.CString(path)             // go string -> C string
	defer C.free(unsafe.Pointer(name)) // "defer" runs when the function ends

	f := 0
	if fade {
		f = 1
	}
	// the last number is a loudness multiplier (replaygain): 1 = unchanged, 0 = silence!
	C.start(name, 0, C.int(f), 1)
}

// watch prints the position once a second.
func watch(seconds int) {
	for i := 0; i < seconds; i++ {
		time.Sleep(time.Second)
		// peak = how loud the loudest recent sample was. 0 means real silence
		fmt.Printf("  %d / %d ms (peak %.3f)\n", C.get_position_ms(), C.get_length_ms(), C.get_level_peak_l())
	}
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("usage: playtest <song1> [song2]")
		os.Exit(1)
	}

	if os.Args[1] == "devices" {
		// "for i := range n" counts from 0 to n-1
		for i := range int(C.scan_devices()) {
			fmt.Println(C.GoString(C.get_device(C.int(i))))
		}
		return
	}

	// MUON_DEVICE picks an output by name, otherwise use the windows default
	device := os.Getenv("MUON_DEVICE")
	if device == "" {
		device = "Default"
	}
	cDevice := C.CString(device)
	defer C.free(unsafe.Pointer(cDevice))
	C.config_set_dev_name(cDevice)

	C.init()
	C.config_set_fade_duration(3000)
	volume := 20 // quiet, to be kind to ears
	if v, err := strconv.Atoi(os.Getenv("MUON_VOLUME")); err == nil {
		volume = v // MUON_VOLUME overrides it (0 = silent)
	}
	C.set_volume(C.int(volume))

	fmt.Println("playing", os.Args[1])
	play(os.Args[1], false)
	watch(3)

	fmt.Println("seeking to 30s")
	C.seek(30000, 0)
	watch(3)

	if len(os.Args) > 2 {
		fmt.Println("crossfading into", os.Args[2])
		play(os.Args[2], true)
		watch(5)
	}

	C.phazor_shutdown()
}
