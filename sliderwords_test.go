package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// slidersIn returns what screen readers read of each slider of the window,
// by its name, and fails for one that reads as a bare number.
func slidersIn(t *testing.T, where string, tt *ui.Tester) map[string]string {
	t.Helper()
	read := map[string]string{}
	for _, a := range tt.AccessAll() {
		if a.Role != ui.RoleSlider {
			continue
		}
		if a.Value == "" {
			t.Errorf("%s: the slider %q reads as the number %v", where, a.Name, a.Now)
		}
		read[a.Name] = a.Value
	}
	return read
}

// TestSlidersReadInWords reads the sliders as screen readers get them, on a
// computer and in a phone's layout: how far the song is, and the volume in
// percent, where they read as 80 and as 0.6; and those of the settings, each
// by the words shown beside it (#1601).
func TestSlidersReadInWords(t *testing.T) {
	for _, w := range []int{1280, 390} {
		s := newTestShell(t)
		s.p.PlayTracks(testTracks, 0)
		s.p.SetVolume(0.6)
		s.settle(t, func(st player.State) bool { return st.Playing && st.Volume == 0.6 })
		tt := testerOf(t, s, w, 4000)
		show(s, tt, "/")
		if w < phoneWidth {
			tapBarSong(t, s, tt)
			settle(tt)
		}
		read := slidersIn(t, "the player", tt)
		length := clockLength(s.play.Peek().Duration)
		if got := read[locales.PlayerSeek()]; !strings.HasSuffix(got, " of "+length) || !strings.HasPrefix(got, "0:") {
			t.Errorf("%d wide, the seek bar of a song %s long reads %q", w, length, got)
		}
		if got, ok := read[locales.PlayerVolume()]; w >= phoneWidth && got != "60%" || ok && got != "60%" {
			t.Errorf("%d wide, the volume at 0.6 reads %q", w, got)
		}
		s.set.Equalizer.Enabled, s.set.Equalizer.Echo.On, s.set.Equalizer.Reverb.On = true, true, true
		s.set.Equalizer.Balance, s.set.FloatingLyrics, s.set.LyricsStyle = -20, true, settings.LyricStyles[0]
		s.set.SetCrossfade(2.5)
		s.save()
		sliders := map[string]string{}
		for _, tab := range settingsTabs {
			show(s, tt, "/settings/"+tab)
			settle(tt)
			for name, value := range slidersIn(t, "Settings, "+tab, tt) {
				sliders[tab+": "+name] = value
			}
		}
		for name, want := range map[string]string{
			"appearance: " + locales.AppearanceTextSize():     "100%",
			"playback: " + locales.EqualizerBalance():         locales.EqualizerBalanceLeft(20),
			"playback: " + locales.EqualizerWidth():           "100%",
			"playback: " + locales.CrossfadeTitle():           locales.CrossfadeOverlapFraction("2.5"),
			"playback: " + locales.EqualizerBandDB("1k"):      "+0",
			"appearance: " + locales.LyricStyleSettingsSize(): "100%",
		} {
			if got, ok := sliders[name]; !ok || got != want {
				t.Errorf("%d wide, the settings' %q reads %q (shown %v), not %q", w, name, got, ok, want)
			}
		}
	}
}

// TestPhoneBarNamesItsSong reads the song of a phone's player bar as TalkBack
// and VoiceOver get it: what plays, and that a press opens it, where it only
// told that it opens Now playing (#1601).
func TestPhoneBarNamesItsSong(t *testing.T) {
	s := newTestShell(t)
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := testerOf(t, s, 390, 844)
	show(s, tt, "/")
	named := func(track int) {
		t.Helper()
		tr := testTracks[track]
		a, ok := tt.AccessByRole(ui.RoleButton, "Now playing: "+tr.Title+", by "+names(tr.Artists))
		if !ok || a.Description != locales.PlayerOpenNowPlaying() {
			t.Errorf("the bar of %q reads %+v (found %v)", tr.Title, a, ok)
		}
	}
	named(0)
	s.p.Next()
	s.settle(t, func(st player.State) bool {
		cur, ok := st.Current()
		return ok && cur.Track.ID == testTracks[1].ID && st.Playing
	})
	tt.Frame()
	named(1)
}

