package main

import (
	"context"
	"log"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// topBar holds the history arrows, the refresh button and the search box,
// then the head of the page shown once the page scrolled it away
// (topBarHead), the picture of the YouTube Music account in use while
// signed in, and the palette's button. Under a hidden title bar, it keeps
// clear of the window's controls and drags the window.
func (s *shell) topBar(c *ui.Context) {
	k := &s.lk
	bar := c.TitleBar()
	_, _, start, end := s.windowInsets(c)
	// With the sidebar at the end of the window (#588), the window's
	// buttons sit over this bar's start: it leaves them room.
	row := ui.Row(c.Key(keyTop)).Height(max(bar.Height, 48)).Shrink(0).PaddingStart(max(k.gutter, start)).PaddingEnd(end + 16).Gap(16)
	if bar.Height > 0 {
		row.DragWindow()
	}
	row.Children(func() {
		ui.Row(c).Gap(4).Children(func() {
			if s.iconButton(c, "back", "back", locales.TopbarBack(), false, 18).Disabled(!s.router.CanGoBack()).Clicked() {
				s.router.Back()
			}
			if s.iconButton(c, "forward", "forward", locales.TopbarForward(), false, 18).Disabled(!s.router.CanGoForward()).Clicked() {
				s.router.Forward()
			}
			s.refreshButton(c)
		})
		s.searchField(c)
		s.topBarHead(c)
		// The picture of the YouTube Music account in use, which switches
		// between the accounts (#684).
		s.youtubeAccountButton(c)
		palette := s.buttonBase(c.Key("palette")).Height(32).PaddingX(8).Radius(k.round(32)).Label(locales.TopbarPalette()).Cursor(ui.CursorPointer)
		ink := k.muted
		if palette.Hovered() {
			palette.Background(k.hover)
			ink = k.text
		}
		if palette.Clicked() {
			s.paletteOpen = true
		}
		palette.Children(func() {
			// Over a screen that only fingers touch, the keys say nothing
			// (#898).
			if s.showsKeys() {
				ui.Text(c, shortcutLabel("Mod+K")).FontSize(k.captionSize()).TextColor(ink)
			} else {
				ui.Icon(c, icon("more")).FontSize(18).TextColor(ink)
			}
		})
	})
}

// suggestPause is how long the typing pauses before the search box asks
// for suggestions.
const suggestPause = 180 * time.Millisecond

// searchField is the 36px outlined box that searches both services, or,
// with tonal controls, a filled one, outlined in the accent while focused. It
// suggests searches below it: what was typed, which Enter searches, then
// YouTube Music's suggestions for it, or the recent searches while it is
// empty. Below the searches come the songs, albums, artists and playlists
// YouTube Music suggests: a song plays at once, with its radio after it,
// and the others open their page. A link to what a service has opens it
// instead, with what it names as the only suggestion (links.go).
func (s *shell) searchField(c *ui.Context) {
	k := &s.lk
	// Keyed, it is the same box in the phone's layout (keyBody).
	box := ui.Row(c.Key("search-box")).Height(36).MaxWidth(520).Grow(1).Shrink(1).MinWidth(160).Gap(8).PaddingX(12).
		Radius(k.round(36)).Background(s.panelFill(k.bg)).Cursor(ui.CursorText)
	if k.pill {
		box.PaddingX(16)
	}
	if box.Clicked() {
		s.searchBox.Focus()
	}
	focused := s.searchBox.Focused(c)
	ink := k.muted
	switch {
	case focused:
		box.Border(2, k.accent)
		ink = k.text
	case k.tonal:
		box.Background(s.panelFill(k.surface2))
	default:
		box.Border(2, k.outline)
	}
	if focused && k.tonal {
		box.Background(s.panelFill(k.surface2))
	}
	search := func(q string) {
		// A link opens what it names, as one of the recent searches kept
		// before links weren't.
		if l, ok := media.ParseLink(q); ok {
			s.openLink(l)
			return
		}
		if q = strings.TrimSpace(q); q != "" {
			s.query = q
			s.forget("suggest:")
			s.navigate(searchPath(q))
			s.searchChose = true
		}
	}
	box.Children(func() {
		ui.Icon(c, icon("search")).FontSize(18).TextColor(ink)
		cb := ui.ComboboxBase(c.Key("search"), &s.query)
		if show := s.showSuggestions; show != nil && (focused || !*show) {
			cb.SetOpen(*show)
			s.showSuggestions = nil
		}
		in := keyboard(cb.Input, fieldFind).Placeholder(k.words(locales.TopbarSearchPlaceholder())).Grow(1).MinWidth(0).Bind(&s.searchBox).
			Label(locales.TopbarSearch()).FontSize(k.bodySize())
		s.finishChoice(c, in)
		changed := in.Changed()
		if changed {
			s.queryAt = c.Now()
		}
		var (
			options []string
			items   []media.Item
			linked  *app.Linked
		)
		link, isLink := media.ParseLink(s.query)
		switch {
		case !cb.Open():
		case isLink:
			linked = s.linkSuggestion(c, link)
		default:
			options, items = s.suggestions(c)
		}
		cb.Popup(func(panel ui.Element) {
			// A menu, below the box and as wide, rather than below the text:
			// a long title ends in an ellipsis rather than widen it, but in a
			// box too narrow to read one.
			b := box.Bounds()
			panel.AttachTo(box, ui.AnchorBottomStart, ui.AnchorTopStart).MarginY(6).MinWidth(b.W).MaxWidth(max(b.W, 360)).Padding(4).
				Radius(k.radiusSm).Background(k.raised).Border(1, k.border).Shadow(0, 12, 32, -8, ui.RGBA(0, 0, 0, 0.55))
			// In a window too short for them all, the rows scroll, and the
			// one the arrows reach comes into view.
			_, h := c.Size()
			ui.Scroll(c.Key("search-suggestions")).MaxHeight(max(h-b.Y-b.H-6-8-12, 120)).Children(func() {
				if linked != nil {
					s.linkedItem(c, cb, link, *linked)
				}
				for _, q := range options {
					item := cb.Item(q).Height(36).PaddingX(12).Gap(12).AlignItems(ui.Center).Radius(k.radiusSm).Cursor(ui.CursorPointer)
					ink, mark := k.text, k.muted
					if item.Highlighted() {
						item.Background(k.accent)
						ink, mark = k.accentText, k.accentText
					}
					item.Children(func() {
						ui.Icon(c, icon("search")).FontSize(14).TextColor(mark)
						ui.Text(c, q).FontSize(k.bodySize()).TextColor(ink).SingleLine().MinWidth(0)
					})
				}
				if len(options) > 0 && len(items) > 0 {
					ui.Divider(c).MarginY(4).Background(k.border)
				}
				for _, it := range items {
					s.suggestedItem(c, cb, it)
				}
			})
		})
		if v, ok := cb.Chosen(); ok {
			v = typedChoice(v, s.query, changed)
			// The choice comes as the popup closes, which then built no rows.
			if it, ok := suggestedOf(s.suggested.Items, v); ok {
				s.openSuggested(it)
				s.searchChose = true
			} else if v == linkValue && isLink {
				s.openLink(link)
			} else {
				search(v)
			}
		} else if in.Submitted() {
			// A link opens with the suggestions closed, as a choice closes
			// them: open, they would read again one that failed.
			if isLink {
				cb.SetOpen(false)
			}
			search(s.query)
		}
		// Identify a song… names what plays (identify.go).
		s.identifyButton(c)
	})
}

// finishChoice finishes a choice among the suggestions or the recent
// searches, in the frame after it, for the input in, which then holds the
// text chosen. The caret goes to the end of it: the box held none, so it
// stood at the start. On a phone the focus then leaves the box, for a point
// nothing shows, which hides the soft keyboard over the results; a
// computer's keyboard covers nothing, and keeps the focus (#1228).
func (s *shell) finishChoice(c *ui.Context, in ui.Element) {
	away := onPhone && s.phone.on
	if away {
		ui.Box(c.Key("search-away")).Absolute().Size(1, 1).Focusable().TabStop(false).AccessHidden(true).FocusRing(false).Bind(&s.searchAway)
	}
	if !s.searchChose {
		return
	}
	s.searchChose = false
	in.SetTextSelection(1<<30, 1<<30)
	if away {
		s.searchAway.Focus()
	}
}

// typedChoice is what a choice among the suggestions searches: the option
// chosen, v, or what was typed, query, when the text changed in the frame
// the choice came (#1035). A phone's keyboard composes the word typed,
// which the box's text holds only once composed, and its search key
// commits the word and presses Enter together. The box then highlights
// its first option for the text typed, but among the options of the frame
// before: those of the text before, as the recent searches shown while
// the box looked empty. Enter chose one of them, and searched it again.
func typedChoice(v, query string, changed bool) string {
	if changed {
		return query
	}
	return v
}

// suggestions are what the box suggests: the searches, what was typed,
// then up to seven of YouTube Music's suggestions for it, and up to five
// of its songs, albums, artists and playlists, asked once the typing
// pauses; or the recent searches while nothing is typed.
func (s *shell) suggestions(c *ui.Context) (searches []string, items []media.Item) {
	q := strings.TrimSpace(s.query)
	if wait := suggestPause - c.Now().Sub(s.queryAt); wait > 0 {
		c.After(wait)
	} else if l := fetch(s, "suggest:"+q, func(ctx context.Context) (media.Suggestions, error) { return s.svc.Catalog.Suggestions(ctx, q) }); l.done {
		s.suggestedFor, s.suggested = q, l.value
	}
	if q != "" {
		searches = append(searches, q)
	}
	// Those of what was typed before show until those of the text come.
	if s.suggestedFor == q || s.suggestedFor != "" && strings.HasPrefix(q, s.suggestedFor) {
		for _, v := range s.suggested.Searches {
			if len(searches) == 8 {
				break
			}
			if v = strings.TrimSpace(v); v != "" && !strings.EqualFold(v, q) {
				searches = append(searches, v)
			}
		}
		if q != "" {
			items = s.shownItems(s.suggested.Items)
			items = items[:min(len(items), 5)]
		}
	}
	// With Your library chosen, what it keeps that matches comes first
	// (#922), from the index, which waits for no service.
	if q != "" && s.searchScope == libraryScope {
		items = s.libraryMatches(q, items)
	}
	return searches, items
}

// suggestedKey is the value of an item's row among the suggestions, which
// no search typed can be.
func suggestedKey(it media.Item) string {
	id := ""
	switch {
	case it.Track != nil:
		id = it.Track.ID
	case it.Album != nil:
		id = it.Album.ID
	case it.Artist != nil:
		id = it.Artist.ID
	case it.Playlist != nil:
		id = it.Playlist.ID
	case it.Podcast != nil:
		id = it.Podcast.ID
	}
	return "\x00" + string(it.Kind) + ":" + id
}

// suggestedOf returns the item of the row chosen, value, or false when it
// is a search's.
func suggestedOf(items []media.Item, value string) (media.Item, bool) {
	for _, it := range items {
		if suggestedKey(it) == value {
			return it, true
		}
	}
	return media.Item{}, false
}

// suggestedItem is the 48px row of a song, album, artist or playlist the
// box suggests: its artwork, round for an artist, then its title over
// what it is and by whom.
func (s *shell) suggestedItem(c *ui.Context, cb ui.ComboboxParts, it media.Item) {
	title, line, art := s.suggestedLine(it)
	s.suggestedRow(c, cb, suggestedKey(it), it, title, line, art)
}

// suggestedRow is the row of it, of value, whose words are title over
// line, and whose artwork is art.
func (s *shell) suggestedRow(c *ui.Context, cb ui.ComboboxParts, value string, it media.Item, title, line string, art []media.Image) {
	k := &s.lk
	key := suggestedKey(it)
	item := cb.Item(value).Height(48).PaddingX(8).Gap(12).AlignItems(ui.Center).Radius(k.radiusSm).Cursor(ui.CursorPointer).
		Label(locales.TopbarSuggestedLabel(title, line))
	ink, mark := k.text, k.muted
	if item.Highlighted() {
		item.Background(k.accent)
		ink, mark = k.accentText, k.accentText
	}
	item.Children(func() {
		s.cover(c, "suggested-art"+key, art, 32, it.Artist != nil)
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, title).FontSize(k.bodySize()).TextColor(ink).SingleLine().MinWidth(0)
			ui.Text(c, line).FontSize(k.captionSize()).TextColor(mark).SingleLine().MinWidth(0)
		})
	})
}

