package main

import (
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// TestSongColourKeepsThePages plays songs whose covers give other accents,
// in each layout and each built-in theme but Material, on a phone: the
// window isn't made again, nor its pages, with which the system's bar went
// and came back, and moved the page (#1552).
func TestSongColourKeepsThePages(t *testing.T) {
	asDevice(t, "android", 390, 844)
	defer func(names func(*shell) bool, pages func(*shell)) { systemBarNames, showPages = names, pages }(systemBarNames, showPages)
	systemBarNames = func(s *shell) bool { return s.router.SystemStack }
	show, made := showPages, 0
	showPages = func(s *shell) {
		made++
		show(s)
	}
	s, tt := stageOn(t, stageSong, time.Second, false)
	s.toggleStage()
	tt.Resize(390, 844)
	settle(tt)
	play := func(colour string) {
		s.setPref(func(st *settings.Settings) { st.DynamicAccent, st.Accent = false, colour })
		s.restyle()
		settle(tt)
	}
	for _, l := range settings.Layouts {
		for _, th := range s.inv.Themes {
			s.setPref(func(st *settings.Settings) { st.Layout = l })
			wear(s, th.ID, nil)
			play("#b8860b")
			made = 0
			before := s.layout.Peek()
			for _, c := range []string{"#3a6b70", "#5a5a8c", "#c04a2b"} {
				was := s.lk.accentRaw
				if play(c); s.lk.accentRaw == was {
					t.Errorf("%s in %s: the accent stays %v for %s", th.ID, l, was, c)
				}
			}
			// Material alone makes the window again, for its other colours.
			if n := s.layout.Peek() - before; (n != 0) != s.lk.fx.material || (made != 0) != s.lk.fx.material {
				t.Errorf("%s in %s: in 3 songs, the window was made again %d times, and its pages %d", th.ID, l, n, made)
			}
		}
	}
}

// materialPhone is a phone's window in Material, which makes every colour of
// the cover's: song plays one of another colour, and shows its first frame.
func materialPhone(t *testing.T) (s *shell, tt *ui.Tester, song func(colour string)) {
	t.Helper()
	asDevice(t, "android", 390, 844)
	was := systemBarNames
	t.Cleanup(func() { systemBarNames = was })
	systemBarNames = func(s *shell) bool { return s.router.SystemStack }
	s, tt = stageOn(t, stageSong, time.Second, false)
	s.toggleStage()
	tt.Resize(390, 844)
	s.setPref(func(st *settings.Settings) { st.Layout = settings.LayoutBlend })
	wear(s, "material", nil)
	settle(tt)
	return s, tt, func(colour string) {
		s.setPref(func(st *settings.Settings) { st.DynamicAccent, st.Accent = false, colour })
		s.restyle()
		tt.Frame()
	}
}

// TestMaterialStaysAtThePage plays songs at a page that no tab holds, as an
// artist's: the bar of the tabs, made again, chooses none.
func TestMaterialStaysAtThePage(t *testing.T) {
	s, tt, song := materialPhone(t)
	for _, tab := range []string{"/library", "/search"} {
		s.router.Reset(tab)
		settle(tt)
		s.navigate("/now-playing")
		settle(tt)
		song("#3a6b70")
		settle(tt)
		song("#b8860b")
		settle(tt)
		if s.router.Path() != "/now-playing" || !s.router.CanGoBack() {
			t.Errorf("from %s to /now-playing, songs lead to %s, with a way back: %v", tab, s.router.Path(), s.router.CanGoBack())
		}
	}
}

// TestCoversStayAsTheyAreMadeAgain makes covers again, as with the window
// for another theme: those in view show from the first frame, where they
// were blank for one, and blinked (#1552).
func TestCoversStayAsTheyAreMadeAgain(t *testing.T) {
	art := []media.Image{{URL: "https://i.ytimg.com/vi/a/hq.jpg", Width: 600, Height: 600}}
	for name, cover := range map[string]func(s *shell){
		"a cover":       func(s *shell) { s.cover("c", art, 100, false) },
		"a large cover": func(s *shell) { s.coverLarge("c", art, 100, false) },
		"a tile": func(s *shell) {
			t := ui.Box().Style(style.Width(100), style.Height(100), style.Overflow(style.Clip))
			t.Children(func() { ui.Image(s.tileArt(t, art, 300)).Style(style.Width(100), style.Height(100)) })
		},
	} {
		s := newTestShell(t)
		s.art = newArtworks(s.update, stageCover{})
		tt := partTester(t, s, func() {
			ui.Column().DrawOver(s.notePixels).Children(func() { cover(s) })
		}, 200, 200)
		// The stage's cover is red.
		red := func() bool {
			c := tt.Image().RGBAAt(50, 50)
			return c.R > 100 && c.G < 60 && c.B < 60
		}
		for end := time.Now().Add(5 * time.Second); !red(); {
			if time.Now().After(end) {
				t.Fatalf("%s never showed", name)
			}
			time.Sleep(5 * time.Millisecond)
			drain(s)
			tt.Frame()
		}
		for i := range 3 {
			s.layout.Set(s.layout.Peek() + 1)
			if tt.Frame(); !red() {
				t.Errorf("%s made again is blank in its first frame (%d)", name, i)
			}
			settle(tt)
		}
	}
}

// TestScrolledCoversStay is TestCoversStayAsTheyAreMadeAgain for a cover down
// a page: the page is made again where it was scrolled, with the cover in view.
func TestScrolledCoversStay(t *testing.T) {
	art := []media.Image{{URL: "https://i.ytimg.com/vi/a/hq.jpg", Width: 600, Height: 600}}
	s := newTestShell(t)
	s.art = newArtworks(s.update, stageCover{})
	v := &visit{path: "/"}
	s.here.visits, s.here.at = []*visit{v}, 0
	tt := partTester(t, s, func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).DrawOver(s.notePixels).Children(func() {
			s.inPage(s.newPage("/"), func() {
				s.cur.visit = v
				s.pageScroll(func() {
					ui.Box().Style(style.Height(900), style.NoShrink(true))
					s.cover("c", art, 100, false)
					ui.Box().Style(style.Height(900), style.NoShrink(true))
				})
			})
		})
	}, 300, 400)
	// How much of the window the cover, which is red, takes.
	red := func() (n int) {
		img := tt.Image()
		for y := 0; y < 400; y += 4 {
			for x := 0; x < 300; x += 4 {
				if c := img.RGBAAt(x, y); c.R > 100 && c.G < 60 && c.B < 60 {
					n++
				}
			}
		}
		return n
	}
	settle(tt)
	v.page.scroll.ScrollTo(0, 800)
	for end := time.Now().Add(5 * time.Second); red() == 0; {
		if time.Now().After(end) {
			t.Fatalf("the cover never showed, at %v of %v", v.page.scroll.Y(), v.page.scroll.MaxY())
		}
		time.Sleep(5 * time.Millisecond)
		drain(s)
		tt.Frame()
	}
	settle(tt)
	want := red()
	s.layout.Set(s.layout.Peek() + 1)
	for i := range 4 {
		if tt.Frame(); red() != want || v.page.scroll.Y() != 800 {
			t.Errorf("in frame %d after it is made again, the page is at %v, and the cover takes %d of %d", i+1, v.page.scroll.Y(), red(), want)
		}
	}
}

