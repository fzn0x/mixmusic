package main

// A mixmusic:// link opens the marketplace at one theme or plugin (#1624), as
// one shared or on a web page: mixmusic://marketplace/themes?theme=<id> and
// mixmusic://marketplace/plugins?plugin=<id>. Its card comes into view with the
// keyboard's focus, which screen readers read, and an edge in the accent
// colour. A link installs nothing: the user does, on the card.

import (
	"net/url"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/locales"
)

// marketLink is the add-on a link opened the marketplace at, none for the zero
// value: n tells a link from those before it, as one opened twice.
type marketLink struct {
	kind addons.Kind
	id   string
	n    int
}

// marketFind is how far the marketplace is with the last link: shown is the n
// of the one it came to the card of, or told that there's none, asked that of
// the one it asked the registry again for, of what it asked, which a change of
// account replaces, and had how often that had answered by then.
type marketFind struct {
	shown, asked, had int
	of                *loaded[addons.Registry]
}

// marketLinkOf returns the add-on that target, a page a link asks for, opens
// the marketplace at, if it names one.
func marketLinkOf(target string) (marketLink, bool) {
	u, err := url.Parse(target)
	if err != nil {
		return marketLink{}, false
	}
	l := marketLink{}
	switch u.Path {
	case "/marketplace/themes":
		l = marketLink{kind: addons.KindTheme, id: u.Query().Get("theme")}
	case "/marketplace/plugins":
		l = marketLink{kind: addons.KindPlugin, id: u.Query().Get("plugin")}
	}
	return l, l.id != ""
}

// openMarketAt opens the marketplace at the card of l. What covers the pages
// closes as another shows, but the marketplace may be there, under it, and the
// command palette, which stays over any page, holds the focus.
func (s *shell) openMarketAt(l marketLink) {
	at := s.marketAt()
	l.n = at.Peek().n + 1
	at.Set(l)
	path := "/marketplace/themes"
	if l.kind == addons.KindPlugin {
		path = "/marketplace/plugins"
	}
	s.phone.sheetSig().Set(false)
	s.closeFullPlayer()
	s.stageOpen().Set(false)
	s.paletteOpen.Set(false)
	s.navigate(path)
}

// marketAt is the add-on the last link opened the marketplace at, until the
// user leaves it.
func (s *shell) marketAt() *ui.Signal[marketLink] {
	if s.marketSig == nil {
		s.marketSig = ui.NewSignal(marketLink{})
	}
	return s.marketSig
}

// leaveMarket forgets the link the marketplace was opened at as the user goes to
// path, another page: coming back shows the marketplace as ever.
func (s *shell) leaveMarket(path string) {
	if at := s.marketAt(); path != "/marketplace" && !strings.HasPrefix(path, "/marketplace/") {
		at.Set(marketLink{n: at.Peek().n})
		s.forgetMarketQueries()
	}
}

// marketMisses tells that reg, the registry, has no add-on that l, the link the
// marketplace was opened at, names. The one kept may be of before the add-on
// was in it: the registry is asked itself first, and nothing is told until it
// answers.
func (s *shell) marketMisses(reg *loaded[addons.Registry], l marketLink) {
	f := &s.marketFind
	switch {
	case f.shown == l.n:
	case f.asked != l.n || f.of != reg:
		f.asked, f.of, f.had = l.n, reg, reg.answers
		ui.Current().Post(func() {
			if reg, ok := s.loads["registry"].(refresher); ok && reg.refresh() {
				s.refreshTold = false // of the refresh before (refreshFailed)
				s.loadsChanged()
			}
		})
	case reg.answers > f.had:
		f.shown = l.n
		missing := locales.MarketplaceNoTheme()
		if l.kind == addons.KindPlugin {
			missing = locales.MarketplaceNoPlugin()
		}
		ui.Current().Post(func() { s.tell(notice(missing)) })
	}
}

// marketComesTo brings card, of the add-on that l, the link the marketplace was
// opened at, names, into view with the keyboard's focus, once.
func (s *shell) marketComesTo(card ui.Element, l marketLink) {
	ui.Current().Post(func() {
		if card.Valid() && s.marketFind.shown != l.n {
			s.marketFind.shown = l.n
			s.focusOn(card)
		}
	})
}
