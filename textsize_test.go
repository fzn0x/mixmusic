package main

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// systemText has the system ask for text scale times as large as usual, for
// the rest of the test.
func systemText(t *testing.T, scale float64) {
	t.Helper()
	was := systemTextScale
	systemTextScale = func() float64 { return scale }
	t.Cleanup(func() { systemTextScale = was })
}

// TestTextFollowsSystem multiplies the size of the settings with the one the
// system asks for, up to twice the usual, and ends the slider there, with 100%
// always on it. The row tells both sizes, or its own alone where the system
// asks for the usual one.
func TestTextFollowsSystem(t *testing.T) {
	for _, c := range []struct {
		system, own, shows, most float64
		about                    string
	}{
		{1, 1, 1, 2, percent(1)},
		{1, 1.3, 1.3, 2, percent(1.3)},
		{1.5, 1, 1.5, 1.35, locales.AppearanceTextSizeOfSystem(percent(1), percent(1.5))},
		{1.5, 1.1, 1.65, 1.35, locales.AppearanceTextSizeOfSystem(percent(1.1), percent(1.5))},
		{1.3, 2, 2, 1.55, locales.AppearanceTextSizeOfSystem(percent(2), percent(1.3))},
		{0.9, 2, 1.8, 2, locales.AppearanceTextSizeOfSystem(percent(2), percent(0.9))},
		{2, 1, 2, 1, locales.AppearanceTextSizeOfSystem(percent(1), percent(2))},
		{3, 0.85, 2, 1, locales.AppearanceTextSizeOfSystem(percent(0.85), percent(3))},
	} {
		t.Run(fmt.Sprintf("%v of %v", c.own, c.system), func(t *testing.T) {
			systemText(t, c.system)
			s := newTestShell(t)
			atTextSize(t, s, c.own)
			if got := float64(s.lk.scale); math.Abs(got-c.shows) > 1e-6 {
				t.Errorf("the text shows at %v, not %v", got, c.shows)
			}
			tt := testerOf(t, s, 1280, 820)
			show(s, tt, "/settings/appearance")
			reveal(tt, locales.AppearanceTextSize())
			if !tt.HasExactText(c.about) {
				t.Errorf("the row doesn't tell %q", c.about)
			}
			if a, ok := tt.AccessByRole(ui.RoleSlider, locales.AppearanceTextSize()); !ok {
				t.Fatal("the slider doesn't show")
			} else {
				tt.ClickAt(pt(a.Bounds.X+a.Bounds.W/2, a.Bounds.Y+a.Bounds.H/2))
			}
			tt.Key(0, ui.KeyEnd)
			tt.Key(0, ui.KeyLeft)
			tt.Key(0, ui.KeyRight)
			drain(s)
			settle(tt)
			if got := s.set.FontScale; math.Abs(got-c.most) > 1e-6 {
				t.Errorf("the slider ends at %v, not %v", got, c.most)
			}
		})
	}

	// The system's own changes as the window shows.
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 820)
	show(s, tt, "/settings/appearance")
	usual, _ := tt.Find(locales.AppearanceDensity())
	systemText(t, 2)
	s.restyle()
	settle(tt)
	if large, ok := tt.Find(locales.AppearanceDensity()); !ok || large.H < 1.8*usual.H {
		t.Errorf("text the system has twice as large is %v tall, and was %v", large.H, usual.H)
	}
}

// textPages are pages of each kind, with the tracks and tiles they show.
func textPages(t *testing.T, s *shell) []string {
	t.Helper()
	album := media.Album{ID: "al-x", Title: "Paper Lanterns", Source: media.SourceYouTube, Tracks: testTracks}
	s.loads["album:al-x"] = &loaded[media.Album]{done: true, value: album}
	s.loads["artist:ar-x"] = &loaded[media.Artist]{done: true, value: media.Artist{ID: "ar-x", Name: "Bonobo",
		TopTracks: testTracks[:3], Albums: []media.Album{{ID: "al-1", Title: "Migration"}}, Related: []media.Ref{{ID: "ar-y", Name: "Tycho"}}}}
	for _, tr := range testTracks[:3] {
		s.loads["lyrics:"+tr.ID] = &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{Synced: true, Source: "Unison", Language: "en", Lines: stageSong}}
	}
	s.p.PlayTracks(testTracks[:3], 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	pages := []string{"/", "/search", "/library", "/library/mixes", "/library/downloads", "/library/podcasts", "/album/al-x", "/artist/ar-x", "/stats", "/now-playing"}
	for _, tab := range settingsTabs {
		pages = append(pages, "/settings/"+tab)
	}
	return pages
}

