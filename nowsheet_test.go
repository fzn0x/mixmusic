package main

import (
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/spotify"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// sheetShell is a phone's window, 390 by 844 with an iPhone's bars, with
// three tracks queued, and its now playing sheet open from the player bar.
func sheetShell(t *testing.T) (*shell, *ui.Tester) {
	t.Helper()
	s := newTestShellWith(t, nil, func(a *app.App) player.Services { return testPlayer{a: a} },
		player.Saved{Tracks: []media.Track{testTracks[0], testTracks[1], testTracks[2]}})
	tt := testerOf(t, s, 390, 844)
	tt.SetInsets(47, 0, 34, 0)
	show(s, tt, "/")
	tapBarSong(t, s, tt)
	settle(tt)
	if !s.phone.sheet.Peek() {
		t.Fatal("the player bar opened no sheet")
	}
	return s, tt
}

// TestPhoneSheetQueueCovers has the queue's page of a phone's now playing
// sheet ask for its covers: the pager moves its pages by a pose, under
// which MyGo's InView read false, and the covers stayed grey
// (egoist/mygo#4425).
func TestPhoneSheetQueueCovers(t *testing.T) {
	tracks := slices.Clone(testTracks[:3])
	for i := range tracks {
		tracks[i].Artwork = []media.Image{{URL: "https://i.ytimg.com/vi/sheet" + strconv.Itoa(i) + "/hqdefault.jpg", Width: 480, Height: 360}}
	}
	s := newTestShellWith(t, nil, func(a *app.App) player.Services { return testPlayer{a: a} }, player.Saved{Tracks: tracks})
	tt := testerOf(t, s, 390, 844)
	tt.SetInsets(47, 0, 34, 0)
	show(s, tt, "/")
	tapBarSong(t, s, tt)
	settle(tt)
	s.phone.pageSig().Set(sheetQueue)
	settle(tt)
	drain(s)
	settle(tt)
	if !tt.HasText(testTracks[1].Title) {
		t.Fatalf("no queue: %q", tt.Texts())
	}
	asked := map[string]bool{}
	for k := range s.art.m {
		asked[k.url] = true
	}
	for _, tr := range tracks {
		if url := artworkURL(tr.Artwork, s.artPixels(40)); !asked[url] {
			t.Errorf("the queue's page didn't ask for the cover of %s (%s): %v", tr.Title, url, asked)
		}
	}
}

// TestSheetUnderTheSystemBar has the now playing sheet reach the system's
// bar over the pages, with no strip of the page between them (#1226),
// whether the bar is over the window, as an iPhone's, or above it, as
// Android's, and leave a gap under a status bar alone.
func TestSheetUnderTheSystemBar(t *testing.T) {
	defer func(was func(*shell) bool) { systemBarNames = was }(systemBarNames)
	for _, c := range []struct {
		bar      bool
		top, gap float32
	}{{true, 91, 0}, {true, 0, 0}, {false, 47, sheetGap}} {
		systemBarNames = func(*shell) bool { return c.bar }
		_, tt := sheetShell(t)
		tt.SetInsets(c.top, 0, 34, 0)
		settle(tt)
		a, ok := tt.AccessByRole(ui.RoleDialog, locales.NowPlayingTitle())
		if !ok {
			t.Fatalf("no sheet: %q", tt.Texts())
		}
		if gap := a.Bounds.Y - c.top; gap < c.gap-0.5 || gap > c.gap+0.5 {
			t.Errorf("the system's bar %v, %v down: the sheet starts %v under it, not %v", c.bar, c.top, gap, c.gap)
		}
	}
}

// TestSheetJoinsTheSystemBar has the now playing sheet look like one with the
// system's bar right over it: to the window's sides at its top, where round
// corners left the page under it, dimmed as the bar isn't (#1816). An iPhone's bar,
// which lies over the window, shows the sheet's color. The bar names the sheet
// meanwhile, and its way back closes it, and leaves the page; the pages before keep
// their names. A finger pulls it down with round corners, as it has under a status
// bar alone.
func TestSheetJoinsTheSystemBar(t *testing.T) {
	defer func(was func(*shell) bool) { systemBarNames = was }(systemBarNames)
	for _, c := range []struct {
		bar bool
		top float32
	}{
		{true, 0},   // over the content, as Android's
		{true, 91},  // over the window, as an iPhone's
		{false, 47}, // under a status bar
	} {
		bar := c.bar
		systemBarNames = func(*shell) bool { return bar }
		s, tt := sheetShell(t)
		tt.SetInsets(c.top, 0, 34, 0)
		// Light, for the dimmed page to show beside the sheet.
		wear(s, "daylight", nil)
		show(s, tt, "/")
		show(s, tt, "/settings/appearance")
		settle(tt)
		if got := s.router.Title(); got != locales.SettingsTitle() {
			t.Fatalf("the bar names the page %q", got)
		}
		s.openNowSheet()
		drain(s)
		settle(tt)
		starts := func() int {
			t.Helper()
			a, ok := tt.AccessByRole(ui.RoleDialog, locales.NowPlayingTitle())
			if !ok {
				t.Fatal("no sheet")
			}
			return int(a.Bounds.Y) + 2
		}
		corner := func() bool {
			img, y := tt.Image(), starts()
			return img.RGBAAt(2, y) != img.RGBAAt(195, y)
		}
		if round := corner(); round == bar {
			t.Errorf("the system's bar %v: the sheet's corners are round: %v", bar, round)
		}
		if got := s.router.Title(); got != locales.NowPlayingTitle() {
			t.Errorf("the bar names the sheet %q", got)
		}
		// under is whether the bar, as an iPhone's, shows the sheet's color.
		under := func() bool {
			img := tt.Image()
			return img.RGBAAt(195, int(c.top)/2) == img.RGBAAt(195, starts())
		}
		if c.top > 0 && under() != bar {
			t.Errorf("the system's bar %v: the sheet's color goes on under it: %v", bar, !bar)
		}
		// The system's bar is a view of its own, as the button's here, whose menu
		// names the pages before.
		way := newTester(t, s, func() { ui.BackButton(s.router) }, 60, 40)
		before := func(when string) {
			t.Helper()
			way.Frame()
			if err := way.RightClick("Back"); err != nil {
				t.Fatal(err)
			}
			if got := way.Menu(); len(got) != 1 || got[0] != locales.ShellTitleHome() {
				t.Errorf("%s, the page before is named %q", when, got)
			}
			way.CloseMenu()
		}
		before("with the sheet")
		// The full-screen lyrics have the pages made again.
		for range 2 {
			s.toggleStage()
			drain(s)
			settle(tt)
		}
		tt.FingerDown(pt(195, 300))
		for y := float32(300); y <= 360; y += 10 {
			tt.FingerMove(pt(195, y))
			tt.Advance(50 * time.Millisecond)
		}
		if !corner() {
			t.Errorf("the system's bar %v: pulled down, the sheet's corners aren't round", bar)
		}
		// Nor does its color go on over them.
		if img, y := tt.Image(), starts(); img.RGBAAt(195, y-12) == img.RGBAAt(195, y) {
			t.Errorf("the system's bar %v: pulled down, the sheet's color shows over it", bar)
		}
		tt.FingerUp(pt(195, 360))
		settle(tt)
		if !s.phone.sheet.Peek() {
			t.Fatal("a short pull closed the sheet")
		}
		if err := way.Click("Back"); err != nil {
			t.Fatal(err)
		}
		drain(s)
		settle(tt)
		if s.phone.sheet.Peek() || s.router.Path() != "/settings/appearance" || s.router.Title() != locales.SettingsTitle() {
			t.Errorf("the way back left the sheet %v, at %s, named %q", s.phone.sheet.Peek(), s.router.Path(), s.router.Title())
		}
		before("with the sheet closed")
	}
}

// settle lets what moves, as the sheet and its pages, come to rest.
func settle(tt *ui.Tester) {
	for range 10 {
		tt.Advance(100 * time.Millisecond)
	}
}

// fingerSwipe drags a finger from (x0, y0) to (x1, y1) and lets it go.
func fingerSwipe(tt *ui.Tester, x0, y0, x1, y1 float32) {
	tt.FingerDown(pt(x0, y0))
	for i := float32(1); i <= 10; i++ {
		tt.FingerMove(pt(x0+(x1-x0)*i/10, y0+(y1-y0)*i/10))
		tt.Advance(16 * time.Millisecond)
	}
	tt.FingerUp(pt(x1, y1))
	settle(tt)
}

// flick is a fast swipe by one finger from (x0, y0) to (x1, y1), which it
// lets go of as it moves.
func flick(tt *ui.Tester, x0, y0, x1, y1 float32) {
	tt.FingerDown(pt(x0, y0))
	for i := float32(1); i <= 4; i++ {
		tt.Frame()
		tt.FingerMove(pt(x0+(x1-x0)*i/4, y0+(y1-y0)*i/4))
	}
	tt.FingerUp(pt(x1, y1))
	settle(tt)
}

// TestPhoneNowPlayingSheet opens the now playing sheet from the phone's
// player bar, over the page shown: the cover and the controls first, then
// the queue by its chip and the lyrics by a swipe. Escape, as Android's
// back, closes it.
func TestPhoneNowPlayingSheet(t *testing.T) {
	s, tt := sheetShell(t)
	if s.router.Path() != "/" {
		t.Errorf("the sheet went to %q", s.router.Path())
	}
	for _, label := range []string{locales.PlayerShuffle(), locales.PlayerPrevious(), locales.PlayerSeek(), locales.LyricsFullScreen()} {
		if _, ok := tt.Find(label); !ok {
			t.Errorf("the sheet's first page has no %q", label)
		}
	}
	tapOn(t, s, tt, s.lk.words(locales.PanelUpNext()))
	settle(tt)
	if s.phone.pages.Peek() != sheetQueue || !tt.HasText("Strobe") {
		t.Fatalf("Up next shows page %d: %q", s.phone.pages.Peek(), tt.Texts())
	}
	fingerSwipe(tt, 60, 500, 340, 500)
	if s.phone.pages.Peek() != sheetLyrics {
		t.Errorf("a swipe from the queue went to page %d, want the lyrics", s.phone.pages.Peek())
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if _, ok := tt.Find(locales.PlayerShuffle()); s.phone.sheet.Peek() || ok {
		t.Errorf("Escape left the sheet open %v, its controls showing %v", s.phone.sheet.Peek(), ok)
	}
}

// TestPhoneSheetSeekKeepsTheFinger seeks where a finger drags the sheet's
// seek bar, either way from its middle, at once or after holding it, while
// the bar and the sheet's pages stay (#1038). The pages took the finger
// from the bar and slid along with it, toward the lyrics, and the seek
// stayed at the middle, where the finger went down.
func TestPhoneSheetSeekKeepsTheFinger(t *testing.T) {
	for _, hold := range []time.Duration{0, 200 * time.Millisecond} {
		at := map[float32]float64{}
		for _, dir := range []float32{-1, 1} {
			asDevice(t, "android", 393, 873)
			s := newTestShell(t)
			s.p.PlayTracks(testTracks[:1], 0)
			s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
			tt := testerOf(t, s, 393, 873)
			s.openNowSheet()
			tt.Frame()
			settle(tt)
			bar, ok := tt.Find(locales.PlayerSeek())
			if !ok {
				t.Fatalf("the sheet has no seek bar: %q", tt.Texts())
			}
			x, y := bar.X+bar.W/2, bar.Y+bar.H/2
			tt.FingerDown(pt(x, y))
			tt.Advance(hold)
			for i := float32(1); i <= 8; i++ {
				tt.FingerMove(pt(x+dir*i*12, y))
				tt.Advance(16 * time.Millisecond)
			}
			moved, _ := tt.Find(locales.PlayerSeek())
			at[dir] = s.seekSig().Peek()
			tt.FingerUp(pt(x+dir*96, y))
			settle(tt)
			if moved.X != bar.X || s.phone.pages.Peek() != sheetPlaying {
				t.Errorf("a drag of %+.0f after %v: the bar went from %v to %v, and the sheet to page %d",
					dir*96, hold, bar.X, moved.X, s.phone.pages.Peek())
			}
		}
		// 96 DIPs either way of the bar's middle: a third of the track at least.
		if at[1]-at[-1] < 60 {
			t.Errorf("after %v, a drag back sought %.1f s and one on %.1f s", hold, at[-1], at[1])
		}
	}
}

// TestPhoneSheetSeekBackAndForth keeps a finger dragging the sheet's seek
// bar when it scrubs back and forth across its start point with vertical
// drift (#1222): before the fix, the sheet panel (tall phone) or
// overflowing page scroller (short phone with insets) cancelled the press
// mid-drag; on real async playback, dropping s.seeking snaps the bar back
// before the seek completes.
func TestPhoneSheetSeekBackAndForth(t *testing.T) {
	for _, d := range []struct {
		w, h   int
		insets bool
		dirY   float32
	}{
		{393, 873, false, 1},
		{360, 640, true, -1},
	} {
		asDevice(t, "android", d.w, d.h)
		s := newTestShell(t)
		s.p.PlayTracks(testTracks[:1], 0)
		s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
		tt := testerOf(t, s, d.w, d.h)
		if d.insets {
			tt.SetInsets(24, 0, 48, 0)
		}
		s.openNowSheet()
		tt.Frame()
		settle(tt)
		bar, ok := tt.Find(locales.PlayerSeek())
		if !ok {
			t.Fatalf("%dx%d: the sheet has no seek bar: %q", d.w, d.h, tt.Texts())
		}
		dur := ms(testTracks[0].DurationMs).Seconds()
		midpoint := dur / 2
		x, y := bar.X+bar.W/2, bar.Y+bar.H/2
		move := func(px, py float32) {
			tt.FingerMove(pt(px, py))
			tt.Advance(16 * time.Millisecond)
		}
		tt.FingerDown(pt(x, y))
		for i := float32(1); i <= 4; i++ {
			move(x+i*20, y+d.dirY*i)
		}
		if !s.seeking || s.seekSig().Peek() <= midpoint+20 {
			t.Fatalf("%dx%d: dragging right, seeking=%v seekTo=%.1f (mid=%.1f)", d.w, d.h, s.seeking, s.seekSig().Peek(), midpoint)
		}
		// Cross back over x0 with enough vertical drift that |dy| > |dx|
		// and hypot(dx, dy) >= touchSlop (8 DIPs).
		for _, pt := range [][2]float32{
			{x + 40, y + d.dirY*8},
			{x + 4, y + d.dirY*12},
			{x, y + d.dirY*14},
			{x - 40, y + d.dirY*14},
			{x - 80, y + d.dirY*14},
		} {
			move(pt[0], pt[1])
		}
		moved, _ := tt.Find(locales.PlayerSeek())
		if !s.seeking {
			t.Errorf("%dx%d: dragging back with vertical drift cancelled the seek (seekTo=%.1f, pos=%.1f)", d.w, d.h, s.seekSig().Peek(), s.st.Position.Seconds())
		}
		if s.seekSig().Peek() >= midpoint-20 {
			t.Errorf("%dx%d: dragging left sought %.1f s, want below %.1f s", d.w, d.h, s.seekSig().Peek(), midpoint-20)
		}
		if !s.phone.sheet.Peek() || s.phone.pages.Peek() != sheetPlaying || moved.X != bar.X || moved.Y < bar.Y-0.5 || moved.Y > bar.Y+0.5 {
			t.Errorf("%dx%d: sheet=%v page=%d bar moved from %v to %v", d.w, d.h, s.phone.sheet.Peek(), s.phone.pages.Peek(), bar, moved)
		}
		for _, pt := range [][2]float32{
			{x - 20, y + d.dirY*16},
			{x, y + d.dirY*17},
			{x + 60, y + d.dirY*18},
		} {
			move(pt[0], pt[1])
		}
		if !s.seeking || s.seekSig().Peek() <= midpoint+15 {
			t.Errorf("%dx%d: dragging right again, seeking=%v seekTo=%.1f (mid=%.1f)", d.w, d.h, s.seeking, s.seekSig().Peek(), midpoint)
		}
		want := s.seekSig().Peek()
		tt.FingerUp(pt(x+60, y+d.dirY*18))
		settle(tt)
		sought(s)
		if !s.phone.sheet.Peek() {
			t.Errorf("%dx%d: releasing the seek bar closed the sheet", d.w, d.h)
		}
		if got := s.p.State().Position.Seconds(); got < want-1 || got > want+1 {
			t.Errorf("%dx%d: released at %.1f s, track moved to %.1f s", d.w, d.h, want, got)
		}
	}
}

// TestPhoneNowPlayingSheetCloses closes the sheet by a swipe down from its
// top, by its button, as the window widens past a phone's, and as a link in
// it opens another page.
func TestPhoneNowPlayingSheetCloses(t *testing.T) {
	s, tt := sheetShell(t)
	fingerSwipe(tt, 195, 60, 195, 820)
	if s.phone.sheet.Peek() {
		t.Error("a swipe down left the sheet open")
	}

	s, tt = sheetShell(t)
	tapOn(t, s, tt, locales.PanelClose(locales.NowPlayingTitle()))
	settle(tt)
	if s.phone.sheet.Peek() {
		t.Error("its close button left the sheet open")
	}

	s, tt = sheetShell(t)
	tt.Resize(1280, 820)
	if s.phone.sheet.Peek() {
		t.Error("a window as wide as a computer's kept the sheet")
	}

	s, tt = sheetShell(t)
	s.navigate(albumPath("yt:album"))
	tt.Frame()
	if s.phone.sheet.Peek() {
		t.Error("another page shown, the sheet stayed open over it")
	}
}

// TestPhoneSheetFillsTheScreen lays the sheet's first page out over the
// whole screen of a tall phone, as a Galaxy S24+'s 412 by 915 DIPs: the
// cover at the top, the title, the seek bar and the buttons at the foot,
// not with the foot empty (#1036). A short phone's page keeps its buttons
// under its seek bar, and scrolls.
func TestPhoneSheetFillsTheScreen(t *testing.T) {
	for _, d := range []struct {
		w, h int
		tall bool
	}{{412, 915, true}, {360, 640, false}} {
		asDevice(t, "android", d.w, d.h)
		s := newTestShell(t)
		s.p.PlayTracks(testTracks[:1], 0)
		s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
		tt := testerOf(t, s, d.w, d.h)
		tt.SetInsets(24, 0, 48, 0)
		s.openNowSheet()
		tt.Frame()
		settle(tt)
		bar, ok := tt.Find(locales.PlayerSeek())
		if !ok {
			t.Fatalf("%dx%d: the sheet shows no seek bar: %q", d.w, d.h, tt.Texts())
		}
		// The sheet's like button, under its seek bar: the player bar under
		// the sheet has one too.
		var like ui.Rect
		for _, a := range tt.AccessAll() {
			if a.Name == locales.PlayerLike() && a.Bounds.Y > bar.Y {
				like = a.Bounds
			}
		}
		if like.H == 0 {
			t.Fatalf("%dx%d: the sheet shows no like button under its seek bar", d.w, d.h)
		}
		// The page's foot: the screen's, over the home bar, less the page's
		// padding and the buttons' room.
		if foot := float32(d.h - 48 - 24 - 48); d.tall && like.Y+like.H < foot {
			t.Errorf("%dx%d: the buttons end at %v, over an empty foot from %v", d.w, d.h, like.Y+like.H, foot)
		}
	}
}

// TestPhoneNowPlayingSheetStage opens the full-screen lyrics from the
// sheet's first page and from its lyrics.
func TestPhoneNowPlayingSheetStage(t *testing.T) {
	s, tt := sheetShell(t)
	tapOn(t, s, tt, locales.LyricsFullScreen())
	if !s.stageOpen().Peek() {
		t.Error("the sheet's full screen button left the lyrics closed")
	}
	s.stageOpen().Set(false)
	s.phone.pages.Set(sheetLyrics)
	settle(tt)
	// The first page's own, off the screen now, comes first.
	for _, a := range tt.AccessAll() {
		if a.Name == locales.LyricsFullScreen() && !a.Offscreen {
			tap(s, tt, a.Bounds.X+a.Bounds.W/2, a.Bounds.Y+a.Bounds.H/2)
			break
		}
	}
	if !s.stageOpen().Peek() {
		t.Error("the sheet's lyrics' full screen button left them closed")
	}
}

// TestPhoneLyricsStayWhereScrolled keeps the sheet's synced lyrics where a
// finger scrolled them, to read the lines to come, for ten seconds as the
// song goes on to other lines, then follows the song again (#1053): they
// went back to the line sung after four, while still read.
func TestPhoneLyricsStayWhereScrolled(t *testing.T) {
	s, tt, at := sheetLyricsAt(t, 20)
	if got := s.lyricsView.sheet.scrolled; got != 10 {
		t.Fatalf("at 20 s the lyrics follow line %d, want 10", got)
	}
	// A finger scrolls ahead, then rests as its user reads.
	x, y := float32(196), float32(700)
	tt.FingerDown(pt(x, y))
	for i := 1; i <= 10; i++ {
		tt.FingerMove(pt(x, y-float32(i)*30))
		tt.Advance(16 * time.Millisecond)
	}
	// Still as it lifts, so that it flings nothing on.
	tt.Advance(300 * time.Millisecond)
	tt.FingerUp(pt(x, y-300))
	read, ok := tt.Find("Line number 20")
	if !ok {
		t.Fatalf("the finger didn't scroll to line 20: %q", tt.Texts())
	}
	// Six seconds on, three lines later: still where the finger left them.
	tt.Advance(6 * time.Second)
	at(26)
	if got, _ := tt.Find("Line number 20"); got != read || s.lyricsView.sheet.scrolled != 10 {
		t.Errorf("six seconds on, line 20 went from %v to %v, the lyrics follow line %d", read, got, s.lyricsView.sheet.scrolled)
	}
	// Past ten seconds, the lyrics follow the song again.
	tt.Advance(5 * time.Second)
	at(32)
	tt.Advance(time.Second)
	if got := s.lyricsView.sheet.scrolled; got != 16 {
		t.Errorf("eleven seconds on, the lyrics follow line %d, want 16", got)
	}
}

// sheetLyricsAt opens the now playing sheet's lyrics on an Android phone,
// 393 by 873, with a song playing whose 40 synced lines, "Line number
// one" on, each last two seconds, at sec seconds into it. at moves the
// song to another second. The time of the user's scrolling is the
// Tester's.
func sheetLyricsAt(t *testing.T, sec int) (s *shell, tt *ui.Tester, at func(sec int)) {
	t.Helper()
	asDevice(t, "android", 393, 873)
	s = newTestShell(t)
	track := testTracks[0]
	var lines []lyrics.Line
	for i := range 40 {
		lines = append(lines, lyrics.Line{TimeMs: i * 2000, Text: "Line number " + count(i)})
	}
	s.loads["lyrics:"+track.ID] = &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{Synced: true, Source: "Unison", Language: "en", Lines: lines}}
	s.p.PlayTracks([]media.Track{track}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
	tt = testerOf(t, s, 393, 873)
	was := lyricsNow
	t.Cleanup(func() { lyricsNow = was })
	lyricsNow = func() time.Time { return s.ctx.Now() }
	at = func(sec int) {
		t.Helper()
		pos := time.Duration(sec) * time.Second
		s.p.Time(pos, 200*time.Second)
		s.settle(t, func(st player.State) bool { return st.Position == pos })
		tt.Frame()
	}
	at(sec)
	// The lines under the cover are these lines too (coverlyrics.go).
	s.setPref(func(st *settings.Settings) { st.CoverLyrics = false })
	s.openNowSheet()
	s.phone.pages.Set(sheetLyrics)
	tt.Frame()
	tt.Advance(time.Second)
	return s, tt, at
}

// TestPhoneLyricsRank sets the line sung apart in the sheet's synced
// lyrics by its size too (#1057): the others are drawn at restScale, their
// words starting where the line sung's do, and the next line sung grows
// to its size as the song reaches it, rather than jumps.
func TestPhoneLyricsRank(t *testing.T) {
	drawnLines(t)
	_, tt, at := sheetLyricsAt(t, 20)
	box := func(n int) ui.Rect {
		t.Helper()
		r, ok := tt.Find("Line number " + count(n))
		if !ok {
			t.Fatalf("no line %d: %q", n, tt.Texts())
		}
		return r
	}
	// The width of a line, and where its words start, 24 DIPs in by its
	// scale.
	width := func(r ui.Rect) float32 { return r.W / 393 }
	start := func(r ui.Rect) float32 { return r.X + 24*r.W/393 }
	near := func(a, b float32) bool { return a-b < 0.01 && b-a < 0.01 }
	sung, before, after := box(10), box(9), box(11)
	if !near(width(sung), 1) || !near(width(before), restScale) || !near(width(after), restScale) {
		t.Errorf("at line 10, lines 9, 10 and 11 are drawn at %v, %v and %v of their size, want %v, 1 and %v",
			width(before), width(sung), width(after), restScale, restScale)
	}
	if !near(start(before), start(sung)) || !near(start(after), start(sung)) {
		t.Errorf("the words of lines 9, 10 and 11 start at %v, %v and %v", start(before), start(sung), start(after))
	}
	at(22)
	tt.Advance(rankMotion / 3)
	if w := width(box(11)); w <= restScale+0.01 || w >= 0.99 {
		t.Errorf("a third of the way, line 11 is drawn at %v of its size, want between %v and 1", w, restScale)
	}
	tt.Advance(time.Second)
	if w, was := width(box(11)), width(box(10)); !near(w, 1) || !near(was, restScale) {
		t.Errorf("at line 11, lines 10 and 11 are drawn at %v and %v of their size, want %v and 1", was, w, restScale)
	}
}

// TestPhoneSheetConnectDevices offers Spotify Connect's devices in the
// sheet's button row, as the player bar of a computer does, only while
// Spotify plays on Connect, and lists the devices in the same picker.
func TestPhoneSheetConnectDevices(t *testing.T) {
	s, tt := sheetShell(t)
	// A new install on Linux plays Spotify on Connect already, and in
	// MixMusic on Windows and macOS: start from YouTube Music on each.
	if _, err := s.svc.Preferences.Update(func(st *settings.Settings) {
		st.SpotifyPlayback = settings.SpotifyPlaybackMatch
	}); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	drain(s)
	tt.Frame()
	label := locales.PlayerDevices()
	if _, ok := tt.Find(label); ok {
		t.Fatal("a devices button while Spotify doesn't play on Connect")
	}
	if _, err := s.svc.Preferences.Update(func(st *settings.Settings) {
		st.SpotifyOn = true
		st.SpotifyPlayback = settings.SpotifyPlaybackConnect
	}); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	drain(s)
	tt.Frame()
	settle(tt)
	// What Spotify answers, which the test's closed proxy can't.
	s.loads["devices"] = &loaded[[]spotify.Device]{done: true, value: []spotify.Device{{ID: "phone", Name: "Kitchen speaker", Active: true}}}
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("no %q: %q", label, tt.Texts())
	}
	tt.FingerDown(pt(r.X+r.W/2, r.Y+r.H/2))
	tt.FingerUp(pt(r.X+r.W/2, r.Y+r.H/2))
	want := []string{locales.PlayerDeviceDefault(), locales.PlayerDeviceActive("Kitchen speaker")}
	if got := tt.Menu(); !slices.Equal(got, want) {
		t.Errorf("menu %q, want %q", got, want)
	}
	// A web session can't reach Spotify Connect: no devices button (#1518).
	signedInAs(s, app.SpotifyAccount{SignedIn: true, WebSession: true})
	s.drain()
	tt.Frame()
	settle(tt)
	if _, ok := tt.Find(label); ok {
		t.Error("Spotify Connect's devices button with a web session")
	}
}
