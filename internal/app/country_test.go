package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/fzn0x/mixmusic/builtin"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/youtube"
)

// TestYouTubeCountry has YouTube Music ask for the content of the country
// chosen, or of the computer's region while none is, or of the United
// States where YouTube has no content of that region, from the next
// request on.
func TestYouTubeCountry(t *testing.T) {
	var (
		mu sync.Mutex
		gl []string
	)
	a := dislikeApp(t, func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Context struct{ Client struct{ GL string } } `json:"context"`
		}
		body, _ := io.ReadAll(r.Body)
		json.Unmarshal(body, &payload)
		mu.Lock()
		gl = append(gl, payload.Context.Client.GL)
		mu.Unlock()
		w.Write([]byte(`{"responseContext":{}}`))
	}, func(http.ResponseWriter, *http.Request) {})
	region := "id-ID"
	was := systemRegion
	systemRegion = func() string { return region }
	t.Cleanup(func() { systemRegion = was })
	acc := &Accounts{a}
	ctx := context.Background()
	for _, c := range []struct {
		chosen, region  string
		country, system string
		changed         bool
	}{
		{"", "id-ID", "ID", "ID", true},
		{"JP", "id-ID", "JP", "ID", true},
		{"JP", "en-GB", "JP", "GB", false},
		{"", "en-GB", "GB", "GB", true},
		{"CN", "zh-CN", "US", "US", true},
	} {
		region = c.region
		s := a.settings.Get()
		s.YouTubeCountry = c.chosen
		if err := a.settings.Set(s); err != nil {
			t.Fatal(err)
		}
		if changed := a.applyCountry(a.settings.Get().Clean()); changed != c.changed {
			t.Errorf("%s in %s: changed %v", c.chosen, c.region, changed)
		}
		if country, system := acc.YouTubeCountry(); country != c.country || system != c.system {
			t.Errorf("%s in %s: country %s, the computer's %s; want %s, %s", c.chosen, c.region, country, system, c.country, c.system)
		}
		a.youtube.Charts(ctx)
	}
	mu.Lock()
	defer mu.Unlock()
	if want := []string{"ID", "JP", "JP", "GB", "US"}; !slices.Equal(gl, want) {
		t.Errorf("YouTube Music was asked for %v, want %v", gl, want)
	}
}

// TestSongsLookedForHere has the searches for what is to play name no country,
// those of an import and of a song's video too: the country set shows what it
// has, and not all that plays where the user is (#1760).
func TestSongsLookedForHere(t *testing.T) {
	var (
		mu sync.Mutex
		gl []any
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Context struct{ Client map[string]any }
		}
		json.NewDecoder(r.Body).Decode(&body)
		if strings.HasSuffix(r.URL.Path, "/search") {
			mu.Lock()
			gl = append(gl, body.Context.Client["gl"])
			mu.Unlock()
		}
		w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	dir := t.TempDir()
	a, err := New(Options{DataDir: filepath.Join(dir, "data"), CacheDir: filepath.Join(dir, "cache"), Builtin: builtin.FS, Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.youtube.BaseURL = srv.URL
	a.youtube.SetRegion("JP")
	ctx := context.Background()
	song := media.Track{ID: "yt:song", Source: media.SourceYouTube, Title: "Song", Artists: []media.Ref{{Name: "Someone"}}}
	// Two searches, of the songs and then the videos, or one way round and then
	// the other: nothing here, then in Japan.
	twice := []any{nil, "JP", nil, "JP"}
	for _, c := range []struct {
		what string
		ask  func()
		want []any
	}{
		{"a match", func() { a.matcher.Match(ctx, media.Track{ID: "sp:song", Source: media.SourceSpotify, Title: "Song"}) }, twice},
		{"an import", func() { a.importServices().Search.Search(ctx, "Song", youtube.FilterSongs) }, twice[:2]},
		// and its title alone, where neither has its video (#1892).
		{"a song's video", func() { a.youtube.VideoOf(ctx, song) }, append(slices.Clone(twice), nil, "JP")},
	} {
		mu.Lock()
		gl = nil
		mu.Unlock()
		c.ask()
		mu.Lock()
		if !slices.Equal(gl, c.want) {
			t.Errorf("%s asks for %v, not %v", c.what, gl, c.want)
		}
		mu.Unlock()
	}
}

// TestRadioWithoutVideos leaves YouTube Music's music videos out of
// radios while the settings hide them, and keeps its songs, Spotify's
// tracks and podcasts' episodes.
func TestRadioWithoutVideos(t *testing.T) {
	a := dislikeApp(t, func(http.ResponseWriter, *http.Request) {}, func(http.ResponseWriter, *http.Request) {})
	c := &Catalog{a}
	song := media.Track{ID: "yt:song", Source: media.SourceYouTube}
	video := media.Track{ID: "yt:video", Source: media.SourceYouTube, Video: true, VideoType: media.VideoOfficial}
	upload := media.Track{ID: "yt:upload", Source: media.SourceYouTube, Video: true, VideoType: media.VideoUser}
	spotify := media.Track{ID: "sp:track", Source: media.SourceSpotify}
	radio := []media.Track{song, video, upload, spotify}
	if got := c.keptOfRadio(radio); len(got) != len(radio) {
		t.Errorf("not hiding, the radio kept %v", trackIDs(got))
	}
	s := a.settings.Get()
	s.HideMusicVideos = true
	a.settings.Set(s)
	if got := trackIDs(c.keptOfRadio(radio)); !slices.Equal(got, []string{"yt:song", "sp:track"}) {
		t.Errorf("hiding music videos, the radio kept %v", got)
	}
	if !c.Hidden().Track(video) || c.Hidden().Track(song) {
		t.Error("the plugins' filter hides wrong")
	}
}
