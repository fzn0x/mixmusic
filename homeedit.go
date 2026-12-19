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

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// homeArrange is Home's own state: whether it shows as the user edits it,
// the shelf the keys moved last, which takes the focus at its new place,
// whether Reset asks, and the items of the shelves made of the library
// and the downloads, and of Picked for you (homeshelves.go).
type homeArrange struct {
	editing, resetting bool
	focus              string
	memos              map[string]*homeMemo
	picked             pickedMemo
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
func (s *shell) homeEditor(c *ui.Context) {
	k := &s.lk
	// The menu of Add a shelf lists what was fetched as it opened.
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
	if systemBarNames(s, c) {
		ui.Box(c).Height(16).Shrink(0)
	}
	bar, _ := s.pinRow(c, "home-edit-bar")
	bar.Gap(8).Wrap().Children(func() {
		if s.button(c, "home-done", locales.HomeEditDone(), true).Clicked() {
			s.home.editing = false
			s.pageScrolled().Y = 0
		}
		s.button(c, "home-add", locales.HomeEditAddShelf(), false).Menu(func(m *ui.Menu) { s.addShelfMenu(m, full) })
		if s.button(c, "home-reset", locales.HomeEditReset(), false).Disabled(len(layout) == 0 && !s.set.HideHomeTiles && !s.set.HideSpotifyTile).Clicked() {
			s.home.resetting = true
		}
	})
	ui.Text(c, s.hintFor(locales.HomeEditHint, locales.HomeEditHintTouch, locales.HomeEditHintRemote)).
		FontSize(k.bodySize()).TextColor(k.muted).MaxWidth(640).Margin(0, 0, 24)
	shownTiles, hiddenTiles := s.homeTileToggles()
	if len(shownTiles) > 0 {
		ui.Column(c.Key("home-tiles")).Gap(4).Margin(0, 0, 12).Children(func() {
			for _, t := range shownTiles {
				s.homeTileEditRow(c, t)
			}
		})
	}
	a := arrangement{list: "home", full: full, shown: shown, set: s.setHomeShelves, focus: &s.home.focus}
	ui.Column(c.Key("home-shelves")).Gap(4).Margin(0, 0, k.sections()).Children(func() {
		for i, e := range shown {
			s.homeEditRow(c, a, i, e)
		}
	})
	for _, g := range groups {
		if !g.done && !g.added {
			s.loading(c)
			break
		}
	}
	if len(hiddenTiles) > 0 || len(hidden) > 0 {
		s.sectionTitle(c, locales.HomeEditHidden())
		ui.Column(c.Key("home-hidden")).Gap(4).Children(func() {
			for _, t := range hiddenTiles {
				s.homeTileHiddenRow(c, t)
			}
			for _, e := range hidden {
				s.arrangeHiddenRow(c, a, e, []string{homeSourceLabel(keySource(e.Key))})
			}
		})
	}
	if s.confirm(c, "home-reset", &s.home.resetting, locales.HomeEditReset(),
		locales.HomeEditResetBody(), locales.HomeEditResetButton()) {
		s.set.HideHomeTiles = false
		s.set.HideSpotifyTile = false
		s.setHomeShelves(nil)
		c.Announce(locales.ArrangeResetDone(locales.RailHome()))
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
func (s *shell) homeTileEditRow(c *ui.Context, t homeToggle) {
	k := &s.lk
	sub := homeSourceLabel(t.source)
	padStart, gap, leadW := arrangeLead()
	ui.Row(c.Key("home-row-" + t.key)).Height(56).PaddingStart(padStart).PaddingEnd(8).Gap(gap).Radius(k.radiusSm).
		Background(k.surface2).Label(locales.HomeEditRowLabel(t.title, sub)).Children(func() {
		ui.Box(c).Size(leadW, 16).Shrink(0)
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, t.title).FontSize(k.bodySize()).SingleLine().MinWidth(0)
			ui.Text(c, sub).FontSize(k.smallSize()).TextColor(k.muted).SingleLine()
		})
		if s.iconButton(c, "home-hide-"+t.key, "close", locales.HomeEditHide(t.title), false, 16).Clicked() {
			t.set(true)
			c.Announce(locales.ArrangeHidden(t.title))
		}
	})
}

