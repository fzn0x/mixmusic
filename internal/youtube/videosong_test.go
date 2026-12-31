package youtube

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

// crush is the official music video of Instant Crush.
func crush() media.Track {
	return media.Track{ID: "yt:a5uQMwRMHcs", Source: media.SourceYouTube, Title: "Daft Punk - Instant Crush (Official Video) ft. Julian Casablancas",
		Artists: []media.Ref{{Name: "Daft Punk"}}, DurationMs: 340000, Video: true, VideoType: media.VideoOfficial}
}

// answering is a client whose YouTube Music answers each call of the app's API
// with the recorded answer of its name, and what it was called for.
func answering(t *testing.T, answers map[string]string) (*Client, *[]string) {
	t.Helper()
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := filepath.Base(r.URL.Path)
		body, _ := io.ReadAll(r.Body)
		calls = append(calls, name+" "+string(body))
		data, err := os.ReadFile(filepath.Join("testdata", answers[name]+".json"))
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(data)
	}))
	t.Cleanup(srv.Close)
	c := New()
	c.BaseURL = srv.URL
	return c, &calls
}

// TestSongOfSearches finds the song of a video whose row named none by a search
// of songs for its title, without what a video's adds.
func TestSongOfSearches(t *testing.T) {
	c, calls := answering(t, map[string]string{"search": "search-songs-of-video"})
	got, err := c.SongOf(t.Context(), crush())
	if err != nil || got.ID != "yt:khnokW3Mw24" || got.Video {
		t.Fatalf("the song is %+v, %v", got, err)
	}
	if len(*calls) != 1 || strings.Contains((*calls)[0], "Casablancas") {
		t.Errorf("asked %q", *calls)
	}
	other := crush()
	other.Title = "Another song (Official Video)"
	if _, err := c.SongOf(t.Context(), other); !errors.Is(err, ErrNotFound) {
		t.Errorf("a video without a song: %v", err)
	}
}

// TestSongOfCredits takes the song that the credits of the video's row name,
// without a search, and searches when YouTube Music has another in its place.
func TestSongOfCredits(t *testing.T) {
	c, calls := answering(t, map[string]string{"next": "next-song", "search": "search-songs-of-video"})
	radio := parseQueue(fixture(t, "next-song"))
	if len(radio) == 0 || radio[0].Video {
		t.Fatalf("the recorded radio: %+v", radio)
	}
	video := crush()
	video.SongID = radio[0].ID
	if got, err := c.SongOf(t.Context(), video); err != nil || got.ID != radio[0].ID {
		t.Errorf("the song is %+v, %v", got, err)
	}
	if len(*calls) != 1 || !strings.HasPrefix((*calls)[0], "next ") {
		t.Errorf("asked %q", *calls)
	}
	video.SongID = "yt:goneGone001"
	if got, err := c.SongOf(t.Context(), video); err != nil || got.ID != "yt:khnokW3Mw24" {
		t.Errorf("in place of a song that is gone: %+v, %v", got, err)
	}
}

// TestSongOfFails tells apart YouTube Music not answering and a video without a
// song.
func TestSongOfFails(t *testing.T) {
	c, _ := answering(t, nil)
	if _, err := c.SongOf(t.Context(), crush()); err == nil || errors.Is(err, ErrNotFound) {
		t.Errorf("no answer: %v", err)
	}
}

