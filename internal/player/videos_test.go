package player

import (
	"slices"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

// hidingVideos has the fake services' settings hide music videos.
func hidingVideos(f *fakeServices) { f.settings.HideMusicVideos = true }

// videoTracks are tracks of ids whose IDs start with "v" music videos of
// YouTube Music, official ones.
func videoTracks(ids ...string) []media.Track {
	out := tracks(ids...)
	for i := range out {
		if strings.HasPrefix(ids[i], "v") {
			out[i].Video, out[i].VideoType = true, media.VideoOfficial
		}
	}
	return out
}

// TestHideVideos passes over the music videos of the queue as it moves on,
// without a word, and plays one the user chooses, as a disliked song.
func TestHideVideos(t *testing.T) {
	h := newHarness(t, Saved{}, hidingVideos)
	h.p.PlayTracks(videoTracks("a", "v1", "b", "v2"), 0)
	h.wait("a playing", playing("a"))
	if got := skips(h.p.State()); !slices.Equal(got, []string{"v1", "v2"}) {
		t.Fatalf("the queue passes over %v", got)
	}
	for _, it := range h.p.State().Queue {
		if it.Skip != "" && it.Skip != SkipMusicVideo {
			t.Errorf("%s is passed over as %q", it.Track.ID, it.Skip)
		}
	}
	h.p.Next()
	h.wait("b playing, past v1", playing("b"))
	h.p.Previous()
	h.wait("a playing again", playing("a"))
	if got := h.loads(); slices.Contains(got, "v1") || slices.Contains(got, "v2") {
		t.Errorf("the engine loaded %v", got)
	}
	if n := h.notices(); len(n) != 0 {
		t.Errorf("passing over music videos told %+v", n)
	}

	// One chosen in the queue plays, and is passed over no longer.
	h.p.PlayAt(3)
	h.wait("v2 playing, chosen", playing("v2"))
	if it := h.p.State().Queue[3]; it.Skip != "" || !it.Chosen {
		t.Errorf("v2, chosen, is passed over as %q", it.Skip)
	}
	// As does one played from a list, and one queued by itself.
	h.p.PlayTracks(videoTracks("v3", "c", "v4"), 0)
	h.wait("v3 playing", playing("v3"))
	h.p.PlayNext(videoTracks("v5"))
	h.on(func(*Player) {})
	if got := skips(h.p.State()); !slices.Equal(got, []string{"v4"}) {
		t.Errorf("the queue passes over %v", got)
	}
	h.p.Next()
	h.wait("v5 playing, queued by itself", playing("v5"))
}

// TestHideVideosOnlyVideos plays nothing of a list of music videos alone,
// and tells why, and that one picked plays.
func TestHideVideosOnlyVideos(t *testing.T) {
	h := newHarness(t, Saved{}, hidingVideos)
	h.p.PlayAll(videoTracks("v1", "v2"), false)
	h.on(func(*Player) {})
	if s := h.p.State(); len(s.Queue) != 0 || s.Playing {
		t.Errorf("playing a list of music videos made the queue %v, playing %v", queueIDs(s), s.Playing)
	}
	if notes := h.notices(); len(notes) != 1 || notes[0].Message != "Every track here is a music video, which your settings hide. Pick one to play it." || !notes[0].Settings {
		t.Errorf("told %+v", notes)
	}

	h = newHarness(t, Saved{}, hidingVideos, disliking("a"))
	h.p.PlayAll(videoTracks("a", "v1"), false)
	h.on(func(*Player) {})
	if notes := h.notices(); len(notes) != 1 || !strings.HasPrefix(notes[0].Message, "Every track here is a music video your settings hide, or one they skip") {
		t.Errorf("told %+v", notes)
	}
}

// TestHideVideosSetting marks the music videos of the queue as the
// settings come to hide them, and lets the one that plays play to its end;
// turned off, they play again. A disliked music video liked again stays
// passed over, as a music video.
func TestHideVideosSetting(t *testing.T) {
	h := newHarness(t, Saved{}, func(f *fakeServices) { f.settings.SkipDisliked = true })
	h.p.PlayTracks(videoTracks("a", "v1", "b", "v2", "c"), 1)
	h.wait("v1 playing", playing("v1"))
	h.svc.with(hidingVideos)
	h.p.SettingsChanged(h.svc.Settings())
	h.on(func(*Player) {})
	if s := h.p.State(); current(s) != "v1" || !s.Playing {
		t.Errorf("hiding music videos, %s plays, playing %v: v1 should play on", current(s), s.Playing)
	}
	if got := skips(h.p.State()); !slices.Equal(got, []string{"v2"}) {
		t.Errorf("hiding, the queue passes over %v", got)
	}
	h.p.Ended()
	h.wait("b playing after v1", playing("b"))
	h.p.Ended()
	h.wait("c playing, past v2", playing("c"))

	h.p.Disliked("yt:v2", true)
	h.p.Disliked("yt:v2", false)
	h.on(func(*Player) {})
	if it := h.p.State().Queue[3]; it.Skip != SkipMusicVideo {
		t.Errorf("v2, liked again, is passed over as %q", it.Skip)
	}

	h.svc.with(func(f *fakeServices) { f.settings.HideMusicVideos = false })
	h.p.SettingsChanged(h.svc.Settings())
	h.on(func(*Player) {})
	if got := skips(h.p.State()); len(got) != 0 {
		t.Errorf("not hiding again, the queue passes over %v", got)
	}
}

// TestHideVideosKeepsOthers keeps songs, episodes and others' tracks: only YouTube
// Music's music videos are passed over.
func TestHideVideosKeepsOthers(t *testing.T) {
	h := newHarness(t, Saved{}, hidingVideos)
	list := videoTracks("a", "s1", "e1", "f1")
	list[1].Source, list[1].ID, list[1].Video = media.SourceSpotify, "sp:s1", true
	list[2].Video, list[2].VideoType, list[2].Episode = true, "MUSIC_VIDEO_TYPE_PODCAST_EPISODE", &media.Episode{}
	list[3].VideoType = media.VideoUser
	list[3].Video = true
	h.p.PlayTracks(list, 0)
	h.wait("a playing", playing("a"))
	if got := skips(h.p.State()); !slices.Equal(got, []string{"f1"}) {
		t.Errorf("the queue passes over %v, not the uploaded video f1 alone", got)
	}
}
