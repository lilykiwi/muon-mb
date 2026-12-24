// Package stats keeps play time, ratings and hearts safe in a synced folder.
package stats

// Track is what muon remembers about one song. tauon finds songs by
// artist, title and file name, so muon does too.
type Track struct {
	Artist   string `json:"artist"`
	Title    string `json:"title"`
	Filename string `json:"filename"`

	TauonPlaytime float64 `json:"tauon_playtime"`          // seconds, copied from tauon
	MuonPlaytime  float64 `json:"muon_playtime,omitempty"` // seconds, for later
	Rating        int     `json:"rating,omitempty"`        // 0 to 10, 0 is unrated
	Loved         bool    `json:"loved,omitempty"`
	LovedAt       float64 `json:"loved_at,omitempty"` // unix seconds, also set on un-love
	Hated         bool    `json:"hated,omitempty"`
	HatedAt       float64 `json:"hated_at,omitempty"`
}

type key struct{ artist, title, filename string }

// Data is everything in one snapshot.
type Data struct {
	Tracks map[key]Track
	Albums map[string]int // "artist:album" to rating
}

func newData() Data {
	return Data{Tracks: map[key]Track{}, Albums: map[string]int{}}
}

// add merges one track in. nothing is ever removed or lowered.
func (d Data) add(in Track) {
	k := key{in.Artist, in.Title, in.Filename}
	old, found := d.Tracks[k]
	if !found {
		d.Tracks[k] = in
		return
	}
	old.TauonPlaytime = max(old.TauonPlaytime, in.TauonPlaytime)
	old.MuonPlaytime = max(old.MuonPlaytime, in.MuonPlaytime)
	if in.Rating != 0 {
		old.Rating = in.Rating
	}
	// the newest click wins, including an un-love
	if in.LovedAt >= old.LovedAt {
		old.Loved, old.LovedAt = in.Loved, in.LovedAt
	}
	if in.HatedAt >= old.HatedAt {
		old.Hated, old.HatedAt = in.Hated, in.HatedAt
	}
	d.Tracks[k] = old
}

// Merge lays newer on top of d.
func (d Data) Merge(newer Data) {
	for _, t := range newer.Tracks {
		d.add(t)
	}
	for name, rating := range newer.Albums {
		if rating != 0 || d.Albums[name] == 0 {
			d.Albums[name] = rating
		}
	}
}

// Counts is for checking an import against its source.
func (d Data) Counts() (tracks, loved, rated int) {
	for _, t := range d.Tracks {
		if t.Loved {
			loved++
		}
		if t.Rating != 0 {
			rated++
		}
	}
	return len(d.Tracks), loved, rated
}

// Find looks a song up the way tauon does.
func (d Data) Find(artist, title, filename string) (Track, bool) {
	t, ok := d.Tracks[key{artist, title, filename}]
	return t, ok
}
