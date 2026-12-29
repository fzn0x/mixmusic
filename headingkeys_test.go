package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// typeIn types key with mods, as the letter it types: "" for a key that a
// shortcut takes, whose letter the systems type nowhere then.
func typeIn(s *shell, tt *ui.Tester, mods ui.Modifiers, key ui.Key, types string) {
	typeKey(tt, mods, key, types)
	drain(s)
	tt.Frame()
	tt.Frame()
}

// toNext and toPrevious press H and Shift+H, and return the heading that has
// the focus then, "" for none.
func toNext(s *shell, tt *ui.Tester) string {
	typeIn(s, tt, 0, ui.KeyH, "")
	return headingFocused(tt)
}

func toPrevious(s *shell, tt *ui.Tester) string {
	typeIn(s, tt, ui.Shift, ui.KeyH, "")
	return headingFocused(tt)
}

func headingFocused(tt *ui.Tester) string {
	for _, a := range tt.AccessAll() {
		if a.Focused && a.Role == ui.RoleHeading {
			return a.Name
		}
	}
	return ""
}

// headingsRead are the names of the window's headings as the keys go through
// them: the song's, then the others in the order a screen reader reads them.
func headingsRead(tt *ui.Tester) []string {
	all := headingsOf(tt, headSong)
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleHeading && a.Level != headSong {
			all = append(all, a.Name)
		}
	}
	return all
}

// TestHeadingKeys: H goes through the song that plays, the page's headings and
// the side panel's, and round again, and Shift+H back, in each layout and with
// the panel at either side; each comes into view with its ring, under the light
// headings' glow once, and those of the pages kept hidden are passed over
// (#1825).
func TestHeadingKeys(t *testing.T) {
	for _, c := range []struct {
		theme   string
		layout  settings.Layout
		swapped bool
	}{
		{"mix", settings.LayoutBlend, false}, {"mix", settings.LayoutTiles, true}, {"mix", settings.LayoutExpressive, false},
		{"mix", settings.LayoutGlass, false}, {"mix", settings.LayoutGlass, true}, {"terminal", settings.LayoutTiles, false},
	} {
		where := string(c.layout) + " in " + c.theme
		s, tt := themed(t, c.theme, c.layout)
		if c.swapped {
			where += ", its sides swapped"
			s.set.SwapSides = true
			s.save()
		}
		s.showPanel(panelQueue)
		show(s, tt, "/library")
		settle(tt)
		show(s, tt, "/settings/appearance")
		settle(tt)
		want := headingsRead(tt)
		if len(want) < 6 || want[0] != testTracks[1].Title || !slices.Contains(want, s.lk.words(locales.PanelUpNext())) {
			t.Fatalf("%s: the headings are %q", where, want)
		}
		for i := range len(want) + 1 {
			if got := toNext(s, tt); got != want[i%len(want)] {
				t.Fatalf("%s: H, pressed %d times, goes to %q, not %q of %q", where, i+1, got, want[i%len(want)], want)
			}
			if a, ok := headingWithFocus(tt); !ok || a.Bounds.H < min(a.UnclippedBounds.H, 1) || a.Bounds.Y < 0 || a.Bounds.Y+a.Bounds.H > 1400 {
				t.Errorf("%s: %q isn't in view: %v", where, a.Name, a.Bounds)
			}
		}
		for i := len(want) - 1; i >= 0; i-- {
			if got := toPrevious(s, tt); got != want[i] {
				t.Fatalf("%s: Shift+H goes to %q, not %q of %q", where, got, want[i], want)
			}
		}
		accessible(t, where, tt)
	}
}

func headingWithFocus(tt *ui.Tester) (ui.AccessInfo, bool) {
	for _, a := range tt.AccessAll() {
		if a.Focused && a.Role == ui.RoleHeading {
			return a, true
		}
	}
	return ui.AccessInfo{}, false
}

