// Package library finds the music on disk and groups it into albums.
// music files are only ever opened for reading.
package library

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
)

const cacheVersion = 1 // bump when the tag reader changes, so files get re-read

// File is what the cache remembers about one music file.
type File struct {
	Path     string `json:"path"` // relative to the music folder
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"`
	Title    string `json:"title,omitempty"`
	Artist   string `json:"artist,omitempty"`
	// AlbumArtist, Album and so on are as tagged, empty if missing
	AlbumArtist string  `json:"albumArtist,omitempty"`
	Album       string  `json:"album,omitempty"`
	Genre       string  `json:"genre,omitempty"`
	Track       int     `json:"track,omitempty"`
	Disc        int     `json:"disc,omitempty"`
	Year        int     `json:"year,omitempty"`
	Seconds     float64 `json:"seconds,omitempty"`
}

// Skipped is a file muon left out, and why.
type Skipped struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// Index is the result of one scan, and what gets cached.
type Index struct {
	Version int               `json:"version"`
	Root    string            `json:"root"`
	Files   []File            `json:"files"`
	Images  map[string]string `json:"images"` // folder to its cover picture, both relative
	Skipped []Skipped         `json:"skipped"`
}

var audio = map[string]bool{".opus": true, ".flac": true, ".mp3": true, ".ogg": true, ".wav": true, ".wv": true, ".m4a": true}

// NeedsFFmpeg says whether phazor hands this file to ffmpeg to decode.
func NeedsFFmpeg(path string) bool { return strings.EqualFold(filepath.Ext(path), ".m4a") }

// Scan walks the music folder. files unchanged since old are not read again.
func Scan(root string, old Index) (Index, error) {
	index := Index{Version: cacheVersion, Root: root, Images: map[string]string{}, Skipped: []Skipped{}}
	if _, err := os.Stat(root); err != nil {
		return index, err
	}
	known := map[string]File{}
	if old.Version == cacheVersion && old.Root == root {
		for _, f := range old.Files {
			known[f.Path] = f
		}
	}

	var todo []File
	images := map[string][]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		rel, _ := filepath.Rel(root, path)
		if err != nil {
			index.Skipped = append(index.Skipped, Skipped{rel, err.Error()})
			return nil
		}
		// hidden folders: .muon, .thumbnails, syncthing's own
		if strings.HasPrefix(d.Name(), ".") && path != root {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		switch ext := strings.ToLower(filepath.Ext(path)); {
		case ext == ".jpg" || ext == ".jpeg" || ext == ".png" || ext == ".webp":
			dir := filepath.Dir(rel)
			images[dir] = append(images[dir], rel)
		case audio[ext]:
			info, err := d.Info()
			if err != nil {
				index.Skipped = append(index.Skipped, Skipped{rel, err.Error()})
				return nil
			}
			todo = append(todo, File{Path: rel, Size: info.Size(), Modified: info.ModTime().UnixNano()})
		case ext == ".mid":
			index.Skipped = append(index.Skipped, Skipped{rel, "midi isn't supported"})
		}
		return nil
	})
	if err != nil {
		return index, err
	}

	// read the new and changed files, a few at a time
	var wait sync.WaitGroup
	var mu sync.Mutex
	gate := make(chan struct{}, 8)
	for _, f := range todo {
		if was, ok := known[f.Path]; ok && was.Size == f.Size && was.Modified == f.Modified {
			index.Files = append(index.Files, was)
			continue
		}
		wait.Add(1)
		gate <- struct{}{}
		go func() {
			defer func() { <-gate; wait.Done() }()
			t, err := ReadTags(filepath.Join(root, f.Path), false)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				index.Skipped = append(index.Skipped, Skipped{f.Path, err.Error()})
				return
			}
			f.Title, f.Artist, f.AlbumArtist, f.Album, f.Genre = t.Title, t.Artist, t.AlbumArtist, t.Album, t.Genre
			f.Track, f.Disc, f.Year, f.Seconds = t.Track, t.Disc, t.Year, t.Seconds
			index.Files = append(index.Files, f)
		}()
	}
	wait.Wait()
	slices.SortFunc(index.Files, func(a, b File) int { return cmp.Compare(a.Path, b.Path) })
	slices.SortFunc(index.Skipped, func(a, b Skipped) int { return cmp.Compare(a.Path, b.Path) })

	for dir, list := range images {
		if best := pickCover(list); best != "" {
			index.Images[dir] = best
		}
	}
	return index, nil
}

// pickCover prefers the usual names, and otherwise only trusts a lone picture.
func pickCover(list []string) string {
	slices.Sort(list)
	for _, want := range []string{"cover", "folder", "front", "album"} {
		for _, p := range list {
			name := strings.ToLower(filepath.Base(p))
			if strings.TrimSuffix(name, filepath.Ext(name)) == want {
				return p
			}
		}
	}
	if len(list) == 1 {
		return list[0]
	}
	return ""
}

