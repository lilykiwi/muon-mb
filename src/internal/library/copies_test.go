package library

import (
	"path/filepath"
	"testing"
)

func TestCopiesShowOnce(t *testing.T) {
	file := func(path, title string, size int64) File {
		return File{Path: filepath.FromSlash(path), Title: title, Album: "Amber", Artist: "A", Seconds: 100, Size: size}
	}
	x := Index{Files: []File{
		file("Amber/1.ogg", "Foil", 10), file("Amber/2.ogg", "Nil", 10),
		file("V/Amber/1.opus", "Foil", 30), file("V/Amber/2.opus", "Nil", 30),
		file("Live/1.ogg", "Other song", 10),
		// two versions with one name, same folder and format: both stay
		file("B/a.mp3", "Theme", 10), file("B/b.mp3", "Theme", 11),
	}}
	got := map[string]Album{}
	for _, a := range x.Albums() {
		got[a.Folder] = a
	}
	amber := got[filepath.FromSlash("V/Amber")]
	if len(got) != 3 || len(amber.Files) != 2 || len(amber.Copies) != 2 || len(got["B"].Files) != 2 {
		t.Fatalf("%+v", got)
	}
}
