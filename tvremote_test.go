package main

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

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
