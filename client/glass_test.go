package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/colorfile"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/room/roomtest"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// glassShell is a shell in the Glass layout and a theme, whose panes blur, as
// on a GPU, or don't.
func glassShell(t *testing.T, theme string, blurs bool) *shell {
	t.Helper()
	return inGlass(t, newTestShell(t), theme, blurs)
}

// inGlass is s in the Glass layout, as glassShell's.
func inGlass(t *testing.T, s *shell, theme string, blurs bool) *shell {
	t.Helper()
	was := paneBlurs
	paneBlurs = func(*ui.Painter) bool { return blurs }
	t.Cleanup(func() { paneBlurs = was })
	s.setPref(func(st *settings.Settings) { st.Layout = settings.LayoutGlass })
	s.panel.Set("")
	wear(s, theme, nil)
	return s
}

// glassPlayer is how high the Glass layout's player bar is.
const glassPlayer = 100

// focusRect is the place in the window of what has the focus.
func focusRect(tt *ui.Tester) (name string, r ui.Rect, ok bool) {
	for _, a := range tt.AccessAll() {
		if a.Focused {
			name, r, ok = a.Name, a.UnclippedBounds, true
		}
	}
	return name, r, ok
}

// TestGlassPagesRunUnderTheBars has a page of the Glass layout start under the
// top bar, go on under it and the player bar as it scrolls, and end above the
// player bar.
func TestGlassPagesRunUnderTheBars(t *testing.T) {
	s := glassShell(t, "mix", false)
	p := longPlaylist(s, "yt:PLlong", "Late night drive", 40)
	tt := tester(t, s)
	show(s, tt, playlistPath(p.ID))
	const bar, foot float32 = 48, 820 - glassPlayer - glassMargin
	first, last := p.Tracks[0].Title, p.Tracks[len(p.Tracks)-1].Title
	if r, ok := tt.Find("shuffle"); !ok || r.Y < bar {
		t.Errorf("the page's button is at %v, %v, under the top bar", r, ok)
	}
	if r, ok := tt.Find(first); !ok || r.Y < bar || r.Y+r.H > foot {
		t.Errorf("the first track is at %v, not between %v and %v", r, bar, foot)
	}
	pg := s.hereOf("")
	if want := foot - bar; pg.view != want {
		t.Errorf("the page shows %v of itself between the bars, not %v", pg.view, want)
	}
	// underTop is a track that shows under the top bar, the page scrolled.
	underTop := func() string {
		s.pageScrolled().ScrollTo(0, 600)
		tt.Advance(time.Second)
		for _, a := range tt.AccessAll() {
			if a.Bounds.X > 240 && a.Bounds.H > 0 && a.Bounds.Y < bar-1 && a.UnclippedBounds.Y+a.UnclippedBounds.H > bar+1 && a.Bounds.H < 100 {
				return a.Name
			}
		}
		return ""
	}
	if underTop() == "" {
		t.Error("no track shows under the top bar")
	}
	s.scrollOf(pg).ScrollTo(0, s.scrollOf(pg).MaxY())
	tt.Advance(time.Second)
	if r, ok := tt.Find(last); !ok || r.Y+r.H > foot || r.Y < bar {
		t.Errorf("at the page's end, its last track is at %v, not between %v and %v", r, bar, foot)
	}
	if player, ok := tt.Find("Volume"); ok && (player.Y < foot || player.Y+player.H > 820-glassMargin) {
		t.Errorf("the player bar's volume is at %v, not in the bar", player)
	}
	// The other layouts have their pages between the bars.
	s.setPref(func(st *settings.Settings) { st.Layout = settings.LayoutBlend })
	s.restyle()
	redraw(s)
	tt.Advance(time.Second)
	if shown := underTop(); shown != "" {
		t.Errorf("in the Blend layout, %q shows under the top bar", shown)
	}
}

// TestGlassFocusComesOutFromUnderTheBars goes through a page of settings, of
// rows, switches, sliders and text fields, with Tab, and back with Shift and
// Tab: each control that takes the focus shows between the bars.
func TestGlassFocusComesOutFromUnderTheBars(t *testing.T) {
	s := inGlass(t, statsShell(t), "mix", false)
	tt := tester(t, s)
	list := playlistPath(longPlaylist(s, "yt:PLlong", "Late night drive", 40).ID)
	for _, path := range []string{"/settings/playback", "/settings/accounts", "/stats", list} {
		const top, foot float32 = 48, 820 - glassPlayer - glassMargin
		// The bars' own controls, on a page with nothing under them.
		bars := map[string]bool{}
		show(s, tt, "/nothing")
		for _, a := range tt.AccessAll() {
			if a.Bounds.Y >= foot || a.Bounds.Y+a.Bounds.H <= top {
				bars[a.Name] = true
			}
		}
		show(s, tt, path)
		if path == "/stats" {
			click(t, s, tt, "All time")
		}
		seen := map[string]bool{}
		walk := func(mods ui.Modifiers, key ui.Key, steps int) {
			for range steps {
				tt.Key(mods, key)
				drain(s)
				tt.Frame()
				tt.Frame()
				name, r, ok := focusRect(tt)
				pg := s.hereOf("")
				// The rail's controls and the bars' own don't scroll.
				if !ok || pg == nil || r.X < pg.content.LayoutBounds().X || bars[name] {
					continue
				}
				seen[name] = true
				if r.Y < top-0.5 || r.Y+r.H > foot+0.5 {
					t.Errorf("%s: %q has the focus at %v, not between %v and %v", path, name, r, top, foot)
				}
			}
		}
		// The tracks are one stop of Tab, and the arrows go through them.
		on, back, by := ui.KeyTab, ui.KeyTab, ui.Shift
		if path == list {
			focusRow(t, s, tt, testTracks[0].Title+" 0")
			on, back, by = ui.KeyDown, ui.KeyUp, 0
		}
		walk(0, on, 60)
		if len(seen) < 8 || s.pageScrolled().Y() == 0 {
			t.Errorf("%s: Tab went through %d controls, %v, to %v down the page of %v", path, len(seen), seen, s.pageScrolled().Y(), s.pageScrolled().MaxY())
		}
		walk(by, back, 50)
		if path == "/settings/playback" {
			// The field of a time, reached from the control after it, at the
			// top of what shows.
			field := "Lyrics timing of every song, in milliseconds"
			if err := tt.Focus(field); err != nil {
				t.Fatal(err)
			}
			tt.Advance(time.Second)
			walk(0, ui.KeyTab, 1)
			_, r, _ := focusRect(tt)
			s.pageScrolled().ScrollTo(0, s.pageScrolled().Y()+r.Y-60)
			tt.Advance(time.Second)
			delete(seen, field)
			walk(ui.Shift, ui.KeyTab, 3)
			if !seen[field] {
				t.Errorf("Shift and Tab don't come to %q: %v", field, seen)
			}
		}
	}
}

