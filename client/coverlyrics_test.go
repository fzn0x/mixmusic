package main

import (
	"encoding/binary"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	fontfiles "github.com/fzn0x/mixmusic/fonts"
	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// harbour are synced lyrics, a long line among them.
var harbour = lyrics.Lyrics{Synced: true, Lines: []lyrics.Line{
	{TimeMs: 1000, Text: "Waiting for the lights to change"},
	{TimeMs: 5000, Text: "The harbour hums below the hill"},
	{TimeMs: 10000, Text: "And every window that we ever left alight is still burning somewhere"},
	{TimeMs: 20000, Text: "Home again"},
}}

// coverSheet opens the now playing sheet of a phone w by h, over a song
// titled title with the lyrics ly.
func coverSheet(t *testing.T, w, h int, title string, ly lyrics.Lyrics) (*shell, *ui.Tester) {
	t.Helper()
	tr := testTracks[0]
	tr.Title = title
	s := newTestShellWith(t, nil, func(a *app.App) player.Services { return testPlayer{a: a} }, player.Saved{Tracks: []media.Track{tr, testTracks[1]}})
	s.loads[lyricsKey(tr)] = &loaded[lyrics.Lyrics]{done: true, value: ly}
	tt := testerOf(t, s, w, h)
	tt.SetInsets(24, 0, 48, 0)
	show(s, tt, "/")
	s.openNowSheet()
	drain(s)
	settle(tt)
	return s, tt
}

// sungAtTime has the song at at.
func sungAtTime(t *testing.T, s *shell, tt *ui.Tester, at time.Duration) {
	t.Helper()
	s.p.Seek(at)
	s.settle(t, func(st player.State) bool { return st.Position >= at })
	settle(tt)
}

// TestCoverLyrics shows on a phone's now playing sheet the line sung and
// the next one, between the cover and the title, without moving what is
// around them as the lines change, and opens the lyrics at a tap (#1236).
func TestCoverLyrics(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	for _, c := range []struct {
		w, h  int
		title string
	}{
		{390, 844, "Low Tide"},
		{360, 780, "Low Tide"},
		{360, 780, "Low Tide and the long night after it, live at the harbour"},
	} {
		s, tt := coverSheet(t, c.w, c.h, c.title, harbour)
		find := func(text string) ui.Rect {
			t.Helper()
			r, ok := tt.Find(text)
			if !ok {
				t.Fatalf("%v: no %q: %q", c, text, tt.Texts())
			}
			return r
		}
		var was ui.Rect
		for i, line := range harbour.Lines[:3] {
			sungAtTime(t, s, tt, ms(line.TimeMs)+time.Second)
			sung, next, title := find(line.Text), find(harbour.Lines[i+1].Text), find(c.title)
			if sung.Y+sung.H > next.Y+0.5 || next.Y+next.H > title.Y {
				t.Errorf("%v: %q at %v, the next line at %v, the title at %v", c, line.Text, sung, next, title)
			}
			if i > 0 && title != was {
				t.Errorf("%v: the title moved from %v to %v with the lyrics", c, was, title)
			}
			was = title
		}
		// The page never scrolls for them.
		if r := find(locales.LyricsFullScreen()); r.Y+r.H > float32(c.h)-48 {
			t.Errorf("%v: the last buttons are at %v, out of view", c, r)
		}
		// A screen reader hears the line sung on the button.
		if a, ok := tt.AccessByRole(ui.RoleButton, s.lyricsTitle()); !ok || !strings.Contains(a.Description, harbour.Lines[2].Text) {
			t.Errorf("%v: the lyrics' button is told as %+v", c, a)
		}
		tapOn(t, s, tt, harbour.Lines[2].Text)
		settle(tt)
		if got := s.phone.pageSig().Peek(); got != sheetLyrics {
			t.Errorf("%v: a tap opens the sheet's page %d", c, got)
		}
	}
}

// TestCoverLyricsHidden leaves the lyrics out under the cover where a
// screen is too short for them, for lyrics that aren't synced, and once
// the user turns them off, which leaves the sheet as it is without them.
func TestCoverLyricsHidden(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	plain := harbour
	plain.Synced = false
	const line, title = "The harbour hums below the hill", "Low Tide"
	shows := func(s *shell, tt *ui.Tester) bool {
		t.Helper()
		sungAtTime(t, s, tt, 6*time.Second)
		// The lyrics' own page is beside the one shown.
		r, ok := tt.Find(line)
		return ok && r.X < 360
	}
	if s, tt := coverSheet(t, 360, 600, title, harbour); shows(s, tt) {
		t.Error("they show on a short screen")
	}
	s, tt := coverSheet(t, 360, 780, title, plain)
	if shows(s, tt) {
		t.Error("they show though they aren't synced")
	}
	without := tt.Image()
	s, tt = coverSheet(t, 360, 780, title, harbour)
	if !shows(s, tt) {
		t.Fatalf("they don't show: %q", tt.Texts())
	}
	s.setPref(func(st *settings.Settings) { st.LyricsPlain = true })
	drain(s)
	settle(tt)
	if shows(s, tt) {
		t.Error("they show though the lyrics show as plain text")
	}
	s.setPref(func(st *settings.Settings) { st.LyricsPlain, st.CoverLyrics = false, false })
	drain(s)
	settle(tt)
	if shows(s, tt) {
		t.Error("they show though turned off")
	}
	// Down to the title: under it, play follows the player's own time.
	at, ok := tt.Find(title)
	if !ok {
		t.Fatalf("no title: %q", tt.Texts())
	}
	got, box := tt.Image(), without.Bounds()
	for y := range int(at.Y + at.H) {
		for x := range box.Dx() {
			if got.At(x, y) != without.At(x, y) {
				t.Fatalf("turned off, the sheet differs at %d, %d from one without lyrics", x, y)
			}
		}
	}
}

// TestCoverLyricsFit gives the lyrics the room there is, then some of the
// cover's, and none where that isn't enough; what it gave gives the same
// again, for a cover and for a video's lower picture, wherever the sizes
// are rounded, and whatever the song before it had.
func TestCoverLyricsFit(t *testing.T) {
	const tall, side = 76, 300
	for _, shape := range []float32{1, 9.0 / 16} {
		for room := float32(150); room <= 420; room += 0.7 {
			// Nothing measured before it.
			r := coverLyricsRoom{bare: -1}.fit(room, side, shape, tall)
			// What the cover would have to give up.
			short := (tall + shape*side - room) / shape
			if r.show != (short <= coverLyricsCut+qualitySlotTall/shape) || r.show && (r.cut < short || r.cut > max(short, 0)+4) {
				t.Fatalf("a room of %v, shape %v: %+v, %v short", room, shape, r, short)
			}
			// With no lyrics, it gives up no more than the badge's row takes.
			if alone, badge := side-room/shape, qualitySlotTall/shape; r.bare < min(alone, badge) || r.bare > max(min(alone+4, badge), 0) {
				t.Fatalf("a room of %v, shape %v: %+v, %v short with no lyrics", room, shape, r, alone)
			}
			for _, rounded := range []float32{-0.5, 0, 0.5} {
				if again := r.fit(room+rounded, side, shape, tall); r.show && again != r {
					t.Errorf("a room of %v%+v, shape %v: %+v, then %+v", room, rounded, shape, r, again)
				}
			}
			for _, before := range []coverLyricsRoom{{show: true}, {show: true, cut: 28}, {show: true, cut: 56}} {
				if after := before.fit(room, side, shape, tall); after.show != r.show && short < coverLyricsCut-1 {
					t.Errorf("a room of %v, shape %v: %+v after %+v, %+v at first", room, shape, after, before, r)
				}
			}
		}
	}
	if r := (coverLyricsRoom{}).fit(150, 130, 1, 40); r.show {
		t.Errorf("a cover of 130 gives up %v", r.cut)
	}
}

// TestCoverLyricsSettle has what the cover gives up settle, in a page of every
// height, for a cover and for lower pictures, as each layout measures the last
// one's sizes in whole pixels: the picture's shape too, which that rounds.
func TestCoverLyricsSettle(t *testing.T) {
	const side = 300
	round := func(v float32) float32 { return float32(math.Round(float64(v))) }
	for _, shape := range []float32{1, 3.0 / 4, 9.0 / 16, 0.42} {
		for _, tall := range []float32{0, 68, 76.4} {
			for room := float32(60); room <= 480; room += 0.25 {
				for _, start := range []coverLyricsRoom{{show: true}, {}, {show: true, cut: 56, bare: 36}} {
					r, seen := start, []coverLyricsRoom{}
					for range 16 {
						cut := r.bare
						if r.show {
							cut = r.cut
						}
						long := max(side-cut, coverLyricsLeast)
						high := round(long * shape)
						// The room around it is rounded as well, by where it ends.
						around := room + (round(high/3) - high/3)
						r = r.fit(around, side, high/long, tall)
						seen = append(seen, r)
					}
					if a, b := seen[14], seen[15]; a != b {
						t.Fatalf("a room of %v, shape %v, lyrics %v high, from %+v: it goes on between %+v and %+v", room, shape, tall, start, a, b)
					}
				}
			}
		}
	}
}

// TestCoverLyricsNextSong shows the lyrics of the next song too, which come
// after it starts, and keeps their room while they do, so that the title
// stays where it was; and gives it back to a song that has none.
func TestCoverLyricsNextSong(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	holdLoads(t)
	const line = "The harbour hums below the hill"
	for _, h := range []int{760, 844} {
		s, tt := coverSheet(t, 360, h, "Low Tide", harbour)
		sungAtTime(t, s, tt, 6*time.Second)
		place := func(title string) ui.Rect {
			t.Helper()
			r, ok := tt.Find(title)
			if !ok {
				t.Fatalf("%d high: no %q: %q", h, title, tt.Texts())
			}
			return r
		}
		// The cover has no picture here: as wide as its one color goes.
		cover := func() int {
			img, wide := tt.Image(), 1
			for _, way := range []int{-1, 1} {
				for x := 180 + way; img.At(x, 220) == img.At(180, 220); x += way {
					wide++
				}
			}
			return wide
		}
		was, wide := place("Low Tide"), cover()
		next := testTracks[1]
		delete(s.loads, lyricsKey(next))
		s.p.Next()
		s.settle(t, func(st player.State) bool { c, _ := st.Current(); return c.Track.ID == next.ID })
		drain(s)
		settle(tt)
		if got := place(next.Title); got.Y != was.Y || cover() != wide {
			t.Errorf("%d high: while the next song's lyrics come, its title is at %v, not at %v, and its cover %v wide, not %v", h, got.Y, was.Y, cover(), wide)
		}
		s.loads[lyricsKey(next)] = &loaded[lyrics.Lyrics]{done: true, value: harbour}
		s.loadsChanged()
		sungAtTime(t, s, tt, 6*time.Second)
		if r, ok := tt.Find(line); !ok || r.X >= 360 || place(next.Title).Y != was.Y || cover() != wide {
			t.Errorf("%d high: the next song's lyrics, come late, are at %v, %v, its title at %v, not at %v", h, r, ok, place(next.Title).Y, was.Y)
		}
		s.loads[lyricsKey(next)] = &loaded[lyrics.Lyrics]{done: true}
		s.loadsChanged()
		drain(s)
		settle(tt)
		if h == 760 && cover() <= wide {
			t.Errorf("a song with no lyrics leaves the cover %v wide", cover())
		}
	}
}

// TestCoverLyricsVideo keeps the sheet as it is once it settled, over a
// music video, whose picture gives up less of its height than of its width.
func TestCoverLyricsVideo(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s, tt, _ := coverVideo(t, 620, false)
	sungAtTime(t, s, tt, 6*time.Second)
	shows := func() bool {
		// The lyrics' own page is beside the one shown.
		r, ok := tt.Find(harbour.Lines[1].Text)
		return ok && r.X < 360
	}
	with, without := 0, 0
	for h := float32(440); h <= 640; h += 2 {
		tt.Resize(360, h)
		settle(tt)
		was := shows()
		if was {
			with++
		} else {
			without++
		}
		for range 6 {
			tt.Frame()
			if shows() != was {
				t.Errorf("%v high: settled, the lyrics come and go", h)
				break
			}
		}
	}
	if with == 0 || without == 0 {
		t.Errorf("the lyrics show at %d heights, and not at %d", with, without)
	}
}

// TestCoverLyricsVideoHeld shows the lyrics under the picture of a music
// video while it holds still, as with Reduced motion, for they show over it
// only as it plays, and leaves them to it from then on.
func TestCoverLyricsVideoHeld(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s, tt, track := coverVideo(t, 860, true)
	sungAtTime(t, s, tt, 6*time.Second)
	shows := func() bool {
		settle(tt)
		// The lyrics' own page is beside the one shown.
		r, ok := tt.Find(harbour.Lines[1].Text)
		return ok && r.X < 360
	}
	if shows() {
		t.Error("they show though the video that plays shows them")
	}
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	if !shows() {
		t.Error("they don't show under a video held still")
	}
	s.update(func() {
		s.video.played = map[string]bool{track.ID: true}
		s.video.changed()
	})
	drain(s)
	if shows() {
		t.Error("they stay once the user has the video play")
	}
}

// coverVideo opens the now playing sheet of a phone 360 by h, over a music
// video with synced lyrics, which show on its picture with over.
func coverVideo(t *testing.T, h int, over bool) (*shell, *ui.Tester, media.Track) {
	t.Helper()
	holdLoads(t)
	track := musicVideo()
	s := newTestShell(t)
	set := s.svc.Preferences.Get()
	set.MusicVideos, set.MusicVideoLyrics = true, over
	if _, err := s.svc.Preferences.Set(set); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	page := newFakePage()
	s.video.view = (*mygo.WebView)(nil)
	s.video.families = []string{"vp9", "avc1"}
	s.video.link = newVideoLink(page.call, func() time.Duration { return 0 }, func(st videoStatus) {
		s.update(func() { s.videoTold(st) })
	})
	t.Cleanup(s.video.link.close)
	s.loads[lyricsKey(track)] = &loaded[lyrics.Lyrics]{done: true, value: harbour}
	s.p.PlayTracks([]media.Track{track}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing && st.Source != nil })
	tt := testerOf(t, s, 360, h)
	tt.SetInsets(24, 0, 48, 0)
	show(s, tt, "/")
	s.openNowSheet()
	drain(s)
	settle(tt)
	return s, tt, track
}

