package main

import (
	"context"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// tileSpan is how many columns and rows of the tile grid a tile takes.
type tileSpan struct{ cols, rows int }

var (
	tileSmall = tileSpan{1, 1}
	tileWide  = tileSpan{2, 1}
	tileTall  = tileSpan{1, 2}
	tileLarge = tileSpan{2, 2}
)

// tileGrid lays tiles on four columns of rows of at least 150px, capped at
// 1040px, two columns under a 640px pane, one of large text on a phone, half
// the theme's gap apart. The tiles are made again as the pane crosses 640px.
func (s *shell) tileGrid(tiles func(columns int)) {
	k := &s.lk
	ui.DynamicOn(func() int {
		switch {
		case s.phone.on && s.lk.large():
			return 1
		case s.paneWidth() < 640:
			return 2
		}
		return 4
	}, func(columns int) {
		ui.Box().Style(style.Columns(style.Repeat(columns, style.Fr(1))), style.GapX(k.gap/2), style.GapY(k.gap/2), style.MaxWidth(1040), style.Margin(0, 0, k.sections())).Children(func() { tiles(columns) })
	})
}

// flatTile is a tile of the user's own, as "Liked songs". In the Tiles
// layout it is a flat field of one tile colour with a lowercase light
// title at its top left and a small caption at its foot; art, when given,
// prints faintly under the words. In the layouts of cards it is a card
// (cardTile). On a phone each takes one row, as tall as its words need
// (#1224): a tile of two was mostly empty there. onClick runs as it is
// clicked.
func (s *shell) flatTile(key string, tone int, span tileSpan, columns int, title, caption, label string, glyph *ui.SVG, art []media.Image, onClick func()) {
	k := &s.lk
	if columns < 4 && span.cols > 1 {
		span.cols = min(span.cols, columns)
	}
	// A tile of two rows is as tall as two, also where it stands alone in
	// them, as in a narrow pane.
	tall := float32(span.rows)*150 - float32(span.rows-1)*k.gap/2
	large := span.cols > 1 && span.rows > 1
	if s.phone.on {
		span.rows, tall = 1, 104
		switch {
		case k.cards:
			tall = 0
		case large:
			tall = 150
		}
	}
	t := s.buttonBase().Key(key).Style(style.ColumnSpan(int16(span.cols)), style.RowSpan(int16(span.rows)), style.MinHeight(tall), style.Radius(k.radius), style.Cursor(style.CursorPointer), style.Overflow(style.Clip),
		s.pressLook(0.97, 0.97)).Label(label)
	t.OnClick(onClick)
	if k.cards && s.phone.on {
		s.cardRow(t, tone, large, k.words(title), caption, glyph, art)
		return
	}
	// The words size with the pane.
	sizeOf := func() float32 {
		pane := s.paneWidth()
		size := min(max(24, 0.034*pane), 38) * k.heads()
		if large {
			size = min(max(32, 0.056*pane), 60) * k.heads()
		}
		if k.headings != headingsLight {
			// Smaller, and as written: Material's headline sizes.
			size = min(max(20, 0.022*pane), 28) * k.heads()
			if large {
				size = min(max(28, 0.036*pane), 44) * k.heads()
			}
		}
		return size
	}
	leading := float32(0.95)
	if k.headings != headingsLight {
		leading = 1.1
	}
	if k.cards {
		s.cardTile(t, tone, large, k.words(title), caption, glyph, art, sizeOf)
		return
	}
	t.Style(style.Padding(16), style.Align(style.Start), style.Justify(style.SpaceBetween), style.Direction(style.Vertical), style.Background(k.tile(tone)))
	t.Children(func() {
		if len(art) > 0 && !k.strong {
			ui.Image(s.tileArt(t, art, 600)).Fit(ui.Cover).Grayscale(true).Style(style.Position(style.Absolute), style.Top(0), style.Right(0), style.Bottom(0), style.Left(0), style.Opacity(0.22))
		}
		if texture, ink := k.fx.texture, k.tileText; texture != "" {
			ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Right(0), style.Bottom(0), style.Left(0)).PassThrough(true).
				Draw(func(p *ui.Painter, r ui.Rect) { paintTexture(p, r, texture, ink) })
		}
		ui.Text(k.words(title)).Style(style.FontSize(sizeOf), style.FontWeight(style.Weight(k.titleWeight())), style.Font(k.display), style.LineHeight(leading),
			style.LetterSpacing(func() float32 { return k.tracking(-0.02, sizeOf()) }), style.TextColor(k.tileText))
		if caption != "" {
			ui.Text(caption).Style(style.FontSize(k.smallSize()), style.TextColor(k.tileText), style.MaxWidth(style.Percent(66)), k.wholeLines(4))
		}
	})
}

