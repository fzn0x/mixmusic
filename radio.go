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
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// radioPagePath is the Radio page.
const radioPagePath = "/radio"

// stationPath is the page of a station.
func stationPath(id string) string { return "/station/" + url.PathEscape(id) }

// radioPages is what the Radio page keeps between frames: the words typed,
// and the search they were last sent as.
type radioPages struct {
	// address and the fields of the search are the words typed: signals,
	// made as the page is first, which outlive the page made again.
	address                             *ui.Signal[string]
	name, country, language, tag, codec *ui.Signal[string]
	query                               radiobrowser.Query
	key                                 string
	focusAddress                        bool
	// addressEl is the field of the stream's address, to take the focus.
	addressEl ui.Element
}

// fields makes the signals of the words typed, once.
func (r *radioPages) fields() {
	if r.address == nil {
		r.address, r.name, r.country, r.language, r.tag, r.codec = ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal("")
	}
}

// radioQuery is the search the fields hold.
func (r *radioPages) radioQuery() radiobrowser.Query {
	r.fields()
	return radiobrowser.Query{Name: r.name.Peek(), Country: r.country.Peek(), Language: r.language.Peek(), Tag: r.tag.Peek(), Codec: r.codec.Peek()}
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
		s.tell(notice(locales.RadioBadAddress()))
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
		return
	}
	if el := s.radio.addressEl; el.Valid() {
		s.radio.focusAddress = false
		s.focusOn(el)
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
	s.artTileOf(key, st.Track().Artwork, st.Name, radioFact(st), media.SourceRadio, false, false, true, "play",
		locales.TilesPlay(st.Name), func(m *ui.Menu) { s.stationMenu(m, st) }, tileExtras{pinned: s.pinned(st.ID)}, func() {
			s.svc.Radio.Known(st)
			s.navigate(stationPath(st.ID))
		}, func() {
			s.playStation(st)
		})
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
		s.tell(noticeOf(err))
	}
	s.touch()
}

// radioPage is the Radio page: how it works, the Scrobble radio switch,
// the address of a stream to open, and a search of Radio Browser, which
// lists the most played stations until the user searches. The fields stay
// as the results change.
func (s *shell) radioPage() {
	k := &s.lk
	r := &s.radio
	r.fields()
	s.pageScroll(func() {
		s.pageHeader(locales.RadioTitle(), nil, nil)
		ui.Text(locales.RadioAbout()).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())), style.MaxWidth(640), style.Margin(0, 0, 16))
		ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Margin(0, 0, 4)).Children(func() {
			ui.Text(locales.RadioScrobbleSwitch()).Style(style.FontSize(k.bodySize()))
			s.toggle(func(st *settings.Settings) *bool { return &st.ScrobbleRadio }, locales.RadioScrobbleSwitch()).Key("radio-scrobble")
		})
		ui.Text(locales.RadioScrobbleAbout()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(640), style.Margin(0, 0, 24))

		// The address of a stream.
		ui.Row().Style(style.Gap(12), style.Wrap(true), style.Align(style.Center), style.Margin(0, 0, 24)).Children(func() {
			open := func() {
				if strings.TrimSpace(r.address.Peek()) != "" {
					s.openStreamAddress(r.address.Peek())
				}
			}
			in := s.radioField("radio-address", locales.RadioAddressLabel(), r.address, fieldURL, 420)
			in.OnSubmit(open)
			r.addressEl = in.Element
			if r.focusAddress {
				r.focusAddress = false
				s.focusMoved(in.Element)
			}
			s.button("radio-open", locales.LibraryPlay(), true).OnClick(open)
		})

		// The search.
		ui.Row().Style(style.Gap(12), style.Wrap(true), style.Align(style.Center), style.Margin(0, 0, 16)).Children(func() {
			search := func() {
				r.query = r.radioQuery()
				r.key = fmt.Sprintf("%+v", r.query)
				s.touch()
			}
			for _, f := range []struct {
				key, label string
				value      *ui.Signal[string]
			}{
				{"radio-name", locales.RadioFieldName(), r.name},
				{"radio-country", locales.RadioFieldCountry(), r.country},
				{"radio-language", locales.RadioFieldLanguage(), r.language},
				{"radio-tag", locales.RadioFieldTag(), r.tag},
				{"radio-codec", locales.RadioFieldCodec(), r.codec},
			} {
				s.radioField(f.key, f.label, f.value, fieldFind, 200).OnSubmit(search)
			}
			s.button("radio-search", locales.RadioSearch(), false).OnClick(search)
		})
		s.island(s.radioResults)
	})
}

