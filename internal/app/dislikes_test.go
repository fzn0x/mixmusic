package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

// TestDislikes asks Return YouTube Dislike only while the setting is on,
// and only for a track with a YouTube video, by that video's ID alone.
func TestDislikes(t *testing.T) {
	var asked atomic.Int32
	var query atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		query.Store(r.URL.RawQuery)
		if r.URL.Query().Get("videoId") == "bbbbbbbbbbb" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(`{"dislikes":1234}`))
	}))
	defer srv.Close()
	a := newQuietApp(t, nil)
	a.dislikes.Server = srv.URL
	p := &Player{a}
	ask := func(tr media.Track) (int64, bool) {
		t.Helper()
		n, ok, err := p.Dislikes(context.Background(), tr, nil)
		if err != nil {
			t.Fatal(err)
		}
		return n, ok
	}
	yt := ytTrack("aaaaaaaaaaa")
	if _, ok := ask(yt); ok || asked.Load() != 0 {
		t.Fatalf("off: asked %d times", asked.Load())
	}
	st := a.settings.Get()
	st.ShowDislikes = true
	if err := a.settings.Set(st); err != nil {
		t.Fatal(err)
	}
	if n, ok := ask(yt); !ok || n != 1234 || query.Load() != "videoId=aaaaaaaaaaa" {
		t.Errorf("on: %d, %v, asked %v", n, ok, query.Load())
	}
	before := asked.Load()
	for name, tr := range map[string]media.Track{
		"a file":                            {ID: "file:abc", Source: media.SourceFile, Title: "Slow Tide"},
		"a server track":                    {ID: "srv:abc", Source: media.SourceServer, Title: "Teardrop"},
		"a Spotify track with no recording": {ID: "sp:teardrop", Source: media.SourceSpotify, Title: "Teardrop"},
	} {
		if _, ok := ask(tr); ok {
			t.Errorf("%s has an estimate", name)
		}
	}
	if asked.Load() != before {
		t.Errorf("asked for tracks with no video")
	}
	if _, ok := ask(ytTrack("bbbbbbbbbbb")); ok {
		t.Error("a video with no count has an estimate")
	}
}
