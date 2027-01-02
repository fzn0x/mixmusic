package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/soloist"
	"github.com/fzn0x/mixmusic/locales"
)

// soloistGuideHere is Settings › Playback with Spotify tracks through Soloist,
// build as what is here of it, and key whether a key is kept.
func soloistGuideHere(t *testing.T, build *soloist.Status, key *bool) (*shell, *ui.Tester) {
	t.Helper()
	if !app.SoloistRunsHere() {
		t.Skip("Spotify has no Soloist for this computer")
	}
	s, tt := soloistHere(t, build, func(func(done, total int64)) error { return nil })
	status := soloistStatus
	soloistStatus = func(s *shell) app.SoloistStatus {
		st := status(s)
		st.Key = *key
		return st
	}
	if _, err := s.svc.Preferences.Update(func(st *settings.Settings) {
		st.SpotifyOn, st.SpotifyPlayback = true, settings.SpotifyPlaybackSoloist
	}); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	show(s, tt, "/settings/playback")
	return s, tt
}

// guideSteps are the headings of the guide's four steps.
func guideSteps() []string {
	return []string{
		locales.SoloistGuideStep(1, locales.SoloistGuideKey()),
		locales.SoloistGuideStep(2, locales.SoloistGuideDownload()),
		locales.SoloistGuideStep(3, locales.SoloistGuidePair()),
		locales.SoloistGuideStep(4, locales.SoloistGuideLossless()),
	}
}

// doneSteps counts the steps the guide shows as done.
func doneSteps(tt *ui.Tester) int {
	n := 0
	for _, text := range tt.Texts() {
		if text == locales.SoloistGuideDone() {
			n++
		}
	}
	return n
}

// TestSoloistGuide opens the guide from the choice of Soloist under Spotify
// tracks: four steps, each a heading for screen readers, the first with the
// key's field. Each step done shows as done, as it was kept, so the guide,
// closed and opened again, goes on where it was (#1630).
func TestSoloistGuide(t *testing.T) {
	build := soloist.Status{Supported: true}
	key := false
	s, tt := soloistGuideHere(t, &build, &key)
	clickRole(t, s, tt, ui.RoleButton, locales.SoloistGuideOpen())
	until(t, s, tt, "the guide", func() bool {
		_, ok := tt.AccessByRole(ui.RoleHeading, locales.SoloistGuideTitle())
		return ok
	})
	for _, step := range guideSteps() {
		if _, ok := tt.AccessByRole(ui.RoleHeading, step); !ok {
			t.Errorf("no heading %q: %q", step, tt.Texts())
		}
	}
	if n := doneSteps(tt); n != 0 {
		t.Errorf("%d steps done before any", n)
	}
	if !tt.HasText(locales.SoloistInstall()) || !tt.HasText(locales.SoloistLosslessPlans()) {
		t.Errorf("the guide lacks its download or its plans: %q", tt.Texts())
	}
	// The key, and Soloist, kept: two steps done.
	s.update(func() {
		key = true
		build.Installed, build.Version, build.Expires = true, "2.1.1.14", time.Now().Add(80*24*time.Hour)
		s.touch()
	})
	until(t, s, tt, "two steps done", func() bool { return doneSteps(tt) == 2 })
	if tt.HasText(locales.SoloistInstall()) {
		t.Errorf("Soloist installed, the guide offers it: %q", tt.Texts())
	}
	// Closed, and opened again, signed in since: three.
	s.update(func() { s.closeDialog(s.soloistGuideOpen()) })
	until(t, s, tt, "the guide closed", func() bool { return !tt.HasText(locales.SoloistGuideIntro()) })
	s.update(func() {
		build.SignedIn = true
		s.touch()
	})
	s.update(s.openSoloistGuide)
	until(t, s, tt, "three steps done", func() bool { return doneSteps(tt) == 3 })
}

