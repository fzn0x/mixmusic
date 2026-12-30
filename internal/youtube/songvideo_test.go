package youtube

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

// TestNoCounterpartSignedOut reads a recorded answer of YouTube Music's
// "next" for a song, signed out: it pairs the song with no video, so the
// search takes over.
func TestNoCounterpartSignedOut(t *testing.T) {
	if v, ok := parseCounterpart(fixture(t, "next-song-signed-out"), "lYBUbBu4W08"); ok {
		t.Errorf("counterpart = %+v", v)
	}
}

// TestParseCounterpart reads a pairing in the shape a music video's song
// is paired in: the song as the primary renderer of the queue's first
// track, its video as the counterpart. The answer is written by hand: no
// recorded answer holds one.
func TestParseCounterpart(t *testing.T) {
	type m = map[string]any
	type l = []any
	counterpart := m{"playlistPanelVideoRenderer": m{
		"videoId":            "vid1",
		"title":              m{"runs": l{m{"text": "Song (Official Video)"}}},
		"longBylineText":     m{"runs": l{m{"text": "Artist"}}},
		"lengthText":         m{"runs": l{m{"text": "3:30"}}},
		"navigationEndpoint": m{"watchEndpoint": m{"watchEndpointMusicSupportedConfigs": m{"watchEndpointMusicConfig": m{"musicVideoType": media.VideoOfficial}}}},
	}}
	wrapper := m{"playlistPanelVideoWrapperRenderer": m{
		"primaryRenderer": m{"playlistPanelVideoRenderer": m{"videoId": "song1", "title": m{"runs": l{m{"text": "Song"}}}}},
		"counterpart":     l{m{"counterpartRenderer": counterpart}},
	}}
	tab := m{"tabRenderer": m{"content": m{"musicQueueRenderer": m{"content": m{"playlistPanelRenderer": m{"contents": l{wrapper}}}}}}}
	v := m{"contents": m{"singleColumnMusicWatchNextResultsRenderer": m{"tabbedRenderer": m{"watchNextTabbedResultsRenderer": m{"tabs": l{tab}}}}}}
	got, ok := parseCounterpart(node{v}, "song1")
	if !ok || got.ID != "yt:vid1" || got.VideoType != media.VideoOfficial || got.DurationMs != 210000 {
		t.Errorf("counterpart = %+v, %v", got, ok)
	}
	if _, ok := parseCounterpart(node{v}, "other"); ok {
		t.Error("a counterpart of another track")
	}
}

func song() media.Track {
	return media.Track{ID: "yt:lYBUbBu4W08", Source: media.SourceYouTube, Title: "Never Gonna Give You Up",
		Artists: []media.Ref{{Name: "Rick Astley"}}, DurationMs: 213000}
}

// TestMatchRecordedSearch picks the official video from a recorded search
// of videos: among uploads, a remix and a 7-inch mix, the one of the same
// title and length.
func TestMatchRecordedSearch(t *testing.T) {
	var tracks []media.Track
	for _, it := range parseSearch(fixture(t, "search-videos-song")) {
		tracks = append(tracks, *it.Track)
	}
	if len(tracks) != 5 {
		t.Fatalf("%d tracks", len(tracks))
	}
	got, ok := MatchVideo(song(), tracks)
	if !ok || got.ID != "yt:dQw4w9WgXcQ" {
		t.Errorf("match = %+v, %v", got, ok)
	}
	if _, ok := MatchVideo(song(), tracks[:3]); ok {
		t.Error("a remix and uploads match")
	}
}

