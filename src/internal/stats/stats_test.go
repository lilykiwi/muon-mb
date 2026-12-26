package stats

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// python: pickle.dumps({("a","t","f.mp3"): StarRecord(12.5, 0, True, 100)}, protocol=5)
// written by hand so the test doesn't need python
func starPickle() []byte {
	s := func(v string) string { return "\x8c" + string(rune(len(v))) + v }
	return []byte("\x80\x05}" + s("a") + s("t") + s("f.mp3") + "\x87" +
		s("tauon.t_modules.t_extra") + s("StarRecord") + "\x93)\x81}(" +
		s("playtime") + "G\x40\x29\x00\x00\x00\x00\x00\x00" +
		s("loved") + "\x88" + s("loved_timestamp") + "K\x64" + "ubs.")
}

func track(playtime float64, rating int, loved bool, at float64) Track {
	return Track{Artist: "a", Title: "t", Filename: "f.mp3", TauonPlaytime: playtime, Rating: rating, Loved: loved, LovedAt: at}
}

func TestMerge(t *testing.T) {
	d := newData()
	d.add(track(100, 8, true, 50))
	d.add(track(10, 0, false, 0)) // older, lower, unrated
	if got := d.Tracks[key{"a", "t", "f.mp3"}]; got != track(100, 8, true, 50) {
		t.Fatalf("lost data: %+v", got)
	}
	d.add(track(200, 6, false, 60)) // newer un-love
	if got := d.Tracks[key{"a", "t", "f.mp3"}]; got != track(200, 6, false, 60) {
		t.Fatalf("newer change ignored: %+v", got)
	}
	d.Merge(newData()) // tauon forgot the song
	if len(d.Tracks) != 1 {
		t.Fatal("a record was deleted")
	}
}

func TestImport(t *testing.T) {
	tauon, base := t.TempDir(), filepath.Join(t.TempDir(), ".muon")
	star := filepath.Join(tauon, "star.p")
	os.WriteFile(star, starPickle(), 0o644)

	res, err := Import(tauon, base)
	if err != nil || !res.Wrote || res.Tracks != 1 || res.Loved != 1 {
		t.Fatalf("first import: %+v %v", res, err)
	}
	if res, err = Import(tauon, base); err != nil || res.Wrote {
		t.Fatalf("unchanged data was written again: %+v %v", res, err)
	}

	// a broken, empty or missing tauon file changes nothing
	for _, bad := range [][]byte{starPickle()[:40], {}, nil} {
		if bad == nil {
			os.Remove(star)
		} else {
			os.WriteFile(star, bad, 0o644)
		}
		if res, err := Import(tauon, base); err == nil || res.Wrote {
			t.Fatalf("bad source accepted: %+v", res)
		}
	}
	names, _ := snapshots(res.Folder)
	if len(names) != 1 {
		t.Fatalf("want 1 snapshot, got %v", names)
	}

	// an empty but valid tauon database keeps what we had
	os.WriteFile(star, []byte("\x80\x05}."), 0o644)
	if res, err = Import(tauon, base); err != nil || res.Wrote || res.Tracks != 1 {
		t.Fatalf("empty source: %+v %v", res, err)
	}
}

func TestSnapshots(t *testing.T) {
	dir := t.TempDir()
	d := newData()
	d.add(track(1, 0, false, 0))
	raw, _ := encode(d)
	now := time.Date(2026, 12, 23, 20, 0, 0, 0, time.UTC)
	for range 2 { // same instant twice must not overwrite
		if err := save(dir, raw, now); err != nil {
			t.Fatal(err)
		}
	}
	names, _ := snapshots(dir)
	if len(names) != 2 {
		t.Fatalf("want 2, got %v", names)
	}

	// a broken newest file falls back to the one before
	os.WriteFile(filepath.Join(dir, "stats-20270101T000000.000000000Z.json"), []byte("{oops"), 0o644)
	got, _, err := Load(dir)
	if err != nil || len(got.Tracks) != 1 {
		t.Fatalf("no fallback: %v %v", got, err)
	}

	// only broken files is an error, not "empty"
	broken := t.TempDir()
	os.WriteFile(filepath.Join(broken, names[0]), []byte("{oops"), 0o644)
	if _, _, err := Load(broken); err == nil {
		t.Fatal("broken folder looked empty")
	}
}

func TestPrune(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	write := func(at time.Time) {
		if err := save(dir, []byte("{}"), at); err != nil {
			t.Fatal(err)
		}
	}
	write(now.AddDate(0, -6, 0)) // old month, must survive
	for day := 10; day > 0; day-- {
		write(now.AddDate(0, 0, -day))
	}
	for i := range 40 {
		write(now.Add(time.Duration(i) * time.Second))
	}
	if err := prune(dir, now); err != nil {
		t.Fatal(err)
	}
	// 20 newest + 10 days + 1 old month
	if names, _ := snapshots(dir); len(names) != 31 {
		t.Fatalf("want 31, got %d", len(names))
	}
}
