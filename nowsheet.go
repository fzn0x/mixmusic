package main

// The now playing sheet (#890): the player bar of the phone's layout
// opens it, full height, over the page, as the lyrics and queue buttons of
// a tablet's two panes do at their pages (#892). Its four pages, which a
// finger swipes between or its chips choose, hold the cover and the
// controls, the lyrics, the queue, and the comments (comments.go). A swipe
// down, a tap above it and back close it.

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// The sheet's pages, in their order.
const (
	sheetPlaying = iota
	sheetLyrics
	sheetQueue
	sheetComments
	sheetPages
)

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// sheetChips is where the chips of the sheet's pages scrolled, and the
// page whose chip they last brought into view.
type sheetChips struct {
	scroll ui.ScrollState
	page   int
}

// sheetGap is the room the sheet leaves above it, under the status bar.
const sheetGap = 8

// sheetRoom is the room the sleep timer's button has in the sheet: always
// enough, as no device button takes it there.
const sheetRoom = 1 << 10

// openNowSheet opens the now playing sheet over the page shown, at its
// first page.
func (s *shell) openNowSheet() {
	s.phone.sheet, s.phone.sheetAt = true, s.router.Location()
	s.phone.pages.Page = sheetPlaying
}

// nowSheet is the now playing sheet, while it's open: as tall as the
// window under its status bar. A link in it to another page, as an
// album's, closes it as that page shows.
func (s *shell) nowSheet() {
	c := ui.Current()
	if s.phone.sheet && s.router.Location() != s.phone.sheetAt {
		s.phone.sheet = false
	}
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	_, h := c.Size()
	if h <= 0 {
		return
	}
	// TODO(mygo 1.0): c.SafeArea() returns a ui.Reader[ui.Insets] in 1.0: read it with Get in a binding to follow it
	top, _, _, _ := c.SafeArea()
	tall := max((h-top-sheetGap)/h, 0.5)
	bg := s.lk.bg
	mobile.Sheet(&s.phone.sheet, mobile.SheetOptions{Detents: []float32{tall}, Background: &bg, Label: locales.NowPlayingTitle()}, func() {
		s.nowSheetContent()
	})
}

// nowSheetContent is what the sheet holds: a way to close it and the chips
// of its pages, over the pages. The chips scroll across where the screen
// is too narrow for them all, rather than take a second line, and bring
// the chip of the page shown into view as it changes.
func (s *shell) nowSheetContent() {
	pg := &s.phone.pages
	titles := []string{locales.NowPlayingTitle(), s.lyricsTitle(), locales.PanelUpNext(), locales.CommentsTitle()}
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	ui.Row().Style(style.NoShrink(true), style.Gap(8), style.Align(style.Center)).Padding(0, 12, 8).Children(func() {
		// TODO(mygo 1.0): this handler changes s.phone.sheet, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.iconButton("sheet-close", "chevronDown", locales.PanelClose(locales.NowPlayingTitle()), false, 20).OnClick(func() {
			s.phone.sheet = false
		})
		// As tall as a chip: the chips' row, which wraps, measures for
		// the scroller's width.
		chips := ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Grow(1), style.MinWidth(0), style.Height(32)).Key("sheet-chips")
		// TODO(mygo 1.0): ui.Local is gone: make the state in the component with ui.NewSignal, and clean up with ui.OnCleanup
		at := ui.Local(chips, "at", func() sheetChips { return sheetChips{page: -1} })
		if at.page != pg.Page {
			at.page = pg.Page
			at.scroll.ScrollTo(at.scroll.MaxX*float32(pg.Page)/float32(sheetPages-1), 0, ui.Smooth)
		}
		chips.TrackScroll(&at.scroll).Children(func() {
			words := make([]string, len(titles))
			for i, t := range titles {
				words[i] = s.lk.words(t)
			}
			s.chips(words, nil, &pg.Page)
		})
	})
	mobile.PageView(pg, sheetPages, func(i int) {
		switch i {
		case sheetPlaying:
			s.sheetPlayingPage()
		case sheetLyrics:
			s.sheetLyricsPage()
		case sheetQueue:
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
				ui.Row().Style(style.NoShrink(true), style.Justify(style.End), style.Gap(16)).Padding(0, 20, 4).Children(func() {
					s.queuesButton("sheet-queues")
					s.saveQueueButton("sheet-save-queue")
					s.clearQueueButton()
				})
				s.queueEntries()
				s.queuePickBar()
			})
		case sheetComments:
			s.sheetCommentsPage()
		}
	}).Grow(1).MinHeight(0)
}

