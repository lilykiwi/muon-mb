package main

import (
	"context"
	"path/filepath"

	"muon/internal/audio"
	"muon/internal/stats"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// App is what the window can talk to. Its public (Capitalised) methods
// show up in javascript as window.go.main.App.<name>().
type App struct {
	ctx   context.Context
	music music
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	audio.Init()
	// copy tauon's play time and hearts in the background. failures are only logged
	go stats.Run()
	go a.countPlays()
	// the cached library shows straight away, the folder is re-read behind it
	a.music.load(a.libraryChanged)
	go a.watchFolder() // and again every so often, for new files
	a.Settings()       // applies the sign in choice
}

func (a *App) shutdown(context.Context) {
	audio.Close()
}

// Open shows a file picker, plays the pick and returns its file name.
func (a *App) Open() (string, error) {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:   "pick a track",
		Filters: []runtime.FileFilter{{DisplayName: "music", Pattern: "*.opus;*.flac;*.mp3;*.ogg;*.wav;*.wv;*.m4a"}},
	})
	if err != nil || path == "" { // "" means the picker was cancelled
		return "", err
	}
	audio.Play(path, true) // you picked it, so crossfade
	a.listen("") // not from the library, so not counted
	return filepath.Base(path), nil
}

// Toggle pauses or resumes.
func (a *App) Toggle() { audio.Toggle() }

// Seek jumps to a position in milliseconds.
func (a *App) Seek(ms int) {
	listening.Lock()
	defer listening.Unlock()
	listening.meter.Jumped() // skipping ahead isn't listening
	audio.Seek(ms)
}

// SetVolume takes 0 to 100.
func (a *App) SetVolume(percent int) { audio.SetVolume(percent) }

// Status reports the playback position.
func (a *App) Status() audio.State { return audio.Status() }
