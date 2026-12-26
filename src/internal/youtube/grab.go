package youtube

// muon's version of the yt-dlp-album function in the powershell profile: same formats and
// names, for a single video, a playlist, or one long video split at its chapters.

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Link is what's behind a pasted address.
type Link struct {
	Title    string     `json:"title"`
	By       string     `json:"by"`
	Chapters bool       `json:"chapters"` // one video with chapters to split at
	Items    []LinkItem `json:"items"`    // its chapters, or a playlist's videos
}

// LinkItem is one of them.
type LinkItem struct {
	Title   string  `json:"title"`
	Seconds float64 `json:"seconds"`
}

func webAddress(url string) error {
	if !strings.HasPrefix(url, "https://") && !strings.HasPrefix(url, "http://") {
		return errors.New("that isn't a web link")
	}
	return nil
}

// Inspect reads a link without downloading anything.
func Inspect(url string) (Link, error) {
	if err := webAddress(url); err != nil {
		return Link{}, err
	}
	out, err := tool("yt-dlp", "-J", "--flat-playlist", "--no-warnings", "--", url)
	if err != nil {
		return Link{}, err
	}
	var info struct {
		Title, Channel, Uploader string
		Duration                 float64
		Chapters                 []struct {
			Title string
			Start float64 `json:"start_time"`
			End   float64 `json:"end_time"`
		}
		Entries []struct {
			Title    string
			Duration float64
		}
	}
	if err := json.Unmarshal(out, &info); err != nil {
		return Link{}, err
	}
	link := Link{Title: info.Title, By: info.Channel, Chapters: len(info.Chapters) > 0, Items: []LinkItem{}}
	if link.By == "" {
		link.By = info.Uploader
	}
	for _, c := range info.Chapters {
		link.Items = append(link.Items, LinkItem{c.Title, c.End - c.Start})
	}
	for _, e := range info.Entries {
		link.Items = append(link.Items, LinkItem{e.Title, e.Duration})
	}
	if len(link.Items) == 0 {
		link.Items = []LinkItem{{info.Title, info.Duration}}
	}
	return link, nil
}

// Options are the choices in the window. blank names mean what yt-dlp-album does.
type Options struct {
	Chapters      bool
	Album, Artist string
}

// grabArgs is the yt-dlp-album command, saving into temp.
func grabArgs(url, temp string, o Options) []string {
	folder, chapterFolder := "%(playlist_title|Various)s", "%(title)s"
	if o.Album != "" {
		folder = strings.ReplaceAll(SafeName(o.Album), "%", "%%")
		chapterFolder = folder
	}
	name := folder + "/%(playlist_index&{} - |)s%(title)s.%(ext)s"
	args := []string{"-x", "--add-metadata", "--audio-format", "opus", "--audio-quality", "0",
		"-f", "bestaudio[audio_channels<=2]/bestaudio/best", "--newline", "--no-warnings", "-P", temp}
	if o.Chapters {
		// the unsplit video goes aside, only the chapters are kept
		args = append(args, "--split-chapters", "--write-info-json", "--write-thumbnail", "--convert-thumbnails", "jpg",
			"-o", "_whole/"+name,
			"-o", "chapter:"+chapterFolder+"/%(section_number)02d - %(section_title)s.%(ext)s",
			// re-encode chapter files so they start at 0, copied ones start at -1s and tauon can't load them
			"--postprocessor-args", "SplitChapters:-c:a libopus -b:a 160k")
	} else {
		args = append(args, "--embed-thumbnail", "-o", name)
	}
	for field, value := range map[string]string{"meta_album": o.Album, "meta_artist": o.Artist} {
		if value != "" {
			// the trailing space makes yt-dlp read it as text, not as a field name
			literal := strings.NewReplacer("%", "%%", ":", `\:`).Replace(value)
			args = append(args, "--parse-metadata", literal+" :%("+field+")s ")
		}
	}
	return append(args, "--", url)
}

