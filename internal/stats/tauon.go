package stats

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

const starClass = "tauon.t_modules.t_extra.StarRecord"

// TauonDir is where tauon keeps its data. muon only ever reads from it.
func TauonDir() (string, error) {
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		return "", errors.New("LOCALAPPDATA is not set, can't find tauon")
	}
	return filepath.Join(local, "TauonMusicBox"), nil
}

// ReadTauon loads star.p and album-star.p. os.ReadFile opens read-only and
// closes straight away, so tauon can keep saving.
func ReadTauon(dir string) (Data, error) {
	data := newData()

	stars, err := readDict(filepath.Join(dir, "star.p"))
	if err != nil {
		return data, err
	}
	for k, v := range stars {
		key, ok := k.([3]any)
		rec, ok2 := v.(*object)
		if !ok || !ok2 || rec.class != starClass {
			return data, errors.New("star.p: not the layout muon knows")
		}
		var t Track
		if t.Artist, ok = key[0].(string); !ok {
			return data, errors.New("star.p: artist is not text")
		}
		if t.Title, ok = key[1].(string); !ok {
			return data, errors.New("star.p: title is not text")
		}
		if t.Filename, ok = key[2].(string); !ok {
			return data, errors.New("star.p: filename is not text")
		}
		// a missing field is just zero
		t.TauonPlaytime, _ = rec.state["playtime"].(float64)
		rating, _ := rec.state["rating"].(float64)
		t.Rating = int(rating)
		t.Loved, _ = rec.state["loved"].(bool)
		t.LovedAt, _ = rec.state["loved_timestamp"].(float64)
		t.Hated, _ = rec.state["hated"].(bool)
		t.HatedAt, _ = rec.state["hated_timestamp"].(float64)
		data.add(t)
	}

	albums, err := readDict(filepath.Join(dir, "album-star.p"))
	if errors.Is(err, fs.ErrNotExist) { // only exists once you've rated an album
		return data, nil
	} else if err != nil {
		return data, err
	}
	for k, v := range albums {
		name, ok := k.(string)
		rating, ok2 := v.(float64)
		if !ok || !ok2 {
			return data, errors.New("album-star.p: not the layout muon knows")
		}
		data.Albums[name] = int(rating)
	}
	return data, nil
}

func readDict(path string) (map[any]any, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	v, err := unpickle(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	dict, ok := v.(map[any]any)
	if !ok {
		return nil, fmt.Errorf("%s: not a dictionary", filepath.Base(path))
	}
	return dict, nil
}