// sheetPlayingPage is the sheet's first page: the cover, the title and the
// artists of what plays, where it is in the track, and its controls, or
// that nothing plays. On a screen taller than they need, the title, the
// seek bar and the buttons go to the foot, and the cover to the middle of
// the room over them, as the player apps of phones lay them out, rather
// than leave the foot empty (#1036); on a shorter one, the page scrolls.
func (s *shell) sheetPlayingPage() {
	c := ui.Current()
	k := &s.lk
	cur, ok := s.st.Current()
	page := ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill))
	page.Children(func() {
		// TODO(mygo 1.0): .MinHeight(page.Bounds().H) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		col := ui.Column().Padding(8, 24, 24).Style(style.Gap(16), style.Align(style.Center), style.MinHeight(page.Bounds().H))
		col.Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if !ok {
				// TODO(mygo 1.0): .FontSize(k.bigSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .FontWeight(k.displayWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(k.words(locales.NowPlayingNothing())).Style(style.FontSize(k.bigSize()), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display), style.TextColor(k.accent), style.TextAlign(style.Center))
				// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(locales.NowPlayingEmpty()).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted), style.TextAlign(style.Center))
				return
			}
			t := cur.Track
			// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
			w, h := c.Size()
			size := max(min(w-48, h*0.42), 120)
			// The picture of the music video that plays, or the clip of
			// the album that loops, as the now playing page shows them
			// (#904); else the cover.
			ui.Box().Key("sheet-room-above").Style(style.Grow(1))
			if !s.sheetSleeve(t, size) {
				s.coverLarge("sheet-cover", t.Artwork, size, false)
			}
			ui.Box().Key("sheet-room").Style(style.Grow(1))
			ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
				// TODO(mygo 1.0): .FontSize(k.subtitleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				title := ui.Text(t.Title).Style(style.FontSize(k.subtitleSize()), style.Font(k.display), style.MaxLines(2))
				k.labelWeight(title)
				ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
					s.sourceMark(t.Source, false)
					s.artistLinks("sheet-artists", t.Artists, k.muted)
				})
			})
			s.progress()
			s.transport(true)
			ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
				s.likeButton("sheet-like", t, 20)
				s.dislikeButton("sheet-dislike", t, 20)
				// Where the music plays: the cast devices found (#1303).
				s.castButton()
				// The speed and the sleep timer, which no player bar of a
				// phone or of two panes has room for (#892).
				s.speedButton()
				s.sleepButton(&outputSlot{free: sheetRoom, shown: true})
				// Spotify Connect's devices, the only place a phone plays
				// Spotify on, as the player bar of a computer offers them.
				if s.set.SpotifyPlays() == settings.SpotifyPlaybackConnect {
					s.devicesButton()
				}
				// The picture's quality and its lyrics, while it shows (#602).
				s.videoViewButtons(false)
				// An episode has details, not lyrics: nothing to show full screen.
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				if !t.IsEpisode() && s.iconButton("sheet-stage", "expand", locales.LyricsFullScreen(), false, 20).Clicked() {
					s.toggleStage()
				}
			})
		})
	})
}

// sheetSleeve shows, size wide, the picture of the music video that plays,
// or the clip of t's album that loops, as the now playing page's sleeve
// does, with the box over it that keeps fingers from the page and opens the
// track's menu: false when it shows neither.
func (s *shell) sheetSleeve(t media.Track, size float32) bool {
	if rec, ok := s.videoTrack(); ok {
		s.videoSleeve(t, rec, size)
		return true
	}
	return s.clipSleeve(t, size)
}

// sheetLyricsPage is the sheet's lyrics, large, with the full-screen
// lyrics and their search above them once they came: or an episode's
// details.
func (s *shell) sheetLyricsPage() {
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if cur, ok := s.st.Current(); ok && !cur.Track.IsEpisode() {
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			ui.Row().Style(style.NoShrink(true), style.Justify(style.End), style.Gap(4)).Padding(0, 16, 4).Children(func() {
				if s.findableLyrics(cur.Track) {
					s.lyricsFindButton("sheet", 18)
				}
				s.iconButton("sheet-lyrics-stage", "expand", locales.LyricsFullScreen(), false, 18).OnClick(func() {
					s.toggleStage()
				})
			})
		}
		s.lyricsWith(lyricsOptions{large: true, sheet: true})
	})
}
