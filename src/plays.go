package main

// muon's own play counts, kept beside the tauon copy in ~/Music/.muon

import (
	"log"
	"path/filepath"
	"sync"
	"time"

	"muon/internal/audio"
	"muon/internal/library"
	"muon/internal/plays"
	"muon/internal/stats"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// the track being listened to. go watches it, so a minimised window still counts
var listening struct {
	sync.Mutex
	id    string
	file  library.File
	meter plays.Meter
}

func playBook() (*plays.Book, error) {
	bookOnce.Do(func() {
		var dir string
		if dir, bookErr = stats.DataDir(); bookErr == nil {
			book = &plays.Book{Path: filepath.Join(dir, "plays.json")}
		}
	})
	return book, bookErr
}

var (
	bookOnce sync.Once
	book     *plays.Book
	bookErr  error
)

// listen starts counting a library track, or stops for anything else (id "").
func (a *App) listen(id string) {
	var file library.File
	a.music.mu.Lock()
	for _, f := range a.music.index.Files {
		if f.Path == id {
			file = f
		}
	}
	a.music.mu.Unlock()
	listening.Lock()
	defer listening.Unlock()
	listening.id, listening.file = file.Path, file
	listening.meter = plays.Meter{Length: file.Seconds}
}

func (a *App) countPlays() {
	for range time.Tick(500 * time.Millisecond) {
		listening.Lock()
		if listening.id == "" {
			listening.Unlock()
			continue
		}
		s := audio.Status()
		if listening.meter.Length <= 0 {
			listening.meter.Length = float64(s.Length) / 1000
		}
		tenths := listening.meter.Sample(float64(s.Position)/1000, s.Playing, time.Now())
		id, f := listening.id, listening.file
		listening.Unlock()
		if tenths <= 0 {
			continue
		}
		b, err := playBook()
		if err == nil {
			_, err = b.Add(f.Artist, f.Title, filepath.Base(f.Path), tenths)
		}
		if err != nil {
			log.Print("play count: ", err)
			continue
		}
		runtime.EventsEmit(a.ctx, "plays", id, float64(tenths)/10)
	}
}
