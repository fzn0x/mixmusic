package main

// Trying a theme of the Marketplace (#1891). Try it, on the card of a theme
// that isn't installed, downloads its manifest, all a theme is, and every
// window of MixMusic wears it at once, in place of the theme the settings
// choose, both in light and dark mode, and with its own colours over a
// colour file's. A bar at the top of the main window, on every page, names
// it and has Install, which installs it and keeps it on, and Back to the
// user's own theme, as Escape does on a computer. Nothing is saved
// meanwhile: the settings keep the user's theme, which the windows wear
// again on Back, as when MixMusic opens next. The contrast, the accent that
// follows the artwork and the rest of the look stay the user's.

import (
	"context"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// trial is the theme MixMusic tries, which every window wears. It belongs
// to the main thread.
var trial struct {
	// theme is the theme tried, nil while none is, and entry its entry of
	// the registry, which Install installs.
	theme *addons.Theme
	entry addons.Entry
	// dark is whether the user's settings had the dark theme show as the
	// trial began: the computer's mode, or the hours', which the theme tried,
	// light or dark, keeps from being read again while it shows.
	dark bool
	// getting is the id of the theme that downloads to be tried, and failed
	// those that couldn't, until they're tried again; a download that lands
	// once getting names another, or none, is let go.
	getting string
	failed  map[string]bool
	// installing is the id of the theme that Install installs, until it
	// lands, or the trial ends meanwhile: the theme installed then isn't
	// chosen over what the user chose.
	installing string
	// told is the theme the bar was told of, and gave the focus to, and
	// refocus the card whose Try it takes the focus back once it shows.
	told, refocus string
	// shells are the windows, which each wear the theme tried (followTrial).
	shells map[*shell]bool
	ver    *ui.Signal[int]
}

// tryFetch downloads a theme of the registry to try, and tryInstall
// installs one: tests replace them.
var (
	tryFetch = func(s *shell, id string) (addons.Theme, error) {
		return s.svc.Addons.TryTheme(context.Background(), id)
	}
	tryInstall = func(s *shell, id string) (addons.Inventory, error) {
		return s.svc.Addons.Install(context.Background(), addons.KindTheme, id)
	}
)

// trialSig follows the theme tried.
func trialSig() *ui.Signal[int] {
	if trial.ver == nil {
		trial.ver = ui.NewSignal(0)
	}
	return trial.ver
}

// followTrial has s wear the theme tried as it changes, until it closes.
func (s *shell) followTrial() (stop func()) {
	if trial.shells == nil {
		trial.shells = map[*shell]bool{}
	}
	trial.shells[s] = true
	return func() { delete(trial.shells, s) }
}

// trialChanged tells the bar and the cards that the theme tried changed, and
// with restyle, has every window wear what it is now.
func trialChanged(restyle bool) {
	trialSig().Set(trialSig().Peek() + 1)
	for sh := range trial.shells {
		if restyle {
			sh.restyle()
		}
		sh.touch()
	}
}

// wearTrial has set, the settings a look is made of, wear the theme tried,
// and returns themes, the themes a look picks from, with it.
func wearTrial(set *settings.Settings, themes []addons.Theme) []addons.Theme {
	t := trial.theme
	if t == nil {
		return themes
	}
	set.Theme, set.FollowSystem, set.ColorSource = t.ID, false, settings.ColorsTheme
	return append(slices.Clip(themes), *t)
}

// computerDark is the computer's mode, as the look reads it: while a theme
// is tried, the mode the user's settings had as the trial began, since the
// windows' own mode is the theme tried's then.
func computerDark() bool {
	if trial.theme != nil {
		return trial.dark
	}
	return isDark()
}

// tryButton is Try it, on the card of e, a theme that isn't installed, in
// the row of its buttons; it says so there if the theme couldn't come.
func (s *shell) tryButton(e addons.Entry) {
	k := &s.lk
	switch {
	case trial.theme != nil && trial.theme.ID == e.ID:
		return // the bar has it
	case trial.failed[e.ID]:
		ui.Text(k.sentence(locales.MarketplaceTryFailed())).Style(style.FontSize(k.smallSize()), style.TextColor(k.danger))
	}
	label, name := locales.MarketplaceTryIt(), locales.MarketplaceTryTitle(e.Name)
	if trial.getting == e.ID {
		label = locales.MarketplaceTrying()
		name = label
	}
	b := s.button("try-"+e.ID, label, false).Label(name).Disabled(trial.getting != "" || trial.installing != "").OnClick(func() {
		s.tryTheme(e)
	})
	if trial.refocus == e.ID {
		trial.refocus = ""
		s.focusOn(b)
	}
}

// tryTheme downloads e, a theme of the registry, and every window wears it.
func (s *shell) tryTheme(e addons.Entry) {
	if trial.getting != "" || trial.installing != "" {
		return
	}
	trial.getting = e.ID
	delete(trial.failed, e.ID)
	trialChanged(false)
	go func() {
		t, err := tryFetch(s, e.ID)
		s.update(func() {
			defer trialLanded()
			if trial.getting != e.ID {
				return // gone back, or another theme chosen, meanwhile
			}
			trial.getting = ""
			if err != nil {
				if trial.failed == nil {
					trial.failed = map[string]bool{}
				}
				trial.failed[e.ID] = true
				trialChanged(false)
				if s.ctx != nil {
					s.ctx.Announce(locales.MarketplaceTryFailed())
				}
				return
			}
			if trial.theme == nil {
				trial.dark = s.lk.systemDark
			}
			trial.theme, trial.entry = &t, e
			trialChanged(true)
		})
	}()
}

// trialLanded runs once a download to try has landed, worn or let go: tests
// wait for it.
var trialLanded = func() {}

// endTrial wears the user's own theme again, and lets go of a theme that
// downloads to be tried, and of the choice of one that installs: what the
// user chose meanwhile stays.
func endTrial() {
	trial.getting, trial.installing = "", ""
	if trial.theme == nil {
		return
	}
	trial.theme, trial.told = nil, ""
	trialChanged(true)
}

// backFromTrial is the bar's Back, and Escape: the user's theme again, and
// the focus on the card the theme was tried from, while the Marketplace
// shows; elsewhere the page is left as it is.
func (s *shell) backFromTrial() {
	if trial.theme == nil {
		return
	}
	if strings.HasPrefix(ui.Untrack(s.router.Path), "/marketplace") {
		trial.refocus = trial.theme.ID
	}
	endTrial()
}

// installTrial installs the theme tried, and keeps it on: the settings
// choose it, as Use it does, for the mode the user's settings show.
func (s *shell) installTrial() {
	if trial.theme == nil || trial.installing != "" {
		return
	}
	e := trial.entry
	trial.installing = e.ID
	trialChanged(false)
	go func() {
		inv, err := tryInstall(s, e.ID)
		s.update(func() {
			// Ended meanwhile, by Back or another theme chosen, the trial's
			// theme installs all the same, and is offered as a card's install
			// offers it.
			chosen := trial.installing == e.ID
			if chosen {
				trial.installing = ""
				trialChanged(false)
			}
			if err != nil {
				s.tell(noticeOf(err))
				return
			}
			s.inv = inv
			id := e.ID
			if !chosen {
				s.touch()
				s.tellAction(actionToast{message: locales.MarketplaceInstalled(e.Name), action: locales.MarketplaceUseIt(), run: func() { s.chooseTheme(id) }})
				return
			}
			// Installed, the theme is among the user's, and chosen as the
			// trial ends, in the mode the settings show now: the look made
			// again shows it as it did.
			s.chooseTheme(id)
			s.tell(notice(locales.MarketplaceInstalled(e.Name)))
		})
	}()
}

// trialBar is the bar of the theme tried, at the top of the window, over the
// pages, between the rail and the side panel, or under a phone's status bar.
// Each theme tried is told to screen readers as it shows, and gives the bar
// the focus, once: a window made again meanwhile leaves the focus be.
func (s *shell) trialBar() {
	ui.Show(func() bool { trialSig().Get(); return trial.theme != nil }, func() {
		k := &s.lk
		c := ui.Current()
		safe := c.SafeArea()
		// A phone's and a TV's Back come as Escape first: they go back a
		// page, as ever, and the bar's Back is the way out of the trial.
		if !onPhone {
			ui.Shortcut(0, ui.KeyEscape, s.backFromTrial)
		}
		place := style.Dynamic(func() style.Attr {
			top := s.topBarHeight()
			panel := float32(0)
			switch {
			case s.phone.on:
				top = safe.Get().Top
			case s.sidePanelShown():
				panel = s.panelWidth() + k.margin
			}
			start, end := s.railTakes(), panel
			if s.prefs.Get().SwapSides {
				start, end = panel, s.railTakes()
			}
			return style.Of(style.InsetStart(start), style.InsetEnd(end), style.Top(top+pickGap))
		})
		ui.Row().Key("trial").Style(style.Position(style.Absolute), place, style.Padding(0, 16), style.Justify(style.Center)).PassThrough(true).Children(func() {
			ui.Dynamic(func() {
				trialSig().Get()
				if trial.theme == nil {
					return
				}
				name, mine := trial.theme.Name, s.ownThemeName()
				bar := ui.Row().Key("trial-bar").Style(style.MinHeight(pickBar), style.Padding(8), style.PaddingStart(20), style.Gap(8), style.Wrap(true),
					style.Align(style.Center), style.Justify(style.Center), style.Shadow(style.BoxShadow{X: 0, Y: 6, Blur: 20, Spread: -6, Color: style.RGBA(0, 0, 0, 0.3)}),
					style.Shrink(1), style.MinWidth(0)).Label(locales.ThemeTryBar(name))
				wordRole(bar, ui.RoleGroup)
				s.menuFace(bar)
				bar.Style(style.Radius(k.round(pickBar)))
				bar.Children(func() {
					ui.Text(locales.ThemeTryBar(name)).Style(style.FontSize(k.bodySize()), style.SingleLine(true), style.Shrink(1), style.MinWidth(0), style.MarginEnd(8))
					busy := trial.installing != ""
					label := locales.MarketplaceInstall()
					if busy {
						label = locales.MarketplaceInstalling()
					}
					install := s.button("trial-install", label, true).Label(locales.MarketplaceInstallTitle(name)).Disabled(busy).OnClick(s.installTrial)
					s.button("trial-back", locales.ThemeTryBack(mine), false).OnClick(s.backFromTrial)
					if trial.told != trial.theme.ID {
						trial.told = trial.theme.ID
						c.Announce(locales.ThemeTryAnnounce(name, mine))
						s.focusOn(install)
					}
				})
			})
		})
	})
}

// ownThemeName is the name of the theme the settings choose now, which the
// windows wear again on Back: by the hours, where the themes go by them.
func (s *shell) ownThemeName() string {
	id := s.set.ActiveTheme(s.set.DarkAt(themeClock(), computerDark()))
	for _, t := range s.inv.Themes {
		if t.ID == id {
			return t.Name
		}
	}
	return id
}

// endTrial, as a shell's: a theme chosen ends the one tried.
func (s *shell) endTrial() { endTrial() }
