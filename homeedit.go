package main

// Editing Home: Edit home, at its top, lists its shelves in the order Home
// shows them. The user drags one onto another, which it takes the place
// of, or moves it a place up or down with Alt+Up and Alt+Down, as a mix's
// tracks move (mixorder.go's way, for shelves); hides it, or removes one
// they added; brings hidden ones back from the list under them; adds a
// shelf; and Reset puts Home back as it comes. Each change is kept at once
// in settings.json (homelayout.go). Edit tabs arranges the Library's tabs
// with the same rows (librarytabs.go).

import (
	"context"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// homeArrange is Home's own state: the shelf the keys moved last, which
// takes the focus at its new place, and the items of the shelves made of the library
// and the downloads, and of Picked for you (homeshelves.go).
type homeArrange struct {
	focus  string
	memos  map[string]*homeMemo
	picked pickedMemo
}

// arrangeDrag is a row of a list the user arranges dragged: the list's
// name, and the row's key.
type arrangeDrag struct{ list, key string }

// arrangement is a list the user arranges, as Edit home's shelves and
// Edit tabs' tabs (librarytabs.go): its name, the arrangement it changes,
// which set keeps, and the rows it shows; focus is the key of the row the
// keys moved last, which takes the focus at its new place.
type arrangement struct {
	list  string
	full  []settings.Arranged
	shown []settings.Arranged
	set   func(layout []settings.Arranged)
	focus *string
}

// setHomeShelves keeps layout as Home's arrangement.
func (s *shell) setHomeShelves(layout []settings.HomeShelf) {
	if layout == nil {
		layout = []settings.HomeShelf{}
	}
	s.set.HomeShelves = layout
	s.save()
	s.touch()
}

// homeArrangement returns the arrangement an edit of Home starts from,
// with every shelf Home shows now in its place (arranged), and whether
// the edit lists the shelf of a key: one Home shows now, one the user
// added, or one whose service still loads or failed, which may still
// have it. A shelf of a service that answered with others is gone.
func homeArrangement(layout []settings.HomeShelf, groups []*homeGroup) (full []settings.HomeShelf, listed func(key string) bool) {
	var rows []homeRow
	shows := map[string]bool{}
	for _, g := range groups {
		if g.added {
			rows = append(rows, homeRow{key: g.key, title: g.title})
			shows[g.key] = true
			continue
		}
		if !g.done {
			continue
		}
		for _, sh := range g.shelves {
			rows = append(rows, homeRow{key: sh.key, title: sh.title})
			shows[sh.key] = true
		}
	}
	// service is the group of the service of key, nil for the user's own.
	service := func(key string) *homeGroup {
		if g := groupOf(groups, key); g != nil && g.source != "" && !g.added {
			return g
		}
		return nil
	}
	gone := func(key string) bool {
		g := service(key)
		return g != nil && g.done && g.err == nil && len(g.shelves) > 0
	}
	listed = func(key string) bool {
		if shows[key] {
			return true
		}
		g := service(key)
		return g != nil && (!g.done || g.err != nil)
	}
	return arranged(layout, rows, gone), listed
}

// homeSourceLabel names where the shelves of source come from, as Home's
// pivots do: "Yours" for the user's own.
func homeSourceLabel(source media.Source) string {
	for _, f := range homeFilters {
		if f.source == source {
			return f.label()
		}
	}
	return homeFilters[1].label()
}

// homeEditor is Home as the user edits it, as the package's comment
// tells.
func (s *shell) homeEditor() {
	k := &s.lk

	s.fetchShelfChoices()
	layout := s.set.HomeShelves
	groups := s.homeGroups(layout)
	full, listed := homeArrangement(layout, groups)
	var shown, hidden []settings.HomeShelf
	for _, e := range full {
		switch {
		case e.Hidden:
			hidden = append(hidden, e)
		case listed(e.Key):
			shown = append(shown, e)
		}
	}
	if systemBarNames(s) {
		ui.Box().Style(style.Height(16), style.NoShrink(true))
	}
	bar, _ := s.pinRow("home-edit-bar")
	bar.Style(style.Gap(8), style.Wrap(true)).Children(func() {
		s.button("home-done", locales.HomeEditDone(), true).OnClick(func() {
			s.homeEditing().Set(false)
			s.pageScrolled().ScrollTo(0, 0)
		})
		s.menuOn(s.button("home-add", locales.HomeEditAddShelf(), false), func(m *ui.Menu) { s.addShelfMenu(m, full) })
		s.button("home-reset", locales.HomeEditReset(), false).Disabled(len(layout) == 0 && !s.set.HideHomeTiles && !s.set.HideSpotifyTile).OnClick(func() {
			s.homeResetting().Set(true)
		})
	})
	ui.Text(s.hintFor(locales.HomeEditHint, locales.HomeEditHintTouch, locales.HomeEditHintRemote)).
		Style(style.FontSize(k.bodySize()), style.TextColor(k.muted), style.MaxWidth(640)).Style(style.Margin(0, 0, 24))
	shownTiles, hiddenTiles := s.homeTileToggles()
	if len(shownTiles) > 0 {
		ui.Column().Key("home-tiles").Style(style.Gap(4)).Style(style.Margin(0, 0, 12)).Children(func() {
			for _, t := range shownTiles {
				s.homeTileEditRow(t)
			}
		})
	}
	a := arrangement{list: "home", full: full, shown: shown, set: s.setHomeShelves, focus: &s.home.focus}
	ui.Column().Key("home-shelves").Style(style.Gap(4)).Style(style.Margin(0, 0, k.sections())).Children(func() {
		for i, e := range shown {
			s.homeEditRow(a, i, e)
		}
	})
	for _, g := range groups {
		if !g.done && !g.added {
			s.loading()
			break
		}
	}
	if len(hiddenTiles) > 0 || len(hidden) > 0 {
		s.sectionTitle(locales.HomeEditHidden())
		ui.Column().Key("home-hidden").Style(style.Gap(4)).Children(func() {
			for _, t := range hiddenTiles {
				s.homeTileHiddenRow(t)
			}
			for _, e := range hidden {
				s.arrangeHiddenRow(a, e, []string{homeSourceLabel(keySource(e.Key))})
			}
		})
	}
}

// homeToggle is a fixed tile control in Edit home (all top tiles, or the
// Add Spotify tile alone) that hides or brings back its tiles without
// changing HomeShelves.
type homeToggle struct {
	key, title string
	source     media.Source
	hidden     bool
	set        func(bool)
}

// homeTileToggles returns the fixed tile controls Edit home lists, split into
// those shown now and those under Hidden. Add Spotify is listed only while the
// tile can appear on Home (Spotify turned on, not signed in, once accounts
// have loaded) and the top tiles are shown, since hiding all top tiles hides
// Add Spotify with them.
func (s *shell) homeTileToggles() (shown, hidden []homeToggle) {
	add := func(t homeToggle) {
		if t.hidden {
			hidden = append(hidden, t)
		} else {
			shown = append(shown, t)
		}
	}
	add(homeToggle{
		key:    "tiles",
		title:  locales.HomeEditTopTiles(),
		source: media.SourceLocal,
		hidden: s.set.HideHomeTiles,
		set:    func(hide bool) { s.set.HideHomeTiles = hide; s.save() },
	})
	if s.spotifyTileEligible() && !s.set.HideHomeTiles {
		add(homeToggle{
			key:    "spotify-tile",
			title:  locales.HomeAddSpotify(),
			source: media.SourceSpotify,
			hidden: s.set.HideSpotifyTile,
			set:    func(hide bool) { s.set.HideSpotifyTile = hide; s.save() },
		})
	}
	return shown, hidden
}

// spotifyTileEligible reports whether Home can offer the Add Spotify tile:
// Spotify is turned on, and the user is not signed in to it, matching homePage.
func (s *shell) spotifyTileEligible() bool {
	if !s.set.SpotifyOn {
		return false
	}
	accounts := fetch(s, "accounts", func(ctx context.Context) (app.AccountsStatus, error) { return s.svc.Accounts.Status(ctx), nil })
	return accounts.done && !accounts.value.Spotify.SignedIn
}

// arrangeLead returns the start padding, gap, and leading spacer width for
// non-draggable rows so their titles align with arrangeRow on every form
// factor (#1244).
func arrangeLead() (padStart, gap, leadW float32) {
	if onPhone {
		return 0, 4, 44
	}
	return 16, 12, 10
}

// homeTileEditRow is the row of a shown fixed tile control in Edit home,
// styled like arrangeFixedRow: it stays at the top of Home and can only be
// hidden.
func (s *shell) homeTileEditRow(t homeToggle) {
	c := ui.Current()
	k := &s.lk
	sub := homeSourceLabel(t.source)
	padStart, gap, leadW := arrangeLead()
	ui.Row().Key("home-row-"+t.key).Style(k.arrangedRow([]string{sub}), style.PaddingStart(padStart), style.PaddingEnd(8), style.Gap(gap), style.Radius(k.radiusSm), style.Background(k.surface2)).Label(locales.HomeEditRowLabel(t.title, sub)).Children(func() {
		ui.Box().Style(style.Width(leadW), style.Height(16), style.NoShrink(true))
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(t.title).Style(style.FontSize(k.bodySize()), k.wholeLines(1), style.MinWidth(0))
			ui.Text(sub).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), k.wholeLines(1))
		})
		s.iconButton("home-hide-"+t.key, "close", locales.HomeEditHide(t.title), false, 16).OnClick(func() {
			t.set(true)
			c.Announce(locales.ArrangeHidden(t.title))
		})
	})
}

