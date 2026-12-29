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
	return headingRead(tt)
}

func toPrevious(s *shell, tt *ui.Tester) string {
	typeIn(s, tt, ui.Shift, ui.KeyH, "")
	return headingRead(tt)
}

func headingRead(tt *ui.Tester) string {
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
	if got := headingRead(tt); got != all[layout] {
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
	if got := headingRead(tt); got != title {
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

// TestHeadingKeysFromASlider: from a slider, H and Shift+H go to the headings
// after and before it, not to the page's first ones.
func TestHeadingKeysFromASlider(t *testing.T) {
	for _, c := range []struct {
		page, slider string
		back         bool
	}{
		{"/settings/appearance", locales.AppearanceTextSize(), false}, {"/settings/appearance", locales.AppearanceTextSize(), true},
		{"/settings/playback", locales.CrossfadeTitle(), false}, {"/settings/playback", locales.CrossfadeTitle(), true},
	} {
		s := playing(t)
		tt := testerOf(t, s, 1280, 1400)
		s.showPanel("")
		show(s, tt, c.page)
		settle(tt)
		in, _ := controlFocused(tt)
		for i := 0; in.Role != ui.RoleSlider || in.Name != c.slider; i++ {
			if i == 150 {
				t.Fatalf("%s: Tab doesn't reach %q", c.page, c.slider)
			}
			typeIn(s, tt, 0, ui.KeyTab, "")
			in, _ = controlFocused(tt)
		}
		var before, after string
		for _, a := range tt.AccessAll() {
			switch {
			case a.Role != ui.RoleHeading || a.Level == headSong:
			case a.UnclippedBounds.Y <= in.UnclippedBounds.Y:
				before = a.Name
			case after == "":
				after = a.Name
			}
		}
		if title := headingsOf(tt, headTitle); before == title[0] || after == "" {
			t.Fatalf("%s: %q is between %q and %q", c.page, c.slider, before, after)
		}
		got, want := "", after
		if c.back {
			got, want = toPrevious(s, tt), before
		} else {
			got = toNext(s, tt)
		}
		if got != want {
			t.Errorf("%s: from %q, back %v, the key goes to %q, not %q", c.page, c.slider, c.back, got, want)
		}
	}
}

// TestHeadingsOfUpNext: from a heading of the queue, Tab and Down go on to the
// entry under it, and Up to the one above.
func TestHeadingsOfUpNext(t *testing.T) {
	s := newTestShell(t)
	s.p.PlayTracks(testTracks, 1)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := testerOf(t, s, 1280, 1000)
	show(s, tt, "/library")
	s.showPanel(panelQueue)
	drain(s)
	settle(tt)
	now, volume := s.lk.words(locales.NowPlayingTitle()), s.p.State().Volume
	for _, c := range []struct {
		key ui.Key
		to  string
	}{{ui.KeyTab, testTracks[1].Title}, {ui.KeyDown, testTracks[1].Title}, {ui.KeyUp, testTracks[0].Title}} {
		for range len(headingsRead(tt)) + 1 {
			if toNext(s, tt) == now {
				break
			}
		}
		if got := headingRead(tt); got != now {
			t.Fatalf("H goes round to %q, never to %q of %q", got, now, headingsRead(tt))
		}
		typeIn(s, tt, 0, c.key, "")
		settle(tt)
		if in, ok := controlFocused(tt); !ok || !strings.HasPrefix(in.Name, c.to) {
			t.Errorf("from %q, key %v goes to %+v, not %q", now, c.key, in, c.to)
		}
	}
	if got := s.p.State().Volume; got != volume {
		t.Errorf("the arrows set the volume to %v", got)
	}

	// The window made again, as for a new look, leaves the focus on the heading.
	if got := toPrevious(s, tt); got != "" && got != now {
		toNext(s, tt)
	}
	for i := 0; headingRead(tt) != now && i < 20; i++ {
		toNext(s, tt)
	}
	s.layout.Set(s.layout.Peek() + 1)
	drain(s)
	settle(tt)
	if in, _ := controlFocused(tt); in.Name != now {
		t.Errorf("with the window made again, the focus goes from %q to %q", now, in.Name)
	}
	// A click on it leaves the arrows to the window.
	in, _ := controlFocused(tt)
	tt.ClickAt(middleOf(in))
	typeIn(s, tt, 0, ui.KeyDown, "")
	s.settle(t, func(st player.State) bool { return st.Volume < volume })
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
	if got := headingRead(tt); got != testTracks[1].Title {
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
	if got := headingRead(tt); home == "" || got != home {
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
	if got := headingRead(tt); section == "" || got != section {
		t.Errorf("a setting saved, the focus goes from %q to %q", section, got)
	}
}

// TestHeadingKeysWait: H types in a field, and goes nowhere behind a dialog, from
// a popover open and behind the full-screen lyrics; run from the command palette,
// the commands go on from where the focus was.
func TestHeadingKeysWait(t *testing.T) {
	s := playing(t)
	lines := []lyrics.Line{{Text: "one"}, {TimeMs: 10000, Text: "two"}}
	s.loads["lyrics:"+testTracks[0].ID] = &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{Synced: true, Source: "LRCLIB", Language: "en", Lines: lines}}
	tt := testerOf(t, s, 1280, 900)
	show(s, tt, "/library")
	settle(tt)
	song, page := toNext(s, tt), toNext(s, tt)
	all := headingsRead(tt)
	if song != testTracks[0].Title || !strings.EqualFold(page, locales.RailLibrary()) || len(all) < 3 {
		t.Fatalf("H goes to %q, then to %q, of %q", song, page, all)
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
	if got := headingRead(tt); s.paletteOpen.Peek() || got != all[2] {
		t.Errorf("the palette's Next heading goes from %q to %q, not %q", page, got, all[2])
	}

	click(t, s, tt, "Speed")
	settle(tt)
	if got := toNext(s, tt); got != "" {
		t.Errorf("from the button of a popover open, H goes to %q behind it", got)
	}
	typeIn(s, tt, 0, ui.KeyTab, "")
	in, ok := controlFocused(tt)
	if !ok || in.Role != ui.RoleMenuItemRadio {
		t.Fatalf("in the speed's popover, the focus is on %+v", in)
	}
	toNext(s, tt)
	if now, _ := controlFocused(tt); now.Name != in.Name {
		t.Errorf("from %q in a popover, H goes to %q behind it", in.Name, now.Name)
	}
	tt.Key(0, ui.KeyEscape)
	drain(s)
	settle(tt)

	toNext(s, tt)
	s.resetting.Set(true)
	drain(s)
	settle(tt)
	if got := toNext(s, tt); got != "" || !tt.HasText(s.lk.words(locales.DesktopSettingsResetTitle())) {
		t.Errorf("behind a dialog, H goes to %q", got)
	}
	s.resetting.Set(false)
	drain(s)
	settle(tt)

	s.focusSearch()
	tt.Frame()
	typeIn(s, tt, 0, ui.KeyH, "h")
	typeIn(s, tt, 0, ui.KeySlash, "/")
	typeIn(s, tt, 0, ui.KeyK, "k")
	if got := s.query; got != "h/k" || headingRead(tt) != "" || !s.p.State().Playing {
		t.Errorf("in the search box, the keys type %q, go to %q; playing: %v", got, headingRead(tt), s.p.State().Playing)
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
	if got := headingRead(tt); got != "" {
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

	s.setPref(func(st *settings.Settings) { st.Shortcuts = nil })
	installPlugin(t, s, "keyed", `
export default function activate(api) {
  api.commands.register({ id: "k", title: "a key of its own", shortcut: "K", run() { api.ui.toast("the plugin ran") } });
  api.ui.toast("the plugin is ready");
}`, nil)
	runPlugins(t, s, "keyed")
	// Told after the command, which the window has the keys of then.
	until(t, s, tt, "the plugin's command", func() bool { return tt.HasText("the plugin is ready") })
	settle(tt)
	if got := s.shortcutsLabel(toggle); got != "Space" {
		t.Errorf("with K a plugin's, Play or pause shows %q", got)
	}
	plays := s.p.State().Playing
	typeIn(s, tt, 0, ui.KeyK, "")
	until(t, s, tt, "what the plugin's K runs", func() bool { return tt.HasText("the plugin ran") })
	if s.p.State().Playing != plays {
		t.Error("K, a plugin's, plays or pauses")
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
