package main

// Internet radio (#924): the Radio page, where the user opens the address
// of a stream and finds stations in Radio Browser, a station's page, and
// Library › Radio, the stations they saved. A station plays in the
// engine as a live stream; what it says is on air is the title the player
// shows. The directory's results are held for the page and kept nowhere.

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/radiobrowser"
	"github.com/fzn0x/mixmusic/locales"
)

// radioPagePath is the Radio page.
const radioPagePath = "/radio"

// stationPath is the page of a station.
func stationPath(id string) string { return "/station/" + url.PathEscape(id) }

// radioPages is what the Radio page keeps between frames: the words typed,
// and the search they were last sent as.
type radioPages struct {
	address                             string
	name, country, language, tag, codec string
	query                               radiobrowser.Query
	key                                 string
	focusAddress                        bool
}

// radioQuery is the search the fields hold.
func (r *radioPages) radioQuery() radiobrowser.Query {
	return radiobrowser.Query{Name: r.name, Country: r.country, Language: r.language, Tag: r.tag, Codec: r.codec}
}

// playStation plays a station, which a search found or the user saved, as
// a live stream.
func (s *shell) playStation(st media.Station) {
	s.svc.Radio.Known(st)
	s.p.PlayTracks([]media.Track{st.Track()}, 0)
}

// openStreamAddress plays the stream at an address the user typed or
// pasted, a .pls or an .m3u file that names one too.
func (s *shell) openStreamAddress(address string) {
	st, ok := s.svc.Radio.AddressStation(address)
	if !ok {
		s.notes = append(s.notes, notice(locales.RadioBadAddress()))
		return
	}
	s.playStation(st)
}

// openAddressPage shows the Radio page, with the keyboard in its address
// field: Open a stream address….
func (s *shell) openAddressPage() {
	s.radio.focusAddress = true
	if s.router.Path() != radioPagePath {
		s.navigate(radioPagePath)
	}
}

// radioFact is what a station tells of its stream, in a line.
func radioFact(st media.Station) string {
	var parts []string
	if st.Country != "" {
		parts = append(parts, st.Country)
	}
	if st.Codec != "" {
		codec := st.Codec
		if st.Bitrate > 0 {
			codec += " " + strconv.Itoa(st.Bitrate) + " kbit/s"
		}
		parts = append(parts, codec)
	}
	if len(parts) == 0 {
		return locales.RadioTitle()
	}
	return strings.Join(parts, " · ")
}

// stationTile is a station as a tile: it plays, opens its page, and its
// menu saves it and pins it.
func (s *shell) stationTile(key string, st media.Station) {
	open, play := s.artTileOf(key, st.Track().Artwork, st.Name, radioFact(st), media.SourceRadio, false, false, true, "play",
		locales.TilesPlay(st.Name), func(m *ui.Menu) { s.stationMenu(m, st) }, tileExtras{pinned: s.pinned(st.ID)})
	switch {
	case play:
		s.playStation(st)
	case open:
		s.svc.Radio.Known(st)
		s.navigate(stationPath(st.ID))
	}
}

// stationMenu is the menu of a station: play it, save it or take it out of
// the library, pin it to the sidebar once saved, and copy its link.
func (s *shell) stationMenu(m *ui.Menu, st media.Station) {
	m.Item(locales.PodcastsPlay()).OnClick(func() {
		s.playStation(st)
	})
	saved := s.svc.Radio.Saved(st.ID)
	label := locales.RadioSave()
	if saved {
		label = locales.RadioRemove()
	}
	m.Item(label).OnClick(func() {
		s.saveStation(st, !saved)
	})
	if saved {
		s.pinItem(m, library.Mark{ID: st.ID, Kind: library.MarkStation, Title: st.Name})
	}
	s.copyLinkItem(m, st.Homepage)
}

// saveStation saves a station to Library › Radio, or takes it out.
func (s *shell) saveStation(st media.Station, on bool) {
	if err := s.svc.Radio.Save(st, on); err != nil {
		s.notes = append(s.notes, noticeOf(err))
	}
}