// TestGlassSeekComesOut goes back up the now playing page with Shift and Tab:
// its own seek slider shows between the bars as it takes the focus.
func TestGlassSeekComesOut(t *testing.T) {
	s, _ := sungOn(t, "/now-playing", "en", numberedLines(), 0)
	inGlass(t, s, "mix", false)
	// A low window, whose page has room to scroll.
	tt := testerOf(t, s, 1280, 560)
	show(s, tt, "/now-playing")
	pg := s.hereOf("")
	tab := func(mods ui.Modifiers) (string, ui.Rect) {
		tt.Key(mods, ui.KeyTab)
		drain(s)
		tt.Frame()
		tt.Advance(time.Second)
		name, r, _ := focusRect(tt)
		return name, r
	}
	for range 60 {
		if name, _ := tab(0); name == "Seek" && pg.content.FocusWithin() {
			break
		}
	}
	if name, _, _ := focusRect(tt); name != "Seek" {
		t.Fatalf("Tab comes to %q, not to the page's seek slider", name)
	}
	tab(0)
	s.pageScrolled().ScrollTo(0, s.pageScrolled().MaxY())
	tt.Advance(time.Second)
	if name, r := tab(ui.Shift); name != "Seek" || r.Y < 48 {
		t.Errorf("%q has the focus at %v, under the top bar, the page at %v of %v", name, r, s.pageScrolled().Y(), s.pageScrolled().MaxY())
	}
}

// TestGlassPageKeys turns a page by what shows of it between the bars, a line
// of it kept, with Page Down and Page Up: none of it goes by under them.
func TestGlassPageKeys(t *testing.T) {
	s := glassShell(t, "mix", false)
	p := longPlaylist(s, "yt:PLlong", "Late night drive", 60)
	tt := tester(t, s)
	show(s, tt, playlistPath(p.ID))
	tt.MoveTo(pt(600, 400))
	tt.Frame()
	step := s.hereOf("").view - 40
	turn := func(focus string) {
		t.Helper()
		for i, k := range []struct {
			key  ui.Key
			want float32
		}{{ui.KeyPageDown, step}, {ui.KeyPageDown, 2 * step}, {ui.KeyPageUp, step}, {ui.KeyPageUp, 0}} {
			tt.Key(0, k.key)
			drain(s)
			tt.Frame()
			if y := s.pageScrolled().Y(); math.Abs(float64(y-k.want)) > 1 {
				t.Errorf("with %s, after key %d the page is at %v, not %v", focus, i+1, y, k.want)
			}
		}
	}
	turn("the focus on the page, as it opens")
	if err := tt.Focus("Mute"); err != nil {
		t.Fatal(err)
	}
	turn("the focus in the player bar")
	s.ctx.Blur()
	drain(s)
	tt.Frame()
	if name, _, ok := focusRect(tt); ok {
		t.Fatalf("%q still has the focus", name)
	}
	turn("nothing focused")
}

// TestGlassTintReads checks the text and the quieter text at 4.5:1 on the
// Glass layout's panes, in every built-in theme and with every theme's accent
// text, over the worst that can show through: a white cover and a black one.
func TestGlassTintReads(t *testing.T) {
	s := newTestShell(t)
	n := 0
	for _, th := range s.inv.Themes {
		if !th.Builtin {
			continue
		}
		n++
		set := s.set
		set.FollowSystem, set.Theme, set.Layout = false, th.ID, settings.LayoutGlass
		k := newLook(set, s.inv.Themes, true, "", colorfile.Colors{})
		pane := nrgba(k.pane)
		if float32(pane.A)/255 < glassLeast {
			t.Errorf("%s: the panes are %d opaque", th.ID, pane.A)
		}
		for _, under := range []color.NRGBA{white, black} {
			on := over(pane, under)
			for _, ink := range []style.Color{k.text, k.muted} {
				// Sakura's quieter text reads at 4.17:1 on its solid face.
				solid := pane
				solid.A = 255
				if got := contrast(over(nrgba(ink), on), on); got < min(4.5, contrast(over(nrgba(ink), solid), solid)) {
					t.Errorf("%s: %+v reads at %.2f:1 on a pane over %v", th.ID, ink, got, under)
				}
			}
		}
	}
	if n == 0 {
		t.Fatal("no built-in themes")
	}
}

// stripes paints black and white stripes 8 wide, for a blur to mix.
func stripes(p *ui.Painter, r ui.Rect) {
	p.Fill(r, style.RGB(0, 0, 0), 0)
	for x := r.X; x < r.X+r.W; x += 16 {
		p.Fill(ui.Rect{X: x, Y: r.Y, W: 8, H: r.H}, style.RGB(255, 255, 255), 0)
	}
}

// TestGlassPanes paints a pane over stripes: nearly solid without a GPU, and
// solid while the computer asks for less transparency or runs on battery. The
// lens of a GPU is TestGlassLensPaints'.
func TestGlassPanes(t *testing.T) {
	s := glassShell(t, "glass-dark", true)
	plug := plugOf(t, s)
	paneBlurs = func(*ui.Painter) bool { return false }
	// contrast is how far apart the stripes are through the pane.
	apart := func(reduce bool) int {
		tt := partTester(t, s, func() {
			ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(stripes)
			ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Left(0), style.Right(0)).Material(pane{s: s, blur: menuBlur, tint: s.lk.pane})
		}, 320, 200)
		tt.SetPreferences(ui.Preferences{ReduceTransparency: reduce})
		tt.Frame()
		img := tt.Image()
		return max(int(img.RGBAAt(164, 100).R)-int(img.RGBAAt(172, 100).R), 0)
	}
	for _, c := range []struct {
		name            string
		reduce, battery bool
		least, most     int
	}{
		{"without a GPU", false, false, 5, 16},
		{"with less transparency", true, false, 0, 0},
		{"on battery", false, true, 0, 0},
	} {
		plug(c.battery)
		if got := apart(c.reduce); got < c.least || got > c.most {
			t.Errorf("%s: the stripes under a pane are %d apart, not %d to %d", c.name, got, c.least, c.most)
		}
	}
}

