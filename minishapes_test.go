package main

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// TestMiniStrip lays the strip out: no cover, what plays on one line,
// previous, play or pause and next, the volume, and the buttons that open
// MixMusic and close the window, all in the window, with the progress along
// its foot; the rest is in its menu (#608).
func TestMiniStrip(t *testing.T) {
	s := miniShell(t, nil)
	s.setPref(func(st *settings.Settings) { st.MiniShape = settings.MiniStrip })
	tt, f := miniAt(t, s, 100, 100, 360, 64)
	title, _ := tt.Find(testTracks[0].Title)
	artists, ok := tt.Find("M83")
	if !ok || title.Y+title.H/2-artists.Y-artists.H/2 > 1 || artists.Y+artists.H/2-title.Y-title.H/2 > 1 {
		t.Errorf("the title %+v and the artists %+v aren't on one line", title, artists)
	}
	for _, label := range []string{"Previous", "Pause", "Next", "Mute", "Open MixMusic", "Close the mini player", "Seek"} {
		r, ok := tt.Find(label)
		if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > 360.01 || r.Y+r.H > 64.01 {
			t.Errorf("the strip shows %s at %+v (%v), out of its window", label, r, ok)
		}
	}
	for _, label := range []string{"Shuffle", "Repeat: off", "Like", "Dislike", "Queue", "Lyrics", "Output device"} {
		if _, ok := tt.Find(label); ok {
			t.Errorf("the strip shows %s, which its menu holds", label)
		}
	}
	if err := tt.RightClick(testTracks[0].Title); err != nil {
		t.Fatal(err)
	}
	menu := tt.Menu()
	for _, want := range []string{"Shuffle", "Repeat: off", "Like", "Dislike", "Queue", "Lyrics", "Output device", "Shape"} {
		if !slices.Contains(menu, want) {
			t.Errorf("the strip's menu holds %q, not %q", menu, want)
		}
	}
	if slices.Contains(menu, "Mute") {
		t.Errorf("the strip with room for the volume has Mute in its menu: %q", menu)
	}
	// A panel opens above or below the strip, as it does a bar, and the
	// strip stays one.
	if err := tt.ChooseMenuItem("Queue"); err != nil {
		t.Fatal(err)
	}
	drain(s)
	f.settle(t, s)
	if want := (mygo.Rectangle{X: 100, Y: 100, Width: 360, Height: 64 + miniPanelHeight}); f.rect != want {
		t.Errorf("with the queue open, the strip's window is at %+v, not %+v", f.rect, want)
	}
	if s.mini.live != settings.MiniStrip || !tt.HasText("1 of 6") {
		t.Errorf("the strip with the queue open is a %s: %q", s.mini.live, tt.Texts())
	}
}

// TestMiniStripNarrow gives the title way first as the strip narrows, and
// leaves the volume to the menu, as Mute, once it has no room for it.
func TestMiniStripNarrow(t *testing.T) {
	s := miniShell(t, nil)
	s.setPref(func(st *settings.Settings) { st.MiniShape = settings.MiniStrip })
	tt, _ := miniAt(t, s, 100, 100, 200, 56)
	if _, ok := tt.Find("Mute"); ok {
		t.Error("the strip at its least has the volume")
	}
	for _, label := range []string{"Previous", "Pause", "Next", "Open MixMusic", "Close the mini player"} {
		r, ok := tt.Find(label)
		if !ok || r.X < 0 || r.X+r.W > 200.01 {
			t.Errorf("the strip at its least shows %s at %+v (%v), out of its window", label, r, ok)
		}
	}
	if err := tt.RightClick("Pause"); err != nil {
		t.Fatal(err)
	}
	if menu := tt.Menu(); !slices.Contains(menu, "Mute") {
		t.Errorf("the strip's menu without the volume holds %q", menu)
	}
	if err := tt.ChooseMenuItem("Mute"); err != nil {
		t.Fatal(err)
	}
	// The player mutes on its own goroutine: wait for it, as Mute's menu
	// item only asks it to.
	s.settle(t, func(st player.State) bool { return st.Muted })
}

