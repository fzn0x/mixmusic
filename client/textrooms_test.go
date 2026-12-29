package main

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// stacked fails the test where one of texts, from the top down, starts over the
// one before it, or doesn't show.
func stacked(t *testing.T, tt *ui.Tester, texts ...string) {
	t.Helper()
	var was ui.Rect
	for i, text := range texts {
		r, ok := tt.Find(text)
		if !ok {
			t.Fatalf("%q doesn't show: %q", text, tt.Texts())
		}
		if i > 0 && r.Y < was.Y+was.H-1 {
			t.Errorf("%q, at %+v, is over %q, at %+v", text, r, texts[i-1], was)
		}
		was = r
	}
}

// TestLargeTextEpisodes leaves the titles of a podcast's episodes the room of
// their length on a phone, and their place under a pointer, which has the
// queue's button take the length's (#1614).
func TestLargeTextEpisodes(t *testing.T) {
	registerFonts()
	const title = "Sleep and the brain"
	open := func(t *testing.T, w int, scale float64) (*shell, *ui.Tester) {
		s := newPodcastShell(t)
		s.setPref(func(st *settings.Settings) { st.Layout = settings.LayoutBlend })
		atTextSize(t, s, scale)
		s.loads["podcast:"+testShow.ID] = &loaded[media.Podcast]{done: true, value: testShow}
		tt := testerOf(t, s, w, 1800)
		show(s, tt, podcastPath(testShow.ID))
		settle(tt)
		return s, tt
	}
	for _, w := range []int{320, 390} {
		t.Run(fmt.Sprint("phone ", w), func(t *testing.T) {
			asDevice(t, "android", w, 1800)
			var usual float32
			for _, scale := range []float64{1, 1.3, settings.MaxFontScale} {
				_, tt := open(t, w, scale)
				r, ok := tt.Find(title)
				if scale == 1 {
					usual = r.W
				}
				if !ok || r.W < usual-1 {
					t.Errorf("text %v: the title has %v to show in, and %v at the usual size", scale, r.W, usual)
				}
				if length := slices.Contains(tt.Texts(), "2:18:00"); length != (scale <= 1.3) {
					t.Errorf("text %v: the row tells the length: %v", scale, length)
				}
			}
		})
	}
	for _, scale := range []float64{1, 1.15, 1.3, settings.MaxFontScale} {
		s, tt := open(t, 1280, scale)
		was, ok := tt.Find(title)
		hoverRow(t, s, tt, title)
		if _, shows := tt.Find(queueAdd(title)); !shows {
			t.Fatal("the row under the pointer has no queue button")
		}
		if now, _ := tt.Find(title); !ok || now != was {
			t.Errorf("text %v: under the pointer the title goes from %+v to %+v", scale, was, now)
		}
	}
}

// TestLargeTextListsApart keeps the lines of waiting downloads and of hidden
// playlists apart, in rows as tall as both, and the hidden one's name whole
// beside its button.
func TestLargeTextListsApart(t *testing.T) {
	registerFonts()
	for _, w := range []int{320, 1280} {
		for _, scale := range []float64{1, 1.5, settings.MaxFontScale} {
			t.Run(fmt.Sprintf("%d at %v", w, scale), func(t *testing.T) {
				if w == 320 {
					asDevice(t, "android", w, 1800)
				}
				s, _ := newKeptShell(t, keptTracks...)
				atTextSize(t, s, scale)
				s.svc.Downloads.Add(testTracks[:3])
				tt := testerOf(t, s, w, 1800)
				show(s, tt, "/library/downloads")
				settle(tt)
				var lines []string
				for _, tr := range testTracks[:3] {
					lines = append(lines, tr.Title, names(tr.Artists))
				}
				stacked(t, tt, lines...)
				// The status leaves the title half of a phone.
				if r, _ := tt.Find(testTracks[0].Title); r.W < 140 && scale > 1.3 {
					t.Errorf("a waiting song's title has %v to show in", r.W)
				}

				youtubeLibraryOf(s, ownPlaylist, savedPlaylist)
				if err := s.svc.Collection.SetHidden(playlistMark(savedPlaylist), true); err != nil {
					t.Fatal(err)
				}
				show(s, tt, "/library/youtube")
				reveal(tt, locales.LibraryShowAgainTitle(savedPlaylist.Title))
				settle(tt)
				name, ok := tt.Find(savedPlaylist.Title)
				again, ok2 := tt.Find(locales.LibraryShowAgainTitle(savedPlaylist.Title))
				words := ui.ShapeText(savedPlaylist.Title, style.Of(style.Font(s.lk.body), style.FontSize(s.lk.bodySize())), 0)
				if !ok || !ok2 || name.W < words.Width-0.5 {
					t.Errorf("the hidden playlist's name has %v of the %v it needs, beside a button at %+v", name.W, words.Width, again)
				}
				if under := again.Y > name.Y+name.H; under != (scale == settings.MaxFontScale || w == 320 && scale > 1) {
					t.Errorf("the button at %+v is under the name at %+v: %v", again, name, under)
				}
			})
		}
	}
}

