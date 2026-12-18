package main

// The now playing sheet (#890): the player bar of the phone's layout
// opens it, full height, over the page, as the lyrics and queue buttons of
// a tablet's two panes do at their pages (#892). Its four pages, which a
// finger swipes between or its chips choose, hold the cover and the
// controls, the lyrics, the queue, and the comments (comments.go). A swipe
// down, a tap above it and back close it.

import (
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
func (s *shell) nowSheet(c *ui.Context) {
	if s.phone.sheet && s.router.Location() != s.phone.sheetAt {
		s.phone.sheet = false
	}
	_, h := c.Size()
	if h <= 0 {
		return
	}
	top, _, _, _ := c.SafeArea()
	tall := max((h-top-sheetGap)/h, 0.5)
	bg := s.lk.bg
	mobile.Sheet(c, &s.phone.sheet, mobile.SheetOptions{Detents: []float32{tall}, Background: &bg, Label: locales.NowPlayingTitle()}, func() {
		s.nowSheetContent(c)
	})
}

// nowSheetContent is what the sheet holds: a way to close it and the chips
// of its pages, over the pages. The chips scroll across where the screen
// is too narrow for them all, rather than take a second line, and bring
// the chip of the page shown into view as it changes.
func (s *shell) nowSheetContent(c *ui.Context) {
	pg := &s.phone.pages
	titles := []string{locales.NowPlayingTitle(), s.lyricsTitle(), locales.PanelUpNext(), locales.CommentsTitle()}
	ui.Row(c).Shrink(0).Gap(8).Padding(0, 12, 8).AlignItems(ui.Center).Children(func() {
		if s.iconButton(c, "sheet-close", "chevronDown", locales.PanelClose(locales.NowPlayingTitle()), false, 20).Clicked() {
			s.phone.sheet = false
		}
		// As tall as a chip: the chips' row, which wraps, measures for
		// the scroller's width.
		chips := ui.ScrollHorizontal(c.Key("sheet-chips")).Grow(1).MinWidth(0).Height(32)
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
			s.chips(c, words, nil, &pg.Page)
		})
	})
	mobile.PageView(c, pg, sheetPages, func(i int) {
		switch i {
		case sheetPlaying:
			s.sheetPlayingPage(c)
		case sheetLyrics:
			s.sheetLyricsPage(c)
		case sheetQueue:
			ui.Column(c).Fill().Children(func() {
				ui.Row(c).Shrink(0).Justify(ui.End).Gap(16).Padding(0, 20, 4).Children(func() {
					s.queuesButton(c, "sheet-queues")
					s.saveQueueButton(c, "sheet-save-queue")
					s.clearQueueButton(c)
				})
				s.queueEntries(c)
				s.queuePickBar(c)
			})
		case sheetComments:
			s.sheetCommentsPage(c)
		}
	}).Grow(1).MinHeight(0)
}

// sheetPlayingPage is the sheet's first page: the cover, the title and the
// artists of what plays, where it is in the track, and its controls, or
// that nothing plays. On a screen taller than they need, the title, the
// seek bar and the buttons go to the foot, and the cover to the middle of
// the room over them, as the player apps of phones lay them out, rather
// than leave the foot empty (#1036); on a shorter one, the page scrolls.
func (s *shell) sheetPlayingPage(c *ui.Context) {
	k := &s.lk
	cur, ok := s.st.Current()
	page := ui.Scroll(c).Fill()
	page.Children(func() {
		col := ui.Column(c).Padding(8, 24, 24).Gap(16).AlignItems(ui.Center).MinHeight(page.Bounds().H)
		col.Children(func() {
			if !ok {
				ui.Text(c, k.words(locales.NowPlayingNothing())).FontSize(k.bigSize()).FontWeight(k.displayWeight()).Font(k.display).
					TextColor(k.accent).TextAlign(ui.Center)
				ui.Text(c, locales.NowPlayingEmpty()).FontSize(k.bodySize()).TextColor(k.muted).TextAlign(ui.Center)
				return
			}
			t := cur.Track
			w, h := c.Size()
			size := max(min(w-48, h*0.42), 120)
			// The picture of the music video that plays, or the clip of
			// the album that loops, as the now playing page shows them
			// (#904); else the cover.
			ui.Box(c.Key("sheet-room-above")).Grow(1)
			if !s.sheetSleeve(c, t, size) {
				s.coverLarge(c, "sheet-cover", t.Artwork, size, false)
			}
			ui.Box(c.Key("sheet-room")).Grow(1)
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				title := ui.Text(c, t.Title).FontSize(k.subtitleSize()).Font(k.display).MaxLines(2)
				k.labelWeight(title)
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					s.sourceMark(c, t.Source, false)
					s.artistLinks(c, "sheet-artists", t.Artists, k.muted)
				})
			})
			s.progress(c)
			s.transport(c, true)
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				s.likeButton(c, "sheet-like", t, 20)
				s.dislikeButton(c, "sheet-dislike", t, 20)
				// Where the music plays: the cast devices found (#1303).
				s.castButton(c)
				// The speed and the sleep timer, which no player bar of a
				// phone or of two panes has room for (#892).
				s.speedButton(c)
				s.sleepButton(c, &outputSlot{free: sheetRoom, shown: true})
				// Spotify Connect's devices, the only place a phone plays
				// Spotify on, as the player bar of a computer offers them.
				if s.set.SpotifyPlays() == settings.SpotifyPlaybackConnect {
					s.devicesButton(c)
				}
				// The picture's quality and its lyrics, while it shows (#602).
				s.videoViewButtons(c, false)
				// An episode has details, not lyrics: nothing to show full screen.
				if !t.IsEpisode() && s.iconButton(c, "sheet-stage", "expand", locales.LyricsFullScreen(), false, 20).Clicked() {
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
func (s *shell) sheetSleeve(c *ui.Context, t media.Track, size float32) bool {
	if rec, ok := s.videoTrack(); ok {
		s.videoSleeve(c, t, rec, size)
		return true
	}
	return s.clipSleeve(c, t, size)
}

// sheetLyricsPage is the sheet's lyrics, large, with the full-screen
// lyrics and their search above them once they came: or an episode's
// details.
func (s *shell) sheetLyricsPage(c *ui.Context) {
	ui.Column(c).Fill().Children(func() {
		if cur, ok := s.st.Current(); ok && !cur.Track.IsEpisode() {
			ui.Row(c).Shrink(0).Justify(ui.End).Gap(4).Padding(0, 16, 4).Children(func() {
				if s.findableLyrics(cur.Track) {
					s.lyricsFindButton(c, "sheet", 18)
				}
				if s.iconButton(c, "sheet-lyrics-stage", "expand", locales.LyricsFullScreen(), false, 18).Clicked() {
					s.toggleStage()
				}
			})
		}
		s.lyricsWith(c, lyricsOptions{large: true, sheet: true})
	})
}