// TestHeadingKeysFromAControl: from a control, H and Shift+H go to the headings
// after and before it, whether Tab or a click brought the focus there; and Tab
// goes on from a heading to the controls under it.
func TestHeadingKeysFromAControl(t *testing.T) {
	s := playing(t)
	tt := testerOf(t, s, 1280, 1400)
	s.showPanel(panelQueue)
	show(s, tt, "/settings/appearance")
	settle(tt)
	all := headingsRead(tt)
	layout := slices.Index(all, s.lk.words(locales.AppearanceLayoutTitle()))
	if layout < 2 || layout+1 >= len(all) {
		t.Fatalf("the headings are %q", all)
	}
	for range layout + 1 {
		toNext(s, tt)
	}
	if got := headingFocused(tt); got != all[layout] {
		t.Fatalf("H goes to %q, not %q", got, all[layout])
	}
	typeIn(s, tt, 0, ui.KeyTab, "")
	in, ok := controlFocused(tt)
	if head, _ := tt.AccessByRole(ui.RoleHeading, all[layout]); !ok || in.UnclippedBounds.Y < head.UnclippedBounds.Y {
		t.Fatalf("Tab goes from %q to %+v", all[layout], in)
	}
	if got := toNext(s, tt); got != all[layout+1] {
		t.Errorf("from %q, H goes to %q, not %q", in.Name, got, all[layout+1])
	}
	tt.ClickAt(middleOf(in))
	drain(s)
	settle(tt)
	if got := toPrevious(s, tt); got != all[layout] {
		t.Errorf("from %q clicked, Shift+H goes to %q, not %q", in.Name, got, all[layout])
	}

	// From the player bar's controls, on to the page.
	tabTo(t, tt, locales.PlayerNext(), "")
	if got := toNext(s, tt); got != all[1] {
		t.Errorf("from Next, H goes to %q, not %q", got, all[1])
	}
	tabTo(t, tt, locales.PlayerNext(), "")
	if got := toPrevious(s, tt); got != all[0] {
		t.Errorf("from Next, Shift+H goes to %q, not %q", got, all[0])
	}
	// Round to the panel's last, and from a control of the panel to its title.
	title := s.lk.words(locales.PanelUpNext())
	for range len(all) - slices.Index(all, title) {
		toPrevious(s, tt)
	}
	if got := headingFocused(tt); got != title {
		t.Fatalf("Shift+H goes round to %q, not %q", got, title)
	}
	typeIn(s, tt, 0, ui.KeyTab, "")
	if in, ok := controlFocused(tt); !ok || in.Role == ui.RoleHeading {
		t.Fatalf("Tab goes from %q to %+v", title, in)
	}
	if got := toPrevious(s, tt); got != title {
		t.Errorf("from the panel's first control, Shift+H goes to %q, not %q", got, title)
	}
}

// controlFocused is the control that has the focus.
func controlFocused(tt *ui.Tester) (ui.AccessInfo, bool) {
	for _, a := range tt.AccessAll() {
		if a.Focused {
			return a, true
		}
	}
	return ui.AccessInfo{}, false
}

func middleOf(a ui.AccessInfo) ui.Point {
	return ui.Point{X: a.Bounds.X + a.Bounds.W/2, Y: a.Bounds.Y + a.Bounds.H/2}
}

// TestHeadingKeysStay: a heading keeps the focus as what holds it is made again,
// as the player bar for the next song, Home as it loads and Settings as it saves.
func TestHeadingKeysStay(t *testing.T) {
	s := playing(t)
	tt := testerOf(t, s, 1280, 900)
	show(s, tt, "/library")
	settle(tt)
	if got := toNext(s, tt); got != testTracks[0].Title {
		t.Fatalf("H goes to %q", got)
	}
	s.p.Next()
	s.settle(t, func(st player.State) bool { return st.Index == 1 })
	drain(s)
	settle(tt)
	if got := headingFocused(tt); got != testTracks[1].Title {
		t.Errorf("with the next song, the focus is on %q", got)
	}
	show(s, tt, "/")
	settle(tt)
	toNext(s, tt)
	home := toNext(s, tt)
	s.touch()
	s.touch()
	drain(s)
	settle(tt)
	if got := headingFocused(tt); home == "" || got != home {
		t.Errorf("Home made again, the focus goes from %q to %q", home, got)
	}
	show(s, tt, "/settings/appearance")
	settle(tt)
	toNext(s, tt)
	toNext(s, tt)
	section := toNext(s, tt)
	s.setPref(func(st *settings.Settings) { st.SwapSides = !st.SwapSides })
	drain(s)
	settle(tt)
	if got := headingFocused(tt); section == "" || got != section {
		t.Errorf("a setting saved, the focus goes from %q to %q", section, got)
	}
}

// TestHeadingKeysWait: H types in a field, goes nowhere behind a dialog and the
// full-screen lyrics, and nowhere in a page with no headings; run from the
// command palette, the commands go on from where the focus was.
func TestHeadingKeysWait(t *testing.T) {
	s := playing(t)
	lines := []lyrics.Line{{Text: "one"}, {TimeMs: 10000, Text: "two"}}
	s.loads["lyrics:"+testTracks[0].ID] = &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{Synced: true, Source: "LRCLIB", Language: "en", Lines: lines}}
	tt := testerOf(t, s, 1280, 900)
	show(s, tt, "/library")
	settle(tt)
	song, page := toNext(s, tt), toNext(s, tt)
	if song != testTracks[0].Title || !strings.EqualFold(page, locales.RailLibrary()) {
		t.Fatalf("H goes to %q, then to %q", song, page)
	}
	s.runCommand("view.palette")
	drain(s)
	settle(tt)
	tt.Type("next heading")
	drain(s)
	tt.Frame()
	tt.Key(0, ui.KeyDown) // the first row searches for the words
	tt.Key(0, ui.KeyEnter)
	drain(s)
	settle(tt)
	if got := headingFocused(tt); s.paletteOpen.Peek() || got == "" || got == page {
		t.Errorf("the palette's Next heading goes from %q to %q", page, got)
	}

	s.focusSearch()
	tt.Frame()
	typeIn(s, tt, 0, ui.KeyH, "h")
	typeIn(s, tt, 0, ui.KeySlash, "/")
	typeIn(s, tt, 0, ui.KeyK, "k")
	if got := s.query; got != "h/k" || headingFocused(tt) != "" || !s.p.State().Playing {
		t.Errorf("in the search box, the keys type %q, go to %q; playing: %v", got, headingFocused(tt), s.p.State().Playing)
	}

	show(s, tt, "/library")
	settle(tt)
	toNext(s, tt)
	s.toggleStage()
	drain(s)
	settle(tt)
	if !s.stageOpen().Peek() {
		t.Fatal("no full-screen lyrics")
	}
	if got := toNext(s, tt); got != "" {
		t.Errorf("over the full-screen lyrics, H goes to %q behind them", got)
	}
}