// TestLargeTextMiniCard shows the line sung whole on the mini player's card,
// with the lyrics' credit for its first seconds, which has the line's place to
// itself where both are too large for it, and leaves the line out where a low
// card has no room for it but the window's buttons'.
func TestLargeTextMiniCard(t *testing.T) {
	registerFonts()
	// The line is over two rows.
	const credit, sung = "lyrics from Unison · submitted by Harbour Keeper", "Lanterns drifting home to the harbour"
	for _, c := range []struct {
		w, h  int
		scale float64
		sung  bool
	}{{280, 436, 1, true}, {280, 436, 1.3, true}, {280, 436, settings.MaxFontScale, true}, {280, 280, settings.MaxFontScale, true}, {200, 200, 1, true}, {200, 200, 1.15, true}, {200, 200, settings.MaxFontScale, false}, {184, 192, 1.05, true}} {
		t.Run(fmt.Sprintf("%dx%d at %v", c.w, c.h, c.scale), func(t *testing.T) {
			s := miniShell(t, nil)
			ly := s.loads["lyrics:"+testTracks[0].ID].(*loaded[lyrics.Lyrics])
			ly.value.Lines = []lyrics.Line{{TimeMs: 1000, Text: sung}, {TimeMs: 60000, Text: "Quiet harbour"}}
			s.setPref(func(st *settings.Settings) { st.MiniShape = settings.MiniCard })
			atTextSize(t, s, c.scale)
			tt, _ := miniAt(t, s, 100, 100, c.w, c.h)
			at := func(d time.Duration) {
				s.p.Time(d, 200*time.Second)
				s.settle(t, func(st player.State) bool { return st.Position == d })
				tt.Frame()
			}
			at(2500 * time.Millisecond)
			open, _ := tt.Find(locales.MiniRowOpen())
			title, _ := tt.Find(testTracks[0].Title)
			pause, _ := tt.Find(locales.PlayerPause())
			if open.Y < 0 || open.Y+open.H > title.Y {
				t.Errorf("the window's buttons, at %+v, aren't over the title, at %+v", open, title)
			}
			if pause.Y+pause.H > float32(c.h)-6 {
				t.Errorf("the transport, at %+v, is over the progress", pause)
			}
			large := c.scale > 1.3
			if shows := tt.HasText(sung); shows != (c.sung && !large) {
				t.Errorf("the card shows the line sung beside the credit: %v", shows)
			}
			by, ok := tt.Find(credit)
			whole := s.miniCreditSize()
			if large {
				whole = ui.ShapeText(credit, style.Of(style.Font(s.lk.body), style.FontSize(whole)), by.W).Height
			}
			if ok != c.sung || c.scale > 1 && ok && by.Y+whole > pause.Y {
				t.Errorf("the lyrics' credit, at %+v, isn't whole over the transport, at %+v", by, pause)
			}
			at(8 * time.Second)
			if shows := tt.HasText(sung); shows != c.sung {
				t.Errorf("the card shows the line sung: %v", shows)
			}
			if !c.sung {
				return
			}
			if line, _ := tt.Find(sung); tt.HasText(credit) || line.Y < title.Y+title.H-1 || line.Y+line.H > pause.Y {
				t.Errorf("the line sung, at %+v, doesn't show whole between the title, at %+v, and the transport, at %+v", line, title, pause)
			}
		})
	}
}