// TestCoverLyricsTallScript cuts a long line sung at the end of a row, in a
// script whose rows are taller than the room for two of them, lit whole or
// word by word.
func TestCoverLyricsTallScript(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	const tall, tallest = "MixMusic Test Tall", "MixMusic Test Tallest"
	for name, scale := range map[string]float64{tall: 1.4, tallest: 1.9} {
		if err := ui.RegisterFont(tallerFont(t, fontfiles.SelawikRegular, scale), name); err != nil {
			t.Fatal(err)
		}
	}
	long := harbour.Lines[2]
	timed := harbour
	timed.Lines = slices.Clone(harbour.Lines)
	for i, w := range strings.Fields(long.Text) {
		at := long.TimeMs + i*300
		timed.Lines[2].Words = append(timed.Lines[2].Words, lyrics.Word{Text: w, StartMs: at, EndMs: at + 300})
	}
	for _, c := range []struct {
		name       string
		text, face string
		ly         lyrics.Lyrics
		rows       float32
	}{
		{"lit whole", "", "", harbour, 2},
		{"word by word", "", "", timed, 2},
		{"tall, lit whole", tall, "", harbour, 1},
		{"tall, word by word", tall, "", timed, 1},
		{"in the lyrics' tall face", "", tall, harbour, 1},
		{"in the lyrics' tallest face, without room for the next", "", tallest, harbour, 0},
	} {
		s, tt := coverSheet(t, 360, 1000, "Low Tide", c.ly)
		s.setPref(func(st *settings.Settings) { st.TextFont, st.LyricsFont = c.text, c.face })
		s.restyle()
		drain(s)
		settle(tt)
		sungAtTime(t, s, tt, ms(long.TimeMs)+time.Second)
		size, _ := s.coverLyricsSizes()
		row := ui.ShapeText("Home", style.Of(style.Font(s.lk.lyricsFace()), style.FontSize(size)), 0).Height
		sung, ok := tt.Find(long.Text)
		next, also := tt.Find(harbour.Lines[3].Text)
		if c.rows == 0 {
			if !ok || sung.X >= 360 || also && next.X < 360 {
				t.Errorf("%s: the lines are at %v, %v and %v, %v", c.name, sung, ok, next, also)
			}
			continue
		}
		if !ok || !also || sung.X >= 360 || next.X >= 360 {
			t.Errorf("%s: the lines are at %v, %v and %v, %v", c.name, sung, ok, next, also)
			continue
		}
		if got := (next.Y - 4 - sung.Y) / row; math.Abs(float64(got-c.rows)) > 0.05 {
			t.Errorf("%s: %v rows of the line sung show, want %v", c.name, got, c.rows)
		}
	}
}