// tileArt is the picture of the tile t, art at px pixels across, while the
// tile shows.
func (s *shell) tileArt(t ui.Element, art []media.Image, px int) func() ui.ImageSource {
	url := artworkURL(art, px)
	bitmap := whileInView(t, s.inSightNow(), func() *ui.Bitmap { return s.art.held(url, px, false) }, func() *ui.Bitmap { return s.art.get(url, px) })
	return func() ui.ImageSource {
		if b := bitmap(); b != nil {
			return b
		}
		return nil
	}
}

// cardTile fills t, a tile of the user's own, as the layouts of cards
// show one: a card as the covers' are, a step lighter while hovered. Art
// fills its right side as it is, beside the title and a play button over
// the caption; without art, glyph shows in a shape of tile colour tone,
// over the title of size and the caption.
func (s *shell) cardTile(t ui.Element, tone int, large bool, title, caption string, glyph *ui.SVG, art []media.Image, size func() float32) {
	k := &s.lk
	pad := max(16, 1.25*k.gap)
	t.Style(style.Background(k.surface), s.hover(style.Background(k.surface2)), style.Direction(style.Vertical), style.Align(style.Start), style.Justify(style.SpaceBetween), style.Padding(pad))
	k.rimmed(t)
	heading := func() {
		ui.Text(title).Style(style.FontSize(size), style.FontWeight(style.Weight(k.titleWeight())), style.Font(k.display), style.LineHeight(1.1),
			style.LetterSpacing(func() float32 { return k.tracking(-0.02, size()) }), style.TextColor(k.text))
	}
	if len(art) > 0 {
		t.Children(func() {
			heading()
			ui.Row().Style(style.Gap(16), style.Align(style.End), style.MinWidth(0)).Children(func() {
				const side = 136
				frame := ui.Box().Style(style.Width(side), style.Height(side), style.NoShrink(true), style.Radius(k.radiusSm), style.Background(k.surface3), style.Overflow(style.Clip))
				frame.Children(func() {
					ui.Image(s.tileArt(t, art, 300)).Fit(ui.Cover).Style(style.Width(side), style.Height(side))
				})
				ui.Column().Style(style.Gap(12), style.MinWidth(0), style.Align(style.Start)).Children(func() {
					k.labelWeight(ui.Text(caption).Style(style.FontSize(k.bodySize()), style.TextColor(k.text), style.MaxLines(3)))
					ui.Box().Style(style.Width(44), style.Height(44), style.Radius(k.round(44)), style.Background(k.accent), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						ui.Icon(icon("play")).Style(style.FontSize(18), style.TextColor(k.accentText))
					})
				})
			})
		})
		return
	}
	badge := float32(40)
	if large {
		badge = 56
	}
	t.Children(func() {
		ui.Box().Style(style.Width(badge), style.Height(badge), style.Radius(k.round(badge)), style.Background(k.tile(tone)), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Icon(glyph).Style(style.FontSize(badge/2), style.TextColor(k.tileText))
		})
		ui.Column().Style(style.Gap(4)).Children(func() {
			heading()
			if caption != "" {
				ui.Text(caption).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), k.wholeLines(2))
			}
		})
	})
}

