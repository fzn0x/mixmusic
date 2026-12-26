package main

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// openArrangeEditor opens Settings › Appearance, whose group arranges the
// window.
func openArrangeEditor(t *testing.T, s *shell, tt *ui.Tester) {
	t.Helper()
	show(s, tt, "/settings/appearance")
	if _, ok := tt.Find(locales.ArrangeResetBar()); !ok {
		reveal(tt, locales.ArrangeResetBar())
	}
}

// barKept returns the arrangement of the player bar settings.json keeps.
func barKept(s *shell) []string { return keysOf(s.svc.Preferences.Get().PlayerBar) }

// inBar reports whether the window shows label on a page that is not the
// settings: the player bar's buttons, which the editor's rows would
// otherwise answer for.
func inBar(t *testing.T, s *shell, tt *ui.Tester, label string) bool {
	t.Helper()
	path := s.router.Path()
	show(s, tt, "/stats")
	_, ok := tt.Find(label)
	show(s, tt, path)
	return ok
}

// TestArrangeEditorHides hides a button of the player bar from the editor
// and shows it again, which reads out each and leaves settings.json at
// nothing once it is as it comes.
func TestArrangeEditorHides(t *testing.T) {
	s, tt := arrangedShell(t, settings.LayoutTiles, 1700, nil)
	openArrangeEditor(t, s, tt)
	if !inBar(t, s, tt, locales.PlayerQueue()) {
		t.Fatalf("no queue button in the bar: %q", tt.Texts())
	}
	tt.Announcements()
	click(t, s, tt, locales.HomeEditHide(locales.PlayerQueue()))
	if got, want := barKept(s), []string{"-quality", "surround", "audio", "lyrics", "-queue", "comments", "cast", "devices", "speed", "sleep", "output", "volume", "mini", "like", "dislike"}; !slices.Equal(got, want) {
		t.Errorf("hidden, settings.json keeps %q, want %q", got, want)
	}
	if inBar(t, s, tt, locales.PlayerQueue()) {
		t.Error("the queue button shows hidden")
	}
	if got := tt.Announcements(); !slices.Contains(got, locales.ArrangeHidden(locales.PlayerQueue())) {
		t.Errorf("hiding is read out as %q", got)
	}
	click(t, s, tt, locales.HomeEditShowTitle(locales.PlayerQueue()))
	if got := barKept(s); len(got) != 0 {
		t.Errorf("shown again, settings.json keeps %q, not nothing", got)
	}
	if got := tt.Announcements(); !slices.Contains(got, locales.ArrangeShown(locales.PlayerQueue())) {
		t.Errorf("showing is read out as %q", got)
	}
	if !inBar(t, s, tt, locales.PlayerQueue()) {
		t.Error("the queue button doesn't show again")
	}

	// Like can be hidden, not moved, and Settings can't be hidden.
	click(t, s, tt, locales.HomeEditHide(locales.PlayerLike()))
	if inBar(t, s, tt, locales.PlayerLike()) {
		t.Error("Like shows hidden by the title")
	}
	if _, ok := tt.Find(locales.HomeEditHide(s.lk.words(locales.RailSettings()))); ok {
		t.Error("Settings has a button to hide it")
	}
	if _, ok := tt.Find(locales.HomeEditHide(locales.RailSettings())); ok {
		t.Error("Settings has a button to hide it")
	}
}

