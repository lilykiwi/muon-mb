package main

// getting missing tracks from YouTube. only ever on a click, and only adds files

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"muon/internal/library"
	"muon/internal/youtube"
)

var downloading sync.Mutex // one at a time

// missingSong turns a "missing:<album>:<n>" track id back into what to look for.
func (a *App) missingSong(id string) (youtube.Song, string, error) {
	parts := strings.Split(id, ":")
	if len(parts) != 3 || parts[0] != "missing" {
		return youtube.Song{}, "", errors.New("that track isn't missing")
	}
	saved, err := savedTracklists()
	if err != nil {
		return youtube.Song{}, "", err
	}
	list := saved[parts[1]]
	al, err := a.album(parts[1])
	if err != nil {
		if list.Folder == "" { // not in the library, and not picked in discover
			return youtube.Song{}, "", err
		}
		al = library.Album{Title: list.Title, Artist: list.Artist, Folder: list.Folder}
	}
	tracks := list.picked(list.Picked).Tracks
	n, err := strconv.Atoi(parts[2])
	if err != nil || n < 0 || n >= len(tracks) {
		return youtube.Song{}, "", errors.New("look the tracks up again")
	}
	a.music.mu.Lock()
	root := a.music.index.Root
	a.music.mu.Unlock()
	song := youtube.Song{Artist: al.Artist, Title: tracks[n].Title, Album: al.Title, Number: n + 1, Seconds: tracks[n].Seconds}
	return song, filepath.Join(root, al.Folder), nil
}

// SearchYouTube offers videos for a missing track, best first.
func (a *App) SearchYouTube(id string) ([]youtube.Hit, error) {
	song, _, err := a.missingSong(id)
	if err != nil {
		return nil, err
	}
	return youtube.Search(song)
}

// DownloadTrack saves a missing track next to the rest of its album.
func (a *App) DownloadTrack(id, video string) error {
	downloading.Lock()
	defer downloading.Unlock()
	song, folder, err := a.missingSong(id)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(folder, 0o755); err != nil { // a new album has none yet
		return err
	}
	if _, err := youtube.Download(video, song, folder); err != nil {
		return err
	}
	saved, _ := savedTracklists()
	// missingSong has checked the id, so it has an album part
	if list := saved[strings.Split(id, ":")[1]]; list.Folder != "" && len(list.Editions) > 0 { // new from discover: give it its cover
		if err := saveCover(folder, list.Editions[0].Group); err != nil {
			log.Print("cover art: ", err) // the song still arrived
		}
	}
	go a.music.rescan(a.libraryChanged) // so it shows up
	return nil
}