// TestGlassTopBarFadesThePage scrolls a page's cover under the top bar: what
// is left of it there is faint enough for the bar's buttons, blurred on a
// GPU, and none without one; and the page is whole again under the bar.
func TestGlassTopBarFadesThePage(t *testing.T) {
	for _, blurs := range []bool{true, false} {
		s := glassShell(t, "glass-dark", blurs)
		base := coverServer(t, s)
		p := longPlaylist(s, "yt:PLlong", "Late night drive", 40)
		p.Artwork = []media.Image{{URL: base + "/cover/3.png", Width: 300, Height: 300}}
		s.loads["playlist:"+p.ID].(*loaded[media.Playlist]).value = p
		tt := tester(t, s)
		show(s, tt, playlistPath(p.ID))
		artCame(s, tt)
		// most is the most a pixel over the cover, from y to y+h, changed
		// since the page was at its top: beside the bar's search box, whose
		// buttons stay.
		at := func(y float32) *image.RGBA {
			s.pageScrolled().ScrollTo(0, y)
			tt.Advance(time.Second)
			tt.Frame()
			return tt.Image()
		}
		rest, down := at(0), at(130)
		if blurs != s.topBlursSig().Peek() {
			t.Fatalf("the glass under the top bar blurs: %v", !blurs)
		}
		most := func(y0, y1 int) (d int) {
			for y := y0; y < y1; y++ {
				for x := 270; x < 370; x++ {
					a, b := rest.RGBAAt(x, y), down.RGBAAt(x, y)
					d = max(d, int(max(a.R, b.R)-min(a.R, b.R)), int(max(a.G, b.G)-min(a.G, b.G)), int(max(a.B, b.B)-min(a.B, b.B)))
				}
			}
			return d
		}
		under := most(2, 46)
		if blurs && (under < 8 || under > 70) || !blurs && under > 0 {
			t.Errorf("on a GPU %v: the cover shows by %d through the top bar", blurs, under)
		}
		if c := down.RGBAAt(300, 100); int(max(c.R, c.G, c.B))-int(min(c.R, c.G, c.B)) < 60 {
			t.Errorf("on a GPU %v: under the top bar, the cover is %v", blurs, c)
		}
	}
}

// TestGlassTopBarKeepsTheGround scrolls a page a little, with nothing of it
// under the top edge of the top bar yet: the ground there stays as it was, and
// no box shows beside the sidebar and the side panel, whatever the ground is.
// Nor does a band under the bar's edge, where the page fades, beside the page's
// content: with the glass blurring the page, or not, as on battery.
func TestGlassTopBarKeepsTheGround(t *testing.T) {
	for _, c := range []struct {
		name string
		set  func(*settings.Settings)
	}{
		{"the theme's", func(st *settings.Settings) { st.GlassGround = settings.GroundTheme }},
		{"the sides swapped", func(st *settings.Settings) { st.GlassGround, st.SwapSides = settings.GroundTheme, true }},
		{"the moving cover", func(st *settings.Settings) { st.GlassGround = settings.GroundMoving }},
	} {
		for _, blurs := range []bool{true, false} {
			for _, panel := range []string{"", "queue"} {
				t.Run(fmt.Sprintf("%s, blurs %v, panel %q", c.name, blurs, panel), func(t *testing.T) {
					s := glassShell(t, "aurora", blurs)
					s.setPref(c.set)
					s.panel.Set(panel)
					base := coverServer(t, s)
					song := testTracks[0]
					song.Artwork = []media.Image{{URL: base + "/cover/3.png", Width: 300, Height: 300}}
					p := longPlaylist(s, "yt:PLlong", "Late night drive", 40)
					tt := tester(t, s)
					tt.SetPreferences(ui.Preferences{ReduceMotion: true})
					s.p.PlayTracks(append(testTracks[:0:0], song), 0)
					s.settle(t, func(st player.State) bool { return st.Playing })
					show(s, tt, playlistPath(p.ID))
					artCame(s, tt)
					// The cover's colour, asked for apart from the cover, turns
					// the accent, one of the ground's lights.
					waitFor(t, s, func() bool { return s.artColor != "" })
					at := func(y float32) *image.RGBA {
						s.pageScrolled().ScrollTo(0, y)
						tt.Advance(2 * time.Second)
						tt.Frame()
						return tt.Image()
					}
					rest, down := at(0), at(topFade)
					same := func(x, y int) bool {
						a, b := rest.RGBAAt(x, y), down.RGBAAt(x, y)
						if apart(a, b) <= 1 {
							return true
						}
						t.Errorf("at %d, %d, the ground turns from %v to %v", x, y, a, b)
						return false
					}
					for x := 0; x < rest.Rect.Dx() && same(x, 1); x += 5 {
					}
					if s.set.SwapSides {
						return // the page's edge is elsewhere
					}
					for y := 48; y < 48+topFade && same(247, y); y++ {
					}
				})
			}
		}
	}
}

// TestGlassTopBarLeavesThePageItsInput scrolls an album: under the edge of the
// top bar, where the page fades, it still takes the wheel, a right-click on a
// track and a finger.
func TestGlassTopBarLeavesThePageItsInput(t *testing.T) {
	s := glassShell(t, "glass-dark", true)
	var tracks []media.Track
	for i := range 40 {
		track := testTracks[i%len(testTracks)]
		track.ID = fmt.Sprintf("%s-%d", track.ID, i)
		tracks = append(tracks, track)
	}
	s.loads["album:al-x"] = &loaded[media.Album]{done: true, value: media.Album{ID: "al-x", Title: "Mezzanine", Tracks: tracks}}
	tt := tester(t, s)
	show(s, tt, albumPath("al-x"))
	at := func(y float32) {
		s.pageScrolled().ScrollTo(0, y)
		tt.Advance(time.Second)
		tt.Frame()
	}
	for _, y := range []float32{50, 58, 66} {
		at(700)
		tt.Scroll(pt(700, y), 0, 60)
		tt.Advance(time.Second)
		if got := s.pageScrolled().Y(); got <= 700 {
			t.Errorf("at %v, the wheel leaves the page at %v", y, got)
		}
		at(700)
		tt.RightClickAt(pt(700, y))
		drain(s)
		tt.Frame()
		if len(tt.Menu()) == 0 {
			t.Errorf("at %v, a right-click on a track opens no menu", y)
		}
		tt.CloseMenu()
		tt.Advance(time.Second)
		at(700)
		tt.FingerDown(pt(700, y))
		for i := range 10 {
			tt.FingerMove(pt(700, y+float32(i+1)*20))
			tt.Advance(16 * time.Millisecond)
		}
		tt.FingerUp(pt(700, y+200))
		tt.Advance(time.Second)
		if got := s.pageScrolled().Y(); got >= 700 {
			t.Errorf("at %v, a finger leaves the page at %v", y, got)
		}
	}
}

