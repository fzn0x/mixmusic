package youtube

import (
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
		{"21 s longer", video("Never Gonna Give You Up", 234000, media.VideoOfficial, "Rick Astley"), false},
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
