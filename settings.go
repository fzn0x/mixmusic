package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/locales"
)

// settingsTabs are the settings' sections, by their paths' last part.
var settingsTabs = []string{"appearance", "playback", "accounts", "plugins", "desktop", "shortcuts", "about"}

// shownSettingsTabs are the sections of settingsTabs the settings show: on a
// phone, all but On the desktop, whose rows belong to computers (#893),
// and Shortcuts until a keyboard is attached, which keys tells (#898).
func shownSettingsTabs(keys bool) []string {
	if !onPhone {
		return settingsTabs
	}
	return slices.DeleteFunc(slices.Clone(settingsTabs), func(t string) bool { return t == "desktop" || t == "shortcuts" && !keys })
}

// settingsTabName names a section of settingsTabs, in the language shown.
func settingsTabName(tab string) string {
	switch tab {
	case "appearance":
		return locales.SettingsTabAppearance()
	case "playback":
		return locales.SettingsTabPlayback()
	case "accounts":
		return locales.SettingsTabAccounts()
	case "plugins":
		return locales.SettingsTabPlugins()
	case "desktop":
		return locales.SettingsTabDesktop()
	case "shortcuts":
		return locales.SettingsTabShortcuts()
	case "about":
		return locales.SettingsTabAbout()
	}
	return tab
}

// settingsPage shows the settings, by section, or, searched for the
// location's q, what every section holds of it: the page of route r, of
// the section its tab names. The header, its pivots and the search box
// stay as the sections change (sectionView).
func (s *shell) settingsPage(r *ui.Route) {
	c := ui.Current()
	tab, q := r.Param("tab"), r.Query("q")
	f := &s.find
	// The page the router shows takes the search its location holds, as a
	// link, Back or the palette set it. The one it leaves, which shows
	// beside it a moment, shows its own.
	current := s.pagePath == s.router.Path() && q == s.router.Query("q")
	if current && q != f.route {
		f.query, f.route, f.typedAt = q, q, c.Now()
	}
	tabs := shownSettingsTabs(s.showsKeys())
	selected := max(slices.Index(tabs, tab), 0)
	s.pageScroll(func() {
		f.begin(q, current)
		defer f.end()
		// While the user searches, no section is chosen; choosing one
		// leaves the search.
		pick := selected
		if f.on() {
			pick = -1
		}
		before := pick
		names := make([]string, len(tabs))
		for i, t := range tabs {
			names[i] = settingsTabName(t)
		}
		s.pageHeader(locales.SettingsTitle(), names, &pick)
		if pick != before {
			s.router.Replace(settingsPath(tabs[pick], ""))
		}
		s.findBox(tab, q, current)
		s.sectionView(r, func(tab string) {
			selected := max(slices.Index(tabs, tab), 0)
			ui.Column().Style(style.MaxWidth(880)).Children(func() {
				s.settingsFileProblem()
				if !f.on() {
					s.settingsOf(tabs[selected])
					if current {
						f.reveal = "" // a group the section doesn't show
					}
					return
				}
				for _, t := range tabs {
					f.section = t
					s.settingsOf(t)
				}
				f.section = ""
				if f.found == 0 {
					s.emptyLine(locales.SettingsNoMatch(strings.TrimSpace(q)))
				}
			})
		})
		if current {
			s.findTell()
		}
	})
}

// A settingsPart is a part of a place of the settings page, which builds
// from its feature's file: a group of a section, or a row of a group whose
// rows register.
type settingsPart struct {
	order int
	build func(*shell)
}

// settingsParts are the parts of each place of the settings page, in their
// order, as addSettings registered them.
var settingsParts = map[string][]settingsPart{}

// addSettings registers build as a part of place on the settings page, at
// order among place's parts. A place is a section, by its tab's name in
// settingsTabs, as "playback", or a group whose rows register, which names
// its section first, as soundRows: "playback › Sound". Each part registers
// from its feature's own file, in an init function, so that a new setting
// edits only that file: orders go by tens, for a new part to slot in
// between, and two parts of a place can't share one.
func addSettings(place string, order int, build func(*shell)) {
	if section, _, _ := strings.Cut(place, " › "); !slices.Contains(settingsTabs, section) {
		panic("settings: " + place + " is in no section")
	}
	settingsParts[place] = withPart(settingsParts[place], place, order, build)
}