// TestGlassTopBarFadesNoRow pins a playlist's search under the top bar: it is
// as solid at its top as at its foot. And while a row is dragged, the page,
// which is between the bars then, shows whole from its top.
func TestGlassTopBarFadesNoRow(t *testing.T) {
	s := glassShell(t, "glass-dark", true)
	base := coverServer(t, s)
	p := longPlaylist(s, "yt:PLlong", "Late night drive", 80)
	p.Artwork = []media.Image{{URL: base + "/cover/3.png", Width: 300, Height: 300}}
	s.loads["playlist:"+p.ID].(*loaded[media.Playlist]).value = p
	tt := tester(t, s)
	show(s, tt, playlistPath(p.ID))
	artCame(s, tt)
	at := func(y float32) *image.RGBA {
		s.pageScrolled().ScrollTo(0, y)
		tt.Advance(time.Second)
		tt.Frame()
		return tt.Image()
	}
	const bar = 48 // the top bar is this high
	at(130)
	faded := tt.Image().RGBAAt(300, bar+3)
	s.dragged(true)
	tt.Advance(time.Second)
	tt.Frame()
	whole := tt.Image().RGBAAt(300, bar+3)
	s.dragged(false)
	if a, b := int(max(faded.R, faded.G, faded.B)), int(max(whole.R, whole.G, whole.B)); a > b*3/4 {
		t.Errorf("under the top bar, the cover is %v, and %v as a row is dragged", faded, whole)
	}
	img := at(900)
	box, ok := tt.AccessNamed("Search this playlist")
	if !ok {
		t.Fatal("the playlist's search doesn't show")
	}
	// In the fill around its text, which starts where a page fades.
	r := box.UnclippedBounds
	x, top, foot := int(r.X+r.W)-14, int(r.Y)-5, int(r.Y+r.H)+4
	if top < bar || top > bar+topFade-4 {
		t.Fatalf("the playlist's search is at %v, not pinned under the top bar", r)
	}
	if a, b, under := img.RGBAAt(x, top), img.RGBAAt(x, foot), img.RGBAAt(x, bar+1); apart(a, b) > 1 || apart(b, under) < 8 {
		t.Errorf("the playlist's search is %v at its top, %v at its foot, on %v", a, b, under)
	}
}

