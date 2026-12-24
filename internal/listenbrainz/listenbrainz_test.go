package listenbrainz

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSimilar(t *testing.T) {
	tries := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if tries++; tries == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		if r.URL.Path != "/lb-radio/artist/me" || r.URL.Query().Get("mode") != "easy" {
			t.Error("asked for", r.URL)
		}
		io.WriteString(w, `{
			"me": [{"similar_artist_name": "Me", "total_listen_count": 9}],
			"a": [{"similar_artist_name": "Quiet", "total_listen_count": 1}],
			"b": [{"similar_artist_name": "Loud", "total_listen_count": 2}, {"similar_artist_name": "Loud", "total_listen_count": 3}]
		}`)
	}))
	defer srv.Close()
	c := New()
	c.Base, c.Gap = srv.URL, 0
	got, err := c.Similar("me")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != (Artist{"b", "Loud", 5}) || got[1].Name != "Quiet" {
		t.Fatalf("got %+v", got)
	}
}