// homeTileHiddenRow is the row of a hidden fixed tile control under Hidden in
// Edit home, styled like arrangeHiddenRow.
func (s *shell) homeTileHiddenRow(c *ui.Context, t homeToggle) {
	k := &s.lk
	sub := homeSourceLabel(t.source)
	ui.Row(c.Key("home-hidden-" + t.key)).Height(56).PaddingStart(16).PaddingEnd(8).Gap(12).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, t.title).FontSize(k.bodySize()).TextColor(k.muted).SingleLine().MinWidth(0)
			ui.Text(c, sub).FontSize(k.smallSize()).TextColor(k.muted).SingleLine()
		})
		if s.button(c, "home-show-"+t.key, locales.HomeEditShow(), false).Label(locales.HomeEditShowTitle(t.title)).Clicked() {
			t.set(false)
			c.Announce(locales.ArrangeShown(t.title))
		}
	})
}

// homeEditRow is the row of the shelf e, at i of the shelves a shows,
// which removes a shelf the user added, and hides the others.
func (s *shell) homeEditRow(c *ui.Context, a arrangement, i int, e settings.HomeShelf) {
	from := homeSourceLabel(keySource(e.Key))
	s.arrangeRow(c, a, i, e, locales.HomeEditRowLabel(e.Title, from), []string{from}, func() {
		if addedKind(e.Key) {
			if s.iconButton(c, "home-remove-"+e.Key, "trash", locales.HomeEditRemove(e.Title), false, 16).Clicked() {
				a.set(withoutShelf(a.full, e.Key))
			}
		} else if s.iconButton(c, "home-hide-"+e.Key, "close", locales.HomeEditHide(e.Title), false, 16).Clicked() {
			s.arrangeHidden(c, a, e, true)
		}
	})
}

// arrangeRow is the row of e, at i of the rows a shows, which drags onto
// another and moves with Alt+Up and Alt+Down while it has the focus: label
// is what screen readers call it, sub what shows under its title, if
// anything, and end builds its buttons.
func (s *shell) arrangeRow(c *ui.Context, a arrangement, i int, e settings.Arranged, label string, sub []string, end func()) {
	k := &s.lk
	row := ui.Row(c.Key(a.list + "-row-" + e.Key)).Height(rowHeight(sub)).PaddingEnd(8).Radius(k.radiusSm).
		Background(k.surface2).Label(label).Focusable()
	if onPhone {
		// On phones, tablets and TVs, only the grip handle starts a drag so
		// swiping the card body scrolls the list (#1244).
		row.PaddingStart(0).Gap(4)
	} else {
		row.PaddingStart(16).Gap(12).Cursor(ui.CursorGrab)
		row.Drag(arrangeDrag{a.list, e.Key})
		if row.Dragging() {
			row.Opacity(0.4)
		}
	}
	if row.Hovered() {
		row.Background(k.surface2.Mix(k.text, 0.06))
	}
	if d, over := ui.DragOver[arrangeDrag](row); over && d.list == a.list && d.key != e.Key {
		// The accent's line shows where it goes: below, from above, and
		// above, from below.
		if shelfAt(a.shown, d.key) < i {
			row.InsetShadow(0, -2, 0, 0, k.accent)
		} else {
			row.InsetShadow(0, 2, 0, 0, k.accent)
		}
	}
	if d, ok := ui.Drop[arrangeDrag](row); ok && d.list == a.list && d.key != e.Key {
		s.arrangeMoved(c, a, d.key, e.Key)
	}
	step := func(to int) {
		if to >= 0 && to < len(a.shown) {
			s.arrangeMoved(c, a, e.Key, a.shown[to].Key)
			*a.focus = e.Key
		}
	}
	row.OnShortcut(ui.Alt, ui.KeyUp, func() { step(i - 1) })
	row.OnShortcut(ui.Alt, ui.KeyDown, func() { step(i + 1) })
	if *a.focus == e.Key {
		*a.focus = ""
		row.Focus().ScrollIntoView()
	}
	row.Children(func() {
		if onPhone {
			grip := ui.Box(c.Key(a.list+"-grip-"+e.Key)).Size(44, rowHeight(sub)).Shrink(0).Center().Cursor(ui.CursorGrab)
			grip.Drag(arrangeDrag{a.list, e.Key})
			if grip.Dragging() {
				row.Opacity(0.4)
				grip.Background(k.surface3).Radius(k.radiusSm)
			}
			grip.Children(func() { s.grip(c) })
		} else {
			s.grip(c)
		}
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, e.Title).FontSize(k.bodySize()).SingleLine().MinWidth(0)
			for _, line := range sub {
				ui.Text(c, line).FontSize(k.smallSize()).TextColor(k.muted).SingleLine()
			}
		})
		// The button keeps the focus, not the row, so OK again moves it on.
		s.moveButtons(c, a.list+"-"+e.Key, i, len(a.shown), func(by int) { step(i + by); *a.focus = "" })
		end()
	})
}

