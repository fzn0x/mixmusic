package main

// Trying a theme of the Marketplace (#1891). Try it, on the card of a theme
// that isn't installed, downloads its manifest, all a theme is, and the
// window wears it at once, in place of the theme the settings choose, both
// in light and dark mode, and with its own colours over a colour file's. A
// bar at the top of the window, on every page, names it and has Install,
// which installs it and keeps it on, and Back to the user's own theme, as
// Escape does. Nothing is saved meanwhile: the settings keep the user's
// theme, which the window wears again on Back, as when it opens next. The
// contrast, the accent that follows the artwork and the rest of the look
// stay the user's.

import (
	"context"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// themeTrial is the theme the window tries.
type themeTrial struct {
	// theme is the theme tried, nil while none is, and entry its entry of
	// the registry, which Install installs.
	theme *addons.Theme
	entry addons.Entry
	// getting is the id of the theme that downloads to be tried, and failed
	// those that couldn't, until they're tried again.
	getting string
	failed  map[string]bool
	// installing is set while Install installs the theme tried.
	installing bool
	// ver counts its changes, which the bar and the cards follow.
	ver *ui.Signal[int]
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
func (s *shell) trialSig() *ui.Signal[int] {
	if s.trial.ver == nil {
		s.trial.ver = ui.NewSignal(0)
	}
	return s.trial.ver
}

// trialChanged tells the bar and the cards that the theme tried changed.
func (s *shell) trialChanged() {
	s.trialSig().Set(s.trialSig().Peek() + 1)
	s.touch()
}

// wearTrial has set, the settings the look is made of, wear the theme tried,
// and returns the themes the look picks it from.
func (s *shell) wearTrial(set *settings.Settings) []addons.Theme {
	t := s.trial.theme
	if t == nil {
		return s.inv.Themes
	}
	set.Theme, set.FollowSystem, set.ColorSource = t.ID, false, settings.ColorsTheme
	return append(slices.Clip(s.inv.Themes), *t)
}

// tryButton is Try it, on the card of e, a theme that isn't installed, in
// the row of its buttons; it says so there if the theme couldn't come.
func (s *shell) tryButton(e addons.Entry) {
	k := &s.lk
	tr := &s.trial
	switch {
	case tr.theme != nil && tr.theme.ID == e.ID:
		return // the bar has it
	case tr.failed[e.ID]:
		ui.Text(k.sentence(locales.MarketplaceTryFailed())).Style(style.FontSize(k.smallSize()), style.TextColor(k.danger))
	}
	label := locales.MarketplaceTryIt()
	if tr.getting == e.ID {
		label = locales.MarketplaceTrying()
	}
	s.button("try-"+e.ID, label, false).Label(locales.MarketplaceTryTitle(e.Name)).Disabled(tr.getting != "").OnClick(func() {
		s.tryTheme(e)
	})
}

// tryTheme downloads e, a theme of the registry, and wears it.
func (s *shell) tryTheme(e addons.Entry) {
	tr := &s.trial
	if tr.getting != "" {
		return
	}
	tr.getting = e.ID
	delete(tr.failed, e.ID)
	s.trialChanged()
	go func() {
		t, err := tryFetch(s, e.ID)
		s.update(func() {
			tr.getting = ""
			if err != nil {
				if tr.failed == nil {
					tr.failed = map[string]bool{}
				}
				tr.failed[e.ID] = true
				s.trialChanged()
				return
			}
			tr.theme, tr.entry = &t, e
			s.trialChanged()
			s.restyle()
		})
	}()
}

// endTrial wears the user's own theme again.
func (s *shell) endTrial() {
	if s.trial.theme == nil {
		return
	}
	s.trial.theme, s.trial.installing = nil, false
	s.trialChanged()
	s.restyle()
}

// installTrial installs the theme tried, and keeps it on: the settings
// choose it, as Use it does.
func (s *shell) installTrial() {
	tr := &s.trial
	if tr.theme == nil || tr.installing {
		return
	}
	tr.installing = true
	s.trialChanged()
	e := tr.entry
	go func() {
		inv, err := tryInstall(s, e.ID)
		s.update(func() {
			tr.installing = false
			if err != nil {
				s.trialChanged()
				s.tell(noticeOf(err))
				return
			}
			if tr.theme == nil || tr.theme.ID != e.ID {
				s.trialChanged()
				return // the user went back meanwhile
			}
			// Installed, the theme is among the user's, and chosen: the look
			// made again shows it as it did.
			s.inv = inv
			s.chooseTheme(e.ID)
			s.tell(notice(locales.MarketplaceInstalled(e.Name)))
		})
	}()
}

// trialBar is the bar of the theme tried, at the top of the window, over the
// pages, between the rail and the side panel, or under a phone's status bar.
// Each theme tried is told to screen readers as it shows, and gives the bar
// the focus.
func (s *shell) trialBar() {
	ui.Show(func() bool { s.trialSig().Get(); return s.trial.theme != nil }, func() {
		k := &s.lk
		tr := &s.trial
		c := ui.Current()
		safe := c.SafeArea()
		ui.Shortcut(0, ui.KeyEscape, s.endTrial)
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
		told := ""
		ui.Row().Key("trial").Style(style.Position(style.Absolute), place, style.Padding(0, 16), style.Justify(style.Center)).PassThrough(true).Children(func() {
			ui.Dynamic(func() {
				s.trialSig().Get()
				if tr.theme == nil {
					return
				}
				name, mine := tr.theme.Name, s.ownThemeName()
				bar := ui.Row().Key("trial-bar").Style(style.MinHeight(pickBar), style.Padding(8), style.PaddingStart(20), style.Gap(8), style.Wrap(true),
					style.Align(style.Center), style.Justify(style.Center), style.Shadow(style.BoxShadow{X: 0, Y: 6, Blur: 20, Spread: -6, Color: style.RGBA(0, 0, 0, 0.3)}),
					style.Shrink(1), style.MinWidth(0)).Label(locales.ThemeTryBar(name))
				wordRole(bar, ui.RoleGroup)
				s.menuFace(bar)
				bar.Style(style.Radius(k.round(pickBar)))
				bar.Children(func() {
					ui.Text(locales.ThemeTryBar(name)).Style(style.FontSize(k.bodySize()), style.SingleLine(true), style.Shrink(1), style.MinWidth(0), style.MarginEnd(8))
					label := locales.MarketplaceInstall()
					if tr.installing {
						label = locales.MarketplaceInstalling()
					}
					install := s.button("trial-install", label, true).Label(locales.MarketplaceInstallTitle(name)).Disabled(tr.installing).OnClick(s.installTrial)
					s.button("trial-back", locales.ThemeTryBack(mine), false).OnClick(s.endTrial)
					if told != tr.theme.ID {
						told = tr.theme.ID
						c.Announce(locales.ThemeTryAnnounce(name, mine))
						s.focusOn(install)
					}
				})
			})
		})
	})
}

// ownThemeName is the name of the theme the settings choose, which the
// window wears again on Back.
func (s *shell) ownThemeName() string {
	if t, ok := s.activeTheme(); ok {
		return t.Name
	}
	return s.set.ActiveTheme(s.lk.systemDark)
}
