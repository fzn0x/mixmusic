package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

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
func (s *shell) settingsPage(c *ui.Context, r *ui.Route) {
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
	s.pageScroll(c, func() {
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
		s.pageHeader(c, locales.SettingsTitle(), names, &pick)
		if pick != before {
			s.router.Replace(settingsPath(tabs[pick], ""))
		}
		s.findBox(c, tab, q, current)
		s.sectionView(c, r, func(tab string) {
			selected := max(slices.Index(tabs, tab), 0)
			ui.Column(c).MaxWidth(880).Children(func() {
				s.settingsFileProblem(c)
				if !f.on() {
					s.settingsOf(c, tabs[selected])
					if current {
						f.reveal = "" // a group the section doesn't show
					}
					return
				}
				for _, t := range tabs {
					f.section = t
					s.settingsOf(c, t)
				}
				f.section = ""
				if f.found == 0 {
					s.emptyLine(c, locales.SettingsNoMatch(strings.TrimSpace(q)))
				}
			})
		})
		if current {
			s.findTell(c)
		}
	})
}

// A settingsPart is a part of a place of the settings page, which builds
// from its feature's file: a group of a section, or a row of a group whose
// rows register.
type settingsPart struct {
	order int
	build func(*shell, *ui.Context)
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
func addSettings(place string, order int, build func(*shell, *ui.Context)) {
	if section, _, _ := strings.Cut(place, " › "); !slices.Contains(settingsTabs, section) {
		panic("settings: " + place + " is in no section")
	}
	settingsParts[place] = withPart(settingsParts[place], place, order, build)
}

// withPart is parts, the parts of place in their order, with build at
// order among them.
func withPart(parts []settingsPart, place string, order int, build func(*shell, *ui.Context)) []settingsPart {
	i, taken := slices.BinarySearchFunc(parts, order, func(p settingsPart, order int) int { return cmp.Compare(p.order, order) })
	if taken {
		panic(fmt.Sprintf("settings: two parts of %s at %d", place, order))
	}
	return slices.Insert(parts, i, settingsPart{order, build})
}

// settingsOf builds the parts of place, in their order: a section of the
// settings, or the rows of a group.
func (s *shell) settingsOf(c *ui.Context, place string) {
	for _, p := range settingsParts[place] {
		s.asideIf(place, p.order, func() { p.build(s, c) })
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
func (s *shell) group(c *ui.Context, title string, rows func()) { s.groupWith(c, title, nil, rows) }

// groupWith titles a set of rows, with links to what relates to them.
// While the user searches the settings, it shows what the search finds of
// them (findGroup).
func (s *shell) groupWith(c *ui.Context, title string, links, rows func()) {
	k := &s.lk
	f := &s.find
	if f.on() {
		s.findGroup(c, title, links, rows)
		return
	}
	g := ui.Column(c).Margin(0, 0, k.sections())
	// The group a search's link showed in its section comes into view.
	if f.reveal != "" && f.reveal == title && f.current {
		f.reveal = ""
		g.ScrollIntoView()
	}
	g.Children(func() {
		s.sectionHead(c, title, links)
		// A group set aside says why once, and fades its rows.
		why := s.asideWhy
		if why != "" {
			ui.Text(c, why).FontSize(k.smallSize()).TextColor(k.muted).Padding(0, 0, 8).MaxWidth(720)
		}
		group := ui.Column(c).Dividers(1, k.border)
		if k.cards {
			group.Background(k.surface).Radius(k.radiusSm+k.cardPad()).Padding(4, 2*k.cardPad())
		}
		if why != "" {
			group.Opacity(asideOpacity)
			s.asideWhy = ""
			defer func() { s.asideWhy = why }()
		}
		group.Children(rows)
	})
}

// row is a setting: its title and description, and its control. The
// search of the settings finds it by them, and by words.
func (s *shell) row(c *ui.Context, title, description string, control func(), words ...string) {
	if !s.find.on() {
		s.rowOf(c, title, description, control)
		return
	}
	if s.findable(title, description, words...) {
		s.show(c, func() { s.rowOf(c, title, description, control) })
	}
}

// rowOf builds a setting's row.
func (s *shell) rowOf(c *ui.Context, title, description string, control func()) {
	k := &s.lk
	s.settingRow(c, func(text ui.Element) {
		text.Children(func() {
			ui.Text(c, title).FontSize(k.bodySize())
			if description != "" {
				ui.Text(c, description).FontSize(k.smallSize()).TextColor(k.muted)
			}
			if s.asideWhy != "" {
				ui.Text(c, s.asideWhy).FontSize(k.smallSize()).TextColor(k.muted)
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
func (s *shell) settingRow(c *ui.Context, text func(ui.Element), control func()) {
	row := ui.Row(c).Gap(24).Padding(14, 0)
	if s.asideWhy != "" {
		row.Opacity(asideOpacity)
	}
	col := func() ui.Element { return ui.Column(c).Grow(1).MinWidth(0).Gap(4) }
	narrow := false
	if w, _ := c.Size(); w < phoneWidth {
		narrow = true
		row.GapY(10).Wrap()
		col = func() ui.Element { return ui.Column(c).Basis(0).Grow(1).MinWidthPercent(75).Gap(4) }
	}
	row.Children(func() {
		text(col())
		controls := ui.Row(c).Shrink(0).Gap(8)
		if narrow {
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
func (s *shell) settingInput(c *ui.Context, key, saved string, commit func(string)) (ui.Element, *draft) {
	d := s.drafts[key]
	if d == nil {
		d = &draft{text: saved}
		s.drafts[key] = d
	}
	in := ui.TextInput(c.Key(key), &d.text)
	if kind, ok := settingKeyboards[key]; ok {
		keyboard(in, kind)
	}
	focused := in.Focused()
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
func (s *shell) rowWith(c *ui.Context, title string, describe, control func(), words ...string) {
	if !s.findable(title, "", words...) {
		return
	}
	k := &s.lk
	s.show(c, func() {
		s.settingRow(c, func(text ui.Element) {
			text.Children(func() {
				ui.Text(c, title).FontSize(k.bodySize())
				ui.RichText(c).FontSize(k.smallSize()).TextColor(k.muted).Children(describe)
			})
		}, control)
	})
}

// hint is a muted paragraph among a group's rows.
func (s *shell) hint(c *ui.Context, text string) {
	s.found(c, "", text, func() {
		ui.Text(c, text).FontSize(s.lk.smallSize()).TextColor(s.lk.muted).Padding(12, 0).MaxWidth(720)
	})
}

// problems tells of the add-ons of a kind that didn't load.
func (s *shell) problems(c *ui.Context, kind addons.Kind) {
	what := "theme"
	if kind == addons.KindPlugin {
		what = "plugin"
	}
	for _, p := range s.inv.Problems {
		if p.Kind == kind {
			text := locales.SettingsAddonProblem(what, p.Folder, p.Error)
			s.found(c, "", text, func() {
				ui.Text(c, text).FontSize(s.lk.smallSize()).TextColor(s.lk.danger).Padding(8, 0)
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
