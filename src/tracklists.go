package main

// official tracklists from MusicBrainz, so muon can show what isn't downloaded.
// kept in muon's own folder, the music files aren't touched

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"muon/internal/library"
	"muon/internal/musicbrainz"
	"muon/internal/youtube"
)

var (
	mbz          = musicbrainz.New()
	tracklistsMu sync.Mutex
)

// tracklist is an album (release group), its editions and the one picked.
type tracklist struct {
	Picked   string                `json:"picked"`
	Editions []musicbrainz.Release `json:"editions"`
	Doubtful bool                  `json:"doubtful"`
	// only for releases picked in discover, which may have no files yet
	Folder string `json:"folder,omitempty"`
	Artist string `json:"artist,omitempty"`
	Title  string `json:"title,omitempty"`
}

// Edition is one choice in the window.
type Edition struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// LookupView says where an album's missing tracks came from.
type LookupView struct {
	Release  string    `json:"release"` // the picked edition
	Editions []Edition `json:"editions"`
	Doubtful bool      `json:"doubtful"`
}

func savedTracklists() (map[string]tracklist, error) {
	saved := map[string]tracklist{}
	err := library.ReadJSON(configPath("tracklists.json"), &saved)
	return saved, err
}

// saveTracklist stores one album's list, or forgets it when nil.
func (a *App) saveTracklist(id string, t *tracklist) error {
	tracklistsMu.Lock()
	defer tracklistsMu.Unlock()
	saved, err := savedTracklists()
	if err != nil {
		return err // don't write over what muon can't read
	}
	if t == nil {
		delete(saved, id)
	} else {
		saved[id] = *t
	}
	if err := library.WriteJSON(configPath("tracklists.json"), saved); err != nil {
		return err
	}
	if a.ctx != nil {
		a.libraryChanged()
	}
	return nil
}

func localFiles(files []library.File) []musicbrainz.Local {
	out := []musicbrainz.Local{}
	for _, f := range files {
		out = append(out, musicbrainz.Local{Name: f.Name(), Number: f.Track, Seconds: f.Seconds})
	}
	return out
}

func (a *App) album(id string) (library.Album, error) {
	m := &a.music
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, al := range m.albums {
		if al.ID == id {
			return al, nil
		}
	}
	return library.Album{}, errors.New("that album isn't in the library")
}

// share of the local files that are on the release
func matched(r musicbrainz.Release, files []musicbrainz.Local) float64 {
	n := 0
	for _, j := range musicbrainz.Match(r.Tracks, files) {
		if j >= 0 {
			n++
		}
	}
	return float64(n) / float64(max(len(files), 1))
}

// FindTracks looks an album up and picks the edition that fits the files best.
func (a *App) FindTracks(id string) error {
	al, err := a.album(id)
	if err != nil {
		return err
	}
	files := localFiles(al.Files)
	list, err := mbz.Editions(al.Artist, al.Title)
	if err != nil {
		return err
	}
	ranked := musicbrainz.Choices(musicbrainz.Rank(list, len(files)))
	// the first in the ranking with the most of the local songs on it
	best, score := ranked[0], -1.0
	for _, r := range ranked {
		if s := matched(r, files); s > score {
			best, score = r, s
		}
	}
	return a.saveTracklist(id, &tracklist{Picked: best.ID, Editions: ranked, Doubtful: score < 0.8})
}

// Release is the tracklist of something found in discover, ready to download.
func (a *App) Release(group, artist, title string) (AlbumView, error) {
	saved, err := savedTracklists()
	if err != nil {
		return AlbumView{}, err
	}
	id, t := "", tracklist{}
	for key, old := range saved { // opened before
		if old.Folder != "" && len(old.Editions) > 0 && old.Editions[0].Group == group {
			id, t = key, old
		}
	}
	if id == "" {
		list, err := mbz.EditionsOf(group)
		if err != nil {
			return AlbumView{}, err
		}
		ranked := musicbrainz.Choices(musicbrainz.Rank(list, 0))
		folder := a.newFolder(artist, title)
		id = library.FolderID(folder)
		t = tracklist{Picked: ranked[0].ID, Editions: ranked, Folder: folder, Artist: artist, Title: title}
		if err := a.saveTracklist(id, &t); err != nil {
			return AlbumView{}, err
		}
	}
	av := AlbumView{ID: id, Title: t.Title, Artist: t.Artist, Tracks: []TrackView{}}
	addMissing(&av, t, nil)
	return av, nil
}

// newFolder names where a new album will go, keeping clear of folders already in use.
func (a *App) newFolder(artist, title string) string {
	a.music.mu.Lock()
	root := a.music.index.Root
	a.music.mu.Unlock()
	name := youtube.SafeName(title)
	if _, err := os.Stat(filepath.Join(root, name)); err == nil {
		name = youtube.SafeName(artist + " - " + title)
	}
	return name
}

// UseEdition switches to another edition of the same album, and remembers it.
func (a *App) UseEdition(id, release string) error {
	saved, err := savedTracklists()
	if err != nil {
		return err
	}
	t, ok := saved[id]
	if !ok || t.picked(release).ID == "" {
		return errors.New("that edition isn't in the list")
	}
	t.Picked, t.Doubtful = release, false // chosen by hand
	return a.saveTracklist(id, &t)
}

func (t tracklist) picked(id string) musicbrainz.Release {
	if i := slices.IndexFunc(t.Editions, func(r musicbrainz.Release) bool { return r.ID == id }); i >= 0 {
		return t.Editions[i]
	}
	return musicbrainz.Release{}
}

// ForgetTracks drops an album's official list.
func (a *App) ForgetTracks(id string) error { return a.saveTracklist(id, nil) }

// addMissing puts an album's rows in official order with the absent ones filled in.
// files that aren't on the edition stay at the end.
func addMissing(av *AlbumView, t tracklist, files []library.File) {
	release := t.picked(t.Picked)
	rows := []TrackView{}
	used := make([]bool, len(av.Tracks))
	for i, j := range musicbrainz.Match(release.Tracks, localFiles(files)) {
		if j >= 0 {
			rows, used[j] = append(rows, av.Tracks[j]), true
			continue
		}
		m := release.Tracks[i]
		rows = append(rows, TrackView{ID: fmt.Sprintf("missing:%s:%d", av.ID, i), Name: m.Title, Seconds: m.Seconds, Missing: true})
	}
	for j, row := range av.Tracks {
		if !used[j] {
			rows = append(rows, row)
		}
	}
	av.Tracks = rows

	view := &LookupView{Release: release.ID, Doubtful: t.Doubtful}
	for _, r := range t.Editions {
		parts := []string{r.Title, fmt.Sprintf("%d tracks", r.Count)}
		for _, p := range []string{r.Date[:min(4, len(r.Date))], r.Country, r.Format, r.Note} {
			if p != "" {
				parts = append(parts, p)
			}
		}
		view.Editions = append(view.Editions, Edition{r.ID, strings.Join(parts, ", ")})
	}
	av.Lookup = view
}