// TestGlassLiesOverTheMovingCover has the moving cover flow behind every page
// of the Glass layout, veiled, and behind Now playing alone in the others.
func TestGlassLiesOverTheMovingCover(t *testing.T) {
	s := glassShell(t, "glass-dark", false)
	base := coverServer(t, s)
	song := testTracks[0]
	song.Artwork = []media.Image{{URL: base + "/cover/3.png", Width: 300, Height: 300}}
	tt := tester(t, s)
	s.p.PlayTracks(append(testTracks[:0:0], song), 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	colours := func(x int) bool {
		drain(s)
		tt.Frame()
		tt.Advance(2 * time.Second)
		artCame(s, tt)
		tt.Advance(2 * time.Second)
		img, most := tt.Image(), 0
		for y := 500; y < 560; y += 4 {
			c := img.RGBAAt(x, y)
			most = max(most, int(max(c.R, c.G, c.B))-int(min(c.R, c.G, c.B)))
		}
		return most > 12
	}
	// Down the empty room of the rail, above what plays, and the page's edge.
	const rail, edge = 120, 1277
	if !colours(rail) || !colours(edge) {
		t.Error("the cover's colours don't show behind the home page and its rail")
	}
	s.setPref(func(st *settings.Settings) {
		st.Layout, st.NowPlayingGround = settings.LayoutBlend, settings.GroundMoving
	})
	s.restyle()
	if colours(rail) || colours(edge) {
		t.Error("the Blend layout has the cover behind the home page")
	}
}

// TestGlassToasts shows a toast above the player bar, as a pane, whose button
// does what it says, and MyGo's own again in another layout.
func TestGlassToasts(t *testing.T) {
	s := glassShell(t, "glass-dark", false)
	tt := tester(t, s)
	undone := 0
	tell := func() {
		s.notes = append(s.notes, player.Notice{Message: "Added to Night drive", Undo: func() { undone++ }})
		s.toastSoon()
		drain(s)
		tt.Frame()
		tt.Advance(300 * time.Millisecond)
	}
	tell()
	r, ok := tt.Find("Added to Night drive")
	if !ok || r.Y+r.H > 820-s.lk.barRoom() {
		t.Fatalf("the toast is at %v, not above the player bar", r)
	}
	click(t, s, tt, "Undo")
	if undone != 1 || tt.HasText("Added to Night drive") {
		t.Errorf("the toast's button ran %d times, and the toast still shows: %v", undone, tt.HasText("Added to Night drive"))
	}
	s.setPref(func(st *settings.Settings) { st.Layout = settings.LayoutBlend })
	s.restyle()
	drain(s)
	tt.Frame()
	tell()
	at, ok := tt.Find("Added to Night drive")
	if !ok || s.glassToasts || at.Y+at.H <= r.Y+r.H {
		t.Errorf("in another layout, the toast is at %v, %v, still the Glass layout's: %v", at, ok, s.glassToasts)
	}
}

// TestGlassDarkAccent has Glass Dark's violet accent show where none follows
// the cover, and the cover's where Follow the artwork is on, as at first.
func TestGlassDarkAccent(t *testing.T) {
	s := newTestShell(t)
	accent := func(follows bool, cover string) style.Color {
		set := s.set
		set.FollowSystem, set.Theme, set.Accent, set.DynamicAccent = false, "glass-dark", "", follows
		return newLook(set, s.inv.Themes, true, cover, colorfile.Colors{}).accent
	}
	violet := style.RGB(0x8e, 0x86, 0xff)
	for _, c := range []struct {
		follows bool
		cover   string
		want    bool
	}{{true, "", true}, {false, "#2a9d5c", true}, {true, "#2a9d5c", false}} {
		if got := accent(c.follows, c.cover); (got == violet) != c.want {
			t.Errorf("following the artwork: %v, with the cover %q, the accent is %+v", c.follows, c.cover, got)
		}
	}
}

// TestGlassPageStays leaves a page where the user scrolled it: a control
// that has the focus doesn't bring it back as the page is made again, nor
// does a part it was scrolled to.
func TestGlassPageStays(t *testing.T) {
	s := inGlass(t, statsShell(t), "mix", false)
	tt := tester(t, s)
	away := func(path string) float32 {
		t.Helper()
		was := s.pageScrolled().Y()
		scrollBy(tt, 700)
		at := s.pageScrolled().Y()
		if at < was+600 {
			t.Fatalf("%s: the wheel took the page from %v to %v", path, was, at)
		}
		return at
	}
	// A new page, which knows how much it shows from its second frame on.
	// Made again before its first two frames, as by what loads, too.
	for again := range 3 {
		show(s, tt, "/")
		s.arr.reveal = true
		s.navigate("/settings/appearance")
		drain(s)
		if again == 1 {
			redraw(s)
		}
		tt.Frame()
		if again == 2 {
			redraw(s)
		}
		tt.Frame()
		tt.Advance(time.Second)
		if r, ok := tt.Find("Reset the player bar"); !ok || r.Y < 48+focusRoom || r.Y > 200 {
			t.Errorf("%d: the page goes to the player bar's arrangement, its head at %v, %v", again, r, ok)
		}
	}
	at := away("the arrangement")
	tt.Advance(time.Second)
	if y := s.pageScrolled().Y(); y != at {
		t.Errorf("scrolled on from the part a link showed, the page goes back from %v to %v", at, y)
	}
	list := playlistPath(longPlaylist(s, "yt:PLlong", "Late night drive", 60).ID)
	for _, path := range []string{list, "/settings/playback"} {
		show(s, tt, path)
		// Into the page: past the rail and the bars, and down a list.
		for range 80 {
			if pg := s.hereOf(""); pg.content.FocusWithin() && s.pageScrolled().Y() > 0 {
				break
			}
			key := ui.KeyTab
			if isRow(hasFocus(tt)) {
				key = ui.KeyDown
			}
			tt.Key(0, key)
			drain(s)
			tt.Frame()
		}
		if name, _, ok := focusRect(tt); !ok || s.pageScrolled().Y() == 0 {
			t.Fatalf("%s: Tab went no way down the page, to %q", path, name)
		}
		tt.Advance(time.Second)
		at := away(path)
		for name, remade := range map[string]func(){
			"made again":              s.localChanged,
			"made again after a key":  func() { tt.Key(0, ui.KeyF9); s.localChanged() },
			"made again by a command": func() { tt.Key(ui.Shift, ui.KeyF9); s.touch() },
		} {
			remade()
			drain(s)
			tt.Frame()
			tt.Advance(time.Second)
			if y := s.pageScrolled().Y(); y != at {
				t.Errorf("%s: %s, the page goes from %v to %v", path, name, at, y)
			}
		}
	}
	// A field half under the top bar, that a click finds, after a key.
	pressed := false
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleTextField && !pressed && a.UnclippedBounds.Y > s.hereOf("").content.LayoutBounds().Y {
			pressed = true
			y := s.pageScrolled().Y() + a.UnclippedBounds.Y - 40
			s.pageScrolled().ScrollTo(0, y)
			tt.Advance(time.Second)
			tt.Key(0, ui.KeyF9)
			tt.Advance(time.Second)
			at := s.pageScrolled().Y()
			tt.ClickAt(pt(a.UnclippedBounds.X+8, 40+a.UnclippedBounds.H-3))
			drain(s)
			tt.Frame()
			tt.Advance(time.Second)
			if now := s.pageScrolled().Y(); now != at || at != y {
				t.Errorf("a click on %q takes the page from %v to %v", a.Name, at, now)
			}
			if name, _, _ := focusRect(tt); name != a.Name {
				t.Errorf("the click on %q gave the focus to %q", a.Name, name)
			}
		}
	}
	if !pressed {
		t.Error("the page has no field to click")
	}
}

// glassMix is the page of a mix of 60 tracks, which the user orders, in the
// Glass layout.
func glassMix(t *testing.T) (*shell, *ui.Tester) {
	t.Helper()
	s := glassShell(t, "mix", false)
	mix, err := s.svc.Collection.CreatePlaylist("Night drive", "", longPlaylist(s, "yt:PLlong", "Late night drive", 60).Tracks)
	if err != nil {
		t.Fatal(err)
	}
	tt := tester(t, s)
	show(s, tt, playlistPath(mix.ID))
	return s, tt
}

// TestGlassKeysMoveRows moves a track of a mix down with Alt and the arrow,
// until it would go under the player bar, and up again: it keeps the focus,
// and shows between the bars.
func TestGlassKeysMoveRows(t *testing.T) {
	s, tt := glassMix(t)
	const top, foot float32 = 48, 820 - glassPlayer - glassMargin
	focusRow(t, s, tt, testTracks[0].Title+" 0")
	for range 60 {
		if _, r, ok := focusRect(tt); ok && r.Y > 400 {
			break
		}
		tt.Key(0, ui.KeyDown)
		drain(s)
		tt.Frame()
	}
	name, _, _ := focusRect(tt)
	for _, key := range []ui.Key{ui.KeyDown, ui.KeyUp} {
		was := s.pageScrolled().Y()
		for move := range 16 {
			tt.Key(ui.Alt, key)
			drain(s)
			for frame := range 4 {
				if move%4 == frame+1 {
					redraw(s) // the page made again, frames after the move
				}
				tt.Frame()
			}
			if now, r, ok := focusRect(tt); !ok || now != name || r.Y < top-0.5 || r.Y+r.H > foot+0.5 {
				t.Fatalf("moved, %q has the focus at %v, %v, not %q between %v and %v", now, r, ok, name, top, foot)
			}
		}
		if s.pageScrolled().Y() == was {
			t.Errorf("the page stays at %v as the track moves past what it shows", was)
		}
	}
}

// frames draws a few, with what the shell has to do between them, as a window
// does.
func frames(s *shell, tt *ui.Tester) {
	for range 6 {
		drain(s)
		tt.Frame()
	}
	tt.Advance(time.Second)
}