// cardRow is cardTile as a phone shows it: a row of the art, or of glyph
// in its shape, then the title over the caption, and a play button after
// art.
func (s *shell) cardRow(t ui.Element, tone int, large bool, title, caption string, glyph *ui.SVG, art []media.Image) {
	k := &s.lk
	side, size := float32(40), 16*k.scale
	if large {
		side, size = 56, 20*k.scale
	}
	t.Style(style.Background(k.surface), s.hover(style.Background(k.surface2)), style.Direction(style.Horizontal), style.Align(style.Center), style.Justify(style.Start), style.Gap(12), style.Padding(12))
	k.outlined(t)
	t.Children(func() {
		if len(art) > 0 {
			side = 72
			ui.Box().Style(style.Width(side), style.Height(side), style.NoShrink(true), style.Radius(k.radiusSm), style.Background(k.surface3), style.Overflow(style.Clip)).Children(func() {
				ui.Image(s.tileArt(t, art, 300)).Fit(ui.Cover).Style(style.Width(side), style.Height(side))
			})
		} else {
			ui.Box().Style(style.Width(side), style.Height(side), style.NoShrink(true), style.Radius(k.round(side)), style.Background(k.tile(tone)), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Icon(glyph).Style(style.FontSize(side/2), style.TextColor(k.tileText))
			})
		}
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(title).Style(style.FontSize(size), style.FontWeight(style.Weight(k.titleWeight())), style.Font(k.display), style.LineHeight(1.15),
				style.LetterSpacing(k.tracking(-0.02, size)), style.TextColor(k.text))
			if caption != "" {
				ui.Text(caption).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), k.wholeLines(2))
			}
		})
		if len(art) > 0 {
			ui.Box().Style(style.Width(44), style.Height(44), style.NoShrink(true), style.Radius(k.round(44)), style.Background(k.accent), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Icon(icon("play")).Style(style.FontSize(18), style.TextColor(k.accentText))
			})
		}
	})
}

// cardPad is the room a filled card leaves around its artwork, and
// tileWidth the width of an art tile: its artwork's, or its card's.
func (k *look) cardPad() float32 {
	if !k.cards {
		return 0
	}
	return max(8, 0.75*k.gap)
}

func (k *look) tileWidth() float32 { return k.cover + 2*k.cardPad() }

// sections is the room between the sections of a page: three gaps, 48px
// at Mix's.
func (k *look) sections() float32 { return 3 * k.gap }

// artTile is a square frame of artwork with its title and a subtitle that
// starts with the source mark; round for artists. Hovering shows a play
// circle. open runs as it is opened, play as its play circle is clicked.
// In a theme of filled cards, it is a card, a step lighter while hovered.
func (s *shell) artTile(key string, art []media.Image, title, subtitle string, source media.Source, round, active, playable bool, menu func(m *ui.Menu), open, play func()) {
	s.artTileWith(key, art, title, subtitle, source, round, active, playable, "play", locales.TilesPlay(title), menu, open, play)
}

// artTileWith is artTile with the icon and the label of its circle: the
// label, with the title after it, is what screen readers hear.
func (s *shell) artTileWith(key string, art []media.Image, title, subtitle string, source media.Source, round, active, playable bool, circle, circleLabel string, menu func(m *ui.Menu), open, play func()) {
	s.artTileOf(key, art, title, subtitle, source, round, active, playable, circle, circleLabel, menu, tileExtras{}, open, play)
}

// tileExtras are what a tile of the user's library adds to an art tile:
// the mark of a pin, and moves, which lets the user move the tile, item, whose
// button is tile (libraryorder.go); and what a song's adds.
type tileExtras struct {
	pinned bool
	moves  func(item, tile ui.Element)
	// badge is a count the cover shows at its corner, when not 0: a
	// show's new episodes (#647).
	badge int
	// song is the song of a song's tile, whose play circle has the queue's
	// buttons beside it (queuebutton.go).
	song *media.Track
	// current, if set, tells whether the tile's song plays now, as a
	// binding follows it, for the frame that rings it.
	current func() bool
}