// withPart is parts, the parts of place in their order, with build at
// order among them.
func withPart(parts []settingsPart, place string, order int, build func(*shell)) []settingsPart {
	i, taken := slices.BinarySearchFunc(parts, order, func(p settingsPart, order int) int { return cmp.Compare(p.order, order) })
	if taken {
		panic(fmt.Sprintf("settings: two parts of %s at %d", place, order))
	}
	return slices.Insert(parts, i, settingsPart{order, build})
}

// settingsOf builds the parts of place, in their order: a section of the
// settings, or the rows of a group.
func (s *shell) settingsOf(place string) {
	for _, p := range settingsParts[place] {
		s.asideIf(place, p.order, func() { p.build(s) })
	}
}

// save keeps what the controls changed of the settings: only that, so
// that an edit of settings.json that applied since refresh read them, which
// the window doesn't show until its refresh runs, stays.
func (s *shell) save() {
	next := s.set.Clean()
	if _, err := s.svc.Preferences.Change(s.base, next); err != nil {
		s.notes = append(s.notes, noticeOf(err))
		return
	}
	s.base = next
}

// group titles a set of rows.
func (s *shell) group(title string, rows func()) { s.groupWith(title, nil, rows) }

// groupWith titles a set of rows, with links to what relates to them.
// While the user searches the settings, it shows what the search finds of
// them (findGroup).
func (s *shell) groupWith(title string, links, rows func()) {
	k := &s.lk
	f := &s.find
	if f.on() {
		s.findGroup(title, links, rows)
		return
	}
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	g := ui.Column().Margin(0, 0, k.sections())
	// The group a search's link showed in its section comes into view.
	if f.reveal != "" && f.reveal == title && f.current {
		f.reveal = ""
		// TODO(mygo 1.0): .ScrollIntoView takes ui.ScrollIntoViewOptions{Align: …} in 1.0 (zero: as little as shows it) and returns nothing
		g.ScrollIntoView()
	}
	g.Children(func() {
		s.sectionHead(title, links)
		// A group set aside says why once, and fades its rows.
		why := s.asideWhy
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if why != "" {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			ui.Text(why).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(720)).Padding(0, 0, 8)
		}
		group := ui.Column().Dividers(style.Rule{Width: 1, Color: k.border})
		if k.cards {
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			group.Background(k.surface).Radius(k.radiusSm+k.cardPad()).Padding(4, 2*k.cardPad())
		}
		if why != "" {
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			group.Style(ui.LiveOpacity(asideOpacity))
			s.asideWhy = ""
			defer func() { s.asideWhy = why }()
		}
		group.Children(rows)
	})
}

// row is a setting: its title and description, and its control. The
// search of the settings finds it by them, and by words.
func (s *shell) row(title, description string, control func(), words ...string) {
	if !s.find.on() {
		s.rowOf(title, description, control)
		return
	}
	if s.findable(title, description, words...) {
		s.show(func() { s.rowOf(title, description, control) })
	}
}