// TestPhoneBarTellsHowItPlays reads the bar of a song and of a station that
// wait for the network: that comes after the whole name, in a language that
// has the artist before the title too, and a station has no artist to name.
func TestPhoneBarTellsHowItPlays(t *testing.T) {
	was := i18n.Locale()
	t.Cleanup(func() { i18n.SetLocaleFunc(func() string { return was }) })
	song := media.Track{ID: "a", Title: "Midnight City", Artists: []media.Ref{{Name: "M83"}}}
	station := media.Track{ID: "b", Title: "Jazz FM", Source: media.SourceRadio}
	s := newTestShell(t)
	s.editPlay(func(st *player.State) { st.Waiting = true })
	for _, c := range []struct {
		locale string
		track  media.Track
		want   string
	}{
		{"en", song, "Now playing: Midnight City, by M83 · waiting for the network"},
		{"en", station, "Now playing: Jazz FM · waiting for the network"},
		{"zh-Hans", song, "正在播放：M83 的 Midnight City · 等待网络"},
	} {
		i18n.SetLocaleFunc(func() string { return c.locale })
		if got := ui.Untrack(func() string { return s.nowPlayingWords(c.track) }); got != c.want {
			t.Errorf("in %s, the bar reads %q, not %q", c.locale, got, c.want)
		}
	}
}

// TestSettingsSlidersReadAsTheirRows: the crossfade's slider reads what its
// row says, with Automix too, whose 0 fades the tracks still; a theme's
// option has its unit; and the pitch reads as the slider moves, before the
// settings are saved.
func TestSettingsSlidersReadAsTheirRows(t *testing.T) {
	value := func(tt *ui.Tester, name string) string {
		t.Helper()
		a, ok := tt.AccessByRole(ui.RoleSlider, name)
		if !ok {
			t.Fatalf("no slider %q", name)
		}
		return a.Value
	}
	for _, automix := range []bool{false, true} {
		for _, secs := range []float64{0, 2.5, 5} {
			s := newTestShell(t)
			s.set.Automix = automix
			s.set.SetCrossfade(secs)
			tt := testerOf(t, s, 1280, 14000)
			show(s, tt, "/settings/playback")
			settle(tt)
			if read := value(tt, locales.CrossfadeTitle()); !tt.HasText(read) {
				t.Errorf("Automix %v at %v: the crossfade reads %q, which its row doesn't say", automix, secs, read)
			}
		}
	}
	s, tt := themed(t, "aurora", settings.LayoutBlend)
	show(s, tt, "/settings/appearance")
	settle(tt)
	units := 0
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleSlider && strings.HasSuffix(a.Value, "px") && tt.HasText(a.Value) {
			units++
		}
	}
	if units == 0 {
		t.Error("no slider of Aurora's options reads with its unit")
	}
	show(s, tt, "/settings/playback")
	settle(tt)
	if err := tt.Focus(locales.PitchOfSongs()); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if got, want := value(tt, locales.PitchOfSongs()), pitchWords(pitchSliderStep); got != want {
		t.Errorf("moved a step, the pitch reads %q, not %q", got, want)
	}
}

// TestSeekWordsAreAsLongAsTheLength: a length a few milliseconds over a
// second reads as the bar shows it.
func TestSeekWordsAreAsLongAsTheLength(t *testing.T) {
	d := 32001 * time.Millisecond
	if got, want := seekWords(1, d), "0:01 of "+clockLength(d); got != want {
		t.Errorf("reads %q, not %q", got, want)
	}
}

// TestRemotePageSlidersReadInWords reads the page that controls another
// computer: how far its song is, and its volume in percent (#1601).
func TestRemotePageSlidersReadInWords(t *testing.T) {
	desk, dt, lap, lt, _ := controlledShellsOf(t, nil)
	deskPlays(t, desk, dt, lap, lt)
	desk.p.SetVolume(0.6)
	untilBoth(t, desk, dt, lap, lt, "its volume in words", func() bool {
		a, _ := lt.AccessByRole(ui.RoleSlider, locales.PlayerVolume())
		return a.Value == "60%"
	})
	length := clockLength(time.Duration(testTracks[0].DurationMs) * time.Millisecond)
	// The page's own, which is before the one of this computer's player bar.
	if a, _ := lt.AccessByRole(ui.RoleSlider, locales.PlayerSeek()); !strings.HasSuffix(a.Value, " of "+length) {
		t.Errorf("its seek bar, of a song %s long, reads %q", length, a.Value)
	}
	slidersIn(t, "the page of another computer", lt)
}

// TestNotchSeekReadsInWords reads the seek bar of the player around a
// Mac's notch (#1601).
func TestNotchSeekReadsInWords(t *testing.T) {
	x := playingNotch(t, testHousing)
	x.openPanel()
	length := clockLength(time.Duration(testTracks[0].DurationMs) * time.Millisecond)
	if got := slidersIn(t, "the notch", x.tt)[locales.PlayerSeek()]; !strings.HasSuffix(got, " of "+length) {
		t.Errorf("its seek bar, of a song %s long, reads %q", length, got)
	}
}
