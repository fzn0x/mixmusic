package main

// The sidebar's Your mixes (libraryorder.go's ways): Liked songs and
// Downloads, what the user pinned, of their mixes and of the services'
// libraries, then the folders the user made (railfolders.go), then their
// mixes as the Library sorts them, those in no folder. Its search keeps
// those whose names hold its words. The user drags an entry onto another,
// or moves the one with the focus with Alt+Up and Alt+Down: the pins move
// among themselves, the mixes among themselves while they show in their
// own order, and Liked songs and Downloads anywhere among them. Those two
// hide from their menus, and show again from the menu of Your mixes;
// settings.json keeps where they are (settings.SidebarPlace).

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// sideEntry is an entry of the sidebar's Your mixes: a place, as Liked
// songs, a pin, a folder's header, a mix or a playlist in a folder, or a
// mix. Its key is the place's, or "pin:", "folder:", "filed:" or "mix:"
// and the ID of what it opens, or of the folder.
type sideEntry struct {
	key, title string
	count      int // -1 for none
	to         string
	source     media.Source
	mark       library.Mark
	pinned     bool
	hidden     bool
	// folder is the ID of the folder of a header, or of the folder an
	// entry is in; filed are a header's entries (folderEntry).
	folder string
	filed  []sideEntry
}

// The kinds of the entries, by their keys' starts.
const (
	sidePin    = "pin:"
	sideFolder = "folder:"
	sideFiled  = "filed:"
	sideMix    = "mix:"
	sidePlace  = ""
)

// sideKind is the kind of the entry of key: sidePin, sideFolder,
// sideFiled, sideMix or sidePlace.
func sideKind(key string) string {
	switch {
	case strings.HasPrefix(key, sidePin):
		return sidePin
	case strings.HasPrefix(key, sideFolder):
		return sideFolder
	case strings.HasPrefix(key, sideFiled):
		return sideFiled
	case strings.HasPrefix(key, sideMix):
		return sideMix
	}
	return sidePlace
}

// sideEntries returns the entries of Your mixes, as the package's comment
// tells: the hidden ones too, which others may follow.
func (s *shell) sideEntries() []sideEntry {
	col := s.svc.Collection
	mixes := col.Playlists()
	byID := make(map[string]media.Playlist, len(mixes))
	for _, p := range mixes {
		byID[p.ID] = p
	}
	var out []sideEntry
	for _, m := range col.Pins() {
		source, _, err := media.ParseID(m.ID)
		if err != nil || col.FolderOf(m.ID) != "" {
			continue
		}
		if source == media.SourceLocal {
			if p, ok := byID[m.ID]; ok {
				out = append(out, sideEntry{key: sidePin + m.ID, title: p.Title, count: p.TrackCount, to: playlistPath(p.ID),
					source: source, mark: playlistMark(p), pinned: true})
			}
			continue
		}
		e := sideEntry{key: sidePin + m.ID, title: m.Title, count: -1, source: source, mark: m, pinned: true}
		switch m.Kind {
		case library.MarkAlbum:
			e.to = albumPath(m.ID)
		case library.MarkArtist:
			e.to = artistPath(m.ID)
		case library.MarkStation:
			e.to = stationPath(m.ID)
		default:
			e.to = playlistPath(m.ID)
		}
		if e.title == "" {
			e.title = m.ID
		}
		out = append(out, e)
	}
	for _, f := range col.Folders() {
		out = append(out, s.folderEntry(f, byID))
	}
	for _, p := range mixes {
		if !s.pinned(p.ID) && col.FolderOf(p.ID) == "" {
			out = append(out, sideEntry{key: sideMix + p.ID, title: p.Title, count: p.TrackCount, to: playlistPath(p.ID),
				source: media.SourceLocal, mark: playlistMark(p)})
		}
	}
	return s.placed(out)
}