// homeTileHiddenRow is the row of a hidden fixed tile control under Hidden in
// Edit home, styled like arrangeHiddenRow.
func (s *shell) homeTileHiddenRow(t homeToggle) {
	c := ui.Current()
	k := &s.lk
	sub := homeSourceLabel(t.source)
	ui.Row().Key("home-hidden-"+t.key).Style(k.arrangedRow([]string{sub}), style.PaddingStart(16), style.PaddingEnd(8), style.Gap(12)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(t.title).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted), k.wholeLines(1), style.MinWidth(0))
			ui.Text(sub).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), k.wholeLines(1))
		})
		s.button("home-show-"+t.key, locales.HomeEditShow(), false).Label(locales.HomeEditShowTitle(t.title)).OnClick(func() {
			t.set(false)
			c.Announce(locales.ArrangeShown(t.title))
		})
	})
}

// homeEditRow is the row of the shelf e, at i of the shelves a shows,
// which removes a shelf the user added, and hides the others.
func (s *shell) homeEditRow(a arrangement, i int, e settings.HomeShelf) {
	from := homeSourceLabel(keySource(e.Key))
	s.arrangeRow(a, i, e, locales.HomeEditRowLabel(e.Title, from), []string{from}, func() {
		if addedKind(e.Key) {
			s.iconButton("home-remove-"+e.Key, "trash", locales.HomeEditRemove(e.Title), false, 16).OnClick(func() {
				a.set(withoutShelf(a.full, e.Key))
			})
		} else {
			s.iconButton("home-hide-"+e.Key, "close", locales.HomeEditHide(e.Title), false, 16).OnClick(func() {
				s.arrangeHidden(a, e, true)
			})
		}
	})
}

