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
	pick, follow := s.sectionPivot("/marketplace", r.Param("tab"), func() []string { return marketTabs })
	// A refresh asks the registry itself, past the answer the app keeps
	// for ten minutes.
	registry := func() *loaded[addons.Registry] {
		fresh := s.refreshingKey("registry")
		return fetch(s, "registry", func(ctx context.Context) (addons.Registry, error) { return s.svc.Addons.Registry(ctx, fresh) })
	}
	s.pageScroll(func() {
		s.island(func() {
			reg := registry()
			var counts []int
			if reg.done && reg.err == nil {
				counts = []int{len(reg.value.Themes), len(reg.value.Plugins)}
			}
			s.pageHeaderCounts(locales.MarketplaceTitle(), marketTabLabels(), counts, pick)
		})
		s.linkedText(func() {
			inlineMessage(locales.MarketplaceCommunity(mark(0, locales.MarketplaceShareYours())), func(text string) {
				s.linkOf(text, "https://github.com/fzn0x/mixmusic/blob/main/community/README.md")
			})
		}).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Margin(0, 0, 24))
		s.sectionView(r, func(tab string) {
			follow(tab)
			kind := addons.KindTheme
			if marketTabs[max(slices.Index(marketTabs, tab), 0)] == "plugins" {
				kind = addons.KindPlugin
			}
			q := s.marketQueryOf(kind)
			// This page's own controls: another kept by the router has its own.
			ctl := &marketControls{}
			// Its own island, which the search doesn't make again as it
			// changes: the box keeps its text and the focus.
			s.island(func() {
				if reg := registry(); reg.done && reg.err == nil && len(marketEntries(reg.value, kind)) > 0 {
					s.marketTools(kind, q, ctl)
				}
			})
			s.island(func() {
				reg := registry()
				switch {
				case !reg.done:
					s.loading()
					return
				case reg.err != nil:
					s.problem(reg.err, func() { s.forget("registry") })
					return
				}
				entries := marketEntries(reg.value, kind)
				// The link is the page's that shows, not of those the router
				// keeps under it.
				at := s.marketAt().Get()
				if at.kind != kind || at.id != "" && !s.cur.showing() {
					at.id = ""
				}
				if at.id != "" && !slices.ContainsFunc(entries, func(e addons.Entry) bool { return e.ID == at.id }) {
					s.marketMisses(reg, at)
				}
				if len(entries) == 0 {
					s.emptyLine(locales.MarketplaceNothingHere())
					return
				}
				installed := q.installedOr(func(id string) bool { _, _, ok := s.installed(kind, id); return ok })
				shown := marketShown(entries, kind, q.text.Get(), q.filter.Get(), q.sort.Get(), installed)
				// A link to a card the search hides shows it: the search goes,
				// as the link asked for that card. Once, as the link comes: a
				// search made after it hides what it likes.
				isAt := func(e addons.Entry) bool { return e.ID == at.id }
				if at.id != "" && q.clearedFor != at.n && slices.ContainsFunc(entries, isAt) {
					q.clearedFor = at.n
					if !slices.ContainsFunc(shown, isAt) {
						ui.Current().Post(q.clear)
					}
				}
				q.shown, q.entries = len(shown), len(entries)
				s.marketTell(kind, q)
				if q.narrows() {
					ui.Text(locales.MarketplaceShown(len(shown), len(entries))).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Margin(0, 0, 12))
				}
				if len(shown) == 0 {
					none := locales.MarketplaceNoThemeMatches()
					if kind == addons.KindPlugin {
						none = locales.MarketplaceNoPluginMatches()
					}
					s.emptyLine(none)
					s.button("market-clear-"+string(kind), locales.MarketplaceClearSearch(), false).OnClick(func() {
						q.clear()
						// The button goes as the cards come back: the box
						// takes the focus, or on a phone, whose keyboard it
						// would bring up over the cards, the sort.
						ui.Current().Post(func() {
							to := ctl.box
							if onPhone && s.phone.on {
								to = ctl.sort
							}
							if to.Valid() {
								s.focusOn(to)
							}
						})
					})
					return
				}
				ui.Row().Style(style.Wrap(true), style.Gap(10), style.Align(style.Start)).Children(func() {
					var cards []ui.Element
					for _, e := range shown {
						card := s.marketCard(kind, e, reg.value.BaseURL)
						cards = append(cards, card)
						if e.ID == at.id {
							card.Style(style.BorderColor(k.accent))
							s.marketComesTo(card, at)
						}
					}
					s.marketArrows(cards)
				})
			})
		})
	})
	dialogOf(s.installAsk(), func(id string, open *ui.Signal[bool]) {
		e := s.pluginToInstall
		s.confirm("install-plugin", open, locales.MarketplaceInstallTitle(e.Name), warningOf(e), locales.MarketplaceInstall(), func() {
			s.install(addons.KindPlugin, e)
		})
	})
}

