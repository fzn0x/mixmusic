package main

import (
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

// namesKeys tells whether text names a key of a keyboard: with a
// modifier, as Alt+Up and Ctrl+=, or Shift, or an arrow key.
func namesKeys(text string) bool {
	for _, key := range []string{"Alt+", "Ctrl+", " Alt ", "Shift", "⌘", "⌥", "← key", "→ key"} {
		if strings.Contains(text, key) {
			return true
		}
	}
	return false
}

// macKeysIn is text with its keys named as this computer's keyboard
// names them, as the window shows them: Option for Alt on macOS (#1299).
func macKeysIn(text string) string { return nameKeys(runtime.GOOS, text) }

// showsWhole tells whether the window shows text, whole: a text that
// holds it, as the zoom's with its keys holds the one without, isn't it.
func showsWhole(tt *ui.Tester, text string) bool { return slices.Contains(tt.Texts(), text) }

// keysText is a text that names keys on a computer, and the one a phone
// shows in its place, on the page at path.
type keysText struct{ path, keys, touch string }

// keysTexts are the texts that named keys on phones (#1106), and what
// phones show in their place: Edit home's and Edit tabs' hints, Lyrics
// sources, the skips of episodes and the zoom in Settings, and the import
// of playlists, which a phone takes no files dropped on.
func keysTexts(s *shell) []keysText {
	return []keysText{
		{"/", macKeysIn(locales.HomeEditHint()), locales.HomeEditHintTouch()},
		{"/library", macKeysIn(locales.LibraryEditTabsHint()), locales.LibraryEditTabsHintTouch()},
		{"/settings/playback", macKeysIn(locales.LyricsSourcesAbout()), locales.LyricsSourcesAboutTouch()},
		{"/settings/playback", macKeysIn(locales.SpeedSkipBackAbout()), locales.SpeedSkipBackAboutTouch()},
		{"/settings/playback", macKeysIn(locales.SpeedSkipForwardAbout()), locales.SpeedSkipForwardAboutTouch()},
		{"/settings/appearance", locales.MenuZoomDescription() + " " + s.zoomKeys(), locales.MenuZoomDescription()},
		{importPagePath, locales.PlaylistImportIntro(), locales.PlaylistImportIntroPhone()},
	}
}

// TestPhoneTextsNameNoKeys shows a phone, which no keyboard is attached
// to, no text that names keys (#1106): Edit home's hint and Lyrics
// sources tell to drag a row, with no Alt+Up, and the zoom names no Ctrl+=.
// A computer's window as narrow names them.
func TestPhoneTextsNameNoKeys(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, c := range []struct {
		phone bool
		size  [2]int
	}{{true, testPhones[0]}, {true, testPhones[1]}, {false, testPhones[0]}} {
		onPhone = c.phone
		s := newTestShell(t)
		// Tall, so that every row of a section lays out.
		tt := testerOf(t, s, c.size[0], 14000)
		s.homeEditing().Set(true)
		s.tabsEditing().Set(true)
		for _, text := range keysTexts(s) {
			show(s, tt, text.path)
			want, not := text.keys, text.touch
			if c.phone {
				want, not = not, want
			}
			if !showsWhole(tt, want) || showsWhole(tt, not) {
				t.Errorf("on a phone %v at %v, %s shows %q %v and %q %v", c.phone, c.size, text.path,
					want, showsWhole(tt, want), not, showsWhole(tt, not))
			}
			for _, shown := range tt.Texts() {
				if c.phone && namesKeys(shown) {
					t.Errorf("at %v, %s names keys: %q", c.size, text.path, shown)
				}
			}
		}
	}
}

// TestPhoneManageTagsNameNoKeys tells on a phone to drag a tag in Manage
// tags, with no Alt and the arrows (#1106), which a computer names.
func TestPhoneManageTagsNameNoKeys(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{false, true} {
		onPhone = phone
		s := libraryShell(t)
		ids := makeMixes(t, s, "Night drive")
		makeTag(t, s, "Evenings", "indigo", mixMark(ids, "Night drive"))
		tt := testerOf(t, s, testPhones[0][0], testPhones[0][1])
		show(s, tt, "/library/mixes")
		s.openManageTags()
		tt.Frame()
		want, not := macKeysIn(locales.LibraryTagsManageHint()), locales.LibraryTagsManageHintTouch()
		if phone {
			want, not = not, want
		}
		if !showsWhole(tt, want) || showsWhole(tt, not) {
			t.Errorf("on a phone %v, Manage tags shows %q %v and %q %v: %q", phone, want, showsWhole(tt, want), not, showsWhole(tt, not), tt.Texts())
		}
	}
}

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

// TestTabletTextsFollowTheKeyboard names keys on a tablet once a keyboard
// is attached, as its palette's button does (#898, #1106): before, Lyrics
// sources and the zoom name none, and neither does the tooltip of Refresh
// this page; after a Tab, they name them.
func TestTabletTextsFollowTheKeyboard(t *testing.T) {
	s, tt := tabletShell(t, 1180, 820)
	tt.Resize(1180, 14000)
	// The tip is the button's description only where it says more than its
	// name, which screen readers read first (egoist/mygo#4434).
	refreshTip := func() string {
		a, ok := tt.AccessByRole(ui.RoleButton, locales.RefreshThisPage())
		if !ok {
			t.Fatalf("no button %q: %q", locales.RefreshThisPage(), tt.Texts())
		}
		return a.Description
	}
	var texts []keysText
	for _, text := range keysTexts(s) {
		if strings.HasPrefix(text.path, "/settings/") {
			texts = append(texts, text)
		}
	}
	for _, keyboard := range []bool{false, true} {
		if keyboard {
			tt.Key(0, ui.KeyTab)
			tt.Frame()
		}
		for _, text := range texts {
			show(s, tt, text.path)
			want := text.touch
			if keyboard {
				want = text.keys
			}
			if !showsWhole(tt, want) {
				t.Errorf("with a keyboard %v, %s doesn't show %q", keyboard, text.path, want)
			}
		}
		if got := refreshTip() != ""; got != keyboard {
			t.Errorf("with a keyboard %v, Refresh this page's tip %q names keys %v", keyboard, refreshTip(), got)
		}
	}
}

// TestTabletLyricsTimingTips names Shift in the tips of the timing of the
// lyrics, which screen readers read, on a tablet once a keyboard is
// attached, and not before (#1106).
func TestTabletLyricsTimingTips(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	_, tt := sungIn(t, "en", lanternLines, 59*time.Second)
	for _, keyboard := range []bool{false, true} {
		if keyboard {
			tt.Key(0, ui.KeyTab)
			tt.Frame()
		}
		for _, b := range []struct{ name, keys, touch string }{
			{locales.LyricsTimingEarlier(), locales.LyricsTimingEarlierTip(), locales.LyricsTimingEarlierTipTouch()},
			{locales.LyricsTimingLater(), locales.LyricsTimingLaterTip(), locales.LyricsTimingLaterTipTouch()},
		} {
			a, ok := tt.AccessByRole(ui.RoleButton, b.name)
			if !ok {
				t.Fatalf("no button %q: %q", b.name, tt.Texts())
			}
			want := b.touch
			if keyboard {
				want = b.keys
			}
			if a.Description != want {
				t.Errorf("with a keyboard %v, %s's tip is %q, want %q", keyboard, b.name, a.Description, want)
			}
		}
	}
}

// TestPhoneChartsNameNoKeys tells screen readers of the arrow keys of
// Stats' chart on a computer, and not on a phone without a keyboard
// (#1106).
func TestPhoneChartsNameNoKeys(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{false, true} {
		onPhone = phone
		s := statsShell(t)
		tt := testerOf(t, s, testPhones[0][0], 3200)
		show(s, tt, "/stats")
		// The week before statsNow's has the plays.
		click(t, s, tt, "week")
		click(t, s, tt, locales.StatsEarlier())
		a, ok := tt.AccessNamed(locales.StatsMinutesLabel())
		if !ok {
			t.Fatalf("no chart %q: %q", locales.StatsMinutesLabel(), tt.Texts())
		}
		if got := a.Description == locales.StatsArrowKeys(); got == phone {
			t.Errorf("on a phone %v, the chart tells of the arrow keys %v: %q", phone, got, a.Description)
		}
	}
}

// TestPhoneLyricsSizeNamesTheSheet tells, under Lyrics size in a phone's
// layout, of the now playing sheet the lyrics show in there, not of the
// panel and the mini player it has none of (#1118). A tablet as wide as a
// computer's layout, and a computer's window as narrow as a phone's, tell
// of them.
func TestPhoneLyricsSizeNamesTheSheet(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, c := range []struct {
		phone bool
		w     int
		sheet bool
	}{{true, testPhones[0][0], true}, {true, testPhones[1][0], true}, {true, 1180, false}, {false, testPhones[0][0], false}} {
		onPhone = c.phone
		s := newTestShell(t)
		tt := testerOf(t, s, c.w, 14000)
		show(s, tt, "/settings/playback")
		want, not := locales.LyricsLookSizeDesc(), locales.LyricsLookSizeDescPhone()
		if c.sheet {
			want, not = not, want
		}
		if !showsWhole(tt, want) || showsWhole(tt, not) {
			t.Errorf("on a phone %v, %d wide, Lyrics size tells %q %v and %q %v", c.phone, c.w,
				want, showsWhole(tt, want), not, showsWhole(tt, not))
		}
	}
}
