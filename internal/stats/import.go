package stats

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// DataDir is muon's hidden folder inside Music, so it syncs along with the songs.
// it's always in the same place, so a reinstall finds it again.
func DataDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Music", ".muon"), nil
}

// statsDir is <base>/stats, unless <base>/config.json says otherwise:
// {"stats_folder": "D:\\somewhere"}
func statsDir(base string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(base, "config.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return filepath.Join(base, "stats"), nil
	} else if err != nil {
		return "", err
	}
	var config struct {
		StatsFolder string `json:"stats_folder"`
	}
	if err := json.Unmarshal(raw, &config); err != nil {
		return "", err // don't guess, or the history would split in two
	}
	if config.StatsFolder == "" {
		return filepath.Join(base, "stats"), nil
	}
	if !filepath.IsAbs(config.StatsFolder) {
		return "", errors.New("config.json: stats_folder must be a full path")
	}
	return config.StatsFolder, nil
}

// Result says what an import did.
type Result struct {
	Folder               string
	Wrote                bool
	Tracks, Loved, Rated int
}

// Import copies tauon's stats into muon's. one way only. if anything fails
// to read, nothing is written.
func Import(tauonDir, base string) (Result, error) {
	var res Result
	dir, err := statsDir(base)
	if err != nil {
		return res, err
	}
	res.Folder = dir

	data, latest, err := Load(dir)
	if err != nil {
		return res, err
	}
	incoming, err := ReadTauon(tauonDir)
	if err != nil {
		return res, err
	}
	data.Merge(incoming)
	res.Tracks, res.Loved, res.Rated = data.Counts()

	raw, err := encode(data)
	if err != nil {
		return res, err
	}
	empty := len(data.Tracks) == 0 && len(data.Albums) == 0
	if empty || bytes.Equal(raw, latest) {
		return res, nil // nothing new
	}

	if err := os.MkdirAll(base, 0o755); err != nil {
		return res, err
	}
	hide(base)
	now := time.Now()
	if err := save(dir, raw, now); err != nil {
		return res, err
	}
	res.Wrote = true
	return res, prune(dir, now)
}