// placed returns entries with the places among them, each after the entry
// its settings say it follows, or first: Liked songs first and Downloads
// after it, until the user moved them.
func (s *shell) placed(entries []sideEntry) []sideEntry {
	places := map[string]sideEntry{
		settings.PlaceLiked: {key: settings.PlaceLiked, title: s.lk.words(locales.RailLikedSongs()), count: len(s.svc.Collection.Liked()), to: "/library/liked"},
	}
	if s.kept.Any() {
		places[settings.PlaceDownloads] = sideEntry{key: settings.PlaceDownloads, title: s.lk.words(locales.RailDownloads()), count: s.kept.Status().Tracks, to: "/library/downloads"}
	}
	var pending []settings.SidebarPlace
	for _, p := range s.set.SidebarPlaces {
		if _, ok := places[p.Key]; ok {
			pending = append(pending, p)
		}
	}
	for _, def := range []settings.SidebarPlace{{Key: settings.PlaceLiked}, {Key: settings.PlaceDownloads, After: settings.PlaceLiked}} {
		if _, ok := places[def.Key]; ok && !slices.ContainsFunc(pending, func(p settings.SidebarPlace) bool { return p.Key == def.Key }) {
			pending = append(pending, def)
		}
	}
	out := slices.Clone(entries)
	at := func(key string) int { return slices.IndexFunc(out, func(e sideEntry) bool { return e.key == key }) }
	head := 0
	for len(pending) > 0 {
		var later []settings.SidebarPlace
		for _, p := range pending {
			e := places[p.Key]
			e.hidden = p.Hidden
			i := at(p.After)
			waits := i < 0 && p.After != "" && slices.ContainsFunc(pending, func(o settings.SidebarPlace) bool { return o.Key == p.After })
			switch {
			case waits:
				later = append(later, p)
				continue
			case i < 0:
				// First, or where what it followed is gone.
				out = slices.Insert(out, head, e)
				head++
			default:
				out = slices.Insert(out, i+1, e)
				if i < head {
					head++
				}
			}
		}
		if len(later) == len(pending) {
			// They follow each other: first, then.
			for i := range later {
				later[i].After = ""
			}
		}
		pending = later
	}
	return out
}

// sideMovable reports whether the entry from may go onto the entry onto:
// a pin among the pins, a mix among the mixes while they show in their
// own order, a place anywhere, and the folders and what they hold as
// folderMovable tells.
func (s *shell) sideMovable(from, onto string) bool {
	a, b := sideKind(from), sideKind(onto)
	switch {
	case a == sideFolder || b == sideFolder || a == sideFiled || b == sideFiled:
		return s.folderMovable(from, onto)
	case a == sidePlace || b == sidePlace:
		return true
	case a == sidePin && b == sidePin:
		return true
	case a == sideMix && b == sideMix:
		return s.set.MixesSort == settings.MixesByOrder
	}
	return false
}

// sideMove moves the entry from onto the entry onto, of all the entries,
// among those shown: a place moved, or a pin or a mix moved onto a place,
// which takes the place the other way, is kept in settings.json, and the
// others in the library, the folders and what they hold as folderMove
// tells.
func (s *shell) sideMove(all []sideEntry, shown []string, from, onto string) {
	col := s.svc.Collection
	among := func(kind string) []string {
		var ids []string
		for _, k := range shown {
			if sideKind(k) == kind {
				ids = append(ids, strings.TrimPrefix(k, kind))
			}
		}
		return ids
	}
	var err error
	switch a, b := sideKind(from), sideKind(onto); {
	case a == sideFolder || b == sideFolder || a == sideFiled || b == sideFiled:
		err = s.folderMove(all, shown, from, onto)
	case a == sidePlace || b == sidePlace:
		if a != sidePlace {
			from, onto = onto, from
		}
		keys := make([]string, len(all))
		for i, e := range all {
			keys[i] = e.key
		}
		s.keepPlaces(all, library.MovedAmong(keys, shown, from, onto))
	case a == sidePin:
		err = col.MovePin(strings.TrimPrefix(from, sidePin), strings.TrimPrefix(onto, sidePin), among(sidePin))
	default:
		err = col.MovePlaylist(strings.TrimPrefix(from, sideMix), strings.TrimPrefix(onto, sideMix), among(sideMix))
	}
	if err != nil {
		s.tell(noticeOf(err))
	}
}