// moveButtons are the Move up and Move down buttons of the item at i of n,
// on a TV, where a remote can't drag it nor press Alt+Up: step moves it by
// one place, -1 up or 1 down, and does nothing past either end. Elsewhere
// they don't show (#1299).
func (s *shell) moveButtons(c *ui.Context, key string, i, n int, step func(by int)) {
	if !television() {
		return
	}
	if s.iconButton(c, key+"-up", "chevronUp", locales.PhonePageMoveUp(), false, 16).Shrink(0).Disabled(i == 0).Clicked() {
		step(-1)
	}
	if s.iconButton(c, key+"-down", "chevronDown", locales.PhonePageMoveDown(), false, 16).Shrink(0).Disabled(i == n-1).Clicked() {
		step(1)
	}
}

// arrangeHiddenRow is the row of e, which the user hid of the list a, and
// which Show brings back where it was; sub shows under its title, if
// anything.
func (s *shell) arrangeHiddenRow(c *ui.Context, a arrangement, e settings.Arranged, sub []string) {
	k := &s.lk
	ui.Row(c.Key(a.list + "-hidden-" + e.Key)).Height(rowHeight(sub)).PaddingStart(16).PaddingEnd(8).Gap(12).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, e.Title).FontSize(k.bodySize()).TextColor(k.muted).SingleLine().MinWidth(0)
			for _, line := range sub {
				ui.Text(c, line).FontSize(k.smallSize()).TextColor(k.muted).SingleLine()
			}
		})
		if s.button(c, a.list+"-show-"+e.Key, locales.HomeEditShow(), false).Label(locales.HomeEditShowTitle(e.Title)).Clicked() {
			s.arrangeHidden(c, a, e, false)
		}
	})
}

// rowHeight is the height of a row of an arranged list with the lines sub
// under its title: 56, and 72 for two.
func rowHeight(sub []string) float32 {
	if len(sub) > 1 {
		return 72
	}
	return 56
}

// grip is the dots that tell a row drags.
func (s *shell) grip(c *ui.Context) {
	ink := s.lk.muted
	ui.Box(c).Size(10, 16).Shrink(0).PassThrough().Draw(func(p *ui.Painter, r ui.Rect) {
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
		if !m.Item(title).Checked(on).Chosen() {
			return
		}
		switch {
		case !on:
			s.setHomeShelves(withAdded(full, key, title))
		case addedKind(key):
			s.setHomeShelves(withoutShelf(full, key))
		default:
			s.setHomeShelves(withHidden(full, key, true))
		}
	}
	m.Submenu(locales.HomeEditOneMix(), func(m *ui.Menu) {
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
		m.Submenu(title, func(m *ui.Menu) {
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
	m.Submenu(locales.HomeEditArtistReleases(), func(m *ui.Menu) {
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