func TestMatchSong(t *testing.T) {
	artist := []media.Ref{{Name: "Rick Astley"}}
	video := func(title string) media.Track {
		return media.Track{ID: "yt:v", Title: title, Artists: artist, DurationMs: 213000, Video: true, VideoType: media.VideoOfficial}
	}
	song := func(title string) media.Track {
		return media.Track{ID: "yt:s", Title: title, Artists: artist, DurationMs: 213000}
	}
	with := func(t media.Track, fn func(*media.Track)) media.Track { fn(&t); return t }
	const never = "Never Gonna Give You Up"
	for _, c := range []struct {
		name  string
		video media.Track
		song  media.Track
		want  bool
	}{
		{"same title", video(never), song(never), true},
		{"what a video adds", video("Rick Astley - " + never + " (Official Video) [4K Remaster]"), song(never), true},
		{"M/V", video(never + " M/V"), song(never), true},
		{"a lyric video", video(never + " (Official Lyric Video)"), song(never), true},
		{"the song's remaster", video(never), song(never + " (2022 Remaster)"), true},
		{"the song's remaster, the year last", video(never), song(never + " - Remastered 2022"), true},
		{"a guest in brackets", video(never + " (feat. Someone)"), song(never), true},
		{"a guest without", video(never + " ft. Someone (Official Video)"), song(never), true},
		{"a guest before the title", video("Rick Astley ft. Someone - " + never + " (Official Video)"), song(never), true},
		{"a guest of a name with a dash", video(never + " ft. Some-One & Another – Official Video"), song(never), true},
		{"a live video with a guest", video(never + " ft. Someone - Live at Wembley"), song(never), false},
		{"an acoustic one with a guest", video(never + " feat. Someone | Acoustic"), song(never), false},
		{"much longer, with a scene", with(video(never), func(t *media.Track) { t.DurationMs = 500000 }), song(never), true},
		{"a live take", video(never), song(never + " (Live)"), false},
		{"a live take, in Hangul", video("밤편지"), song("밤편지 (Live)"), false},
		{"a remix, in Hangul", video("Whiplash"), song("Whiplash 리믹스"), false},
		{"a live video, in Hangul", video("Whiplash 라이브"), song("Whiplash"), false},
		{"a live clip, joined", video("Whiplash 라이브클립"), song("Whiplash"), false},
		{"in two scripts", video("뚜두뚜두 (DDU-DU DDU-DU)"), song("DDU-DU DDU-DU"), true},
		{"a live video", video(never + " (Live at Wembley)"), song(never), false},
		{"a live video of the take", video(never + " (Live)"), song(never + " (Live)"), true},
		{"a remix", video(never), song(never + " (Pop Up Remix)"), false},
		{"an acoustic version", video(never), song(never + " (Acoustic)"), false},
		{"another's cover", video(never), with(song(never), func(t *media.Track) { t.Artists = []media.Ref{{Name: "Someone"}} }), false},
		{"another video", video(never), with(song(never), func(t *media.Track) { t.Video = true }), false},
		{"a song called Lyrics", video("Lyrics"), song("Lyrics"), true},
		{"no artist", with(video(never), func(t *media.Track) { t.Artists = nil }), song(never), false},
		{"no title", video(""), song(""), false},
	} {
		if got, ok := MatchSong(c.video, []media.Track{c.song}); ok != c.want {
			t.Errorf("%s: %v %q", c.name, ok, got.Title)
		}
	}

	// The clean video takes the clean song, and the explicit one the explicit.
	clean, dirty := song(never), with(song(never), func(t *media.Track) { t.ID, t.Explicit = "yt:dirty", true })
	for _, explicit := range []bool{false, true} {
		v := with(video(never), func(t *media.Track) { t.Explicit = explicit })
		for _, found := range [][]media.Track{{clean, dirty}, {dirty, clean}} {
			if got, _ := MatchSong(v, found); got.Explicit != explicit {
				t.Errorf("explicit %v takes %s", explicit, got.ID)
			}
		}
	}
	// Of two alike, the closest in length.
	long := with(song(never), func(t *media.Track) { t.ID, t.DurationMs = "yt:long", 420000 })
	for _, found := range [][]media.Track{{clean, long}, {long, clean}} {
		if got, _ := MatchSong(video(never), found); got.ID != "yt:s" {
			t.Errorf("takes %s", got.ID)
		}
	}
}

// TestRowsNameSongs keeps the song that the credits of a video's row name, and
// none on the songs themselves.
func TestRowsNameSongs(t *testing.T) {
	a, err := parseAlbum(fixture(t, "album-videos"), "MPREb_0qKgjprFIXF")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range a.Tracks {
		if s.SongID != "" {
			t.Errorf("%s names the song %s", s.Title, s.SongID)
		}
		if v, ok := a.Videos[s.ID]; ok && v.OfficialVideo() && v.SongID != s.ID {
			t.Errorf("the video of %s names the song %q", s.Title, v.SongID)
		}
	}
	if !slices.ContainsFunc([]media.Track{a.Videos["yt:VrLwRDOVQ6U"], a.Videos["yt:JiNxvNtlBPM"]}, func(v media.Track) bool { return v.SongID != "" }) {
		t.Error("no video of the album names its song")
	}
}