// keepPlaces keeps where the places of all are in keys, the entries'
// keys in a new order, each after the entry before it: hidden as they
// were.
func (s *shell) keepPlaces(all []sideEntry, keys []string) {
	hidden := map[string]bool{}
	for _, e := range all {
		hidden[e.key] = e.hidden
	}
	var places []settings.SidebarPlace
	for i, k := range keys {
		if sideKind(k) != sidePlace {
			continue
		}
		p := settings.SidebarPlace{Key: k, Hidden: hidden[k]}
		if i > 0 {
			p.After = keys[i-1]
		}
		places = append(places, p)
	}
	// Those of a later version, and those not shown now, stay.
	for _, p := range s.set.SidebarPlaces {
		if !slices.ContainsFunc(places, func(o settings.SidebarPlace) bool { return o.Key == p.Key }) {
			places = append(places, p)
		}
	}
	s.set.SidebarPlaces = places
	s.save()
}

// hidePlace hides the place of key from the sidebar, or shows it again
// where it was.
func (s *shell) hidePlace(all []sideEntry, key string, hidden bool) {
	for i := range all {
		if all[i].key == key {
			all[i].hidden = hidden
		}
	}
	keys := make([]string, len(all))
	for i, e := range all {
		keys[i] = e.key
	}
	s.keepPlaces(all, keys)
}

// sideText is what the sidebar's search holds, as a signal the list of
// Your mixes follows.
func (s *shell) sideText() *ui.Signal[string] {
	if s.sideQuery == nil {
		s.sideQuery = ui.NewSignal("")
	}
	return s.sideQuery
}

// mixes lists liked songs, the downloads, the pins, the folders and the
// user's mixes, with their counts, as the package's comment tells. The
// list is made again as the library, the downloads, the settings, the
// search or the page open change; the page open, in the entries' ink alone.
func (s *shell) mixes() {
	k := &s.lk
	query := s.sideText()
	// The library changes as the player, the loads and the music of this
	// computer do: what follows its version is made again as it counts.
	libVer := ui.NewMemo(func() uint64 {
		s.play.Get()
		s.loadsVer.Get()
		s.localVer.Get()
		s.keptNow.Get()
		s.viewVer.Get()
		return s.svc.Collection.Version()
	})
	// The folder that holds the page open opens, as the page comes to be
	// open.
	ui.Watch(s.router.Path, func(path, _ string) { s.revealFolder(s.sideEntries(), path) })
	ui.Column().Style(style.Grow(1), style.MinHeight(mixesLeast)).Children(func() {
		head := ui.Row().Key("your-mixes").Style(style.Justify(style.SpaceBetween), style.Margin(0, 0, 8))
		// Its menu shows again the places hidden.
		s.contextMenu(head, func(m *ui.Menu) {
			all := s.sideEntries()
			for _, e := range all {
				if e.hidden {
					m.Item(locales.RailShowInSidebar(e.title)).OnClick(func() {
						s.hidePlace(all, e.key, false)
					})
				}
			}
		})
		head.Children(func() {
			ui.Text(k.words(locales.RailYourMixes())).Style(style.FontSize(k.bodySize()), style.TextColor(k.accent))
			s.iconButton("new-mix", "plus", locales.RailNewMix(), false, 18).OnClick(func() {
				s.newMix()
			})
		})
		ui.Show(func() bool {
			libVer.Get()
			s.prefs.Get()
			return slices.ContainsFunc(s.sideEntries(), func(e sideEntry) bool { return sideKind(e.key) != sidePlace })
		}, s.sideSearch)
		rows := ui.ScrollView().Style(style.Grow(1), style.MinHeight(0))
		s.readRoom(readRoom{box: namedOver(rows, locales.RailYourMixes), aside: true})
		rows.Children(func() {
			ui.Dynamic(func() {
				libVer.Get()
				s.prefs.Get()
				text := strings.TrimSpace(query.Get())
				all := s.sideEntries()
				var shown []sideEntry
				var keys []string
				for _, e := range all {
					if !e.hidden && sideShows(e, text) {
						shown = append(shown, e)
						keys = append(keys, e.key)
					}
				}
				v := s.folderViewOf(text, all, keys)
				for _, e := range shown {
					if sideKind(e.key) == sideFolder {
						s.folderRows(e, v)
						continue
					}
					s.sideEntryLink(e, all, keys, v.rows)
				}
				if text != "" && len(shown) == 0 {
					ui.Text(locales.RailNothingMatches(text)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Padding(7, 0, 7, 0))
				}
			})
		})
	})
}

