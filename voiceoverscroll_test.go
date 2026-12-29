package main

import (
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/phoneaccess"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// homeShelves fills Home with n shelves of so many albums each.
func homeShelves(s *shell, n, albums int) {
	var shelves []media.Shelf
	for i := range n {
		sh := media.Shelf{Key: fmt.Sprintf("sh%d", i), Source: media.SourceYouTube, Title: fmt.Sprintf("Shelf %d", i)}
		for j := range albums {
			sh.Items = append(sh.Items, media.Item{Kind: media.ItemAlbum, Album: &media.Album{ID: fmt.Sprintf("yt:al%d-%d", i, j), Title: fmt.Sprintf("Album %d-%d", i, j)}})
		}
		shelves = append(shelves, sh)
	}
	s.loads["home:youtube"] = &loaded[[]media.Shelf]{done: true, value: shelves}
}

// voiceOverWith has the window of s follow VoiceOver.
func voiceOverWith(t *testing.T, s *shell, tt *ui.Tester) *talkBack {
	r := readWith(t, s, tt)
	r.past = true
	return r
}

// whole returns what r is at, and whether it shows whole, or only holds others.
func (r *talkBack) whole() (ui.AccessInfo, bool) {
	for _, a := range r.tt.AccessAll() {
		if a.ID == r.at {
			return a, r.onlyHolds(a) || a.Bounds.H >= a.UnclippedBounds.H-1 && a.Bounds.W >= a.UnclippedBounds.W-1
		}
	}
	return ui.AccessInfo{}, false
}

// TestVoiceOverGoesThroughPages swipes with VoiceOver through pages far longer
// than an iPhone's screen, on and back (#1666): it meets all that is there, as on
// a screen as tall as they are, and whatever it is at shows whole.
func TestVoiceOverGoesThroughPages(t *testing.T) {
	asDevice(t, "ios", 402, 874)
	for _, path := range []string{"/album/al-x", "/settings/playback", "/settings/about"} {
		open := func(h int) *talkBack {
			s := newTestShell(t)
			pullAlbum(s, 60)
			tt := testerOf(t, s, 402, h)
			show(s, tt, path)
			settle(tt)
			r := voiceOverWith(t, s, tt)
			r.goTo(r.shown()[0])
			return r
		}
		tall := open(12000)
		home := tall.s.lk.words(locales.RailHome())
		want := tall.reads(false, home, func(string) bool { return true })
		r := open(874)
		walk := func(back bool, to string) (got []string) {
			for range len(want) + 9 {
				name := r.swipe(back)
				if name == to || name == "" {
					break
				}
				got = append(got, name)
				if a, ok := r.whole(); !ok {
					t.Errorf("%s: back %v, of %q shows %v of %v", path, back, a.Name, a.Bounds, a.UnclippedBounds)
				}
			}
			return got
		}
		if got := walk(false, home); !slices.Equal(got, want) {
			t.Errorf("%s: it read %d elements, not %d", path, len(got), len(want))
		}
		if r.s.pageY() == 0 {
			t.Errorf("%s: the page didn't scroll", path)
		}
		got := walk(true, "")
		slices.Reverse(got)
		if n := len(got) - len(want); n < 0 || !slices.Equal(got[n:], want) {
			t.Errorf("%s: back up, it read %d elements, not %d", path, len(got), len(want))
		}
	}
}

// TestVoiceOverJumps goes to the farthest song that is made at once, as VoiceOver
// may by its rotor: far below, and then above what shows.
func TestVoiceOverJumps(t *testing.T) {
	asDevice(t, "ios", 402, 874)
	s := newTestShell(t)
	pullAlbum(s, 60)
	p := longPlaylist(s, "yt:PLlong", "Late night drive", 80)
	tt := testerOf(t, s, 402, 874)
	// The playlist's search pins under the top bar, over the rows behind it.
	for _, path := range []string{"/album/al-x", playlistPath(p.ID)} {
		show(s, tt, path)
		settle(tt)
		r := voiceOverWith(t, s, tt)
		for _, back := range []bool{false, false, true} {
			songs := slices.DeleteFunc(r.shown(), func(a ui.AccessInfo) bool { return a.Role != ui.RoleListItem })
			to := songs[len(songs)-1]
			if back {
				to = songs[0]
			}
			if to.Bounds.H > 0 {
				t.Fatalf("%s: back %v, %q shows already", path, back, to.Name)
			}
			r.goTo(to)
			if a, ok := r.whole(); !ok {
				t.Errorf("%s: back %v, of %q shows %v of %v", path, back, to.Name, a.Bounds, a.UnclippedBounds)
			}
		}
	}
}

// TestVoiceOverStays has the page hold still for what a finger explores near its
// edge, and for the tabs, which lie over where the page's rows go on.
func TestVoiceOverStays(t *testing.T) {
	asDevice(t, "ios", 402, 874)
	s := newTestShell(t)
	pullAlbum(s, 60)
	tt := testerOf(t, s, 402, 874)
	show(s, tt, "/album/al-x")
	settle(tt)
	r := voiceOverWith(t, s, tt)
	box := s.clearBox(s.readable(false)[0])
	for _, c := range []struct {
		y     float32
		still bool
		goes  bool
	}{{box.Y + box.H - 60, true, false}, {box.Y + box.H + 60, true, false}, {box.Y + box.H - 60, false, true}} {
		was := s.pageY()
		r.lands = nil
		s.update(func() { s.readerWent(phoneaccess.Stop{X: 16, Y: float64(c.y), W: 200, H: 56, Still: c.still}) })
		drain(s)
		tt.Advance(time.Second)
		// As it goes, VoiceOver is had to stay at what it is at.
		if goes := s.pageY() != was; goes != c.goes || len(r.lands) > 0 != goes {
			t.Errorf("at %v, still %v, the page went %v, and VoiceOver was told %v", c.y, c.still, goes, r.lands)
		}
	}
}

// TestReaderAtBarsStays goes to the player bar and the tabs with a long page above
// them, at its top: it stays there, for TalkBack too.
func TestReaderAtBarsStays(t *testing.T) {
	for _, goos := range []string{"android", "ios"} {
		asDevice(t, goos, 402, 874)
		s := newTestShell(t)
		pullAlbum(s, 60)
		tt := testerOf(t, s, 402, 874)
		show(s, tt, "/album/al-x")
		settle(tt)
		r := readWith(t, s, tt)
		r.past = goos == "ios"
		for _, name := range []string{"Play", "Next", s.lk.words(locales.RailHome()), s.lk.words(locales.RailSearch())} {
			r.starts(name)
			if y := s.pageY(); y != 0 {
				t.Errorf("%s: at %q, the page went to %v", goos, name, y)
			}
		}
	}
}

// TestReaderAtRailStays goes to the buttons beside Home on an Android tablet, whose
// shelves scrolled: they stay.
func TestReaderAtRailStays(t *testing.T) {
	asDevice(t, "android", 1180, 820)
	s := newTestShell(t)
	tt := testerOf(t, s, 1180, 820)
	homeShelves(s, 4, 12)
	show(s, tt, "/")
	s.pageScrolled().ScrollTo(0, 500)
	for _, room := range s.read.rooms {
		if room.across {
			room.scroll.ScrollTo(592, 0)
		}
	}
	drain(s)
	settle(tt)
	r := readWith(t, s, tt)
	places := func() (at []ui.Point) {
		for _, room := range s.read.rooms {
			at = append(at, pt(room.scroll.X(), room.scroll.Y()))
		}
		return at
	}
	was, n := places(), 0
	for _, a := range r.shown() {
		if a.Role == ui.RoleButton && a.Bounds.X < 60 && a.Bounds.X+a.Bounds.W < 76 {
			r.goTo(a)
			n++
		}
	}
	if at := places(); n < 5 || !slices.Contains(was, pt(592, 0)) || !slices.Equal(at, was) {
		t.Errorf("through %d buttons, the page and its shelves went from %v to %v", n, was, at)
	}
}

// TestVoiceOverHoldsLyrics touches a line of synced lyrics: they stay as the next
// line is sung, and go on by themselves where nothing reads them.
func TestVoiceOverHoldsLyrics(t *testing.T) {
	asDevice(t, "ios", 390, 844)
	ly := longLyrics(60, true)
	for _, touched := range []bool{true, false} {
		s, tt := coverSheet(t, 390, 844, "Low Tide", ly)
		s.phone.pageSig().Set(sheetLyrics)
		drain(s)
		settle(tt)
		s.p.PlayTracks([]media.Track{testTracks[0]}, 0)
		s.settle(t, func(st player.State) bool { return st.Playing })
		sungAtTime(t, s, tt, 30*time.Second)
		tt.Advance(time.Second)
		r := voiceOverWith(t, s, tt)
		was := r.places()
		if touched {
			box := s.clearBox(s.readable(false)[0])
			s.update(func() {
				s.readerWent(phoneaccess.Stop{X: float64(box.X + 20), Y: float64(box.Y + box.H/2), W: 200, H: 40, Still: true})
			})
			drain(s)
		}
		sungAtTime(t, s, tt, 40*time.Second)
		tt.Advance(time.Second)
		held := true
		for sc, y := range r.places() {
			held = held && y == was[sc]
		}
		if held != touched {
			t.Errorf("touched %v, the lyrics held %v", touched, held)
		}
	}
}

// TestVoiceOverLeavesShelfBeside goes through Up next in an iPad's side panel, whose
// rows are as high up as a shelf of the page beside them: the shelf stays, and goes
// along for its own tiles, out of view.
func TestVoiceOverLeavesShelfBeside(t *testing.T) {
	asDevice(t, "ios", 1180, 820)
	var songs []media.Track
	for i := range 30 {
		songs = append(songs, testTrack(fmt.Sprintf("yt:q%02d", i), fmt.Sprintf("Song %02d", i), "Someone", "Album", media.SourceYouTube))
	}
	s := newTestShellWith(t, nil, func(a *app.App) player.Services { return testPlayer{a: a} }, player.Saved{Tracks: songs})
	tt := testerOf(t, s, 1180, 820)
	homeShelves(s, 4, 12)
	show(s, tt, "/")
	s.showPanel("queue")
	drain(s)
	settle(tt)
	r := voiceOverWith(t, s, tt)
	across := func() (most float32) {
		for _, room := range s.read.rooms {
			if room.across {
				most = max(most, room.scroll.X())
			}
		}
		return most
	}
	n := 0
	for _, a := range r.shown() {
		if strings.HasPrefix(a.Name, "Song ") && a.Role == ui.RoleListItem && a.Bounds.H > 0 {
			r.goTo(a)
			n++
		}
	}
	if x := across(); n < 5 || x != 0 {
		t.Errorf("through %d songs of the queue, a shelf went to %v", n, x)
	}
	tiles := slices.DeleteFunc(r.shown(), func(a ui.AccessInfo) bool { return !strings.HasPrefix(a.Name, "Album 0-") })
	last := tiles[len(tiles)-1]
	if last.Bounds.W > 0 {
		t.Fatalf("%q shows already", last.Name)
	}
	r.goTo(last)
	if a, ok := r.whole(); !ok || across() == 0 {
		t.Errorf("of %q shows %v of %v", a.Name, a.Bounds, a.UnclippedBounds)
	}
}

// touches has a finger go all over the window, which finds the control that shows
// there, and beside the page nothing of what scrolled out of it. It tells where
// that isn't so, with a menu over the page or none.
func (r *talkBack) touches(where string, menu bool, w, h int) {
	r.t.Helper()
	if over := slices.ContainsFunc(r.s.read.rooms, func(o readRoom) bool { return o.over }); over != menu {
		r.t.Fatalf("%s: a menu shows %v", where, over)
	}
	heard, wrong := r.hears(), map[string]bool{}
	page := r.s.read.rooms[slices.IndexFunc(r.s.read.rooms, func(o readRoom) bool { return o.page() })].box.Bounds()
	name := func(i int) string {
		if i < 0 {
			return "nothing"
		}
		return fmt.Sprintf("%q", heard.all[i].Name)
	}
	for y := float32(4); y < float32(h); y += 8 {
		for x := float32(4); x < float32(w); x += 8 {
			p, shows := pt(x, y), -1
			for i, a := range heard.all {
				if a.Bounds.Contains(p) {
					shows = i
				}
			}
			found := heard.finger(p)
			control := shows >= 0 && !heard.holds[shows]
			if past := !page.Contains(p) && found >= 0 && !heard.all[found].Bounds.Contains(p); found != shows && (control || past) {
				wrong[name(shows)+" read "+name(found)] = true
			}
		}
	}
	if len(wrong) > 0 {
		some := slices.Sorted(maps.Keys(wrong))
		r.t.Errorf("%s: %d misread: %s", where, len(some), strings.Join(some[:min(len(some), 6)], ", "))
	}
}

// TestVoiceOverTouchesHome touches Home on iPads, whose shelves scrolled behind the
// sidebar beside the page, and under the side panel.
func TestVoiceOverTouchesHome(t *testing.T) {
	for _, size := range [][2]int{{1180, 820}, {1366, 1024}} {
		asDevice(t, "ios", size[0], size[1])
		s := newTestShell(t)
		// More than the sidebar shows: the rest lies behind the player bar.
		for i := range 40 {
			if _, err := s.svc.Collection.CreatePlaylist(fmt.Sprint("Mix ", i), "", nil); err != nil {
				t.Fatal(err)
			}
		}
		tt := testerOf(t, s, size[0], size[1])
		homeShelves(s, 4, 12)
		show(s, tt, "/")
		for _, panel := range []string{"", "queue"} {
			s.showPanel(panel)
			drain(s)
			settle(tt)
			r := voiceOverWith(t, s, tt)
			s.pageScrolled().ScrollTo(0, 500)
			for _, x := range []float32{0, 285, 592} {
				for _, room := range s.read.rooms {
					if room.across {
						room.scroll.ScrollTo(x, 0)
					}
				}
				drain(s)
				settle(tt)
				r.touches(fmt.Sprintf("%v, panel %q, shelves at %v", size, panel, x), false, size[0], size[1])
			}
		}
	}
}

// TestVoiceOverTouchesMenus touches the options of selects and the player's menus,
// which lie over the player bar, the tabs and the page.
func TestVoiceOverTouchesMenus(t *testing.T) {
	for _, size := range [][2]int{{402, 874}, {1180, 820}, {1366, 1024}} {
		asDevice(t, "ios", size[0], size[1])
		s := newTestShell(t)
		// The times of bedtime, longer than its select.
		st := s.svc.Preferences.Get()
		st.SleepTimer.Bedtime = true
		if _, err := s.svc.Preferences.Set(st); err != nil {
			t.Fatal(err)
		}
		pullAlbum(s, 60)
		tt := testerOf(t, s, size[0], size[1])
		s.p.PlayTracks(testTracks, 0)
		s.settle(t, func(st player.State) bool { return st.Playing })
		r := voiceOverWith(t, s, tt)
		n := 0
		for _, path := range []string{"/settings/playback", "/settings/appearance"} {
			show(s, tt, path)
			settle(tt)
			var selects []string
			for _, a := range tt.AccessAll() {
				if a.Role == ui.RolePopUpButton && !a.Disabled {
					selects = append(selects, a.Name)
				}
			}
			for _, name := range selects {
				clickRole(t, s, tt, ui.RolePopUpButton, name)
				settle(tt)
				r.touches(fmt.Sprintf("%v, %s, %s", size, path, name), true, size[0], size[1])
				tt.Key(0, ui.KeyEscape)
				drain(s)
				settle(tt)
				n++
			}
		}
		if n < 4 {
			t.Errorf("%v: only %d selects", size, n)
		}
		if size[0] > 1000 {
			show(s, tt, "/album/al-x")
			s.showPanel("queue")
			drain(s)
			settle(tt)
			openSpeedMenu(t, s, tt, 1, "speed of songs")
			settle(tt)
			r.touches("the speed's menu", true, size[0], size[1])
			tt.Key(0, ui.KeyEscape)
			drain(s)
			settle(tt)
			// The button shows for sure while the timer runs.
			s.p.StartSleep(player.SleepTimer{Mode: player.SleepMinutes, N: 50})
			s.settle(t, func(st player.State) bool { return st.Sleep != nil })
			settle(tt)
			click(t, s, tt, sleepLabel(tt))
			settle(tt)
			r.touches("the sleep timer's menu", true, size[0], size[1])
		}
	}
}

// TestVoiceOverTouchesSleepTimer touches the sleep timer's menu on a phone on its
// side, which is too low for it: its rows scroll.
func TestVoiceOverTouchesSleepTimer(t *testing.T) {
	asDevice(t, "ios", 844, 390)
	s := newTestShell(t)
	tt := testerOf(t, s, 844, 390)
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	r := voiceOverWith(t, s, tt)
	s.p.StartSleep(player.SleepTimer{Mode: player.SleepMinutes, N: 50})
	s.settle(t, func(st player.State) bool { return st.Sleep != nil })
	s.openNowSheet()
	drain(s)
	settle(tt)
	click(t, s, tt, sleepLabel(tt))
	settle(tt)
	r.touches("the sleep timer's menu", true, 844, 390)
}

// TestVoiceOverTouchesSuggestions touches what the search box suggests on a small
// phone, which lies over the player bar and the tabs.
func TestVoiceOverTouchesSuggestions(t *testing.T) {
	asDevice(t, "ios", 390, 560)
	s := newTestShell(t)
	var found media.Suggestions
	for i := range 12 {
		found.Searches = append(found.Searches, fmt.Sprint("daft words ", i))
		found.Items = append(found.Items, media.Item{Kind: media.ItemArtist, Artist: &media.Artist{ID: fmt.Sprint("yt:UC", i), Source: media.SourceYouTube, Name: fmt.Sprint("Daft ", i)}})
	}
	s.loads["suggest:daft"] = &loaded[media.Suggestions]{done: true, value: found}
	tt := testerOf(t, s, 390, 560)
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	r := voiceOverWith(t, s, tt)
	show(s, tt, "/search")
	click(t, s, tt, "Search")
	tt.Type("daft")
	settle(tt)
	r.touches("the suggestions", true, 390, 560)
}

// TestVoiceOverTouchesLinkBesideList touches the headphones' dialog, whose credit
// under the list is a text with a link, and goes to that link: nothing scrolls it,
// as MyGo tells of all links in texts, and the list stays.
func TestVoiceOverTouchesLinkBesideList(t *testing.T) {
	for _, size := range [][2]int{{402, 874}, {1180, 820}} {
		asDevice(t, "ios", size[0], size[1])
		var index strings.Builder
		for i := range 60 {
			fmt.Fprintf(&index, "- [Model %02d](./Lab/in-ear/Model%%20%02d) by Lab\n", i, i)
		}
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(index.String())) }))
		t.Cleanup(srv.Close)
		s := newTestShellOf(t, func(o *app.Options) { o.AutoEqURL = srv.URL + "/results/" })
		tt := testerOf(t, s, size[0], size[1])
		show(s, tt, "/settings/playback")
		click(t, s, tt, "Choose…")
		until(t, s, tt, "the list", func() bool { return tt.HasText("Model 01") })
		settle(tt)
		r := voiceOverWith(t, s, tt)
		r.touches(fmt.Sprintf("%v, the headphones", size), true, size[0], size[1])
		link, ok := tt.AccessByRole(ui.RoleLink, "AutoEq")
		if !ok {
			t.Fatalf("%v: no link: %q", size, tt.Texts())
		}
		r.goTo(link)
		for _, room := range s.read.rooms {
			if y := room.scroll.Y(); room.over && y != 0 {
				t.Errorf("%v: at the link, the list went to %v", size, y)
			}
		}
	}
}