// arrangeRow is the row of e, at i of the rows a shows, which drags onto
// another and moves with Alt+Up and Alt+Down while it has the focus: label
// is what screen readers call it, sub what shows under its title, if
// anything, and end builds its buttons.
func (s *shell) arrangeRow(a arrangement, i int, e settings.Arranged, label string, sub []string, end func()) {
	k := &s.lk
	// gripping is whether the grip, on phones, drags the row.
	gripping := ui.NewSignal(false)
	row := ui.Row().Key(a.list+"-row-"+e.Key).Style(k.arrangedRow(sub), style.PaddingEnd(8), style.Radius(k.radiusSm), style.Background(k.surface2),
		s.hover(style.Background(k.surface2.Mix(k.text, 0.06))), style.When(gripping.Get, style.Opacity(0.4))).Label(label).Focusable()
	s.keepsClear(row)
	if onPhone {
		// On phones, tablets and TVs, only the grip handle starts a drag so
		// swiping the card body scrolls the list (#1244).
		row.Style(style.PaddingStart(0), style.Gap(4))
	} else {
		row.Style(style.PaddingStart(16), style.Gap(12), style.Cursor(style.CursorGrab))
		row.Drag(arrangeDrag{a.list, e.Key})
	}
	// The accent's line shows where it goes: below, from above, and
	// above, from below.
	dragOrder(s, row, func(d arrangeDrag) orderLine {
		switch {
		case d.list != a.list || d.key == e.Key:
			return lineNone
		case shelfAt(a.shown, d.key) < i:
			return lineBottom
		}
		return lineTop
	}, func(d arrangeDrag) { s.arrangeMoved(a, d.key, e.Key) })
	step := func(to int) {
		if to >= 0 && to < len(a.shown) {
			s.arrangeMoved(a, e.Key, a.shown[to].Key)
			*a.focus = e.Key
			s.touch()
		}
	}
	row.OnShortcut(ui.Alt, ui.KeyUp, func() { step(i - 1) })
	row.OnShortcut(ui.Alt, ui.KeyDown, func() { step(i + 1) })
	if *a.focus == e.Key {
		*a.focus = ""
		s.focusMoved(row)
	}
	row.Children(func() {
		if onPhone {
			grip := ui.Box().Key(a.list+"-grip-"+e.Key).Style(style.Width(44), style.Height(k.rowHeight(sub)), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorGrab),
				style.When(gripping.Get, style.Background(k.surface3), style.Radius(k.radiusSm)))
			// A finger moving on it drags at once, without holding it first,
			// as what drags along the way the page scrolls does.
			grip.Drag(arrangeDrag{a.list, e.Key}).DragAxis(style.Vertical).OnPointer(func(ui.PointerEvent) {})
			grip.OnDragging(func(on bool) { gripping.Set(on) })
			grip.Children(func() { s.grip() })
		} else {
			s.grip()
		}
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(e.Title).Style(style.FontSize(k.bodySize()), k.wholeLines(1), style.MinWidth(0))
			for _, line := range sub {
				ui.Text(line).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), k.wholeLines(1))
			}
		})
		// The button keeps the focus, not the row, so OK again moves it on.
		s.moveButtons(a.list+"-"+e.Key, i, len(a.shown), func(by int) { step(i + by); *a.focus = "" })
		end()
	})
}

