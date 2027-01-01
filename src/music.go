package main

// the window's view of the music library

import (
	"errors"
	"fmt"
	"log"
	"maps"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"

	"muon/internal/audio"
	"muon/internal/library"
	"muon/internal/stats"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type music struct {
	scanMu   sync.Mutex // one scan at a time
	mu       sync.Mutex
	index    library.Index
	albums   []library.Album
	paths    map[string]bool // what PlayTrack is allowed to open
	scanning bool
	problem  string
}

// AlbumTags is a genre or soundtrack choice made in muon. the files aren't touched.
type AlbumTags struct {
	Family string `json:"family"`
	Score  string `json:"score"`
}

// LibraryView is everything the window draws.
type LibraryView struct {
	Folder   string      `json:"folder"`
	Scanning bool        `json:"scanning"`
	Problem  string      `json:"problem"`
	Albums   []AlbumView `json:"albums"`
}

// AlbumView is one cover in the grid.
type AlbumView struct {
	ID      string      `json:"id"`
	Title   string      `json:"title"`
	Artist  string      `json:"artist"`
	Year    int         `json:"year"`
	Family  string      `json:"family"`
	Score   string      `json:"score"`
	Tracks  []TrackView `json:"tracks"`
	Art     string      `json:"art"` // changes when a new cover is picked
	Formats string      `json:"formats"`
	Bytes   int64       `json:"bytes"`
	Copies  int         `json:"copies"` // duplicate files muon isn't showing
	Lookup  *LookupView `json:"lookup"` // set once the official tracklist is in
}

// TrackView is one row.
type TrackView struct {
	ID       string  `json:"id"` // path inside the music folder
	Name     string  `json:"name"`
	Seconds  float64 `json:"seconds"`
	Rating   int     `json:"rating"` // 0 to 5 stars
	Loved    bool    `json:"loved"`
	Plays    float64 `json:"plays"`   // tauon's listen time / length, plus muon's own count
	Minutes  int     `json:"minutes"` // time listened in tauon
	Playable bool    `json:"playable"`
	Missing  bool    `json:"missing"` // on the album but not downloaded
}

// muon's own files. the cache can be deleted any time, it just means a slower start
func configPath(name string) string {
	dir, _ := os.UserConfigDir()
	return filepath.Join(dir, "muon", name)
}

func cachePath() string {
	dir, _ := os.UserCacheDir()
	return filepath.Join(dir, "muon", "library.json")
}

// musicFolder is ~/Music, unless %APPDATA%\muon\config.json says {"music_folder": "D:\\songs"}.
func musicFolder() (string, error) {
	var config struct {
		MusicFolder string `json:"music_folder"`
	}
	if err := library.ReadJSON(configPath("config.json"), &config); err != nil {
		return "", fmt.Errorf("config.json: %w", err)
	}
	if config.MusicFolder != "" {
		return config.MusicFolder, nil
	}
	home, err := os.UserHomeDir()
	return filepath.Join(home, "Music"), err
}

func (m *music) use(index library.Index) {
	albums := index.Albums()
	paths := map[string]bool{}
	for _, f := range index.Files {
		paths[f.Path] = true
	}
	m.index, m.albums, m.paths = index, albums, paths
}

// load shows the cached library straight away, then rescans in the background.
func (m *music) load(changed func()) {
	root, err := musicFolder()
	var old library.Index
	if err == nil {
		if cacheErr := library.ReadJSON(cachePath(), &old); cacheErr != nil {
			log.Print("library cache: ", cacheErr) // it gets rebuilt
			old = library.Index{}
		}
	}
	m.mu.Lock()
	if old.Root == root {
		m.use(old)
	}
	m.index.Root, m.scanning = root, err == nil
	if err != nil {
		m.problem = err.Error()
	}
	m.mu.Unlock()
	if err != nil {
		return
	}

	go m.rescan(changed)
}

// rescan looks for new and changed files. one at a time, each carrying on from the last,
// so a slow old scan can't finish late and put back a library from before a download.
func (m *music) rescan(changed func()) {
	m.scanMu.Lock()
	defer m.scanMu.Unlock()
	m.mu.Lock()
	old, first, problem := m.index, m.scanning, m.problem
	m.mu.Unlock()
	if old.Root == "" {
		return
	}
	index, err := library.Scan(old.Root, old)
	same := reflect.DeepEqual(index, old)
	m.mu.Lock()
	m.scanning = false
	if err != nil {
		m.problem = err.Error()
	} else {
		m.problem = ""
		if !same {
			m.use(index)
		}
	}
	news := first || m.problem != problem || (err == nil && !same)
	m.mu.Unlock()
	// needs a finished scan, to know which folders the old ids meant
	if err == nil && movePicks(index) {
		news = true
	}
	if err == nil && !same {
		if err := library.WriteJSON(cachePath(), index); err != nil {
			log.Print("library cache: ", err)
		}
	}
	if news { // most checks find nothing, don't redraw for those
		changed()
	}
}

// switchTo empties the library ready for another folder. it waits for a running scan.
func (m *music) switchTo(root string) {
	m.scanMu.Lock()
	defer m.scanMu.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.use(library.Index{Root: root})
	m.scanning, m.problem = true, ""
}

// Library is the whole collection, with tauon's hearts and play time laid on top.
func (a *App) Library() LibraryView {
	saved, err := stats.Current()
	if err != nil {
		log.Print("stats: ", err) // the music still shows, just without them
	}
	edits := map[string]AlbumTags{}
	if err := library.ReadJSON(picksPath("albums.json"), &edits); err != nil {
		log.Print("albums.json: ", err)
	}

	covers := pickedCovers()
	counted := map[[3]string]float64{}
	if b, err := playBook(); err == nil {
		if counted, err = b.All(); err != nil {
			log.Print("plays.json: ", err)
		}
	}
	lists, err := savedTracklists()
	if err != nil {
		log.Print("tracklists.json: ", err)
	}
	m := &a.music
	m.mu.Lock()
	defer m.mu.Unlock()
	view := LibraryView{Folder: m.index.Root, Scanning: m.scanning, Problem: m.problem, Albums: []AlbumView{}}
	hasFFmpeg := audio.HasFFmpeg()
	for _, al := range m.albums {
		family, score := library.Sort(al.Genre, al.Title)
		if e, ok := edits[al.ID]; ok {
			family, score = e.Family, e.Score
		}
		av := AlbumView{ID: al.ID, Title: al.Title, Artist: al.Artist, Year: al.Year, Family: family, Score: score}
		av.Art = covers[al.ID]
		formats := map[string]bool{}
		for _, f := range al.Files {
			t := TrackView{ID: f.Path, Name: f.Name(), Seconds: f.Seconds, Playable: hasFFmpeg || !library.NeedsFFmpeg(f.Path)}
			formats[strings.ToUpper(strings.TrimPrefix(filepath.Ext(f.Path), "."))] = true
			av.Bytes += f.Size
			av.Copies += len(al.Copies[f.Path])
			// hearts and play time may belong to a copy that isn't shown
			listened, ours := 0.0, 0.0
			for _, c := range append([]library.File{f}, al.Copies[f.Path]...) {
				ours += counted[[3]string{c.Artist, c.Title, filepath.Base(c.Path)}]
				if s, ok := saved.Find(c.Artist, c.Title, filepath.Base(c.Path)); ok {
					t.Rating = max(t.Rating, (s.Rating+1)/2) // tauon counts half stars
					t.Loved = t.Loved || s.Loved
					listened = max(listened, s.TauonPlaytime+s.MuonPlaytime)
				}
			}
			t.Minutes = int(listened / 60)
			if f.Seconds > 0 {
				ours += listened / f.Seconds
			}
			t.Plays = math.Round(ours*10) / 10
			av.Tracks = append(av.Tracks, t)
		}
		av.Formats = strings.Join(slices.Sorted(maps.Keys(formats)), ", ")
		if t, ok := lists[al.ID]; ok {
			addMissing(&av, t, al.Files)
		}
		view.Albums = append(view.Albums, av)
	}
	return view
}

// SetAlbumTags remembers genre and soundtrack choices, by album id.
func (a *App) SetAlbumTags(changes map[string]AlbumTags) error {
	picksMu.Lock()
	defer picksMu.Unlock()
	edits := map[string]AlbumTags{}
	if err := library.ReadJSON(picksPath("albums.json"), &edits); err != nil {
		return err // don't write over choices muon can't read
	}
	maps.Copy(edits, changes)
	return library.WriteJSON(picksPath("albums.json"), edits)
}

// PlayTrack plays one file from the library.
func (a *App) PlayTrack(id string, crossfade bool) error {
	m := &a.music
	m.mu.Lock()
	root, known := m.index.Root, m.paths[id]
	m.mu.Unlock()
	if !known {
		return errors.New("that file isn't in the library")
	}
	path := filepath.Join(root, id)
	if _, err := os.Stat(path); err != nil {
		return err
	}
	if library.NeedsFFmpeg(path) && !audio.HasFFmpeg() {
		return errors.New("m4a needs ffmpeg installed")
	}
	audio.Play(path, crossfade)
	a.listen(id)
	return nil
}

// covers answers /cover/<album id> for the window's <img> tags.
func (a *App) covers() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := strings.CutPrefix(r.URL.Path, "/cover/")
		m := &a.music
		m.mu.Lock()
		index, albums := m.index, m.albums
		m.mu.Unlock()
		for _, al := range albums {
			if ok && al.ID == id {
				if picked := pickedCovers()[id]; picked != "" {
					http.ServeFile(w, r, coverFile(index.Root, picked))
					return
				}
				index.ServeCover(w, r, al)
				return
			}
		}
		http.NotFound(w, r)
	})
}

