package main

import (
	"testing"

	"github.com/fzn0x/mixmusic/locales"
)

// TestPhoneNoSidebarRow shows no Icons only in the sidebar in a phone's
// layout, whose tabs along the foot take the sidebar's place, nor finds
// it in a search of the settings (#1106). A tablet as wide as two panes
// or wider shows the rail, and the row, as a computer's window does at
// any width.
func TestPhoneNoSidebarRow(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, c := range []struct {
		phone bool
		w     int
		shows bool
	}{{true, 390, false}, {true, 360, false}, {true, 700, true}, {true, 1180, true}, {false, 390, true}, {false, 1280, true}} {
		onPhone = c.phone
		s := newTestShell(t)
		tt := testerOf(t, s, c.w, 14000)
		show(s, tt, "/settings/appearance")
		if got := tt.HasText(locales.AppearanceIconsOnlySidebar()); got != c.shows {
			t.Errorf("on a phone %v, %d wide, Settings › Appearance shows Icons only in the sidebar %v", c.phone, c.w, got)
		}
		show(s, tt, settingsPath("", "icons only"))
		if none := tt.HasText(locales.SettingsNoMatch("icons only")); none == c.shows {
			t.Errorf("on a phone %v, %d wide, a search for icons only finds nothing %v", c.phone, c.w, none)
		}
	}
}
