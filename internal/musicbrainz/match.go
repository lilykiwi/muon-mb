package musicbrainz

import (
	"cmp"
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

var bracketed = regexp.MustCompile(`\s*[(\[][^)\]]*[)\]]`)

// key boils a title down for comparing. titles that are only symbols keep them,
// and the different crosses count as one (Justice's album is spelled several ways).
func key(s string) string {
	s = strings.NewReplacer("✝", "†", "✞", "†", "✟", "†", "’", "'").Replace(strings.ToLower(s))
	out := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return -1
	}, s)
	return cmp.Or(out, strings.TrimSpace(s))
}

// Same says whether two titles or names are the same one.
func Same(a, b string) bool { return key(a) == key(b) }

// Local is a file that may be one of a release's tracks.
type Local struct {
	Name    string
	Number  int
	Seconds float64
}

// Match returns, for every release track, the index of the local file that is it, or -1.
func Match(tracks []Track, files []Local) []int {
	got := make([]int, len(tracks))
	used := make([]bool, len(files))
	for i := range got {
		got[i] = -1
	}
	pass := func(same func(Track, Local) bool) {
		for i, t := range tracks {
			if got[i] >= 0 {
				continue
			}
			best := -1
			for j, f := range files {
				if !used[j] && same(t, f) && (best < 0 || math.Abs(f.Seconds-t.Seconds) < math.Abs(files[best].Seconds-t.Seconds)) {
					best = j
				}
			}
			if best >= 0 {
				got[i], used[best] = best, true
			}
		}
	}
	loose := func(s string) string { return key(bracketed.ReplaceAllString(s, "")) }
	pass(func(t Track, f Local) bool { return key(t.Title) == key(f.Name) })
	pass(func(t Track, f Local) bool { return loose(t.Title) != "" && loose(t.Title) == loose(f.Name) })
	// same place on the album and about the same length
	pass(func(t Track, f Local) bool { return f.Number == t.Number && math.Abs(f.Seconds-t.Seconds) <= 4 })
	return got
}

// Rank puts the likeliest editions first: room for every local file, official, the usual
// track count (bonus editions are rarer), then the earliest.
func Rank(list []Release, local int) []Release {
	usual := map[int]int{}
	for _, r := range list {
		usual[r.Count]++
	}
	score := func(r Release) []int {
		s := []int{0, 0, -usual[r.Count]}
		if r.Count < local {
			s[0] = 1
		}
		if r.Status != "Official" {
			s[1] = 1
		}
		return s
	}
	out := slices.Clone(list)
	slices.SortStableFunc(out, func(a, b Release) int {
		return cmp.Or(slices.Compare(score(a), score(b)), cmp.Compare(cmp.Or(a.Date, "9999"), cmp.Or(b.Date, "9999")))
	})
	return out
}

// Choices trims a long list to one of each kind: track count, note and title.
func Choices(ranked []Release) []Release {
	seen := map[[2]string]map[int]bool{}
	out := []Release{}
	for _, r := range ranked {
		k := [2]string{key(r.Title), strings.ToLower(r.Note)}
		if seen[k][r.Count] {
			continue
		}
		if seen[k] == nil {
			seen[k] = map[int]bool{}
		}
		seen[k][r.Count] = true
		out = append(out, r)
	}
	return out[:min(len(out), 12)]
}