// radioPage is the Radio page: how it works, the Scrobble radio switch,
// the address of a stream to open, and a search of Radio Browser, which
// lists the most played stations until the user searches.
func (s *shell) radioPage() {
	k := &s.lk
	r := &s.radio
	s.pageScroll(func() {
		s.pageHeader(locales.RadioTitle(), nil, nil)
		// TODO(mygo 1.0): .FontSize(k.subtitleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Text(locales.RadioAbout()).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())), style.MaxWidth(640)).Margin(0, 0, 16)
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Margin(0, 0, 4).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.RadioScrobbleSwitch()).Style(style.FontSize(k.bodySize()))
			// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.switchOf(&s.set.ScrobbleRadio).Label(locales.RadioScrobbleSwitch()).Changed() {
				s.save()
			}
		})
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Text(locales.RadioScrobbleAbout()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(640)).Margin(0, 0, 24)

		// The address of a stream.
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Row().Style(style.Gap(12), style.Wrap(true), style.Align(style.Center)).Margin(0, 0, 24).Children(func() {
			in := s.radioField("radio-address", locales.RadioAddressLabel(), &r.address, fieldURL, 420)
			if r.focusAddress {
				// TODO(mygo 1.0): .Focus() gives the focus once and returns nothing in 1.0 (called every frame, it kept it): in a view, .AutoFocus(); from a handler, el.Focus()
				in.Focus()
				r.focusAddress = false
			}
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			open := s.button("radio-open", locales.LibraryPlay(), true).Clicked()
			// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
			if (open || in.Submitted()) && strings.TrimSpace(r.address) != "" {
				s.openStreamAddress(r.address)
			}
		})

		// The search.
		submitted := false
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Row().Style(style.Gap(12), style.Wrap(true), style.Align(style.Center)).Margin(0, 0, 16).Children(func() {
			for _, f := range []struct {
				key, label string
				value      *string
			}{
				{"radio-name", locales.RadioFieldName(), &r.name},
				{"radio-country", locales.RadioFieldCountry(), &r.country},
				{"radio-language", locales.RadioFieldLanguage(), &r.language},
				{"radio-tag", locales.RadioFieldTag(), &r.tag},
				{"radio-codec", locales.RadioFieldCodec(), &r.codec},
			} {
				in := s.radioField(f.key, f.label, f.value, fieldFind, 200)
				// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
				submitted = submitted || in.Submitted()
			}
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if s.button("radio-search", locales.RadioSearch(), false).Clicked() || submitted {
				r.query = r.radioQuery()
				r.key = fmt.Sprintf("%+v", r.query)
			}
		})
		s.radioResults()
	})
}

// radioField is a field of the Radio page: a box of the width, with a
// label above it for screen readers, and the keyboard of kind.
func (s *shell) radioField(key, label string, value *string, kind fieldKind, width float32) ui.Element {
	k := &s.lk
	var in ui.Element
	// TODO(mygo 1.0): .Radius(k.round(36)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	box := ui.Row().Style(style.Height(36), style.Width(width), style.Shrink(1), style.MinWidth(120), style.Padding(0, 12, 0, 12), style.Radius(k.round(36)), style.Cursor(style.CursorText))
	box.Children(func() {
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		in = keyboard(ui.TextInputBase(value).Key(key), kind).Placeholder(k.sentence(label)).Style(style.Grow(1), style.MinWidth(0), style.FontSize(k.bodySize())).Label(label)
	})
	switch {
	case in.Focused():
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		box.Border(2, k.accent)
	case k.tonal:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		box.Background(k.surface2)
	default:
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		box.Border(2, k.outline)
	}
	return in
}