// suggestedLine is the title of an item the box suggests, what it is and
// by whom, as "Song · Daft Punk", and its artwork.
func (s *shell) suggestedLine(it media.Item) (title, line string, art []media.Image) {
	k := &s.lk
	kind, by := "", ""
	switch {
	case it.Track != nil:
		t := it.Track
		title, art, by = t.Title, t.Artwork, names(t.Artists)
		switch {
		case t.IsEpisode():
			kind = locales.TopbarKindEpisode()
		case t.Video:
			kind = locales.TopbarKindVideo()
		default:
			kind = locales.TopbarKindSong()
		}
	case it.Album != nil:
		a := it.Album
		title, art, by = a.Title, a.Artwork, names(a.Artists)
		switch a.Kind {
		case media.AlbumKindSingle:
			kind = locales.TopbarKindSingle()
		case media.AlbumKindEP:
			kind = locales.TopbarKindEP()
		default:
			kind = locales.TopbarKindAlbum()
		}
	case it.Artist != nil:
		title, art, kind = it.Artist.Name, it.Artist.Artwork, locales.TopbarKindArtist()
	case it.Playlist != nil:
		p := it.Playlist
		title, art, kind, by = p.Title, p.Artwork, locales.TopbarKindPlaylist(), p.Owner
	case it.Podcast != nil:
		p := it.Podcast
		title, art, kind, by = p.Title, p.Artwork, locales.TopbarKindPodcast(), names(p.Authors)
	}
	line = k.words(kind)
	if by != "" {
		line += " · " + by
	}
	return title, line, art
}

// typeSearch has the search box hold text as typed, with the focus and
// its suggestions showing, for capture mode.
func (s *shell) typeSearch(text string) {
	show := true
	s.query, s.queryAt, s.showSuggestions = text, time.Now(), &show
	s.searchBox.Focus()
}

// chooseSuggested chooses the first song, video, album, artist or
// playlist the box suggests, of kind, as a click would, closing them, for
// capture mode.
func (s *shell) chooseSuggested(kind string) {
	for _, it := range s.suggested.Items {
		_, line, _ := s.suggestedLine(it)
		if strings.HasPrefix(strings.ToLower(line), kind) {
			show := false
			s.showSuggestions = &show
			s.openSuggested(it)
			return
		}
	}
	log.Printf("mixmusic: capture: no %s among the suggestions", kind)
}

// openSuggested plays a song the box suggested at once, with its radio
// after it, or opens the page of an album, artist or playlist.
func (s *shell) openSuggested(it media.Item) {
	if it.Track != nil {
		s.p.PlayWithRadio(*it.Track)
		return
	}
	if path := itemPath(it); path != "" {
		s.navigate(path)
	}
}
