package main

// who sounds like an artist, from ListenBrainz, kept so it's only asked once

import (
	"log"
	"path/filepath"
	"strings"
	"sync"

	"muon/internal/library"
	"muon/internal/listenbrainz"
)

var (
	lbz       = listenbrainz.New()
	similarMu sync.Mutex // its own, so a slow release list doesn't hold this up
)

// SimilarArtists lists who sounds like this artist. MusicBrainz says who they
// are, then ListenBrainz says who's next to them.
func (a *App) SimilarArtists(name string) ([]listenbrainz.Artist, error) {
	similarMu.Lock()
	defer similarMu.Unlock()
	path := filepath.Join(filepath.Dir(cachePath()), "similar.json")
	cache := map[string][]listenbrainz.Artist{}
	if err := library.ReadJSON(path, &cache); err != nil {
		log.Print("similar cache: ", err) // it gets rebuilt
		cache = map[string][]listenbrainz.Artist{}
	}
	key := strings.ToLower(strings.TrimSpace(name))
	if old, have := cache[key]; have {
		return old, nil
	}
	found, err := findArtists(name)
	if err != nil {
		return nil, err
	}
	similar, err := lbz.Similar(found[0].ID)
	if err != nil {
		return nil, err
	}
	if len(similar) == 0 { // not kept: they might have some next time
		return similar, nil
	}
	cache[key] = similar
	return similar, library.WriteJSON(path, cache)
}
