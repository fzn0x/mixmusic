package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// sleepTester is a window wide enough for the moon beside every button
// of the player bar, Spotify Connect's devices and the comments' among
// them, in a Linux install's wider fonts: in a narrower one, it gives way
// while no timer runs, to the comments' button first (#585).
func sleepTester(t *testing.T, s *shell) *ui.Tester { return testerOf(t, s, 1600, 820) }

// sleepMinutesLeft is how long the timer of minutes that runs has left,
// or -1.
func sleepMinutesLeft(st player.State) time.Duration {
	if st.Sleep == nil || st.Sleep.Mode != player.SleepMinutes {
		return -1
	}
	return time.Until(st.Sleep.Ends)
}

// sleepLabel finds the label the moon button has: "Sleep timer", or while
// the timer runs, the time it has left.
func sleepLabel(tt *ui.Tester) string {
	for _, txt := range tt.Texts() {
		if txt == "Sleep timer" || strings.HasPrefix(txt, "Sleep timer: ") && strings.HasSuffix(txt, " left") {
			return txt
		}
	}
	return ""
}

// checked reports whether the item labeled label is checked.
func checked(tt *ui.Tester, label string) bool {
	info, ok := tt.AccessNamed(label)
	return ok && info.Checked
}

// openSleepMenu opens the moon button's menu, and checks it does.
func openSleepMenu(t *testing.T, s *shell, tt *ui.Tester) {
	t.Helper()
	click(t, s, tt, sleepLabel(tt))
	if !showsExactly(tt, "End of the queue") && !showsExactly(tt, "90 minutes") {
		t.Fatalf("the sleep timer's menu doesn't show: %q", tt.Texts())
	}
}

// TestSleepMenu starts the timer from the moon button's menu, which closes:
// the button shows the time left, to the second, and its menu what the
// timer does, more minutes and Cancel.
func TestSleepMenu(t *testing.T) {
	s := playing(t)
	tt := sleepTester(t, s)
	if got := sleepLabel(tt); got != "Sleep timer" {
		t.Fatalf("the moon button is %q: %q", got, tt.Texts())
	}
	openSleepMenu(t, s, tt)
	for _, item := range []string{"5 minutes", "10 minutes", "15 minutes", "30 minutes", "45 minutes", "60 minutes", "90 minutes",
		"End of this track", "End of the queue", "After 2 tracks", "Let the track finish", "Length of the sleep timer, in minutes", "Start"} {
		if !showsExactly(tt, item) {
			t.Errorf("the menu doesn't offer %s: %q", item, tt.Texts())
		}
	}
	if showsExactly(tt, "Cancel") {
		t.Error("Cancel with no timer")
	}
	click(t, s, tt, "30 minutes")
	s.settle(t, func(st player.State) bool { return sleepMinutesLeft(st) > 29*time.Minute })
	tt.Frame()
	if showsExactly(tt, "90 minutes") {
		t.Error("the menu stays open")
	}
	label := sleepLabel(tt)
	if label != "Sleep timer: 30:00 left" && !strings.HasPrefix(label, "Sleep timer: 29:5") {
		t.Errorf("the moon button is %q", label)
	}
	if !showsExactly(tt, strings.TrimSuffix(strings.TrimPrefix(label, "Sleep timer: "), " left")) {
		t.Errorf("the moon button doesn't show the time left: %q", tt.Texts())
	}

	openSleepMenu(t, s, tt)
	if !slices.ContainsFunc(tt.Texts(), func(txt string) bool { return strings.HasPrefix(txt, "Stops in ") }) {
		t.Errorf("the menu doesn't tell what the timer does: %q", tt.Texts())
	}
	ends := s.st.Sleep.Ends
	click(t, s, tt, "+5 min")
	s.settle(t, func(st player.State) bool { return st.Sleep.Ends.Sub(ends) == 5*time.Minute })
	tt.Frame()
	click(t, s, tt, "+15 min")
	s.settle(t, func(st player.State) bool { return st.Sleep.Ends.Sub(ends) == 20*time.Minute })
	tt.Frame()
	if !strings.HasPrefix(sleepLabel(tt), "Sleep timer: 49:") && sleepLabel(tt) != "Sleep timer: 50:00 left" {
		t.Errorf("after 20 more minutes, the moon button is %q", sleepLabel(tt))
	}
	click(t, s, tt, "Cancel")
	s.settle(t, func(st player.State) bool { return st.Sleep == nil })
	tt.Frame()
	if got := sleepLabel(tt); got != "Sleep timer" {
		t.Errorf("cancelled, the moon button is %q", got)
	}
	if showsExactly(tt, "90 minutes") {
		t.Error("the menu stays open after Cancel")
	}
}

