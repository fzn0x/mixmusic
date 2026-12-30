package main

import (
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// fakeScreen is a window's full screen as a test has it: the window goes
// in and out at once, and tells the shell, as Windows does.
type fakeScreen struct {
	s     *shell
	on    bool
	asked []bool
}

func (f *fakeScreen) IsFullScreen() bool { return f.on }

func (f *fakeScreen) SetFullScreen(on bool) {
	f.asked = append(f.asked, on)
	if on != f.on {
		f.on = on
		f.s.fullScreenChanged(on)
	}
}

// fullShell plays the first test track, whose made-up lyrics are stageSong,
// on the now playing page of a window w × h whose full screen a fake takes.
func fullShell(t *testing.T, w, h int) (*shell, *ui.Tester, *fakeScreen) {
	t.Helper()
	s := newTestShell(t)
	screen := &fakeScreen{s: s}
	s.screen.win = screen
	track := testTracks[0]
	s.loads["lyrics:"+track.ID] = &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{Synced: true, Source: "Unison", Language: "en", Lines: stageSong}}
	s.loads["related-"+track.ID] = &loaded[[]media.Shelf]{done: true}
	s.p.PlayTracks(testTracks[:3], 0)
	s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
	tt := testerOf(t, s, w, h)
	show(s, tt, "/now-playing")
	return s, tt, screen
}

// openFull opens the full-screen player as its command does.
func openFull(s *shell, tt *ui.Tester) {
	s.toggleFullPlayer()
	drain(s)
	tt.Frame()
	tt.Advance(time.Second)
}

// TestFullPlayerFillsTheScreen opens the full-screen player over the
// window, in place of the rail, the top bar and the player bar, and puts
// the window in full screen; Escape closes it, and takes the window out
// (#605).
func TestFullPlayerFillsTheScreen(t *testing.T) {
	s, tt, screen := fullShell(t, 1600, 1000)
	if err := tt.Click(locales.FullPlayerTitle()); err != nil {
		t.Fatalf("the now playing page has no Full-screen player button: %v", err)
	}
	drain(s)
	tt.Frame()
	if !s.full.open || !screen.on || !slices.Equal(screen.asked, []bool{true}) {
		t.Fatalf("the player opened %v, the window in full screen %v (asked %v)", s.full.open, screen.on, screen.asked)
	}
	for _, gone := range []string{locales.RailLibrary(), locales.PlayerMiniPlayer()} {
		if _, ok := tt.Find(gone); ok {
			t.Errorf("%q shows under the full-screen player", gone)
		}
	}
	for _, label := range []string{locales.FullPlayerClose(), locales.PlayerShuffle(), locales.PlayerPrevious(),
		locales.PlayerNext(), locales.PlayerRepeatOff(), locales.PlayerLike(), locales.PlayerDislike(),
		locales.PlayerSeek(), locales.PlayerVolume(), locales.PanelUpNext()} {
		if _, ok := tt.Find(label); !ok {
			t.Errorf("the full-screen player has no %q", label)
		}
	}
	if !tt.HasText(testTracks[0].Title) || !tt.HasText(testTracks[0].Album.Name) {
		t.Errorf("the full-screen player doesn't name the song and its album: %q", tt.Texts())
	}
	accessible(t, "the full-screen player", tt)
	tt.Key(0, ui.KeyEscape)
	drain(s)
	tt.Frame()
	if s.full.open || screen.on || !slices.Equal(screen.asked, []bool{true, false}) {
		t.Errorf("Escape left the player open %v, the window in full screen %v (asked %v)", s.full.open, screen.on, screen.asked)
	}
	if _, ok := tt.Find(locales.PlayerMiniPlayer()); !ok {
		t.Error("the player bar doesn't come back")
	}
}

