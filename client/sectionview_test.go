package main

import (
	"bytes"
	"image"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/youtube"
	"github.com/fzn0x/mixmusic/locales"
)

// TestSectionsHoldStill switches the sections of Settings, the Library,
// Explore and the Marketplace with their pivots, from the page's own path,
// as the rail and the phone's tabs open it, then across: on a phone, under
// the system's bar that names the page, in a window as narrow, which shows
// the title in the page, and on a computer, with the light headings and
// with chips. All through the section's fade, the page's title and its
// pivots show as they do once it ends: they neither move nor fade, and
// the system's bar keeps the page's name (#1063). The whole page slid in
// from the page's own path, and faded in across. Once the section shows,
// the window rests.
func TestSectionsHoldStill(t *testing.T) {
	defer func(was func(*shell) bool) { systemBarNames = was }(systemBarNames)
	pages := []struct {
		path, title string
		// first is the pivot the page's own path shows; pivots are pressed
		// in turn, and go to paths.
		first         string
		pivots, paths []string
	}{
		{"/settings", locales.SettingsTitle(), settingsTabName("appearance"),
			[]string{settingsTabName("playback"), settingsTabName("accounts")}, []string{"/settings/playback", "/settings/accounts"}},
		{"/library", locales.RailLibrary(), locales.LibraryLiked(),
			[]string{locales.LibraryMixes(), locales.LibraryHistory()}, []string{"/library/mixes", "/library/history"}},
		{"/explore", locales.ExploreTitle(), locales.ExploreTabNew(),
			[]string{locales.ExploreTabCharts(), locales.ExploreTabMoods()}, []string{"/explore/charts", "/explore/moods"}},
		{"/marketplace", locales.MarketplaceTitle(), locales.MarketplaceThemes(),
			[]string{locales.MarketplacePlugins(), locales.MarketplaceThemes()}, []string{"/marketplace/plugins", "/marketplace/themes"}},
	}
	for _, size := range []struct {
		name string
		w, h int
		// phone is set for an Android phone's, under the system's bar.
		phone bool
	}{{"phone", 390, 844, true}, {"narrow", 390, 844, false}, {"computer", 1280, 820, false}} {
		systemBarNames = func(*shell) bool { return size.phone }
		for _, layout := range []settings.Layout{settings.LayoutTiles, settings.LayoutBlend} {
			for _, p := range pages {
				t.Run(size.name+"-"+string(layout)+p.path, func(t *testing.T) {
					if size.phone {
						asDevice(t, "android", size.w, size.h)
					}
					s := newTestShell(t)
					st := s.svc.Preferences.Get()
					st.Layout = layout
					if _, err := s.svc.Preferences.Set(st); err != nil {
						t.Fatal(err)
					}
					s.refresh()
					// A section with nothing in it would have nothing to fade.
					s.loads["moods"] = &loaded[[]youtube.MoodGroup]{done: true, value: []youtube.MoodGroup{{Title: "Genres", Moods: []youtube.Mood{{Title: "Jazz", Params: "jazz"}}}}}
					// The Marketplace's answer adds how many it has beside its
					// pivots: one that came during the fade would change the head.
					s.loads["registry"] = &loaded[addons.Registry]{done: true, value: addons.Registry{Themes: []addons.Entry{{ID: "dusk", Name: "Dusk"}}, Plugins: []addons.Entry{{ID: "bell", Name: "Bell"}}}}
					tt := testerOf(t, s, size.w, size.h)
					show(s, tt, p.path)
					for i, pivot := range p.pivots {
						title, titled := pageTitleBox(s, tt, p.title)
						if titled == size.phone {
							t.Fatalf("under the system's bar %v, the page shows its title %v: %q", size.phone, titled, tt.Texts())
						}
						// The head: the title, and the pivots' row from the
						// first to the one pressed, but that one, which lights
						// up under the pointer as it's pressed.
						first, at := pivotBox(t, s, tt, p.first), pivotBox(t, s, tt, pivot)
						head := image.Rect(int(first.X), int(first.Y), int(at.X+at.W), int(at.Y+at.H))
						if titled {
							head = head.Union(image.Rect(int(title.X), int(title.Y), int(title.X+title.W), int(title.Y+title.H)))
						}
						pressed := image.Rect(int(at.X)-4, int(at.Y)-4, int(at.X+at.W)+4, int(at.Y+at.H)+4)
						tt.ClickAt(pt(at.X+at.W/2, at.Y+at.H/2))
						drain(s)
						tt.Frame()
						type frame struct {
							at    time.Duration
							title ui.Rect
							img   *image.RGBA
						}
						// The fade takes 150 ms: a frame as it starts, and every
						// 40 ms of it.
						var frames []frame
						for into := time.Duration(0); into < 150*time.Millisecond; into += 40 * time.Millisecond {
							if into > 0 {
								tt.Advance(40 * time.Millisecond)
							}
							box, _ := pageTitleBox(s, tt, p.title)
							frames = append(frames, frame{into, box, cloneImage(tt.Image())})
						}
						tt.Advance(time.Second)
						if got := s.router.Location(); got != p.paths[i] {
							t.Fatalf("pressing %s went to %q", pivot, got)
						}
						if got := s.router.Title(); got != p.title {
							t.Errorf("pressing %s, the page is named %q", pivot, got)
						}
						still := tt.Image()
						end, _ := pageTitleBox(s, tt, p.title)
						if bytes.Equal(frames[0].img.Pix, still.Pix) {
							t.Errorf("pressing %s, the section shows at once, unfaded", pivot)
						}
						for _, f := range frames {
							if f.title != end {
								t.Errorf("pressing %s, %v into the fade the title is at %v, then at %v", pivot, f.at, f.title, end)
							}
							if x, y, ok := differs(f.img, still, head, pressed); ok {
								t.Errorf("pressing %s, %v into the fade the head shows otherwise at (%d, %d): moved or faded", pivot, f.at, x, y)
							}
						}
					}
					tt.Advance(3 * time.Second)
					if tt.FrameRequested() {
						t.Error("the window asks for frames once the section showed")
					}
				})
			}
		}
	}
}