// TestGlassKeysMoveSettings keeps what the arrows move with Alt clear of the
// bars where each move saves the settings, and so has the page made again as it
// goes there: the parts of the window in Settings, and Home's shelves.
func TestGlassKeysMoveSettings(t *testing.T) {
	const top float32 = 48
	moves := func(t *testing.T, s *shell, tt *ui.Tester, foot float32) {
		t.Helper()
		was, moved := s.pageScrolled().Y(), 0
		for range 14 {
			_, from, _ := focusRect(tt)
			at := s.pageScrolled().Y()
			tt.Key(ui.Alt, ui.KeyDown)
			frames(s, tt)
			name, r, ok := focusRect(tt)
			if r == from && s.pageScrolled().Y() == at {
				break // the last one
			}
			moved++
			if !ok || r.Y < top-0.5 || r.Y+r.H > foot+0.5 {
				t.Fatalf("move %d leaves %q at %v, %v, not between %v and %v", moved, name, r, ok, top, foot)
			}
		}
		if moved < 4 || s.pageScrolled().Y() == was {
			t.Errorf("%d moves, and the page goes from %v to %v", moved, was, s.pageScrolled().Y())
		}
	}
	for _, name := range []string{"Home, Sidebar", "Lyrics, Player bar"} {
		t.Run(name, func(t *testing.T) {
			s := inGlass(t, statsShell(t), "mix", false)
			tt := testerOf(t, s, 1280, 600)
			show(s, tt, "/settings/appearance")
			if err := tt.Focus(name); err != nil {
				t.Fatal(err)
			}
			frames(s, tt)
			moves(t, s, tt, 600-80-glassMargin)
		})
	}
	t.Run("Home's shelves", func(t *testing.T) {
		s := inGlass(t, statsShell(t), "mix", false)
		tt := testerOf(t, s, 1280, 600)
		var feed []media.Shelf
		for i := range 16 {
			feed = append(feed, media.Shelf{Title: "Shelf" + count(i), Source: media.SourceYouTube, Key: "k" + count(i), Items: moreAlbums("A"+count(i), 6)})
		}
		s.loads["home:youtube"] = &loaded[[]media.Shelf]{done: true, value: feed}
		show(s, tt, "/")
		s.homeEditing().Set(true)
		frames(s, tt)
		// To the first row that Alt and an arrow move.
		for range 60 {
			tt.Key(0, ui.KeyTab)
			frames(s, tt)
			if !s.hereOf("").content.FocusWithin() {
				continue
			}
			_, from, _ := focusRect(tt)
			tt.Key(ui.Alt, ui.KeyDown)
			frames(s, tt)
			if _, r, _ := focusRect(tt); r != from {
				break
			}
		}
		moves(t, s, tt, 600-80-glassMargin)
	})
}

// TestGlassCommandsFocusFields brings a field of the page scrolled away, which
// a command of the palette puts the keyboard in, out from under the top bar.
func TestGlassCommandsFocusFields(t *testing.T) {
	for _, c := range []struct {
		path, command string
		shell         func(*testing.T) *shell
		h             int
		from          []string
	}{
		{"/settings/playback", locales.SettingsSearchLabel(), statsShell, 820, []string{"/settings/playback"}},
		{radioPagePath, locales.RadioOpenAddress(), radioShell, 560, []string{radioPagePath, "/library"}},
	} {
		for _, from := range c.from {
			s := inGlass(t, c.shell(t), "mix", false)
			tt := testerOf(t, s, 1280, c.h)
			show(s, tt, c.path)
			s.pageScrolled().ScrollTo(0, min(900, s.pageScrolled().MaxY()))
			tt.Advance(time.Second)
			if s.pageScrolled().Y() == 0 {
				t.Fatalf("%s has no room to scroll", c.path)
			}
			if from != c.path {
				show(s, tt, from)
			}
			click(t, s, tt, locales.TopbarPalette())
			frames(s, tt)
			tt.Type(c.command)
			frames(s, tt)
			tt.Key(0, ui.KeyDown)
			tt.Key(0, ui.KeyEnter)
			frames(s, tt)
			frames(s, tt)
			if name, r, ok := focusRect(tt); !ok || !s.hereOf("").content.FocusWithin() || r.Y < 48 || r.Y+r.H > float32(c.h)-80-glassMargin {
				t.Errorf("%s from %s: %q has the focus at %v, %v, at %s", c.command, from, name, r, ok, s.router.Path())
			}
		}
	}
}

// TestGlassBarsTakePresses presses the empty parts of both bars over a
// playlist scrolled under them: none of it plays, opens or queues a thing.
func TestGlassBarsTakePresses(t *testing.T) {
	s := glassShell(t, "mix", false)
	p := longPlaylist(s, "yt:PLlong", "Late night drive", 60)
	tt := tester(t, s)
	show(s, tt, playlistPath(p.ID))
	s.p.PlayTracks(p.Tracks[:3], 0)
	s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
	drain(s)
	s.pageScrolled().ScrollTo(0, 700)
	tt.Advance(time.Second)
	at := func() (string, int, string) {
		drain(s)
		cur, _ := s.st.Current()
		return cur.Track.Title, len(s.st.Queue), s.router.Path()
	}
	song, queued, path := at()
	all := tt.AccessAll()
	pressed := 0
	for _, y := range []float32{4, 46, 708, 720, 735, 754, 765, 776, 787, 800} {
		for x := float32(250); x < 1270; x += 13 {
			own := false
			for _, a := range all {
				b := a.Bounds
				own = own || (b.Y+b.H <= 49 || b.Y >= 703) && x >= b.X-2 && x <= b.X+b.W+2 && y >= b.Y-2 && y <= b.Y+b.H+2 && b.W < 700
			}
			if own {
				continue // a control of the bar's
			}
			pressed++
			tt.ClickAt(pt(x, y))
			tt.Frame()
			if a, n, where := at(); a != song || n != queued || where != path {
				t.Fatalf("a press on the bar at %v, %v plays %q, with %d queued, at %s", x, y, a, n, where)
			}
		}
	}
	if pressed < 150 {
		t.Errorf("only %d presses found an empty part of the bars", pressed)
	}
}