// moveButtons are the Move up and Move down buttons of the item at i of n,
// on a TV, where a remote can't drag it nor press Alt+Up: step moves it by
// one place, -1 up or 1 down, and does nothing past either end. Elsewhere
// they don't show (#1299).
func (s *shell) moveButtons(key string, i, n int, step func(by int)) {
	if !television() {
		return
	}
	// The button pressed has the focus where its item went, or the other
	// one at an end, for the remote to go on from.
	focus := s.moveFocus
	if focus == key+"-up" && i == 0 {
		focus = key + "-down"
	} else if focus == key+"-down" && i == n-1 {
		focus = key + "-up"
	}
	button := func(key, name, label string, off bool, by int) {
		b := s.iconButton(key, name, label, false, 16).Style(style.NoShrink(true)).Disabled(off)
		b.OnClick(func() {
			step(by)
			s.moveFocus = key
			s.touch()
		})
		if focus == key {
			s.moveFocus = ""
			s.focusMoved(b)
		}
	}
	button(key+"-up", "chevronUp", locales.PhonePageMoveUp(), i == 0, -1)
	button(key+"-down", "chevronDown", locales.PhonePageMoveDown(), i == n-1, 1)
}

// arrangeHiddenRow is the row of e, which the user hid of the list a, and
// which Show brings back where it was; sub shows under its title, if
// anything.
func (s *shell) arrangeHiddenRow(a arrangement, e settings.Arranged, sub []string) {
	k := &s.lk
	ui.Row().Key(a.list+"-hidden-"+e.Key).Style(k.arrangedRow(sub), style.PaddingStart(16), style.PaddingEnd(8), style.Gap(12)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(e.Title).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted), k.wholeLines(1), style.MinWidth(0))
			for _, line := range sub {
				ui.Text(line).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), k.wholeLines(1))
			}
		})
		s.button(a.list+"-show-"+e.Key, locales.HomeEditShow(), false).Label(locales.HomeEditShowTitle(e.Title)).OnClick(func() {
			s.arrangeHidden(a, e, false)
		})
	})
}

// rowHeight is the height of a row of an arranged list with the lines sub
// under its title: 56, and 72 for two, or more for larger text.
func (k *look) rowHeight(sub []string) float32 {
	if len(sub) > 1 {
		return k.tall(72, k.bodySize(), k.smallSize(), k.smallSize())
	}
	return k.tall(56, k.bodySize(), k.smallSize())
}

// arrangedRow gives a row of an arranged list its height (rowHeight), and more
// where its lines go on over others, as large text does.
func (k *look) arrangedRow(sub []string) style.Attr {
	if k.large() {
		return style.Of(style.MinHeight(k.rowHeight(sub)), style.PaddingY(6))
	}
	return style.Height(k.rowHeight(sub))
}

// grip is the dots that tell a row drags.
func (s *shell) grip() {
	ink := s.lk.muted
	ui.Box().Style(style.Width(10), style.Height(16), style.NoShrink(true)).PassThrough(true).Draw(func(p *ui.Painter, r ui.Rect) {
		for row := range 3 {
			for col := range 2 {
				p.Fill(ui.Rect{X: r.X + 1 + float32(col)*5, Y: r.Y + 2 + float32(row)*5, W: 3, H: 3}, ink, 1.5)
			}
		}
	})
}

