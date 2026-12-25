package main

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// TestSettingsRowsFitPhones lays every section of the settings out in
// windows 360 and 392 wide, as phones are, in a layout of cards and in one
// without, on a phone and in a computer's window as narrow, and finds every
// row's controls inside the row (#1117): Lyrics timing's slider and field,
// and the equalizer's Save as…, ran past the screen's edge, beyond what
// settingRow caps (#1104), as did the equalizer's bands, the output device's
// menu and button, the sign-in method's segments and the Discord status's
// preview. Settings that show more controls are on: Automix, which shows its
// longest blend, a lyrics timing, which shows its reset, 8D, which shows its
// turn, and, on a computer, a colour file. The rows of a section are as wide
// as the language's, whose select goes under its description, which takes
// the row's width (#978); what starts left of them, the page's head and the
// groups' titles, is the page's, not a row's.
func TestSettingsRowsFitPhones(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{false, true} {
		onPhone = phone
		for _, layout := range []settings.Layout{settings.LayoutTiles, settings.LayoutBlend} {
			for _, w := range []int{360, 392} {
				s := newTestShell(t)
				st := s.svc.Preferences.Get()
				st.Layout, st.Automix, st.LyricsOffset = layout, true, 350
				st.SoundMood.Mood = settings.Mood8D
				if !phone {
					st.ColorSource = settings.ColorsFile
				}
				if _, err := s.svc.Preferences.Set(st); err != nil {
					t.Fatal(err)
				}
				s.refresh()
				tt := testerOf(t, s, w, tallPage)
				at := fmt.Sprintf("phone %v, %s, %d wide", phone, layout, w)
				show(s, tt, settingsPath("appearance", ""))
				lang, ok := tt.Find(deviceWords(locales.LanguageDescription, locales.LanguageDescriptionDevice))
				if !ok {
					t.Fatalf("%s: no language row: %q", at, tt.Texts())
				}
				for _, tab := range shownSettingsTabs(true) {
					show(s, tt, settingsPath(tab, ""))
					search, ok := tt.AccessByRole(ui.RoleTextField, locales.SettingsSearchLabel())
					if !ok {
						t.Fatalf("%s, %s: no search of the settings", at, tab)
					}
					insideRows(t, s, tt, at+", "+tab, search.Bounds.Y+search.Bounds.H, lang.X, lang.X+lang.W)
				}
			}
		}
	}
}

// TestPhonePagesFit lays the pages of a phone's More tab that hold rows of
// their own, More's and the computers the phone controls, out 360 and 392
// wide, in both layouts, and finds everything on them inside the page's
// gutters (#1117).
func TestPhonePagesFit(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	for _, layout := range []settings.Layout{settings.LayoutTiles, settings.LayoutBlend} {
		for _, w := range []int{360, 392} {
			s := newTestShell(t)
			st := s.svc.Preferences.Get()
			st.Layout = layout
			if _, err := s.svc.Preferences.Set(st); err != nil {
				t.Fatal(err)
			}
			s.refresh()
			tt := testerOf(t, s, w, tallPage)
			for _, path := range []string{morePath, remoteComputersPath} {
				show(s, tt, path)
				insideRows(t, s, tt, fmt.Sprintf("%s, %d wide, %s", layout, w, path), 0, phoneGutter, float32(w-phoneGutter))
			}
		}
	}
}

// tallPage is the height of the windows of TestSettingsRowsFitPhones and
// TestPhonePagesFit: tall, so that every row of a page lays out.
const tallPage = 16000

// insideRows finds every element that tt shows from top to the phone's
// bars at its foot, and from start on, ending by end, where the rows of
// the page end. What starts left of start, as the titles of the settings'
// groups, which start at the page's gutter, left of the rows of a layout
// of cards, is the page's, and so is what is level with those titles, as
// their links.
func insideRows(t *testing.T, s *shell, tt *ui.Tester, at string, top, start, end float32) {
	t.Helper()
	foot := float32(tallPage) - s.phone.foot
	all := tt.AccessAll()
	var heads []ui.Rect
	for _, a := range all {
		if r := a.Bounds; (a.Role == ui.RoleText || a.Role == ui.RoleHeading) && r.Y >= top && r.X < start-8 && r.W > 0 {
			heads = append(heads, r)
		}
	}
	for _, a := range all {
		r := a.Bounds
		if r.W == 0 || r.H == 0 || r.Y < top || r.Y+r.H > foot || r.X < start-0.5 || levelWith(r, heads) {
			continue
		}
		if r.X+r.W > end+0.5 {
			t.Errorf("%s: %q (role %v) at %v runs past the row's end at %v", at, a.Name, a.Role, r, end)
		}
	}
}

// levelWith tells whether r is level with one of rows.
func levelWith(r ui.Rect, rows []ui.Rect) bool {
	for _, o := range rows {
		if r.Y < o.Y+o.H && o.Y < r.Y+r.H {
			return true
		}
	}
	return false
}
