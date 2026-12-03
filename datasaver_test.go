package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

// TestPhoneSaverOnMobile shows a phone the switch of data saver on mobile
// data (#914), off at first, and keeps it as turned on and off; a computer's
// Playback has no such switch.
func TestPhoneSaverOnMobile(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s := newTestShell(t)
	tt := testerOf(t, s, 390, 4000)
	show(s, tt, settingsPath("playback", ""))
	if !tt.HasText(locales.PlaybackSaverOnMobile()) || !tt.HasText(locales.PlaybackSaverOnMobileDesc()) {
		t.Fatalf("a phone's Playback shows %q", tt.Texts())
	}
	if s.set.SaverOnMetered {
		t.Fatal("data saver on mobile data is on at first")
	}
	// The keyboard reaches the switch, which carries the row's title.
	label := locales.PlaybackSaverOnMobile()
	focused := func() bool { return tt.Focused(label) && !tt.Focused(locales.PlaybackSaverOnMobileDesc()) }
	for i := 0; i < 200 && !focused(); i++ {
		tt.Key(0, ui.KeyTab)
	}
	if !focused() {
		t.Fatalf("Tab doesn't reach the switch: %q", tt.Texts())
	}
	for _, want := range []bool{true, false} {
		tt.Key(0, ui.KeySpace)
		s.drain()
		tt.Frame()
		if got := s.svc.Preferences.Get().SaverOnMetered; got != want {
			t.Errorf("the switch left data saver on mobile data %v, not %v", got, want)
		}
	}

	onPhone = false
	c := newTestShell(t)
	ct := testerOf(t, c, 1280, 4000)
	show(c, ct, settingsPath("playback", ""))
	if ct.HasText(locales.PlaybackSaverOnMobile()) {
		t.Error("a computer shows data saver on mobile data")
	}
}
