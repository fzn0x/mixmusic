package main

import (
	"fmt"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// qualityChosen is the choice the list named label shows.
func qualityChosen(tt *ui.Tester, label string) string {
	e, _ := tt.AccessByRole(ui.RolePopUpButton, label)
	return e.Value
}

// TestAudioQualityRows chooses the quality of the streams, and the one over
// a metered connection, in Settings › Playback › Audio quality (#1604): on
// a computer, Data saver, Normal and High, each with its kbit/s, and on a
// phone, whose second row is of mobile data, no High, which it can't ask
// for, nor what High waits for. Each row tells what the quality is, and
// keeps the choice.
func TestAudioQualityRows(t *testing.T) {
	saver, normal, high := qualityName(settings.QualitySaver), qualityName(settings.QualityNormal), qualityName(settings.QualityBest)
	for name, device := range map[string]struct {
		phone          bool
		first, metered string
		offered        []string
	}{
		"computer": {false, high, locales.AudioQualityMetered(), []string{saver, normal, high}},
		"phone":    {true, normal, locales.AudioQualityMobile(), []string{saver, normal}},
	} {
		t.Run(name, func(t *testing.T) {
			defer func(was bool) { onPhone = was }(onPhone)
			onPhone = device.phone
			s := newTestShell(t)
			width := map[bool]int{true: 390, false: 1280}[device.phone]
			tt := testerOf(t, s, width, 4000)
			show(s, tt, settingsPath("playback", ""))
			streaming, same := locales.AudioQualityStreaming(), locales.AudioQualitySame()
			if got, on := qualityChosen(tt, streaming), qualityChosen(tt, device.metered); got != device.first || on != same {
				t.Fatalf("at first, %q and %q; want %q and %q: %q", got, on, device.first, same, tt.Texts())
			}
			if waits := tt.HasText(highWaitsText()); waits == device.phone {
				t.Errorf("the page tells what High waits for: %v", waits)
			}
			other := locales.AudioQualityMetered()
			if !device.phone {
				other = locales.AudioQualityMobile()
			}
			if tt.HasText(other) || !tt.HasText(locales.AudioQualityLossless()) {
				t.Errorf("the page shows %q, or not why there is no lossless: %q", other, tt.Texts())
			}
			pick := func(row, choice string) settings.Settings {
				t.Helper()
				clickRole(t, s, tt, ui.RolePopUpButton, row)
				if row == streaming && !device.phone != tt.HasText(high) {
					t.Errorf("the list offers %q: %q", high, tt.Texts())
				}
				click(t, s, tt, choice)
				drain(s)
				tt.Frame()
				if got := qualityChosen(tt, row); got != choice {
					t.Errorf("%s shows %q after %q", row, got, choice)
				}
				return s.svc.Preferences.Get()
			}
			for i, q := range []settings.Quality{settings.QualitySaver, settings.QualityNormal} {
				if set := pick(streaming, device.offered[i]); set.Quality != q || set.OnMetered() != "" {
					t.Errorf("%s saved %q, %q on metered", device.offered[i], set.Quality, set.QualityOnMetered)
				}
				if !tt.HasText(qualityAbout(q, "")) || tt.HasText(highWaitsText()) {
					t.Errorf("%s: the page shows %q", q, tt.Texts())
				}
				if set := pick(device.metered, device.offered[i]); set.OnMetered() != q || set.SaverOnMetered != (q == settings.QualitySaver) || set.Quality != q {
					t.Errorf("%s on metered saved %q, saverOnMetered %v, %q", device.offered[i], set.QualityOnMetered, set.SaverOnMetered, set.Quality)
				}
				if set := pick(device.metered, same); set.OnMetered() != "" || set.SaverOnMetered {
					t.Errorf("%s saved %q on metered", same, set.QualityOnMetered)
				}
			}
			if device.phone {
				return
			}
			// High on the metered connection alone tells what it waits for too.
			if set := pick(device.metered, high); set.OnMetered() != settings.QualityBest || !tt.HasText(highWaitsText()) {
				t.Errorf("High on metered saved %q: %q", set.QualityOnMetered, tt.Texts())
			}
		})
	}
}

// TestStreamFormatRow chooses AAC and Automatic again in Settings › Playback ›
// Audio quality (#1622), on a phone too: the row keeps the choice, and what the
// quality is tells of the format that plays. The search finds the row.
func TestStreamFormatRow(t *testing.T) {
	for _, phone := range []bool{false, true} {
		t.Run(fmt.Sprintf("phone %v", phone), func(t *testing.T) {
			defer func(was bool) { onPhone = was }(onPhone)
			onPhone = phone
			s := newTestShell(t)
			tt := testerOf(t, s, map[bool]int{true: 390, false: 1280}[phone], 4000)
			show(s, tt, settingsPath("playback", ""))
			row, automatic := locales.TrackInfoFormat(), locales.AudioFormatAutomatic()
			if got := qualityChosen(tt, row); got != automatic || !tt.HasText(locales.AudioFormatAbout()) {
				t.Fatalf("at first, Format is %q: %q", got, tt.Texts())
			}
			for _, c := range []struct {
				choice string
				f      settings.Format
			}{{"AAC", settings.FormatAAC}, {automatic, settings.FormatAuto}} {
				clickRole(t, s, tt, ui.RolePopUpButton, row)
				click(t, s, tt, c.choice)
				drain(s)
				tt.Frame()
				if got := s.svc.Preferences.Get().StreamFormat; got != c.f || qualityChosen(tt, row) != c.choice {
					t.Errorf("%s saved %q, and shows %q", c.choice, got, qualityChosen(tt, row))
				}
				for _, q := range s.streamQualities() {
					s.setPref(func(st *settings.Settings) { st.Quality = q })
					s.save()
					redraw(s)
					if !tt.HasText(qualityAbout(q, c.f)) {
						t.Errorf("%s in %s isn't told as %q: %q", q, c.choice, qualityAbout(q, c.f), tt.Texts())
					}
				}
			}
		})
	}
	about := map[string]bool{}
	for _, q := range []settings.Quality{settings.QualitySaver, settings.QualityNormal, settings.QualityBest} {
		for _, f := range []settings.Format{settings.FormatAuto, settings.FormatAAC} {
			about[qualityAbout(q, f)] = true
		}
	}
	if len(about) != 5 { // Data saver is Opus in both
		t.Errorf("the qualities are told as %v", about)
	}
}

// highWaitsText is what the page tells High waits for.
func highWaitsText() string {
	return locales.AudioQualityHighWaits(audioAsAccountTitle(), locales.AudioAsAccountEvery())
}

// TestHighWaits tells what High waits for until Play audio as your account
// is on Every track and somebody is signed in to YouTube Music, and that
// Every track asks for High alone, while neither row chooses it. With
// YouTube Music off, there is no High.
func TestHighWaits(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 4000)
	show(s, tt, settingsPath("playback", ""))
	for _, c := range []struct {
		name             string
		quality, metered settings.Quality
		every, signedIn  bool
		waits, notHigh   bool
	}{
		{"High alone", settings.QualityBest, "", false, true, true, false},
		{"High, signed out", settings.QualityBest, "", true, false, true, false},
		{"High as the account", settings.QualityBest, "", true, true, false, false},
		{"Normal as the account", settings.QualityNormal, "", true, true, false, true},
		{"High on metered as the account", settings.QualitySaver, settings.QualityBest, true, true, false, false},
		{"Normal", settings.QualityNormal, "", false, true, false, false},
	} {
		s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{YouTube: app.YouTubeAccount{SignedIn: c.signedIn}}}
		s.setPref(func(st *settings.Settings) {
			st.Quality, st.AudioAsAccount = c.quality, c.every
			st.SetOnMetered(c.metered)
		})
		s.save()
		redraw(s)
		if got := tt.HasText(highWaitsText()); got != c.waits {
			t.Errorf("%s: tells what High waits for: %v, want %v", c.name, got, c.waits)
		}
		if got := tt.HasText(audioAsAccountDescription() + " " + locales.AudioAsAccountNotHigh()); got != c.notHigh {
			t.Errorf("%s: tells Every track asks for High alone: %v, want %v", c.name, got, c.notHigh)
		}
	}
	s.setPref(func(st *settings.Settings) { st.Quality, st.YouTubeMusicOn = settings.QualityBest, false })
	s.save()
	redraw(s)
	if slices.Contains(s.streamQualities(), settings.QualityBest) || tt.HasText(highWaitsText()) ||
		qualityChosen(tt, locales.AudioQualityStreaming()) != qualityName(settings.QualityNormal) {
		t.Errorf("with YouTube Music off, the page shows %q", tt.Texts())
	}
}