// TestGlassDragScrolls drags a row of a playlist to the bars: the page scrolls
// under it both ways, as between them, and is where it was once dropped.
func TestGlassDragScrolls(t *testing.T) {
	// Every load lands before the first press: after it, the row would be made
	// again, and not dragged.
	var loads sync.WaitGroup
	was := startLoad
	startLoad = func(ask func()) { loads.Go(ask) }
	t.Cleanup(func() { startLoad = was })
	s, tt := glassMix(t)
	loads.Wait()
	drain(s)
	tt.Frame()
	holdLoads(t)
	pg := s.hereOf("")
	hold := func(name string, to float32) (from, end float32) {
		t.Helper()
		s.pageScrolled().ScrollTo(0, 1200)
		tt.Advance(time.Second)
		first := pg.content.LayoutBounds().Y
		tt.Press(pt(500, 400), 0)
		for _, y := range []float32{410, 420} {
			tt.MoveTo(pt(500, y))
			tt.Frame()
			tt.Frame()
			if y := pg.content.LayoutBounds().Y; y != first || pg.view != 820-48-glassPlayer-glassMargin {
				t.Errorf("%s: as a drag starts, the page moves from %v to %v, and shows %v of itself", name, first, y, pg.view)
			}
		}
		if !s.draggedSig().Peek() {
			t.Fatalf("%s: no row is dragged", name)
		}
		from = s.pageScrolled().Y()
		tt.MoveTo(pt(500, to))
		tt.Advance(time.Second)
		end = s.pageScrolled().Y()
		tt.MoveTo(pt(500, 400))
		tt.Advance(time.Second)
		held := pg.content.LayoutBounds().Y
		tt.Release(pt(500, 400))
		drain(s)
		tt.Frame()
		tt.Advance(time.Second)
		if y := pg.content.LayoutBounds().Y; s.draggedSig().Peek() || y != held {
			t.Errorf("%s: dropped, a row is dragged %v, and the page moves from %v to %v", name, s.draggedSig().Peek(), held, y)
		}
		return from, end
	}
	if from, end := hold("up", 60); end > from-200 {
		t.Errorf("held under the top bar, a drag scrolls the page from %v to %v", from, end)
	}
	if from, end := hold("down", 692); end < from+200 {
		t.Errorf("held over the player bar, a drag scrolls the page from %v to %v", from, end)
	}
}

// TestGlassPageKeysOfNothing turns the page by what shows of it while nothing
// has the focus: with Page Up and Page Down, over a text area of the page too,
// with Shift and Space, and with Space once it doesn't play or pause.
func TestGlassPageKeysOfNothing(t *testing.T) {
	s := glassShell(t, "mix", false)
	tt := tester(t, s)
	show(s, tt, "/settings/accounts")
	s.ctx.Blur()
	turned := func(mods ui.Modifiers, key ui.Key) float32 {
		t.Helper()
		s.pageScrolled().ScrollTo(0, 1000)
		tt.Advance(time.Second)
		tt.MoveTo(pt(600, 401))
		tt.MoveTo(pt(600, 400))
		tt.Frame()
		tt.Key(mods, key)
		drain(s)
		tt.Frame()
		tt.Advance(time.Second)
		return s.pageScrolled().Y() - 1000
	}
	step := s.hereOf("").step()
	if back, down, up := turned(ui.Shift, ui.KeySpace), turned(0, ui.KeyPageDown), turned(0, ui.KeyPageUp); back != -step || down != step || up != -step {
		t.Errorf("Shift and Space turn the page by %v, Page Down by %v and Page Up by %v, of %v", back, down, up, step)
	}
	if by := turned(0, ui.KeySpace); by != 0 {
		t.Errorf("Space, which plays, turns the page by %v", by)
	}
	s.setPref(func(st *settings.Settings) { st.Shortcuts = map[string]string{"player.toggle": ""} })
	drain(s)
	tt.Frame()
	if by := turned(0, ui.KeySpace); by != step {
		t.Errorf("Space without a command turns the page by %v, not %v", by, step)
	}
	// The pointer over the cookies' empty field.
	area := func() (ui.Rect, bool) {
		for _, a := range tt.AccessAll() {
			if a.Role == ui.RoleTextField && a.UnclippedBounds.H > 60 {
				return a.UnclippedBounds, true
			}
		}
		return ui.Rect{}, false
	}
	b, ok := area()
	if !ok {
		t.Fatal("the page has no text area")
	}
	at := s.pageScrolled().Y() + b.Y - 300
	s.pageScrolled().ScrollTo(0, at)
	tt.Advance(time.Second)
	b, _ = area()
	tt.MoveTo(pt(b.X+20, b.Y+b.H/2))
	tt.Frame()
	for key, want := range map[ui.Key]float32{ui.KeyPageDown: step, ui.KeyPageUp: -step} {
		s.pageScrolled().ScrollTo(0, at)
		tt.Advance(time.Second)
		tt.MoveTo(pt(b.X+20, b.Y+b.H/2))
		tt.Frame()
		tt.Key(0, key)
		drain(s)
		tt.Frame()
		tt.Advance(time.Second)
		if by := s.pageScrolled().Y() - at; by != want {
			t.Errorf("over a text area at %v, %v turns the page by %v, not %v", b, key, by, want)
		}
	}
}

// TestGlassLyricsKeepTheirKeys has Page Down scroll the lyrics of the now
// playing page while the pointer is over them, and the page beside them.
func TestGlassLyricsKeepTheirKeys(t *testing.T) {
	s, tt := sungOn(t, "/now-playing", "en", numberedLines(), 0)
	inGlass(t, s, "mix", false)
	redraw(s)
	tt.Advance(time.Second)
	line, ok := tt.Find("Line number 2")
	if !ok {
		t.Fatalf("the lyrics don't show: %q", tt.Texts())
	}
	s.ctx.Blur()
	tt.MoveTo(pt(line.X+10, line.Y+10))
	tt.Frame()
	tt.Key(0, ui.KeyPageDown)
	drain(s)
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	if now, ok := tt.Find("Line number 2"); ok && now.Y > line.Y-100 || s.pageScrolled().Y() != 0 {
		t.Errorf("over the lyrics, Page Down takes them from %v to %v, %v, and the page to %v", line, now, ok, s.pageScrolled().Y())
	}

	// At their end the page takes the key, and turns by what shows of it.
	tt.Resize(1280, 440)
	tt.Advance(time.Second)
	page, step := s.pageScrolled(), s.hereOf("").step()
	press := func(key ui.Key, from, y float32, end func(*ui.ScrollState) float32) float32 {
		t.Helper()
		page.ScrollTo(0, from)
		tt.Advance(time.Second)
		tt.MoveTo(pt(line.X+10, y))
		tt.Frame()
		list := s.overInnerSig().Peek()
		if list == nil {
			t.Fatalf("no lyrics under the pointer with the page at %v of %v", from, page.MaxY())
		}
		list.ScrollTo(0, end(list))
		tt.Advance(time.Second)
		tt.Key(0, key)
		drain(s)
		tt.Frame()
		tt.Advance(time.Second)
		return page.Y() - from
	}
	down := press(ui.KeyPageDown, 200, 310, (*ui.ScrollState).MaxY)
	up := press(ui.KeyPageUp, page.MaxY(), 150, func(*ui.ScrollState) float32 { return 0 })
	if down != step || up != -step {
		t.Errorf("at the ends of the lyrics, Page Down turns the page by %v and Page Up by %v, not by %v", down, up, step)
	}
	// Gone from under the pointer, the lyrics leave the keys to the page.
	press(ui.KeyPageDown, page.MaxY(), 150, func(*ui.ScrollState) float32 { return 0 })
	if s.overInnerSig().Peek() == nil {
		t.Fatal("the pointer left the lyrics")
	}
	s.loads["lyrics:"+testTracks[0].ID] = &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{Instrumental: true}}
	redraw(s)
	tt.Frame()
	if s.overInnerSig().Peek() != nil {
		t.Error("the lyrics gone, their list keeps the keys")
	}
}