// TestLargeTextHolds shows the pages with text twice as large, on the
// narrowest phone, in a small window and in a usual one: each button is as
// tall as a line of its words, and none runs past the window's edge that didn't at the
// usual size (#1614).
func TestLargeTextHolds(t *testing.T) {
	registerFonts()
	// Home's filters are on a line that scrolls across.
	line := map[string]bool{}
	for _, f := range homeFilters {
		line[f.label()] = true
	}
	for _, c := range []struct {
		name  string
		phone bool
		w, h  int
	}{{"phone", true, 320, 640}, {"small window", false, 640, 480}, {"window", false, 1280, 820}} {
		for _, layout := range []settings.Layout{settings.LayoutBlend, settings.LayoutTiles} {
			t.Run(c.name+" "+string(layout), func(t *testing.T) {
				if c.phone {
					asDevice(t, "android", c.w, c.h)
				}
				past := map[string]bool{}
				for _, scale := range []float64{1, settings.MaxFontScale} {
					s := newTestShell(t)
					s.setPref(func(st *settings.Settings) { st.Layout, st.FontScale = layout, scale })
					s.restyle()
					pages := textPages(t, s)
					tt := testerOf(t, s, c.w, c.h)
					for _, p := range pages {
						show(s, tt, p)
						settle(tt)
						for _, a := range tt.AccessAll() {
							if !slices.Contains([]ui.AccessRole{ui.RoleButton, ui.RoleLink, ui.RoleTab, ui.RoleRadio, ui.RolePopUpButton}, a.Role) {
								continue
							}
							b, at := a.UnclippedBounds, p+" "+a.Name
							if over := b.X+b.W > float32(c.w)+0.5 || b.X < -0.5; over && scale == 1 {
								past[at] = true
							} else if over && !past[at] && !(c.phone && line[a.Name]) && a.Bounds.W > 0 {
								t.Errorf("%s: %q runs past the window: %+v", p, a.Name, b)
							}
							// One wide enough for its name, and not much wider, shows it.
							small := s.lk.smallSize()
							words := ui.ShapeText(a.Name, style.Of(style.Font(s.lk.body), style.FontSize(small)), 0).Width
							if scale > 1 && a.Role != ui.RoleLink && b.W > words && b.W < words+4*small && b.H < lineTall*small {
								t.Errorf("%s: %q is %v tall, less than its words", p, a.Name, b.H)
							}
						}
					}
				}
			})
		}
	}
}

// TestLargeTextRows gives the rows of tracks the height of their lines with
// text twice as large, and their titles the room to read: on a phone, two
// lines, without the length and the heart beside them.
func TestLargeTextRows(t *testing.T) {
	registerFonts()
	const long = "Low Tide and the long night after it, live from the pier"
	tracks := slices.Clone(testTracks[:4])
	tracks[1].Title = long
	for _, c := range []struct {
		phone bool
		w, h  int
		least float32
	}{{true, 320, 1600, 125}, {true, 430, 1600, 220}, {false, 1280, 1200, 180}, {false, 700, 1600, 180}} {
		for _, scale := range []float64{1, 1.3, settings.MaxFontScale} {
			t.Run(fmt.Sprintf("%dx%d at %v", c.w, c.h, scale), func(t *testing.T) {
				if c.phone {
					asDevice(t, "android", c.w, c.h)
				}
				s := newTestShell(t)
				s.setPref(func(st *settings.Settings) { st.Layout, st.FontScale = settings.LayoutBlend, scale })
				s.restyle()
				s.loads["album:al-x"] = &loaded[media.Album]{done: true, value: media.Album{ID: "al-x", Title: "Paper Lanterns", Source: media.SourceYouTube, Tracks: tracks}}
				tt := testerOf(t, s, c.w, c.h)
				show(s, tt, "/album/al-x")
				settle(tt)
				var ends float32
				for _, tr := range tracks[1:] {
					title, ok := tt.Find(tr.Title)
					by, ok2 := tt.Find(tr.Artists[0].Name)
					if !ok || !ok2 {
						t.Fatalf("%q or its artist doesn't show", tr.Title)
					}
					if title.Y < ends-0.5 || by.Y < title.Y+title.H-1 {
						t.Errorf("%q, at %+v, over its artist at %+v, covers what's around it, which ends at %v", tr.Title, title, by, ends)
					}
					if title.H < float32(16*0.9375*1.2*scale) || by.H < float32(16*0.8125*1.2*scale) {
						t.Errorf("%q is %v tall, and its artist %v", tr.Title, title.H, by.H)
					}
					ends = by.Y + by.H
				}
				title, _ := tt.Find(long)
				if title.W < c.least && scale > 1.3 {
					t.Errorf("the title has %v to show in, of %d", title.W, c.w)
				}
				if two := title.H > 1.5*s.lk.bodySize()*lineTall; two != (c.phone && scale > 1.3) {
					t.Errorf("the title is %v tall, of text of %v", title.H, s.lk.bodySize())
				}
				if length := slices.Contains(tt.Texts(), clockLength(ms(tracks[1].DurationMs))); length != (!c.phone || scale <= 1.3) {
					t.Errorf("the rows tell the songs' lengths: %v", length)
				}
			})
		}
	}
}

