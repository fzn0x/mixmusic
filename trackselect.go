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

// picksSig counts the changes of what is selected, which the rows and the
// bar of the tracks selected follow.
func (s *shell) picksSig() *ui.Signal[int] {
	if s.picksVer == nil {
		s.picksVer = ui.NewSignal(0)
	}
	return s.picksVer
}

// picked tells the rows and the bar that what is selected changed.
func (s *shell) picked() {
	v := s.picksSig()
	v.Set(v.Peek() + 1)
}

// picking reports whether the list of key, on the page shown, has tracks
// selected. Read in a binding, it follows the selection and the page.
func (s *shell) picking(key string) bool {
	s.picksSig().Get()
	p := &s.picks
	return len(p.ids) > 0 && p.list == key && p.page == s.router.Location()
}

// pickedRow reports whether the track id is selected in the list of key.
func (s *shell) pickedRow(key, id string) bool { return s.picking(key) && s.picks.ids[id] }

// pickIn starts a selection in the list of key, on the page shown, unless
// that list's is the one under way: another's goes.
func (s *shell) pickIn(key string) {
	p := &s.picks
	if p.list == key && p.page == s.router.Location() {
		return
	}
	*p = trackPicks{list: key, page: s.router.Location(), ids: map[string]bool{}, shown: s.pickLists[key], seq: p.seq + 1}
	s.picked()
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

// pickSet selects t, or lets it go, and tells what follows the selection.
func (s *shell) pickSet(t media.Track, on bool) {
	s.picks.set(t, on)
	s.picked()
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
		s.pickSet(t, !p.ids[t.ID])
		p.anchor = t.ID
	case s.picking(key):
		s.pickSet(t, !p.ids[t.ID])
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
	s.picked()
}

// pickList takes the list of key as its frame builds it, of tracks: what
// Select all takes, and the order the actions follow. While it has tracks
// selected, it ends with the room the bar takes, so that its last row can
// be scrolled out from under the bar. It returns that room, for the list's
// style.
func (s *shell) pickList(key string, tracks []media.Track) style.Attr {
	p := &s.picks
	if s.pickLists == nil {
		s.pickLists = map[string][]media.Track{}
	}
	s.pickLists[key] = tracks
	if p.list == key && (len(p.shown) != len(tracks) || len(tracks) > 0 && &p.shown[0] != &tracks[0]) {
		p.shown = tracks
		p.seq++
		// The view may not write signals as it is made.
		ui.Current().Post(s.picked)
	}
	return style.When(func() bool { return s.picking(key) }, style.PaddingBottom(pickBar+pickGap))
}

// pickRow makes row, of the track t at i of the list of key whose frame
// built tracks, select as pickClick tells. A press that swiped the row is
// no click (rowswipe.go): swiped tells.
func (s *shell) pickRow(row ui.Element, key string, i int, t media.Track, tracks []media.Track, swiped func() bool) {
	row.OnClick(func() {
		if !swiped() {
			s.pickClick(key, i, t, tracks, ui.Current().Modifiers())
		}
	})
}

// pickTint is the tint of the row of the track id, in the list of key,
// while the row is selected: lighter while the pointer is over it, hovered
// says; none, if the row isn't selected. The track that plays is flooded
// by the accent instead.
func (s *shell) pickTint(key, id string, hovered func() bool) (style.Color, bool) {
	if !s.pickedRow(key, id) {
		return style.Color{}, false
	}
	if hovered() {
		return s.lk.accent.Alpha(0.24), true
	}
	return s.lk.accent.Alpha(0.16), true
}

// pickBox is the check box at the start of the row of t, at i of the list
// of key whose frame built tracks, while the list has tracks selected:
// checked when t is. A click selects t or lets it go, and with Shift
// selects the rows from the anchor to it.
func (s *shell) pickBox(key string, i int, t media.Track, tracks []media.Track) {
	ui.Show(func() bool { return s.picking(key) }, func() {
		p := &s.picks
		on := ui.NewSignal(p.ids[t.ID])
		// What the rest of the window selects shows in the box.
		ui.Watch(func() bool { return s.pickedRow(key, t.ID) }, func(v, _ bool) { on.Set(v) })
		box := s.pointerKeys(ui.CheckboxBase(on).Key(key+"-pick-"+count(i))).Label(locales.TrackSelectRow(t.Title)).
			Style(style.Width(24), style.Height(24), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer))
		box.OnChange(func() {
			if ui.Current().Modifiers()&ui.Shift != 0 {
				s.pickRange(tracks, i)
			} else {
				s.pickSet(t, on.Peek())
				p.anchor = t.ID
			}
		})
		s.pickFaceLive(box, func() bool { return s.pickedRow(key, t.ID) })
	})
}