// Album is one group of files.
type Album struct {
	ID, Title, Artist, Genre string
	Year                     int
	Folder                   string
	Files                    []File
	Copies                   map[string][]File // other copies of a shown file, by its path
}

var leadingTrack = regexp.MustCompile(`^\d{1,3}(\s*[-._]\s*|\s+)`)

// Name is the tagged title, or the file name without its number.
func (f File) Name() string {
	if f.Title != "" {
		return f.Title
	}
	base := strings.TrimSuffix(filepath.Base(f.Path), filepath.Ext(f.Path))
	if short := leadingTrack.ReplaceAllString(base, ""); short != "" {
		return short
	}
	return base
}

// same folder names as tauon: "Album/CD2" belongs to "Album"
var discFolder = regexp.MustCompile(`(?i)^(?:cd|disc|disk)\s?0*([1-9]\d?)$`)

var discSuffix = regexp.MustCompile(`(?i)[\s\-_:,.(\[]+(?:cd|disc|disk)\s?\d{1,2}[)\]]?\s*$`)

// albumName is the tag everything agrees on, "" when they differ or most files have none.
func albumName(files []File) string {
	name, tagged := "", 0
	for _, f := range files {
		if f.Album == "" {
			continue
		}
		if name != "" && !strings.EqualFold(name, f.Album) {
			return ""
		}
		name, tagged = f.Album, tagged+1
	}
	if tagged*2 < len(files) {
		return ""
	}
	return name
}

// joinDiscs merges folders tagged as different discs of one release, as tauon does.
func joinDiscs(groups map[string]*Album) {
	sets := map[string][]string{}
	for key, a := range groups {
		name := discSuffix.ReplaceAllString(albumName(a.Files), "")
		artist := cmp.Or(a.Files[0].AlbumArtist, a.Files[0].Artist)
		if name != "" && a.Folder != "." {
			set := strings.ToLower(artist + "\x00" + name)
			sets[set] = append(sets[set], key)
		}
	}
	for _, keys := range sets {
		discs := map[int]bool{}
		for _, key := range keys {
			discs[groups[key].Files[0].Disc] = true
		}
		// every folder needs its own disc number, else they're separate editions
		if len(keys) < 2 || len(discs) != len(keys) || discs[0] {
			continue
		}
		slices.Sort(keys)
		for _, key := range keys[1:] {
			groups[keys[0]].Files = append(groups[keys[0]].Files, groups[key].Files...)
			delete(groups, key)
		}
	}
}

func keyID(key string) string {
	h := fnv.New64a()
	h.Write([]byte(key))
	return fmt.Sprintf("%016x", h.Sum64())
}

// FolderID is the id the album in a folder has, or will have once there's a file in it.
// forward slashes, so windows and linux agree on the id and choices can sync
func FolderID(folder string) string { return keyID("folder\x00" + filepath.ToSlash(folder)) }

// OldIDs maps the ids muon used to make (with windows' backslashes) to today's.
func (x Index) OldIDs() map[string]string {
	ids := map[string]string{}
	for _, f := range x.Files {
		for dir := filepath.Dir(f.Path); dir != "." && dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
			ids[keyID("folder\x00"+dir)] = FolderID(dir)
		}
	}
	return ids
}

