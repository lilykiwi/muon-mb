package audio

// phazor can't decode m4a itself. it asks its host to run ffmpeg and hand the
// sound back as a 32 bit float wav, through the three functions below.

// (files with //export can't define C code, so the declarations live in audio.go)

import "C"

import (
	"io"
	"log"
	"os/exec"
	"strconv"
	"sync"
	"unsafe"
)

var ffmpeg struct {
	sync.Mutex
	cmd *exec.Cmd
	out io.ReadCloser
}

// HasFFmpeg says whether ffmpeg can be found, m4a needs it.
func HasFFmpeg() bool {
	_, err := exec.LookPath("ffmpeg")
	return err == nil
}

// ffmpegArgs decodes a file from startMs. rate 0 keeps the file's own.
func ffmpegArgs(path string, startMs, rate int) []string {
	args := []string{"-nostdin", "-v", "error", "-ss", strconv.FormatFloat(float64(startMs)/1000, 'f', 3, 64), "-i", path, "-vn"}
	if rate > 0 {
		args = append(args, "-ar", strconv.Itoa(rate))
	}
	return append(args, "-c:a", "pcm_f32le", "-f", "wav", "pipe:1")
}

//export muonFFStart
func muonFFStart(uri *C.char, startMs, rate C.int) C.int {
	muonFFClose()
	cmd := exec.Command("ffmpeg", ffmpegArgs(C.GoString(uri), int(startMs), int(rate))...)
	hideWindow(cmd)
	out, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		log.Print("ffmpeg: ", err)
		return 1
	}
	ffmpeg.Lock()
	defer ffmpeg.Unlock()
	ffmpeg.cmd, ffmpeg.out = cmd, out
	return 0
}

// muonFFRead fills buf, only coming up short at the end of the file.
//
//export muonFFRead
func muonFFRead(buf *C.char, n C.int) C.int {
	ffmpeg.Lock()
	out := ffmpeg.out
	ffmpeg.Unlock()
	if out == nil || n <= 0 {
		return 0
	}
	got, _ := io.ReadFull(out, unsafe.Slice((*byte)(unsafe.Pointer(buf)), int(n)))
	return C.int(got)
}

//export muonFFClose
func muonFFClose() {
	ffmpeg.Lock()
	defer ffmpeg.Unlock()
	if ffmpeg.cmd != nil {
		ffmpeg.cmd.Process.Kill() // usually mid-song, so don't wait for it to finish
		ffmpeg.cmd.Wait()
		ffmpeg.cmd, ffmpeg.out = nil, nil
	}
}