// TestLargeTextFreesColumns leaves the album out of the rows as large text
// takes the room of a window, and brings it back as the window widens.
func TestLargeTextFreesColumns(t *testing.T) {
	registerFonts()
	s := newTestShell(t)
	atTextSize(t, s, settings.MaxFontScale)
	for _, tr := range testTracks[:3] {
		if err := s.svc.Collection.SetLiked(t.Context(), tr, true); err != nil {
			t.Fatal(err)
		}
	}
	tt := testerOf(t, s, 1600, 1600)
	show(s, tt, "/library/liked")
	album := testTracks[0].Album.Name
	shows := func() bool {
		return slices.ContainsFunc(tt.Texts(), func(x string) bool { return strings.Contains(x, album) })
	}
	if !shows() {
		t.Fatalf("a wide window doesn't show the album: %q", tt.Texts())
	}
	tt.Resize(1000, 1600)
	settle(tt)
	if shows() || !tt.HasExactText(testTracks[0].Title) {
		t.Error("a window with no room for the album shows it, or not its song")
	}
	tt.Resize(1600, 1600)
	settle(tt)
	if !shows() {
		t.Error("widened again, the window doesn't show the album")
	}
}

// TestLargeTextLeavesOutDates has the dates under a chart of Stats keep apart
// and within the page, whatever the day is and the text's size: of two that would run
// into each other, one shows, and today's always.
func TestLargeTextLeavesOutDates(t *testing.T) {
	registerFonts()
	was := recapClock
	t.Cleanup(func() { recapClock = was })
	days := func(from time.Time, n int) (out []library.DayPlays) {
		for i := range n {
			out = append(out, library.DayPlays{Date: from.AddDate(0, 0, i).Format(time.DateOnly)})
		}
		return out
	}
	march := time.Date(2026, time.March, 1, 12, 0, 0, 0, time.Local)
	year := library.Stats{Months: true}
	for m := range 12 {
		year.Daily = append(year.Daily, library.DayPlays{Date: march.AddDate(0, m, 0).Format(time.DateOnly)})
	}
	for today := 1; today <= 31; today++ {
		now := march.AddDate(0, 0, today-1)
		recapClock = func() time.Time { return now }
		for name, st := range map[string]library.Stats{
			"the month":        {Daily: days(march, 31), From: march},
			"the last 30 days": {Daily: days(now.AddDate(0, 0, -29), 30), Days: 30},
			"the last 7 days":  {Daily: days(now.AddDate(0, 0, -6), 7), Days: 7},
			"the year":         year,
		} {
			for _, w := range []float32{272, 342, 700, 1200} {
				before := len(st.Daily)
				for _, size := range []float32{12, 15.6, 24} {
					bars := dayBars(st, w > 500)
					at := fmt.Sprintf("%s, on the %d, %v wide, text of %v", name, today, w, size)
					dates := chartDates(bars, w, 8, func(s string) *ui.TextLayout { return ui.ShapeText(s, style.Of(style.FontSize(size)), 0) })
					if len(dates) < 2 || len(dates) > before {
						t.Errorf("%s: %d dates, and %d with smaller text", at, len(dates), before)
					}
					before = len(dates)
					slices.SortFunc(dates, func(a, b chartDate) int { return cmp.Compare(a.from, b.from) })
					end := float32(0)
					for _, d := range dates {
						if d.from < end || d.to > w+8.01 {
							t.Errorf("%s: %q, from %v to %v, is over the one before, to %v, or past the page", at, d.bar.axis, d.from, d.to, end)
						}
						end = d.to
					}
					today := func(b chartBar) bool { return b.today }
					if slices.ContainsFunc(bars, today) && !slices.ContainsFunc(dates, func(d chartDate) bool { return d.bar.today }) {
						t.Errorf("%s: today's date doesn't show", at)
					}
				}
			}
		}
	}
}

// TestLargeTextGoesUnder puts a setting's control under its words once large
// text leaves the row no room for both, and shows each choice of a segmented
// one whole.
func TestLargeTextGoesUnder(t *testing.T) {
	registerFonts()
	for _, c := range []struct {
		w     int
		scale float64
		under bool
	}{{1280, 1, false}, {1280, settings.MaxFontScale, true}, {1000, 1, false}, {1000, 1.3, false}, {1000, settings.MaxFontScale, true}, {2200, settings.MaxFontScale, false}} {
		s := newTestShell(t)
		atTextSize(t, s, c.scale)
		tt := testerOf(t, s, c.w, 900)
		show(s, tt, "/settings/appearance")
		reveal(tt, locales.AppearanceDensityComfortable())
		settle(tt)
		words, _ := tt.Find(locales.AppearanceDensityDescription())
		choice, ok := tt.Find(locales.AppearanceDensityComfortable())
		if !ok {
			t.Fatal("the choice doesn't show")
		}
		if under := choice.Y > words.Y+words.H-1; under != c.under {
			t.Errorf("%d wide, text %v: the choice, at %+v, under its words, at %+v: %v", c.w, c.scale, choice, words, under)
		}
		if choice.H > 1.6*s.lk.bodySize()*lineTall {
			t.Errorf("%d wide, text %v: the choice breaks over lines, %+v", c.w, c.scale, choice)
		}
	}
}
