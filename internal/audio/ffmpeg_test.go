package audio

import (
	"slices"
	"testing"
)

func TestFFmpegArgs(t *testing.T) {
	got := ffmpegArgs("a b.m4a", 1500, 0)
	if !slices.Contains(got, "1.500") || slices.Contains(got, "-ar") || got[len(got)-1] != "pipe:1" {
		t.Fatal(got)
	}
	if !slices.Contains(ffmpegArgs("x", 0, 48000), "48000") {
		t.Fatal("rate dropped")
	}
}