// TestSleepCancelKeepsMoon cancels a timer in player bars of many widths:
// the first frame after shows the moon as the bar goes on to, in the room
// the timer's wider button took, never hiding it for a frame as the room
// measured the frame before was the timer's.
func TestSleepCancelKeepsMoon(t *testing.T) {
	s := playing(t)
	tt := sleepTester(t, s)
	for w := 1700; w >= 1100; w -= 4 {
		tt.Resize(float32(w), 820)
		for range 3 {
			tt.Frame()
		}
		s.p.StartSleep(player.SleepTimer{Mode: player.SleepMinutes, N: 50})
		s.settle(t, func(st player.State) bool { return st.Sleep != nil })
		tt.Frame()
		tt.Frame()
		// Planted, as settling would draw the frames after it too.
		s.editPlay(func(st *player.State) { st.Sleep = nil })
		tt.Frame()
		first := sleepLabel(tt)
		for range 5 {
			tt.Frame()
		}
		if then := sleepLabel(tt); first != then {
			t.Fatalf("%d wide, cancelled, the moon button is %q, then %q", w, first, then)
		}
	}
}

// TestSleepMenuScrolls opens the moon button's menu, while a timer runs,
// in a window as short as MixMusic's main window can be. MyGo keeps the
// menu inside the window since 0.10.0: its rows scroll inside it rather
// than run over the player bar, and the last comes into view (#882).
func TestSleepMenuScrolls(t *testing.T) {
	s := playing(t)
	tt := testerOf(t, s, 1600, 600)
	openSleepMenu(t, s, tt)
	click(t, s, tt, "30 minutes")
	s.settle(t, func(st player.State) bool { return sleepMinutesLeft(st) > 29*time.Minute })
	tt.Frame()
	openSleepMenu(t, s, tt)
	menuScrollsAbove(t, tt, "5 minutes", ui.RoleSwitch, "Let the track finish", sleepLabel(tt))
}

// menuScrollsAbove checks a menu that opens above the player bar's button
// labelled button: first, its first row, shows above the button, and the
// element of role and name, its last, does too, in full, once the menu is
// scrolled to its end. A menu that doesn't scroll leaves its last row over
// the player bar. (An element's box isn't clipped to the scroll it is in,
// so the rows scrolled out of view can't be told apart from those that
// run over the bar.)
func menuScrollsAbove(t *testing.T, tt *ui.Tester, first string, role ui.AccessRole, name, button string) {
	t.Helper()
	b, ok := tt.AccessNamed(button)
	if !ok {
		t.Fatalf("no %q button: %q", button, tt.Texts())
	}
	last := func() ui.Rect {
		info, ok := tt.AccessByRole(role, name)
		if !ok {
			t.Fatalf("the menu has no %q: %q", name, tt.Texts())
		}
		return info.Bounds
	}
	top, ok := tt.Find(first)
	if !ok || top.Y < 0 || top.Y+top.H > b.Bounds.Y {
		t.Fatalf("the menu doesn't show %q above its button: %v, the button at %v; the window shows %q", first, top, b.Bounds, tt.Texts())
	}
	tt.Scroll(pt(top.X+top.W/2, top.Y+top.H/2), 0, 2000)
	tt.Frame()
	if r := last(); r.H == 0 || r.Y+r.H > b.Bounds.Y {
		t.Errorf("scrolled to its end, the menu doesn't show %q in full above the player bar: %v, its %q button at %v",
			name, r, button, b.Bounds)
	}
}