// TestSoloistGuideFromAccounts opens the guide from Settings › Accounts too.
func TestSoloistGuideFromAccounts(t *testing.T) {
	build := soloist.Status{Supported: true}
	key := false
	s, tt := soloistGuideHere(t, &build, &key)
	show(s, tt, "/settings/accounts")
	clickRole(t, s, tt, ui.RoleButton, locales.SoloistGuideOpen())
	until(t, s, tt, "the guide", func() bool { return tt.HasText(locales.SoloistGuideIntro()) })
}

// TestSoloistGuideLossless has the guide's last step say what Soloist plays,
// as it reports it, and change as it does: nothing yet, lossy, lossless.
func TestSoloistGuideLossless(t *testing.T) {
	build := soloist.Status{Supported: true}
	key := false
	s, tt := soloistGuideHere(t, &build, &key)
	s.p.PlayTracks([]media.Track{testTracks[1]}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
	s.update(s.openSoloistGuide)
	until(t, s, tt, "nothing told", func() bool { return tt.HasText(locales.SoloistHearsNothing()) })
	playsAt(t, s, app.AudioQuality{From: app.FromSpotify, Tier: app.TierHigh})
	lossy := locales.SoloistHearsLossy("High")
	until(t, s, tt, "lossy", func() bool { return tt.HasText(lossy) })
	if _, ok := tt.AccessByRole(ui.RoleStatus, lossy); !ok {
		t.Error("what Soloist plays isn't told to screen readers")
	}
	playsAt(t, s, app.AudioQuality{From: app.FromSpotify, Tier: app.TierLossless, BitDepth: 24})
	until(t, s, tt, "lossless", func() bool { return tt.HasText(locales.SoloistHearsLossless("Lossless, 24-bit")) })
}

// TestSoloistGuidePairing waits in the guide for a Spotify app: after a while
// with none, it tells what keeps one from finding MixMusic; a wait that
// failed offers Spotify tracks from YouTube Music again, as before Soloist.
func TestSoloistGuidePairing(t *testing.T) {
	build := soloist.Status{Supported: true, Installed: true, Version: "2.1.1.14", Expires: time.Now().Add(80 * 24 * time.Hour)}
	key := true
	s, tt := soloistGuideHere(t, &build, &key)
	answers := make(chan error)
	was, slow := pairSoloist, soloistPairSlow
	t.Cleanup(func() { pairSoloist, soloistPairSlow = was, slow })
	pairSoloist = func(_ *shell, ctx context.Context) error {
		select {
		case err := <-answers:
			return err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	soloistPairSlow = 50 * time.Millisecond
	// Over another page, whose own connect button isn't the guide's.
	show(s, tt, "/")
	s.update(s.openSoloistGuide)
	until(t, s, tt, "the guide", func() bool { return tt.HasText(locales.SoloistGuideIntro()) })
	clickRole(t, s, tt, ui.RoleButton, locales.SoloistConnect())
	until(t, s, tt, "the wait", func() bool { return tt.HasText(locales.SoloistPairing()) })
	until(t, s, tt, "the wait, slow", func() bool {
		tt.Advance(100 * time.Millisecond)
		return tt.HasText(locales.SoloistPairSlow())
	})
	answers <- errors.New("Spotify Soloist didn't start on this computer")
	until(t, s, tt, "the failure", func() bool { return tt.HasText("Spotify Soloist didn't start on this computer") })
	if tt.HasText(locales.SoloistPairSlow()) {
		t.Error("the slow wait's words stay once it failed")
	}
	clickRole(t, s, tt, ui.RoleButton, locales.SoloistPairBack())
	// Taken, the way back goes.
	until(t, s, tt, "YouTube Music again", func() bool {
		_, back := tt.AccessByRole(ui.RoleButton, locales.SoloistPairBack())
		return s.svc.Preferences.Get().SpotifyPlayback == settings.SpotifyPlaybackMatch && !back
	})
}
