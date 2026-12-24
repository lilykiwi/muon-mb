package audio

import (
	"os/exec"
	"path/filepath"
	"testing"
)

func TestPeaksFollowTheLoudness(t *testing.T) {
	path := filepath.Join(t.TempDir(), "quiet then loud.wav")
	if err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "sine=duration=2", "-af", "volume=enable='lt(t,1)':volume=0.1", path).Run(); err != nil {
		t.Skip("no ffmpeg: ", err)
	}
	got, err := Peaks(path, 10)
	if err != nil || len(got) != 10 || got[1] > 20 || got[8] < 90 {
		t.Fatal(got, err)
	}
	if got := bars([]float64{4}, 3); got[0] != 100 || got[2] != 100 {
		t.Fatal("short files", got)
	}
}
