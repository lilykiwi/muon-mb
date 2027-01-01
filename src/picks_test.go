package main

import (
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"testing"

	"muon/internal/library"
)

func TestMovePicks(t *testing.T) {
	config, root := t.TempDir(), t.TempDir()
	t.Setenv("APPDATA", config)
	t.Setenv("XDG_CONFIG_HOME", config)
	folder := filepath.Join("artist", "album")
	// how ids were made before: the system's own slashes
	h := fnv.New64a()
	h.Write([]byte("folder\x00" + folder))
	old, now := fmt.Sprintf("%016x", h.Sum64()), library.FolderID(folder)
	picture := filepath.Join(config, "art.PNG")
	os.WriteFile(picture, []byte("png"), 0o644)
	library.WriteJSON(configPath("albums.json"), map[string]AlbumTags{old: {Family: "Rock"}, "both": {Family: "old"}})
	library.WriteJSON(configPath("covers.json"), map[string]string{old: picture})
	library.WriteJSON(filepath.Join(root, ".muon", "albums.json"), map[string]AlbumTags{"both": {Family: "synced"}})

	index := library.Index{Root: root, Files: []library.File{{Path: filepath.Join(folder, "song.mp3")}}}
	if !movePicks(index) || movePicks(index) {
		t.Fatal("should move once")
	}
	albums, covers := map[string]AlbumTags{}, map[string]string{}
	library.ReadJSON(filepath.Join(root, ".muon", "albums.json"), &albums)
	library.ReadJSON(filepath.Join(root, ".muon", "covers.json"), &covers)
	if albums[now].Family != "Rock" || albums["both"].Family != "synced" {
		t.Fatal(albums)
	}
	if b, err := os.ReadFile(coverFile(root, covers[now])); err != nil || string(b) != "png" {
		t.Fatal(covers, err)
	}
}