// TestLargeTextMiniStrip leaves the title the room it has in the mini player's
// strip at the usual size, or nearly, with the artists' for the largest text.
func TestLargeTextMiniStrip(t *testing.T) {
	registerFonts()
	var usual float32
	for _, scale := range []float64{1, 1.3, 1.6, settings.MaxFontScale} {
		s := miniShell(t, nil)
		s.setPref(func(st *settings.Settings) { st.MiniShape = settings.MiniStrip })
		atTextSize(t, s, scale)
		tt, _ := miniAt(t, s, 100, 100, 360, miniStripHeight)
		title, ok := tt.Find(testTracks[0].Title)
		if scale == 1 {
			usual = title.W
		}
		if !ok || title.W < 0.9*usual || title.Y < 0 || title.Y+title.H > miniStripHeight {
			t.Errorf("text %v: the title is at %+v, and %v wide at the usual size", scale, title, usual)
		}
	}
}

// TestLargeTextMiniBar keeps the words of the mini player's bar in it and its
// transport over the progress, at the least height too, and the time over the
// pointer in its box.
func TestLargeTextMiniBar(t *testing.T) {
	registerFonts()
	for _, h := range []int{miniMinHeight, miniHeight, miniBarMaxHeight} {
		for _, scale := range []float64{1, 1.3, 1.6, settings.MaxFontScale} {
			t.Run(fmt.Sprintf("%d high at %v", h, scale), func(t *testing.T) {
				s := miniShell(t, nil)
				atTextSize(t, s, scale)
				tt, _ := miniAt(t, s, 100, 100, miniWidth, h)
				s.p.Time(0, 200*time.Second)
				s.settle(t, func(st player.State) bool { return st.Duration == 200*time.Second })
				tt.Frame()
				title, _ := tt.Find(testTracks[0].Title)
				by, _ := tt.Find(testTracks[0].Artists[0].Name)
				pause, _ := tt.Find(locales.PlayerPause())
				if title.Y < 0 || by.Y < title.Y+title.H-1 || pause.Y < by.Y+by.H-1 || pause.Y+pause.H > float32(h)-8 {
					t.Errorf("the title at %+v, the artist at %+v and the transport at %+v don't fit", title, by, pause)
				}
				if h == miniBarMaxHeight && by.H < s.lk.smallSize()*1.2 {
					t.Errorf("a bar with the room shows its text %v tall", by.H)
				}
				seek, _ := tt.Find(locales.PlayerSeek())
				tt.MoveTo(pt(seek.X+seek.W/2, seek.Y+seek.H/2))
				settle(tt)
				if tip, ok := tt.Find(clock(100 * time.Second)); !ok || tip.Y+tip.H > seek.Y || tip.H > s.lk.tall(20, s.lk.captionSize()) {
					t.Errorf("the time, at %+v, isn't in its box over the progress, at %+v", tip, seek)
				}
			})
		}
	}
}

// TestLargeTextWholeWords shows words whole that a usual size has the room for:
// the phone bar's while nothing plays, and a mood's over two lines.
func TestLargeTextWholeWords(t *testing.T) {
	registerFonts()
	t.Run("the phone's bar", func(t *testing.T) {
		asDevice(t, "android", 320, 640)
		s := newTestShell(t)
		atTextSize(t, s, settings.MaxFontScale)
		tt := testerOf(t, s, 320, 640)
		show(s, tt, "/library")
		words := s.lk.words(locales.PlayerPickSomething())
		r, ok := tt.Find(words)
		if need := ui.ShapeText(words, style.Of(style.Font(s.lk.body), style.FontSize(s.lk.smallSize())), r.W-16).Height; !ok || r.H < need-1 {
			t.Errorf("the bar's words are %v tall of %v", r.H, need)
		}
	})
	t.Run("a mood", func(t *testing.T) {
		s := newTestShell(t)
		atTextSize(t, s, settings.MaxFontScale)
		tt := newTester(t, s, func() {
			s.moodGrid("moods", 0, func() { s.moodTile("mood", 0, "Rhythm and blues", "a mood", func() {}) })
		}, 1600, 400)
		tt.Frame()
		tile, _ := tt.Find("a mood")
		words, ok := tt.Find(s.lk.words("Rhythm and blues"))
		// The grid is wider than the window's pane: two columns show in it, and
		// four at the usual size.
		if !ok || words.Y+words.H > tile.Y+tile.H-11 || tile.W < 700 {
			t.Errorf("the mood's name, at %+v, has too little room in its tile, at %+v", words, tile)
		}
	})
}