// artTileOf is artTileWith with the extras x.
func (s *shell) artTileOf(key string, art []media.Image, title, subtitle string, source media.Source, round, active, playable bool, circle, circleLabel string, menu func(m *ui.Menu), x tileExtras, open, play func()) {
	k := &s.lk
	size := k.cover
	label := title
	if x.pinned {
		label = locales.LibraryPinnedTile(title)
	}
	// The tile's button opens it, and its other buttons stand over that one,
	// beside it in the tile: screen readers read a button alone, and never
	// met those in it (#1616).
	box := ui.Column().Key(key).Style(style.Width(k.tileWidth()), style.NoShrink(true))
	var tile ui.Element
	hov := ui.NewSignal(false)
	s.rowHover(box, hov)
	if menu != nil {
		s.contextMenu(box, menu)
	}
	pad := k.cardPad()
	// The buttons over the cover rise into place on the theme's spring as the
	// pointer comes, and sink as it goes.
	rise := func() float32 {
		if hov.Get() {
			return 1
		}
		return 0
	}
	if k.moves() {
		rise = ui.AnimateTo(rise, k.spring(true)).Get
	}
	body := func() {
		frame := ui.Box().Style(style.Width(size), style.Height(size), style.NoShrink(true))
		frame.Children(func() {
			s.cover(key+"-cover", art, size, round)
			if active || x.current != nil {
				ring := ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(size), style.Height(size), style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 3, Color: k.accent, Inset: true}), style.Radius(k.radiusSm))
				if !active {
					ring.Style(style.Opacity(func() float32 {
						if x.current() {
							return 1
						}
						return 0
					}))
				}
			}
			if x.badge > 0 {
				s.tileBadge(x.badge)
			}
		})
		ui.Column().Style(style.Width(size), style.Gap(2)).Children(func() {
			k.labelWeight(ui.Text(title).Style(style.FontSize(k.bodySize()), k.shortLine()))
			ui.Row().Style(style.Gap(6), style.MinWidth(0)).Children(func() {
				if x.pinned {
					s.pinMark()
				}
				s.sourceMark(source, false)
				ui.Text(subtitle).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), k.shortLine(), style.MinWidth(0))
			})
		})
	}
	box.Children(func() {
		tile = s.buttonBase().Key(key+"-open").Style(style.Direction(style.Vertical), style.Align(style.Start), style.Gap(8), style.Cursor(style.CursorPointer)).Label(label)
		if x.moves != nil {
			x.moves(box, tile)
		}
		if open != nil {
			tile.OnClick(open)
		}
		if pad > 0 {
			tile.Style(style.Padding(pad, pad, pad+4), style.Radius(k.radiusSm+pad))
			box.Style(style.Radius(k.radiusSm+pad), style.Background(func() style.Color {
				if hov.Get() {
					return k.surface2
				}
				return k.surface
			}))
			k.rimmed(box)
		}
		// A tile that moves drags: on a phone its cover and words take the
		// tap, so that a swipe from them scrolls (#1257).
		tile.Children(func() {
			if x.moves == nil {
				body()
				return
			}
			s.dragFace(key+"-face", label, func(face ui.Element) {
				face.Style(style.Direction(style.Vertical), style.Align(style.Start), style.Gap(8))
			}, func() {
				if open != nil {
					open()
				}
			}, body)
		})
		s.tileButtons(tileOver{box: box, tile: tile, key: key, title: title, foot: pad + size, pad: pad, badge: x.badge > 0, rise: rise,
			circle: circle, circleLabel: circleLabel, playable: playable, play: play, song: x.song, menu: menu})
	})
	s.foundTile(tile)
}

// tileOver is a tile, box, whose button is tile, for the buttons over its
// cover: the cover is pad from the tile's edges, and its foot is foot from the
// top. rise is how far the pointer brought the buttons, from 0 to 1.
type tileOver struct {
	box, tile           ui.Element
	key, title          string
	foot, pad           float32
	badge               bool
	rise                func() float32
	circle, circleLabel string
	playable            bool
	play                func()
	song                *media.Track
	menu                func(m *ui.Menu)
}