// pickedCovers are pictures chosen in muon, by album id. copies live in .muon/covers.
func pickedCovers() map[string]string {
	covers := map[string]string{}
	if err := library.ReadJSON(picksPath("covers.json"), &covers); err != nil {
		log.Print("covers.json: ", err)
	}
	return covers
}

// ChangeCover asks for a picture to show for an album, reset goes back to its own.
func (a *App) ChangeCover(id string, reset bool) error {
	picked := ""
	if !reset {
		path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "Pick a cover",
			Filters: []runtime.FileFilter{{DisplayName: "Pictures", Pattern: "*.png;*.jpg;*.jpeg;*.webp;*.gif;*.bmp"}}})
		if err != nil || path == "" {
			return err
		}
		root, err := musicFolder()
		if err != nil {
			return err
		}
		if picked, err = keepCover(root, path); err != nil {
			return err
		}
	}
	picksMu.Lock()
	defer picksMu.Unlock()
	covers := map[string]string{}
	if err := library.ReadJSON(picksPath("covers.json"), &covers); err != nil {
		return err
	}
	if reset {
		delete(covers, id)
	} else {
		covers[id] = picked
	}
	if err := library.WriteJSON(picksPath("covers.json"), covers); err != nil {
		return err
	}
	a.libraryChanged()
	return nil
}

// OpenFolder shows an album's folder in the file manager.
func (a *App) OpenFolder(id string) error {
	m := &a.music
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, al := range m.albums {
		if al.ID == id {
			if al.Folder == "." { // loose in the music folder: point at the file itself
				return showFile(filepath.Join(m.index.Root, al.Files[0].Path))
			}
			return openFolder(filepath.Join(m.index.Root, al.Folder))
		}
	}
	return errors.New("that album isn't in the library")
}

// libraryChanged tells the window to ask again.
func (a *App) libraryChanged() { runtime.EventsEmit(a.ctx, "library") }