// TestSurroundRowTellsDataSaver tells under 5.1 surround, while it's on,
// that data saver sets it aside, chosen for streaming or for a metered
// connection alone.
func TestSurroundRowTellsDataSaver(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 4000)
	show(s, tt, settingsPath("playback", ""))
	for _, c := range []struct {
		on               bool
		quality, metered settings.Quality
		tells            bool
	}{
		{true, settings.QualityBest, "", false},
		{true, settings.QualitySaver, "", true},
		{true, settings.QualityNormal, settings.QualitySaver, true},
		{false, settings.QualitySaver, "", false},
	} {
		s.setPref(func(st *settings.Settings) {
			st.Surround, st.Quality = c.on, c.quality
			st.SetOnMetered(c.metered)
		})
		s.save()
		redraw(s)
		if got := tt.HasText(locales.SurroundDataSaver()); got != c.tells {
			t.Errorf("5.1 %v, %s, %q on metered: tells %v", c.on, c.quality, c.metered, got)
		}
	}
}

// TestAudioQualityFound finds the rows of the audio's quality by the words
// of their choices, and nothing of them by another word.
func TestAudioQualityFound(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 3000)
	for q, rows := range map[string][2]bool{
		"data saver": {true, true},
		"opus":       {true, false},
		"256":        {true, true},
		"hotspot":    {false, true},
		"best":       {true, false},
		"crossfade":  {false, false},
	} {
		show(s, tt, settingsPath("", q))
		_, streaming := tt.AccessByRole(ui.RolePopUpButton, locales.AudioQualityStreaming())
		_, metered := tt.AccessByRole(ui.RolePopUpButton, locales.AudioQualityMetered())
		if streaming != rows[0] || metered != rows[1] {
			t.Errorf("searching %q finds Streaming %v and the metered connection's %v, want %v", q, streaming, metered, rows)
		}
	}
}
