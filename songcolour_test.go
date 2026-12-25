package main

import (
	"fmt"
	"image"
	"image/color"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// TestSongColourKeepsThePages plays songs whose covers give other accents,
// in each layout and each built-in theme, on a phone: the pages' view stays,
// and with it the system's bar, which went and came back with each song, and
// moved the page (#1552). But in Material, nothing is made again.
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
			before := s.madeAt()
			for _, c := range []string{"#3a6b70", "#5a5a8c", "#c04a2b"} {
				was := s.lk.accentRaw
				if play(c); s.lk.accentRaw == was {
					t.Errorf("%s in %s: the accent stays %v for %s", th.ID, l, was, c)
				}
			}
			// Material alone makes what shows again, for its other colours.
			if n := s.madeAt() - before; made != 0 || (n != 0) != s.lk.fx.material {
				t.Errorf("%s in %s: in 3 songs, the pages' view was made again %d times, and what shows %d", th.ID, l, made, n)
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

// TestMaterialTakesTheSongsColours plays songs in Material on a phone: from
// the first frame, the page shows in the new colours, where it was scrolled,
// with what the user types.
func TestMaterialTakesTheSongsColours(t *testing.T) {
	s, tt, song := materialPhone(t)
	s.navigate("/settings/appearance")
	settle(tt)
	s.hereOf("").scroll.ScrollTo(0, 300)
	settle(tt)
	song("#3a6b70")
	pg := s.hereOf("")
	if pg.made != s.madeAt() || !stillAt(pg.scroll.Y(), 300) {
		t.Errorf("a song on, the page is of look %d of %d, scrolled to %v, want 300", pg.made, s.madeAt(), pg.scroll.Y())
	}
	if got, want := tt.Image().RGBAAt(2, 420), nrgba(s.lk.bg); got != (color.RGBA{R: want.R, G: want.G, B: want.B, A: 255}) {
		t.Errorf("a song on, the ground is %v, want %v", got, want)
	}
	s.navigate("/settings")
	settle(tt)
	label := locales.SettingsSearchLabel()
	tt.Click(label)
	tt.Type("so")
	song("#8c3a5a")
	tt.Type("ng")
	settle(tt)
	if box, ok := tt.AccessByRole(ui.RoleTextField, label); !ok || box.Value != "song" || !tt.Focused(label) {
		t.Errorf("song typed as the song changed, the settings' search is %+v, focused %v", box, tt.Focused(label))
	}
}

// TestMaterialPagesBehind plays songs over other pages of the history: a
// gesture back uncovers the page behind in the new colours, and each visit,
// also of the same page, is where it was scrolled.
func TestMaterialPagesBehind(t *testing.T) {
	s, tt, song := materialPhone(t)
	tt.Resize(390, 420)
	settle(tt)
	for _, y := range []float32{20, 40, 60} {
		s.navigate("/library")
		settle(tt)
		s.navigate("/more")
		settle(tt)
		s.hereOf("").scroll.ScrollTo(0, y)
		settle(tt)
	}
	// A tab's page fades: this one slides, as a gesture back takes it.
	s.navigate("/stats")
	settle(tt)
	song("#3a6b70")
	settle(tt)
	song("#b8860b")
	settle(tt)
	g := s.router.BeginBack()
	for i := range 5 {
		g.Update(float32(i+1) / 6)
		tt.Frame()
	}
	if pg := s.here.visits[s.here.at-1].page; pg == nil || pg.path != "/more" || pg.made != s.madeAt() || !stillAt(pg.scroll.Y(), 60) {
		t.Errorf("a gesture back uncovers %+v, of an older song's colours or not where it was, now %d", pg, s.madeAt())
	}
	g.Finish()
	settle(tt)
	for _, y := range []float32{60, 40, 20} {
		if pg := s.hereOf(""); pg.path != "/more" || pg.made != s.madeAt() || !stillAt(pg.scroll.Y(), y) {
			t.Errorf("back at %s, it is of look %d of %d, scrolled to %v, want %v", pg.path, pg.made, s.madeAt(), pg.scroll.Y(), y)
		}
		s.router.Back()
		settle(tt)
		s.router.Back()
		settle(tt)
	}
}

// TestMaterialSectionsKeepTheirPlace plays songs at a page of sections that
// shows another section than the one it was made with, chosen by its pivot
// or by a link: it stays where it is scrolled, also behind another page, and
// Back shows the first section where it was.
func TestMaterialSectionsKeepTheirPlace(t *testing.T) {
	for _, link := range []bool{false, true} {
		s, tt, song := materialPhone(t)
		at := func(when, path string, want float32) {
			t.Helper()
			if y := s.hereOf("").scroll.Y(); s.router.Path() != path || !stillAt(y, want) {
				t.Errorf("by a link %v, %s: %s is at %v, want %s at %v", link, when, s.router.Path(), y, path, want)
			}
		}
		scroll := func(y float32) {
			settle(tt)
			s.hereOf("").scroll.ScrollTo(0, y)
			settle(tt)
		}
		s.navigate("/settings/playback")
		scroll(500)
		if link {
			s.navigate("/settings/appearance")
		} else {
			s.router.Replace("/settings/appearance")
		}
		scroll(300)
		song("#3a6b70")
		at("a song on", "/settings/appearance", 300)
		s.navigate("/stats")
		settle(tt)
		song("#b8860b")
		settle(tt)
		s.router.Back()
		settle(tt)
		at("back from another page", "/settings/appearance", 300)
		if link {
			s.router.Back()
			settle(tt)
			at("back once more", "/settings/playback", 500)
		}
	}
}

// TestMaterialGestureShowsTheSection goes back by a gesture, a song on, to a
// page of sections: it shows its section all along, and takes the new
// colours once the router is there.
func TestMaterialGestureShowsTheSection(t *testing.T) {
	s, tt, song := materialPhone(t)
	s.navigate("/settings/playback")
	settle(tt)
	s.hereOf("").scroll.ScrollTo(0, 500)
	settle(tt)
	alone := len(tt.Texts())
	s.navigate("/stats")
	settle(tt)
	song("#3a6b70")
	settle(tt)
	g := s.router.BeginBack()
	for i := range 5 {
		g.Update(float32(i+1) / 6)
		tt.Frame()
	}
	if n := len(tt.Texts()); n < alone {
		t.Errorf("the gesture shows %d texts, the section alone has %d", n, alone)
	}
	g.Finish()
	settle(tt)
	if pg := s.hereOf(""); !stillAt(pg.scroll.Y(), 500) || pg.made != s.madeAt() {
		t.Errorf("back, the page is at %v, of look %d of %d", pg.scroll.Y(), pg.made, s.madeAt())
	}
}

// TestMaterialSheetKeepsStill plays songs under the now playing sheet: what
// it shows stays where it is, from the first frame.
func TestMaterialSheetKeepsStill(t *testing.T) {
	s, tt, song := materialPhone(t)
	s.openNowSheet()
	settle(tt)
	title := testTracks[0].Title
	was, ok := sheetText(tt, title)
	if !ok {
		t.Fatalf("the sheet shows no %q: %q", title, tt.Texts())
	}
	song("#3a6b70")
	if got, _ := sheetText(tt, title); !stillAt(got.X, was.X) || !stillAt(got.Y, was.Y) {
		t.Errorf("a song on, the title is at %v, it was at %v", got, was)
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

// TestCoversOutlastTheirRest leaves a cover on the page for longer than the
// cache keeps one: it still shows, its element's alone, and the cache keeps
// it again as it goes, for the way back to it not to blink.
func TestCoversOutlastTheirRest(t *testing.T) {
	art := []media.Image{{URL: "https://i.ytimg.com/vi/a/hq.jpg", Width: 600, Height: 600}}
	for name, cover := range map[string]func(s *shell){
		"a cover":              func(s *shell) { s.cover("c", art, 100, false) },
		"a cover made as such": func(s *shell) { s.coverNow("c", art, 100, false) },
		"a large cover":        func(s *shell) { s.coverLarge("c", art, 100, false) },
	} {
		s := newTestShell(t)
		s.art = newArtworks(s.update, stageCover{})
		at := time.Now()
		s.art.now = func() time.Time { return at }
		s.art.after = func(time.Duration, func()) {}
		on := ui.NewSignal(true)
		tt := partTester(t, s, func() {
			ui.Column().DrawOver(s.notePixels).Children(func() { ui.Show(on.Get, func() { cover(s) }) })
		}, 200, 200)
		// The stage's cover is red.
		red := func() bool {
			c := tt.Image().RGBAAt(50, 50)
			return c.R > 100 && c.G < 60 && c.B < 60
		}
		tt.Frame()
		if artCame(s, tt); !red() {
			t.Fatalf("%s never showed", name)
		}
		settle(tt)
		rest := func() {
			at = at.Add(artKeep)
			s.art.rest()
			runtime.GC()
		}
		if rest(); s.art.bytes != 0 {
			t.Errorf("%s shows, and the cache keeps %d bytes of it too", name, s.art.bytes)
		}
		if tt.Frame(); !red() {
			t.Errorf("%s went as the cache let go of it", name)
		}
		on.Set(false)
		tt.Frame()
		if settle(tt); s.art.bytes == 0 {
			t.Errorf("%s isn't kept as it goes", name)
		}
		runtime.GC()
		on.Set(true)
		if tt.Frame(); !red() {
			t.Errorf("%s is blank in the first frame it shows again", name)
		}
		on.Set(false)
		settle(tt)
		rest()
		if rest(); len(s.art.m) != 0 {
			t.Errorf("%s went, and the cache keeps %d entries", name, len(s.art.m))
		}
	}
}

// TestCoversOfThePageBefore goes from a page of covers to another and back at
// once, on displays whose covers take the most memory: the first page's show
// in its first frame (#1552).
func TestCoversOfThePageBefore(t *testing.T) {
	// across are the covers a row holds beside the sidebar.
	for _, d := range []struct {
		w, h, scale float32
		across      int
	}{{1512, 982, 2, 6}, {1707, 960, 1.5, 7}, {1700, 900, 1, 7}} {
		s := newTestShell(t)
		s.art = newArtworks(s.update, stageCover{})
		const side, down = 188, 3
		across := d.across
		first := ui.NewSignal(true)
		page := func(name string) {
			ui.Column().Children(func() {
				for y := range down {
					ui.Row().Children(func() {
						for x := range across {
							art := []media.Image{{URL: fmt.Sprintf("https://i.ytimg.com/vi/%s%d-%d/hq.jpg", name, x, y), Width: 600, Height: 600}}
							s.cover(fmt.Sprint(name, x, y), art, side, false)
						}
					})
				}
			})
		}
		tt := partTester(t, s, func() {
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).DrawOver(s.notePixels).Children(func() {
				ui.Show(first.Get, func() { page("a") })
				ui.Show(func() bool { return !first.Get() }, func() { page("b") })
			})
		}, d.w, d.h)
		tt.SetScale(d.scale)
		blank := func() (n int) {
			img := tt.Image()
			at := func(i int) int { return int((float32(i) + 0.5) * side * d.scale) }
			for y := range down {
				for x := range across {
					if c := img.RGBAAt(at(x), at(y)); c.R <= 100 || c.G >= 60 {
						n++
					}
				}
			}
			return n
		}
		for _, on := range []bool{true, false} {
			first.Set(on)
			tt.Frame()
			artCame(s, tt)
			if n := blank(); n != 0 {
				t.Fatalf("%v by %v at %v: %d of %d covers never showed", d.w, d.h, d.scale, n, across*down)
			}
		}
		if s.art.bytes > s.art.budget {
			t.Errorf("%v by %v at %v: the cache keeps %d bytes, past %d", d.w, d.h, d.scale, s.art.bytes, s.art.budget)
		}
		runtime.GC()
		first.Set(true)
		if tt.Frame(); blank() != 0 {
			t.Errorf("%v by %v at %v: back on the page, %d of %d covers are blank", d.w, d.h, d.scale, blank(), across*down)
		}
	}
}

// TestVideoStillOutlastsItsRest is TestCoversOutlastTheirRest for the still
// of a music video, which a timer asks for.
func TestVideoStillOutlastsItsRest(t *testing.T) {
	s := newTestShell(t)
	s.art = newArtworks(s.update, stageCover{})
	at := time.Now()
	s.art.now = func() time.Time { return at }
	s.art.after = func(time.Duration, func()) {}
	on := ui.NewSignal(true)
	tt := partTester(t, s, func() {
		ui.Column().DrawOver(s.notePixels).Children(func() {
			ui.Show(on.Get, func() {
				s.videoCover([]media.Image{{URL: "https://i.ytimg.com/vi/a/hq.jpg", Width: 600, Height: 600}}, 100, 100)
			})
		})
	}, 200, 200)
	red := func() bool { c := tt.Image().RGBAAt(50, 50); return c.R > 100 && c.G < 60 }
	for range 5 {
		tt.Advance(250 * time.Millisecond)
		artCame(s, tt)
	}
	if !red() {
		t.Fatal("the still never showed")
	}
	at = at.Add(artKeep)
	s.art.rest()
	on.Set(false)
	settle(tt)
	runtime.GC()
	on.Set(true)
	tt.Frame()
	if tt.Frame(); !red() {
		t.Error("back on the page, the still loads again")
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
		if tt.Frame(); red() != want || !stillAt(v.page.scroll.Y(), 800) {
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
	if y := v.page.scroll.Y(); !stillAt(y, 800) {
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