func TestMatchVideo(t *testing.T) {
	s := song()
	video := func(title string, ms int, typ string, artist string) media.Track {
		return media.Track{ID: "yt:v", Title: title, DurationMs: ms, VideoType: typ, Video: true, Artists: []media.Ref{{Name: artist}}}
	}
	for _, c := range []struct {
		name string
		v    media.Track
		want bool
	}{
		{"plain", video("Never Gonna Give You Up", 213000, media.VideoOfficial, "Rick Astley"), true},
		{"noise and artist", video("Rick Astley - Never Gonna Give You Up (Official 4K Video) [HD]", 215000, media.VideoOfficial, "Rick Astley"), true},
		{"5 s shorter", video("Never Gonna Give You Up", 208000, media.VideoOfficial, "Rick Astley"), true},
		{"6 s shorter", video("Never Gonna Give You Up", 207000, media.VideoOfficial, "Rick Astley"), false},
		{"20 s longer", video("Never Gonna Give You Up", 233000, media.VideoOfficial, "Rick Astley"), true},
		{"with scenes", video("Never Gonna Give You Up", 3*213000, media.VideoOfficial, "Rick Astley"), true},
		{"a film", video("Never Gonna Give You Up", 3*213000+1, media.VideoOfficial, "Rick Astley"), false},
		{"upload", video("Never Gonna Give You Up", 213000, media.VideoUser, "Rick Astley"), false},
		{"other artist", video("Never Gonna Give You Up", 213000, media.VideoOfficial, "Someone"), false},
		{"lyrics", video("Never Gonna Give You Up (Lyrics)", 213000, media.VideoOfficial, "Rick Astley"), false},
		{"live", video("Never Gonna Give You Up (Live)", 213000, media.VideoOfficial, "Rick Astley"), false},
		{"sped up", video("Never Gonna Give You Up (Sped Up)", 213000, media.VideoOfficial, "Rick Astley"), false},
		{"10 hours", video("Never Gonna Give You Up (10 Hours)", 36000000, media.VideoOfficial, "Rick Astley"), false},
	} {
		if _, ok := MatchVideo(s, []media.Track{c.v}); ok != c.want {
			t.Errorf("%s: match = %v", c.name, ok)
		}
	}
	// Of two, the one of about the song's length comes first, wherever it is.
	scenes, plain := video("Never Gonna Give You Up", 260000, media.VideoOfficial, "Rick Astley"), video("Never Gonna Give You Up", 214000, media.VideoOfficial, "Rick Astley")
	if v, _ := MatchVideo(s, []media.Track{scenes, plain}); v.DurationMs != plain.DurationMs {
		t.Errorf("of two videos, it takes the one of %d ms", v.DurationMs)
	}
	// A song that is a live take matches a live video.
	live := s
	live.Title = "Never Gonna Give You Up (Live)"
	if _, ok := MatchVideo(live, []media.Track{video("Never Gonna Give You Up (Live)", 213000, media.VideoOfficial, "Rick Astley")}); !ok {
		t.Error("a live song has no live video")
	}
	// A song named for its artist keeps its name.
	self := media.Track{ID: "yt:a", Title: "Queen", Artists: []media.Ref{{Name: "Queen"}}, DurationMs: 200000}
	if _, ok := MatchVideo(self, []media.Track{video("Queen", 200000, media.VideoOfficial, "Queen")}); !ok {
		t.Error("a song named for its artist")
	}
	if _, ok := MatchVideo(media.Track{Title: "x"}, []media.Track{video("x", 1, media.VideoOfficial, "y")}); ok {
		t.Error("a song with no length or artist matches")
	}
}

// TestVideoOfSearchesBothWays searches for the artist and the title where a
// search for the title and the artist has no official video, and only there.
func TestVideoOfSearchesBothWays(t *testing.T) {
	answers := map[bool][]byte{}
	for has, name := range map[bool]string{true: "search-videos-song.json", false: "search-songs-of-video.json"} {
		data, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		answers[has] = data
	}
	const title, artist = "Never Gonna Give You Up Rick Astley", "Rick Astley Never Gonna Give You Up"
	for _, c := range []struct {
		has   string
		asked []string
	}{{title, []string{title}}, {artist, []string{title, artist}}, {"", []string{title, artist}}} {
		var asked []string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body struct{ Query string }
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if body.Query == "" { // the song's "next" answer, which pairs it with none
				_, _ = w.Write([]byte("{}"))
				return
			}
			asked = append(asked, body.Query)
			_, _ = w.Write(answers[body.Query == c.has])
		}))
		y := New()
		y.BaseURL = srv.URL
		v, err := y.VideoOf(t.Context(), song())
		srv.Close()
		if c.has == "" && !errors.Is(err, ErrNotFound) || c.has != "" && (err != nil || v.ID != "yt:dQw4w9WgXcQ") {
			t.Errorf("found by %q: %+v, %v", c.has, v.ID, err)
		}
		if !slices.Equal(asked, c.asked) {
			t.Errorf("found by %q, it asked %q", c.has, asked)
		}
	}
}

// TestMatchVideoLonger finds the videos of songs that are longer than them by
// their scenes, as YouTube Music answered a search for them (#1855), and not a
// cut of one.
func TestMatchVideoLonger(t *testing.T) {
	for _, c := range []struct {
		title, artist string
		song, video   int // seconds
		want          bool
	}{
		{"Unspecial", "TAEYEON", 198, 229, true},
		{"Love wins all", "IU", 272, 323, true},
		{"DDU-DU DDU-DU", "BLACKPINK", 209, 151, false},
	} {
		song := media.Track{ID: "yt:song", Title: c.title, Artists: []media.Ref{{Name: c.artist}}, DurationMs: c.song * 1000}
		video := song
		video.ID, video.DurationMs, video.Video, video.VideoType = "yt:video", c.video*1000, true, media.VideoOfficial
		if _, ok := MatchVideo(song, []media.Track{video}); ok != c.want {
			t.Errorf("%s: match = %v", c.title, ok)
		}
	}
}