// radioResults lists the stations Radio Browser found of the last search,
// or the most played while there was none.
func (s *shell) radioResults() {
	r := &s.radio
	title := locales.RadioFound()
	if r.key == "" {
		title = locales.RadioPopular()
	}
	key := "radio:" + r.key
	q := r.query
	res := fetch(s, key, func(ctx context.Context) ([]media.Station, error) { return s.svc.Radio.Search(ctx, q) })
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case !res.done:
		s.loading()
		return
	case res.err != nil:
		s.problem(res.err, func() { s.forget(key) })
		return
	case len(res.value) == 0:
		// TODO(mygo 1.0): .FontSize(s.lk.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(s.lk.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.RadioNoMatch()).Style(style.FontSize(s.lk.bodySize()), style.TextColor(s.lk.muted))
		return
	}
	stations := res.value
	s.sectionTitle(title)
	s.tileWrap(func() {
		for i, st := range stations {
			s.stationTile("station-"+count(i), st)
		}
	})
}

// radioLibrary is Library › Radio: the stations the user saved, and Export.
func (s *shell) radioLibrary() {
	k := &s.lk
	stations := s.svc.Radio.Stations()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(stations) == 0 {
		// TODO(mygo 1.0): .FontSize(k.bigSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.displayWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(k.words(locales.RadioNothingSaved())).Style(style.FontSize(k.bigSize()), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display), style.TextColor(k.accent))
		// TODO(mygo 1.0): .FontSize(k.subtitleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Text(locales.RadioNothingSavedHint()).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())), style.MaxWidth(640)).Margin(0, 0, 16)
		s.button("radio-find", locales.RadioSearch(), true).OnClick(func() {
			s.navigate(radioPagePath)
		})
		return
	}
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Row().Style(style.Gap(8), style.Wrap(true)).Margin(0, 0, 16).Children(func() {
		s.button("radio-find", locales.RadioSearch(), true).OnClick(func() {
			s.navigate(radioPagePath)
		})
		list := s.svc.Radio.ExportList()
		b := s.button("radio-export", locales.PlaylistExportList(), false)
		lists := func() []app.ExportList { return []app.ExportList{list} }
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if onPhone {
			s.rowMenu(b, "radio-export", func(m *ui.Menu) { s.exportFormats(m, list.Name, lists()) })
		} else if b.Clicked() {
			s.exportLists(list.Name, lists())
		}
	})
	s.tileWrap(func() {
		for i, st := range stations {
			s.stationTile("saved-"+count(i), st)
		}
	})
}

// stationPage is a station's page: its name and what it tells of its
// stream, what is on air while it plays, and Play, Save to the library,
// and pinning it to the sidebar.
func (s *shell) stationPage(id string) {
	k := &s.lk
	st, ok := s.svc.Radio.Station(id)
	if !ok {
		s.lost(locales.ShellLostWhy())
		return
	}
	s.headTitle = st.Name
	s.pageScroll(func() {
		s.pageHeader(st.Name, nil, nil)
		// TODO(mygo 1.0): .FontSize(k.subtitleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Text(radioFact(st)).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight()))).Margin(0, 0, 4)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(st.Tags) > 0 {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			ui.Text(strings.Join(st.Tags[:min(len(st.Tags), 8)], " · ")).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted)).Margin(0, 0, 4)
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if cur, ok := s.st.Current(); ok && cur.Track.ID == st.ID && cur.Track.Title != st.Name {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			ui.Text(locales.RadioOnAir(trackLine2(cur.Track))).Style(style.FontSize(k.bodySize())).Margin(8, 0, 0)
		}
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Row().Style(style.Gap(8), style.Wrap(true)).Margin(16, 0, 0).Children(func() {
			s.button("station-play", locales.LibraryPlay(), true).OnClick(func() {
				s.playStation(st)
			})
			saved := s.svc.Radio.Saved(st.ID)
			label := locales.RadioSave()
			if saved {
				label = locales.RadioRemove()
			}
			s.button("station-save", label, false).OnClick(func() {
				s.saveStation(st, !saved)
			})
			if saved {
				on := !s.pinned(st.ID)
				label := locales.LibraryUnpin()
				if on {
					label = locales.LibraryPinToTop()
				}
				s.button("station-pin", label, false).OnClick(func() {
					s.setPinned(library.Mark{ID: st.ID, Kind: library.MarkStation, Title: st.Name}, on)
				})
			}
		})
	})
}

