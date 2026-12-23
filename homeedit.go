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
func (s *shell) homeEditor() {
	c := ui.Current(
	// The menu of Add a shelf lists what was fetched as it opened.
	)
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
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if systemBarNames(s) {
		ui.Box().Style(style.Height(16), style.NoShrink(true))
	}
	bar, _ := s.pinRow("home-edit-bar")
	bar.Gap(8).Wrap().Children(func() {
		// TODO(mygo 1.0): this handler changes s.home.editing, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.button("home-done", locales.HomeEditDone(), true).OnClick(func() {
			s.home.editing = false
			s.pageScrolled().Y = 0
		})
		s.button("home-add", locales.HomeEditAddShelf(), false).Menu(func(m *ui.Menu) { s.addShelfMenu(m, full) })
		// TODO(mygo 1.0): this handler changes s.home.resetting, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.button("home-reset", locales.HomeEditReset(), false).Disabled(len(layout) == 0 && !s.set.HideHomeTiles && !s.set.HideSpotifyTile).OnClick(func() {
			s.home.resetting = true
		})
	})
	// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Text(s.hintFor(locales.HomeEditHint, locales.HomeEditHintTouch, locales.HomeEditHintRemote)).
		Style(style.FontSize(k.bodySize()), style.TextColor(k.muted), style.MaxWidth(640)).Margin(0, 0, 24)
	shownTiles, hiddenTiles := s.homeTileToggles()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(shownTiles) > 0 {
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Column().Key("home-tiles").Style(style.Gap(4)).Margin(0, 0, 12).Children(func() {
			for _, t := range shownTiles {
				s.homeTileEditRow(t)
			}
		})
	}
	a := arrangement{list: "home", full: full, shown: shown, set: s.setHomeShelves, focus: &s.home.focus}
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Column().Key("home-shelves").Style(style.Gap(4)).Margin(0, 0, k.sections()).Children(func() {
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
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
	if s.confirm("home-reset", &s.home.resetting, locales.HomeEditReset(),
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
func (s *shell) homeTileEditRow(t homeToggle) {
	c := ui.Current()
	k := &s.lk
	sub := homeSourceLabel(t.source)
	padStart, gap, leadW := arrangeLead()
	// TODO(mygo 1.0): .PaddingStart(padStart) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PaddingStart(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(gap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(k.surface2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("home-row-"+t.key).Style(style.Height(56), style.PaddingStart(padStart), style.PaddingEnd(8), style.Gap(gap), style.Radius(k.radiusSm), style.Background(k.surface2)).Label(locales.HomeEditRowLabel(t.title, sub)).Children(func() {
		// TODO(mygo 1.0): .Size(leadW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(leadW), style.Height(16), style.NoShrink(true))
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(t.title).Style(style.FontSize(k.bodySize()), style.SingleLine(true), style.MinWidth(0))
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(sub).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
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
	ui.Row().Key("home-hidden-"+t.key).Style(style.Height(56), style.PaddingStart(16), style.PaddingEnd(8), style.Gap(12)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(t.title).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted), style.SingleLine(true), style.MinWidth(0))
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(sub).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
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
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if addedKind(e.Key) {
			s.iconButton("home-remove-"+e.Key, "trash", locales.HomeEditRemove(e.Title), false, 16).OnClick(func() {
				a.set(withoutShelf(a.full, e.Key))
			})
		} else if s.iconButton("home-hide-"+e.Key, "close", locales.HomeEditHide(e.Title), false, 16).Clicked() {
			s.arrangeHidden(a, e, true)
		}
	})
}

