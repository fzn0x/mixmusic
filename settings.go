package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/internal/settings"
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
// stay as the sections change (sectionView). What a section shows is an
// island, made again as the settings, the search or what its rows read
// change.
func (s *shell) settingsPage(r *ui.Route) {
	tab := r.Param("tab")
	tabs := shownSettingsTabs(s.showsKeys())
	names := make([]string, len(tabs))
	for i, t := range tabs {
		names[i] = settingsTabName(t)
	}
	// While the user searches, no section is chosen; choosing one leaves
	// the search.
	searching := func() bool { return strings.TrimSpace(r.Query("q")) != "" }
	// The section shown now, which links and the address change under the
	// page: tab is the one it was made for.
	last := tab
	shown := func() string {
		if p := s.router.Path(); p == "/settings" || strings.HasPrefix(p, "/settings/") {
			last = strings.TrimPrefix(strings.TrimPrefix(p, "/settings"), "/")
		}
		return last
	}
	pick := ui.NewSignal(max(slices.Index(tabs, tab), 0))
	ui.Watch(func() int {
		if searching() {
			return -1
		}
		return max(slices.Index(tabs, shown()), 0)
	}, func(i, _ int) { pick.Set(i) })
	ui.Watch(pick.Get, func(i, was int) {
		if i >= 0 && i != was && (i != max(slices.Index(tabs, shown()), 0) || searching()) {
			s.router.Replace(settingsPath(tabs[i], ""))
		}
	})
	s.pageScroll(func() {
		// On a phone they reach the end of the settings under them (#1225).
		row := chipsWrap
		if s.phone.on {
			row = chipsFill
		}
		s.pageHeaderOf(locales.SettingsTitle(), names, nil, pick, nil, row)
		s.findBox(r, tab)
		s.sectionView(r, func(tab string) {
			selected := max(slices.Index(tabs, tab), 0)
			ui.Column().Style(style.MaxWidth(880)).Children(func() {
				s.settingsFileProblem()
				s.island(func() {
					q := r.Query("q")
					s.outerPrefs.Get()
					f := &s.find
					f.begin(q, true)
					defer f.end()
					if !f.on() {
						s.settingsOf(tabs[selected])
						// A group the section doesn't show. The section left is
						// made again too, as its search ends, and leaves it.
						if !f.revealing && ui.Untrack(s.router.Path) == settingsPath(tabs[selected], "") {
							f.reveal = ""
						}
						f.revealing = false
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
					s.findTell(f.found)
				})
			})
		})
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
		s.tell(noticeOf(err))
		return
	}
	s.base = next
	// The rows tell what was saved, as the description of a speed does.
	s.touch()
}

// toggle is a switch of the setting field gives, labelled label, which
// saves the settings as the user turns it, then runs changed.
func (s *shell) toggle(field func(*settings.Settings) *bool, label string, changed ...func()) ui.Element {
	on := ui.NewSignal(*field(&s.set))
	return s.switchOf(on, label).OnChange(func() {
		*field(&s.set) = on.Peek()
		s.save()
		for _, fn := range changed {
			fn()
		}
		s.touch()
	})
}

// prefOf is a signal of the setting field gives, for a control that edits
// it, as a select: what the control sets, it saves, and the rows are made
// again for it. A slider saves with saveSoon instead, which makes nothing
// again under the user's hand.
func prefOf[T comparable](s *shell, field func(*settings.Settings) *T) *ui.Signal[T] {
	v := ui.NewSignal(*field(&s.set))
	ui.Watch(v.Get, func(now, _ T) {
		if p := field(&s.set); *p != now {
			*p = now
			s.save()
			s.touch()
		}
	})
	return v
}

// revealFor is how long the group of a link comes into view again as its
// section is made again, as when what the section waits for comes: from the
// first time it does, so that a section made again and again, as a folder is
// read, lets the user scroll on.
const revealFor = 100 * time.Millisecond

// revealGroup opens the settings at path with the group in view, in the
// section open already too.
func (s *shell) revealGroup(path, group string) {
	s.find.reveal, s.find.timed = group, false
	s.navigate(path)
	s.touch()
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
	g := s.settingsGroup(ui.Column(), title).Style(style.Margin(0, 0, k.sections()))
	// The group a search's link showed in its section comes into view, once
	// it is laid out.
	if f.reveal != "" && f.reveal == title && f.current {
		// Made again before it was, the one that stays does: MyGo drops the
		// scroll of one gone before its layout, so reveal stays a moment.
		f.revealing = true
		c := ui.Current()
		c.Post(func() {
			if !g.Valid() || f.reveal != title {
				return
			}
			s.scrollTo(g, ui.ScrollIntoViewOptions{Align: style.Start})
			if f.timed {
				return
			}
			f.timed = true
			f.reveals++
			n := f.reveals
			c.After(revealFor, func() {
				if f.reveals == n {
					f.reveal = ""
				}
			})
		})
	}
	g.Children(func() {
		s.sectionHead(title, links)
		// A group set aside says why once, and fades its rows.
		why := s.asideWhy
		if why != "" {
			ui.Text(why).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(720), style.Padding(0, 0, 8))
		}
		group := ui.Column().Dividers(style.Rule{Width: k.line, Color: k.border})
		if k.cards {
			group.Style(style.Background(k.surface), style.Radius(k.radiusSm+k.cardPad()), style.Padding(4, 2*k.cardPad()))
			k.outlined(group)
		}
		if why != "" {
			group.Style(style.Opacity(k.aside()))
			s.asideWhy = ""
			defer func() { s.asideWhy = why }()
		}
		group.Children(rows)
	})
}

// settingsGroup makes g, which holds a group of the settings, a group to
// assistive technology too, on computers, named as its title shows. On
// Linux, MyGo tells GTK of each element that comes or goes at the top of
// what changed, and GTK counts the element's siblings, one call back into
// Go each: with all a search of the settings finds in one list, of over a
// thousand elements, a letter typed held the window up for half a second
// and more (#1726). The screen readers of phones, tablets and TVs would
// stop at each named group.
func (s *shell) settingsGroup(g ui.Element, title string) ui.Element {
	if onPhone {
		return g
	}
	return g.Role(ui.RoleGroup).Label(s.lk.words(title))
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
			ui.Text(title).Style(style.FontSize(k.bodySize()))
			if description != "" {
				ui.Text(description).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			}
			if s.asideWhy != "" {
				ui.Text(s.asideWhy).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			}
		})
	}, func() {
		// The row's switch reads what is under its title (switchOf).
		s.rowAbout = strings.TrimSpace(description + " " + s.asideWhy)
		control()
		s.rowAbout = ""
	})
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
	k, size := &s.lk, ui.Current().Size()
	narrow := func() bool { return size.Get().Width < phoneWidth || s.crowded() || k.large() && s.crowdedIn(520) }
	row := ui.Row().Style(style.Gap(24), style.Padding(14, 0), style.When(narrow, style.GapY(10), style.Wrap(true)))
	if s.asideWhy != "" {
		row.Style(style.Opacity(s.lk.aside()))
	}
	row.Children(func() {
		text(ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4), style.When(narrow, style.Basis(0), style.MinWidth(style.Percent(75)))))
		ui.Row().Style(style.NoShrink(true), style.Gap(8), style.When(narrow, style.MaxWidth(style.Percent(100)))).Children(control)
	})
}