// tallerFont is the TrueType font data with rows scale times as tall.
func tallerFont(t *testing.T, data []byte, scale float64) []byte {
	t.Helper()
	be, b := binary.BigEndian, slices.Clone(data)
	for i := range int(be.Uint16(b[4:])) {
		rec := b[12+16*i:]
		table := b[be.Uint32(rec[8:]):]
		var at []int
		switch string(rec[:4]) {
		case "hhea": // The ascender, the descender and the line gap.
			at = []int{4, 6, 8}
		case "OS/2": // The typographic ones, then usWinAscent and usWinDescent.
			at = []int{68, 70, 72, 74, 76}
		}
		for _, o := range at {
			be.PutUint16(table[o:], uint16(int16(float64(int16(be.Uint16(table[o:])))*scale)))
		}
	}
	return b
}

// TestCoverLyricsCredit credits the source and who gave the lyrics, with
// their links, for the song's first seconds, in place of the next line.
func TestCoverLyricsCredit(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	ly := harbour
	ly.Source, ly.SourceURL, ly.By, ly.ByURL = "unison", "https://unison.betterlyrics.org/1", "Marlow", "https://unison.betterlyrics.org/u/1"
	s, tt := coverSheet(t, 360, 780, "Low Tide", ly)
	at := func(text string) (ui.Rect, bool) {
		r, ok := tt.Find(text)
		return r, ok && r.X >= 0 && r.X < 360
	}
	sungAtTime(t, s, tt, 2*time.Second)
	title, _ := at("Low Tide")
	if r, ok := at("Marlow"); !ok || r.Y+r.H > title.Y {
		t.Errorf("no credit over the title: %v, %v: %q", r, ok, tt.Texts())
	}
	if _, ok := at(harbour.Lines[1].Text); ok {
		t.Error("the next line shows beside the credit")
	}
	sungAtTime(t, s, tt, 7*time.Second)
	if r, ok := at("Marlow"); ok {
		t.Errorf("the credit stays, at %v", r)
	}
	if now, _ := at("Low Tide"); now != title {
		t.Errorf("the title moved from %v to %v with the credit", title, now)
	}
}