// pageTitleBox is the box of the page's title, as much of it as shows: the
// tallest text that says it, the rail's and the bars' being smaller. It
// reports whether it shows.
func pageTitleBox(s *shell, tt *ui.Tester, title string) (ui.Rect, bool) {
	var box ui.Rect
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleHeading && (a.Name == title || a.Name == s.lk.words(title)) && a.Bounds.H > box.H {
			box = a.Bounds
		}
	}
	return box, box.W > 0 && box.H > 0
}

// pivotBox is the box of the page's pivot named label: the last button of
// that name that shows, after the rail's, as a place of liked songs.
func pivotBox(t *testing.T, s *shell, tt *ui.Tester, label string) ui.Rect {
	t.Helper()
	var box ui.Rect
	found := false
	for _, a := range tt.AccessAll() {
		if a.Role == tabRole() && (a.Name == label || a.Name == s.lk.words(label)) && a.Bounds.H > 0 {
			box, found = a.Bounds, true
		}
	}
	if !found {
		t.Fatalf("no pivot %q: the window shows %q", label, tt.Texts())
	}
	return box
}

// cloneImage copies img, which the Tester draws the next frame into.
func cloneImage(img *image.RGBA) *image.RGBA {
	c := *img
	c.Pix = bytes.Clone(img.Pix)
	return &c
}

// differs returns where a and b differ in band, but in skip.
func differs(a, b *image.RGBA, band, skip image.Rectangle) (x, y int, ok bool) {
	band = band.Intersect(a.Bounds()).Intersect(b.Bounds())
	for y := band.Min.Y; y < band.Max.Y; y++ {
		for x := band.Min.X; x < band.Max.X; x++ {
			if image.Pt(x, y).In(skip) {
				continue
			}
			if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
				return x, y, true
			}
		}
	}
	return 0, 0, false
}

// TestSectionsKeepTheirPlace scrolls the settings as their sections change:
// a pivot pressed with the page a little down keeps it there, its title
// still; a link far down a section opens another from the page's top, as
// a page opens; Back shows the section it left where it was.
func TestSectionsKeepTheirPlace(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 600)
	show(s, tt, "/settings/playback")
	tt.Wheel(pt(640, 300), 0, 40, false, 0)
	tt.Advance(time.Second)
	title, _ := pageTitleBox(s, tt, locales.SettingsTitle())
	down := s.pageY()
	if down <= 0 {
		t.Fatalf("the page scrolled to %v", down)
	}
	at := pivotBox(t, s, tt, settingsTabName("accounts"))
	tt.ClickAt(pt(at.X+at.W/2, at.Y+at.H/2))
	drain(s)
	tt.Frame()
	tt.Advance(time.Second)
	if got, _ := pageTitleBox(s, tt, locales.SettingsTitle()); got != title || s.pageY() != down {
		t.Errorf("pressing accounts, the page scrolled from %v to %v, its title from %v to %v", down, s.pageY(), title, got)
	}

	for range 20 {
		tt.Wheel(pt(640, 300), 0, 200, false, 0)
		tt.Advance(16 * time.Millisecond)
	}
	tt.Advance(time.Second)
	far := s.pageY()
	if r, ok := tt.Find(locales.SettingsSearchPlaceholder()); ok && r.Y+r.H > 0 {
		t.Fatalf("far down accounts, at %v, the search box shows at %v", far, r)
	}
	s.navigate("/settings/playback")
	drain(s)
	tt.Frame()
	tt.Advance(time.Second)
	if y := s.pageY(); y != 0 {
		t.Errorf("a link far down accounts showed playback %v down", y)
	}
	click(t, s, tt, "Back")
	tt.Advance(time.Second)
	if got, y := s.router.Location(), s.pageY(); got != "/settings/accounts" || y != far {
		t.Errorf("Back showed %q %v down, not accounts %v down", got, y, far)
	}
}

