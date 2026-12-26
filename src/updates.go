package main

// tells you when there's a newer release on github. it never downloads anything

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"muon/internal/library"
)

// package.ps1 fills this in from the tag on release builds (v0.2.0 -> 0.2.0)
var version = "dev"

const (
	latestRelease = "https://api.github.com/repos/lilykiwi/muon-mb/releases/latest"
	releasePages  = "https://github.com/lilykiwi/muon-mb/releases/"
)

// Update is what the settings tab shows about muon's own version.
type Update struct {
	Current string `json:"current"`
	Latest  string `json:"latest"` // only set when it's newer than this one
	URL     string `json:"url"`
	Check   bool   `json:"check"` // the off switch
}

type updateSettings struct {
	Off bool `json:"off"` // saved this way round so checking is on by default
}

// CheckUpdate asks github for the latest release, unless you turned that off.
func (a *App) CheckUpdate() (Update, error) {
	var s updateSettings
	err := library.ReadJSON(configPath("updates.json"), &s)
	u := Update{Current: version, Check: !s.Off}
	// builds you made yourself have no version, so there's nothing to compare
	if err != nil || s.Off || version == "dev" {
		return u, err
	}

	req, err := http.NewRequest("GET", latestRelease, nil)
	if err != nil {
		return u, err
	}
	req.Header.Set("User-Agent", "muon-music-player")
	res, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return u, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return u, fmt.Errorf("github said %s", res.Status)
	}
	var release struct {
		Tag string `json:"tag_name"`
		URL string `json:"html_url"`
	}
	if err := json.NewDecoder(res.Body).Decode(&release); err != nil {
		return u, err
	}
	// only ever offer a link to muon's own releases
	if newer(release.Tag, version) && strings.HasPrefix(release.URL, releasePages) {
		u.Latest, u.URL = strings.TrimPrefix(release.Tag, "v"), release.URL
	}
	return u, nil
}

// SetUpdateCheck is the off switch in settings.
func (a *App) SetUpdateCheck(on bool) error {
	return library.WriteJSON(configPath("updates.json"), updateSettings{Off: !on})
}

// newer compares versions like v1.2.3 number by number. anything else is never newer
func newer(tag, current string) bool {
	a, okA := numbers(tag)
	b, okB := numbers(current)
	if !okA || !okB {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

func numbers(v string) (n [3]int, ok bool) {
	parts := strings.Split(strings.TrimPrefix(v, "v"), ".")
	if len(parts) != 3 {
		return n, false
	}
	for i, p := range parts {
		x, err := strconv.Atoi(p)
		if err != nil {
			return n, false
		}
		n[i] = x
	}
	return n, true
}
