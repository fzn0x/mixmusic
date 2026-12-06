package main

import (
	"context"
	"slices"
	"strings"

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
func (s *shell) marketplacePage(c *ui.Context, r *ui.Route) {
	k := &s.lk
	selected := max(slices.Index(marketTabs, r.Param("tab")), 0)
	// A refresh asks the registry itself, past the answer the app keeps
	// for ten minutes.
	fresh := s.refreshingKey("registry")
	reg := fetch(s, "registry", func(ctx context.Context) (addons.Registry, error) { return s.svc.Addons.Registry(ctx, fresh) })
	s.pageScroll(c, func() {
		before := selected
		var counts []int
		if reg.done && reg.err == nil {
			counts = []int{len(reg.value.Themes), len(reg.value.Plugins)}
		}
		s.pageHeaderCounts(c, locales.MarketplaceTitle(), marketTabLabels(), counts, &selected)
		if selected != before {
			s.router.Replace("/marketplace/" + marketTabs[selected])
		}
		ui.RichText(c).FontSize(k.smallSize()).TextColor(k.muted).Margin(0, 0, 24).Children(func() {
			inlineMessage(c, locales.MarketplaceCommunity(mark(0, locales.MarketplaceShareYours())), func(text string) {
				s.linkOf(c, text, "https://github.com/fzn0x/mixmusic/blob/main/community/README.md")
			})
		})
		s.sectionView(c, r, func(tab string) {
			switch {
			case !reg.done:
				s.loading(c)
				return
			case reg.err != nil:
				s.problem(c, reg.err, func() { s.forget("registry") })
				return
			}
			kind, entries := addons.KindTheme, reg.value.Themes
			if marketTabs[max(slices.Index(marketTabs, tab), 0)] == "plugins" {
				kind, entries = addons.KindPlugin, reg.value.Plugins
			}
			if len(entries) == 0 {
				s.emptyLine(c, locales.MarketplaceNothingHere())
				return
			}
			ui.Row(c).Wrap().Gap(10).AlignItems(ui.Start).Children(func() {
				for _, e := range entries {
					s.marketCard(c, kind, e, reg.value.BaseURL)
				}
			})
		})
	})
	if s.confirm(c, "install-plugin", &s.confirmingPlugin, locales.MarketplaceInstallTitle(s.pluginToInstall.Name),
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
func (s *shell) marketCard(c *ui.Context, kind addons.Kind, e addons.Entry, baseURL string) {
	k := &s.lk
	version, builtin, has := s.installed(kind, e.ID)
	outdated := has && !builtin && version != e.Version
	ui.Column(c.Key(string(kind)+"-"+e.ID)).Width(300).Border(1, k.border).Radius(k.radius).Clip().Children(func() {
		preview := ui.Box(c.Key("preview")).Height(120).FillWidth().Center()
		shows := s.inView(c, preview)
		if kind == addons.KindTheme {
			if bg, ok := parseColor(e.Colors["bg"]); ok {
				preview.Background(col(bg))
			}
		} else {
			preview.Background(k.surface2)
		}
		preview.Children(func() {
			switch {
			case kind == addons.KindPlugin:
				ui.Icon(c, icon("puzzle")).FontSize(40).TextColor(k.muted)
			case e.Preview != "":
				// Only a preview in view downloads, and tries again.
				if shows {
					if b := s.art.get(c, baseURL+e.Path+"/"+e.Preview, 600); b != nil {
						ui.Image(c, b).Fill().Fit(ui.Cover)
					}
				}
			default:
				ui.Row(c).Gap(4).Children(func() {
					for i := 1; i <= 4; i++ {
						if t, ok := parseColor(e.Colors["tile-"+count(i)]); ok {
							ui.Box(c).Size(22, 22).Background(col(t))
						}
					}
				})
			}
		})
		ui.Column(c).Padding(16).Gap(6).Children(func() {
			ui.Text(c, k.words(e.Name)).FontSize(k.size(1.5)).FontWeight(k.titleWeight()).Font(k.display).SingleLine()
			ui.Text(c, locales.MarketplaceByAuthor(e.Version, e.Author)).FontSize(k.captionSize()).TextColor(k.muted)
			if e.Description != "" {
				ui.Text(c, e.Description).FontSize(k.smallSize()).MaxLines(3)
			}
			if len(e.Permissions) > 0 {
				ui.Text(c, k.sentence(locales.MarketplaceAsksForList(strings.Join(e.Permissions, ", ")))).FontSize(k.captionSize()).TextColor(k.muted)
			}
			ui.Row(c).Gap(8).Margin(8, 0, 0).Children(func() {
				busy := s.installingAddon == e.ID
				switch {
				case builtin:
					ui.Text(c, k.sentence(locales.MarketplaceBuiltIn())).FontSize(k.smallSize()).TextColor(k.muted)
				case has && !outdated:
					if s.button(c, "remove-"+e.ID, locales.MarketplaceRemove(), false).Disabled(busy).Clicked() {
						s.uninstall(kind, e)
					}
				case kind == addons.KindPlugin && e.API != addons.PluginAPI:
					ui.Text(c, k.sentence(locales.MarketplaceOlder())).FontSize(k.smallSize()).TextColor(k.muted)
				default:
					label := locales.MarketplaceInstall()
					switch {
					case busy:
						label = locales.MarketplaceInstalling()
					case outdated:
						label = locales.MarketplaceUpdateTo(e.Version)
					}
					if s.button(c, "install-"+e.ID, label, true).Disabled(busy).Clicked() {
						if kind == addons.KindPlugin && !outdated {
							s.pluginToInstall, s.confirmingPlugin = e, true
						} else {
							s.install(kind, e)
						}
					}
				}
				// The theme shown, which, while the themes follow the system,
				// is the light or the dark one.
				if has && kind == addons.KindTheme && s.set.ActiveTheme(s.lk.systemDark) != e.ID {
					use := s.buttonBase(c.Key("use-" + e.ID)).Label(locales.MarketplaceUse(e.Name)).Cursor(ui.CursorPointer)
					if use.Clicked() {
						s.chooseTheme(e.ID)
					}
					use.Children(func() { ui.Text(c, k.sentence(locales.MarketplaceUseIt())).FontSize(k.smallSize()).TextColor(k.accent) })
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