// tileButtons are the buttons over a tile's cover: a song's Add to queue and
// Play next (queuebutton.go), and the play circle. They show while
// the pointer is over the tile, or the keyboard's focus is in it, and are there
// unseen for a screen reader, which moves without the focus: the pointer goes
// through them to the tile then. On a phone the circle stays, as a finger has no
// pointer to bring it, and the queue's buttons are in the menu a long press opens
// (#891), which More opens too where a screen reader runs, unseen: a long press
// may be out of its user's reach.
func (s *shell) tileButtons(t tileOver) {
	k := &s.lk
	reads := s.readerOn()
	// The focus Tab gives the tile, then its buttons, keeps them; the one a
	// click leaves shows no ring, and they go with the pointer.
	ring := ui.NewSignal(false)
	held := func(b ui.Element) {
		b.OnFocus(func(in bool) {
			if in && b.FocusVisible() {
				ring.Set(true)
			}
		})
	}
	ui.Watch(t.box.FocusWithin, func(in, _ bool) {
		if !in {
			ring.Set(false)
		}
	})
	shown := func() float32 {
		if t.tile.FocusVisible() || ring.Get() {
			return 1
		}
		return t.rise()
	}
	rises := func(shown func() float32) style.Attr {
		return style.Of(style.Position(style.Absolute), style.Y(func() float32 { return 12 * (1 - min(shown(), 1)) }), style.Opacity(func() float32 { return min(1, shown()) }))
	}
	if t.song != nil {
		unseen := func() bool { return shown() <= 0.01 }
		ui.Show(func() bool { return !unseen() || !onPhone && reads.Get() }, func() { s.songTileButtons(t, rises(shown), unseen, held) })
	}
	if t.playable {
		circle := shown
		if onPhone {
			circle = func() float32 { return 1 }
		}
		unseen := func() bool { return circle() <= 0.01 }
		ui.Show(func() bool { return !unseen() || reads.Get() }, func() {
			p := s.buttonBase().Key(t.key+"-play").Style(style.Width(42), style.Height(42), style.Radius(21), style.Background(k.accent), style.InsetEnd(t.pad+8), style.Top(t.foot-8-42), style.Cursor(style.CursorPointer), rises(circle)).Label(t.circleLabel).PassThrough(unseen)
			held(p)
			if t.play != nil {
				p.OnClick(t.play)
			}
			p.Children(func() {
				ui.Icon(icon(t.circle)).Style(style.FontSize(18), style.TextColor(k.accentText)).PassThrough(true)
			})
		})
	}
	if onPhone && t.menu != nil {
		ui.Show(reads.Get, func() {
			top := t.pad + 8
			if t.badge {
				top += 24 + 8
			}
			more := s.tileButton(t.key+"-more", "more", locales.TracksMoreFor(t.title)).Style(style.InsetEnd(t.pad+8), style.Top(top), rises(shown)).PassThrough(func() bool { return shown() <= 0.01 })
			held(more)
			s.menuOn(more, t.menu)
		})
	}
}

// tileBadge is a count at the top end of a tile's cover, in the accent.
func (s *shell) tileBadge(n int) {
	k := &s.lk
	label, tall := locales.PodcastsNewCount(n), k.tall(24, k.captionSize())
	ui.Box().Style(style.Position(style.Absolute), style.Top(8), style.InsetEnd(8), style.Height(tall), style.MinWidth(tall), style.Padding(0, 7, 0, 7), style.Radius(tall/2), style.Background(k.accent), style.Align(style.Center), style.Justify(style.Center)).
		Label(label).Tooltip(label).Children(func() {
		ui.Text(numeral(n)).Style(style.FontSize(k.captionSize()), style.FontWeight(700), style.FontFeatures("tnum"), style.TextColor(k.accentText), style.SingleLine(true)).AccessHidden(true)
	})
}

// shelf is a titled row of tiles that scrolls sideways.
func (s *shell) shelf(key, title string, tiles func()) {
	s.shelfWith(key, title, s.sectionLevel(), nil, tiles)
}

// shelfAt is where the shelf at, a page and a key of its own there, or
// another row that scrolls sideways, is scrolled to, which stays as the
// page is made again.
func (s *shell) shelfAt(at string) *ui.ScrollState {
	st := s.shelfScroll[at]
	if st == nil {
		st = ui.NewScrollState()
		s.shelfScroll[at] = st
	}
	return st
}

