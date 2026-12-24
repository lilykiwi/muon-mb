package main

// the add tab: paste a link, get an album in the music folder

import (
	"errors"
	"fmt"

	"muon/internal/youtube"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// InspectLink shows what a link holds, without downloading it.
func (a *App) InspectLink(url string) (youtube.Link, error) { return youtube.Inspect(url) }

// GrabLink downloads it, sending yt-dlp's lines to the window as "grab" events.
func (a *App) GrabLink(url string, chapters bool, album, artist string) (string, error) {
	downloading.Lock()
	defer downloading.Unlock()
	a.music.mu.Lock()
	root := a.music.index.Root
	a.music.mu.Unlock()
	if root == "" {
		return "", errors.New("muon has no music folder")
	}
	added, kept, err := youtube.Grab(url, root, youtube.Options{Chapters: chapters, Album: album, Artist: artist},
		func(line string) { runtime.EventsEmit(a.ctx, "grab", line) })
	if added > 0 {
		go a.music.rescan(a.libraryChanged)
	}
	summary := fmt.Sprintf("Added %d %s to your music", added, map[bool]string{true: "file", false: "files"}[added == 1])
	if kept > 0 {
		summary += fmt.Sprintf(", %d were already there", kept)
	}
	if err != nil && added > 0 {
		return "", fmt.Errorf("%s, then: %w", summary, err)
	}
	return summary, err
}
