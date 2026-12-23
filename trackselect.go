package main

// Selecting tracks (#341): Ctrl-click (⌘-click on macOS) a track's row to
// select it or let it go, Shift-click another to select the rows from the
// one clicked last to it, or choose Select in a track's menu. Once a list
// has tracks selected, its rows show check boxes, and a click on a row
// selects it or lets it go. A bar above the player bar tells how many are
// selected, and acts on them all, in their list's order. Escape, the bar's
// close button or another page lets them go.
//
// The bar's actions register from init() with addPickAction, each in its
// feature's file, so that a new one changes no list here.

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/downloads"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// trackPicks are the tracks selected in a track list: of the list of key
// list, on the page at page (its path and query), in the order they were
// selected, and by their IDs. anchor is the track Shift-click selects
// from: the one clicked last. shown is the list's tracks as its last frame
// built them, which Select all takes and the actions' order follows. seq
// changes with what's selected and with shown, which the memos follow.
type trackPicks struct {
	list, page string
	tracks     []media.Track
	ids        map[string]bool
	anchor     string
	shown      []media.Track
	seq        uint64
	// ordered are the tracks selected in their list's order, made for
	// orderedAt; todo those of them that download, for todoAt and the
	// downloads' version.
	ordered          []media.Track
	orderedAt        uint64
	inShown          int
	todo             []media.Track
	todoAt, todoKept uint64
}

// pickBar is the height of the bar of the tracks selected, and pickGap the
// room under it, above the player bar.
const (
	pickBar = 56
	pickGap = 12
)

// pickAction is a button of the bar of the tracks selected: build builds
// it for tracks, the tracks selected in their list's order, and does what
// it does once it's clicked.
type pickAction struct {
	order int
	build func(s *shell, tracks []media.Track)
}

// pickActions are the bar's buttons, by their orders.
var pickActions []pickAction

// addPickAction adds a button to the bar of the tracks selected, from
// init() in its feature's file, at order among the others. Orders go up in
// tens, so that a new one slots in between; two at the same order stop
// MixMusic at start-up, so that the tests catch it.
func addPickAction(order int, build func(*shell, []media.Track)) {
	i, taken := slices.BinarySearchFunc(pickActions, order, func(a pickAction, order int) int { return cmp.Compare(a.order, order) })
	if taken {
		panic(fmt.Sprintf("two actions of the selected tracks at %d", order))
	}
	pickActions = slices.Insert(pickActions, i, pickAction{order, build})
}

// picking reports whether the list of key, on the page being built, has
// tracks selected.
func (s *shell) picking(key string) bool {
	p := &s.picks
	return len(p.ids) > 0 && p.list == key && p.page == s.router.Location() && s.pagePath == s.router.Path()
}

// pickIn starts a selection in the list of key, on the page shown, unless
// that list's is the one under way: another's goes.
func (s *shell) pickIn(key string) {
	p := &s.picks
	if p.list == key && p.page == s.router.Location() {
		return
	}
	shown := p.shown
	if p.list != key {
		shown = nil
	}
	*p = trackPicks{list: key, page: s.router.Location(), ids: map[string]bool{}, shown: shown, seq: p.seq + 1}
}

// set selects t, or lets it go.
func (p *trackPicks) set(t media.Track, on bool) {
	if p.ids[t.ID] == on {
		return
	}
	p.seq++
	if on {
		p.ids[t.ID] = true
		p.tracks = append(p.tracks, t)
		return
	}
	delete(p.ids, t.ID)
	p.tracks = slices.DeleteFunc(p.tracks, func(x media.Track) bool { return x.ID == t.ID })
}

// pickClick does what a click on the row of t, at i of the list of key
// whose frame built tracks, does with mods held: Cmd, or Ctrl, selects it
// or lets it go, and Shift selects the rows from the anchor to it. Without
// either, it selects or lets go once the list has tracks selected, and
// does nothing otherwise.
func (s *shell) pickClick(key string, i int, t media.Track, tracks []media.Track, mods ui.Modifiers) {
	p := &s.picks
	switch {
	case mods&ui.Shift != 0:
		s.pickIn(key)
		s.pickRange(tracks, i)
	case mods&ui.Cmd != 0:
		s.pickIn(key)
		p.set(t, !p.ids[t.ID])
		p.anchor = t.ID
	case s.picking(key):
		p.set(t, !p.ids[t.ID])
		p.anchor = t.ID
	}
}

// pickRange selects the tracks of tracks from the anchor to the one at i,
// as Shift-click does, or that one alone when the list holds no anchor;
// the anchor stays, so that another Shift-click ranges from it again.
func (s *shell) pickRange(tracks []media.Track, i int) {
	p := &s.picks
	from := slices.IndexFunc(tracks, func(x media.Track) bool { return x.ID == p.anchor })
	if from < 0 {
		from, p.anchor = i, tracks[i].ID
	}
	for _, t := range tracks[min(from, i) : max(from, i)+1] {
		p.set(t, true)
	}
}

