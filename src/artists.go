package main

// what else an artist has made, from MusicBrainz, kept so it's only asked once

import (
	"log"
	"path/filepath"
	"strings"
	"sync"

	"muon/internal/library"
	"muon/internal/musicbrainz"
)

var artistsMu sync.Mutex

// ArtistView is an artist, their releases, and others with a similar name.
type ArtistView struct {
	Artist musicbrainz.Artist   `json:"artist"`
	Others []musicbrainz.Artist `json:"others"`
	Works  []musicbrainz.Work   `json:"works"`
}

// ArtistWorks looks an artist up by name, or by id when picking between namesakes.
func (a *App) ArtistWorks(name, id string, fresh bool) (ArtistView, error) {
	artistsMu.Lock()
	defer artistsMu.Unlock()
	path := filepath.Join(filepath.Dir(cachePath()), "artists.json")
	cache := map[string]ArtistView{}
	if err := library.ReadJSON(path, &cache); err != nil {
		log.Print("artist cache: ", err) // it gets rebuilt
		cache = map[string]ArtistView{}
	}
	key := strings.ToLower(strings.TrimSpace(name))
	old, have := cache[key]
	if have && !fresh && (id == "" || id == old.Artist.ID) {
		return old, nil
	}

	others := old.Others
	if !have {
		var err error
		others, err = findArtists(name)
		if err != nil {
			return ArtistView{}, err
		}
	}
	view := ArtistView{Artist: others[0], Others: others}
	if id != "" { // a suggestion's id might not be among the namesakes
		view.Artist = musicbrainz.Artist{ID: id, Name: name}
	}
	for _, o := range others {
		if o.ID == id || (id == "" && o.ID == old.Artist.ID) {
			view.Artist = o
		}
	}
	var err error
	if view.Works, err = mbz.Works(view.Artist.ID); err != nil {
		return ArtistView{}, err
	}
	cache[key] = view
	return view, library.WriteJSON(path, cache)
}

// findArtists searches MusicBrainz by name, best match first.
func findArtists(name string) ([]musicbrainz.Artist, error) {
	found, err := mbz.Artists(name)
	// "a, b & c" isn't one artist: try the first of them
	if first := strings.TrimSpace(strings.FieldsFunc(name+" ", func(r rune) bool { return r == ',' || r == '&' })[0]); err == musicbrainz.ErrNoMatch && first != name {
		found, err = mbz.Artists(first)
	}
	return found, err
}
