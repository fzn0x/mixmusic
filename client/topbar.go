package main

import (
	"context"
	"log"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// topBar holds the history arrows, the refresh button and the search box,
// then the head of the page shown once the page scrolled it away
// (topBarHead), the picture of the YouTube Music account in use while
// signed in, and the palette's button. Under a hidden title bar, it keeps
// clear of the window's controls and drags the window.
func (s *shell) topBar() {
	c := ui.Current()
	k := &s.lk
	bar := c.TitleBar()
	// With the sidebar at the end of the window (#588), the window's
	// buttons sit over this bar's start: it leaves them room.
	insets := func() (start, end float32) {
		s.prefs.Get()
		_, _, start, end = s.windowInsets()
		return start, end
	}
	row := ui.Row().Key(keyTop).Style(style.Height(s.topBarHeight), style.NoShrink(true),
		style.PaddingStart(func() float32 { start, _ := insets(); return max(k.gutter, start) }),
		style.PaddingEnd(func() float32 { _, end := insets(); return end + 16 }), style.Gap(16))
	if bar.Peek().Height > 0 {
		row.DragWindow()
	} else if s.underBars() {
		takesPresses(row)
	}
	if s.underBars() {
		// Over the pages, which run under it, and their glass (topGlass).
		row.Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.ZIndex(1))
	}
	row.Children(func() {
		ui.Row().Style(style.Gap(4)).Children(func() {
			s.iconButton("back", "back", locales.TopbarBack(), false, 18).Disabled(func() bool { return !s.router.CanGoBack() }).OnClick(func() {
				s.router.Back()
			})
			s.iconButton("forward", "forward", locales.TopbarForward(), false, 18).Disabled(func() bool { return !s.router.CanGoForward() }).OnClick(func() {
				s.router.Forward()
			})
			s.refreshButton()
		})
		s.searchField()
		s.topBarHead()
		// The picture of the YouTube Music account in use, which switches
		// between the accounts (#684).
		s.youtubeAccountButton()
		palette := s.buttonBase().Key("palette").Style(k.oneLine(32), style.Padding(0, 8, 0, 8), style.Cursor(style.CursorPointer), s.hover(style.Background(k.hover))).Label(locales.TopbarPalette())
		hov := ui.NewSignal(false)
		s.rowHover(palette, hov)
		ink := func() style.Color {
			if hov.Get() {
				return k.text
			}
			return k.muted
		}
		palette.OnClick(func() {
			s.paletteOpen.Set(true)
		})
		palette.Children(func() {
			// Over a screen that only fingers touch, the keys say nothing
			// (#898).
			ui.Show(func() bool { s.viewVer.Get(); return s.showsKeys() }, func() {
				ui.Text(shortcutLabel("Mod+K")).Style(style.FontSize(k.captionSize()), style.TextColor(ink))
			}, func() {
				ui.Icon(icon("more")).Style(style.FontSize(18), style.TextColor(ink))
			})
		})
	})
}

// suggestPause is how long the typing pauses before the search box asks
// for suggestions.
const suggestPause = 180 * time.Millisecond

// searchText is what the search box holds, as a signal; s.query keeps it
// too, for what reads it in handlers.
func (s *shell) searchText() *ui.Signal[string] {
	if s.queryText == nil {
		s.queryText = ui.NewSignal(s.query)
		s.queryTyped = ui.NewSignal(s.query)
	}
	return s.queryText
}

// sameField has field, the text field name of the window's, take the focus
// of the one it stands in for as the window is laid out again, for a phone
// or a computer: the user types on (#896).
func (s *shell) sameField(name string, field ui.Element) {
	// One whose page went before this one was made (keepField), but not under
	// the full-screen lyrics.
	typing := s.here.typing == name && !s.stageOpen().Peek()
	if was, ok := s.fields[name]; typing || ok && was.Valid() && was.Focused() {
		field.AutoFocus(ui.FocusOptions{PreventScroll: true})
	}
	if s.fields == nil {
		s.fields = map[string]ui.Element{}
	}
	s.fields[name] = field
}

