package main

import (
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// asTV has the tests run as on a TV, its remote's presses of Tab kept, and
// tells whether its OK was set to press as Enter, until they end.
func asTV(t *testing.T) (tabs *[]bool, started *bool) {
	t.Helper()
	wasTV, wasPress, wasStart, wasPhone := television, pressTab, startRemote, onPhone
	tabs, started = new([]bool), new(bool)
	television = func() bool { return true }
	pressTab = func(back bool) { *tabs = append(*tabs, back) }
	startRemote = func() { *started = true }
	onPhone = true
	t.Cleanup(func() { television, pressTab, startRemote, onPhone = wasTV, wasPress, wasStart, wasPhone })
	return tabs, started
}

// TestTVRemote: on a TV (#1014), the remote's arrows, which neither a
// focus group nor a text field takes, press Tab, Down and Right forward
// and Up and Left back, rather than seek and set the volume as on a
// computer (TestArrowKeys). Its OK presses as Enter does. They aren't a
// keyboard's: no shortcut's keys show. The focus ring is wider.
func TestTVRemote(t *testing.T) {
	tabs, started := asTV(t)
	s := newTestShell(t)
	s.p.PlayTracks(testTracks, 0)
	s.p.SetVolume(0.5)
	s.settle(t, func(st player.State) bool { return st.Playing && st.Volume == 0.5 })
	// A TV's screen, 960 by 540 DIPs.
	tt := testerOf(t, s, 960, 540)
	show(s, tt, "/")
	before := s.p.State()
	for _, key := range []ui.Key{ui.KeyDown, ui.KeyUp, ui.KeyRight, ui.KeyLeft} {
		tt.Key(0, key)
		tt.Frame()
	}
	if want := []bool{false, true, false, true}; !slices.Equal(*tabs, want) {
		t.Errorf("the arrows pressed Tab back: %v, want %v", *tabs, want)
	}
	if !*started {
		t.Error("the remote's OK doesn't press as Enter")
	}
	time.Sleep(50 * time.Millisecond)
	drain(s)
	sought(s)
	if after := s.p.State(); after.Volume != before.Volume || after.Position >= before.Position+5*time.Second {
		t.Errorf("the arrows ran their commands: volume %v to %v, at %v then %v", before.Volume, after.Volume, before.Position, after.Position)
	}
	if s.showsKeys() {
		t.Error("the remote's arrows show the keys of shortcuts")
	}
	if w := s.lk.theme.FocusRingWidth; w != tvFocusRing {
		t.Errorf("the focus ring is %v wide on a TV", w)
	}
}

// remotePresses is how the remote's arrows, Down, Up, Right and Left, press Tab
// in tt: "on", "back", or "" for one that something takes.
func remotePresses(s *shell, tt *ui.Tester, tabs *[]bool) [4]string {
	var got [4]string
	for i, key := range []ui.Key{ui.KeyDown, ui.KeyUp, ui.KeyRight, ui.KeyLeft} {
		*tabs = nil
		tt.Key(0, key)
		drain(s)
		tt.Frame()
		for _, back := range *tabs {
			got[i] += map[bool]string{false: "on", true: "back"}[back]
		}
	}
	return got
}

// TestTVRemoteReachesDialogs: the arrows move the focus over the window too, on
// the full-screen lyrics and in a dialog, once for each press, and in the window
// again as those close.
func TestTVRemoteReachesDialogs(t *testing.T) {
	tabs, _ := asTV(t)
	s := newTestShell(t)
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	open := ui.NewSignal(false)
	testerOf(t, s, 960, 540)
	tt := newTester(t, s, func() {
		s.view()
		s.confirm("ask", open, "Title", "Message", "Do it", func() {})
	}, 960, 540)
	show(s, tt, "/")
	check := func(where string) {
		t.Helper()
		drain(s)
		tt.Frame()
		tt.Advance(time.Second)
		if got, want := remotePresses(s, tt, tabs), [4]string{"on", "back", "on", "back"}; got != want {
			t.Errorf("%s, the arrows press Tab %q, not %q", where, got, want)
		}
	}
	check("on the page")
	s.toggleStage()
	check("on the full-screen lyrics")
	s.toggleStage()
	check("on the page after the lyrics")
	open.Set(true)
	check("in a dialog")
	open.Set(false)
	check("on the page after the dialog")
}

// TestTVRemoteLeavesSliders: a slider keeps the arrows along it, which set it,
// and the focus leaves it by the ones across, where it took all four and held
// the focus for good.
func TestTVRemoteLeavesSliders(t *testing.T) {
	tabs, _ := asTV(t)
	s := newTestShell(t)
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := testerOf(t, s, 960, 540)
	show(s, tt, "/now-playing")
	across, along := [4]string{"on", "back", "", ""}, [4]string{"", "", "on", "back"}
	left := map[string]bool{}
	reach := func(names map[string][4]string) {
		t.Helper()
		for range 200 {
			tt.Key(0, ui.KeyTab)
			drain(s)
			tt.Frame()
			name, _, ok := focusRect(tt)
			want, slider := names[name]
			if !ok || !slider || left[name] {
				continue
			}
			left[name] = true
			if got := remotePresses(s, tt, tabs); got != want {
				t.Errorf("on %q, the arrows press Tab %q, not %q", name, got, want)
			}
			before, _ := tt.AccessByRole(ui.RoleSlider, name)
			key := ui.KeyLeft
			if want == along {
				key = ui.KeyUp
			}
			tt.Key(0, key)
			drain(s)
			tt.Frame()
			if after, _ := tt.AccessByRole(ui.RoleSlider, name); after.Now == before.Now && name != "Seek" {
				t.Errorf("the arrows along %q leave it at %v", name, after.Now)
			}
		}
		for name := range names {
			if !left[name] {
				t.Errorf("the focus never came to %q", name)
			}
		}
	}
	reach(map[string][4]string{"Seek": across, "Volume": across})
	// The bands of the equalizer stand.
	s.setPref(func(st *settings.Settings) { st.Equalizer.Enabled = true })
	tt.Resize(960, 4000)
	show(s, tt, "/settings/playback")
	reach(map[string][4]string{locales.EqualizerBandDB("1k"): along})
}

// TestTVRemoteWalks goes through whole pages by the remote's Down alone, to where
// it began, and finds nothing that holds the focus: no more Downs than a long
// list's rows between two Tabs. It sets nothing on its way. The equalizer's
// sliders, which stand, are passed by Right.
func TestTVRemoteWalks(t *testing.T) {
	tabs, _ := asTV(t)
	for _, path := range []string{"/", "/search", "/library", "/stats", "/now-playing",
		"/settings", "/settings/playback", "/settings/accounts", "/settings/plugins", "/settings/shortcuts", "/settings/about",
		"/marketplace/themes", "/marketplace/plugins"} {
		s := newTestShell(t)
		s.loads["registry"] = &loaded[addons.Registry]{done: true, answers: 1, value: drawnMarket(t)}
		s.p.PlayTracks(testTracks, 0)
		s.settle(t, func(st player.State) bool { return st.Playing })
		s.p.Pause()
		s.settle(t, func(st player.State) bool { return !st.Playing })
		s.setPref(func(st *settings.Settings) { st.Equalizer.Enabled = true })
		tt := testerOf(t, s, 960, 540)
		show(s, tt, path)
		was := s.svc.Preferences.Get()
		press := func(key ui.Key) {
			tt.Key(0, key)
			drain(s)
			tt.Frame()
		}
		press(ui.KeyTab)
		type stop struct {
			name string
			x, w float32
		}
		at := func() stop {
			name, r, _ := focusRect(tt)
			return stop{name, r.X, r.W}
		}
		seen, first := 1, at()
		for held := 0; seen < 400; {
			*tabs = nil
			key := ui.KeyDown
			if a, ok := tt.AccessByRole(ui.RoleSlider, at().name); ok && a.Bounds.H > a.Bounds.W {
				key = ui.KeyRight
			}
			press(key)
			if len(*tabs) == 0 {
				if held++; held > 60 {
					t.Errorf("%s: %q holds the remote's focus", path, at().name)
					break
				}
				continue
			}
			if (*tabs)[0] || len(*tabs) > 1 {
				t.Errorf("%s: Down on %q pressed Tab back %v", path, at().name, *tabs)
			}
			press(ui.KeyTab)
			held = 0
			if seen++; at() == first {
				break
			}
		}
		if seen < 15 {
			t.Errorf("%s: only %d stops", path, seen)
		}
		if now := s.svc.Preferences.Get(); !reflect.DeepEqual(now, was) {
			t.Errorf("%s: the walk changed the settings", path)
		}
	}
}

// TestTVRemoteLeavesSearch: from the search box, Up and Down move the focus on
// with no suggestion that way, which held it for good, and go through the
// suggestions first.
func TestTVRemoteLeavesSearch(t *testing.T) {
	tabs, _ := asTV(t)
	s := newTestShell(t)
	s.loads["suggest:tear"] = &loaded[media.Suggestions]{done: true, value: media.Suggestions{Searches: []string{"teardrop", "tears dry"},
		Items: []media.Item{{Track: &testTracks[0]}}}}
	tt := testerOf(t, s, 960, 540)
	show(s, tt, "/library")
	if err := tt.Click("Search"); err != nil {
		t.Fatal(err)
	}
	if got, want := remotePresses(s, tt, tabs), [4]string{"on", "back", "", ""}; got != want {
		t.Errorf("in the empty box, the arrows press Tab %q, not %q", got, want)
	}
	// OK opens the recent searches, which Down did.
	s.loads["suggest:"] = &loaded[media.Suggestions]{done: true, value: media.Suggestions{Searches: []string{"boards of canada"}}}
	tt.Key(0, ui.KeyEnter)
	drain(s)
	tt.Frame()
	if !tt.HasText("boards of canada") {
		t.Errorf("OK in the empty box shows no recent searches: %q", tt.Texts())
	}
	tt.Type("tear")
	tt.Advance(suggestPause)
	drain(s)
	tt.Frame()
	press := func(key ui.Key) int {
		*tabs = nil
		tt.Key(0, key)
		drain(s)
		tt.Frame()
		return len(*tabs)
	}
	// What was typed is the first of the four, and highlighted.
	if press(ui.KeyUp) != 1 || !(*tabs)[0] {
		t.Errorf("Up from the first suggestion pressed Tab %v", *tabs)
	}
	for i, key := range []ui.Key{ui.KeyDown, ui.KeyUp, ui.KeyDown, ui.KeyDown, ui.KeyDown} {
		if press(key) != 0 {
			t.Errorf("arrow %d among the suggestions pressed Tab %v", i, *tabs)
		}
	}
	if press(ui.KeyDown) != 1 || (*tabs)[0] {
		t.Errorf("Down from the last suggestion pressed Tab %v", *tabs)
	}
}

// TestTVRemoteLeavesTextAreas: Up at the start of a text area and Down at its
// end move the focus on, and the arrows move its caret before.
func TestTVRemoteLeavesTextAreas(t *testing.T) {
	tabs, _ := asTV(t)
	s := newTestShell(t)
	text := ui.NewSignal("one\ntwó\nthree")
	tt := newTester(t, s, func() {
		keyboardArea(ui.TextArea(text), fieldName).Style(style.Width(300), style.Height(200)).Label("About").AutoFocus()
	}, 960, 540)
	presses := func(key ui.Key) (n int) {
		for *tabs = nil; len(*tabs) == 0 && n < 20; n++ {
			tt.Key(0, key)
			tt.Frame()
		}
		return n
	}
	presses(ui.KeyDown)
	if n := presses(ui.KeyUp); n < 3 || !slices.Equal(*tabs, []bool{true}) {
		t.Errorf("from the end, %d Ups pressed Tab back: %v", n, *tabs)
	}
	if n := presses(ui.KeyDown); n < 3 || !slices.Equal(*tabs, []bool{false}) {
		t.Errorf("from the start, %d Downs pressed Tab back: %v", n, *tabs)
	}
	// With text selected, an arrow lets go of it first.
	*tabs = nil
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if len(*tabs) != 0 {
		t.Errorf("Down with all selected pressed Tab back: %v", *tabs)
	}
}

// TestTVRemoteLeavesLyricsFind: the box that finds words in the lyrics lets the
// focus go with nothing found, and past the first and the last line found.
func TestTVRemoteLeavesLyricsFind(t *testing.T) {
	s, tt := sungIn(t, "en", harbourLines, 35*time.Second)
	openFind(t, s, tt, locales.LyricsFind())
	tabs, _ := asTV(t)
	press := func(key ui.Key) []bool {
		*tabs = nil
		tt.Key(0, key)
		drain(s)
		tt.Frame()
		return *tabs
	}
	if got := append(press(ui.KeyDown), press(ui.KeyUp)...); !slices.Equal(got, []bool{false, true}) {
		t.Errorf("in the empty box, Down and Up press Tab back %v", got)
	}
	findWords(s, tt, "light") // the second of four
	for i, want := range [][]bool{nil, {true}} {
		if got := press(ui.KeyUp); !slices.Equal(got, want) {
			t.Errorf("Up %d among the lines found pressed Tab back %v, not %v", i, got, want)
		}
	}
	for i, want := range [][]bool{nil, nil, nil, {false}} {
		if got := press(ui.KeyDown); !slices.Equal(got, want) {
			t.Errorf("Down %d among the lines found pressed Tab back %v, not %v", i, got, want)
		}
	}
}

// TestTVRemoteLeavesLyricsEdit: from the lyrics being edited, whose box has the
// focus as the dialog opens, Down comes to its end and goes on to the buttons.
func TestTVRemoteLeavesLyricsEdit(t *testing.T) {
	tabs, _ := asTV(t)
	s := newTestShell(t)
	tt := newTester(t, s, func() { s.lyricsEditDialog() }, 960, 540)
	s.pickEditText().Set("[00:01.00]one\n[00:02.00]two")
	s.pickEditOpen().Set(true)
	drain(s)
	tt.Frame()
	if !tt.Focused(locales.LyricsEditLabel()) {
		t.Fatal("the lyrics being edited don't have the focus")
	}
	for range 4 {
		tt.Key(0, ui.KeyDown)
		tt.Frame()
	}
	if len(*tabs) == 0 || (*tabs)[0] {
		t.Errorf("Down past the lyrics pressed Tab back %v", *tabs)
	}
}

// TestTVRemoteScrollsDialogs: the body of a dialog too long for the window
// scrolls to its end by the remote, as text with nothing to press in it could
// else not be read, and lets the focus go on from there.
func TestTVRemoteScrollsDialogs(t *testing.T) {
	tabs, _ := asTV(t)
	s := newTestShell(t)
	open := ui.NewSignal(false)
	tt := newTester(t, s, func() {
		s.dialog(open, dialogOptions{key: "long", title: "Long"}, func() {
			for i := range 40 {
				ui.Text(fmt.Sprintf("Line %d", i))
			}
			s.dialogButton("long-more", "More", false)
		}, func() { s.dialogButton("long-close", "Close", true) })
	}, 960, 540)
	open.Set(true)
	tt.Frame()
	tt.Advance(time.Second)
	for i := 0; !tt.Focused(locales.DialogMoreOf("Long")); i++ {
		if i > 5 {
			t.Fatalf("the focus never comes to the body")
		}
		tt.Key(0, ui.KeyTab)
		tt.Frame()
	}
	for _, c := range []struct {
		key  ui.Key
		line string
	}{{ui.KeyDown, "Line 39"}, {ui.KeyUp, "Line 0"}} {
		presses := 0
		for *tabs = nil; len(*tabs) == 0 && presses < 40; presses++ {
			tt.Key(0, c.key)
			tt.Frame()
			tt.Advance(time.Second)
		}
		if r, ok := tt.Find(c.line); !ok || r.Y < 0 || r.Y+r.H > 540 || presses < 2 || len(*tabs) != 1 {
			t.Errorf("after %d presses, %q is at %v, and Tab was pressed %v", presses, c.line, r, *tabs)
		}
	}
}

// TestTVRemoteLeavesControlsOfDialogs: a control in the body of a long dialog
// lets the focus go at once, and scrolls nothing.
func TestTVRemoteLeavesControlsOfDialogs(t *testing.T) {
	tabs, _ := asTV(t)
	s := newTestShell(t)
	open := ui.NewSignal(false)
	tt := newTester(t, s, func() {
		s.dialog(open, dialogOptions{key: "long", title: "Long"}, func() {
			s.dialogButton("long-more", "More", false).AutoFocus()
			for i := range 40 {
				ui.Text(fmt.Sprintf("Line %d", i))
			}
		}, func() { s.dialogButton("long-close", "Close", true) })
	}, 960, 540)
	open.Set(true)
	tt.Frame()
	tt.Advance(time.Second)
	if got, want := remotePresses(s, tt, tabs), [4]string{"on", "back", "on", "back"}; got != want {
		t.Errorf("on a button in a long dialog, the arrows press Tab %q, not %q", got, want)
	}
}

// TestTVRemoteInTheSheet: on a TV whose window is as narrow as a tablet's, as
// one zoomed, the arrows move the focus in the now playing sheet too.
func TestTVRemoteInTheSheet(t *testing.T) {
	tabs, _ := asTV(t)
	s := newTestShell(t)
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := testerOf(t, s, 900, 540)
	show(s, tt, "/")
	if err := tt.Click(locales.PlayerQueue()); err != nil {
		t.Fatal(err)
	}
	drain(s)
	settle(tt)
	if _, ok := tt.Find(locales.PanelClose(locales.NowPlayingTitle())); !ok {
		t.Fatalf("the sheet isn't open: %q", tt.Texts())
	}
	if got, want := remotePresses(s, tt, tabs), [4]string{"on", "back", "on", "back"}; got != want {
		t.Errorf("in the sheet, the arrows press Tab %q, not %q", got, want)
	}
}

// TestTVRemoteLeavesTasteMap: the arrows leave the map of tastes where it has
// no star that way.
func TestTVRemoteLeavesTasteMap(t *testing.T) {
	tabs, _ := asTV(t)
	s := tasteShell(t, tastePlays())
	tt := testerOf(t, s, 1280, 2800)
	showTaste(s, tt)
	m := tasteMap(t, s, tt)
	plot, _ := tt.Find(locales.StatsTasteLabel(4))
	tt.ClickAt(pt(plot.X+2, plot.Y+2))
	drain(s)
	tt.Frame()
	for _, c := range []struct {
		key  ui.Key
		back bool
	}{{ui.KeyRight, false}, {ui.KeyLeft, true}, {ui.KeyDown, false}, {ui.KeyUp, true}} {
		*tabs = nil
		for range len(m.Stars) {
			tt.Key(0, c.key)
			tt.Frame()
			if len(*tabs) > 0 {
				break
			}
		}
		if !slices.Equal(*tabs, []bool{c.back}) {
			t.Errorf("%v through the map pressed Tab back: %v", c.key, *tabs)
		}
	}
}

// TestTVRemoteLeavesTextAlone: in a text field, the arrows move the caret,
// as on any device, and press no Tab.
func TestTVRemoteLeavesTextAlone(t *testing.T) {
	tabs, _ := asTV(t)
	s := newTestShell(t)
	tt := testerOf(t, s, 960, 540)
	show(s, tt, "/")
	if err := tt.Click("Search"); err != nil {
		t.Fatal(err)
	}
	tt.Type("teardrop")
	for _, key := range []ui.Key{ui.KeyLeft, ui.KeyRight} {
		tt.Key(0, key)
		tt.Frame()
	}
	if len(*tabs) != 0 {
		t.Errorf("the arrows in the search box pressed Tab: %v", *tabs)
	}
}

// TestComputerArrowsPressNoTab: off a TV, the arrows press no Tab.
func TestComputerArrowsPressNoTab(t *testing.T) {
	var tabs []bool
	was := pressTab
	pressTab = func(back bool) { tabs = append(tabs, back) }
	t.Cleanup(func() { pressTab = was })
	s := newTestShell(t)
	tt := testerOf(t, s, 960, 540)
	show(s, tt, "/")
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if len(tabs) != 0 {
		t.Errorf("a computer's arrows pressed Tab: %v", tabs)
	}
}
