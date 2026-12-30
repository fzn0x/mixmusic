package main

import (
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
)

// TestSayCommands has the window's commands say what plays, and why no line of
// the lyrics is sung; both can have global shortcuts, by the same names (#1612).
func TestSayCommands(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	hears := func(id, want string) {
		t.Helper()
		tt.Announcements()
		i := slices.IndexFunc(s.commands(), func(c command) bool { return c.id == id })
		if i < 0 {
			t.Fatalf("there is no command %s", id)
		}
		s.commands()[i].run()
		until(t, s, tt, want, func() bool { return slices.Contains(tt.Announcements(), want) })
	}
	hears("player.sayPlaying", locales.SayNothingPlays())
	hears("player.sayLine", locales.SayNothingPlays())
	titles := map[string]string{"player.sayPlaying": "Say what's playing", "player.sayLine": "Say this line of the lyrics"}
	for id, want := range titles {
		i := slices.IndexFunc(app.GlobalCommands, func(gc app.GlobalCommand) bool { return gc.ID == id })
		if i < 0 || globalCommandTitle(app.GlobalCommands[i]) != want || app.GlobalCommands[i].Title != want {
			t.Errorf("%s isn't a global shortcut called %q", id, want)
		}
	}
	s.svc.Player.Report(app.NowPlaying{Track: &testTracks[0], PositionMs: 61_000, DurationMs: testTracks[0].DurationMs})
	hears("player.sayPlaying", "Midnight City, M83, 1:01 of 3:31")
}

// TestScreenReaderSettings switches Read each new track off, on at first
// (#1822), and Read the lyrics as they're sung on, off at first, which the
// settings' search finds by a screen reader's name (#1612).
func TestScreenReaderSettings(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 3000)
	if !s.set.ReadTracks || s.set.ReadLyrics {
		t.Errorf("at first, the screen reader reads each track: %v, and the lyrics: %v", s.set.ReadTracks, s.set.ReadLyrics)
	}
	show(s, tt, "/settings/playback")
	toggle(t, s, tt, locales.SayTracksTitle(), locales.SayTracksAbout())
	toggle(t, s, tt, locales.SayLyricsTitle(), locales.SayLyricsAbout())
	until(t, s, tt, "one off and one on", func() bool { set := s.svc.Preferences.Get(); return !set.ReadTracks && set.ReadLyrics })
}
