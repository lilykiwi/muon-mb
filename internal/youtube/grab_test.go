package youtube

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func sound(t *testing.T, path string) {
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "sine=duration=1", "-metadata", "title=The Whole Video", path).Run(); err != nil {
		t.Skip("no ffmpeg: ", err)
	}
}

func TestCollectChapters(t *testing.T) {
	temp, root := t.TempDir(), t.TempDir()
	sound(t, filepath.Join(temp, "_whole", "Various", "Mix.opus"))
	sound(t, filepath.Join(temp, "Mix", "01 - Intro.opus"))
	sound(t, filepath.Join(temp, "Mix", "02 - A_B.opus"))
	os.WriteFile(filepath.Join(temp, "_whole", "Various", "Mix.info.json"), []byte(`{"chapters":[{"title":"Intro"},{"title":"A/B"}]}`), 0o644)
	os.WriteFile(filepath.Join(temp, "_whole", "Various", "Mix.jpg"), []byte("picture"), 0o644)
	added, kept, err := collect(temp, root, Options{Chapters: true, Artist: "Someone"})
	if _, err := os.Stat(filepath.Join(root, "Mix", "cover.jpg")); err != nil {
		t.Fatal("no cover: ", err)
	}
	if err != nil || added != 2 || kept != 0 {
		t.Fatal(added, kept, err)
	}
	if _, err := os.Stat(filepath.Join(root, "Various")); err == nil {
		t.Fatal("the unsplit video was kept")
	}
	out, _ := exec.Command("ffprobe", "-v", "error", "-show_entries", "stream_tags=title,artist,album,track", "-of", "csv=p=0:nk=0", filepath.Join(root, "Mix", "02 - A_B.opus")).Output()
	for _, want := range []string{"title=A/B", "artist=Someone", "album=Mix", "track=2"} {
		if !containsLine(string(out), want) {
			t.Fatalf("missing %s in %s", want, out)
		}
	}
}

func containsLine(s, want string) bool { return strings.Contains(s, want) }

// the real split, with chapters handed to yt-dlp since a plain file link has none
func TestSplitChapters(t *testing.T) {
	if _, err := exec.LookPath("yt-dlp"); err != nil {
		t.Skip("no yt-dlp")
	}
	from, temp, root := t.TempDir(), t.TempDir(), t.TempDir()
	sound(t, filepath.Join(from, "long.wav"))
	server := httptest.NewServer(http.FileServer(http.Dir(from)))
	defer server.Close()
	info := filepath.Join(from, "in.json")
	os.WriteFile(info, []byte(`{"id":"x","title":"Big OST","uploader":"Up","ext":"wav","url":"`+server.URL+`/long.wav","extractor":"generic","extractor_key":"Generic","webpage_url":"`+server.URL+`/long.wav","chapters":[{"title":"One: Start","start_time":0,"end_time":0.5},{"title":"Two","start_time":0.5,"end_time":1}]}`), 0o644)
	o := Options{Chapters: true, Artist: "Someone"}
	args := grabArgs("", temp, o)
	args = append(args[:len(args)-2], "--load-info-json", info)
	if out, err := exec.Command("yt-dlp", args...).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	added, _, err := collect(temp, root, o)
	files, _ := filepath.Glob(filepath.Join(root, "Big OST", "*.opus"))
	if err != nil || added != 2 || len(files) != 2 {
		t.Fatal(added, files, err)
	}
	out, _ := exec.Command("ffprobe", "-v", "error", "-show_entries", "stream_tags=title,artist,album,track:format=duration", "-of", "default=nw=1", files[0]).Output()
	t.Log(files, string(out))
	for _, want := range []string{"title=One: Start", "artist=Someone", "album=Big OST", "track=1"} {
		if !containsLine(string(out), want) {
			t.Fatalf("missing %s in %s", want, out)
		}
	}
}

// the real command, fed from a local web server instead of youtube
func TestGrabFromLocalServer(t *testing.T) {
	if _, err := exec.LookPath("yt-dlp"); err != nil {
		t.Skip("no yt-dlp")
	}
	from, root := t.TempDir(), t.TempDir()
	sound(t, filepath.Join(from, "song.wav"))
	server := httptest.NewServer(http.FileServer(http.Dir(from)))
	defer server.Close()
	for _, o := range []Options{{Album: "100% Test"}, {Chapters: true, Album: "No Chapters"}} {
		lines := 0
		added, _, err := Grab(server.URL+"/song.wav", root, o, func(string) { lines++ })
		if err != nil || added != 1 || lines == 0 {
			t.Fatal(o, added, lines, err)
		}
	}
	for _, want := range []string{"100% Test/song.opus", "No Chapters/song.opus"} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(want))); err != nil {
			t.Fatal(err)
		}
	}
	out, _ := exec.Command("ffprobe", "-v", "error", "-show_entries", "stream_tags=album", "-of", "default=nw=1", filepath.Join(root, "100% Test", "song.opus")).Output()
	if !containsLine(string(out), "album=100% Test") {
		t.Fatalf("album tag: %s", out)
	}
}