// shelfWith is a shelf whose title is a heading of level, with links in the
// title's row, as to make what it shows. Its arrows scroll it by most of its
// width.
func (s *shell) shelfWith(key, title string, level int, links, tiles func()) {
	k := &s.lk
	// A shelf of each page keeps its own place: two pages of a kind show
	// at once as one slides in.
	at := s.pagePath + " " + key
	st := s.shelfAt(at)
	col := ui.Column().Key(key).Style(style.Margin(0, 0, k.sections()))
	if s.shelfMore.reveal == at {
		// A shelf turned back into its row from under its grid shows
		// again, scrolled to as little as shows it whole (#1372); its
		// More, when it takes the focus, shows with it.
		s.shelfMore.reveal = ""
		s.scrollTo(col, ui.ScrollIntoViewOptions{})
	}
	pg := s.cur
	buttons := func() {
		if links != nil {
			links()
		}
		step := func() float32 { return 0.8 * (s.paneWidth() - 2*k.gutter) }
		s.iconButton(key+"-back", "back", locales.TilesScrollBack(title), false, 18).OnClick(func() {
			s.holdForShelf(pg, st)
			st.ScrollTo(max(st.X()-step(), 0), 0, ui.Smooth)
		})
		s.iconButton(key+"-on", "forward", locales.TilesScrollOn(title), false, 18).OnClick(func() {
			s.holdForShelf(pg, st)
			st.ScrollTo(min(st.X()+step(), st.MaxX()), 0, ui.Smooth)
		})
	}
	head := func(near func() bool) {
		t := s.sectionHeadAt(title, level, func() {
			// Built once the shelf is near, after the page was: in it still,
			// for More to know the focus passed to it (focusTo).
			ui.Show(near, func() { s.inPage(pg, buttons) })
		})
		if onPhone {
			// A phone's reader goes to a heading without scrolling to it: one
			// with nothing under it yet would lead nowhere.
			t.AccessHidden(func() bool { return !near() })
		}
	}
	s.nearBuilds("shelf "+key, col, k.shelfHeight(), head, func() {
		shelf := ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Gap(k.gap), style.Padding(0, 0, 12)).TrackScroll(st)
		s.holdsWhileScrolled(shelf, pg, st)
		s.readsAcross(shelf)
		shelf.Children(tiles)
	})
}

// itemTile shows any item of a shelf; tracks are the shelf's, which play
// in order.
func (s *shell) itemTile(key string, it media.Item, tracks []media.Track) {
	switch {
	case it.Album != nil:
		s.albumTile(key, *it.Album)
	case it.Playlist != nil:
		s.playlistTile(key, *it.Playlist)
	case it.Artist != nil:
		s.artistTile(key, *it.Artist)
	case it.Podcast != nil:
		s.podcastTile(key, *it.Podcast)
	case it.Track != nil:
		s.trackTileNote(key, *it.Track, tracks, it.Note)
	}
}

func (s *shell) albumTile(key string, a media.Album) { s.albumTileWith(key, a, nil) }

// albumTileWith is an album's tile whose menu more ends, if set.
func (s *shell) albumTileWith(key string, a media.Album, more func(m *ui.Menu)) {
	var parts []string
	if a.Kind != "" && a.Kind != media.AlbumKindAlbum {
		parts = append(parts, string(a.Kind))
	}
	if a.Year != "" {
		parts = append(parts, a.Year)
	}
	if n := s.versionsLabel(a.ID); n != "" {
		parts = append(parts, n)
	}
	if n := names(a.Artists); n != "" {
		parts = append(parts, n)
	}
	menu := func(m *ui.Menu) {
		m.Item(locales.TilesOpen()).OnClick(func() {
			s.openAlbum(a.ID)
		})
		m.Item(locales.PlayerPlay()).OnClick(func() {
			s.playAlbum(a.ID)
		})
		if a.Source != media.SourceLocal && !media.Owned(a.Source) {
			m.Item(locales.TilesDownload()).OnClick(func() {
				s.downloadAlbum(a.ID)
			})
		}
		s.editAlbumItem(m, a)
		s.copyLinkItem(m, a.URL)
		s.shareItem(m, albumShare(a))
		// An album on this computer takes tags as a saved one does
		// (librarytags.go).
		if a.Source == media.SourceFile {
			s.albumTagsItem(m, a)
		}
		s.albumLoudnessTagsItem(m, a.Source, a.ID, a.Title)
		if more != nil {
			more(m)
		}
	}
	s.artTileOf(key, a.Artwork, a.Title, strings.Join(parts, " · "), a.Source, false, false, true,
		"play", locales.TilesPlay(a.Title), menu, tileExtras{pinned: s.pinned(a.ID)},
		func() { s.openAlbum(a.ID) }, func() { s.playAlbum(a.ID) })
}

