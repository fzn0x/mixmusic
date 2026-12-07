package main

import (
	"testing"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// TestLyricsLookSettings sets the lyrics' look in Settings › Playback ›
// Lyrics, and keeps it.
func TestLyricsLookSettings(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	show(s, tt, "/settings/playback")
	showsAll(t, tt, "Settings › Playback › Lyrics", locales.LyricsLookSize(), locales.LyricsLookAlign(), locales.LyricsLookSpacing(),
		locales.LyricsLookOthers(), locales.LyricsLookDuets())
	click(t, s, tt, s.lk.words(locales.LyricsLookAlignCenter()))
	click(t, s, tt, s.lk.words(locales.LyricsLookOthersBlur()))
	got := s.svc.Preferences.Get()
	if got.LyricsAlign != settings.LyricAlignCenter || got.LyricsOthers != settings.LyricOthersBlur {
		t.Errorf("the lyrics line up at %q, the other lines %q", got.LyricsAlign, got.LyricsOthers)
	}
	if again := newShell(s.a, s.p); again.set.LyricsAlign != settings.LyricAlignCenter {
		t.Errorf("the next start lines them up at %q", again.set.LyricsAlign)
	}
}
