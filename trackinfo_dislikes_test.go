package main

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// withDislikes has Track info ask for the estimate of dislikes of fake, not
// the service, until the test ends, and counts the asks.
func withDislikes(t *testing.T, fake func() (dislikeEstimate, error)) *atomic.Int32 {
	t.Helper()
	var asked atomic.Int32
	was := dislikesOf
	dislikesOf = func(*shell, context.Context, media.Track, *player.Source) (dislikeEstimate, error) {
		asked.Add(1)
		return fake()
	}
	t.Cleanup(func() { dislikesOf = was })
	return &asked
}

// TestTrackInfoDislikes shows the estimate in Track info only once Show
// dislike estimates is on, says it is an estimate and credits Return
// YouTube Dislike; off, the service is not asked.
func TestTrackInfoDislikes(t *testing.T) {
	asked := withDislikes(t, func() (dislikeEstimate, error) { return dislikeEstimate{1299, true}, nil })
	withTrackInfo(t, app.TrackInfo{Plays: app.PlaysEngine, Stream: &app.TrackStream{Codec: "Opus", Container: "WebM"}})
	s := newTestShell(t)
	tt := tester(t, s)
	track := media.Track{ID: "yt:dQw4w9WgXcQ", Source: media.SourceYouTube, Title: "Teardrop"}
	s.showTrackInfo(track)
	until(t, s, tt, "the dialog", func() bool { return tt.HasText("Opus in WebM") })
	if tt.HasText("Dislikes") || asked.Load() != 0 {
		t.Fatalf("off: %q, asked %d times", tt.Texts(), asked.Load())
	}
	s.setPref(func(st *settings.Settings) { st.ShowDislikes = true })
	until(t, s, tt, "the estimate", func() bool { return tt.HasText("Dislikes") })
	if !hasAll(t, tt, "Dislikes", "About 1.2K, an estimate from Return YouTube Dislike") {
		t.Fatalf("the dialog shows %q", tt.Texts())
	}
}

// TestTrackInfoDislikesLeftOut leaves out the row, and only it, when the
// service has no estimate or fails, as at its limits.
func TestTrackInfoDislikesLeftOut(t *testing.T) {
	for name, fake := range map[string]func() (dislikeEstimate, error){
		"no estimate": func() (dislikeEstimate, error) { return dislikeEstimate{}, nil },
		"a failure":   func() (dislikeEstimate, error) { return dislikeEstimate{}, errors.New("HTTP 429") },
	} {
		asked := withDislikes(t, fake)
		withTrackInfo(t, app.TrackInfo{Plays: app.PlaysEngine, Stream: &app.TrackStream{Codec: "Opus", Container: "WebM"}})
		s := newTestShell(t)
		s.setPref(func(st *settings.Settings) { st.ShowDislikes = true })
		tt := tester(t, s)
		s.showTrackInfo(media.Track{ID: "yt:dQw4w9WgXcQ", Source: media.SourceYouTube, Title: "Teardrop"})
		until(t, s, tt, "the dialog", func() bool { return tt.HasText("Opus in WebM") && asked.Load() > 0 })
		drain(s)
		tt.Frame()
		if tt.HasText("Dislikes") || tt.HasText("an estimate") || !tt.HasText("Opus in WebM") {
			t.Errorf("%s: the dialog shows %q", name, tt.Texts())
		}
	}
}

// TestDislikesSwitch turns the estimates on from Settings › Playback ›
// Track info, which is off at first and says what it sends.
func TestDislikesSwitch(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 3600)
	show(s, tt, "/settings/playback")
	const label = "Show dislike estimates"
	const description = "Adds a Dislikes row to Track info, an estimate that Return YouTube Dislike makes, not YouTube. Off at first: while it is on, opening the Track info of a YouTube track sends that video's ID to returnyoutubedislikeapi.com, and nothing else."
	if !hasAll(t, tt, label, description) {
		t.Fatalf("the settings show %q", tt.Texts())
	}
	if s.svc.Preferences.Get().ShowDislikes {
		t.Fatal("on at first")
	}
	focused := func() bool { return tt.Focused(label) && !tt.Focused(description) }
	for i := 0; i < 200 && !focused(); i++ {
		tt.Key(0, ui.KeyTab)
	}
	if !focused() {
		t.Fatalf("Tab doesn't reach the switch: %q", tt.Texts())
	}
	for _, want := range []bool{true, false} {
		tt.Key(0, ui.KeySpace)
		drain(s)
		tt.Frame()
		if got := s.svc.Preferences.Get().ShowDislikes; got != want {
			t.Errorf("the switch left the estimates %v, not %v", got, want)
		}
	}
}

// TestDislikesOfWhatPlays asks for the dislikes of a track with the source
// it played from as Track info opened, read there: the ask runs beside the
// main thread, which signals are of.
func TestDislikesOfWhatPlays(t *testing.T) {
	saved, was := startLoad, dislikesOf
	t.Cleanup(func() { startLoad, dislikesOf = saved, was })
	var asks []func()
	startLoad = func(ask func()) { asks = append(asks, ask) }
	var got []*player.Source
	dislikesOf = func(_ *shell, _ context.Context, _ media.Track, now *player.Source) (dislikeEstimate, error) {
		got = append(got, now)
		return dislikeEstimate{}, nil
	}
	s := newTestShell(t)
	s.setPref(func(st *settings.Settings) { st.ShowDislikes = true })
	s.p.PlayTracks(testTracks[:1], 0)
	s.settle(t, func(st player.State) bool { return st.Playing && st.Source != nil })
	tt := partTester(t, s, func() { s.island(func() { s.dislikeRows(testTracks[0]) }) }, 400, 200)
	tt.Frame()
	made := len(tt.Remakes())
	s.editPlay(func(st *player.State) { st.Source = nil })
	drain(s)
	tt.Frame()
	if again := tt.Remakes()[made:]; len(again) != 0 {
		t.Errorf("what plays changed, and the row was made again: %+v", again)
	}
	for _, ask := range asks {
		ask()
	}
	if len(got) != 1 || got[0] == nil {
		t.Errorf("asked with %v, not the source that played", got)
	}
}