// pickList takes the list of key as its frame builds it, of tracks: what
// Select all takes, and the order the actions follow. While it has tracks
// selected, it ends with the room the bar takes, so that its last row can
// be scrolled out from under the bar.
func (s *shell) pickList(list ui.Element, key string, tracks []media.Track) {
	p := &s.picks
	if p.list != key {
		return
	}
	if len(p.shown) != len(tracks) || len(tracks) > 0 && &p.shown[0] != &tracks[0] {
		p.shown = tracks
		p.seq++
	}
	if s.picking(key) {
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		list.Padding(0, 0, pickBar+pickGap)
	}
}

// pickRow makes row, of the track t at i of the list of key whose frame
// built tracks, select as pickClick tells, and show it selected: tinted,
// but as the track that plays, which the accent floods.
func (s *shell) pickRow(row ui.Element, key string, i int, t media.Track, tracks []media.Track, current, swiped bool) {
	// A press that swiped the row is no click (rowswipe.go).
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if row.Clicked() && !swiped {
		// TODO(mygo 1.0): ClickModifiers is gone: in the element's .OnClick, ui.Current().Modifiers() returns the keys its click was made with
		s.pickClick(key, i, t, tracks, row.ClickModifiers())
	}
	if current || !s.picking(key) || !s.picks.ids[t.ID] {
		return
	}
	k := &s.lk
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if row.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(k.accent.Alpha(0.24))
	} else {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(k.accent.Alpha(0.16))
	}
}

// pickBox is the check box at the start of the row of t, at i of the list
// of key whose frame built tracks, while the list has tracks selected:
// checked when t is. A click selects t or lets it go, and with Shift
// selects the rows from the anchor to it.
func (s *shell) pickBox(key string, i int, t media.Track, tracks []media.Track) {
	if !s.picking(key) {
		return
	}
	p := &s.picks
	on := p.ids[t.ID]
	// TODO(mygo 1.0): ui.CheckboxBase takes a signal in 1.0, not a pointer: keep on in a *ui.Signal and pass it
	box := s.pointerKeys(ui.CheckboxBase(&on).Key(key+"-pick-"+count(i))).Label(locales.TrackSelectRow(t.Title)).
		Style(style.Width(24), style.Height(24), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer))
	// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
	if box.Changed() {
		// TODO(mygo 1.0): ClickModifiers is gone: in the element's .OnClick, ui.Current().Modifiers() returns the keys its click was made with
		if box.ClickModifiers()&ui.Shift != 0 {
			s.pickRange(tracks, i)
		} else {
			p.set(t, on)
			p.anchor = t.ID
		}
	}
	s.pickFace(box, p.ids[t.ID])
}

// pickFace draws the check box box of a row that can be selected: ticked
// when on, and ringed while the keyboard's focus is on it. Up next's
// entries have it too (queueselect.go).
func (s *shell) pickFace(box ui.Element, on bool) {
	k := &s.lk
	box.Children(func() {
		face := ui.Box().Style(style.Width(18), style.Height(18), style.Radius(4), style.Align(style.Center), style.Justify(style.Center))
		if on {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			face.Background(k.accent).Children(func() {
				// TODO(mygo 1.0): .TextColor(k.accentText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(icon("check")).Style(style.FontSize(14), style.TextColor(k.accentText))
			})
		} else {
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			face.Border(2, k.outline)
		}
		if box.FocusVisible() {
			// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
			face.Shadow(0, 0, 0, 2, k.accent)
		}
	})
}

// pickItem is the item of the menu of the row of t that selects it, or
// lets it go: the way to start a selection without the keys.
func (s *shell) pickItem(m *ui.Menu, key string, t media.Track) {
	m.Separator()
	if s.picking(key) && s.picks.ids[t.ID] {
		m.Item(locales.TrackSelectDeselect()).OnClick(func() {
			s.picks.set(t, false)
		})
		return
	}
	// TODO(mygo 1.0): this handler changes s.picks.anchor, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	m.Item(locales.TrackSelectItem()).OnClick(func() {
		s.pickIn(key)
		s.picks.set(t, true)
		s.picks.anchor = t.ID
	})
}

// inOrder returns the tracks selected in their list's order, those the
// list no longer shows, as a search left out, after them, and counts those
// it shows in inShown: made again once the selection or the list changed,
// not in each frame.
func (p *trackPicks) inOrder() []media.Track {
	if p.orderedAt == p.seq && p.ordered != nil {
		return p.ordered
	}
	out := make([]media.Track, 0, len(p.tracks))
	in := map[string]bool{}
	for _, t := range p.shown {
		if p.ids[t.ID] && !in[t.ID] {
			in[t.ID] = true
			out = append(out, t)
		}
	}
	p.inShown = 0
	for _, t := range p.shown {
		if p.ids[t.ID] {
			p.inShown++
		}
	}
	for _, t := range p.tracks {
		if !in[t.ID] {
			out = append(out, t)
		}
	}
	p.ordered, p.orderedAt = out, p.seq
	return out
}

// clearPicks lets the tracks selected go.
func (s *shell) clearPicks() { s.picks = trackPicks{seq: s.picks.seq + 1} }