// TestFullPlayerFollowsFullScreen leaves a window in full screen that was
// before the player opened, and closes the player as the window leaves
// full screen in any way, as by its own command.
func TestFullPlayerFollowsFullScreen(t *testing.T) {
	s, tt, screen := fullShell(t, 1600, 1000)
	screen.on, s.screen.on = true, true
	openFull(s, tt)
	if !s.full.open || len(screen.asked) != 0 {
		t.Fatalf("over a window in full screen, the player opened %v and asked %v", s.full.open, screen.asked)
	}
	s.closeFullPlayer()
	drain(s)
	if !screen.on || len(screen.asked) != 0 {
		t.Errorf("closed, the player took the window out of the full screen it was in: %v", screen.asked)
	}
	openFull(s, tt)
	i := slices.IndexFunc(s.commands(), func(c command) bool { return c.id == "view.fullScreen" })
	if i < 0 {
		t.Fatal("no command of full screen")
	}
	s.commands()[i].run()
	drain(s)
	tt.Frame()
	if screen.on || s.full.open {
		t.Errorf("leaving full screen left the window in it %v, the player open %v", screen.on, s.full.open)
	}
	// Where the system refuses full screen, the player fills the window.
	s.screen.win = refusingScreen{}
	openFull(s, tt)
	if _, ok := tt.Find(locales.FullPlayerClose()); !s.full.open || !ok {
		t.Errorf("refused full screen, the player didn't fill the window: %q", tt.Texts())
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	drain(s)
	tt.Frame()
	if s.full.open {
		t.Error("its key doesn't close the player")
	}
}

// refusingScreen is a window whose system refuses full screen, as a Linux
// window manager may.
type refusingScreen struct{}

func (refusingScreen) IsFullScreen() bool { return false }
func (refusingScreen) SetFullScreen(bool) {}

// TestFullPlayerWaysIn opens the full-screen player by its key, the button
// over the player bar's cover, and what the tray asks the window to show,
// and doesn't with nothing to play.
func TestFullPlayerWaysIn(t *testing.T) {
	s, tt, _ := fullShell(t, 1600, 1000)
	show(s, tt, "/")
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	drain(s)
	tt.Frame()
	if !s.full.open {
		t.Fatal("Ctrl+Shift+F doesn't open the full-screen player")
	}
	s.closeFullPlayer()
	drain(s)
	tt.Frame()
	cover, ok := tt.Find(locales.PlayerOpenNowPlaying())
	if !ok {
		t.Fatal("the player bar has no cover")
	}
	tt.MoveTo(pt(cover.X+cover.W/2, cover.Y+cover.H/2))
	tt.Frame()
	if err := tt.Click(locales.FullPlayerTitle()); err != nil {
		t.Fatalf("the player bar's cover has no Full-screen player button on hover: %v", err)
	}
	drain(s)
	tt.Frame()
	if !s.full.open {
		t.Fatal("the button over the player bar's cover doesn't open the full-screen player")
	}
	s.closeFullPlayer()
	s.open(app.FullPlayerPath)
	drain(s)
	tt.Frame()
	if !s.full.open {
		t.Fatal("the tray's Full-screen player doesn't open it")
	}
	// A link of it opens its page, which closes it.
	if err := tt.Click(testTracks[0].Album.Name); err != nil {
		t.Fatal(err)
	}
	drain(s)
	tt.Frame()
	if s.full.open {
		t.Error("the album's link left the full-screen player open")
	}
	empty := newTestShell(t)
	empty.openFullPlayer()
	if empty.full.open || len(empty.notes) == 0 {
		t.Error("with nothing to play, the full-screen player opened, or said nothing")
	}
}

// TestFullPlayerColumn shows the lyrics in the column at the player's own
// size, which Smaller and Larger move in 4-point steps, kept in the
// settings; what plays next; and none.
func TestFullPlayerColumn(t *testing.T) {
	s, tt, _ := fullShell(t, 1600, 1000)
	openFull(s, tt)
	if !tt.HasText(stageSong[0].Text) {
		t.Fatalf("the column doesn't show the lyrics: %q", tt.Texts())
	}
	if err := tt.Click(locales.FloatingLyricsLarger()); err != nil {
		t.Fatal(err)
	}
	drain(s)
	tt.Frame()
	if got := s.svc.Preferences.Get().FullPlayerLyricsMove; got != settings.FullPlayerLyricsStep {
		t.Errorf("Larger moved the lyrics by %d points", got)
	}
	for range 2 {
		if err := tt.Click(locales.FloatingLyricsSmaller()); err != nil {
			t.Fatal(err)
		}
		drain(s)
		tt.Frame()
	}
	if got := s.svc.Preferences.Get().FullPlayerLyricsMove; got != -settings.FullPlayerLyricsStep {
		t.Errorf("Smaller twice moved the lyrics to %d points", got)
	}
	if err := tt.Click(locales.PanelUpNext()); err != nil {
		t.Fatal(err)
	}
	drain(s)
	tt.Frame()
	if !tt.HasText(testTracks[1].Title) || tt.HasText(stageSong[0].Text) {
		t.Errorf("Up next shows %q", tt.Texts())
	}
	if !turnedOn(tt, locales.PanelUpNext()) || turnedOn(tt, s.lyricsTitle()) {
		t.Error("with Up next beside the player, its button reads as off, or the lyrics' as on")
	}
	clickButton(t, tt, locales.PanelUpNext())
	drain(s)
	tt.Frame()
	if s.full.column != fullNone || tt.HasText(testTracks[1].Title) {
		t.Errorf("Up next again left the column %v: %q", s.full.column, tt.Texts())
	}
	if turnedOn(tt, locales.PanelUpNext()) {
		t.Error("with no column, Up next reads as on")
	}
}

// TestFullLyricsSize steps the lyrics' size with the window's width, and
// keeps it within its bounds whatever the move.
func TestFullLyricsSize(t *testing.T) {
	for _, c := range []struct {
		w          float32
		move, want int
	}{
		{1280, 0, 36}, {1439, 0, 36}, {1440, 0, 40}, {1919, 0, 40}, {1920, 0, 48}, {3840, 0, 48},
		{1280, 8, 44}, {1920, 16, 64}, {1920, 40, 64}, {1280, -12, 24}, {1280, -40, 24},
	} {
		if got := fullLyricsSize(c.w, c.move); got != c.want {
			t.Errorf("%v wide, moved %d: %d points, want %d", c.w, c.move, got, c.want)
		}
	}
	s := newTestShell(t)
	for range 20 {
		s.moveFullLyrics(1920, settings.FullPlayerLyricsStep)
	}
	if got := fullLyricsSize(1920, s.set.FullPlayerLyricsMove); got != settings.MaxFullPlayerLyrics {
		t.Errorf("Larger stops at %d points", got)
	}
	for range 20 {
		s.moveFullLyrics(1920, -settings.FullPlayerLyricsStep)
	}
	if got := fullLyricsSize(1920, s.set.FullPlayerLyricsMove); got != settings.MinFullPlayerLyrics {
		t.Errorf("Smaller stops at %d points", got)
	}
}

// TestFullPlayerFades fades the controls and hides the pointer once music
// played 3 seconds with no move and no key, brings them back on a move,
// and keeps them while paused or while a control has the keyboard's focus.
func TestFullPlayerFades(t *testing.T) {
	s, tt, _ := fullShell(t, 1600, 1000)
	openFull(s, tt)
	tt.MoveTo(pt(400, 400))
	tt.Frame()
	tt.Advance(fullIdle + time.Second)
	tt.Frame()
	if tt.Cursor() != style.CursorNone {
		t.Errorf("3 seconds without a move, the pointer is %v", tt.Cursor())
	}
	tt.MoveTo(pt(420, 400))
	tt.Frame()
	if tt.Cursor() == style.CursorNone {
		t.Error("a move doesn't bring the pointer back")
	}
	s.p.Toggle()
	s.settle(t, func(st player.State) bool { return !st.Playing })
	tt.Frame()
	tt.Advance(2 * fullIdle)
	tt.Frame()
	if tt.Cursor() == style.CursorNone {
		t.Error("paused, the controls fade")
	}
	s.p.Toggle()
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	tt.Advance(2 * fullIdle)
	tt.Frame()
	if tt.Cursor() == style.CursorNone || !s.full.held {
		t.Errorf("with a control's focus from Tab, the controls fade (held %v)", s.full.held)
	}
}

// TestFullPlayerKeepsAwake keeps the display awake while the player shows
// and music plays, and lets it sleep on pause, as the window hides, and
// as the player closes.
func TestFullPlayerKeepsAwake(t *testing.T) {
	saved := keepDisplayAwake
	t.Cleanup(func() { keepDisplayAwake = saved })
	held := 0
	keepDisplayAwake = func(reason string) func() {
		if reason != locales.FullPlayerAwake() {
			t.Errorf("the reason is %q", reason)
		}
		held++
		return func() { held-- }
	}
	s, tt, _ := fullShell(t, 1600, 1000)
	if held != 0 {
		t.Fatal("the display is kept awake before the player opens")
	}
	openFull(s, tt)
	if held != 1 {
		t.Fatalf("open and playing, the display is kept awake %d times", held)
	}
	s.p.Toggle()
	s.settle(t, func(st player.State) bool { return !st.Playing })
	tt.Frame()
	if held != 0 {
		t.Error("paused, the display is kept awake")
	}
	s.p.Toggle()
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt.Frame()
	tt.SetWindowHidden(true)
	tt.Frame()
	if held != 0 {
		t.Error("hidden, the window keeps the display awake")
	}
	tt.SetWindowHidden(false)
	tt.Frame()
	if held != 1 {
		t.Fatalf("shown again, the display is kept awake %d times", held)
	}
	s.closeFullPlayer()
	if held != 0 {
		t.Error("closed, the player keeps the display awake")
	}
}

// TestFullScreenKeys gives Full screen, or leave it, F11, but
// Control-Command-F where F11 shows the desktop; Escape leaves full screen
// on Windows and Linux alone; and no two commands have the same keys of
// their own.
func TestFullScreenKeys(t *testing.T) {
	for goos, want := range map[string]string{"windows": "F11", "linux": "F11", "darwin": "Ctrl+Mod+F", "ios": "Ctrl+Mod+F", "android": "F11"} {
		if got := fullScreenKeysOn(goos); got != want {
			t.Errorf("on %s the keys are %q, want %q", goos, got, want)
		}
	}
	for goos, want := range map[string]bool{"windows": true, "linux": true, "darwin": false} {
		if got := escapeLeaves(goos); got != want {
			t.Errorf("on %s Escape leaves %v", goos, got)
		}
	}
	if got := shortcutLabelOn("darwin", fullScreenKeysOn("darwin")); got != "⌃⌘F" {
		t.Errorf("macOS writes the keys %q", got)
	}
	s := newTestShell(t)
	cmds := s.commands()
	for i, a := range cmds {
		for _, b := range cmds[i+1:] {
			if a.shortcut != "" && sameShortcut(a.shortcut, b.shortcut) {
				t.Errorf("%s and %s both have %s", a.id, b.id, a.shortcut)
			}
		}
	}
	screen := &fakeScreen{s: s}
	s.screen.win = screen
	tt := testerOf(t, s, 1280, 820)
	tt.Key(parseShortcutOrFail(t, fullScreenKeys))
	drain(s)
	tt.Frame()
	if !screen.on || !s.screen.on {
		t.Fatal("its key doesn't put the window in full screen")
	}
	tt.Key(0, ui.KeyEscape)
	drain(s)
	tt.Frame()
	if screen.on == escapeLeaves(runtime.GOOS) {
		t.Errorf("Escape left full screen %v here", !screen.on)
	}
}

// clickButton clicks the button labelled label, where a text says the
// same.
func clickButton(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	a, ok := buttonNamed(tt, label)
	if !ok {
		t.Fatalf("no button %q", label)
	}
	tt.ClickAt(pt(a.Bounds.X+a.Bounds.W/2, a.Bounds.Y+a.Bounds.H/2))
}

// parseShortcutOrFail is the keys of a shortcut, as Tester.Key takes them.
func parseShortcutOrFail(t *testing.T, keys string) (ui.Modifiers, ui.Key) {
	t.Helper()
	mods, key, ok := parseShortcut(keys)
	if !ok {
		t.Fatalf("%q is no shortcut", keys)
	}
	return mods, key
}

// TestFullPlayerOnPhone leaves full screen and the full-screen player out
// of a phone, whose window and now playing sheet fill its screen.
func TestFullPlayerOnPhone(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s := newTestShell(t)
	for _, c := range s.commands() {
		if c.id == "view.fullScreen" || c.id == "view.fullPlayer" {
			t.Errorf("a phone has the command %s", c.id)
		}
	}
	s.p.PlayTracks(testTracks[:1], 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	s.openFullPlayer()
	if s.full.open {
		t.Error("a phone opened the full-screen player")
	}
}

// TestFullPlayerGround lays the player on the now playing ground, which
// moves only while music plays under it.
func TestFullPlayerGround(t *testing.T) {
	s, tt, _ := fullShell(t, 1600, 1000)
	show(s, tt, "/")
	openFull(s, tt)
	if !s.groundMoves() {
		t.Error("playing, the ground under the player is still")
	}
	s.p.Toggle()
	s.settle(t, func(st player.State) bool { return !st.Playing })
	tt.Frame()
	if s.groundMoves() {
		t.Error("paused, the ground under the player moves")
	}
	s.closeFullPlayer()
	if !s.groundMoves() {
		t.Error("the ground of the pages is still")
	}
}

// TestFullPlayerVideo fills the screen with the picture of a music video
// with no column, its stream picked for the screen at its pixels, and opens
// the player from a double click on the picture of the now playing page.
func TestFullPlayerVideo(t *testing.T) {
	saved := fullScreenDisplay
	t.Cleanup(func() { fullScreenDisplay = saved })
	fullScreenDisplay = func(*shell) (float32, float32, bool) { return 1920, 1080, true }
	track := musicVideo()
	s, tt, page, _ := videoShell(t, track)
	waitScript(t, s, page, "mv.load(")
	s.screen.win = &fakeScreen{s: s}
	r, ok := tt.Find("Music video: " + track.Title)
	if !ok {
		t.Fatalf("no picture: %q", tt.Texts())
	}
	// A double click: its second press tells the system's count.
	tt.ClickAt(pt(r.X+r.W/2, r.Y+r.H/2))
	tt.ClickCount(pt(r.X+r.W/2, r.Y+r.H/2), 2)
	drain(s)
	tt.Frame()
	if !s.full.open {
		t.Fatal("a double click on the picture doesn't open the full-screen player")
	}
	s.setFullColumn(fullNone)
	drain(s)
	tt.Advance(time.Second)
	if r, ok := tt.Find("Music video: " + track.Title); !ok || r.W != 1600 || r.H != 900 {
		t.Errorf("with no column, the picture is %v × %v, not the window's width", r.W, r.H)
	}
	if _, ok := tt.Find(locales.FullPlayerClose()); !ok {
		t.Error("no controls over the picture")
	}
	pw, ph := s.videoPixels(track, videoAsk{full: true})
	if pw != int(1920*max(s.pixelScale, videoAtLeast)) || ph != int(1080*max(s.pixelScale, videoAtLeast)) {
		t.Errorf("the stream is picked for %d × %d pixels", pw, ph)
	}
	if _, asked := s.loads[videoKey(track.ID, 0, pw, ph)]; !asked {
		t.Errorf("the player asked for no stream of the screen's size: %v", loadKeys(s.loads))
	}
}
