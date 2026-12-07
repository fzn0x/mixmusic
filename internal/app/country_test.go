package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"sync"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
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
