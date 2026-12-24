package main

// the shape of the playing track, worked out once and kept

import (
	"errors"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"sync"

	"muon/internal/audio"
	"muon/internal/library"
)

var waveMu sync.Mutex // one decode at a time

// enough detail for the widest window, which shows about 500 bars
const waveDetail = 800

// Waveform gives the loudness along a track in the library.
func (a *App) Waveform(id string) ([]int, error) {
	m := &a.music
	m.mu.Lock()
	root, known := m.index.Root, m.paths[id]
	m.mu.Unlock()
	if !known {
		return nil, errors.New("that file isn't in the library")
	}
	path := filepath.Join(root, id)
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	// a changed file gets a new name, so it's read again
	h := fnv.New64a()
	fmt.Fprint(h, path, info.Size(), info.ModTime().UnixNano(), waveDetail)
	saved := filepath.Join(filepath.Dir(cachePath()), "waves", fmt.Sprintf("%016x.json", h.Sum64()))

	waveMu.Lock()
	defer waveMu.Unlock()
	var peaks []int
	if library.ReadJSON(saved, &peaks) == nil && len(peaks) > 0 {
		return peaks, nil
	}
	if peaks, err = audio.Peaks(path, waveDetail); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(saved), 0o755); err != nil {
		return nil, err
	}
	return peaks, library.WriteJSON(saved, peaks)
}