// TestMiniCard lays the card out: the cover on top with the buttons that
// open MixMusic and close the window over it, then the title, the artists
// with the panels' buttons, the line sung now with the lyrics' credit for
// the first 5 seconds, the transport and the progress (#608).
func TestMiniCard(t *testing.T) {
	s := miniShell(t, nil)
	s.setPref(func(st *settings.Settings) { st.MiniShape = settings.MiniCard })
	tt, _ := miniAt(t, s, 100, 100, 280, 436)
	s.p.Time(2500*time.Millisecond, 200*time.Second)
	s.settle(t, func(st player.State) bool { return st.Position == 2500*time.Millisecond })
	tt.Frame()
	showsAll(t, tt, "the card", testTracks[0].Title, "M83", "Queue", "Lyrics", "Output device", "Previous", "Pause", "Next",
		"Shuffle", "Like", "Seek", "Open MixMusic", "Close the mini player", "Lanterns drifting home",
		"lyrics from Unison · submitted by Harbour Keeper")
	open, _ := tt.Find("Open MixMusic")
	title, _ := tt.Find(testTracks[0].Title)
	if open.Y+open.H > title.Y {
		t.Errorf("the buttons of the window at %+v aren't over the cover, above the title at %+v", open, title)
	}
	for _, label := range []string{"Open MixMusic", "Close the mini player", "Seek", "Next", "Like", "Lyrics"} {
		r, _ := tt.Find(label)
		if r.X < 0 || r.Y < 0 || r.X+r.W > 280.01 || r.Y+r.H > 436.01 {
			t.Errorf("the card shows %s at %+v, out of its window", label, r)
		}
	}
	sung, _ := tt.Find("Lanterns drifting home")
	next, _ := tt.Find("Pause")
	if sung.Y+sung.H > next.Y {
		t.Errorf("the line sung at %+v is over the transport at %+v", sung, next)
	}
	// The credit goes after the first 5 seconds of the song.
	s.p.Time(8*time.Second, 200*time.Second)
	s.settle(t, func(st player.State) bool { return st.Position == 8*time.Second })
	tt.Frame()
	if tt.HasText("lyrics from Unison · submitted by Harbour Keeper") || !tt.HasText("Lanterns drifting home") {
		t.Errorf("the card after 8 seconds shows %q", tt.Texts())
	}
}

// TestMiniCardLeast fits the controls of the card in its least size.
func TestMiniCardLeast(t *testing.T) {
	s := miniShell(t, nil)
	s.setPref(func(st *settings.Settings) { st.MiniShape = settings.MiniCard })
	tt, _ := miniAt(t, s, 100, 100, 200, 200)
	for _, label := range []string{"Open MixMusic", "Close the mini player", "Previous", "Pause", "Next", "Seek", "Queue"} {
		r, ok := tt.Find(label)
		if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > 200.01 || r.Y+r.H > 200.01 {
			t.Errorf("the card at its least shows %s at %+v (%v), out of its window", label, r, ok)
		}
	}
}

// forgetMiniSizes drops the sizes the shapes kept, as a new run has none, for
// the test and after it.
func forgetMiniSizes(t *testing.T) {
	t.Helper()
	reset := func() { miniSizes.Lock(); miniSizes.by = nil; miniSizes.Unlock() }
	reset()
	t.Cleanup(reset)
}

// dragMini sizes the mini player's window to w by h, as a drag of its edge
// does, and lets d go by with the frames it asks for.
func dragMini(t *testing.T, s *shell, f *fakeMini, w, h int, d time.Duration) {
	t.Helper()
	f.rect.Width, f.rect.Height = w, h
	f.run()
	// By the window's clock: a drain and an Advance move it more than once.
	for start := s.ctx.Now(); s.ctx.Now().Sub(start) < d; {
		drain(s)
		f.tt.Advance(16 * time.Millisecond)
		f.run()
	}
	f.settle(t, s)
}