// arrangeRow is the row of e, at i of the rows a shows, which drags onto
// another and moves with Alt+Up and Alt+Down while it has the focus: label
// is what screen readers call it, sub what shows under its title, if
// anything, and end builds its buttons.
func (s *shell) arrangeRow(a arrangement, i int, e settings.Arranged, label string, sub []string, end func()) {
	k := &s.lk
	// TODO(mygo 1.0): .Height(rowHeight(sub)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(k.surface2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	row := ui.Row().Key(a.list+"-row-"+e.Key).Style(style.Height(rowHeight(sub)), style.PaddingEnd(8), style.Radius(k.radiusSm), style.Background(k.surface2)).Label(label).Focusable()
	if onPhone {
		// On phones, tablets and TVs, only the grip handle starts a drag so
		// swiping the card body scrolls the list (#1244).
		// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .PaddingStart is an attribute now: put s.PaddingStart(…) in the element's Style, given a signal or a function of the state
		row.PaddingStart(0).Gap(4)
	} else {
		// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .PaddingStart is an attribute now: put s.PaddingStart(…) in the element's Style, given a signal or a function of the state
		row.PaddingStart(16).Gap(12).Cursor(style.CursorGrab)
		row.Drag(arrangeDrag{a.list, e.Key})
		// TODO(mygo 1.0): Dragging() is gone: use .OnDragging(func(bool) { … })
		if row.Dragging() {
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			row.Style(ui.LiveOpacity(0.4))
		}
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if row.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(k.surface2.Mix(k.text, 0.06))
	}
	// TODO(mygo 1.0): ui.DragOver is gone: use el.OnDragOver(func(v T, over bool) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if d, over := ui.DragOver[arrangeDrag](row); over && d.list == a.list && d.key != e.Key {
		// The accent's line shows where it goes: below, from above, and
		// above, from below.
		if shelfAt(a.shown, d.key) < i {
			// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
			row.InsetShadow(0, -2, 0, 0, k.accent)
		} else {
			// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
			row.InsetShadow(0, 2, 0, 0, k.accent)
		}
	}
	// TODO(mygo 1.0): ui.Drop is gone: use el.OnDrop(func(v T, at ui.Point) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if d, ok := ui.Drop[arrangeDrag](row); ok && d.list == a.list && d.key != e.Key {
		s.arrangeMoved(a, d.key, e.Key)
	}
	step := func(to int) {
		if to >= 0 && to < len(a.shown) {
			s.arrangeMoved(a, e.Key, a.shown[to].Key)
			*a.focus = e.Key
		}
	}
	row.OnShortcut(ui.Alt, ui.KeyUp, func() { step(i - 1) })
	row.OnShortcut(ui.Alt, ui.KeyDown, func() { step(i + 1) })
	if *a.focus == e.Key {
		*a.focus = ""
		// TODO(mygo 1.0): .ScrollIntoView takes ui.ScrollIntoViewOptions{Align: …} in 1.0 (zero: as little as shows it) and returns nothing
		// TODO(mygo 1.0): .Focus() gives the focus once and returns nothing in 1.0 (called every frame, it kept it): in a view, .AutoFocus(); from a handler, el.Focus()
		row.Focus().ScrollIntoView()
	}
	row.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if onPhone {
			// TODO(mygo 1.0): .Size(rowHeight(sub)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			grip := ui.Box().Key(a.list+"-grip-"+e.Key).Style(style.Width(44), style.Height(rowHeight(sub)), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorGrab))
			grip.Drag(arrangeDrag{a.list, e.Key})
			// TODO(mygo 1.0): Dragging() is gone: use .OnDragging(func(bool) { … })
			if grip.Dragging() {
				// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
				row.Style(ui.LiveOpacity(0.4))
				// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				grip.Background(k.surface3).Radius(k.radiusSm)
			}
			grip.Children(func() { s.grip() })
		} else {
			s.grip()
		}
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(e.Title).Style(style.FontSize(k.bodySize()), style.SingleLine(true), style.MinWidth(0))
			for _, line := range sub {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(line).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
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
	s.iconButton(key+"-up", "chevronUp", locales.PhonePageMoveUp(), false, 16).Style(style.NoShrink(true)).Disabled(i == 0).OnClick(func() {
		step(-1)
	})
	s.iconButton(key+"-down", "chevronDown", locales.PhonePageMoveDown(), false, 16).Style(style.NoShrink(true)).Disabled(i == n-1).OnClick(func() {
		step(1)
	})
}

// arrangeHiddenRow is the row of e, which the user hid of the list a, and
// which Show brings back where it was; sub shows under its title, if
// anything.
func (s *shell) arrangeHiddenRow(a arrangement, e settings.Arranged, sub []string) {
	k := &s.lk
	// TODO(mygo 1.0): .Height(rowHeight(sub)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key(a.list+"-hidden-"+e.Key).Style(style.Height(rowHeight(sub)), style.PaddingStart(16), style.PaddingEnd(8), style.Gap(12)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(e.Title).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted), style.SingleLine(true), style.MinWidth(0))
			for _, line := range sub {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(line).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
			}
		})
		s.button(a.list+"-show-"+e.Key, locales.HomeEditShow(), false).Label(locales.HomeEditShowTitle(e.Title)).OnClick(func() {
			s.arrangeHidden(a, e, false)
		})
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
		// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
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