// trackLine2 is what is on air as a line: the artist and the title, else
// the words.
func trackLine2(t media.Track) string {
	if t.Album != nil && len(t.Artists) > 0 {
		return t.Artists[0].Name + " - " + t.Title
	}
	return t.Title
}

// radioTrackMenu is the menu of a station's track, in the queue or the
// player bar: a station is no song to like, add to a mix or download, so
// it leaves the queue, and is saved as a station is.
func (s *shell) radioTrackMenu(m *ui.Menu, t media.Track, queued int) {
	// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
	if queued > s.st.Index && m.Item(locales.PanelRemoveFromQueue()).Chosen() {
		s.takeFromQueueAt(queued)
	}
	st, ok := s.svc.Radio.Station(t.ID)
	if !ok {
		st = media.Station{ID: t.ID, Name: t.Title}
	}
	m.Separator()
	s.stationMenu(m, st)
}

// lyricsKey is what the lyrics of a track are kept by in the window: its
// ID, and, for a station, the song on air too, as the station's ID stays
// the same while its songs change (#924).
func lyricsKey(t media.Track) string { return "lyrics:" + lyricsTrackKey(t) }

// lyricsTrackKey is the track as what is kept of its lyrics names it: the
// translation, the romaji, the place they were scrolled to.
func lyricsTrackKey(t media.Track) string {
	if t.Source == media.SourceRadio && t.Album != nil {
		return t.ID + "\x00" + trackLine2(t)
	}
	return t.ID
}

// radioNav is the entry of Radio in the navigation of a phone, a tablet and
// a TV: the rail of a tablet's or a TV's window, and the More page of a
// phone's. A computer's rail keeps its entries, and reaches Radio from
// Library, the command palette and Library › Radio.
var radioNav = navItem{"radio", locales.RadioTitle, "radio", radioPagePath}

// radioTile opens the Radio page, beside the mixes' tiles, as New mix's tile
// and Import a playlist's do.
func (s *shell) radioTile() {
	k := &s.lk
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	// TODO(mygo 1.0): .Width(k.tileWidth()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	t := s.buttonBase().Style(style.Width(k.tileWidth()), style.NoShrink(true), style.Direction(style.Vertical), style.Align(style.Start), style.Cursor(style.CursorPointer)).Label(locales.RadioTitle())
	t.OnClick(func() {
		s.navigate(radioPagePath)
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !k.cards {
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Justify is an attribute now: put s.Justify(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
		t.Height(k.tileWidth()).Justify(style.SpaceBetween).Padding(16).Background(k.tile(1)).Radius(k.radius).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.size(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontWeight(k.titleWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.tileText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(k.words(locales.RadioTitle())).Style(style.FontSize(k.size(1.5)), style.FontWeight(style.Weight(k.titleWeight())), style.Font(k.display), style.TextColor(k.tileText))
		})
		return
	}
	fill := k.surface
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if t.Hovered() {
		fill = k.surface2
	}
	pad := k.cardPad()
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
	t.Gap(8).Padding(pad, pad, pad+4).Radius(k.radiusSm + pad).Background(fill).Children(func() {
		// TODO(mygo 1.0): .Size(k.cover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(k.tile(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(k.cover), style.Height(k.cover), style.Radius(k.radiusSm), style.Background(k.tile(1)), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.cover / 4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.tileText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(icon("radio")).Style(style.FontSize(k.cover/4), style.TextColor(k.tileText))
		})
		// TODO(mygo 1.0): .Width(k.cover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(k.cover), style.Gap(2)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			k.labelWeight(ui.Text(locales.RadioTitle()).Style(style.FontSize(k.bodySize()), style.SingleLine(true)))
		})
	})
}