// TestMiniShapePick picks each shape from the mini player's menu: the
// window takes the shape where it stands, at the size the shape was given
// last, and the settings keep it for the next time (#608).
func TestMiniShapePick(t *testing.T) {
	forgetMiniSizes(t)
	s := miniShell(t, nil)
	tt, f := miniAt(t, s, 100, 100, 420, 132)
	// The bar is given a size of its own.
	dragMini(t, s, f, 500, 150, 400*time.Millisecond)
	if f.rect.Width != 500 || f.rect.Height != 150 || s.mini.shape != settings.MiniBar {
		t.Fatalf("a drag inside the bar's sizes changed it to a %s at %+v", s.mini.shape, f.rect)
	}
	for _, c := range []struct {
		shape string
		want  mygo.Rectangle
	}{
		{settings.MiniStrip, mygo.Rectangle{X: 100, Y: 100, Width: 360, Height: 64}},
		{settings.MiniCard, mygo.Rectangle{X: 100, Y: 100, Width: 280, Height: 436}},
		{settings.MiniBar, mygo.Rectangle{X: 100, Y: 100, Width: 500, Height: 150}},
	} {
		if err := tt.RightClick(testTracks[0].Title); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem("Shape", miniShapeLabel(c.shape)); err != nil {
			t.Fatal(err)
		}
		drain(s)
		f.settle(t, s)
		if f.rect != c.want || s.mini.live != c.shape {
			t.Errorf("picked the %s, the window is at %+v as a %s, want %+v", c.shape, f.rect, s.mini.live, c.want)
		}
		if got := s.svc.Preferences.Get().MiniShape; got != c.shape {
			t.Errorf("picked the %s, the settings keep %q", c.shape, got)
		}
	}
}

// TestMiniShapeFollows takes on the shape that Settings, the palette or
// settings.json chose, from another window: the settings changed outside
// the mini player.
func TestMiniShapeFollows(t *testing.T) {
	forgetMiniSizes(t)
	s := miniShell(t, nil)
	_, f := miniAt(t, s, 100, 100, 420, 132)
	s.setPref(func(st *settings.Settings) { st.MiniShape = settings.MiniCard })
	s.win = nil
	s.mini.win.invalidate()
	f.settle(t, s)
	if want := (mygo.Rectangle{X: 100, Y: 100, Width: 280, Height: 436}); f.rect != want || s.mini.shape != settings.MiniCard {
		t.Errorf("the settings chose the card, and the window is at %+v as a %s", f.rect, s.mini.shape)
	}
}

