package youtube

// youtube sometimes asks muon to prove it isn't a bot. if you switch it on, that one request
// is tried again signed in with your browser's cookies. off unless you say so, because google
// can ban the account. muon never reads, copies or shows the cookies, yt-dlp does the reading.

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
)

// Browser is one muon found on this computer.
type Browser struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Warn string `json:"warn"` // why it may not work
	dir  string
}

// firefox and its forks keep a profiles.ini, the chromium ones yt-dlp knows by name
type known struct {
	id, name string
	fox      bool
	config   []string // under %APPDATA% or ~/Library/Application Support or ~/.config
	local    string   // under %LOCALAPPDATA%
	home     string   // under ~, linux forks
}

var browsers = []known{
	{id: "firefox", name: "Firefox", fox: true, config: []string{"Mozilla/Firefox", "Firefox"}, home: ".mozilla/firefox"},
	{id: "waterfox", name: "Waterfox", fox: true, config: []string{"Waterfox"}, home: ".waterfox"},
	{id: "librewolf", name: "LibreWolf", fox: true, config: []string{"librewolf"}, home: ".librewolf"},
	{id: "floorp", name: "Floorp", fox: true, config: []string{"Floorp"}, home: ".floorp"},
	{id: "zen", name: "Zen", fox: true, config: []string{"zen"}, home: ".zen"},
	{id: "chrome", name: "Chrome", config: []string{"Google/Chrome", "google-chrome"}, local: "Google/Chrome/User Data"},
	{id: "edge", name: "Edge", config: []string{"Microsoft Edge", "microsoft-edge"}, local: "Microsoft/Edge/User Data"},
	{id: "brave", name: "Brave", config: []string{"BraveSoftware/Brave-Browser"}, local: "BraveSoftware/Brave-Browser/User Data"},
	{id: "vivaldi", name: "Vivaldi", config: []string{"Vivaldi", "vivaldi"}, local: "Vivaldi/User Data"},
	{id: "opera", name: "Opera", config: []string{"Opera Software/Opera Stable", "com.operasoftware.Opera", "opera"}},
	{id: "chromium", name: "Chromium", config: []string{"Chromium", "chromium"}, local: "Chromium/User Data"},
}

// Browsers lists the ones installed here, the reliable (firefox) ones first.
func Browsers() []Browser {
	config, _ := os.UserConfigDir()
	home, _ := os.UserHomeDir()
	found := []Browser{}
	for _, k := range browsers {
		var dirs []string
		for _, d := range k.config {
			dirs = append(dirs, filepath.Join(config, d))
		}
		if local := os.Getenv("LOCALAPPDATA"); local != "" && k.local != "" {
			dirs = append(dirs, filepath.Join(local, k.local))
		}
		if runtime.GOOS == "linux" && k.home != "" {
			dirs = append(dirs, filepath.Join(home, k.home))
		}
		for _, dir := range dirs {
			look := dir
			if k.fox {
				look = filepath.Join(dir, "profiles.ini")
			}
			if _, err := os.Stat(look); err != nil {
				continue
			}
			b := Browser{ID: k.id, Name: k.name, dir: dir}
			if !k.fox && runtime.GOOS == "windows" {
				b.Warn = "Windows locks this browser's cookies, so signing in often fails. A Firefox based browser works better."
			}
			found = append(found, b)
			break
		}
	}
	return found
}

var signIn atomic.Value // the browser to use, "" is off

// SetCookies switches the signed in retry on (a browser's ID) or off ("").
func SetCookies(browser string) { signIn.Store(browser) }

// foxProfile is the one the browser opens: the install default in profiles.ini,
// else the profile marked default, else the only one.
func foxProfile(dir string) (string, error) {
	data, err := os.ReadFile(filepath.Join(dir, "profiles.ini"))
	if err != nil {
		return "", errors.New("muon can't find your browser profile")
	}
	var section, path, install, marked string
	var all []string
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		key, value, _ := strings.Cut(line, "=")
		switch {
		case strings.HasPrefix(line, "["):
			section, path = line, ""
		case strings.HasPrefix(section, "[Install") && key == "Default":
			install = value
		case strings.HasPrefix(section, "[Profile") && key == "Path":
			path = value
			all = append(all, value)
		case strings.HasPrefix(section, "[Profile") && line == "Default=1":
			marked = path
		}
	}
	pick := install
	if pick == "" {
		pick = marked
	}
	if pick == "" && len(all) == 1 {
		pick = all[0]
	}
	if pick == "" {
		return "", errors.New("muon can't tell which browser profile you use")
	}
	if !filepath.IsAbs(pick) {
		pick = filepath.Join(dir, filepath.FromSlash(pick))
	}
	return pick, nil
}

// cookiesFrom is what yt-dlp's --cookies-from-browser wants for a browser.
func cookiesFrom(id string) (string, error) {
	for _, b := range Browsers() {
		if b.ID != id {
			continue
		}
		for _, k := range browsers {
			if k.id == id && !k.fox {
				return id, nil
			}
		}
		profile, err := foxProfile(b.dir)
		return "firefox:" + profile, err // forks are read the firefox way
	}
	return "", errors.New("muon can't find that browser, pick another in Settings")
}

// signedIn runs yt-dlp as usual, and only if youtube blocks that, once more with the cookies.
func signedIn(args []string, run func(args []string) error) error {
	err := run(args)
	browser, _ := signIn.Load().(string)
	if err != ErrBlocked || browser == "" {
		return err
	}
	from, err := cookiesFrom(browser)
	if err != nil {
		return err
	}
	extra := []string{"--cookies-from-browser", from, "--sleep-requests", "0.75"}
	return run(append(extra, slices.Clone(args)...))
}