// picksBar is the bar of the tracks selected, above the player bar: how
// many, Select all while the list shows more, the actions, and a button
// that lets them go, as Escape does. Another page lets them go too.
func (s *shell) picksBar() {
	c := ui.Current()
	p := &s.picks
	if len(p.ids) == 0 {
		return
	}
	if p.page != s.router.Location() {
		s.clearPicks()
		return
	}
	// TODO(mygo 1.0):  (left as it is: the if has an init, an else, or leaves the function)
	// TODO(mygo 1.0): c.Shortcut(mods, key) is gone: use ui.Shortcut(mods, key, func() { … })
	// TODO(mygo 1.0): c.Shortcut is gone: use ui.Shortcut(mods, key, func() { … })
	if c.Shortcut(0, ui.KeyEscape) {
		s.clearPicks()
		return
	}
	k := &s.lk
	tracks := p.inOrder()
	// Over the main pane, between the rail and the side panel, or above
	// the phone's player bar and tabs. With the sides swapped, the panel
	// is at its start and the rail at its end.
	panel, foot := float32(0), k.barRoom()
	switch {
	case s.phone.on:
		foot = s.phone.foot
	case s.sidePanelShown():
		panel = s.panelWidth()
		if k.floating {
			panel += floatMargin
		}
	}
	start, end := s.railWidth(), panel
	if s.set.SwapSides {
		start, end = panel, s.railWidth()
	}
	// TODO(mygo 1.0): .Start(start) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.InsetStart(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Bottom(foot + pickGap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Bottom(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("picks").Style(style.Position(style.Absolute), style.InsetStart(start), style.InsetEnd(end), style.Bottom(foot+pickGap), style.Padding(0, 16), style.Justify(style.Center)).PassThrough(true).Children(func() {
		s.pickBarRow("picks-bar", len(tracks), func() {
			if p.inShown < len(p.shown) && s.link("picks-all", locales.TrackSelectAll()) {
				for _, t := range p.shown {
					p.set(t, true)
				}
			}
			for _, a := range pickActions {
				a.build(s, tracks)
			}
			s.iconButton("picks-clear", "close", locales.TrackSelectClear(), false, 16).OnClick(func() {
				s.clearPicks()
			})
		})
	})
}

// pickBarRow is the bar of the rows selected, of key: how many, n, then
// what actions builds. Up next's has it too (queueselect.go).
func (s *shell) pickBarRow(key string, n int, actions func()) {
	k := &s.lk
	// TODO(mygo 1.0): .Radius(k.round(pickBar)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(k.raised) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(k.border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	bar := ui.Row().Key(key).Style(style.MinHeight(pickBar), style.Padding(8), style.PaddingStart(20), style.Gap(8), style.Wrap(true), style.Align(style.Center), style.Justify(style.Center), style.Radius(k.round(pickBar)), style.Background(k.raised), style.BorderWidth(1), style.BorderColor(k.border), style.Shadow(style.BoxShadow{X: 0, Y: 6, Blur: 20, Spread: -6, Color: style.RGBA(0, 0, 0, 0.3)}), style.Shrink(1), style.MinWidth(0)).Label(locales.TrackSelectBar())
	bar.Children(func() {
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(k.sentence(locales.TrackSelectCount(n))).Style(style.FontSize(k.bodySize()), style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true), style.MarginEnd(8))
		actions()
	})
}

func init() { addPickAction(10, (*shell).queuePicked) }

// queuePicked is the bar's Add to queue.
func (s *shell) queuePicked(tracks []media.Track) {
	s.button("picks-queue", locales.TrackSelectAddQueue(), false).Label(locales.TrackSelectAddQueueLabel()).OnClick(func() {
		s.addToQueue(tracks, locales.TrackSelectQueued(len(tracks)), locales.QueueButtonPlayingTracks(len(tracks)))
	})
}

func init() { addPickAction(20, (*shell).mixPicked) }

// mixPicked is the bar's Add to mix: a new mix of the tracks, or one of
// the user's.
func (s *shell) mixPicked(tracks []media.Track) {
	s.button("picks-mix", locales.TrackSelectAddMix(), false).Label(locales.TrackSelectAddMixLabel()).Menu(func(m *ui.Menu) { s.mixItems(m, tracks) })
}

func init() { addPickAction(30, (*shell).downloadPicked) }

// downloadPicked is the bar's Download, while some of the tracks download
// and aren't downloaded, nor waiting to be.
func (s *shell) downloadPicked(tracks []media.Track) {
	p := &s.picks
	if v := s.kept.Version(); p.todoAt != p.seq || p.todoKept != v || p.todo == nil {
		p.todo = slices.DeleteFunc(s.downloadableOf(tracks), func(t media.Track) bool {
			return s.kept.State(t.ID).Kind != downloads.None
		})
		p.todoAt, p.todoKept = p.seq, v
	}
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if len(p.todo) > 0 && s.button("picks-download", locales.TrackSelectDownload(), false).Label(locales.TrackSelectDownloadLabel()).Clicked() {
		s.download(p.todo)
	}
}