// Albums groups the files the way tauon does: a folder is an album, whatever its tags say.
// loose files in the music folder itself are grouped by their album tag instead.
func (x Index) Albums() []Album {
	groups := map[string]*Album{}
	for _, f := range x.Files {
		folder := filepath.Dir(f.Path)
		if m := discFolder.FindStringSubmatch(filepath.Base(folder)); m != nil && filepath.Dir(folder) != "." {
			folder = filepath.Dir(folder)
			if f.Disc == 0 {
				f.Disc, _ = strconv.Atoi(m[1])
			}
		}
		key := "folder\x00" + folder
		if folder == "." {
			key = "loose\x00" + strings.ToLower(f.Album)
		}
		a := groups[key]
		if a == nil {
			id := keyID(key)
			if folder != "." {
				id = FolderID(folder)
			}
			a = &Album{ID: id, Folder: folder}
			groups[key] = a
		}
		a.Files = append(a.Files, f)
	}
	joinDiscs(groups)
	mergeFolders(groups)

	albums := make([]Album, 0, len(groups))
	for _, a := range groups {
		a.Title = albumName(a.Files)
		if a.Title == "" {
			if a.Folder == "." {
				a.Title = cmp.Or(a.Files[0].Album, "Loose tracks")
			} else {
				a.Title = filepath.Base(a.Folder)
			}
		}
		a.dropCopies()
		// track numbers from different albums would interleave, so a mixed folder goes by file name
		mixed := albumName(a.Files) == ""
		slices.SortFunc(a.Files, func(p, q File) int {
			if mixed {
				return cmp.Or(cmp.Compare(p.Disc, q.Disc), cmp.Compare(p.Path, q.Path))
			}
			return cmp.Or(cmp.Compare(p.Disc, q.Disc), cmp.Compare(p.Track, q.Track), cmp.Compare(p.Path, q.Path))
		})
		artists, albumArtists := map[string]bool{}, map[string]bool{}
		for _, f := range a.Files {
			a.Genre = cmp.Or(a.Genre, f.Genre)
			a.Year = cmp.Or(a.Year, f.Year)
			if f.Artist != "" {
				artists[f.Artist] = true
			}
			if f.AlbumArtist != "" {
				albumArtists[f.AlbumArtist] = true
				a.Artist = f.AlbumArtist
			}
		}
		if len(albumArtists) > 1 {
			a.Artist = "Various artists"
		}
		if a.Artist == "" {
			switch len(artists) {
			case 0:
				a.Artist = "Unknown artist"
			case 1:
				for name := range artists {
					a.Artist = name
				}
			default:
				a.Artist = "Various artists"
			}
		}
		albums = append(albums, *a)
	}
	slices.SortFunc(albums, func(a, b Album) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.Artist), strings.ToLower(b.Artist)), cmp.Compare(a.Year, b.Year),
			cmp.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)), cmp.Compare(a.ID, b.ID))
	})
	return albums
}

// ServeCover sends an album's picture: the one in its folder, else the one inside a track.
func (x Index) ServeCover(w http.ResponseWriter, r *http.Request, a Album) {
	p, ok := x.Images[a.Folder]
	if !ok { // a disc set may only have pictures inside its disc folders
		p, ok = x.Images[filepath.Dir(a.Files[0].Path)]
	}
	if ok {
		http.ServeFile(w, r, filepath.Join(x.Root, p))
		return
	}
	// any track will do: ones muon downloaded have no picture, and may sort first
	for _, f := range a.Files {
		t, err := ReadTags(filepath.Join(x.Root, f.Path), true)
		if err == nil && len(t.Picture) > 0 {
			w.Header().Set("Content-Type", http.DetectContentType(t.Picture))
			w.Write(t.Picture)
			return
		}
	}
	http.NotFound(w, r)
}

// ---- genres ----

// first match wins, so the more particular words come first
var families = []struct{ family, words string }{
	{"Metal", "metal|djent|grindcore|deathcore"},
	{"Hip-hop", "hip hop|hip-hop|hiphop|rap|trap|grime"},
	{"Classical", "classical|orchestra|baroque|opera|symphon|neoclassic|choral"},
	{"Jazz", "jazz|swing|bebop|big band|blues|soul|funk"},
	{"Electronic", "electro|techno|house|trance|ambient|drum|dnb|d&b|idm|synth|chiptune|dubstep|breakcore|vaporwave|downtempo|dance|edm|glitch|future bass|hardcore|industrial"},
	{"Folk", "folk|country|acoustic|celtic|bluegrass|americana|singer"},
	{"Rock", "rock|punk|grunge|shoegaze|emo|alternative|indie"},
	{"Pop", "pop|disco|r&b|rnb|vocaloid"},
}

var (
	soundtrack = regexp.MustCompile(`(?i)sound ?track|\bost\b|\bscore\b|\bvgm\b|video ?game|サウンドトラック`)
	film       = regexp.MustCompile(`(?i)motion picture|\bfilm\b|\bmovie\b|television|\btv\b|netflix|series`)
)

// Sort puts an album in a genre family and guesses the soundtrack tag from its words.
// a soundtrack with no clue counts as a game one, that's most of this collection.
func Sort(genre, title string) (family, score string) {
	family, score = "None", "No"
	lower := strings.ToLower(genre)
	for _, f := range families {
		if slices.ContainsFunc(strings.Split(f.words, "|"), func(w string) bool { return strings.Contains(lower, w) }) {
			family = f.family
			break
		}
	}
	both := genre + " " + title
	if soundtrack.MatchString(both) || strings.EqualFold(genre, "game") {
		score = "Game"
		if film.MatchString(both) {
			score = "Movie"
		}
	}
	return family, score
}

// ---- files muon writes, never inside the music ----

// ReadJSON loads v from path. a missing file is not an error.
func ReadJSON(path string, v any) error {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	return json.Unmarshal(raw, v)
}

// WriteJSON writes to a temp file first so a crash can't leave half a file.
func WriteJSON(path string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path+".tmp", raw, 0o644); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}