// TestPageMadeAgainWaitsForItsContent makes a scrolled page again whose
// content comes a few frames later: it goes on from its place once it is as
// tall.
func TestPageMadeAgainWaitsForItsContent(t *testing.T) {
	s := newTestShell(t)
	v := &visit{path: "/"}
	s.here.visits, s.here.at = []*visit{v}, 0
	tall := ui.NewSignal(float32(2000))
	tt := partTester(t, s, func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			s.inPage(s.newPage("/"), func() {
				s.cur.visit = v
				s.pageScroll(func() { ui.Box().Style(style.Height(tall), style.NoShrink(true)) })
			})
		})
	}, 300, 400)
	settle(tt)
	v.page.scroll.ScrollTo(0, 800)
	settle(tt)
	tall.Set(0)
	s.layout.Set(s.layout.Peek() + 1)
	settle(tt)
	for _, h := range []float32{700, 2000} {
		tall.Set(h)
		settle(tt)
	}
	if y := v.page.scroll.Y(); y != 800 {
		t.Errorf("made again before its content came, the page is at %v, want 800", y)
	}
}

// TestPicturesOutOfViewLetGo keeps no picture for what doesn't show, once a
// frame told so: the cache lets go of it then (#1511).
func TestPicturesOutOfViewLetGo(t *testing.T) {
	b := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 4, 4)))
	scroll := ui.NewScrollState()
	var asked int
	var shown [3][]bool
	tt := newTester(t, nil, func() {
		ui.ScrollView().Style(style.Width(100), style.Height(100)).TrackScroll(scroll).Children(func() {
			// The third is made in a page that doesn't show.
			for i := range 3 {
				box := ui.Box().Style(style.Width(100), style.Height(400), style.NoShrink(true))
				picture := whileInView(box, i < 2, func() *ui.Bitmap { return b }, func() *ui.Bitmap { asked++; return b })
				ui.Effect(func() { shown[i] = append(shown[i], picture() != nil) })
			}
		})
	}, 100, 100)
	last := func(i int) bool { return shown[i][len(shown[i])-1] }
	tt.Frame()
	settle(tt)
	if !shown[0][0] || !shown[1][0] || shown[2][0] {
		t.Errorf("before a frame, the pictures held show: %v, %v, and out of sight %v", shown[0][0], shown[1][0], shown[2][0])
	}
	if !last(0) || last(1) || asked != 1 {
		t.Errorf("at the top, the first box has its picture %v, the second %v, and %d were asked for", last(0), last(1), asked)
	}
	scroll.ScrollTo(0, 400)
	settle(tt)
	if last(0) || !last(1) {
		t.Errorf("scrolled down, the first box has its picture %v, the second %v", last(0), last(1))
	}
	if len(shown[0]) > 3 || len(shown[1]) > 3 {
		t.Errorf("the pictures were asked for again and again: %v", shown)
	}
}
