package main

import (
	"context"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/locales"
)

// marketTabLabels are the names of the tabs, in marketTabs' order.
func marketTabLabels() []string {
	return []string{locales.MarketplaceThemes(), locales.MarketplacePlugins()}
}

var marketTabs = []string{"themes", "plugins"}

// marketplacePage shows the themes and plugins of the community registry:
// the page of route r, of the tab its tab names. The header, its tabs and
// the line under them stay as the tabs change (sectionView).
func (s *shell) marketplacePage(r *ui.Route) {
	k := &s.lk
	selected := max(slices.Index(marketTabs, r.Param("tab")), 0)
	// A refresh asks the registry itself, past the answer the app keeps
	// for ten minutes.
	fresh := s.refreshingKey("registry")
	reg := fetch(s, "registry", func(ctx context.Context) (addons.Registry, error) { return s.svc.Addons.Registry(ctx, fresh) })
	s.pageScroll(func() {
		before := selected
		var counts []int
		if reg.done && reg.err == nil {
			counts = []int{len(reg.value.Themes), len(reg.value.Plugins)}
		}
		s.pageHeaderCounts(locales.MarketplaceTitle(), marketTabLabels(), counts, &selected)
		if selected != before {
			s.router.Replace("/marketplace/" + marketTabs[selected])
		}
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.RichText(func() {
			inlineMessage(locales.MarketplaceCommunity(mark(0, locales.MarketplaceShareYours())), func(text string) {
				s.linkOf(text, "https://github.com/fzn0x/mixmusic/blob/main/community/README.md")
			})
		}).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted)).Margin(0, 0, 24)
		s.sectionView(r, func(tab string) {
			switch {
			case !reg.done:
				s.loading()
				return
			case reg.err != nil:
				s.problem(reg.err, func() { s.forget("registry") })
				return
			}
			kind, entries := addons.KindTheme, reg.value.Themes
			if marketTabs[max(slices.Index(marketTabs, tab), 0)] == "plugins" {
				kind, entries = addons.KindPlugin, reg.value.Plugins
			}
			if len(entries) == 0 {
				s.emptyLine(locales.MarketplaceNothingHere())
				return
			}
			ui.Row().Style(style.Wrap(true), style.Gap(10), style.Align(style.Start)).Children(func() {
				for _, e := range entries {
					s.marketCard(kind, e, reg.value.BaseURL)
				}
			})
		})
	})
	if s.confirm("install-plugin", &s.confirmingPlugin, locales.MarketplaceInstallTitle(s.pluginToInstall.Name),
		warningOf(s.pluginToInstall),
		locales.MarketplaceInstall()) {
		s.install(addons.KindPlugin, s.pluginToInstall)
	}
}

// warningOf is what installing a plugin asks, with what it asks for.
func warningOf(e addons.Entry) string {
	if len(e.Permissions) == 0 {
		return locales.MarketplaceWarning()
	}
	return locales.MarketplaceWarningAsks(strings.Join(e.Permissions, ", "))
}

// installed returns the version of an add-on installed, and whether it's
// built in.
func (s *shell) installed(kind addons.Kind, id string) (version string, builtin, ok bool) {
	if kind == addons.KindTheme {
		for _, t := range s.inv.Themes {
			if t.ID == id {
				return t.Version, t.Builtin, true
			}
		}
		return "", false, false
	}
	for _, p := range s.inv.Plugins {
		if p.ID == id {
			return p.Version, p.Builtin, true
		}
	}
	return "", false, false
}

