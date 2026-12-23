package stats

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"
)

const (
	version    = 1
	stamp      = "20060102T150405.000000000Z" // sorts by name = sorts by time
	keepNewest = 20
	keepDays   = 30
	mergeLast  = 5
)

// only files that look exactly like this are ever read or pruned
var snapshotName = regexp.MustCompile(`^stats-\d{8}T\d{6}\.\d{9}Z\.json$`)

type file struct {
	Version int            `json:"version"`
	Tracks  []Track        `json:"tracks"`
	Albums  map[string]int `json:"albums"`
}

// encode gives the same bytes for the same data, so changes are easy to spot.
func encode(d Data) ([]byte, error) {
	f := file{Version: version, Tracks: []Track{}, Albums: d.Albums}
	for _, t := range d.Tracks {
		f.Tracks = append(f.Tracks, t)
	}
	slices.SortFunc(f.Tracks, func(a, b Track) int {
		return cmp.Or(cmp.Compare(a.Artist, b.Artist), cmp.Compare(a.Title, b.Title), cmp.Compare(a.Filename, b.Filename))
	})
	return json.MarshalIndent(f, "", " ")
}

// snapshots lists snapshot file names, oldest first.
func snapshots(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && snapshotName.MatchString(e.Name()) {
			names = append(names, e.Name())
		}
	}
	return names, err // ReadDir already sorts by name
}

// Load reads the newest good snapshots, skipping broken ones. it merges a few
// so an older copy that syncs in late (say after a reinstall) isn't ignored.
// latest is the newest good one as bytes, nil if there are none yet.
func Load(dir string) (data Data, latest []byte, err error) {
	data = newData()
	names, err := snapshots(dir)
	if err != nil || len(names) == 0 {
		return data, nil, err
	}

	var good []Data
	for i := len(names) - 1; i >= 0 && len(good) < mergeLast; i-- {
		raw, err := os.ReadFile(filepath.Join(dir, names[i]))
		var f file
		if err != nil || json.Unmarshal(raw, &f) != nil || f.Version < 1 {
			continue
		}
		if f.Version > version { // don't write over the top of a newer muon
			return data, nil, fmt.Errorf("%s is from a newer muon", names[i])
		}
		one := newData()
		for _, t := range f.Tracks {
			one.add(t)
		}
		for name, rating := range f.Albums {
			one.Albums[name] = rating
		}
		if latest == nil {
			latest = raw
		}
		good = append(good, one)
	}
	if len(good) == 0 {
		return data, nil, fmt.Errorf("none of the snapshots in %s can be read", dir)
	}
	for i := len(good) - 1; i >= 0; i-- { // oldest first
		data.Merge(good[i])
	}
	return data, latest, nil
}

// save writes a brand new snapshot: temp file, flush to disk, then rename.
// it never touches an existing one.
func save(dir string, raw []byte, now time.Time) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "writing-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // does nothing once renamed

	_, err = tmp.Write(raw)
	err = cmp.Or(err, tmp.Sync())
	err = cmp.Or(err, tmp.Close())
	if err != nil {
		return err
	}

	// the new name must be newer than every name already there
	names, err := snapshots(dir)
	if err != nil {
		return err
	}
	t := now.UTC()
	name := "stats-" + t.Format(stamp) + ".json"
	if len(names) > 0 && name <= names[len(names)-1] {
		last := names[len(names)-1]
		lastTime, err := time.Parse("stats-"+stamp+".json", last)
		if err != nil {
			return err
		}
		name = "stats-" + lastTime.Add(time.Nanosecond).Format(stamp) + ".json"
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, name))
}

// prune keeps the newest 20, the last one of each day for 30 days, and the
// last one of each month forever.
func prune(dir string, now time.Time) error {
	names, err := snapshots(dir)
	if err != nil {
		return err
	}
	recent := "stats-" + now.UTC().AddDate(0, 0, -keepDays).Format(stamp)
	seen := map[string]bool{}
	for i := len(names) - 1; i >= 0; i-- { // newest first
		name := names[i]
		day, month := name[:len("stats-20060102")], name[:len("stats-200601")]
		keep := len(names)-i <= keepNewest || !seen[month] || (name >= recent && !seen[day])
		seen[day], seen[month] = true, true
		if !keep {
			if err := os.Remove(filepath.Join(dir, name)); err != nil {
				return err
			}
		}
	}
	return nil
}
