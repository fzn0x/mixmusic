package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// TestLoudnessLevelRow shows Loudness level in Settings › Playback ›
// Sound, in the Even loudness row, while Even loudness is on: -14 LKFS at
// first, and the level a click on another choice sets (#655).
func TestLoudnessLevelRow(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 4000)
	show(s, tt, "/settings/playback")
	if !tt.HasText("Even loudness") || !tt.HasText(locales.LoudnessLevel()) || !tt.HasText(locales.LoudnessLevelDesc()) {
		t.Fatalf("no Loudness level under Even loudness: %q", tt.Texts())
	}
	if s.set.LoudnessLevel != -14 {
		t.Fatalf("the level is %d at first", s.set.LoudnessLevel)
	}
	// The theme writes a choice in lower case.
	for _, label := range []string{"−20 lkfs", "−14 lkfs", "−11 lkfs", "−7 lkfs"} {
		if !tt.HasText(label) {
			t.Errorf("no choice %q: %q", label, tt.Texts())
		}
	}
	click(t, s, tt, "−7 lkfs")
	until(t, s, tt, "the level -7", func() bool { return s.svc.Preferences.Get().LoudnessLevel == -7 })
	// Off, the choice goes.
	s.setPref(func(st *settings.Settings) { st.Loudness = false })
	s.save()
	tt.Frame()
	if tt.HasText(locales.LoudnessLevel()) {
		t.Error("Loudness level shows while Even loudness is off")
	}
}

// TestTrackInfoNamesTheLevel names the level chosen where Track info
// named -14 LKFS.
func TestTrackInfoNamesTheLevel(t *testing.T) {
	info := app.TrackInfo{Plays: app.PlaysEngine, EvenLoudness: true, Measured: true, LKFS: -7, LoudnessLevel: -7}
	if got := loudnessLine(testTracks[0], info); got != "YouTube measured it at −7.0 LKFS. Even loudness leaves it as it is: it's at −7.0 LKFS already." {
		t.Errorf("the line is %q", got)
	}
	info.Trim = -3
	info.LKFS = -4
	if got := loudnessLine(testTracks[0], info); got != "YouTube measured it at −4.0 LKFS. Even loudness turns it down by 3.0 dB." {
		t.Errorf("the line is %q", got)
	}
}

// TestTrackInfoTellsATrackTurnedUp says how far Even loudness turns a
// quiet track up, as it says how far it turns a loud one down (#656).
func TestTrackInfoTellsATrackTurnedUp(t *testing.T) {
	info := app.TrackInfo{Plays: app.PlaysEngine, EvenLoudness: true, Measured: true, LKFS: -22, LoudnessLevel: -14, Trim: 6}
	if got := loudnessLine(testTracks[0], info); got != "YouTube measured it at −22.0 LKFS. Even loudness turns it up by 6.0 dB." {
		t.Errorf("the line is %q", got)
	}
	// A track a hair from the level is left as it is.
	info.LKFS, info.Trim = -14.03, 0.03
	if got := loudnessLine(testTracks[0], info); got != "YouTube measured it at −14.0 LKFS. Even loudness leaves it as it is: it's at −14.0 LKFS already." {
		t.Errorf("the line is %q", got)
	}
	// With Volume levelling on too, the line says so after.
	info.LKFS, info.Trim, info.Levelling = -17.5, 3.5, true
	if got := loudnessLine(testTracks[0], info); !strings.HasPrefix(got, "YouTube measured it at −17.5 LKFS. Even loudness turns it up by 3.5 dB.") {
		t.Errorf("the line is %q", got)
	}
}

// TestCrossfadeRowInHalfSeconds says Tracks overlap by 2.5 seconds for a
// crossfade of 2.5 s, and by 30 seconds at the most (#655).
func TestCrossfadeRowInHalfSeconds(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 4000)
	show(s, tt, "/settings/playback")
	for secs, want := range map[float64]string{2.5: "Tracks overlap by 2.5 seconds.", 5: "Tracks overlap by 5 seconds.", 30: "Tracks overlap by 30 seconds.", 0.5: "Tracks overlap by 0.5 seconds."} {
		s.setPref(func(st *settings.Settings) { st.SetCrossfade(secs) })
		s.save()
		drain(s)
		tt.Frame()
		if !tt.HasText(want) {
			t.Errorf("%v s: no %q in %q", secs, want, tt.Texts())
		}
	}
	sl, ok := tt.AccessByRole(ui.RoleSlider, "Crossfade")
	if !ok {
		t.Fatalf("no Crossfade slider: %q", tt.Texts())
	}
	if sl.Min != 0 || sl.Max != 30 || sl.Step != 0.5 {
		t.Errorf("the slider runs %v to %v by %v, want 0 to 30 by 0.5", sl.Min, sl.Max, sl.Step)
	}
}
