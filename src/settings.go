package main

// the settings tab: where your music is, and yt-dlp. signing in is in cookies.go

import (
	"log"
	"os"
	"path/filepath"
	"time"

	"muon/internal/audio"
	"muon/internal/library"
	"muon/internal/youtube"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// Settings is what the settings tab shows.
type Settings struct {
	Folder   string            `json:"folder"`
	Standard bool              `json:"standard"` // it's ~/Music
	Login    bool              `json:"login"`
	Browser  string            `json:"browser"`
	Browsers []youtube.Browser `json:"browsers"`
}

// Settings reads the choices, and applies the sign in one.
func (a *App) Settings() Settings {
	found := youtube.Browsers()
	s := savedSignIn(found)
	if s.Login {
		youtube.SetCookies(s.Browser)
	}
	folder, err := musicFolder()
	if err != nil {
		log.Print(err)
	}
	home, _ := os.UserHomeDir()
	return Settings{Folder: folder, Standard: folder == filepath.Join(home, "Music"), Login: s.Login, Browser: s.Browser, Browsers: found}
}

// ChooseFolder asks for the music folder, standard goes back to ~/Music.
func (a *App) ChooseFolder(standard bool) error {
	path := ""
	if !standard {
		var err error
		path, err = runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "Where is your music?"})
		if err != nil || path == "" { // "" means the picker was cancelled
			return err
		}
	}
	config := map[string]any{}
	if err := library.ReadJSON(configPath("config.json"), &config); err != nil {
		return err
	}
	if standard {
		delete(config, "music_folder")
	} else {
		config["music_folder"] = path
	}
	if err := library.WriteJSON(configPath("config.json"), config); err != nil {
		return err
	}
	root, err := musicFolder()
	if err != nil {
		return err
	}
	if audio.Status().Playing { // the old library is going away
		audio.Toggle()
	}
	a.music.switchTo(root)
	a.libraryChanged()
	go a.music.rescan(a.libraryChanged)
	return nil
}

// Rescan looks for new files now, the window asks when you come back to it.
func (a *App) Rescan() { go a.music.rescan(a.libraryChanged) }

// watchFolder picks up files added while muon is open. looking every few seconds
// is simple and also works on network and synced folders
func (a *App) watchFolder() {
	for range time.Tick(10 * time.Second) {
		a.music.rescan(a.libraryChanged)
	}
}

// YtDlpVersion says whether yt-dlp is out of date.
func (a *App) YtDlpVersion() (youtube.Version, error) { return youtube.CheckVersion() }

// UpdateYtDlp updates it and returns what it said.
func (a *App) UpdateYtDlp() (string, error) { return youtube.Update() }
