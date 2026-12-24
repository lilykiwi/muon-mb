// scanlibrary reads a music folder and prints what muon would show. it writes nothing.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"muon/internal/library"
	"muon/internal/stats"
)

func main() {
	home, _ := os.UserHomeDir()
	root := filepath.Join(home, "Music")
	if len(os.Args) > 1 {
		root = os.Args[1]
	}
	start := time.Now()
	index, err := library.Scan(root, library.Index{})
	if err != nil {
		fmt.Println("error:", err)
		os.Exit(1)
	}
	took := time.Since(start)
	saved, err := stats.Current()
	if err != nil {
		fmt.Println("stats:", err)
	}

	formats := map[string]int{}
	var matched, loved, noLength, noTitle int
	for _, f := range index.Files {
		formats[strings.ToLower(filepath.Ext(f.Path))]++
		if s, ok := saved.Find(f.Artist, f.Title, filepath.Base(f.Path)); ok {
			matched++
			if s.Loved {
				loved++
			}
		}
		if f.Seconds <= 0 {
			noLength++
		}
		if f.Title == "" {
			noTitle++
		}
	}
	albums := index.Albums()
	covers := 0
	for _, a := range albums {
		if _, ok := index.Images[a.Folder]; ok {
			covers++
			continue
		}
		t, err := library.ReadTags(filepath.Join(root, a.Files[0].Path), true)
		if err == nil && len(t.Picture) > 0 {
			covers++
		}
	}
	known, lovedKnown, _ := saved.Counts()
	fmt.Printf("%s: %d tracks in %d albums, scanned in %.1fs\n", root, len(index.Files), len(albums), took.Seconds())
	fmt.Printf("formats: %v\ncovers: %d of %d albums\nno length: %d, no title tag: %d\n", formats, covers, len(albums), noLength, noTitle)
	fmt.Printf("tauon stats: %d of %d songs matched, %d of %d loves\n", matched, known, loved, lovedKnown)
	fmt.Printf("skipped: %d\n", len(index.Skipped))
	reasons := map[string]int{}
	for _, s := range index.Skipped {
		reasons[s.Reason]++
		if reasons[s.Reason] <= 5 {
			fmt.Printf("  %s: %s\n", s.Path, s.Reason)
		}
	}
	fmt.Println(reasons)
}
