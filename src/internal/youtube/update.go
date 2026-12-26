package youtube

// is yt-dlp current? youtube changes often, and an old one stops working

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Version compares the yt-dlp here with the newest release.
type Version struct {
	Installed string `json:"installed"`
	Latest    string `json:"latest"`
	Outdated  bool   `json:"outdated"`
}

// CheckVersion asks yt-dlp its version and github for the newest.
func CheckVersion() (Version, error) {
	out, err := run("yt-dlp", []string{"--version"})
	if err != nil {
		return Version{}, err
	}
	v := Version{Installed: strings.TrimSpace(string(out))}
	client := http.Client{Timeout: 10 * time.Second}
	res, err := client.Get("https://api.github.com/repos/yt-dlp/yt-dlp/releases/latest")
	if err != nil {
		return v, errors.New("couldn't check for a newer yt-dlp, are you offline?")
	}
	defer res.Body.Close()
	var release struct {
		Tag string `json:"tag_name"`
	}
	if res.StatusCode != http.StatusOK || json.NewDecoder(res.Body).Decode(&release) != nil {
		return v, fmt.Errorf("couldn't check for a newer yt-dlp (%s)", res.Status)
	}
	v.Latest = release.Tag
	v.Outdated = v.Installed < v.Latest // both are dates, like 2026.01.31
	return v, nil
}

// Update lets yt-dlp replace itself. installs from pip and the like say how to do it instead.
func Update() (string, error) {
	oneAtATime.Lock() // not while a download is using it
	defer oneAtATime.Unlock()
	out, err := run("yt-dlp", []string{"-U"})
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	return lines[len(lines)-1], err
}