// TestSectionPaths opens the pages of sections at their paths as before:
// the page's own, a section's and one of no section, which shows the
// first; a path deeper than a section's is no page.
func TestSectionPaths(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	lost := s.lk.words(locales.ShellNothingHere())
	for _, c := range []struct {
		path, title string
		lost        bool
	}{
		{"/settings", locales.SettingsTitle(), false},
		{"/settings/about", locales.SettingsTitle(), false},
		{"/settings/nothing", locales.SettingsTitle(), false},
		{"/settings/about/more", "", true},
		{"/library/history", locales.RailLibrary(), false},
		{"/library/history/more", "", true},
		{"/explore/moods", locales.ExploreTitle(), false},
		{"/explore/moods/more", "", true},
		{"/marketplace/plugins", locales.MarketplaceTitle(), false},
		{"/marketplace/plugins/more", "", true},
	} {
		show(s, tt, c.path)
		if got := tt.HasText(lost); got != c.lost {
			t.Errorf("%s is no page %v", c.path, got)
		}
		if _, titled := pageTitleBox(s, tt, c.title); !c.lost && !titled {
			t.Errorf("%s shows no title %q: %q", c.path, c.title, tt.Texts())
		}
	}
}

// TestSectionPivots has the pivots of the pages of sections follow the
// section shown as a link changes it, and go to the one pressed whichever
// the page opened on. A path that names no section that shows stays, over
// the first; a hidden tab of the Library that a link opens has its pivot
// among them until another shows.
func TestSectionPivots(t *testing.T) {
	s := newTestShell(t)
	s.setPref(func(st *settings.Settings) { st.LibraryTabs = []settings.Arranged{{Key: "mixes", Hidden: true}} })
	reg := marketOf()
	registryAsks(t, s, &reg)
	tt := tester(t, s)
	filters := marketFilterLabels(addons.KindTheme)
	for _, c := range []struct {
		// open is a path a link opens, or press a pivot pressed.
		open, press string
		path, pivot string
	}{
		{open: "/marketplace/plugins", pivot: locales.MarketplacePlugins()},
		{press: locales.MarketplaceThemes(), path: "/marketplace/themes"},
		{press: locales.MarketplacePlugins(), path: "/marketplace/plugins"},
		{open: "/marketplace", pivot: locales.MarketplaceThemes()},
		{open: "/explore/charts", pivot: locales.ExploreTabCharts()},
		{open: "/explore", pivot: locales.ExploreTabNew()},
		{press: locales.ExploreTabMoods(), path: "/explore/moods"},
		{open: "/library/history", pivot: locales.LibraryHistory()},
		{open: "/library/youtube", pivot: locales.LibraryLiked()},
		{open: "/library/mixes", pivot: locales.LibraryMixes()},
		{open: "/library/history", pivot: locales.LibraryHistory()},
		{press: locales.LibraryArtists(), path: "/library/artists"},
	} {
		if c.press != "" {
			b := pivotBox(t, s, tt, c.press)
			tt.ClickAt(b.Center())
			drain(s)
			tt.Advance(time.Second)
			c.pivot = c.press
		} else {
			show(s, tt, c.open)
			tt.Advance(time.Second)
			c.path = c.open
		}
		if got := s.router.Path(); got != c.path {
			t.Errorf("%s%s is at %s, want %s", c.open, c.press, got, c.path)
		}
		for _, a := range tt.AccessAll() {
			// The Marketplace's filters are tabs too, over its list.
			if slices.Contains(filters, a.Name) {
				continue
			}
			if a.Role == ui.RoleTab && a.Selected && a.Bounds.H > 0 && a.Name != c.pivot && a.Name != s.lk.words(c.pivot) {
				t.Errorf("at %s the pivot is %q, want %q", c.path, a.Name, c.pivot)
			}
		}
		pivotBox(t, s, tt, c.pivot)
	}
}

// TestSectionPinnedSearch pins the search of the liked songs, a section of
// the Library, under the top bar once the page scrolled past it, as a
// playlist's: lined up with where it was, keeping the focus. Pinned rows
// place themselves on the page's content, which the sections sit inside
// of: they went down by the header and in by the gutter.
func TestSectionPinnedSearch(t *testing.T) {
	label := locales.TrackToolsSearchLabel("list")
	for _, size := range []struct{ w, h int }{{390, 844}, {1280, 820}} {
		s := likedShell(t, 80)
		tt := testerOf(t, s, size.w, size.h)
		show(s, tt, "/library/liked")
		before, _ := tt.Find(label)
		click(t, s, tt, label)
		scrollBy(tt, 1500)
		pinned, ok := tt.Find(label)
		if !ok || pinned.X != before.X || pinned.Y < pinPad || pinned.Y > 48+pinPad+40 {
			t.Fatalf("%d wide: scrolled, the search is at %v (%v), at %v before", size.w, pinned, ok, before)
		}
		if !tt.Focused(label) {
			t.Errorf("%d wide: pinned, the search lost the focus", size.w)
		}
		scrollBy(tt, -3000)
		if r, _ := tt.Find(label); r != before {
			t.Errorf("%d wide: back at the top, the search is at %v, not %v", size.w, r, before)
		}
	}
}