// TestGlassNotesKeepTheirKeys has Page Down scroll an episode's notes, where a
// song's lyrics would be, while the pointer is over them, and the next page
// under a pointer that never moved.
func TestGlassNotesKeepTheirKeys(t *testing.T) {
	d := testDetails()
	var notes strings.Builder
	for i := range 60 {
		fmt.Fprintf(&notes, "Note number %d\n", i)
	}
	d.Description, d.Chapters = media.ParseDescription(notes.String()), nil
	s := inGlass(t, detailsShell(t, &loaded[media.EpisodeDetails]{done: true, value: d}), "mix", false)
	tt := testerOf(t, s, 1280, 820)
	p := longPlaylist(s, "yt:PLlong", "Late night drive", 60)
	show(s, tt, "/now-playing")
	s.ctx.Blur()
	was, ok := tt.Find("Note number 3")
	if !ok {
		t.Fatalf("the notes don't show: %q", tt.Texts())
	}
	tt.MoveTo(pt(was.X+10, was.Y+5))
	tt.Frame()
	tt.Key(0, ui.KeyPageDown)
	frames(s, tt)
	if now, ok := tt.Find("Note number 3"); ok && now.Y > was.Y-200 || s.pageScrolled().Y() != 0 {
		t.Errorf("over the notes, Page Down takes them from %v to %v, %v, and the page to %v", was, now, ok, s.pageScrolled().Y())
	}
	show(s, tt, playlistPath(p.ID))
	frames(s, tt)
	s.ctx.Blur()
	tt.Frame()
	tt.Key(0, ui.KeyPageDown)
	frames(s, tt)
	if y, step := s.pageScrolled().Y(), s.hereOf("").step(); y != step {
		t.Errorf("on the next page, Page Down goes to %v, not %v", y, step)
	}
}

// TestGlassRoomChat keeps the field of a room's chat clear of the player bar as
// each message makes the log over it taller, and the page again; and has Page
// Up scroll the log while the pointer is over it.
func TestGlassRoomChat(t *testing.T) {
	s := newRoomShell(t, roomtest.New(), "Desk")
	inGlass(t, s, "mix", false)
	tt := testerOf(t, s, 1280, 700)
	quietRooms(t, s)
	if err := s.a.Rooms().Start(); err != nil {
		t.Fatal(err)
	}
	frames(s, tt)
	show(s, tt, roomsPath)
	click(t, s, tt, "Message the room")
	was := s.pageScrolled().Y()
	for i := range 14 {
		tt.Type(fmt.Sprintf("Hello %d", i))
		drain(s)
		tt.Frame()
		tt.Key(0, ui.KeyEnter)
		waitText(t, s, tt, fmt.Sprintf("Hello %d", i))
		frames(s, tt)
		if name, r, ok := focusRect(tt); !ok || name != "Message the room" || r.Y < 48 || r.Y+r.H > 700-80-glassMargin {
			t.Fatalf("after message %d, %q has the focus at %v, %v", i, name, r, ok)
		}
	}
	if s.pageScrolled().Y() == was {
		t.Errorf("the page stays at %v as the log grows", was)
	}
	field, _ := tt.Find("Message the room")
	s.ctx.Blur()
	tt.MoveTo(pt(field.X+30, field.Y-100))
	tt.Frame()
	log, page := s.rooms.chat.scroll(), s.pageScrolled()
	atLog, atPage := log.Y(), page.Y()
	tt.Key(0, ui.KeyPageUp)
	frames(s, tt)
	if atLog == 0 || log.Y() >= atLog || page.Y() != atPage {
		t.Errorf("over the chat, Page Up takes its log from %v to %v, and the page from %v to %v", atLog, log.Y(), atPage, page.Y())
	}
}

// TestGlassFindInLyrics opens the box that finds in the lyrics, under the cover
// in a narrow window, clear of the player bar, and goes back to it as it is
// open, from the page's foot.
func TestGlassFindInLyrics(t *testing.T) {
	s, tt := sungOn(t, "/now-playing", "en", numberedLines(), 0)
	inGlass(t, s, "mix", false)
	redraw(s)
	tt.Resize(1000, 700)
	frames(s, tt)
	for _, open := range []bool{false, true} {
		s.ctx.Blur()
		s.pageScrolled().ScrollTo(0, 0)
		tt.Advance(time.Second)
		s.update(s.findInLyrics)
		frames(s, tt)
		if name, r, ok := focusRect(tt); !ok || name != locales.LyricsFind() || r.Y < 48 || r.Y+r.H > 700-80-glassMargin {
			t.Errorf("open before %v, %q has the focus at %v, %v", open, name, r, ok)
		}
	}
}

// TestGlassRestsStill asks for no frames, and paints the same, once a page of
// the Glass layout came to rest over a theme's still ground.
func TestGlassRestsStill(t *testing.T) {
	s := glassShell(t, "glass-dark", true)
	p := longPlaylist(s, "yt:PLlong", "Late night drive", 40)
	tt := tester(t, s)
	show(s, tt, playlistPath(p.ID))
	scrollBy(tt, 300)
	before := bytes.Clone(tt.Image().Pix)
	tt.Advance(time.Second)
	if tt.FrameRequested() {
		t.Error("a page at rest asks for frames")
	}
	if !bytes.Equal(before, tt.Image().Pix) {
		t.Error("a page at rest changes")
	}
}