// sideSearch is the box over Your mixes that searches it.
func (s *shell) sideSearch() {
	k := &s.lk
	query := s.sideText()
	box := ui.Row().Style(k.oneLine(32), style.NoShrink(true), style.Gap(8), style.Padding(0, 10, 0, 10), style.Cursor(style.CursorText), style.Margin(0, 0, 6))
	var in *ui.TextInputElement
	box.Children(func() {
		ui.Icon(icon("search")).Style(style.FontSize(14), style.TextColor(k.muted))
		in = s.keyboardIn(ui.TextInputBase(query), fieldFind).Placeholder(k.sentence(locales.RailSearch()))
		in.Key("side-search").Style(style.Grow(1), style.MinWidth(0), style.FontSize(k.smallSize())).Label(locales.LibraryMixesSearchLabel())
		// Escape clears what was typed, and goes on once it's clear.
		in.OnKey(func(ev ui.KeyEvent) bool {
			if ev.Key != ui.KeyEscape || ev.Mods != 0 || query.Peek() == "" {
				return false
			}
			query.Set("")
			return true
		})
	})
	focused := func() bool { return in.Focused() }
	k.fieldEdge(box, focused, k.round(32))
	box.Style(style.BorderWidth(func() float32 {
		if focused() || !k.tonal {
			if focused() {
				return 2
			}
			return k.line
		}
		return 0
	}), style.BorderColor(func() style.Color {
		if focused() {
			return k.accent
		}
		return k.outline
	}))
	if k.tonal {
		box.Style(style.Background(k.surface2), style.When(focused, style.BorderWidth(2)))
	}
}

// sideEntryLink is the link of the entry e of Your mixes, which opens
// what it names, and moves as the package's comment tells, among the
// entries of keys shown, of all: with Alt and the arrows, onto those of
// rows, the entries beside it of its folder, or of none.
func (s *shell) sideEntryLink(e sideEntry, all []sideEntry, keys, rows []string) {
	k := &s.lk
	label := e.title
	if e.pinned {
		label = locales.LibraryPinnedTile(e.title)
	}
	link := s.buttonBase().Key(e.key).Style(style.Justify(style.SpaceBetween), style.Gap(8), style.Padding(7, 0), style.Cursor(style.CursorPointer)).Label(label)
	link.OnClick(func() {
		s.navigate(e.to)
	})
	s.contextMenu(link, func(m *ui.Menu) {
		if sideKind(e.key) == sidePlace {
			m.Item(locales.RailHideFromSidebar()).OnClick(func() {
				s.hidePlace(all, e.key, true)
			})
			return
		}
		s.pinItem(m, e.mark)
		if e.mark.Kind == library.MarkPlaylist {
			s.folderItems(m, e.mark)
		}
	})
	s.orderable(link, link, "side", e.key, rows, false, s.sideMovable, func(from, onto string) { s.sideMove(all, keys, from, onto) })
	hov := ui.NewSignal(false)
	s.rowHover(link, hov)
	link.Children(func() {
		if e.pinned {
			s.pinMark()
		}
		ui.Text(e.title).Style(style.FontSize(k.bodySize()), style.SingleLine(true), style.Grow(1), style.MinWidth(0), style.TextColor(func() style.Color {
			if hov.Get() || s.router.Path() == e.to {
				return k.accent
			}
			return k.text
		}))
		if e.count >= 0 {
			ui.Text(count(e.count)).Style(style.FontSize(k.smallSize()), style.TextColor(k.accent), style.FontFeatures("tnum"))
		} else {
			s.sourceMark(e.source, false)
		}
	})
}
