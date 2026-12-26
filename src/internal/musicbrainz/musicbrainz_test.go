package musicbrainz

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMatchAndRank(t *testing.T) {
	tracks := []Track{{Title: "Genesis", Number: 1, Seconds: 234}, {Title: "Let There Be Light", Number: 2, Seconds: 295}, {Title: "D.A.N.C.E.", Number: 3, Seconds: 242}}
	got := Match(tracks, []Local{{Name: "DANCE (album version)", Seconds: 242}, {Name: "Genesis", Number: 1, Seconds: 235}})
	if fmt.Sprint(got) != "[1 -1 0]" {
		t.Fatal(got)
	}
	if !Same("✝", "†") || Same("✝", "Cross") {
		t.Fatal("symbol titles")
	}
	ranked := Rank([]Release{{ID: "deluxe", Count: 20, Status: "Official", Date: "2007"}, {ID: "late", Count: 12, Status: "Official", Date: "2008"}, {ID: "first", Count: 12, Status: "Official", Date: "2007-06"}}, 1)
	if ranked[0].ID != "first" || len(Choices(ranked)) != 2 {
		t.Fatal(ranked)
	}
}

func TestBusyServerAndSymbolTitle(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		switch {
		case calls == 1:
			w.WriteHeader(503)
		case r.URL.Path == "/release/":
			w.Write([]byte(`{"releases":[]}`))
		case r.URL.Path == "/artist/":
			w.Write([]byte(`{"artists":[{"id":"a","name":"Justice"}]}`))
		case r.URL.Path == "/release-group":
			w.Write([]byte(`{"release-groups":[{"id":"g","title":"†"}]}`))
		default:
			w.Write([]byte(`{"releases":[{"id":"r","title":"†","media":[{"track-count":12,"tracks":[{"position":1,"title":"Genesis","length":235000}]}]}]}`))
		}
	}))
	defer server.Close()
	list, err := (&Client{Base: server.URL}).Editions("Justice", "✝")
	if err != nil || len(list) != 1 || list[0].Count != 12 || list[0].Group != "g" || list[0].Tracks[0].Seconds != 235 {
		t.Fatal(list, err)
	}
}