// TestSleepMenuEnds stops at the end of this track, of the queue or of a
// few tracks, which the menu checks, and remembers Let the track finish.
func TestSleepMenuEnds(t *testing.T) {
	s := playing(t)
	tt := sleepTester(t, s)
	openSleepMenu(t, s, tt)
	click(t, s, tt, "End of this track")
	s.settle(t, func(st player.State) bool {
		return st.Sleep != nil && st.Sleep.Mode == player.SleepTracks && st.Sleep.Tracks == 1
	})
	tt.Frame()
	openSleepMenu(t, s, tt)
	if !showsExactly(tt, "Stops at the end of this track") {
		t.Errorf("the menu doesn't tell what the timer does: %q", tt.Texts())
	}
	if !checked(tt, "End of this track") || checked(tt, "End of the queue") {
		t.Error("End of this track isn't checked, alone")
	}
	click(t, s, tt, "End of the queue")
	s.settle(t, func(st player.State) bool { return st.Sleep != nil && st.Sleep.Mode == player.SleepQueue })
	tt.Frame()

	openSleepMenu(t, s, tt)
	click(t, s, tt, "More tracks")
	click(t, s, tt, "More tracks")
	click(t, s, tt, "Fewer tracks")
	click(t, s, tt, "After 3 tracks")
	s.settle(t, func(st player.State) bool {
		return st.Sleep != nil && st.Sleep.Mode == player.SleepTracks && st.Sleep.Tracks == 3
	})
	tt.Frame()
	openSleepMenu(t, s, tt)
	if !showsExactly(tt, "Stops after 3 tracks") || !checked(tt, "After 3 tracks") {
		t.Errorf("the menu shows %q", tt.Texts())
	}
	clickSwitch(t, s, tt, "Let the track finish")
	if !s.svc.Preferences.Get().SleepTimer.Finish {
		t.Error("Let the track finish isn't kept")
	}
}

// TestSleepMenuMinutes starts the timer for the minutes typed, and turns
// down what isn't a length it takes.
func TestSleepMenuMinutes(t *testing.T) {
	s := playing(t)
	tt := sleepTester(t, s)
	openSleepMenu(t, s, tt)
	invalid := locales.SleepMinutesInvalid(9999)
	field := "Length of the sleep timer, in minutes"
	typeIn := func(text string) {
		t.Helper()
		click(t, s, tt, field)
		for range 8 {
			tt.Key(0, ui.KeyBackspace)
		}
		tt.Type(text)
		tt.Frame()
		if info, _ := tt.AccessNamed(field); info.Value != text {
			t.Fatalf("the field holds %q, not %q", info.Value, text)
		}
	}
	for _, typed := range []string{"0", "10000", "2.5", "soon"} {
		typeIn(typed)
		click(t, s, tt, "Start")
		if !showsExactly(tt, invalid) || s.p.State().Sleep != nil {
			t.Errorf("%q started a timer, or said nothing: %q", typed, tt.Texts())
		}
	}
	typeIn("125")
	tt.Key(0, ui.KeyEnter)
	drain(s)
	s.settle(t, func(st player.State) bool { return sleepMinutesLeft(st) > 124*time.Minute })
	tt.Frame()
	if showsExactly(tt, invalid) || showsExactly(tt, "90 minutes") {
		t.Errorf("the menu stays: %q", tt.Texts())
	}
	if label := sleepLabel(tt); !strings.HasPrefix(label, "Sleep timer: 2:0") {
		t.Errorf("the moon button is %q", label)
	}
}

