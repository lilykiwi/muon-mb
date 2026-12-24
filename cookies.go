package main

// the switch for signing in to youtube with waterfox when it blocks muon

import (
	"log"

	"muon/internal/library"
	"muon/internal/youtube"
)

type youtubeSettings struct {
	Waterfox bool `json:"use_waterfox"`
}

// WaterfoxAllowed says whether the switch is on, and applies it.
func (a *App) WaterfoxAllowed() bool {
	var s youtubeSettings
	if err := library.ReadJSON(configPath("youtube.json"), &s); err != nil {
		log.Print("youtube.json: ", err) // stays off
		return false
	}
	youtube.SetCookies(s.Waterfox)
	return s.Waterfox
}

// SetWaterfox is only ever called by you ticking the box.
func (a *App) SetWaterfox(on bool) error {
	if err := library.WriteJSON(configPath("youtube.json"), youtubeSettings{on}); err != nil {
		return err
	}
	youtube.SetCookies(on)
	return nil
}
