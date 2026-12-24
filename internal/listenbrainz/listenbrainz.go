// Package listenbrainz asks ListenBrainz who sounds like an artist. no account needed.
package listenbrainz

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"sync"
	"time"
)

// Artist is someone ListenBrainz puts next to the one you asked about.
type Artist struct {
	ID      string `json:"id"` // MusicBrainz id
	Name    string `json:"name"`
	Listens int    `json:"listens"`
}

// Client asks at most once a second, as ListenBrainz wants.
type Client struct {
	Base  string
	Gap   time.Duration
	mu    sync.Mutex
	last  time.Time
	httpc http.Client
}

// New makes the real client.
func New() *Client {
	return &Client{Base: "https://api.listenbrainz.org/1", Gap: 1100 * time.Millisecond, httpc: http.Client{Timeout: 20 * time.Second}}
}

// no personal details in here
const userAgent = "muon-music-player/0.1 (personal desktop player)"

// Similar lists artists like this one, most listened first. needs no token.
func (c *Client) Similar(mbid string) ([]Artist, error) {
	query := url.Values{
		"mode": {"easy"}, "max_similar_artists": {"20"}, "max_recordings_per_artist": {"3"},
		"pop_begin": {"0"}, "pop_end": {"100"},
	}
	// keyed by artist id, in no useful order
	var found map[string][]struct {
		Name  string `json:"similar_artist_name"`
		Count int    `json:"total_listen_count"`
	}
	if err := c.get("/lb-radio/artist/"+url.PathEscape(mbid), query, &found); err != nil {
		return nil, err
	}
	out := []Artist{}
	for id, tracks := range found {
		if id == mbid || len(tracks) == 0 {
			continue
		}
		a := Artist{ID: id, Name: tracks[0].Name}
		for _, t := range tracks {
			a.Listens += t.Count
		}
		out = append(out, a)
	}
	slices.SortFunc(out, func(a, b Artist) int {
		return cmp.Or(cmp.Compare(b.Listens, a.Listens), cmp.Compare(a.Name, b.Name))
	})
	return out, nil
}

func (c *Client) get(path string, query url.Values, out any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for try := 1; ; try++ {
		time.Sleep(time.Until(c.last.Add(c.Gap)))
		req, err := http.NewRequest("GET", c.Base+path+"?"+query.Encode(), nil)
		if err != nil {
			return err
		}
		req.Header.Set("User-Agent", userAgent)
		res, err := c.httpc.Do(req)
		c.last = time.Now()
		if err != nil {
			return fmt.Errorf("couldn't reach ListenBrainz, are you offline? (%w)", err)
		}
		if res.StatusCode == http.StatusTooManyRequests && try < 3 {
			res.Body.Close()
			wait, _ := strconv.Atoi(res.Header.Get("X-RateLimit-Reset-In"))
			time.Sleep(time.Duration(min(wait, 15)) * time.Second)
			continue
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK {
			return fmt.Errorf("ListenBrainz didn't answer properly, try again in a bit (%s)", res.Status)
		}
		return json.NewDecoder(res.Body).Decode(out)
	}
}
