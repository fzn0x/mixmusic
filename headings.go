package main

import "github.com/egoist/mygo/ui"

// heading has screen readers read t, a title, as a heading, for their keys and
// gestures that go from one heading to the next (#1600): of level 1 for what
// names a page or a player, 2 for what is under it, as a page's sections and
// shelves and the title of a panel or a dialog, and 3 for a part of those.
func heading(t ui.Element, level int) ui.Element {
	return withRole(t, ui.RoleHeading).Level(level)
}

// landmark has a computer's screen reader know el, a part of the window, by
// role and by name, where it has one, for its keys that go from one part to
// the next (#1600). A phone's, a tablet's and a TV's have no such keys, and
// would stop at el as at a thing of its own.
func landmark[V ui.StringValue](el ui.Element, role ui.AccessRole, name V) ui.Element {
	if onPhone {
		return el
	}
	return withRole(el, role).Label(name)
}