// Grab downloads a link into the music folder, reporting yt-dlp's lines as they come.
func Grab(url, root string, o Options, progress func(string)) (added, kept int, err error) {
	if err := webAddress(url); err != nil {
		return 0, 0, err
	}
	temp, err := os.MkdirTemp("", "muon-download-")
	if err != nil {
		return 0, 0, err
	}
	defer os.RemoveAll(temp)

	oneAtATime.Lock()
	defer oneAtATime.Unlock()
	failed := signedIn(append(slices.Clone(polite), grabArgs(url, temp, o)...), func(args []string) error {
		cmd := exec.Command("yt-dlp", args...)
		hideWindow(cmd)
		var problems strings.Builder
		cmd.Stderr = &problems
		out, err := cmd.StdoutPipe()
		if err != nil {
			return err
		}
		if err := cmd.Start(); err != nil {
			return fmt.Errorf("muon needs yt-dlp installed: %w", err)
		}
		for lines := bufio.NewScanner(out); lines.Scan(); {
			progress(lines.Text())
		}
		if cmd.Wait() != nil {
			return toolError("yt-dlp", problems.String())
		}
		return nil
	})

	// keep what did arrive, even if one video of a playlist failed
	added, kept, err = collect(temp, root, o)
	if failed != nil && (err == nil || added+kept == 0) {
		err = failed // why yt-dlp stopped matters more than "nothing was downloaded"
	}
	return added, kept, err
}

// collect moves finished audio into the music folder, never over a file that's there.
func collect(temp, root string, o Options) (added, kept int, err error) {
	var whole, chapters []string
	err = filepath.WalkDir(temp, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.EqualFold(filepath.Ext(path), ".opus") {
			return err
		}
		rel, err := filepath.Rel(temp, path)
		if strings.HasPrefix(rel, "_whole"+string(filepath.Separator)) {
			whole = append(whole, rel)
		} else {
			chapters = append(chapters, rel)
		}
		return err
	})
	if err != nil {
		return 0, 0, err
	}
	files := chapters
	if len(files) == 0 { // not split: there were no chapters
		files = whole
	}
	titles := chapterTitles(temp)
	for _, rel := range files {
		from := filepath.Join(temp, rel)
		to := filepath.Join(root, strings.TrimPrefix(rel, "_whole"+string(filepath.Separator)))
		if _, err := os.Stat(to); err == nil {
			kept++
			continue
		}
		// split files all carry the video's title, give each its own
		if o.Chapters && len(chapters) > 0 {
			if from, err = retag(from, to, o, titles); err != nil {
				return added, kept, err
			}
		}
		if err := move(from, to); err != nil {
			return added, kept, err
		}
		added++
	}
	// split files can't hold a picture, so the video's thumbnail becomes the folder's cover
	if o.Chapters && len(chapters) > 0 {
		cover := filepath.Join(root, filepath.Dir(chapters[0]), "cover.jpg")
		pictures, _ := filepath.Glob(filepath.Join(temp, "_whole", "*", "*.jpg"))
		if _, err := os.Stat(cover); err != nil && len(pictures) > 0 {
			if err := move(pictures[0], cover); err != nil {
				return added, kept, err
			}
		}
	}
	if added+kept == 0 {
		return 0, 0, errors.New("nothing was downloaded")
	}
	return added, kept, nil
}

// chapterTitles reads the real chapter names, file names have had characters swapped.
func chapterTitles(temp string) map[int]string {
	titles := map[int]string{}
	filepath.WalkDir(temp, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".info.json") {
			return nil
		}
		var info struct{ Chapters []struct{ Title string } }
		if data, err := os.ReadFile(path); err == nil && json.Unmarshal(data, &info) == nil {
			for i, c := range info.Chapters {
				titles[i+1] = c.Title
			}
		}
		return nil
	})
	return titles
}

// retag writes a chapter's own tags into a new file beside it.
func retag(from, to string, o Options, titles map[int]string) (string, error) {
	number, title, _ := strings.Cut(strings.TrimSuffix(filepath.Base(from), filepath.Ext(from)), " - ")
	n, _ := strconv.Atoi(number)
	if titles[n] != "" {
		title = titles[n]
	}
	album := o.Album
	if album == "" {
		album = filepath.Base(filepath.Dir(to))
	}
	out := from + ".tagged.opus"
	args := []string{"-v", "error", "-i", from, "-map", "0:a", "-map_chapters", "-1", "-c", "copy",
		"-metadata:s:a:0", "title=" + title, "-metadata:s:a:0", "album=" + album, "-metadata:s:a:0", "track=" + strconv.Itoa(n)}
	if o.Artist != "" {
		args = append(args, "-metadata:s:a:0", "artist="+o.Artist)
	}
	_, err := tool("ffmpeg", append(args, out)...)
	return out, err
}

// move also works when the music folder is on another drive.
func move(from, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	if os.Rename(from, to) == nil {
		return nil
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if closed := out.Close(); err == nil {
		err = closed
	}
	if err != nil {
		os.Remove(to) // ours and half made
	}
	return err
}