// searchField is the 36px outlined box that searches both services, or,
// with tonal controls, a filled one, outlined in the accent while focused. It
// suggests searches below it: what was typed, which Enter searches, then
// YouTube Music's suggestions for it, or the recent searches while it is
// empty. Below the searches come the songs, albums, artists and playlists
// YouTube Music suggests: a song plays at once, with its radio after it,
// and the others open their page. A link to what a service has opens it
// instead, with what it names as the only suggestion (links.go).
func (s *shell) searchField() {
	c := ui.Current()
	// Keyed, it is the same box in the phone's layout (keyBody).
	k := &s.lk
	text := s.searchText()
	box := ui.Row().Key("search-box").Style(style.Height(k.tall(36, k.bodySize())), style.MaxWidth(520), style.Grow(1), style.Shrink(1), style.MinWidth(160), style.Gap(8), style.Padding(0, 12, 0, 12), style.Radius(k.round(k.tall(36, k.bodySize()))), style.Cursor(style.CursorText))
	if k.pill {
		box.Style(style.Padding(0, 16, 0, 16))
	}
	landmark(box, ui.RoleSearch, locales.TopbarSearch())
	box.OnClick(func() {
		s.searchBox.Focus()
	})
	k.rimmed(box)
	focused := func() bool { return s.searchBox.Valid() && s.searchBox.Focused() }
	k.fieldEdge(box, focused, k.round(36))
	box.Style(style.Background(func() style.Color {
		s.prefs.Get()
		if k.tonal {
			return s.panelFill(k.surface2)
		}
		return s.panelFill(k.bg)
	}), style.BorderWidth(func() float32 {
		if focused() || !k.tonal {
			return 2
		}
		return 0
	}), style.BorderColor(func() style.Color {
		if focused() {
			return k.accent
		}
		return k.outline
	}))
	box.Children(func() {
		ui.Icon(icon("search")).Style(style.FontSize(18), style.TextColor(func() style.Color {
			if focused() {
				return k.text
			}
			return k.muted
		}))
		cb := ui.ComboboxBase(text)
		cb.Input = s.keyboardIn(cb.Input, fieldFind).Placeholder(k.words(locales.TopbarSearchPlaceholder()))
		cb.Input.Key("search")
		s.sameField("search", cb.Input.Element)
		s.searchCombo, s.searchIn = cb, cb.Input
		cb.Input.OnFocus(func(in bool) {
			if !in {
				s.goes.to = "" // the user went on to something else (goesOn)
			}
		})
		ui.Watch(s.router.Location, func(_, _ string) {
			if !s.searches(s.goes.to) {
				s.goes.to = ""
			}
		})
		// What was typed, after the typing paused, is what the suggestions
		// ask for.
		var later func()
		cb.Input.OnChange(func() {
			if later != nil {
				later()
			}
			// As it is by then: a choice has the box hold the row's value first.
			later = c.After(suggestPause, func() { s.queryTyped.Set(text.Peek()) })
		})
		ui.OnCleanup(func() {
			if later != nil {
				later()
			}
		})
		ui.Watch(text.Get, func(v, _ string) { s.query = v })
		cb.Input.OnSubmit(func() {
			// A link opens with the suggestions closed, as a choice closes
			// them: open, they would read again one that failed.
			if _, isLink := media.ParseLink(text.Peek()); isLink {
				cb.SetOpen(false)
			}
			s.searchFor(text.Peek())
		})
		cb.Input.Style(style.Grow(1), style.MinWidth(0), style.FontSize(k.bodySize())).Ref(&s.searchBox).Label(locales.TopbarSearch())
		s.finishChoice(cb.Input)
		var shown []string // the suggestions' values, from the top
		remoteLeavesSearch(cb, text, func() []string { return shown })
		cb.Popup(func(panel ui.Element) {
			// A menu, below the box and as wide, rather than below the text:
			// a long title ends in an ellipsis rather than widen it, but in a
			// box too narrow to read one, unless it is a phone's, which spans
			// the window. at follows where the box is, from the first frame
			// on: its Size is none in that one, and tells no move.
			at := ui.NewSignal(box.LayoutBounds())
			ui.AfterFrame(func() { at.Set(box.LayoutBounds()) })
			wide, window := panel.Size(), c.Size()
			rtl := lineWay() == ui.RightToLeft
			panel.Style(style.MarginY(6), style.X(func() float32 {
				return suggestShift(at.Get(), cb.Input.LayoutBounds(), max(at.Get().W, wide.Get().Width), window.Get().Width, rtl)
			}), style.MinWidth(func() float32 { return at.Get().W }), style.MaxWidth(func() float32 {
				if window.Get().Width < phoneWidth {
					return at.Get().W
				}
				return max(at.Get().W, 360)
			}), style.Padding(4), style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 32, Spread: -8, Color: style.RGBA(0, 0, 0, 0.55)}))
			s.menuFace(panel)
			// In a window too short for them all, the rows scroll, and the
			// one the arrows reach comes into view.
			found := ui.ScrollView().Key("search-suggestions").Style(style.MaxHeight(func() float32 {
				b := box.LayoutBounds()
				return max(window.Get().Height-b.Y-b.H-6-8-12, 120)
			}))
			s.readsOver(namedOver(found, locales.TopbarSearch))
			found.Children(func() {
				ui.Dynamic(func() {
					link, isLink := media.ParseLink(text.Get())
					var (
						options []string
						items   []media.Item
					)
					shown = shown[:0]
					if isLink {
						if linked := s.linkSuggestion(link); linked != nil {
							s.linkedItem(cb, link, *linked)
							shown = append(shown, linkValue)
						}
					} else {
						options, items = s.suggestions()
						shown = append(shown, options...)
					}
					for _, q := range options {
						item := cb.Item(q).Style(style.Height(k.tall(36, k.bodySize())), style.Padding(0, 12), style.Gap(12), style.Align(style.Center), style.Radius(k.radiusSm), style.Cursor(style.CursorPointer),
							style.Background(s.suggestFill(cb, q)))
						item.OnClick(func() { s.searchFor(q) })
						ink, mark := s.suggestInk(cb, q)
						item.Children(func() {
							ui.Icon(icon("search")).Style(style.FontSize(14), style.TextColor(mark))
							ui.Text(q).Style(style.FontSize(k.bodySize()), style.TextColor(ink), style.SingleLine(true), style.MinWidth(0))
						})
					}
					if len(options) > 0 && len(items) > 0 {
						ui.Divider().Style(style.Margin(4, 0, 4, 0), style.Background(k.border))
					}
					for _, it := range items {
						s.suggestedItem(cb, it)
						shown = append(shown, suggestedKey(it))
					}
				})
			})
		}, ui.Placement{Side: ui.SideBottom, Align: style.Start, Offset: 10})
		// Identify a song… names what plays (identify.go).
		if !onPhone || television() {
			s.identifyButton()
			return
		}
		// A finger clears what was typed at once, and types on (#1588), with a
		// button in Identify's place, for which a narrow tablet's box has the
		// room. A computer's keyboard selects it, and a TV's remote passes one
		// button less. A phone's keyboard composes the word typed, which text
		// holds only once composed (typedChoice).
		holds := ui.NewMemo(func() bool { return text.Get() != "" || cb.Input.Composing() })
		ui.Show(func() bool { return !holds.Get() }, s.identifyButton)
		ui.Show(holds.Get, func() {
			s.iconButton("search-clear", "close", locales.TopbarSearchClear(), false, 16).Style(style.Width(28), style.Height(28), style.HitSlop(4, 8)).KeepFocus().OnClick(func() {
				// A finger's tap leaves the focus in the box (KeepFocus), and the
				// keyboard up: MyGo takes it off as the button goes away. A
				// screen reader's click may come from elsewhere.
				s.searchBox.Focus()
				// What is composed goes too, which text doesn't hold.
				cb.Input.ReplaceText(0, 1<<30, "")
				if later != nil {
					later()
					later = nil
				}
				// The recent searches come at once, none of them highlighted,
				// which the search key would search.
				s.queryTyped.Set("")
				cb.Close()
				cb.SetOpen(true)
			})
		})
	})
}

