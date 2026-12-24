// Package musicbrainz looks up an album's official tracklist, only when asked.
package musicbrainz

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// ErrNoMatch means MusicBrainz has nothing by that name.
var ErrNoMatch = errors.New("no match on MusicBrainz")

// Client asks at most once a second, as MusicBrainz wants.
type Client struct {
	Base  string        // the web service address
	Gap   time.Duration // between requests
	mu    sync.Mutex
	last  time.Time
	httpc http.Client
}

// New makes the real client.
func New() *Client {
	return &Client{Base: "https://musicbrainz.org/ws/2", Gap: 1100 * time.Millisecond, httpc: http.Client{Timeout: 20 * time.Second}}
}

// no personal details in here
const userAgent = "muon-music-player/0.1 (personal desktop player)"

func (c *Client) get(path string, query url.Values, out any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	query.Set("fmt", "json")
	for try := 1; ; try++ {
		time.Sleep(time.Until(c.last.Add(c.Gap * time.Duration(1+try/4)))) // back off when it's busy
		req, err := http.NewRequest("GET", c.Base+path+"?"+query.Encode(), nil)
		if err != nil {
			return err
		}
		req.Header.Set("User-Agent", userAgent)
		res, err := c.httpc.Do(req)
		c.last = time.Now()
		if err != nil {
			return fmt.Errorf("couldn't reach MusicBrainz, are you offline? (%w)", err)
		}
		if res.StatusCode == http.StatusServiceUnavailable && try < 12 { // their server is often full for everyone at once
			res.Body.Close()
			continue
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK {
			return fmt.Errorf("MusicBrainz is busy, try again in a bit (%s)", res.Status)
		}
		return json.NewDecoder(res.Body).Decode(out)
	}
}

// Release is one edition of an album.
type Release struct {
	ID      string  `json:"id"`
	Title   string  `json:"title"`
	Date    string  `json:"date"`
	Country string  `json:"country"`
	Note    string  `json:"note"` // "deluxe edition" and the like
	Format  string  `json:"format"`
	Status  string  `json:"status"`
	Count   int     `json:"count"`            // tracks
	Group   string  `json:"group"`            // release group: the album all editions belong to
	Tracks  []Track `json:"tracks,omitempty"` // only once fetched
}

// Track is one song on a release.
type Track struct {
	Title   string  `json:"title"`
	Disc    int     `json:"disc"`
	Number  int     `json:"number"`
	Seconds float64 `json:"seconds"`
}

type apiRelease struct {
	ID, Title, Date, Country, Status, Disambiguation string
	Group                                            struct{ ID, Title string } `json:"release-group"`
	Media                                            []struct {
		Format     string
		Position   int
		TrackCount int `json:"track-count"`
		Tracks     []struct {
			Position int
			Title    string
			Length   int
		}
	}
}

func (a apiRelease) release() Release {
	r := Release{ID: a.ID, Title: a.Title, Date: a.Date, Country: a.Country, Note: a.Disambiguation, Status: a.Status, Group: a.Group.ID}
	for _, m := range a.Media {
		if r.Format == "" {
			r.Format = m.Format
		}
		r.Count += m.TrackCount
		for _, t := range m.Tracks {
			r.Tracks = append(r.Tracks, Track{Title: t.Title, Disc: m.Position, Number: t.Position, Seconds: float64(t.Length) / 1000})
		}
	}
	return r
}

type releaseList struct{ Releases []apiRelease }

func quoted(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// Editions lists the releases of an album, each with its tracks, so switching needs no network.
func (c *Client) Editions(artist, title string) ([]Release, error) {
	query := "release:" + quoted(title)
	if artist != "" && artist != "Various artists" && artist != "Unknown artist" {
		query += " AND artist:" + quoted(artist)
	}
	var found releaseList
	if err := c.get("/release/", url.Values{"query": {query}, "limit": {"25"}}, &found); err != nil {
		return nil, err
	}
	// the search is loose: keep the right title, then list everything in that release group
	group := ""
	for _, r := range found.Releases {
		if Same(r.Title, title) {
			group = r.Group.ID
			break
		}
	}
	if group == "" {
		var err error
		if group, err = c.groupByArtist(artist, title); err != nil {
			return nil, err
		}
	}
	return c.EditionsOf(group)
}

// EditionsOf lists the releases in a release group.
func (c *Client) EditionsOf(group string) ([]Release, error) {
	var found releaseList
	if err := c.get("/release", url.Values{"release-group": {group}, "inc": {"media+recordings"}, "limit": {"100"}}, &found); err != nil {
		return nil, err
	}
	list := []Release{}
	for _, a := range found.Releases {
		r := a.release()
		r.Group = group
		if r.Count > 0 {
			list = append(list, r)
		}
	}
	if len(list) == 0 {
		return nil, ErrNoMatch
	}
	return list, nil
}

// groupByArtist covers titles that are only symbols, which the search can't find.
func (c *Client) groupByArtist(artist, title string) (string, error) {
	var artists struct{ Artists []struct{ ID, Name string } }
	if err := c.get("/artist/", url.Values{"query": {"artist:" + quoted(artist)}, "limit": {"5"}}, &artists); err != nil {
		return "", err
	}
	for _, a := range artists.Artists {
		if !Same(a.Name, artist) {
			continue
		}
		var groups struct {
			Groups []struct{ ID, Title string } `json:"release-groups"`
		}
		if err := c.get("/release-group", url.Values{"artist": {a.ID}, "limit": {"100"}}, &groups); err != nil {
			return "", err
		}
		for _, g := range groups.Groups {
			if Same(g.Title, title) {
				return g.ID, nil
			}
		}
		break
	}
	return "", ErrNoMatch
}