// fetchShelfChoices fetches what Add a shelf offers of the services the
// user signed in to: their playlists, and the artists they follow there.
func (s *shell) fetchShelfChoices() {
	accounts := s.accounts()
	col := s.svc.Collection
	if accounts.YouTube.SignedIn {
		s.youtubePlaylists()
		s.youtubeArtists()
	}
	if accounts.Spotify.SignedIn {
		fetch(s, "spotify:playlists", col.SpotifyPlaylists)
		fetch(s, "spotify:artists", col.SpotifyArtists)
	}
}

// addShelfMenu is the menu of Add a shelf: one of the user's mixes, a
// playlist of their library on a service, an artist's new releases, what
// they played lately or most this month, or their downloads. Each is
// checked while Home shows it, and choosing it again takes it off; one
// added goes first, where the user sees it.
func (s *shell) addShelfMenu(m *ui.Menu, full []settings.HomeShelf) {
	item := func(m *ui.Menu, key, title string) {
		i := shelfAt(full, key)
		on := i >= 0 && !full[i].Hidden
		m.Item(title).Checked(on).OnClick(func() {
			switch {
			case !on:
				s.setHomeShelves(withAdded(full, key, title))
			case addedKind(key):
				s.setHomeShelves(withoutShelf(full, key))
			default:
				s.setHomeShelves(withHidden(full, key, true))
			}
		})
	}
	s.submenu(m, locales.HomeEditOneMix(), func(m *ui.Menu) {
		mixes := s.svc.Collection.Playlists()
		if len(mixes) == 0 {
			m.Item(locales.HomeEditNoMixes()).Disabled(true)
		}
		for _, p := range mixes {
			item(m, homePlaylist+p.ID, p.Title)
		}
	})
	accounts := s.accounts()
	playlists := func(title string, source media.Source, l *loaded[[]media.Playlist]) {
		s.submenu(m, title, func(m *ui.Menu) {
			switch {
			case !l.done:
				m.Item(locales.HomeEditLoadingPlaylists()).Disabled(true)
			case !listCame(l.err):
				m.Item(locales.HomeEditLoadFailed()).Disabled(true)
			case len(l.value) == 0:
				m.Item(locales.HomeEditNoPlaylists()).Disabled(true)
			}
			hidden := 0
			for _, p := range l.value {
				if s.tracksHidden(p) {
					hidden++
					continue
				}
				item(m, homePlaylist+p.ID, p.Title)
			}
			if hidden > 0 {
				m.Item(locales.HomeEditSpotifyHidden()).Disabled(true)
			}
			// Of a list that came in part, those that came, and how many.
			s.shortListItem(m, string(source)+":playlists", "playlists", source, l.err)
		})
	}
	if accounts.YouTube.SignedIn {
		playlists(locales.HomeEditYouTubePlaylist(), media.SourceYouTube, s.youtubePlaylists())
	}
	if accounts.Spotify.SignedIn {
		playlists(locales.HomeEditSpotifyPlaylist(), media.SourceSpotify, fetch(s, "spotify:playlists", s.svc.Collection.SpotifyPlaylists))
	}
	s.submenu(m, locales.HomeEditArtistReleases(), func(m *ui.Menu) {
		artists := s.followedEverywhere()
		if len(artists) == 0 {
			m.Item(locales.HomeEditFollowArtist()).Disabled(true)
		}
		for _, a := range artists {
			item(m, homeArtist+a.ID, locales.HomeEditNewFrom(a.Name))
		}
	})
	m.Separator()
	item(m, homeRecent, locales.HomeEditRecent())
	item(m, homeTopMonth, locales.HomeEditMostPlayed())
	item(m, homeDownloads, locales.RailDownloads())
	item(m, homePicked, locales.ShelvesPicked())
	item(m, homeNotPlayed, locales.ShelvesNotPlayedLately())
}

// followedEverywhere returns the artists the user follows, in MixMusic,
// then on the services they signed in to, as those were read, whole or in
// part, each once.
func (s *shell) followedEverywhere() []media.Artist {
	artists := s.svc.Collection.FollowedArtists()
	seen := map[string]bool{}
	for _, a := range artists {
		seen[a.ID] = true
	}
	for _, key := range []string{"youtube:artists", "spotify:artists"} {
		if l, ok := s.loads[key].(*loaded[[]media.Artist]); ok && l.done && listCame(l.err) && s.signedIn(keySource(key)) {
			for _, a := range l.value {
				if !seen[a.ID] {
					seen[a.ID] = true
					artists = append(artists, a)
				}
			}
		}
	}
	return artists
}