// marketCard shows an add-on of the registry, a theme in its own colours.
func (s *shell) marketCard(kind addons.Kind, e addons.Entry, baseURL string) {
	k := &s.lk
	version, builtin, has := s.installed(kind, e.ID)
	outdated := has && !builtin && version != e.Version
	// TODO(mygo 1.0): .Border(k.border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(k.radius) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key(string(kind)+"-"+e.ID).Style(style.Width(300), style.BorderWidth(1), style.BorderColor(k.border), style.Radius(k.radius), style.Overflow(style.Clip)).Children(func() {
		preview := ui.Box().Key("preview").Style(style.Height(120), style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center))
		shows := s.inView(preview)
		if kind == addons.KindTheme {
			if bg, ok := parseColor(e.Colors["bg"]); ok {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				preview.Background(col(bg))
			}
		} else {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			preview.Background(k.surface2)
		}
		preview.Children(func() {
			switch {
			case kind == addons.KindPlugin:
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(icon("puzzle")).Style(style.FontSize(40), style.TextColor(k.muted))
			case e.Preview != "":
				// Only a preview in view downloads, and tries again.
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if shows {
					if b := s.art.get(baseURL+e.Path+"/"+e.Preview, 600); b != nil {
						ui.Image(b).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
					}
				}
			default:
				ui.Row().Style(style.Gap(4)).Children(func() {
					for i := 1; i <= 4; i++ {
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if t, ok := parseColor(e.Colors["tile-"+count(i)]); ok {
							// TODO(mygo 1.0): .Background(col(t)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(style.Width(22), style.Height(22), style.Background(col(t)))
						}
					}
				})
			}
		})
		ui.Column().Style(style.Padding(16), style.Gap(6)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.size(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontWeight(k.titleWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(k.words(e.Name)).Style(style.FontSize(k.size(1.5)), style.FontWeight(style.Weight(k.titleWeight())), style.Font(k.display), style.SingleLine(true))
			// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.MarketplaceByAuthor(e.Version, e.Author)).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted))
			if e.Description != "" {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(e.Description).Style(style.FontSize(k.smallSize()), style.MaxLines(3))
			}
			if len(e.Permissions) > 0 {
				// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(k.sentence(locales.MarketplaceAsksForList(strings.Join(e.Permissions, ", ")))).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted))
			}
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			ui.Row().Style(style.Gap(8)).Margin(8, 0, 0).Children(func() {
				busy := s.installingAddon == e.ID
				// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				switch {
				case builtin:
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(k.sentence(locales.MarketplaceBuiltIn())).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
				case has && !outdated:
					s.button("remove-"+e.ID, locales.MarketplaceRemove(), false).Disabled(busy).OnClick(func() {
						s.uninstall(kind, e)
					})
				case kind == addons.KindPlugin && e.API != addons.PluginAPI:
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(k.sentence(locales.MarketplaceOlder())).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
				default:
					label := locales.MarketplaceInstall()
					switch {
					case busy:
						label = locales.MarketplaceInstalling()
					case outdated:
						label = locales.MarketplaceUpdateTo(e.Version)
					}
					// TODO(mygo 1.0): this handler changes s.pluginToInstall, s.confirmingPlugin, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					s.button("install-"+e.ID, label, true).Disabled(busy).OnClick(func() {
						if kind == addons.KindPlugin && !outdated {
							s.pluginToInstall, s.confirmingPlugin = e, true
						} else {
							s.install(kind, e)
						}
					})
				}
				// The theme shown, which, while the themes follow the system,
				// is the light or the dark one.
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if has && kind == addons.KindTheme && s.set.ActiveTheme(s.lk.systemDark) != e.ID {
					// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
					use := s.buttonBase().Label(locales.MarketplaceUse(e.Name)).Style(style.Cursor(style.CursorPointer))
					use.OnClick(func() {
						s.chooseTheme(e.ID)
					})
					use.Children(func() {
						// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(k.sentence(locales.MarketplaceUseIt())).Style(style.FontSize(k.smallSize()), style.TextColor(k.accent))
					})
				}
			})
		})
	})
}

// install installs or updates an add-on of the registry.
func (s *shell) install(kind addons.Kind, e addons.Entry) {
	s.installingAddon = e.ID
	_, _, had := s.installed(kind, e.ID)
	go func() {
		_, err := s.svc.Addons.Install(context.Background(), kind, e.ID)
		s.update(func() {
			s.installingAddon = ""
			if err != nil {
				s.notes = append(s.notes, noticeOf(err))
				return
			}
			message := locales.MarketplaceInstalled(e.Name)
			if had {
				message = locales.MarketplaceUpdated(e.Name)
			}
			// What was installed is one click away from use.
			id := e.ID
			use := actionToast{message: message, action: locales.MarketplaceUseIt(), run: func() { s.chooseTheme(id) }}
			if kind == addons.KindPlugin {
				use.action, use.run = locales.MarketplaceEnable(), func() {
					if !slices.Contains(s.set.EnabledPlugins, id) {
						s.set.EnabledPlugins = append(slices.Clone(s.set.EnabledPlugins), id)
						s.save()
					}
				}
			}
			s.actionToasts = append(s.actionToasts, use)
		})
	}()
}

// uninstall removes an add-on, after making sure nothing uses it.
func (s *shell) uninstall(kind addons.Kind, e addons.Entry) {
	switch kind {
	case addons.KindTheme:
		if s.set.Theme == e.ID {
			s.set.Theme = "mix"
			s.save()
		}
	case addons.KindPlugin:
		s.set.EnabledPlugins = slices.DeleteFunc(slices.Clone(s.set.EnabledPlugins), func(id string) bool { return id == e.ID })
		s.save()
	}
	if _, err := s.svc.Addons.Uninstall(kind, e.ID); err != nil {
		s.notes = append(s.notes, noticeOf(err))
		return
	}
	s.notes = append(s.notes, notice(locales.MarketplaceRemoved(e.Name)))
}
