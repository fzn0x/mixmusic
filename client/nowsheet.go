package main

// The now playing sheet (#890): the player bar of the phone's layout
// opens it, full height, over the page, as the lyrics and queue buttons of
// a tablet's two panes do at their pages (#892). Its four pages, which a
// finger swipes between or its chips choose, hold the cover and the
// controls, the lyrics, the queue, and the comments (comments.go), which
// the user may leave out (hidesComments). A swipe
// down and back close it, and so does a tap above it, where some of the
// page shows there (sheetGap).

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
	sheetComments // the last one, for hidesComments
	sheetPages
)

// sheetGap is the room the sheet leaves above it, under the status bar.
// Under the system's bar over the pages (systemBarNames) it leaves none: a
// strip of the page showed between them (#1226), and by its round corners the
// page, dimmed as Android's bar isn't, so that the two didn't look like one
// (#1816). The bar goes with the sheet then (barOfSheet).
const sheetGap = 8

// sheetRoom is the room the sleep timer's button has in the sheet: always
// enough, as no device button takes it there.
const sheetRoom = 1 << 10

// openNowSheet opens the now playing sheet over the page shown, at its
// first page.
func (s *shell) openNowSheet() {
	s.phone.sheetAt = s.router.Location()
	s.phone.pageSig().Set(sheetPlaying)
	s.phone.sheetSig().Set(true)
}

// nowSheet is the now playing sheet, while it's open: as tall as the
// window under its status bar, or the system's bar. A link in it to another page, as an
// album's, closes it as that page shows.
func (s *shell) nowSheet() {
	c := ui.Current()
	open := s.phone.sheetSig()
	size, safe := c.Size(), c.SafeArea()
	ui.Watch(func() bool { return open.Get() && s.router.Location() != s.phone.sheetAt }, func(gone, _ bool) {
		if gone {
			open.Set(false)
		}
	})
	phoneSheet(open, mobile.SheetOptions{DetentsFunc: func() []float32 {
		h := size.Get().Height
		if h <= 0 {
			return []float32{0.5}
		}
		gap := float32(sheetGap)
		if systemBarNames(s) {
			gap = 0
		}
		return []float32{max((h-safe.Get().Top-gap)/h, 0.5)}
	}, Background: s.lk.bg, Label: locales.NowPlayingTitle()}, s.lk.topEdge(), func() bool { return systemBarNames(s) }, func() {
		whole := ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(s.nowSheetContent)
		s.underMenu(whole)
		s.restsUnderStage(whole)
	})
}

// barName names the page of r for the system's bar over it: title, but while the
// now playing sheet covers the page and joins the bar, what the sheet shows. The
// pages before it keep theirs, which name an iPhone's way back.
func (s *shell) barName(r *ui.Route, title func() string) func() string {
	return func() string {
		if s.phone.on && r.Active() && s.phone.sheetSig().Get() {
			return locales.NowPlayingTitle()
		}
		return title()
	}
}

// barOfSheet has the way back of the system's bar over the page of r close the
// now playing sheet while it shows, as the bar names it (barName), rather than
// leave the page under it.
func (s *shell) barOfSheet(r *ui.Route) {
	open := s.phone.sheetSig()
	r.PreventPop(func() bool { return s.phone.on && open.Get() })
	r.OnPopAttempt(func() { open.Set(false) })
}

