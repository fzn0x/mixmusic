package player

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// dubbedTracks are the audio tracks of the videos of TestAudioTrack.
var dubbedTracks = []AudioTrack{
	{ID: "en-US", Kind: TrackOriginal, Name: "English (US) original"},
	{ID: "es", Kind: TrackDubbed, Name: "Spanish"},
	{ID: "fr-FR", Kind: TrackAutoDubbed, Name: "French (FR)"},
}

// dubbedIn is the Source of a video of dubbedTracks, as the app prepares
// it: in the track chosen for it, else in the settings' language, else
// in its original, whose address is the video's own.
func dubbedIn(f *fakeServices) func(context.Context, media.Track) (Source, error) {
	return func(ctx context.Context, t media.Track) (Source, error) {
		want, chosen := ChosenAudioTrack(ctx)
		if !chosen {
			f.mu.Lock()
			want = f.settings.AudioLanguage
			f.mu.Unlock()
		}
		s := streamOf(t)
		s.AudioTracks, s.AudioTrack = dubbedTracks, "en-US"
		for _, a := range dubbedTracks[1:] {
			if want != "" && strings.HasPrefix(a.ID, want) {
				s.URL += "." + a.ID
				s.AudioTrack = a.ID
			}
		}
		return s, nil
	}
}

// loadedAt tells whether the engine loaded url last, from secs into it,
// give or take the moment it played meanwhile, playing or paused.
func loadedAt(h *harness, url string, secs int, playing bool) func(*Player) bool {
	return func(*Player) bool {
		got := h.stream.lastLoad()
		return strings.HasPrefix(got, "load "+url+" "+strconv.Itoa(secs)) && strings.HasSuffix(got, " "+strconv.FormatBool(playing))
	}
}

// TestAudioTrack chooses the audio track of the entry that plays, which
// plays from where it was, playing or paused as it was, holds through its
// tries again, and leaves the next entry to the settings' language; a
// change of that language switches the entry that plays, unless its track
// was chosen.
func TestAudioTrack(t *testing.T) {
	h := newHarness(t, Saved{}, func(f *fakeServices) { f.prepareIn = dubbedIn(f) })
	h.p.PlayTracks(tracks("a", "b"), 0)
	h.wait("a playing", playing("a"))
	if got := h.stream.lastLoad(); got != "load url:yt:a 0s true" {
		t.Fatalf("in its original, loaded %q", got)
	}

	// Spanish, at 42 s of a.
	h.p.Time(42*time.Second, 200*time.Second)
	h.p.SetAudioTrack(dubbedTracks[1])
	h.wait("a in Spanish", loadedAt(h, "url:yt:a.es", 42, true))
	h.wait("a's source tells it", func(p *Player) bool { return p.s.Source != nil && p.s.Source.AudioTrack == "es" })

	// Its original while paused, paused.
	h.p.Toggle()
	h.wait("a paused", func(p *Player) bool { return !p.s.Playing })
	h.p.Time(50*time.Second, 200*time.Second)
	h.p.SetAudioTrack(dubbedTracks[0])
	h.wait("a in English", func(p *Player) bool { return h.stream.lastLoad() == "load url:yt:a 50s false" })

	// A track it hasn't changes nothing.
	loads := h.stream.count("load")
	h.p.SetAudioTrack(AudioTrack{ID: "de", Kind: TrackDubbed})
	h.on(func(*Player) {})
	if n := h.stream.count("load"); n != loads {
		t.Errorf("a track of none loaded %q", h.stream.lastLoad())
	}

	// French, then the next entry, in the settings' language, Original.
	h.p.SetAudioTrack(dubbedTracks[2])
	h.wait("a in French", func(p *Player) bool { return h.stream.lastLoad() == "load url:yt:a.fr-FR 50s false" })
	h.p.Next()
	h.wait("b playing", playing("b"))
	if got := h.stream.lastLoad(); got != "load url:yt:b 0s true" {
		t.Errorf("the next entry loaded %q", got)
	}

	// The settings' language switches b, which no one chose a track of.
	h.p.Time(20*time.Second, 200*time.Second)
	s := h.svc.Settings()
	s.AudioLanguage = "es"
	h.svc.with(func(f *fakeServices) { f.settings = s })
	h.p.SettingsChanged(s)
	h.wait("b in Spanish", loadedAt(h, "url:yt:b.es", 20, true))

	// Chosen, French holds through a try again, and over a change of the
	// settings' language.
	h.p.SetAudioTrack(dubbedTracks[2])
	h.wait("b in French", loadedAt(h, "url:yt:b.fr-FR", 20, true))
	s.AudioLanguage = ""
	h.svc.with(func(f *fakeServices) { f.settings = s })
	h.p.SettingsChanged(s)
	h.on(func(*Player) {})
	h.p.Error(errors.New("the network failed while loading the audio"))
	h.wait("b tried again", func(p *Player) bool { return strings.HasPrefix(h.stream.lastLoad(), "load url:yt:b.fr-FR?retry=") })
}