// TestVoiceOverReachesTileUnderPanel goes from a page further down to the last tile
// of a shelf that goes on under an iPad's open side panel: the shelf brings it out,
// and the panel's queue stays.
func TestVoiceOverReachesTileUnderPanel(t *testing.T) {
	asDevice(t, "ios", 1180, 820)
	var songs []media.Track
	for i := range 30 {
		songs = append(songs, testTrack(fmt.Sprintf("yt:q%02d", i), fmt.Sprintf("Song %02d", i), "Someone", "Album", media.SourceYouTube))
	}
	s := newTestShellWith(t, nil, func(a *app.App) player.Services { return testPlayer{a: a} }, player.Saved{Tracks: songs})
	tt := testerOf(t, s, 1180, 820)
	homeShelves(s, 4, 5)
	show(s, tt, "/")
	s.showPanel("queue")
	drain(s)
	settle(tt)
	// As far as the queue could go to where the tile is.
	s.pageScrolled().ScrollTo(0, 300)
	drain(s)
	settle(tt)
	r := voiceOverWith(t, s, tt)
	i := slices.IndexFunc(r.shown(), func(a ui.AccessInfo) bool { return a.Role == ui.RoleButton && strings.Contains(a.Name, "Album 0-4") })
	if i < 0 {
		t.Fatalf("no tile: %q", tt.Texts())
	}
	r.goTo(r.shown()[i])
	if a, ok := r.whole(); !ok {
		t.Errorf("of %q shows %v of %v", a.Name, a.Bounds, a.UnclippedBounds)
	}
	for _, room := range s.read.rooms {
		if !room.across && !room.page() && room.scroll.Y() != 0 {
			t.Errorf("the queue went to %v", room.scroll.Y())
		}
	}
}