// suggestShift is how far the search box's suggestions, w wide, move across
// to start where the box does. They hang from its text, which starts after
// the box's icon, but MyGo keeps them within the window, as wide as room:
// on a phone they are too wide to start where the text does, and are off it
// already (#1574).
func suggestShift(box, text ui.Rect, w, room float32, rtl bool) float32 {
	// within is where MyGo puts them for a start at x, 4 from the window's
	// edges at least (ui.Placement).
	within := func(x float32) float32 { return max(min(x, room-4-w), 4) }
	if rtl {
		return within(box.X+box.W-w) - within(text.X+text.W-w)
	}
	return within(box.X) - within(text.X)
}

// suggestFill is the fill of the option of value among the suggestions,
// the accent while it is highlighted.
func (s *shell) suggestFill(cb *ui.ComboboxParts, value string) func() style.Color {
	k := &s.lk
	return func() style.Color {
		if v, ok := cb.Highlighted(); ok && v == value {
			return k.accent
		}
		return style.Transparent
	}
}

// suggestInk is the ink of the words of the option of value among the
// suggestions, and of its mark: the accent's while it is highlighted.
func (s *shell) suggestInk(cb *ui.ComboboxParts, value string) (ink, mark func() style.Color) {
	k := &s.lk
	on := func() bool { v, ok := cb.Highlighted(); return ok && v == value }
	return func() style.Color {
			if on() {
				return k.accentText
			}
			return k.text
		}, func() style.Color {
			if on() {
				return k.accentText
			}
			return k.muted
		}
}

// searchFor searches q: a link opens what it names, as one of the recent
// searches kept before links weren't.
func (s *shell) searchFor(q string) {
	if l, ok := media.ParseLink(q); ok {
		s.openLink(l)
		s.searchChose = true
		s.finishChoice(s.searchIn)
		return
	}
	if q = strings.TrimSpace(q); q != "" {
		s.query = q
		s.searchText().Set(q)
		s.forget("suggest:")
		s.navigate(searchPath(q))
		s.searchChose = true
		s.finishChoice(s.searchIn)
		s.goesOn(q)
	}
}