// TestSleepMenuLive offers a live stream, which never ends, minutes only.
func TestSleepMenuLive(t *testing.T) {
	s := newTestShell(t)
	s.p.PlayTracks([]media.Track{liveRadio}, 0)
	s.settle(t, func(st player.State) bool { return st.Live && st.Playing })
	tt := sleepTester(t, s)
	openSleepMenu(t, s, tt)
	for _, item := range []string{"End of this track", "End of the queue", "Let the track finish"} {
		if showsExactly(tt, item) {
			t.Errorf("a live stream offers %s", item)
		}
	}
	if !showsExactly(tt, "45 minutes") {
		t.Errorf("a live stream offers no minutes: %q", tt.Texts())
	}
}

// TestMiniSleepMenu starts and cancels the timer from the mini player's
// menu.
func TestMiniSleepMenu(t *testing.T) {
	s := playing(t)
	tt := newTester(t, s, s.miniView, 420, 132)
	tt.Frame()
	choose := func(path ...string) {
		t.Helper()
		if err := tt.RightClick(s.st.Queue[s.st.Index].Track.Title); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem(path...); err != nil {
			t.Fatalf("%v: the menu holds %q", err, tt.Menu())
		}
		drain(s)
		tt.Frame()
	}
	choose("Sleep timer", "15 minutes")
	s.settle(t, func(st player.State) bool { return sleepMinutesLeft(st) > 14*time.Minute })
	choose("Sleep timer", "+5 min")
	s.settle(t, func(st player.State) bool { return sleepMinutesLeft(st) > 19*time.Minute })
	choose("Sleep timer", "End of the queue")
	s.settle(t, func(st player.State) bool { return st.Sleep != nil && st.Sleep.Mode == player.SleepQueue })
	choose("Sleep timer", "Cancel")
	s.settle(t, func(st player.State) bool { return st.Sleep == nil })
}

// TestSleepCommands has the palette's commands start the timer, at a
// length or the length chosen last, and cancel it.
func TestSleepCommands(t *testing.T) {
	s := playing(t)
	run := func(id string) {
		t.Helper()
		for _, cmd := range s.commands() {
			if cmd.id == id {
				cmd.run()
				return
			}
		}
		t.Fatalf("no command %s", id)
	}
	titles := map[string]string{}
	for _, cmd := range s.commands() {
		titles[cmd.id] = cmd.title
	}
	for id, want := range map[string]string{"player.sleep60": "Sleep timer: 60 minutes", "player.sleepTrack": "Sleep timer: end of this track",
		"player.sleepQueue": "Sleep timer: end of the queue", "player.sleepLast": "Sleep timer: last length",
		"player.sleepCancel": "Sleep timer: cancel"} {
		if titles[id] != want {
			t.Errorf("%s is %q, want %q", id, titles[id], want)
		}
	}
	run("player.sleep60")
	s.settle(t, func(st player.State) bool { return sleepMinutesLeft(st) > 59*time.Minute })
	run("player.sleepCancel")
	s.settle(t, func(st player.State) bool { return st.Sleep == nil })
	s.setPref(func(st *settings.Settings) { st.SleepTimer.Minutes = 25 })
	run("player.sleepLast")
	s.settle(t, func(st player.State) bool {
		left := sleepMinutesLeft(st)
		return left > 24*time.Minute && left <= 25*time.Minute
	})
	run("player.sleepTrack")
	s.settle(t, func(st player.State) bool { return st.Sleep != nil && st.Sleep.Mode == player.SleepTracks })
	for _, id := range []string{"player.sleepLast", "player.sleepCancel"} {
		found := false
		for _, cmd := range s.commands() {
			found = found || cmd.id == id
		}
		if !found {
			t.Errorf("no window command shares %s's global shortcut", id)
		}
	}
}

