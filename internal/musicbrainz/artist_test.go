package musicbrainz

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWorksAreGrouped(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/release-group" {
			w.Write([]byte(`{"release-group-count":3,"release-groups":[
				{"id":"s","title":"One","primary-type":"Single","first-release-date":"2008-01-01","artist-credit":[{"artist":{"id":"me","name":"Me"}}]},
				{"id":"c","title":"Both","primary-type":"Single","artist-credit":[{"artist":{"id":"me","name":"Me"}},{"artist":{"id":"u","name":"You"}}]},
				{"id":"a","title":"Big","primary-type":"Album","artist-credit":[{"artist":{"id":"me","name":"Me"}}]}]}`))
			return
		}
		w.Write([]byte(`{"releases":[{"release-group":{"id":"g","title":"Mix","primary-type":"Album","artist-credit":[{"artist":{"id":"v","name":"Various"}}]}},{"release-group":{"id":"a","title":"Big"}}]}`))
	}))
	defer server.Close()
	got, err := (&Client{Base: server.URL}).Works("me")
	if err != nil || len(got) != 4 || got[0].Group != "Albums" || got[1].Year != "2008" || got[2].With != "You" || got[3].Group != "Appears on" {
		t.Fatalf("%+v %v", got, err)
	}
}