// pickFace draws the check box box of a row that can be selected: ticked
// when on, and ringed while the keyboard's focus is on it. Up next's
// entries have it too (queueselect.go).
func (s *shell) pickFace(box ui.Element, on bool) { s.pickFaceLive(box, constant(on)) }

// pickFaceLive is pickFace for a box that is ticked as on says.
func (s *shell) pickFaceLive(box ui.Element, on func() bool) {
	k := &s.lk
	box.Children(func() {
		ui.Box().Style(style.Width(18), style.Height(18), style.Radius(4), style.Align(style.Center), style.Justify(style.Center),
			style.Background(func() style.Color {
				if on() {
					return k.accent
				}
				return style.Transparent
			}),
			style.BorderWidth(func() float32 {
				if on() {
					return 0
				}
				return 2
			}), style.BorderColor(k.outline),
			style.When(func() bool { return box.FocusVisible() }, style.Shadow(style.BoxShadow{Spread: 2, Color: k.accent}))).Children(func() {
			ui.Icon(icon("check")).Style(style.FontSize(14), style.TextColor(k.accentText), style.Opacity(func() float32 {
				if on() {
					return 1
				}
				return 0
			}))
		})
	})
}

// pickItem is the item of the menu of the row of t that selects it, or
// lets it go: the way to start a selection without the keys.
func (s *shell) pickItem(m *ui.Menu, key string, t media.Track) {
	m.Separator()
	if s.picking(key) && s.picks.ids[t.ID] {
		m.Item(locales.TrackSelectDeselect()).OnClick(func() {
			s.pickSet(t, false)
		})
		return
	}
	m.Item(locales.TrackSelectItem()).OnClick(func() {
		s.pickIn(key)
		s.pickSet(t, true)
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
func (s *shell) clearPicks() {
	s.picks = trackPicks{seq: s.picks.seq + 1}
	s.picked()
}

// picksBar is the bar of the tracks selected, above the player bar: how
// many, Select all while the list shows more, the actions, and a button
// that lets them go, as Escape does. Another page lets them go too. It
// builds nothing while no tracks are selected.
func (s *shell) picksBar() {
	p := &s.picks
	ver := s.picksSig()
	// Another page lets them go.
	ui.Watch(s.router.Location, func(loc, _ string) {
		if len(p.ids) > 0 && p.page != loc {
			s.clearPicks()
		}
	})
	ui.Show(func() bool { ver.Get(); return len(p.ids) > 0 }, func() {
		k := &s.lk
		ui.Shortcut(0, ui.KeyEscape, s.clearPicks)
		// Over the main pane, between the rail and the side panel, or above
		// the phone's player bar and tabs. With the sides swapped, the panel
		// is at its start and the rail at its end.
		place := style.Dynamic(func() style.Attr {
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
			if s.prefs.Get().SwapSides {
				start, end = panel, s.railWidth()
			}
			return style.Of(style.InsetStart(start), style.InsetEnd(end), style.Bottom(foot+pickGap))
		})
		ui.Row().Key("picks").Style(style.Position(style.Absolute), place, style.Padding(0, 16), style.Justify(style.Center)).PassThrough(true).Children(func() {
			// The actions are made again as the selection or the downloads change.
			ui.Dynamic(func() {
				ver.Get()
				s.keptNow.Get()
				tracks := p.inOrder()
				s.pickBarRow("picks-bar", len(tracks), func() {
					if p.inShown < len(p.shown) {
						s.link("picks-all", locales.TrackSelectAll(), func() {
							for _, t := range p.shown {
								p.set(t, true)
							}
							s.picked()
						})
					}
					for _, a := range pickActions {
						a.build(s, tracks)
					}
					s.iconButton("picks-clear", "close", locales.TrackSelectClear(), false, 16).OnClick(func() {
						s.clearPicks()
					})
				})
			})
		})
	})
}

// pickBarRow is the bar of the rows selected, of key: how many, n, then
// what actions builds. Up next's has it too (queueselect.go).
func (s *shell) pickBarRow(key string, n int, actions func()) {
	k := &s.lk
	bar := ui.Row().Key(key).Style(style.MinHeight(pickBar), style.Padding(8), style.PaddingStart(20), style.Gap(8), style.Wrap(true), style.Align(style.Center), style.Justify(style.Center), style.Radius(k.round(pickBar)), style.Background(k.raised), style.BorderWidth(1), style.BorderColor(k.border), style.Shadow(style.BoxShadow{X: 0, Y: 6, Blur: 20, Spread: -6, Color: style.RGBA(0, 0, 0, 0.3)}), style.Shrink(1), style.MinWidth(0)).Label(locales.TrackSelectBar())
	bar.Children(func() {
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
	if len(p.todo) > 0 {
		s.button("picks-download", locales.TrackSelectDownload(), false).Label(locales.TrackSelectDownloadLabel()).OnClick(func() {
			s.download(p.todo)
		})
	}
}
