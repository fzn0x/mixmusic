package main

import (
	"context"
	"math"
	"strings"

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
// 1040px, two columns under a 640px pane, half the theme's gap apart.
func (s *shell) tileGrid(c *ui.Context, tiles func(columns int)) {
	columns := 4
	if s.paneWidth(c) < 640 {
		columns = 2
	}
	k := &s.lk
	ui.Grid(c).Columns(columns).GapX(k.gap/2).GapY(k.gap/2).MaxWidth(1040).Margin(0, 0, k.sections()).Children(func() { tiles(columns) })
}

// flatTile is a tile of the user's own, as "Liked songs". In the Tiles
// layout it is a flat field of one tile colour with a lowercase light
// title at its top left and a small caption at its foot; art, when given,
// prints faintly under the words. In the layouts of cards it is a card
// (cardTile). It returns whether it was clicked.
func (s *shell) flatTile(c *ui.Context, key string, tone int, span tileSpan, columns int, title, caption, label string, glyph *ui.SVG, art []media.Image) bool {
	k := &s.lk
	if columns < 4 && span.cols > 1 {
		span.cols = min(span.cols, columns)
	}
	t := s.buttonBase(c.Key(key)).ColumnSpan(span.cols).RowSpan(span.rows).MinHeight(150).Radius(k.radius).
		Label(label).Cursor(ui.CursorPointer).Clip()
	if k.moves() {
		s.pressMotion(t, 0.97)
	} else if t.Pressed() {
		t.Scale(0.97, 0.97)
	}
	large := span.cols > 1 && span.rows > 1
	pane := s.paneWidth(c)
	size := min(max(24, 0.034*pane), 38) * k.scale
	if large {
		size = min(max(32, 0.056*pane), 60) * k.scale
	}
	leading := float32(0.95)
	if k.headings != headingsLight {
		// Smaller, and as written: Material's headline sizes.
		size, leading = min(max(20, 0.022*pane), 28)*k.scale, 1.1
		if large {
			size = min(max(28, 0.036*pane), 44) * k.scale
		}
	}
	if k.cards {
		s.cardTile(c, t, tone, large, k.words(title), caption, glyph, art, size)
		return t.Clicked()
	}
	t.Padding(16).AlignItems(ui.Start).Justify(ui.SpaceBetween).Column().Background(k.tile(tone))
	shows := len(art) > 0 && s.inView(c, t)
	t.Children(func() {
		if !shows {
			// Nothing to print under the words.
		} else if b := s.art.get(c, artworkURL(art, 600), 600); b != nil {
			ui.Image(c, b).Absolute().Top(0).Right(0).Bottom(0).Left(0).Fit(ui.Cover).Grayscale().Opacity(0.22)
		}
		if texture, ink := k.fx.texture, k.tileText; texture != "" {
			ui.Box(c).Absolute().Top(0).Right(0).Bottom(0).Left(0).PassThrough().
				Draw(func(p *ui.Painter, r ui.Rect) { paintTexture(p, r, texture, ink) })
		}
		ui.Text(c, k.words(title)).FontSize(size).FontWeight(k.titleWeight()).Font(k.display).LineHeight(leading).
			LetterSpacing(k.tracking(-0.02, size)).TextColor(k.tileText)
		if caption != "" {
			ui.Text(c, caption).FontSize(k.smallSize()).TextColor(k.tileText).MaxWidthPercent(66).MaxLines(4)
		}
	})
	return t.Clicked()
}

// cardTile fills t, a tile of the user's own, as the layouts of cards
// show one: a card as the covers' are, a step lighter while hovered. Art
// fills its right side as it is, beside the title and a play button over
// the caption; without art, glyph shows in a shape of tile colour tone,
// over the title of size and the caption.
func (s *shell) cardTile(c *ui.Context, t ui.Element, tone int, large bool, title, caption string, glyph *ui.SVG, art []media.Image, size float32) {
	k := &s.lk
	fill := k.surface
	if hovers(c, t) {
		fill = k.surface2
	}
	t.Background(fill)
	pad := max(16, 1.25*k.gap)
	heading := func() {
		ui.Text(c, title).FontSize(size).FontWeight(k.titleWeight()).Font(k.display).LineHeight(1.1).
			LetterSpacing(k.tracking(-0.02, size)).TextColor(k.text)
	}
	t.Column().AlignItems(ui.Start).Justify(ui.SpaceBetween).Padding(pad)
	if len(art) > 0 {
		shows := s.inView(c, t)
		t.Children(func() {
			heading()
			ui.Row(c).Gap(16).AlignItems(ui.End).MinWidth(0).Children(func() {
				const side = 136
				frame := ui.Box(c).Size(side, side).Shrink(0).Radius(k.radiusSm).Background(k.surface3).Clip()
				frame.Children(func() {
					if !shows {
						return
					}
					if b := s.art.get(c, artworkURL(art, 300), 300); b != nil {
						ui.Image(c, b).Size(side, side).Fit(ui.Cover)
					}
				})
				ui.Column(c).Gap(12).MinWidth(0).AlignItems(ui.Start).Children(func() {
					k.labelWeight(ui.Text(c, caption).FontSize(k.bodySize()).TextColor(k.text).MaxLines(3))
					ui.Box(c).Size(44, 44).Radius(k.round(44)).Background(k.accent).Center().Children(func() {
						ui.Icon(c, icon("play")).FontSize(18).TextColor(k.accentText)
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
		ui.Box(c).Size(badge, badge).Radius(k.round(badge)).Background(k.tile(tone)).Center().Children(func() {
			ui.Icon(c, glyph).FontSize(badge / 2).TextColor(k.tileText)
		})
		ui.Column(c).Gap(4).Children(func() {
			heading()
			if caption != "" {
				ui.Text(c, caption).FontSize(k.smallSize()).TextColor(k.muted).MaxLines(2)
			}
		})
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
// circle. It tells whether it was opened or its play circle clicked. In a
// theme of filled cards, it is a card, a step lighter while hovered.
func (s *shell) artTile(c *ui.Context, key string, art []media.Image, title, subtitle string, source media.Source, round, active, playable bool, menu func(m *ui.Menu)) (open, play bool) {
	return s.artTileWith(c, key, art, title, subtitle, source, round, active, playable, "play", locales.TilesPlay(title), menu)
}

// artTileWith is artTile with the icon and the label of its circle: the
// label, with the title after it, is what screen readers hear.
func (s *shell) artTileWith(c *ui.Context, key string, art []media.Image, title, subtitle string, source media.Source, round, active, playable bool, circle, circleLabel string, menu func(m *ui.Menu)) (open, play bool) {
	return s.artTileOf(c, key, art, title, subtitle, source, round, active, playable, circle, circleLabel, menu, tileExtras{})
}

// tileExtras are what a tile of the user's library adds to an art tile:
// the mark of a pin, and moves, which lets the user move the tile
// (libraryorder.go); and what a song's adds.
type tileExtras struct {
	pinned bool
	moves  func(tile ui.Element)
	// badge is a count the cover shows at its corner, when not 0: a
	// show's new episodes (#647).
	badge int
	// song is the song of a song's tile, whose play circle has the queue's
	// buttons beside it (queuebutton.go).
	song *media.Track
}

// artTileOf is artTileWith with the extras x.
func (s *shell) artTileOf(c *ui.Context, key string, art []media.Image, title, subtitle string, source media.Source, round, active, playable bool, circle, circleLabel string, menu func(m *ui.Menu), x tileExtras) (open, play bool) {
	k := &s.lk
	size := k.cover
	label := title
	if x.pinned {
		label = locales.LibraryPinnedTile(title)
	}
	tile := s.buttonBase(c.Key(key)).Width(k.tileWidth()).Shrink(0).Column().AlignItems(ui.Start).Gap(8).Label(label).Cursor(ui.CursorPointer)
	if menu != nil {
		tile.ContextMenu(menu)
	}
	if x.moves != nil {
		x.moves(tile)
	}
	open = tile.Clicked()
	hovered := hovers(c, tile)
	if pad := k.cardPad(); pad > 0 {
		fill := k.surface
		if hovered {
			fill = k.surface2
		}
		tile.Padding(pad, pad, pad+4).Radius(k.radiusSm + pad).Background(fill)
	}
	// The play circle rises into place on the theme's spring as the
	// pointer comes, and sinks as it goes.
	rise := float32(0)
	if hovered {
		rise = 1
	}
	if k.moves() && (hovered || !tile.Settled("play")) {
		rise = tile.AnimateTo("play", rise, k.spring(true))
	}
	// A finger has no pointer to bring the circle: on a phone it stays,
	// and the queue's buttons are in the menu a long press opens (#891).
	playRise := rise
	if onPhone {
		playRise = 1
	}
	// A tile that moves drags: on a phone its cover and words take the
	// tap, so that a swipe from them scrolls (#1257).
	body := func() {
		frame := ui.Box(c).Size(size, size).Shrink(0)
		frame.Children(func() {
			s.cover(c, key+"-cover", art, size, round)
			if active {
				ui.Box(c).Absolute().Top(0).Left(0).Size(size, size).InsetShadow(0, 0, 0, 3, k.accent).Radius(k.radiusSm)
			}
			if x.badge > 0 {
				s.tileBadge(c, x.badge)
			}
			if x.song != nil {
				s.songTileButtons(c, tile, key, *x.song, rise)
			}
			if playable && playRise > 0.01 {
				p := s.buttonBase(c.Key(key+"-play")).Size(42, 42).Radius(21).Background(k.accent).Absolute().End(8).Bottom(8).
					Label(circleLabel).Cursor(ui.CursorPointer)
				if playRise < 1 {
					p.Translate(0, 12*(1-playRise)).Opacity(min(1, playRise))
				}
				if p.Clicked() {
					play = true
				}
				p.Children(func() { ui.Icon(c, icon(circle)).FontSize(18).TextColor(k.accentText) })
			}
		})
		ui.Column(c).Width(size).Gap(2).Children(func() {
			k.labelWeight(ui.Text(c, title).FontSize(k.bodySize()).SingleLine())
			ui.Row(c).Gap(6).MinWidth(0).Children(func() {
				if x.pinned {
					s.pinMark(c)
				}
				s.sourceMark(c, source, false)
				ui.Text(c, subtitle).FontSize(k.smallSize()).TextColor(k.muted).SingleLine().MinWidth(0)
			})
		})
	}
	tile.Children(func() {
		if x.moves == nil {
			body()
		} else if s.dragFace(c, key+"-face", label, func(face ui.Element) { face.Column().AlignItems(ui.Start).Gap(8) }, body) {
			open = true
		}
	})
	return open && !play, play
}

// tileBadge is a count at the top end of a tile's cover, in the accent.
func (s *shell) tileBadge(c *ui.Context, n int) {
	k := &s.lk
	label := locales.PodcastsNewCount(n)
	ui.Box(c).Absolute().Top(8).End(8).Height(24).MinWidth(24).PaddingX(7).Radius(12).Background(k.accent).Center().
		Label(label).Tooltip(label).Children(func() {
		ui.Text(c, numeral(n)).FontSize(k.captionSize()).FontWeight(700).FontFeatures("tnum").TextColor(k.accentText).SingleLine().AccessHidden(true)
	})
}

// shelf is a titled row of tiles that scrolls sideways.
func (s *shell) shelf(c *ui.Context, key, title string, tiles func()) {
	s.shelfWith(c, key, title, nil, tiles)
}

// shelfWith is a shelf with links in its title's row, as to make what it
// shows. Its arrows scroll it by most of its width.
func (s *shell) shelfWith(c *ui.Context, key, title string, links, tiles func()) {
	k := &s.lk
	// A shelf of each page keeps its own place: two pages of a kind show
	// at once as one slides in.
	at := s.pagePath + " " + key
	st := s.shelfScroll[at]
	if st == nil {
		st = &ui.ScrollState{}
		s.shelfScroll[at] = st
	}
	step := 0.8 * (s.paneWidth(c) - 2*k.gutter)
	col := ui.Column(c.Key(key)).Margin(0, 0, k.sections())
	if s.shelfMore.reveal == at {
		// A shelf turned back into its row from under its grid shows
		// again, scrolled to as little as shows it whole (#1372); its
		// More, when it takes the focus, shows with it.
		s.shelfMore.reveal = ""
		col.ScrollIntoView()
	}
	if h, far := s.farFromView(c, "shelf "+at, col); far {
		col.Height(h) // its tiles build once it nears the view
		return
	}
	col.Children(func() {
		s.sectionHead(c, title, func() {
			if links != nil {
				links()
			}
			if s.iconButton(c, key+"-back", "back", locales.TilesScrollBack(title), false, 18).Clicked() {
				st.ScrollTo(max(st.X-step, 0), 0, ui.Smooth)
			}
			if s.iconButton(c, key+"-on", "forward", locales.TilesScrollOn(title), false, 18).Clicked() {
				st.ScrollTo(min(st.X+step, st.MaxX), 0, ui.Smooth)
			}
		})
		ui.ScrollHorizontal(c).TrackScroll(st).Gap(k.gap).Padding(0, 0, 12).Children(tiles)
	})
}

// itemTile shows any item of a shelf; tracks are the shelf's, which play
// in order.
func (s *shell) itemTile(c *ui.Context, key string, it media.Item, tracks []media.Track) {
	switch {
	case it.Album != nil:
		s.albumTile(c, key, *it.Album)
	case it.Playlist != nil:
		s.playlistTile(c, key, *it.Playlist)
	case it.Artist != nil:
		s.artistTile(c, key, *it.Artist)
	case it.Podcast != nil:
		s.podcastTile(c, key, *it.Podcast)
	case it.Track != nil:
		s.trackTileNote(c, key, *it.Track, tracks, it.Note)
	}
}

func (s *shell) albumTile(c *ui.Context, key string, a media.Album) { s.albumTileWith(c, key, a, nil) }

// albumTileWith is an album's tile whose menu more ends, if set.
func (s *shell) albumTileWith(c *ui.Context, key string, a media.Album, more func(m *ui.Menu)) {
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
		if m.Item(locales.TilesOpen()).Chosen() {
			s.openAlbum(a.ID)
		}
		if m.Item(locales.PlayerPlay()).Chosen() {
			s.playAlbum(a.ID)
		}
		if a.Source != media.SourceLocal && !media.Owned(a.Source) && m.Item(locales.TilesDownload()).Chosen() {
			s.downloadAlbum(a.ID)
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
	open, play := s.artTileOf(c, key, a.Artwork, a.Title, strings.Join(parts, " · "), a.Source, false, false, true,
		"play", locales.TilesPlay(a.Title), menu, tileExtras{pinned: s.pinned(a.ID)})
	switch {
	case play:
		s.playAlbum(a.ID)
	case open:
		s.openAlbum(a.ID)
	}
}

func (s *shell) playlistTile(c *ui.Context, key string, p media.Playlist) {
	s.playlistTileWith(c, key, p, nil)
}

// playlistTileWith is a playlist's tile whose menu more ends, if set.
func (s *shell) playlistTileWith(c *ui.Context, key string, p media.Playlist, more func(m *ui.Menu, p media.Playlist)) {
	s.playlistTileOf(c, key, p, more, nil)
}

// playlistTileOf is playlistTileWith, which moves lets the user move, if
// set (tileExtras). A mix's menu pins it, or unpins it, puts it in a
// folder of the sidebar (railfolders.go) and tags it (librarytags.go).
func (s *shell) playlistTileOf(c *ui.Context, key string, p media.Playlist, more func(m *ui.Menu, p media.Playlist), moves func(tile ui.Element)) {
	var parts []string
	if p.Owner != "" {
		parts = append(parts, p.Owner)
	}
	if p.TrackCount > 0 {
		parts = append(parts, locales.TilesTracks(p.TrackCount))
	}
	hidden := s.tracksHidden(p)
	open, play := s.artTileOf(c, key, p.Artwork, p.Title, strings.Join(parts, " · "), p.Source, false, false, !hidden, "play", locales.TilesPlay(p.Title), func(m *ui.Menu) {
		if m.Item(locales.TilesOpen()).Chosen() {
			s.navigate(playlistPath(p.ID))
		}
		if !hidden && m.Item(locales.PlayerPlay()).Chosen() {
			s.playPlaylist(p.ID)
		}
		if !hidden && m.Item(locales.TilesDownload()).Chosen() {
			s.downloadPlaylist(p.ID)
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
	}, tileExtras{pinned: s.pinned(p.ID), moves: moves})
	switch {
	case play:
		s.playPlaylist(p.ID)
	case open:
		s.navigate(playlistPath(p.ID))
	}
}

// artistTile is an artist's tile, whose menu pins them while the user
// follows them.
func (s *shell) artistTile(c *ui.Context, key string, a media.Artist) {
	sub := a.Subtitle
	if sub == "" {
		sub = locales.TopbarKindArtist()
	}
	// The circle shuffles all the artist's songs, as their page's does.
	open, shuffle := s.artTileOf(c, key, a.Artwork, a.Name, sub, a.Source, true, false, true, "shuffle", locales.TilesShuffle(a.Name), func(m *ui.Menu) {
		if m.Item(locales.TilesOpen()).Chosen() {
			s.navigate(artistPath(a.ID))
		}
		if m.Item(locales.PlayerPlay()).Chosen() {
			playArtistID(s, a.ID, false)
		}
		if m.Item(locales.PlayerShuffle()).Chosen() {
			playArtistID(s, a.ID, true)
		}
		s.followItem(m, a)
		s.blockItem(m, a)
		s.copyLinkItem(m, a.URL)
		if s.pinned(a.ID) || s.followsArtist(a) {
			s.pinItem(m, artistMark(a))
		}
	}, tileExtras{pinned: s.pinned(a.ID)})
	switch {
	case shuffle:
		playArtistID(s, a.ID, true)
	case open:
		s.navigate(artistPath(a.ID))
	}
}

func (s *shell) trackTile(c *ui.Context, key string, t media.Track, queue []media.Track) {
	s.trackTileNote(c, key, t, queue, "")
}

// trackTileNote is a track's tile with a line under its artists, as why a
// song is on Picked for you (#593): the song of such a tile can be hidden
// from suggestions.
func (s *shell) trackTileNote(c *ui.Context, key string, t media.Track, queue []media.Track, note string) {
	cur, ok := s.st.Current()
	active := ok && cur.Track.ID == t.ID
	subtitle := names(t.Artists)
	if note != "" {
		subtitle = strings.Join([]string{subtitle, note}, " · ")
	}
	open, play := s.artTileOf(c, key, t.Artwork, t.Title, subtitle, t.Source, false, active, true, "play", locales.TilesPlay(t.Title), func(m *ui.Menu) {
		s.trackMenuOf(m, t, -1, note != "")
	}, tileExtras{song: &t})
	switch {
	case play:
		s.playFrom(queue, t)
	case open && t.Album != nil && t.Album.ID != "":
		s.navigate(albumPath(t.Album.ID))
	case open:
		s.playFrom(queue, t)
	}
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
		return a.Tracks, err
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
				s.notes = append(s.notes, noticeOf(err))
			case len(tracks) == 0:
				s.notes = append(s.notes, player.Notice{Message: locales.TilesNothingToPlay()})
			default:
				s.p.PlayAll(tracks, false)
			}
		})
	}()
}

// shelves shows shelves, each a row of tiles; a shelf's tracks play as one
// queue.
func (s *shell) shelves(c *ui.Context, key string, shelves []media.Shelf) {
	for i, sh := range shelves {
		s.itemShelf(c, key+"-"+count(i), sh)
	}
}

// itemShelf shows the shelf sh, keyed key: a row of its tiles, whose
// tracks play as one queue.
func (s *shell) itemShelf(c *ui.Context, key string, sh media.Shelf) {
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
			if s.iconButton(c, key+"-play", "play", locales.TilesPlay(sh.Title), false, 18).Clicked() {
				s.p.PlayAll(tracks, false)
			}
			if len(tracks) > 1 && s.iconButton(c, key+"-shuffle", "shuffle", locales.TilesShuffle(sh.Title), false, 18).Clicked() {
				s.shuffled(tracks)
			}
		}
	}
	if more {
		if _, isPL := morePlaylistID(sh); !isPL && s.shelfMore.expanded[s.shelfMoreAt(key, sh)] {
			s.expandedShelf(c, key, sh)
			return
		}
		links = s.moreLink(c, key, sh, links)
	}
	s.shelfWith(c, key, sh.Title, links, func() {
		// The tiles far to either side take their room, and build nothing.
		n := len(sh.Items)
		from, to := s.nearTiles(c, key, n)
		step := s.lk.tileWidth() + s.lk.gap
		if from > 0 {
			ui.Box(c).Width(float32(from)*step - s.lk.gap).Shrink(0)
		}
		for j := from; j < to; j++ {
			s.itemTile(c, key+"-"+count(j), sh.Items[j], tracks)
		}
		if to < n {
			ui.Box(c).Width(float32(n-to)*step - s.lk.gap).Shrink(0)
		}
	})
}

// nearTiles returns the tiles, of the n art tiles of the shelf keyed key,
// that showed in the frame before, or within the pane's width of them. A
// shelf that scrolled since asks for another frame, as followMoves does.
func (s *shell) nearTiles(c *ui.Context, key string, n int) (from, to int) {
	at := s.pagePath + " " + key
	x := float32(0)
	if st := s.shelfScroll[at]; st != nil {
		x = st.X
	}
	s.moved(c, "tiles "+at, x)
	w, step := s.paneWidth(c), s.lk.tileWidth()+s.lk.gap
	from = min(max(int((x-w)/step), 0), n)
	to = min(max(int(math.Ceil(float64((x+2*w)/step))), from), n)
	return from, to
}

// nearShelfTiles builds, of the n art tiles of the shelf keyed key, those
// near the view (nearTiles) with tile, which is given each one's place:
// those far to either side take their room, and build nothing.
func (s *shell) nearShelfTiles(c *ui.Context, key string, n int, tile func(i int)) {
	from, to := s.nearTiles(c, key, n)
	step := s.lk.tileWidth() + s.lk.gap
	if from > 0 {
		ui.Box(c).Width(float32(from)*step - s.lk.gap).Shrink(0)
	}
	for i := from; i < to; i++ {
		tile(i)
	}
	if to < n {
		ui.Box(c).Width(float32(n-to)*step - s.lk.gap).Shrink(0)
	}
}
