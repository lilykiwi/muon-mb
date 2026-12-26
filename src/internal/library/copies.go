package library

// some albums are on disk twice (say an opus rip and an ogg copy). muon shows the best
// one and leaves every file where it is.

import (
	"cmp"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

// squash keeps only letters and digits, so small spelling differences don't matter.
func squash(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

// isCopy: the same song at the same length, as another format, size-twin or folder.
// a same-named track beside it in the same format is probably a different version.
func isCopy(a, b File) bool {
	name := squash(a.Name())
	differ := func(x, y int) bool { return x > 0 && y > 0 && x != y }
	if name == "" || name != squash(b.Name()) || math.Abs(a.Seconds-b.Seconds) > 2 || differ(a.Disc, b.Disc) ||
		(filepath.Dir(a.Path) == filepath.Dir(b.Path) && differ(a.Track, b.Track)) {
		return false
	}
	return filepath.Dir(a.Path) != filepath.Dir(b.Path) || !strings.EqualFold(filepath.Ext(a.Path), filepath.Ext(b.Path)) || a.Size == b.Size
}

// quality is a rough score: lossless first, then bytes per second, allowing for better codecs.
func quality(f File) float64 {
	rate := float64(f.Size) / max(f.Seconds, 1)
	switch strings.ToLower(filepath.Ext(f.Path)) {
	case ".flac", ".wav", ".wv":
		return 1e9 + rate
	case ".opus":
		return rate * 1.5
	case ".ogg", ".m4a":
		return rate * 1.2
	}
	return rate
}

// mergeFolders joins folders holding the same album: same title and artist, and at least
// half of the smaller one's songs are in the bigger one.
func mergeFolders(groups map[string]*Album) {
	same := map[string][]string{}
	for key, a := range groups {
		if name := albumName(a.Files); name != "" {
			id := squash(cmp.Or(a.Files[0].AlbumArtist, a.Files[0].Artist)) + "\x00" + squash(name)
			same[id] = append(same[id], key)
		}
	}
	for _, keys := range same {
		slices.SortFunc(keys, func(p, q string) int {
			return cmp.Or(cmp.Compare(len(groups[q].Files), len(groups[p].Files)), cmp.Compare(p, q))
		})
		main := groups[keys[0]]
		for _, key := range keys[1:] {
			other, shared := groups[key], 0
			for _, f := range other.Files {
				if slices.ContainsFunc(main.Files, func(m File) bool { return isCopy(m, f) }) {
					shared++
				}
			}
			if shared*2 >= len(other.Files) {
				main.Files = append(main.Files, other.Files...)
				delete(groups, key)
			}
		}
	}
}

// dropCopies keeps the best file of each song and remembers the rest.
func (a *Album) dropCopies() {
	slices.SortStableFunc(a.Files, func(p, q File) int { return cmp.Compare(quality(q), quality(p)) })
	kept := []File{}
	for _, f := range a.Files {
		i := slices.IndexFunc(kept, func(k File) bool { return isCopy(k, f) })
		if i < 0 {
			kept = append(kept, f)
			continue
		}
		if a.Copies == nil {
			a.Copies = map[string][]File{}
		}
		a.Copies[kept[i].Path] = append(a.Copies[kept[i].Path], f)
	}
	a.Files = kept
	// the album lives where the shown files are
	under := func(f File) bool { return strings.HasPrefix(f.Path, a.Folder+string(filepath.Separator)) }
	if a.Folder != "." && !slices.ContainsFunc(kept, under) {
		a.Folder = filepath.Dir(kept[0].Path)
	}
}
