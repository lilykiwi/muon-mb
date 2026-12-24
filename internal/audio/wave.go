package audio

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os/exec"
)

// Peaks reads a file through ffmpeg and gives its loudness in n steps, 0 to 100.
func Peaks(path string, n int) ([]int, error) {
	// mono and a low rate is plenty for a picture
	cmd := exec.Command("ffmpeg", "-nostdin", "-v", "error", "-i", path, "-vn", "-ac", "1", "-ar", "4000", "-f", "s16le", "pipe:1")
	hideWindow(cmd)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	var squares []float64 // one per 50ms
	in, chunk := bufio.NewReader(out), make([]byte, 400)
	for {
		got, err := io.ReadFull(in, chunk)
		sum := 0.0
		for i := 0; i+1 < got; i += 2 {
			v := float64(int16(binary.LittleEndian.Uint16(chunk[i:])))
			sum += v * v
		}
		if got > 1 {
			squares = append(squares, sum/float64(got/2))
		}
		if err != nil {
			break
		}
	}
	if err := cmd.Wait(); err != nil {
		return nil, err
	}
	if len(squares) == 0 {
		return nil, errors.New("there's no sound in that file")
	}
	return bars(squares, n), nil
}

// bars averages the chunks into n steps, the loudest one being 100.
func bars(squares []float64, n int) []int {
	levels, loudest := make([]float64, n), 0.0
	for i := range levels {
		from := i * len(squares) / n
		to := max(from+1, (i+1)*len(squares)/n)
		for _, s := range squares[from:to] {
			levels[i] += s
		}
		levels[i] = math.Sqrt(levels[i] / float64(to-from))
		loudest = max(loudest, levels[i])
	}
	out := make([]int, n)
	for i, l := range levels {
		if loudest > 0 {
			out[i] = int(math.Round(l / loudest * 100))
		}
	}
	return out
}
