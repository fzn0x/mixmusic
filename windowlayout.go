package main

// Arranging the window (#588): the buttons at the end of the player bar,
// the sidebar's pages, which side the sidebar is on, and how wide the
// sidebar and the side panel are. This file holds what needs no window to
// tell: where a part the user didn't place goes, which parts show, and the
// widths of the sidebar and the panel in a window of a width. settings.json
// keeps the lists as playerBar and sidebarPages, with Edit home's rows
// (homelayout.go), and the side and the widths as swapSides, sidebarWidth
// and panelWidth.

import (
	"slices"

	"github.com/fzn0x/mixmusic/internal/settings"
)

// arrangedInDefault returns layout with each key of defaults it doesn't
// name after the key before it in defaults, or first: a part a later
// version adds shows beside its default neighbour, wherever the user put
// that, where a shelf of Home that layout doesn't name shows last
// (arranged). Those of off are hidden until the user shows them. Keys of layout
// that defaults hasn't, as those of a plugin
// gone or of a later version, stay where they are.
func arrangedInDefault(layout []settings.Arranged, defaults, off []string) []settings.Arranged {
	out := slices.Clone(layout)
	at := func(key string) int { return shelfAt(out, key) }
	for i, key := range defaults {
		if at(key) >= 0 {
			continue
		}
		after := 0
		if i > 0 {
			after = at(defaults[i-1]) + 1
		}
		out = slices.Insert(out, after, settings.Arranged{Key: key, Hidden: slices.Contains(off, key)})
	}
	return out
}

// windowPart is a part of the window the user arranges, a button of the
// player bar or a page of the sidebar: its key, its title, and what the
// editor tells under it, as when it shows and how else to reach it. A
// fixed part keeps its place and can only be hidden; a kept part is
// always shown; and one that is off is hidden until the user shows it.
type windowPart struct {
	key, title  string
	about       []string
	fixed, keep bool
	off         bool
}

// windowDefaults are the keys of parts in their own order, the movable
// ones and the fixed ones alike.
func windowDefaults(parts []windowPart) []string {
	keys := make([]string, len(parts))
	for i, p := range parts {
		keys[i] = p.key
	}
	return keys
}

// windowOff are the keys of the parts that are hidden as they come.
func windowOff(parts []windowPart) []string {
	var keys []string
	for _, p := range parts {
		if p.off {
			keys = append(keys, p.key)
		}
	}
	return keys
}

// windowFull returns layout as the editor lists it: the parts in the
// order the user put them, each hidden or not, the keys of parts the
// layout doesn't name beside their default neighbours (arrangedInDefault),
// and the titles of parts. Keys no part has are left out, but for
// windowKept. A kept part is never hidden.
func windowFull(layout []settings.Arranged, parts []windowPart) []settings.Arranged {
	byKey := make(map[string]windowPart, len(parts))
	for _, p := range parts {
		byKey[p.key] = p
	}
	out := make([]settings.Arranged, 0, len(parts))
	for _, e := range arrangedInDefault(layout, windowDefaults(parts), windowOff(parts)) {
		p, ok := byKey[e.Key]
		if !ok {
			continue
		}
		e.Title, e.Hidden = p.title, e.Hidden && !p.keep
		out = append(out, e)
	}
	return out
}

// windowKept returns edited, the arrangement the editor made of the parts,
// with the entries of stored whose keys no part has, which the editor
// leaves out: they belong to a plugin gone, to a later version, or to a
// part hidden elsewhere, as the comments' (hidesComments), and stay after
// the entry they followed, or go last without one. Titles go: the file
// keeps keys and flags.
func windowKept(stored, edited []settings.Arranged, parts []windowPart) []settings.Arranged {
	out := make([]settings.Arranged, 0, len(edited)+len(stored))
	for _, e := range edited {
		out = append(out, settings.Arranged{Key: e.Key, Hidden: e.Hidden})
	}
	for i, e := range stored {
		if slices.ContainsFunc(parts, func(p windowPart) bool { return p.key == e.Key }) {
			continue
		}
		at := len(out)
		if i > 0 {
			if before := shelfAt(out, stored[i-1].Key); before >= 0 {
				at = before + 1
			}
		}
		out = slices.Insert(out, at, settings.Arranged{Key: e.Key, Hidden: e.Hidden})
	}
	return out
}

// windowShown returns the keys of the parts of full that show, in their
// order, but for the fixed ones, which keep their own places.
func windowShown(full []settings.Arranged, parts []windowPart) []string {
	var keys []string
	for _, e := range full {
		if e.Hidden {
			continue
		}
		if i := slices.IndexFunc(parts, func(p windowPart) bool { return p.key == e.Key }); i >= 0 && !parts[i].fixed {
			keys = append(keys, e.Key)
		}
	}
	return keys
}

// placeAmong is the place of key among the keys of layout that are in
// among, and how many there are, as screen readers are told where a row
// moved to: 1 of 5.
func placeAmong(layout []settings.Arranged, among []settings.Arranged, key string) (place, total int) {
	for _, e := range layout {
		if shelfAt(among, e.Key) < 0 {
			continue
		}
		total++
		if e.Key == key {
			place = total
		}
	}
	return place, total
}

// The widths the sidebar and the side panel take, in DIPs: the panel's
// where it was never dragged is DefaultPanelWidth, at most panelNarrow in
// a window under panelNarrowWindow wide, and the sidebar's is its layout's,
// folded foldedRail. As the window narrows, what the user added to them
// gives way first, so that the main pane keeps paneLeast where it can.
const (
	panelNarrow       = 300
	panelNarrowWindow = 1100
	foldedRail        = 76
	paneLeast         = 560
)

// paneWidths are the widths of the sidebar and of the side panel.
type paneWidths struct{ rail, panel float32 }

// fitWidths returns the widths of the sidebar and the panel in a window w
// wide: rail and panel as the user chose them, or the layout's (railBase
// and panelBase, which a narrow window cuts), and the margin
// the panel takes beside it when it floats. The panel's width over its
// default, then the sidebar's over its own, gives way while the main pane
// would be narrower than paneLeast: a width the user didn't change gives
// none. w is 0 before the first frame, which fits nothing.
func fitWidths(w, rail, railBase, panel, panelBase float32, shown bool, margin float32) paneWidths {
	if w > 0 && w < panelNarrowWindow {
		panelBase = min(panelBase, panelNarrow)
		panel = min(panel, panelNarrow)
	}
	if w <= 0 {
		return paneWidths{rail, panel}
	}
	taken := panel + margin
	if !shown {
		taken = 0
	}
	over := w - rail - taken - paneLeast
	// take lets width, over base, give what is missing.
	take := func(width, base float32) float32 {
		give := min(max(-over, 0), max(width-base, 0))
		over += give
		return width - give
	}
	if shown {
		panel = take(panel, panelBase)
	}
	rail = take(rail, railBase)
	return paneWidths{rail, panel}
}