// TestArrangeEditorKeys moves a button with Alt+Down and Alt+Up while its
// row has the focus, and a drag moves another, each read out where it went.
func TestArrangeEditorKeys(t *testing.T) {
	s, tt := arrangedShell(t, settings.LayoutTiles, 1700, nil)
	openArrangeEditor(t, s, tt)
	row := locales.HomeEditRowLabel(locales.EpisodeLyrics(), locales.ArrangePlayerBar())
	click(t, s, tt, row)
	if info, _ := tt.AccessNamed(row); !info.Focused {
		t.Fatal("a click doesn't give the row the focus")
	}
	// Like and Dislike stay by the title, and Audio quality is off at first.
	total := len(s.barParts()) - 3
	tt.Announcements()
	tt.Key(ui.Alt, ui.KeyDown)
	drain(s)
	tt.Frame()
	tt.Frame()
	if got, want := barKept(s), []string{"-quality", "surround", "audio", "queue", "lyrics", "comments", "cast", "devices", "speed", "sleep", "output", "volume", "mini", "like", "dislike"}; !slices.Equal(got, want) {
		t.Errorf("after Alt+Down, settings.json keeps %q, want %q", got, want)
	}
	if got, want := tt.Announcements(), locales.ArrangeMoved(locales.EpisodeLyrics(), 4, total); !slices.Contains(got, want) {
		t.Errorf("the move is read out as %q, want %q", got, want)
	}
	if info, _ := tt.AccessNamed(row); !info.Focused {
		t.Error("the focus didn't follow the button down")
	}
	show(s, tt, "/stats")
	inOrder(t, tt, "in the bar", locales.PlayerQueue(), locales.EpisodeLyrics())
	show(s, tt, "/settings/appearance")
	click(t, s, tt, row)
	tt.Key(ui.Alt, ui.KeyUp)
	drain(s)
	tt.Frame()
	tt.Frame()
	if got := barKept(s); len(got) != 0 {
		t.Errorf("back where it was, settings.json keeps %q, not nothing", got)
	}
}

// TestArrangeEditorResets asks before it puts the player bar back, and is
// off while it is as it comes.
func TestArrangeEditorResets(t *testing.T) {
	s, tt := arrangedShell(t, settings.LayoutTiles, 1700, func(st *settings.Settings) {
		st.PlayerBar = []settings.Arranged{{Key: barQueue, Hidden: true}}
	})
	openArrangeEditor(t, s, tt)
	click(t, s, tt, locales.ArrangeResetBar())
	if got := barKept(s); len(got) == 0 {
		t.Fatal("it didn't ask before it reset")
	}
	tt.Announcements()
	click(t, s, tt, locales.HomeEditResetButton())
	if got := barKept(s); len(got) != 0 {
		t.Errorf("reset, settings.json keeps %q", got)
	}
	if got := tt.Announcements(); !slices.Contains(got, locales.ArrangeResetDone(locales.ArrangePlayerBar())) {
		t.Errorf("the reset is read out as %q", got)
	}
	if info, ok := tt.AccessNamed(locales.ArrangeResetBar()); ok && !info.Disabled {
		t.Error("Reset is on while the bar is as it comes")
	}
}

// TestArrangeSidebarEditor hides and brings back a page of the sidebar
// from the editor, and keeps the keys of a plugin's page that is gone.
func TestArrangeSidebarEditor(t *testing.T) {
	s, tt := arrangedShell(t, settings.LayoutTiles, 1700, func(st *settings.Settings) {
		st.SidebarPages = []settings.Arranged{{Key: "plugin:gone", Hidden: true}}
	})
	openArrangeEditor(t, s, tt)
	home := s.lk.words(locales.RailHome())
	if _, ok := tt.Find(home); !ok {
		t.Fatalf("no home page in the sidebar: %q", tt.Texts())
	}
	click(t, s, tt, locales.HomeEditHide(locales.RailStats()))
	got := keysOf(s.svc.Preferences.Get().SidebarPages)
	if !slices.Contains(got, "-stats") || !slices.Contains(got, "-plugin:gone") {
		t.Errorf("hidden, settings.json keeps %q", got)
	}
	if _, ok := tt.Find(s.lk.words(locales.RailStats())); ok {
		t.Error("the stats page shows in the sidebar hidden")
	}
	click(t, s, tt, locales.HomeEditShowTitle(locales.RailStats()))
	if got := keysOf(s.svc.Preferences.Get().SidebarPages); !slices.Equal(got, []string{"-plugin:gone"}) {
		t.Errorf("shown again, settings.json keeps %q", got)
	}
}