// TestLargeTextTallFace has what holds words as tall as their lines are in a
// face the user chose whose lines are taller than the themes' (typeface.go).
func TestLargeTextTallFace(t *testing.T) {
	registerFonts()
	const tall = "MixMusic Test Taller"
	data, err := os.ReadFile("../fonts/selawk.ttf")
	if err != nil {
		t.Fatal(err)
	}
	if err := ui.RegisterFont(tallerFont(t, data, 1.4), tall); err != nil {
		t.Fatal(err)
	}
	s := newTestShell(t)
	at := func(scale float64) {
		s.setPref(func(st *settings.Settings) { st.TextFont, st.FontScale = tall, scale })
		s.restyle()
	}
	row := s.lk.row
	at(settings.MaxFontScale)
	tt := testerOf(t, s, 1280, 1000)
	show(s, tt, "/settings/appearance")
	small := s.lk.smallSize()
	line := ui.ShapeText("Home", style.Of(style.Font(s.lk.body), style.FontSize(small)), 0).Height
	// Each system reads the face's height from another of its tables.
	if line < 1.6*small {
		t.Fatalf("the face's lines are only %v tall, of text of %v", line, small)
	}
	chips := 0
	for _, a := range tt.AccessAll() {
		words := ui.ShapeText(a.Name, style.Of(style.Font(s.lk.body), style.FontSize(small)), 0).Width
		if r := a.UnclippedBounds; (a.Role == ui.RoleButton || a.Role == ui.RoleRadio) && r.W != r.H && r.W > words && r.W < words+4*small {
			if chips++; r.H < line {
				t.Errorf("%q, at %+v, is less tall than its words, %v", a.Name, r, line)
			}
		}
	}
	if chips < 5 {
		t.Errorf("only %d buttons of a line show", chips)
	}
	if need := line * (s.lk.bodySize() + small) / small; s.lk.row < need-1 {
		t.Errorf("a row of tracks is %v tall, and its lines %v", s.lk.row, need)
	}
	if at(1); s.lk.row != row {
		t.Errorf("a row is %v tall at the usual size, and was %v", s.lk.row, row)
	}
}

// TestLargeTextGlassTopBar has the Glass layout's top bar grow with its search
// box, as the others' does, and keep room under it, where the page starts.
func TestLargeTextGlassTopBar(t *testing.T) {
	registerFonts()
	for _, scale := range []float64{1, settings.MaxFontScale} {
		s := glassShell(t, "glass-dark", false)
		atTextSize(t, s, scale)
		tt := tester(t, s)
		show(s, tt, "/library/mixes")
		if !s.underBars() {
			t.Fatal("the layout isn't Glass")
		}
		// The box around the search field, and the page's title.
		var field, page ui.Rect
		ok := false
		for _, a := range tt.AccessAll() {
			switch {
			case a.Name == locales.TopbarSearch() && a.Role == ui.RoleComboBox:
				field = a.Bounds
			case strings.EqualFold(a.Name, locales.RailLibrary()) && (a.Role == ui.RoleText || a.Role == ui.RoleHeading):
				page, ok = a.Bounds, true
			}
		}
		if under := page.Y - field.Y - field.H; !ok || field.Y < 7 || under < 20 {
			t.Errorf("text %v: the search field is at %+v, and the page's title at %+v", scale, field, page)
		}
	}
}
