package musicbrainz

import (
	"cmp"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// Artist is someone MusicBrainz knows by a name.
type Artist struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Note string `json:"note"` // tells same-named artists apart
}

// Work is one release group they're on.
type Work struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Year  string `json:"year"`
	Group string `json:"group"`          // the heading it goes under
	With  string `json:"with,omitempty"` // who else is credited
}

type credit []struct {
	Name, JoinPhrase string
	Artist           struct{ ID, Name string }
}

type apiGroup struct {
	ID, Title string
	Primary   string   `json:"primary-type"`
	Secondary []string `json:"secondary-types"`
	First     string   `json:"first-release-date"`
	Credit    credit   `json:"artist-credit"`
}

// Artists finds who goes by a name, exact matches first.
func (c *Client) Artists(name string) ([]Artist, error) {
	var found struct {
		Artists []struct{ ID, Name, Disambiguation, Country string }
	}
	if err := c.get("/artist/", url.Values{"query": {"artist:" + quoted(name)}, "limit": {"8"}}, &found); err != nil {
		return nil, err
	}
	out := []Artist{}
	for _, a := range found.Artists {
		out = append(out, Artist{a.ID, a.Name, cmp.Or(a.Disambiguation, a.Country)})
	}
	slices.SortStableFunc(out, func(a, b Artist) int {
		return cmp.Compare(boolRank(Same(b.Name, name)), boolRank(Same(a.Name, name)))
	})
	if len(out) == 0 {
		return nil, ErrNoMatch
	}
	return out, nil
}

func boolRank(b bool) int {
	if b {
		return 1
	}
	return 0
}

// who else is on it, and which heading it belongs under
func (g apiGroup) work(artist string, appearsOn bool) Work {
	others := []string{}
	for _, c := range g.Credit {
		if c.Artist.ID != artist {
			others = append(others, cmp.Or(c.Name, c.Artist.Name))
		}
	}
	w := Work{ID: g.ID, Title: g.Title, Year: g.First[:min(4, len(g.First))], With: strings.Join(others, ", ")}
	switch {
	case appearsOn:
		w.Group = "Appears on"
	case len(g.Secondary) > 0:
		w.Group = "Live, remixes and compilations"
	case len(others) > 0:
		w.Group = "Collabs"
	case g.Primary == "Album":
		w.Group = "Albums"
	case g.Primary == "EP":
		w.Group = "EPs"
	case g.Primary == "Single":
		w.Group = "Singles"
	default:
		w.Group = "Other"
	}
	return w
}

// Groups is the order headings are shown in.
var Groups = []string{"Albums", "EPs", "Singles", "Collabs", "Live, remixes and compilations", "Other", "Appears on"}

// Works is everything by an artist, then other people's releases they turn up on.
func (c *Client) Works(artist string) ([]Work, error) {
	out, seen := []Work{}, map[string]bool{}
	add := func(g apiGroup, appearsOn bool) {
		if g.ID != "" && !seen[g.ID] {
			seen[g.ID] = true
			out = append(out, g.work(artist, appearsOn))
		}
	}
	for offset := 0; offset < 500; offset += 100 {
		var page struct {
			Count  int        `json:"release-group-count"`
			Groups []apiGroup `json:"release-groups"`
		}
		query := url.Values{"artist": {artist}, "inc": {"artist-credits"}, "limit": {"100"}, "offset": {strconv.Itoa(offset)}}
		if err := c.get("/release-group", query, &page); err != nil {
			return nil, err
		}
		for _, g := range page.Groups {
			add(g, false)
		}
		if offset+100 >= page.Count {
			break
		}
	}
	// guest spots: releases with a track of theirs. one page is plenty to browse
	var guest struct {
		Releases []struct {
			Group apiGroup `json:"release-group"`
		}
	}
	query := url.Values{"track_artist": {artist}, "inc": {"release-groups+artist-credits"}, "limit": {"100"}}
	if err := c.get("/release", query, &guest); err != nil {
		return nil, err
	}
	for _, r := range guest.Releases {
		add(r.Group, true)
	}
	slices.SortStableFunc(out, func(a, b Work) int {
		return cmp.Or(cmp.Compare(slices.Index(Groups, a.Group), slices.Index(Groups, b.Group)), cmp.Compare(b.Year, a.Year))
	})
	return out, nil
}
