package youtube

// youtube sometimes asks muon to prove it isn't a bot. if you switch it on, that one request
// is tried again signed in with your waterfox cookies. off unless you say so, because google
// can ban the account. muon never reads, copies or shows the cookies, yt-dlp does the reading.

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
)

var useCookies atomic.Bool

// SetCookies switches the signed in retry on or off.
func SetCookies(on bool) { useCookies.Store(on) }

// waterfoxProfile is the one waterfox opens: the install default in profiles.ini.
func waterfoxProfile(dir string) (string, error) {
	data, err := os.ReadFile(filepath.Join(dir, "profiles.ini"))
	if err != nil {
		return "", errors.New("muon can't find your Waterfox profile")
	}
	install := false
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			install = strings.HasPrefix(line, "[Install")
		} else if path, ok := strings.CutPrefix(line, "Default="); ok && install {
			if !filepath.IsAbs(path) {
				path = filepath.Join(dir, filepath.FromSlash(path))
			}
			return path, nil
		}
	}
	return "", errors.New("muon can't tell which Waterfox profile you use")
}

// signedIn runs yt-dlp as usual, and only if youtube blocks that, once more with the cookies.
func signedIn(args []string, run func(args []string) error) error {
	err := run(args)
	if err != ErrBlocked || !useCookies.Load() {
		return err
	}
	profile, err := waterfoxProfile(filepath.Join(os.Getenv("APPDATA"), "Waterfox"))
	if err != nil {
		return err
	}
	extra := []string{"--cookies-from-browser", "firefox:" + profile, "--sleep-requests", "0.75"}
	return run(append(extra, slices.Clone(args)...))
}