// nowSheetContent is what the sheet holds: a way to close it and the chips
// of its pages, over the pages. The chips scroll across where the screen
// is too narrow for them all, rather than take a second line, and bring
// the chip of the page shown into view as it changes.
func (s *shell) nowSheetContent() {
	pg, pages := s.phone.pageSig(), sheetPages
	if s.hidesComments() {
		pages = sheetComments
	}
	ui.Row().Style(style.NoShrink(true), style.Gap(8), style.Align(style.Center), style.Padding(0, 12, 8)).Children(func() {
		s.iconButton("sheet-close", "chevronDown", locales.PanelClose(locales.NowPlayingTitle()), false, 20).OnClick(func() {
			s.phone.sheetSig().Set(false)
		})
		// As tall as a chip: the chips' row, which wraps, measures for
		// the scroller's width.
		chips := ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Grow(1), style.MinWidth(0), style.Height(s.lk.tall(32, s.lk.smallSize()))).Key("sheet-chips")
		s.readsAcross(chips)
		scroll := ui.NewScrollState()
		ui.Watch(pg.Get, func(page, _ int) {
			scroll.ScrollTo(scroll.MaxX()*float32(page)/float32(pages-1), 0, ui.Smooth)
		})
		chips.TrackScroll(scroll).Children(func() {
			// The lyrics' chip names an episode's details as one plays.
			ui.DynamicOn(s.lyricsTitle, func(lyrics string) {
				k := &s.lk
				names := []string{k.words(locales.NowPlayingTitle()), k.words(lyrics), k.words(locales.PanelUpNext()), k.words(locales.CommentsTitle())}
				s.chips(names[:pages], nil, pg)
			})
		})
	})
	sheetPager(pg, pages, func(i int) {
		switch i {
		case sheetPlaying:
			s.sheetPlayingPage()
		case sheetLyrics:
			s.sheetLyricsPage()
		case sheetQueue:
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				ui.Row().Style(style.NoShrink(true), style.Justify(style.End), style.Gap(16), style.Padding(0, 20, 4)).Children(func() {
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
	}).Style(style.Grow(1), style.MinHeight(0))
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
	size := c.Size()
	page := ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill))
	s.readsIn(page)
	// How the lyrics under the cover fit, whether the song has any: their
	// room is kept while they are on their way, so that nothing moves as
	// they come.
	under := ui.NewSignal(coverLyricsRoom{show: true})
	page.Children(func() {
		// Made again, as for the colours of another song, the page is as tall
		// from its first frame, before it tells its size.
		ui.Watch(page.Size().Get, func(v, _ ui.Size) {
			if v.Height > 0 {
				s.phone.sheetRoom = v.Height
			}
		})
		col := ui.Column().Style(style.Padding(8, 24, 24), style.Gap(16), style.Align(style.Center), style.MinHeight(func() float32 {
			if h := page.Size().Get().Height; h > 0 {
				return h
			}
			return s.phone.sheetRoom
		}))
		col.Children(func() {
			// What it is made of: the song, the window's size, and whether
			// Spotify plays on a device of its own.
			type made struct {
				entry   entryNow
				w, h    float32
				connect bool
			}
			ui.DynamicOn(func() made {
				s.prefs.Get()
				sz := size.Get()
				return made{s.curEntry.Get(), sz.Width, sz.Height, s.spotifyPlaysOf(s.prefs.Get()) == settings.SpotifyPlaybackConnect}
			}, func(m made) {
				cur, ok := s.st.Current()
				if !ok {
					ui.Text(k.words(locales.NowPlayingNothing())).Style(style.FontSize(k.bigSize()), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display), style.TextColor(k.accent), style.TextAlign(style.Center))
					ui.Text(locales.NowPlayingEmpty()).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted), style.TextAlign(style.Center))
					return
				}
				t := cur.Track
				side := max(min(m.w-48, m.h*0.42), coverLyricsLeast)
				// The picture of the music video that plays, or the clip of
				// the album that loops, as the now playing page shows them
				// (#904); else the cover.
				above := ui.Box().Key("sheet-room-above").Style(style.Grow(1))
				lyrics := ui.NewMemo(func() int { return s.coverLyricsOf(t) })
				kept := ui.NewMemo(func() coverLyricsRoom {
					room := under.Get()
					if !room.show || lyrics.Get() == coverLyricsNone {
						return coverLyricsRoom{cut: room.bare}
					}
					return room
				})
				sleeve := ui.Column().Key("sheet-sleeve").Style(style.NoShrink(true), style.Align(style.Center))
				sleeve.Children(func() {
					s.island(func() {
						side := max(side-kept.Get().cut, coverLyricsLeast)
						if !s.sheetSleeve(t, side) {
							s.coverLarge("sheet-cover", t.Artwork, side, false)
						}
					})
				})
				below := ui.Column().Key("sheet-room").Style(style.Width(style.Fill), style.Grow(1), style.Justify(style.Center), style.MinHeight(func() float32 {
					if !kept.Get().show {
						return 0
					}
					return s.coverLyricsTall()
				}))
				below.Children(func() {
					ui.Show(func() bool { return kept.Get().show && lyrics.Get() == coverLyricsHere }, func() { s.coverLyrics(t) })
				})
				type measured struct {
					sleeve                 ui.Size
					page, col, above, down float32
				}
				ui.Watch(func() measured {
					return measured{sleeve.Size().Get(), page.Size().Get().Height, col.Size().Get().Height, above.Size().Get().Height, below.Size().Get().Height}
				}, func(m, _ measured) {
					// Once laid out: what the page has for the cover and what is
					// around it, less what it scrolls by, is the same whatever
					// the cover gives up. A video's picture is as wide or as
					// high as the cover.
					if long := max(m.sleeve.Width, m.sleeve.Height); long > 0 && m.page > 0 {
						room := m.above + m.sleeve.Height + m.down - max(m.col-m.page, 0)
						under.Set(under.Peek().fit(room, side, m.sleeve.Height/long, s.coverLyricsTall()))
					}
				})
				ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
					title := ui.Text(t.Title).Style(style.FontSize(k.subtitleSize()), style.Font(k.display), style.MaxLines(2))
					k.labelWeight(title)
					heading(title, headSong)
					ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
						s.sourceMark(t.Source, false)
						s.artistLinks("sheet-artists", t.Artists, k.muted)
					})
					// Beside the quality, the switch between the song and its
					// video takes nothing from the cover and its lyrics.
					ui.Row().Style(style.Gap(8), style.Align(style.Center), style.When(s.crowded, style.Wrap(true))).Children(func() {
						s.qualityButtonSlot("sheet-quality").Style(style.Grow(1))
						s.island(func() { s.songOrVideo("sheet-song-or-video") })
					})
				})
				s.progress()
				s.transport(true)
				// On a second line where the screen has no room for them all.
				ui.Row().Style(style.Gap(4), style.Align(style.Center), style.Justify(style.Center), style.Wrap(true), style.MaxWidth(style.Percent(100))).Children(func() {
					s.likeButton("sheet-like", t, 20)
					s.dislikeButton("sheet-dislike", t, 20)
					// Where the music plays: the cast devices found (#1303).
					s.castButton()
					// The speed and the sleep timer, which no player bar of a
					// phone or of two panes has room for (#892).
					s.speedButton()
					s.sleepButton(&outputSlot{ver: ui.NewSignal(0), free: sheetRoom, shown: true})
					// Spotify Connect's devices, the only place a phone plays
					// Spotify on, as the player bar of a computer offers them.
					if m.connect {
						s.devicesButton()
					}
					// The picture or the cover, for a song's video or an upload,
					// and the picture's quality and its lyrics, while it shows
					// (#602).
					s.island(func() {
						s.videoToggle()
						s.videoViewButtons(false)
					})
					// An episode has details, not lyrics: nothing to show full screen.
					if !t.IsEpisode() {
						s.iconButton("sheet-stage", "expand", locales.LyricsFullScreen(), false, 20).OnClick(func() {
							s.toggleStage()
						})
					}
				})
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
		ui.DynamicOn(s.curEntry.Get, func(entryNow) {
			if cur, ok := s.st.Current(); ok && !cur.Track.IsEpisode() {
				ui.Row().Style(style.NoShrink(true), style.Justify(style.End), style.Gap(4), style.Padding(0, 16, 4)).Children(func() {
					ui.Show(func() bool {
						s.loadsVer.Get()
						return s.findableLyrics(cur.Track)
					}, func() { s.lyricsFindButton("sheet", 18) })
					s.iconButton("sheet-lyrics-stage", "expand", locales.LyricsFullScreen(), false, 18).OnClick(func() {
						s.toggleStage()
					})
				})
			}
		})
		s.lyricsWith(lyricsOptions{large: true, sheet: true})
	})
}