// chooseItem does what a click or Enter on the row of an item among the
// suggestions does, or of a link's: open. The box goes on holding what was typed,
// s.query until the choice is done: a choice puts the row's value in the box, which
// only names it (#1818).
func (s *shell) chooseItem(open func()) {
	s.boxHolds(s.query)
	open()
	s.searchChose = true
	s.finishChoice(s.searchIn)
}

// boxHolds has the search box hold text, with no suggestions showing: the text set
// is no typing, which would show them.
func (s *shell) boxHolds(text string) {
	s.searchText().Set(text)
	if s.searchCombo != nil {
		s.searchCombo.Close()
	}
}

// finishChoice makes the search box ready for what a choice among the
// suggestions or the recent searches (searchChose) left: on a phone the
// away box of the focus, which hides the soft keyboard over the results,
// and, once the choice came, the caret at the end of the text chosen, for
// the input in, which then holds it. The box held none, so it stood at the
// start. On a phone the focus then leaves the box, for a point nothing
// shows; a computer's keyboard covers nothing, and keeps the focus (#1228).
// Called with no choice made, it makes the away box.
func (s *shell) finishChoice(in *ui.TextInputElement) {
	away := onPhone && s.phone.on
	if !s.searchChose {
		if away && !s.searchAway.Valid() {
			ui.Box().Key("search-away").Style(style.Position(style.Absolute), style.Width(1), style.Height(1)).Focusable().TabStop(false).AccessHidden(true).FocusRing(false).Ref(&s.searchAway)
		}
		return
	}
	s.searchChose = false
	// The text chosen is in the box as the frame ends.
	ui.Current().Post(func() {
		in.SetTextSelection(1<<30, 1<<30)
		if away && s.searchAway.Valid() {
			s.searchAway.Focus()
		}
	})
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
// pauses; or the recent searches while nothing is typed. Read in a
// binding, it follows the text and the answers.
func (s *shell) suggestions() (searches []string, items []media.Item) {
	q := strings.TrimSpace(s.searchText().Get())
	asked := strings.TrimSpace(s.queryTyped.Get())
	if l := fetch(s, "suggest:"+asked, func(ctx context.Context) (media.Suggestions, error) { return s.svc.Catalog.Suggestions(ctx, asked) }); l.done {
		s.suggestedFor, s.suggested = asked, l.value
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

// suggestedItem is the 48px row of a song, album, artist or playlist the
// box suggests: its artwork, round for an artist, then its title over
// what it is and by whom.
func (s *shell) suggestedItem(cb *ui.ComboboxParts, it media.Item) {
	title, line, art := s.suggestedLine(it)
	s.suggestedRow(cb, suggestedKey(it), it, title, line, art, func() { s.openSuggested(it) })
}

// suggestedRow is the row of it, of value, whose words are title over
// line, and whose artwork is art; chosen, it does open.
func (s *shell) suggestedRow(cb *ui.ComboboxParts, value string, it media.Item, title, line string, art []media.Image, open func()) {
	k := &s.lk
	key := suggestedKey(it)
	item := cb.Item(value).Style(style.Height(k.tall(48, k.bodySize(), k.smallSize())), style.Padding(0, 8), style.Gap(12), style.Align(style.Center), style.Radius(k.radiusSm), style.Cursor(style.CursorPointer),
		style.Background(s.suggestFill(cb, value))).Label(locales.TopbarSuggestedLabel(title, line))
	item.OnClick(func() { s.chooseItem(open) })
	ink, mark := s.suggestInk(cb, value)
	item.Children(func() {
		s.cover("suggested-art"+key, art, 32, it.Artist != nil)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(title).Style(style.FontSize(k.bodySize()), style.TextColor(ink), style.SingleLine(true), style.MinWidth(0))
			ui.Text(line).Style(style.FontSize(k.captionSize()), style.TextColor(mark), style.SingleLine(true), style.MinWidth(0))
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
	s.query, s.queryAt = text, time.Now()
	s.searchText().Set(text)
	s.queryTyped.Set(text)
	s.searchBox.Focus()
	if s.searchCombo != nil {
		s.searchCombo.SetOpen(true)
	}
}

// chooseSuggested chooses the first song, video, album, artist or
// playlist the box suggests, of kind, as a click would, closing them, for
// capture mode.
func (s *shell) chooseSuggested(kind string) {
	for _, it := range s.suggested.Items {
		_, line, _ := s.suggestedLine(it)
		if strings.HasPrefix(strings.ToLower(line), kind) {
			if s.searchCombo != nil {
				s.searchCombo.SetOpen(false)
			}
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