// TestMiniShapeDrag snaps the window to the shape its size is as a drag of
// its edge ends, and keeps the shape: a strip up to 80 high, a card from
// 200 high when no more than 1.3 times as wide as high, a bar else, and the
// nearer of two for a size between them.
func TestMiniShapeDrag(t *testing.T) {
	for _, c := range []struct {
		name         string
		from         [2]int
		to           [2]int
		shape        string
		wantW, wantH int
	}{
		{"a bar dragged short", [2]int{420, 132}, [2]int{420, 70}, settings.MiniStrip, 420, 70},
		{"a bar dragged between", [2]int{420, 132}, [2]int{420, 90}, settings.MiniStrip, 420, 80},
		{"a bar dragged narrow and tall", [2]int{420, 132}, [2]int{300, 300}, settings.MiniCard, 300, 300},
		{"a bar dragged tall", [2]int{420, 132}, [2]int{600, 400}, settings.MiniBar, 600, 180},
		{"a bar dragged narrow", [2]int{420, 132}, [2]int{250, 140}, settings.MiniBar, 340, 140},
		{"a strip dragged tall", [2]int{360, 64}, [2]int{420, 140}, settings.MiniBar, 420, 140},
		{"a strip dragged to the card", [2]int{360, 64}, [2]int{250, 260}, settings.MiniCard, 250, 260},
		{"a card dragged wide", [2]int{280, 436}, [2]int{600, 300}, settings.MiniBar, 600, 180},
		{"a card dragged short", [2]int{280, 436}, [2]int{280, 120}, settings.MiniBar, 340, 120},
		{"a card dragged to the least", [2]int{280, 436}, [2]int{150, 150}, settings.MiniBar, 340, 150},
	} {
		forgetMiniSizes(t)
		s := miniShell(t, nil)
		s.setPref(func(st *settings.Settings) {
			st.MiniShape = map[bool]string{true: settings.MiniStrip, false: settings.MiniBar}[c.from[1] == 64]
		})
		if c.from[1] == 436 {
			s.setPref(func(st *settings.Settings) { st.MiniShape = settings.MiniCard })
		}
		_, f := miniAt(t, s, 100, 100, c.from[0], c.from[1])
		dragMini(t, s, f, c.to[0], c.to[1], 500*time.Millisecond)
		if f.rect.Width != c.wantW || f.rect.Height != c.wantH || s.mini.shape != c.shape || s.svc.Preferences.Get().MiniShape != c.shape {
			t.Errorf("%s: the window is at %+v as a %s, kept as %q, want %dx%d as a %s", c.name, f.rect, s.mini.shape,
				s.svc.Preferences.Get().MiniShape, c.wantW, c.wantH, c.shape)
		}
	}
}

// TestMiniShapeDragLive lays the mini player out in the shape its size is
// while it is dragged, and leaves the window's size to the drag until it
// ends.
func TestMiniShapeDragLive(t *testing.T) {
	forgetMiniSizes(t)
	s := miniShell(t, nil)
	tt, f := miniAt(t, s, 100, 100, 420, 132)
	dragMini(t, s, f, 420, 70, 100*time.Millisecond)
	if s.mini.live != settings.MiniStrip || s.mini.shape != settings.MiniBar || f.rect.Height != 70 {
		t.Errorf("100 ms into a drag to a strip's height: laid out as a %s, sized for a %s, at %+v", s.mini.live, s.mini.shape, f.rect)
	}
	if _, ok := tt.Find("Queue"); ok {
		t.Error("the player is laid out as a strip, and still has the panels' buttons")
	}
}

// TestMiniShapePanel keeps the shape the player's part is while a panel
// shows, and snaps only the window's width.
func TestMiniShapePanel(t *testing.T) {
	forgetMiniSizes(t)
	s := miniShell(t, nil)
	tt, f := miniAt(t, s, 100, 100, 420, 132)
	click(t, s, tt, "Queue")
	f.settle(t, s)
	dragMini(t, s, f, 250, 132+miniPanelHeight, 500*time.Millisecond)
	if want := (mygo.Rectangle{X: 100, Y: 100, Width: 340, Height: 132 + miniPanelHeight}); f.rect != want || s.mini.shape != settings.MiniBar {
		t.Errorf("a bar with the queue open, dragged narrow, is at %+v as a %s, want %+v", f.rect, s.mini.shape, want)
	}
	// A card is no wider than 1.3 times its player's height.
	s2 := miniShell(t, nil)
	s2.set.MiniShape = settings.MiniCard
	tt2, f2 := miniAt(t, s2, 100, 100, 280, 436)
	click(t, s2, tt2, "Queue")
	f2.settle(t, s2)
	dragMini(t, s2, f2, 700, 436+miniPanelHeight, 500*time.Millisecond)
	if f2.rect.Width != 566 || f2.rect.Height != 436+miniPanelHeight || s2.mini.shape != settings.MiniCard {
		t.Errorf("a card with the queue open, dragged wide, is at %+v as a %s", f2.rect, s2.mini.shape)
	}
}