// TestHeadingKeysInFullPlayer goes from the song to the column's title.
func TestHeadingKeysInFullPlayer(t *testing.T) {
	s := playing(t)
	tt := testerOf(t, s, 1600, 1000)
	show(s, tt, "/library")
	settle(tt)
	openFull(s, tt)
	want := headingsRead(tt)
	if len(want) < 2 {
		t.Fatalf("the headings are %q", want)
	}
	for i := range len(want) + 1 {
		if got := toNext(s, tt); got != want[i%len(want)] {
			t.Errorf("H, pressed %d times, goes to %q, not %q", i+1, got, want[i%len(want)])
		}
	}
}

// TestYouTubesKeys: YouTube's keys work beside MixMusic's own, show with them in
// Settings, where the search finds them, and go to the command the user, or a
// plugin, gives them to.
func TestYouTubesKeys(t *testing.T) {
	s := playing(t)
	tt := testerOf(t, s, 1280, 900)
	show(s, tt, "/library")
	settle(tt)
	typeIn(s, tt, 0, ui.KeyK, "")
	s.settle(t, func(st player.State) bool { return !st.Playing })
	typeIn(s, tt, 0, ui.KeyK, "")
	s.settle(t, func(st player.State) bool { return st.Playing })
	typeIn(s, tt, ui.Shift, ui.KeyN, "")
	s.settle(t, func(st player.State) bool { return st.Index == 1 && st.Playing })
	was := s.p.State().Position
	typeIn(s, tt, 0, ui.KeyL, "")
	s.settle(t, func(st player.State) bool { return st.Position >= was+9 })
	typeIn(s, tt, 0, ui.KeyJ, "")
	s.settle(t, func(st player.State) bool { return st.Position < was+9 })
	toggle := command{id: "player.toggle", shortcut: "Space"}
	if got := s.shortcutsLabel(toggle); got != "Space, K" {
		t.Errorf("Settings shows %q", got)
	}
	s.setPref(func(st *settings.Settings) {
		st.Shortcuts = map[string]string{"player.mute": "K", "player.shuffle": "H"}
	})
	show(s, tt, "/library")
	settle(tt)
	if got := s.shortcutsLabel(toggle); got != "Space" {
		t.Errorf("with K given to Mute, Play or pause shows %q", got)
	}
	muted, shuffled := s.p.State().Muted, s.p.State().Shuffle
	typeIn(s, tt, 0, ui.KeyK, "")
	typeIn(s, tt, 0, ui.KeyH, "")
	s.settle(t, func(st player.State) bool { return st.Muted != muted && st.Shuffle != shuffled && st.Playing })
	if got := headingFocused(tt); got != "" {
		t.Errorf("H, given to Shuffle, goes to %q", got)
	}
	// Keys of the user's for the command take the place of all its own.
	s.setPref(func(st *settings.Settings) { st.Shortcuts = map[string]string{"player.toggle": "Mod+P"} })
	if got := s.shortcutsOf(toggle); !slices.Equal(got, []string{"Mod+P"}) {
		t.Errorf("with keys of the user's, Play or pause has %q", got)
	}
	if got := s.shortcutsLabel(command{id: "player.radio"}); got != "" {
		t.Errorf("a command with no keys shows %q", got)
	}

	show(s, tt, "/settings/shortcuts")
	settle(tt)
	if !tt.HasText(shortcutLabel("Shift+H")) || !tt.HasText(shortcutLabel("Mod+F")+", /") {
		t.Errorf("Settings doesn't show the keys: %q", tt.Texts())
	}
	s.findSettings("", "shift+n")
	drain(s)
	settle(tt)
	if !tt.HasText(locales.CmdPlayerNext()) || tt.HasText(locales.CmdPlayerPrevious()) {
		t.Errorf("the search for shift+n finds %q", tt.Texts())
	}
	show(s, tt, "/library")
	settle(tt)
	typeIn(s, tt, 0, ui.KeyTab, "")
	typeIn(s, tt, 0, ui.KeySlash, "")
	if !s.searchBox.Focused() || s.query != "" {
		t.Errorf("/ goes to the search box: %v, which holds %q", s.searchBox.Focused(), s.query)
	}
}
