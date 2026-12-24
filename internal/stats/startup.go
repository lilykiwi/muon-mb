package stats

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"
)

// Run imports from tauon into the usual places.
func Run() (Result, error) {
	tauon, err := TauonDir()
	if err != nil {
		return Result{}, err
	}
	base, err := DataDir()
	if err != nil {
		return Result{}, err
	}
	res, err := Import(tauon, base)

	// the window has no console, so leave a note about how it went
	note := fmt.Sprintf("%s tracks=%d loved=%d rated=%d wrote=%t error=%v\n",
		time.Now().Format(time.RFC3339), res.Tracks, res.Loved, res.Rated, res.Wrote, err)
	if _, statErr := os.Stat(base); statErr == nil {
		os.WriteFile(filepath.Join(base, "last-import.txt"), []byte(note), 0o644)
	}
	log.Print("tauon import: ", note)
	return res, err
}

// Current reads muon's saved stats. it never writes.
func Current() (Data, error) {
	base, err := DataDir()
	if err != nil {
		return newData(), err
	}
	dir, err := statsDir(base)
	if err != nil {
		return newData(), err
	}
	data, _, err := Load(dir)
	return data, err
}