// marketEntries are the add-ons of kind the registry has.
func marketEntries(reg addons.Registry, kind addons.Kind) []addons.Entry {
	if kind == addons.KindPlugin {
		return reg.Plugins
	}
	return reg.Themes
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
func (s *shell) marketCard(kind addons.Kind, e addons.Entry, baseURL string) ui.Element {
	k := &s.lk
	version, builtin, has := s.installed(kind, e.ID)
	outdated := has && !builtin && version != e.Version
	card := ui.Column().Key(string(kind)+"-"+e.ID).Style(style.Width(300), style.BorderWidth(k.line), style.BorderColor(k.border), style.Radius(k.radius), style.Overflow(style.Clip))
	// Read as one, a stop of Tab and the arrows' (marketArrows): its name,
	// then, for a theme, dark or light, by whom and whether it's installed,
	// and what it is.
	// What it says follows the theme worn, as the card's use it does.
	card.Role(ui.RoleGroup).Label(e.Name).Focusable().Description(func() string {
		var parts []string
		if kind == addons.KindTheme {
			// One worn is in use, with an update or not: its Update button
			// tells of the update.
			state := marketNotInstalled
			switch {
			case has && s.prefs.Get().ActiveTheme(s.look.Get().systemDark) == e.ID:
				state = marketWorn
			case outdated:
				state = marketOutdated
			case has:
				state = marketInstalledNow
			}
			parts = append(parts, marketAbout(e, state))
		}
		if e.Description != "" {
			parts = append(parts, e.Description)
		}
		return strings.Join(parts, "\n")
	})
	card.Children(func() {
		preview := ui.Box().Key("preview").Style(style.Height(120), style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center))
		shows := preview.InView(ui.InViewOptions{})
		if kind == addons.KindTheme {
			if bg, ok := parseColor(e.Colors["bg"]); ok {
				preview.Style(style.Background(col(bg)))
			}
		} else {
			preview.Style(style.Background(k.surface2))
		}
		preview.Children(func() {
			switch {
			case kind == addons.KindPlugin:
				ui.Icon(icon("puzzle")).Style(style.FontSize(40), style.TextColor(k.muted))
			case e.Preview != "":
				// Only a preview in view downloads, and tries again.
				ui.Image(func() ui.ImageSource {
					if shows.Get() {
						if b := s.art.get(baseURL+e.Path+"/"+e.Preview, 600); b != nil {
							return b
						}
					}
					return nil
				}).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
			default:
				s.marketDrawing(entryTheme(e))
			}
		})
		ui.Column().Style(style.Padding(16), style.Gap(6)).Children(func() {
			heading(ui.Text(k.words(e.Name)).Style(style.FontSize(k.size(1.5)), style.FontWeight(style.Weight(k.titleWeight())), style.Font(k.display), style.SingleLine(true)), headSection)
			ui.Text(locales.MarketplaceByAuthor(e.Version, e.Author)).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted))
			if e.Description != "" {
				ui.Text(e.Description).Style(style.FontSize(k.smallSize()), style.MaxLines(3))
			}
			if len(e.Permissions) > 0 {
				ui.Text(k.sentence(locales.MarketplaceAsksForList(strings.Join(e.Permissions, ", ")))).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted))
			}
			if kind == addons.KindTheme {
				s.marketCredits(e)
			}
			ui.Row().Style(style.Gap(8), style.Margin(8, 0, 0)).Children(func() {
				busy := s.installingAddon == e.ID
				switch {
				case builtin:
					ui.Text(k.sentence(locales.MarketplaceBuiltIn())).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
				case has && !outdated:
					s.button("remove-"+e.ID, locales.MarketplaceRemove(), false).Disabled(busy).OnClick(func() {
						s.uninstall(kind, e)
					})
				case kind == addons.KindPlugin && e.API != addons.PluginAPI:
					ui.Text(k.sentence(locales.MarketplaceOlder())).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
				default:
					label := locales.MarketplaceInstall()
					switch {
					case busy:
						label = locales.MarketplaceInstalling()
					case outdated:
						label = locales.MarketplaceUpdateTo(e.Version)
					}
					s.button("install-"+e.ID, label, true).Disabled(busy).OnClick(func() {
						if kind == addons.KindPlugin && !outdated {
							s.pluginToInstall = e
							s.installAsk().Set(e.ID)
						} else {
							s.install(kind, e)
						}
					})
				}
				if kind == addons.KindTheme && !has {
					s.tryButton(e)
				}
				// The theme shown, which, while the themes follow the system,
				// is the light or the dark one.
				if has && kind == addons.KindTheme {
					ui.Show(func() bool {
						set := s.prefs.Get()
						return set.ActiveTheme(s.look.Get().systemDark) != e.ID
					}, func() {
						use := s.buttonBase().Key("use-" + e.ID).Label(locales.MarketplaceUse(e.Name)).Style(style.Cursor(style.CursorPointer))
						use.OnClick(func() {
							s.chooseTheme(e.ID)
						})
						use.Children(func() {
							ui.Text(k.sentence(locales.MarketplaceUseIt())).Style(style.FontSize(k.smallSize()), style.TextColor(k.accent))
						})
					})
				}
			})
		})
	})
	return card
}

// install installs or updates an add-on of the registry.
func (s *shell) install(kind addons.Kind, e addons.Entry) {
	s.installingAddon = e.ID
	s.touch()
	_, _, had := s.installed(kind, e.ID)
	go func() {
		_, err := s.svc.Addons.Install(context.Background(), kind, e.ID)
		s.update(func() {
			s.installingAddon = ""
			s.touch()
			if err != nil {
				s.tell(noticeOf(err))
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
			s.tellAction(use)
		})
	}()
}

// uninstall removes an add-on, after making sure nothing uses it.
func (s *shell) uninstall(kind addons.Kind, e addons.Entry) {
	switch kind {
	case addons.KindTheme:
		s.unwear(e.ID)
	case addons.KindPlugin:
		s.set.EnabledPlugins = slices.DeleteFunc(slices.Clone(s.set.EnabledPlugins), func(id string) bool { return id == e.ID })
		s.save()
	}
	if _, err := s.svc.Addons.Uninstall(kind, e.ID); err != nil {
		s.tell(noticeOf(err))
		return
	}
	s.tell(notice(locales.MarketplaceRemoved(e.Name)))
	s.touch()
}