// TestArrangeSwitch turns the switch of the sides in the editor, which
// the palette's command turns too.
func TestArrangeSwitch(t *testing.T) {
	s, tt := arrangedShell(t, settings.LayoutTiles, 1700, nil)
	openArrangeEditor(t, s, tt)
	reveal(tt, locales.ArrangeSwap())
	sw, ok := tt.AccessByRole(ui.RoleSwitch, locales.ArrangeSwap())
	if !ok {
		t.Fatalf("no switch %q: %q", locales.ArrangeSwap(), tt.Texts())
	}
	tt.ClickAt(pt(sw.Bounds.X+sw.Bounds.W/2, sw.Bounds.Y+sw.Bounds.H/2))
	drain(s)
	tt.Frame()
	if !s.svc.Preferences.Get().SwapSides {
		t.Fatal("the switch didn't swap the sides")
	}
	ids := map[string]func(){}
	for _, c := range s.commands() {
		ids[c.id] = c.run
	}
	if ids["view.arrange"] == nil || ids["view.swapSides"] == nil {
		t.Fatalf("the palette has no command to arrange the window: %d commands", len(ids))
	}
	ids["view.swapSides"]()
	if s.svc.Preferences.Get().SwapSides {
		t.Error("the command didn't swap the sides back")
	}
	ids["view.arrange"]()
	drain(s)
	tt.Frame()
	if got := s.router.Path(); got != "/settings/appearance" {
		t.Errorf("the command opens %q", got)
	}
}

// TestArrangeMenus offers Arrange… in the menu of the player bar's end and
// of the sidebar, which opens the editor.
func TestArrangeMenus(t *testing.T) {
	for _, c := range []struct{ name, label string }{
		{"the player bar", locales.PlayerQueue()},
		{"the sidebar", ""},
	} {
		s, tt := arrangedShell(t, settings.LayoutTiles, 1700, nil)
		label := c.label
		if label == "" {
			label = s.lk.words(locales.RailHome())
		}
		if err := tt.RightClick(label); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if !slices.Contains(tt.Menu(), locales.ArrangeMenu()) {
			t.Fatalf("%s: the menu holds %q", c.name, tt.Menu())
		}
		if err := tt.ChooseMenuItem(locales.ArrangeMenu()); err != nil {
			t.Fatal(err)
		}
		drain(s)
		tt.Frame()
		if got := s.router.Path(); got != "/settings/appearance" {
			t.Errorf("%s: Arrange… opens %q", c.name, got)
		}
	}
}

// TestEditHomeReadsOut tells screen readers of Edit home's hides, shows,
// moves and reset, which it didn't (#588).
func TestEditHomeReadsOut(t *testing.T) {
	s, tt := homeShell(t, shelves(3, 2))
	openHomeEdit(t, s, tt, "Shelf 0", "Shelf 1", "Shelf 2")
	tt.Announcements()
	click(t, s, tt, "Hide Shelf 1")
	if got := tt.Announcements(); !slices.Contains(got, locales.ArrangeHidden("Shelf 1")) {
		t.Errorf("hiding is read out as %q", got)
	}
	click(t, s, tt, "Show Shelf 1")
	if got := tt.Announcements(); !slices.Contains(got, locales.ArrangeShown("Shelf 1")) {
		t.Errorf("showing is read out as %q", got)
	}
	dragHomeRow(t, s, tt, "Shelf 2", "Shelf 0")
	if got := tt.Announcements(); !slices.Contains(got, locales.ArrangeMoved("Shelf 2", 1, 3)) {
		t.Errorf("a move is read out as %q", got)
	}
	click(t, s, tt, "reset home")
	click(t, s, tt, locales.HomeEditResetButton())
	if got := tt.Announcements(); !slices.Contains(got, locales.ArrangeResetDone(locales.RailHome())) {
		t.Errorf("the reset is read out as %q", got)
	}
}

// TestArrangeEditorOnATablet lists the buttons a tablet's player bar can
// show, as a computer's list holds all (#1296).
func TestArrangeEditorOnATablet(t *testing.T) {
	has := func(s *shell, key string) bool {
		return slices.ContainsFunc(s.barParts(), func(p windowPart) bool { return p.key == key })
	}
	s := newTestShell(t)
	for _, k := range []string{barCast, barOutput, barSurround} {
		if !has(s, k) {
			t.Errorf("a computer's editor lacks %q", k)
		}
	}
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s = newTestShell(t)
	for _, k := range []string{barCast, barOutput, barSurround} {
		if has(s, k) {
			t.Errorf("a tablet's editor lists %q, which it never shows", k)
		}
	}
	if !has(s, barQueue) {
		t.Error("a tablet's editor lacks the queue")
	}
	if got := s.keysAbout("player.mute", "M"); got != "" {
		t.Errorf("a tablet without a keyboard is told of keys: %q", got)
	}
	s.keyboardSeen = true
	if s.keysAbout("player.mute", "M") == "" {
		t.Error("a tablet with a keyboard isn't told of keys")
	}
}
