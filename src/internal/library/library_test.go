package library

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

// flacWith builds the smallest flac that has a length and some tags.
func flacWith(comments ...string) []byte {
	info := make([]byte, 34)
	binary.BigEndian.PutUint64(info[10:], 44100<<44|441000) // 10 seconds
	text := binary.LittleEndian.AppendUint32(nil, 0)        // no encoder name
	text = binary.LittleEndian.AppendUint32(text, uint32(len(comments)))
	for _, c := range comments {
		text = append(binary.LittleEndian.AppendUint32(text, uint32(len(c))), c...)
	}
	out := append([]byte("fLaC\x00\x00\x00\x22"), info...)
	out = append(out, 0x84, 0, byte(len(text)>>8), byte(len(text)))
	return append(out, text...)
}

func TestScanGroupsAndCaches(t *testing.T) {
	root := t.TempDir()
	write := func(name string, data []byte) {
		path := filepath.Join(root, name)
		os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("A/2.flac", flacWith("TITLE=Two", "ALBUM=Nights", "ARTIST=Moth", "TRACKNUMBER=2"))
	write("A/1.flac", flacWith("TITLE=One", "ALBUM=Nights", "ARTIST=Moth", "TRACKNUMBER=1/2", "GENRE=Game Soundtrack"))
	write("A/cover.jpg", []byte("x"))
	write(".muon/hidden.flac", flacWith())
	write("broken.flac", []byte("nope"))

	x, err := Scan(root, Index{})
	if err != nil {
		t.Fatal(err)
	}
	if len(x.Files) != 2 || len(x.Skipped) != 1 {
		t.Fatalf("files %d, skipped %v", len(x.Files), x.Skipped)
	}
	a := x.Albums()
	if len(a) != 1 || a[0].Artist != "Moth" || a[0].Files[0].Title != "One" || a[0].Files[0].Seconds != 10 {
		t.Fatalf("albums %+v", a)
	}
	if x.Images["A"] == "" {
		t.Fatal("no cover")
	}
	if _, score := Sort(a[0].Genre, a[0].Title); score != "Game" {
		t.Fatal("soundtrack not spotted")
	}

	x.Files[0].Title = "from cache"
	again, err := Scan(root, x)
	if err != nil || again.Files[0].Title != "from cache" {
		t.Fatal("unchanged file was read again")
	}
}

func TestAlbumsFollowFolders(t *testing.T) {
	x := Index{Files: []File{
		{Path: filepath.Join("Game", "a.mp3"), Album: "One"},
		{Path: filepath.Join("Game", "b.mp3"), Album: "Two"},
		{Path: filepath.Join("Game", "c.mp3")},
		{Path: filepath.Join("Set", "CD1", "a.mp3"), Album: "Set"},
		{Path: filepath.Join("Set", "CD2", "a.mp3"), Album: "Set"},
		{Path: "x.mp3", Album: "Single"},
		{Path: "y.mp3", Album: "Other"},
	}}
	titles := map[string]int{}
	for _, a := range x.Albums() {
		titles[a.Title] = len(a.Files)
	}
	if len(titles) != 4 || titles["Game"] != 3 || titles["Set"] != 2 || titles["Single"] != 1 {
		t.Fatal(titles)
	}
}