// radioField is a field of the Radio page: a box of the width, with a
// label above it for screen readers, and the keyboard of kind.
func (s *shell) radioField(key, label string, value *ui.Signal[string], kind fieldKind, width float32) *ui.TextInputElement {
	k := &s.lk
	var in *ui.TextInputElement
	box := ui.Row().Style(style.Height(k.tall(36, k.bodySize())), style.Width(width), style.Shrink(1), style.MinWidth(120), style.Padding(0, 12, 0, 12), style.Radius(k.round(k.tall(36, k.bodySize()))), style.Cursor(style.CursorText))
	box.Children(func() {
		in = s.keyboardIn(ui.TextInputBase(value), kind).Placeholder(k.sentence(label))
		in.Key(key).Style(style.Grow(1), style.MinWidth(0), style.FontSize(k.bodySize())).Label(label)
	})
	k.fieldEdge(box, in.Focused, k.round(36))
	box.Style(style.BorderWidth(2), style.BorderColor(func() style.Color {
		switch {
		case in.Focused():
			return k.accent
		case k.tonal:
			return style.Transparent
		}
		return k.outline
	}))
	if k.tonal {
		box.Style(style.Background(k.surface2))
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
	switch {
	case !res.done:
		s.loading()
		return
	case res.err != nil:
		s.problem(res.err, func() { s.forget(key) })
		return
	case len(res.value) == 0:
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
	if len(stations) == 0 {
		ui.Text(k.words(locales.RadioNothingSaved())).Style(style.FontSize(k.bigSize()), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display), style.TextColor(k.accent))
		ui.Text(locales.RadioNothingSavedHint()).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())), style.MaxWidth(640), style.Margin(0, 0, 16))
		s.button("radio-find", locales.RadioSearch(), true).OnClick(func() {
			s.navigate(radioPagePath)
		})
		return
	}
	ui.Row().Style(style.Gap(8), style.Wrap(true), style.Margin(0, 0, 16)).Children(func() {
		s.button("radio-find", locales.RadioSearch(), true).OnClick(func() {
			s.navigate(radioPagePath)
		})
		list := s.svc.Radio.ExportList()
		b := s.button("radio-export", locales.PlaylistExportList(), false)
		lists := func() []app.ExportList { return []app.ExportList{list} }
		if onPhone {
			s.menuOn(b, func(m *ui.Menu) { s.exportFormats(m, list.Name, lists()) })
		} else {
			b.OnClick(func() {
				s.exportLists(list.Name, lists())
			})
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
	s.setHeadTitle(st.Name)
	s.pageScroll(func() {
		s.island(func() {
			s.pageHeader(st.Name, nil, nil)
			ui.Text(radioFact(st)).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())), style.Margin(0, 0, 4))
			if len(st.Tags) > 0 {
				ui.Text(strings.Join(st.Tags[:min(len(st.Tags), 8)], " · ")).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Margin(0, 0, 4))
			}
			if cur, ok := s.play.Get().Current(); ok && cur.Track.ID == st.ID && cur.Track.Title != st.Name {
				ui.Text(locales.RadioOnAir(trackLine2(cur.Track))).Style(style.FontSize(k.bodySize()), style.Margin(8, 0, 0))
			}
			ui.Row().Style(style.Gap(8), style.Wrap(true), style.Margin(16, 0, 0)).Children(func() {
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
						s.touch()
					})
				}
			})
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
	if queued > s.st.Index {
		entry := s.entryAt(queued)
		s.queueMoveItems(m, t, queued)
		m.Item(locales.PanelRemoveFromQueue()).OnClick(func() {
			s.takeFromQueueAt(entry())
		})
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
	t := s.buttonBase().Key("radio-tile").Style(style.Width(k.tileWidth()), style.NoShrink(true), style.Direction(style.Vertical), style.Align(style.Start), style.Cursor(style.CursorPointer)).Label(locales.RadioTitle())
	t.OnClick(func() {
		s.navigate(radioPagePath)
	})
	if !k.cards {
		t.Style(style.MinHeight(k.tileWidth()), style.Justify(style.SpaceBetween), style.Padding(16), style.Background(k.tile(1)), style.Radius(k.radius)).Children(func() {
			ui.Text(k.words(locales.RadioTitle())).Style(style.FontSize(24*k.heads()), style.FontWeight(style.Weight(k.titleWeight())), style.Font(k.display), style.TextColor(k.tileText))
		})
		return
	}
	k.outlined(t)
	pad := k.cardPad()
	t.Style(style.Gap(8), style.Padding(pad, pad, pad+4), style.Radius(k.radiusSm+pad), style.Background(k.surface), s.hover(style.Background(k.surface2))).Children(func() {
		ui.Box().Style(style.Width(k.cover), style.Height(k.cover), style.Radius(k.radiusSm), style.Background(k.tile(1)), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Icon(icon("radio")).Style(style.FontSize(k.cover/4), style.TextColor(k.tileText))
		})
		ui.Column().Style(style.Width(k.cover), style.Gap(2)).Children(func() {
			k.labelWeight(ui.Text(locales.RadioTitle()).Style(style.FontSize(k.bodySize()), k.shortLine()))
		})
	})
}
