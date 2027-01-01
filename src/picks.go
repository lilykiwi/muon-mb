package main

// your choices (genres, covers, tracklists) live in the music folder's .muon,
// so they sync along with the music

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"muon/internal/library"
)

var picksMu sync.Mutex // for albums.json and covers.json

func picksPath(name string) string {
	root, err := musicFolder()
	if err != nil {
		return configPath(name) // no music folder to put it in
	}
	return filepath.Join(root, ".muon", name)
}

// keepCover copies a picture into .muon and returns its name there.
// named after its contents, so a new picture gets a new name
func keepCover(root, path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	h := fnv.New64a()
	h.Write(data)
	name := fmt.Sprintf("covers/%016x%s", h.Sum64(), strings.ToLower(filepath.Ext(path)))
	to := coverFile(root, name)
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return "", err
	}
	return name, os.WriteFile(to, data, 0o644)
}

// coverFile finds a saved cover. full paths are ones that couldn't be copied
func coverFile(root, saved string) string {
	if filepath.IsAbs(saved) {
		return saved
	}
	return filepath.Join(root, ".muon", filepath.FromSlash(saved))
}

// movePicks brings choices over from the config folder, where muon used to keep them.
// what's already in .muon wins, and the old file is renamed, not deleted.
func movePicks(index library.Index) (moved bool) {
	picksMu.Lock()
	defer picksMu.Unlock()
	tracklistsMu.Lock()
	defer tracklistsMu.Unlock()
	var ids map[string]string
	for _, name := range []string{"albums.json", "covers.json", "tracklists.json"} {
		from, to := configPath(name), filepath.Join(index.Root, ".muon", name)
		if _, err := os.Stat(from); err != nil {
			continue
		}
		old, kept := map[string]json.RawMessage{}, map[string]json.RawMessage{}
		if err := library.ReadJSON(from, &old); err != nil {
			log.Print("moving ", name, ": ", err)
			continue
		}
		if err := library.ReadJSON(to, &kept); err != nil {
			log.Print("moving ", name, ": ", err) // don't write over what muon can't read
			continue
		}
		if ids == nil {
			ids = index.OldIDs()
		}
		for id, value := range old {
			if now, ok := ids[id]; ok {
				id = now
			}
			if _, ok := kept[id]; ok {
				continue
			}
			if name == "covers.json" {
				var path string
				if json.Unmarshal(value, &path) == nil {
					if copied, err := keepCover(index.Root, path); err == nil {
						value, _ = json.Marshal(copied)
					}
				}
			}
			kept[id] = value
		}
		if err := library.WriteJSON(to, kept); err != nil {
			log.Print("moving ", name, ": ", err)
			continue
		}
		if err := os.Rename(from, fmt.Sprintf("%s.%d.moved", from, time.Now().Unix())); err != nil {
			log.Print("moving ", name, ": ", err)
		}
		moved = true
	}
	return moved
}