func (s *shell) playlistTile(key string, p media.Playlist) {
	s.playlistTileWith(key, p, nil)
}

// playlistTileWith is a playlist's tile whose menu more ends, if set.
func (s *shell) playlistTileWith(key string, p media.Playlist, more func(m *ui.Menu, p media.Playlist)) {
	s.playlistTileOf(key, p, more, nil)
}

// playlistTileOf is playlistTileWith, which moves lets the user move, if
// set (tileExtras). A mix's menu pins it, or unpins it, puts it in a
// folder of the sidebar (railfolders.go) and tags it (librarytags.go).
func (s *shell) playlistTileOf(key string, p media.Playlist, more func(m *ui.Menu, p media.Playlist), moves func(item, tile ui.Element)) {
	var parts []string
	if p.Owner != "" {
		parts = append(parts, p.Owner)
	}
	if p.TrackCount > 0 {
		parts = append(parts, locales.TilesTracks(p.TrackCount))
	}
	// Read once, as the tile is made.
	hidden := ui.Untrack(func() bool { return s.tracksHidden(p) })
	s.artTileOf(key, p.Artwork, p.Title, strings.Join(parts, " · "), p.Source, false, false, !hidden, "play", locales.TilesPlay(p.Title), func(m *ui.Menu) {
		m.Item(locales.TilesOpen()).OnClick(func() {
			s.navigate(playlistPath(p.ID))
		})
		if !hidden {
			m.Item(locales.PlayerPlay()).OnClick(func() {
				s.playPlaylist(p.ID)
			})
			m.Item(locales.TilesDownload()).OnClick(func() {
				s.downloadPlaylist(p.ID)
			})
		}
		s.copyLinkItem(m, p.URL)
		s.shareItem(m, playlistShare(p))
		s.changeCoverItem(m, p)
		if p.Source == media.SourceLocal {
			s.pinItem(m, playlistMark(p))
			s.folderItems(m, playlistMark(p))
			s.playlistTagsItem(m, p)
		}
		if more != nil {
			more(m, p)
		}
	}, tileExtras{pinned: s.pinned(p.ID), moves: moves},
		func() { s.navigate(playlistPath(p.ID)) }, func() { s.playPlaylist(p.ID) })
}

// artistTile is an artist's tile, whose menu pins them while the user
// follows them.
func (s *shell) artistTile(key string, a media.Artist) {
	sub := a.Subtitle
	if sub == "" {
		sub = locales.TopbarKindArtist()
	}
	// The circle shuffles all the artist's songs, as their page's does.
	s.artTileOf(key, a.Artwork, a.Name, sub, a.Source, true, false, true, "shuffle", locales.TilesShuffle(a.Name), func(m *ui.Menu) {
		m.Item(locales.TilesOpen()).OnClick(func() {
			s.navigate(artistPath(a.ID))
		})
		m.Item(locales.PlayerPlay()).OnClick(func() {
			playArtistID(s, a.ID, false)
		})
		m.Item(locales.PlayerShuffle()).OnClick(func() {
			playArtistID(s, a.ID, true)
		})
		s.followItem(m, a)
		s.blockItem(m, a)
		s.copyLinkItem(m, a.URL)
		if s.pinned(a.ID) || s.followsArtist(a) {
			s.pinItem(m, artistMark(a))
		}
	}, tileExtras{pinned: s.pinned(a.ID)},
		func() { s.navigate(artistPath(a.ID)) }, func() { playArtistID(s, a.ID, true) })
}

func (s *shell) trackTile(key string, t media.Track, queue []media.Track) {
	s.trackTileNote(key, t, queue, "")
}