// TestMiniShapeCommands sets the shape from the command palette, one
// command for each shape, for a window that isn't there: the next one
// opens in it.
func TestMiniShapeCommands(t *testing.T) {
	s := newTestShellOf(t, func(o *app.Options) { o.Mini = func(*app.App) *mygo.Window { return nil } })
	want := map[string]string{
		"Mini player shape: Strip": settings.MiniStrip,
		"Mini player shape: Bar":   settings.MiniBar,
		"Mini player shape: Card":  settings.MiniCard,
	}
	found := 0
	for _, cmd := range s.commands() {
		shape, ok := want[cmd.title]
		if !ok {
			continue
		}
		found++
		// From another shape, so that the command changes something.
		s.setPref(func(st *settings.Settings) { st.MiniShape = settings.MiniCard })
		if shape == settings.MiniCard {
			s.setPref(func(st *settings.Settings) { st.MiniShape = settings.MiniStrip })
		}
		cmd.run()
		if s.set.MiniShape != shape {
			t.Errorf("%q sets the shape %q, not %q", cmd.title, s.set.MiniShape, shape)
		}
	}
	if found != 3 {
		t.Errorf("the palette has %d of the commands for the mini player's shapes", found)
	}
}

// TestMiniShapeSettings picks the shape in Settings › On the desktop, above
// Keep on top and the floating lyrics, where a search for "strip" finds it.
func TestMiniShapeSettings(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 2400)
	show(s, tt, "/settings/desktop")
	strip, bar, card := s.lk.words("Strip"), s.lk.words("Bar"), s.lk.words("Card")
	showsAll(t, tt, "Settings › Desktop", "Mini player shape", strip, bar, card)
	title, _ := tt.Find("Mini player shape")
	floating, _ := tt.Find("Floating lyrics")
	if title.Y >= floating.Y {
		t.Errorf("the shape's row at %+v isn't above the floating lyrics' at %+v", title, floating)
	}
	if a, ok := tt.AccessByRole(ui.RoleRadio, bar); !ok || !a.Checked {
		t.Errorf("the bar isn't the choice at first: %+v (%v)", a, ok)
	}
	click(t, s, tt, card)
	if got := s.svc.Preferences.Get().MiniShape; got != settings.MiniCard || s.set.MiniShape != settings.MiniCard {
		t.Errorf("a click on Card keeps %q", got)
	}
	click(t, s, tt, strip)
	if got := s.svc.Preferences.Get().MiniShape; got != settings.MiniStrip {
		t.Errorf("a click on Strip keeps %q", got)
	}
}

// TestMiniShapeKept sizes the window the last run left for the shape the
// settings keep: a size that fits stays, and one that doesn't becomes the
// size that shape was given, or opens at, at the zoom.
func TestMiniShapeKept(t *testing.T) {
	forgetMiniSizes(t)
	keepMiniSize(settings.MiniCard, 300, 460)
	for _, c := range []struct {
		shape   string
		w, h    int
		z       float64
		wantW   int
		wantH   int
		comment string
	}{
		{settings.MiniBar, 420, 132, 1, 420, 132, "a bar's own size stays"},
		{settings.MiniBar, 324, 104, 1, 324, 104, "a bar at its least in Windows' borders stays"},
		{settings.MiniStrip, 420, 132, 1, 360, 64, "a bar's size isn't a strip's"},
		{settings.MiniCard, 420, 132, 1, 300, 460, "a bar's size isn't a card's: the card takes its own"},
		{settings.MiniCard, 420, 132, 2, 600, 920, "at 200%"},
	} {
		w, h := fitShape(c.shape, int(float64(c.w)*c.z), int(float64(c.h)*c.z), c.z)
		if w != c.wantW || h != c.wantH {
			t.Errorf("%s: a %dx%d window at %v%% in a %s becomes %dx%d, want %dx%d", c.comment, c.w, c.h, c.z*100, c.shape, w, h, c.wantW, c.wantH)
		}
	}
}
