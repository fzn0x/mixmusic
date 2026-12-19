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
func (s *shell) stationTile(c *ui.Context, key string, st media.Station) {
	open, play := s.artTileOf(c, key, st.Track().Artwork, st.Name, radioFact(st), media.SourceRadio, false, false, true, "play",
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
	if m.Item(locales.PodcastsPlay()).Chosen() {
		s.playStation(st)
	}
	saved := s.svc.Radio.Saved(st.ID)
	label := locales.RadioSave()
	if saved {
		label = locales.RadioRemove()
	}
	if m.Item(label).Chosen() {
		s.saveStation(st, !saved)
	}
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
func (s *shell) radioPage(c *ui.Context) {
	k := &s.lk
	r := &s.radio
	s.pageScroll(c, func() {
		s.pageHeader(c, locales.RadioTitle(), nil, nil)
		ui.Text(c, locales.RadioAbout()).FontSize(k.subtitleSize()).FontWeight(k.leadWeight()).MaxWidth(640).Margin(0, 0, 16)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Margin(0, 0, 4).Children(func() {
			ui.Text(c, locales.RadioScrobbleSwitch()).FontSize(k.bodySize())
			if s.switchOf(c.Key("radio-scrobble"), &s.set.ScrobbleRadio).Label(locales.RadioScrobbleSwitch()).Changed() {
				s.save()
			}
		})
		ui.Text(c, locales.RadioScrobbleAbout()).FontSize(k.smallSize()).TextColor(k.muted).MaxWidth(640).Margin(0, 0, 24)

		// The address of a stream.
		ui.Row(c).Gap(12).Wrap().AlignItems(ui.Center).Margin(0, 0, 24).Children(func() {
			in := s.radioField(c, "radio-address", locales.RadioAddressLabel(), &r.address, fieldURL, 420)
			if r.focusAddress {
				in.Focus()
				r.focusAddress = false
			}
			open := s.button(c, "radio-open", locales.LibraryPlay(), true).Clicked()
			if (open || in.Submitted()) && strings.TrimSpace(r.address) != "" {
				s.openStreamAddress(r.address)
			}
		})

		// The search.
		submitted := false
		ui.Row(c).Gap(12).Wrap().AlignItems(ui.Center).Margin(0, 0, 16).Children(func() {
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
				in := s.radioField(c, f.key, f.label, f.value, fieldFind, 200)
				submitted = submitted || in.Submitted()
			}
			if s.button(c, "radio-search", locales.RadioSearch(), false).Clicked() || submitted {
				r.query = r.radioQuery()
				r.key = fmt.Sprintf("%+v", r.query)
			}
		})
		s.radioResults(c)
	})
}

// radioField is a field of the Radio page: a box of the width, with a
// label above it for screen readers, and the keyboard of kind.
func (s *shell) radioField(c *ui.Context, key, label string, value *string, kind fieldKind, width float32) ui.Element {
	k := &s.lk
	var in ui.Element
	box := ui.Row(c).Height(36).Width(width).Shrink(1).MinWidth(120).PaddingX(12).Radius(k.round(36)).Cursor(ui.CursorText)
	box.Children(func() {
		in = keyboard(ui.TextInputBase(c.Key(key), value), kind).Placeholder(k.sentence(label)).Grow(1).MinWidth(0).Label(label).FontSize(k.bodySize())
	})
	switch {
	case in.Focused():
		box.Border(2, k.accent)
	case k.tonal:
		box.Background(k.surface2)
	default:
		box.Border(2, k.outline)
	}
	return in
}

// radioResults lists the stations Radio Browser found of the last search,
// or the most played while there was none.
func (s *shell) radioResults(c *ui.Context) {
	r := &s.radio
	title := locales.RadioFound()
	if r.key == "" {
		title = locales.RadioPopular()
	}
	key := "radio:" + r.key
	q := r.query
	res := fetch(s, key, func(ctx context.Context) ([]media.Station, error) { return s.svc.Radio.Search(ctx, q) })
	switch {
	case !res.done:
		s.loading(c)
		return
	case res.err != nil:
		s.problem(c, res.err, func() { s.forget(key) })
		return
	case len(res.value) == 0:
		ui.Text(c, locales.RadioNoMatch()).FontSize(s.lk.bodySize()).TextColor(s.lk.muted)
		return
	}
	stations := res.value
	s.sectionTitle(c, title)
	s.tileWrap(c, func() {
		for i, st := range stations {
			s.stationTile(c, "station-"+count(i), st)
		}
	})
}

// radioLibrary is Library › Radio: the stations the user saved, and Export.
func (s *shell) radioLibrary(c *ui.Context) {
	k := &s.lk
	stations := s.svc.Radio.Stations()
	if len(stations) == 0 {
		ui.Text(c, k.words(locales.RadioNothingSaved())).FontSize(k.bigSize()).FontWeight(k.displayWeight()).Font(k.display).TextColor(k.accent)
		ui.Text(c, locales.RadioNothingSavedHint()).FontSize(k.subtitleSize()).FontWeight(k.leadWeight()).MaxWidth(640).Margin(0, 0, 16)
		if s.button(c, "radio-find", locales.RadioSearch(), true).Clicked() {
			s.navigate(radioPagePath)
		}
		return
	}
	ui.Row(c).Gap(8).Wrap().Margin(0, 0, 16).Children(func() {
		if s.button(c, "radio-find", locales.RadioSearch(), true).Clicked() {
			s.navigate(radioPagePath)
		}
		list := s.svc.Radio.ExportList()
		b := s.button(c, "radio-export", locales.PlaylistExportList(), false)
		lists := func() []app.ExportList { return []app.ExportList{list} }
		if onPhone {
			s.rowMenu(c, b, "radio-export", func(m *ui.Menu) { s.exportFormats(m, list.Name, lists()) })
		} else if b.Clicked() {
			s.exportLists(list.Name, lists())
		}
	})
	s.tileWrap(c, func() {
		for i, st := range stations {
			s.stationTile(c, "saved-"+count(i), st)
		}
	})
}

// stationPage is a station's page: its name and what it tells of its
// stream, what is on air while it plays, and Play, Save to the library,
// and pinning it to the sidebar.
func (s *shell) stationPage(c *ui.Context, id string) {
	k := &s.lk
	st, ok := s.svc.Radio.Station(id)
	if !ok {
		s.lost(c, locales.ShellLostWhy())
		return
	}
	s.headTitle = st.Name
	s.pageScroll(c, func() {
		s.pageHeader(c, st.Name, nil, nil)
		ui.Text(c, radioFact(st)).FontSize(k.subtitleSize()).FontWeight(k.leadWeight()).Margin(0, 0, 4)
		if len(st.Tags) > 0 {
			ui.Text(c, strings.Join(st.Tags[:min(len(st.Tags), 8)], " · ")).FontSize(k.smallSize()).TextColor(k.muted).Margin(0, 0, 4)
		}
		if cur, ok := s.st.Current(); ok && cur.Track.ID == st.ID && cur.Track.Title != st.Name {
			ui.Text(c, locales.RadioOnAir(trackLine2(cur.Track))).FontSize(k.bodySize()).Margin(8, 0, 0)
		}
		ui.Row(c).Gap(8).Wrap().Margin(16, 0, 0).Children(func() {
			if s.button(c, "station-play", locales.LibraryPlay(), true).Clicked() {
				s.playStation(st)
			}
			saved := s.svc.Radio.Saved(st.ID)
			label := locales.RadioSave()
			if saved {
				label = locales.RadioRemove()
			}
			if s.button(c, "station-save", label, false).Clicked() {
				s.saveStation(st, !saved)
			}
			if saved {
				on := !s.pinned(st.ID)
				label := locales.LibraryUnpin()
				if on {
					label = locales.LibraryPinToTop()
				}
				if s.button(c, "station-pin", label, false).Clicked() {
					s.setPinned(library.Mark{ID: st.ID, Kind: library.MarkStation, Title: st.Name}, on)
				}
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
func (s *shell) radioTile(c *ui.Context) {
	k := &s.lk
	t := s.buttonBase(c.Key("radio-tile")).Width(k.tileWidth()).Shrink(0).Column().AlignItems(ui.Start).
		Label(locales.RadioTitle()).Cursor(ui.CursorPointer)
	if t.Clicked() {
		s.navigate(radioPagePath)
	}
	if !k.cards {
		t.Height(k.tileWidth()).Justify(ui.SpaceBetween).Padding(16).Background(k.tile(1)).Radius(k.radius).Children(func() {
			ui.Text(c, k.words(locales.RadioTitle())).FontSize(k.size(1.5)).FontWeight(k.titleWeight()).Font(k.display).TextColor(k.tileText)
		})
		return
	}
	fill := k.surface
	if t.Hovered() {
		fill = k.surface2
	}
	pad := k.cardPad()
	t.Gap(8).Padding(pad, pad, pad+4).Radius(k.radiusSm + pad).Background(fill).Children(func() {
		ui.Box(c).Size(k.cover, k.cover).Radius(k.radiusSm).Background(k.tile(1)).Center().Children(func() {
			ui.Icon(c, icon("radio")).FontSize(k.cover / 4).TextColor(k.tileText)
		})
		ui.Column(c).Width(k.cover).Gap(2).Children(func() {
			k.labelWeight(ui.Text(c, locales.RadioTitle()).FontSize(k.bodySize()).SingleLine())
		})
	})
}