// draft is the text of a setting's input, until the user is done with it:
// it outlives the island the input is made in, while the input has the
// focus.
type draft struct {
	text    *ui.Signal[string]
	focused bool
}

// settingInput is a text input of a setting that holds saved: the user's
// text is a draft until they press Enter or leave the input, when commit
// takes it, trimmed. Until they edit it, it shows the setting.
func (s *shell) settingInput(key, saved string, commit func(string)) (*ui.TextInputElement, *draft) {
	d := s.drafts[key]
	switch {
	case d == nil:
		d = &draft{text: ui.NewSignal(saved)}
		s.drafts[key] = d
	case !d.focused && d.text.Peek() != saved:
		// The setting changed meanwhile, as the user left the input: a
		// signal of its own, as the view may not write one.
		d.text = ui.NewSignal(saved)
	}
	in := ui.TextInput(d.text)
	if kind, ok := settingKeyboards[key]; ok {
		s.keyboard(in, kind)
	} else {
		unhovered(s.field(in.Element))
	}
	done := func() {
		if v := strings.TrimSpace(d.text.Peek()); v != saved {
			commit(v)
		}
	}
	in.OnSubmit(done)
	in.Key(key).OnFocus(func(on bool) {
		d.focused = on
		if !on {
			done()
		}
	})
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
				ui.Text(title).Style(style.FontSize(k.bodySize()))
				s.linkedText(func() { describe() }).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			})
		}, control)
	})
}

// hint is a muted paragraph among a group's rows.
func (s *shell) hint(text string) {
	s.found("", text, func() {
		ui.Text(text).Style(style.FontSize(s.lk.smallSize()), style.TextColor(s.lk.muted), style.Padding(12, 0), style.MaxWidth(720))
	})
}

// problems tells of the add-ons of a kind that didn't load.
func (s *shell) problems(kind addons.Kind) {
	what := "theme"
	if kind == addons.KindPlugin {
		what = "plugin"
	}
	for _, p := range s.inv.Problems {
		if p.Kind == kind {
			text := locales.SettingsAddonProblem(what, p.Folder, p.Error)
			s.found("", text, func() {
				ui.Text(text).Style(style.FontSize(s.lk.smallSize()), style.TextColor(s.lk.danger), style.Padding(8, 0))
			})
		}
	}
}

// openFolder opens the folder of the add-ons of a kind.
func (s *shell) openFolder(kind addons.Kind) {
	if err := s.svc.Addons.OpenFolder(kind); err != nil {
		s.tell(noticeOf(err))
	}
}