// TestSleepSettings sets the fade, Let the track finish and bedtime in
// Settings › Playback › Sleep timer: a window for every day, or one for
// each day of the week, each with its switch.
func TestSleepSettings(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 1600)
	show(s, tt, "/settings/playback")
	// The group's heading, as the layout writes headings: not the moon's
	// label, which gives way to the device button where Spotify Connect is
	// the default, as on Linux.
	if !showsExactly(tt, s.lk.words(locales.SleepTimerTitle())) {
		t.Errorf("Settings › Playback has no group %q: %q", s.lk.words(locales.SleepTimerTitle()), tt.Texts())
	}
	for _, txt := range []string{"Fade out", "30 s", "120 s", "Let the track finish", "Start the sleep timer by itself"} {
		if !showsExactly(tt, txt) {
			t.Errorf("Settings › Playback doesn't show %q", txt)
		}
	}
	if showsExactly(tt, "by day of the week") {
		t.Error("the windows show with bedtime off")
	}
	if !showsExactly(tt, "Off") && !showsExactly(tt, "off") {
		t.Errorf("Fade out offers no Off: %q", tt.Texts())
	}
	click(t, s, tt, "60 s")
	// Below the rows of Spotify Connect, on Linux, it is out of view.
	reveal(tt, "Start the sleep timer by itself")
	clickSwitch(t, s, tt, "Start the sleep timer by itself")
	got := s.svc.Preferences.Get().SleepTimer
	if got.Fade != 60 || !got.Bedtime {
		t.Fatalf("the settings keep %+v", got)
	}
	redraw(s)
	if !showsExactly(tt, "End of the window of Every day") {
		t.Fatalf("no window of every day: %q", tt.Texts())
	}
	// From 06:00, three half hours later, with the keys of its popup.
	click(t, s, tt, "End of the window of Every day")
	for range 3 {
		tt.Key(0, ui.KeyDown)
	}
	tt.Key(0, ui.KeyEnter)
	drain(s)
	tt.Frame()
	if got := s.svc.Preferences.Get().SleepTimer.Every; got.To != "07:30" || got.From != "22:00" {
		t.Errorf("the window of every day is %+v", got)
	}
	click(t, s, tt, "by day of the week") // as the Tiles layout words it
	tt.Frame()
	monday := dateIn(time.Date(2026, time.November, 16, 12, 0, 0, 0, time.UTC), "EEEE")
	if !showsExactly(tt, "Window of "+monday) || !showsExactly(tt, "Start of the window of "+monday) {
		t.Fatalf("no window of %s: %q", monday, tt.Texts())
	}
	clickSwitch(t, s, tt, "Window of "+monday)
	got = s.svc.Preferences.Get().SleepTimer
	if !got.ByDay || got.Days[time.Monday].On || !got.Days[time.Tuesday].On {
		t.Errorf("the settings keep %+v", got)
	}
}

// TestSleepGivesWay keeps the device button in a window 1280 wide, where
// the player bar has room for it alone: the moon gives way while no timer
// runs, and shows its time left once one does.
func TestSleepGivesWay(t *testing.T) {
	s := outputShell(t, func() []app.OutputDevice {
		return []app.OutputDevice{{ID: "sp", Name: "Speakers"}, {ID: "hp", Name: "Headphones"}}
	})
	tt := testerOf(t, s, 1280, 820)
	settleOutput(t, s, tt)
	if _, ok := tt.Find("Output device: System default"); !ok {
		t.Fatalf("no device button at 1280: %q", tt.Texts())
	}
	if got := sleepLabel(tt); got != "" {
		t.Errorf("the moon %q took the device button's room", got)
	}
	s.p.StartSleep(player.SleepTimer{Mode: player.SleepMinutes, N: 30})
	s.settle(t, func(st player.State) bool { return sleepMinutesLeft(st) > 0 })
	outputFrames(s, tt)
	if got := sleepLabel(tt); !strings.HasPrefix(got, "Sleep timer: ") {
		t.Errorf("a timer that runs shows no moon: %q", tt.Texts())
	}
}