// trackTileNote is a track's tile with a line under its artists, as why a
// song is on Picked for you (#593): the song of such a tile can be hidden
// from suggestions.
func (s *shell) trackTileNote(key string, t media.Track, queue []media.Track, note string) {
	subtitle := names(t.Artists)
	if note != "" {
		subtitle = strings.Join([]string{subtitle, note}, " · ")
	}
	s.artTileOf(key, t.Artwork, t.Title, subtitle, t.Source, false, false, true, "play", locales.TilesPlay(t.Title), func(m *ui.Menu) {
		s.trackMenuOf(m, t, -1, note != "", nil)
	}, tileExtras{song: &t, current: func() bool { return s.playsNow(t.ID) }},
		func() {
			if t.Album != nil && t.Album.ID != "" {
				s.navigate(albumPath(t.Album.ID))
			} else {
				s.playFrom(queue, t)
			}
		}, func() { s.playFrom(queue, t) })
}

// playFrom plays tracks from t.
func (s *shell) playFrom(tracks []media.Track, t media.Track) {
	for i, tr := range tracks {
		if tr.ID == t.ID {
			s.p.PlayTracks(tracks, i)
			return
		}
	}
	s.p.PlayTracks([]media.Track{t}, 0)
}

// playAlbum and playPlaylist fetch what a collection holds, and play it.
func (s *shell) playAlbum(id string) {
	album := s.albumToPlay(id)
	s.playCollection(func(ctx context.Context) ([]media.Track, error) {
		a, err := album(ctx)
		return s.svc.Downloads.Snapshot().AlbumTracks(a), err
	})
}

func (s *shell) playPlaylist(id string) {
	s.playCollection(func(ctx context.Context) ([]media.Track, error) {
		p, err := s.svc.Catalog.Playlist(ctx, id)
		return p.Tracks, err
	})
}

func (s *shell) playCollection(load func(ctx context.Context) ([]media.Track, error)) {
	go func() {
		tracks, err := load(context.Background())
		s.update(func() {
			switch {
			case err != nil:
				s.tell(noticeOf(err))
			case len(tracks) == 0:
				s.tell(player.Notice{Message: locales.TilesNothingToPlay()})
			default:
				s.p.PlayAll(tracks, false)
			}
		})
	}()
}

// shelves shows shelves, each a row of tiles; a shelf's tracks play as one
// queue.
func (s *shell) shelves(key string, shelves []media.Shelf) {
	for i, sh := range shelves {
		s.itemShelf(key+"-"+count(i), sh)
	}
}

// itemShelf shows the shelf sh, keyed key: a row of its tiles, whose
// tracks play as one queue.
func (s *shell) itemShelf(key string, sh media.Shelf) { s.itemShelfAt(key, sh, s.sectionLevel()) }

// itemShelfAt is itemShelf with its title read as a heading of level, as of a
// shelf inside another.
func (s *shell) itemShelfAt(key string, sh media.Shelf, level int) {
	// What the settings hide doesn't show (explicit.go).
	sh, shows := s.shownShelf(sh)
	if !shows {
		return
	}
	// A shelf that holds more than it shows opens the rest in place, or
	// opens its playlist page (shelfmore.go).
	more := canExpandShelf(s, sh)
	if !more && isRecentShelf(sh) {
		s.shelfMore.shut(s.shelfMoreAt(key, sh))
	}
	var tracks []media.Track
	for _, it := range sh.Items {
		if it.Track != nil {
			tracks = append(tracks, *it.Track)
		}
	}
	var links func()
	if len(tracks) > 0 {
		// The buttons play what the page's buttons do: PlayAll, in order.
		links = func() {
			s.iconButton(key+"-play", "play", locales.TilesPlay(sh.Title), false, 18).OnClick(func() {
				s.p.PlayAll(tracks, false)
			})
			if len(tracks) > 1 {
				s.iconButton(key+"-shuffle", "shuffle", locales.TilesShuffle(sh.Title), false, 18).OnClick(func() {
					s.shuffled(tracks)
				})
			}
		}
	}
	if more {
		if _, isPL := morePlaylistID(sh); !isPL && s.shelfMore.expanded[s.shelfMoreAt(key, sh)] {
			s.expandedShelf(key, sh)
			return
		}
		links = s.moreLink(key, sh, links)
	}
	s.shelfWith(key, sh.Title, level, links, func() {
		s.nearShelfTiles(key, len(sh.Items), func(j int) { s.itemTile(key+"-"+count(j), sh.Items[j], tracks) })
	})
}
