package plays

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTenthsAsYouListen(t *testing.T) {
	m, now, total := Meter{Length: 100}, time.Unix(0, 0), 0
	play := func(from, to float64) {
		for p := from; p <= to; p += 0.5 {
			now = now.Add(500 * time.Millisecond)
			total += m.Sample(p, true, now)
		}
	}
	play(0, 24) // skipped off early
	if total != 2 {
		t.Fatal("after 24s", total)
	}
	m.Jumped()
	play(90, 100) // the jump itself isn't listening
	if total != 3 {
		t.Fatal("after a seek", total)
	}
	now = now.Add(time.Minute)
	if total += m.Sample(100, false, now); total != 3 {
		t.Fatal("paused", total)
	}
}

func TestBookKeepsDecimals(t *testing.T) {
	b := &Book{Path: filepath.Join(t.TempDir(), "plays.json")}
	b.Add("a", "t", "f", 11)
	got, err := b.Add("a", "t", "f", 1)
	all, _ := b.All()
	if err != nil || got != 1.2 || all[[3]string{"a", "t", "f"}] != 1.2 {
		t.Fatal(got, all, err)
	}
	os.WriteFile(b.Path, []byte("broken"), 0o644)
	if _, err := b.Add("a", "t", "f", 1); err == nil {
		t.Fatal("wrote over a file it couldn't read")
	}
}
