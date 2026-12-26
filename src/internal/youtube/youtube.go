// Package youtube finds and downloads one song with yt-dlp, only when asked.
package youtube

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"
)

// Song is what muon is looking for.
type Song struct {
	Artist, Title, Album string
	Number               int
	Seconds              float64 // 0 when unknown
}

// Hit is one video that might be it.
type Hit struct {
	ID      string  `json:"id"`
	Title   string  `json:"title"`
	Channel string  `json:"channel"`
	Seconds float64 `json:"seconds"`
	Score   int     `json:"score"`
	Sure    bool    `json:"sure"` // good enough to download without looking

	Official bool `json:"official"` // uploaded by the artist
	Other    bool `json:"other"`    // a live take, a different mix and so on
}

// words that mean a different version, unless the song itself has them
var versions = []string{"live", "cover", "remix", "sped up", "slowed", "nightcore", "karaoke", "instrumental", "playthrough", "play through", "tutorial", "lesson", "drum cam", "teaser", "trailer", "clean", "radio edit", "mix", "8d", "reaction", "full album", "extended", "acoustic", "reverb", "1 hour"}

func squash(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

func hasWord(s, word string) bool {
	return regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(word) + `\b`).MatchString(s)
}

// officialChannel also takes the names bands use: "BEARTOOTHband", "JusticeVEVO".
func officialChannel(channel, artist string) bool {
	rest, ok := strings.CutPrefix(channel, artist)
	return ok && slices.Contains([]string{"", "band", "official", "officialband", "music", "vevo", "tv"}, rest)
}

// youtube asks for one download at a time, so every yt-dlp run takes its turn
var oneAtATime sync.Mutex

// yt-dlp's own preset for going easy on the site: pauses between requests and downloads
var polite = []string{"-t", "sleep"}

// Rank scores the videos and drops the ones that can't be the song.
func Rank(song Song, hits []Hit) []Hit {
	artist := squash(song.Artist)
	out := []Hit{}
	for _, h := range hits {
		if !strings.Contains(squash(h.Title), squash(song.Title)) {
			continue
		}
		channel := squash(strings.TrimSuffix(h.Channel, " - Topic"))
		byArtist := artist != "" && officialChannel(channel, artist)
		if !byArtist && !strings.Contains(squash(h.Title), artist) {
			continue
		}
		score, close := 0, false
		if song.Seconds > 0 && h.Seconds > 0 {
			off := math.Abs(h.Seconds - song.Seconds)
			switch {
			case off <= 5: // official videos often run a few seconds over the record
				score, close = 40, true
			case off <= 8:
				score = 20
			case off > 30:
				continue
			}
		}
		if byArtist {
			score += 30
			if strings.HasSuffix(h.Channel, " - Topic") { // the label's own upload of the record
				score += 15
			}
		}
		other := false
		for _, v := range versions {
			if hasWord(h.Title, v) && !hasWord(song.Title, v) {
				score, other = score-50, true
			}
		}
		if hasWord(h.Title, "official audio") {
			score += 10
		}
		h.Score, h.Sure = score, close && byArtist && !other
		h.Official, h.Other = byArtist, other
		out = append(out, h)
	}
	slices.SortStableFunc(out, func(a, b Hit) int { return cmp.Compare(b.Score, a.Score) })
	return out
}

// ErrBlocked is youtube asking for a sign in. trying again straight away only makes it worse.
var ErrBlocked = errors.New("YouTube wants to check you're not a bot, so it isn't letting muon download right now")

// toolError turns what a program printed into one line.
func toolError(name, printed string) error {
	if strings.Contains(printed, "Sign in to confirm") && strings.Contains(printed, "not a bot") {
		return ErrBlocked
	}
	lines := strings.Split(strings.TrimSpace(printed), "\n")
	return fmt.Errorf("%s: %s", name, lines[len(lines)-1])
}

func tool(name string, args ...string) ([]byte, error) {
	if name != "yt-dlp" {
		return run(name, args)
	}
	oneAtATime.Lock()
	defer oneAtATime.Unlock()
	var out []byte
	err := signedIn(args, func(args []string) (err error) {
		out, err = run(name, args)
		return err
	})
	return out, err
}

func run(name string, args []string) ([]byte, error) {
	cmd := exec.Command(name, args...)
	hideWindow(cmd)
	out, err := cmd.Output()
	var failed *exec.ExitError
	if errors.As(err, &failed) {
		return out, toolError(name, string(failed.Stderr))
	}
	if err != nil {
		return out, fmt.Errorf("muon needs %s installed: %w", name, err)
	}
	return out, nil
}

// Search asks YouTube, best matches first.
func Search(song Song) ([]Hit, error) {
	out, err := tool("yt-dlp", "ytsearch10:"+song.Artist+" "+song.Title, "--flat-playlist", "-J", "--no-warnings", "--sleep-requests", "0.75")
	if err != nil {
		return nil, err
	}
	var found struct {
		Entries []struct {
			ID, Title, Channel string
			Duration           float64
		}
	}
	if err := json.Unmarshal(out, &found); err != nil {
		return nil, err
	}
	hits := []Hit{}
	for _, e := range found.Entries {
		hits = append(hits, Hit{ID: e.ID, Title: e.Title, Channel: e.Channel, Seconds: e.Duration})
	}
	ranked := Rank(song, hits)
	return ranked[:min(len(ranked), 6)], nil // enough to spot one uploader across an album
}

// plain stereo only. youtube's "best" can be a surround eac3 that ffmpeg can't save as m4a
const audioFormat = "bestaudio[acodec^=opus]/bestaudio[acodec^=mp4a]"

var videoID = regexp.MustCompile(`^[\w-]{11}$`)

var unsafeName = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]`)

// SafeName takes out what Windows won't allow in a file or folder name.
func SafeName(s string) string {
	return cmp.Or(strings.Trim(unsafeName.ReplaceAllString(s, "_"), " ."), "untitled")
}

// FileName is "03 D.A.N.C.E.", without anything Windows won't take.
func FileName(song Song) string {
	return fmt.Sprintf("%02d %s", song.Number, SafeName(song.Title))
}

// Download saves the audio into folder, tagged as the song. it never replaces a file.
func Download(id string, song Song, folder string) (string, error) {
	if !videoID.MatchString(id) {
		return "", errors.New("that isn't a video id")
	}
	temp, err := os.MkdirTemp("", "muon-download-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(temp)
	// the audio as youtube has it, no re-encoding
	if _, err := tool("yt-dlp", "-t", "sleep", "-f", audioFormat, "-x", "--no-playlist", "--no-warnings",
		"-o", filepath.Join(temp, "audio.%(ext)s"), "https://www.youtube.com/watch?v="+id); err != nil {
		return "", err
	}
	got, err := filepath.Glob(filepath.Join(temp, "audio.*"))
	if err != nil || len(got) != 1 {
		return "", errors.New("yt-dlp didn't leave one audio file")
	}
	path := filepath.Join(folder, FileName(song)+filepath.Ext(got[0]))
	if _, err := os.Stat(path); err == nil {
		return "", fmt.Errorf("%s is already there", filepath.Base(path))
	}
	_, err = tool("ffmpeg", "-v", "error", "-n", "-i", got[0], "-c", "copy",
		"-metadata", "title="+song.Title, "-metadata", "artist="+song.Artist, "-metadata", "album="+song.Album,
		"-metadata", "track="+strconv.Itoa(song.Number), "-metadata", "comment=https://youtu.be/"+id, path)
	if err != nil {
		os.Remove(path) // ours, and only half made: it wasn't there a moment ago
	}
	return path, err
}