// rowOf builds a setting's row.
func (s *shell) rowOf(title, description string, control func()) {
	k := &s.lk
	s.settingRow(func(text ui.Element) {
		text.Children(func() {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(title).Style(style.FontSize(k.bodySize()))
			if description != "" {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(description).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if s.asideWhy != "" {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(s.asideWhy).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			}
		})
	}, control)
}

// settingRow lays a row of the settings out: its text, which text builds
// in the column it gets, and its control. Beside each other in a wide
// window; in one as narrow as a phone's (#978), the control goes under the
// text, at its start, unless it fits beside the text's three quarters of
// the row, as one switch does, which phones' settings keep beside their
// titles. The text then takes the row's width, rather than wrapping in a
// column a few words wide, and the controls take no more than it: those
// that don't fit side by side shrink, or wrap where they wrap, rather than
// run past the screen's edge (#1104).
func (s *shell) settingRow(text func(ui.Element), control func()) {
	c := ui.Current()
	row := ui.Row().Style(style.Gap(24), style.Padding(14, 0))
	if s.asideWhy != "" {
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		row.Style(ui.LiveOpacity(asideOpacity))
	}
	col := func() ui.Element { return ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)) }
	narrow := false
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if w, _ := c.Size(); w < phoneWidth {
		narrow = true
		// TODO(mygo 1.0): .Wrap is an attribute now: put s.Wrap(true) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .GapY is an attribute now: put s.GapY(…) in the element's Style, given a signal or a function of the state
		row.GapY(10).Wrap()
		col = func() ui.Element {
			return ui.Column().Style(style.Basis(0), style.Grow(1), style.MinWidth(style.Percent(75)), style.Gap(4))
		}
	}
	row.Children(func() {
		text(col())
		controls := ui.Row().Style(style.NoShrink(true), style.Gap(8))
		if narrow {
			// TODO(mygo 1.0): .MaxWidthPercent is an attribute now: put s.MaxWidth(…) in the element's Style, given a signal or a function of the state
			controls.MaxWidthPercent(100)
		}
		controls.Children(control)
	})
}

// draft is the text of a setting's input, until the user is done with it.
type draft struct {
	text    string
	focused bool
}

// settingInput is a text input of a setting that holds saved: the user's
// text is a draft until they press Enter or leave the input, when commit
// takes it, trimmed. Until they edit it, it shows the setting.
func (s *shell) settingInput(key, saved string, commit func(string)) (ui.Element, *draft) {
	d := s.drafts[key]
	if d == nil {
		d = &draft{text: saved}
		s.drafts[key] = d
	}
	// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.text in a *ui.Signal and pass it
	in := ui.TextInput(&d.text).Key(key)
	if kind, ok := settingKeyboards[key]; ok {
		keyboard(in, kind)
	}
	focused := in.Focused()
	// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
	switch {
	case in.Submitted() || (d.focused && !focused):
		if v := strings.TrimSpace(d.text); v != saved {
			commit(v)
		}
	case !focused:
		d.text = saved
	}
	d.focused = focused
	return in, d
}

// rowWith is a row whose description describe builds, with links say.
// The search of the settings finds it by its title, and by words, which
// say what describe does.
func (s *shell) rowWith(title string, describe, control func(), words ...string) {
	if !s.findable(title, "", words...) {
		return
	}
	k := &s.lk
	s.show(func() {
		s.settingRow(func(text ui.Element) {
			text.Children(func() {
				// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(title).Style(style.FontSize(k.bodySize()))
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.RichText(func() { describe() }).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			})
		}, control)
	})
}

// hint is a muted paragraph among a group's rows.
func (s *shell) hint(text string) {
	s.found("", text, func() {
		// TODO(mygo 1.0): .FontSize(s.lk.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(s.lk.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(text).Style(style.FontSize(s.lk.smallSize()), style.TextColor(s.lk.muted), style.Padding(12, 0), style.MaxWidth(720))
	})
}

// problems tells of the add-ons of a kind that didn't load.
func (s *shell) problems(kind addons.Kind) {
	what := "theme"
	if kind == addons.KindPlugin {
		what = "plugin"
	}
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for _, p := range s.inv.Problems {
		if p.Kind == kind {
			text := locales.SettingsAddonProblem(what, p.Folder, p.Error)
			s.found("", text, func() {
				// TODO(mygo 1.0): .FontSize(s.lk.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(s.lk.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(text).Style(style.FontSize(s.lk.smallSize()), style.TextColor(s.lk.danger), style.Padding(8, 0))
			})
		}
	}
}

// openFolder opens the folder of the add-ons of a kind.
func (s *shell) openFolder(kind addons.Kind) {
	if err := s.svc.Addons.OpenFolder(kind); err != nil {
		s.notes = append(s.notes, noticeOf(err))
	}
}
