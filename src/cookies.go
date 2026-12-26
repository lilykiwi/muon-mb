package main

// the choice of signing in to youtube with your browser when it blocks muon

import (
	"log"

	"muon/internal/library"
	"muon/internal/youtube"
)

type youtubeSettings struct {
	Login    bool   `json:"use_login"`
	Browser  string `json:"browser"`
	Waterfox bool   `json:"use_waterfox,omitempty"` // how it was saved before there was a choice
}

func savedSignIn(found []youtube.Browser) youtubeSettings {
	var s youtubeSettings
	if err := library.ReadJSON(configPath("youtube.json"), &s); err != nil {
		log.Print("youtube.json: ", err) // stays off
		s = youtubeSettings{}
	}
	if s.Waterfox {
		s = youtubeSettings{Login: true, Browser: "waterfox"}
	}
	if s.Browser == "" && len(found) > 0 {
		s.Browser = found[0].ID
	}
	return s
}

// SetSignIn is only ever called by you using the settings (or the button on a blocked download).
func (a *App) SetSignIn(on bool, browser string) error {
	if err := library.WriteJSON(configPath("youtube.json"), youtubeSettings{Login: on, Browser: browser}); err != nil {
		return err
	}
	if !on {
		browser = ""
	}
	youtube.SetCookies(browser)
	return nil
}
