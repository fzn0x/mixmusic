package main

// The marketplace's search, filters and sort (#1889): a box that finds a name,
// an author, a tag or words of the description, chips for the dark, the light
// and the installed themes, or the installed plugins, and a sort, newest first
// or by name. Each tab has its own. They stay while the marketplace is open and
// go when it closes, and a link to a card they would hide clears them.

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/locales"
)

// The filters a tab's chips choose, by their place among marketFilters.
const (
	marketAll       = "all"
	marketDark      = "dark"
	marketLight     = "light"
	marketInstalled = "installed"
)

// The sorts, by their place among marketSortLabels.
const (
	marketNewest = iota
	marketByName
)

// marketQuery is what a tab of the marketplace searches for and how it sorts:
// typedAt is when the text last changed, and told what was last told of it.
// had are the add-ons installed while the search was seenFor: under the
// Installed chip, one removed meanwhile keeps its card, so that the focus
// stays on it rather than going on to the next card's remove.
type marketQuery struct {
	text           *ui.Signal[string]
	filter, sort   *ui.Signal[int]
	typedAt        time.Time
	told           string
	shown, entries int
	had            map[string]bool
	seenFor        string
	// clearedFor is the n of the link the search was last cleared for, as it
	// hid that link's card: once, so that the search works after it.
	clearedFor int
}

// installedOr tells whether an add-on is installed, as installed does, or
// was, since the search or the chip last changed.
func (q *marketQuery) installedOr(installed func(id string) bool) func(id string) bool {
	now := q.text.Peek() + "\x00" + strconv.Itoa(q.filter.Peek())
	if q.seenFor != now || q.had == nil {
		q.seenFor, q.had = now, map[string]bool{}
	}
	return func(id string) bool {
		if installed(id) {
			q.had[id] = true
		}
		return q.had[id]
	}
}

// marketFilters are the filters of the chips of kind's tab: a plugin is
// neither dark nor light.
func marketFilters(kind addons.Kind) []string {
	if kind == addons.KindTheme {
		return []string{marketAll, marketDark, marketLight, marketInstalled}
	}
	return []string{marketAll, marketInstalled}
}

// marketFilterLabels are the chips' names, in marketFilters' order.
func marketFilterLabels(kind addons.Kind) []string {
	labels := map[string]string{marketAll: locales.LibraryTagsAll(), marketDark: locales.MarketplaceDark(),
		marketLight: locales.MarketplaceLight(), marketInstalled: locales.MarketplaceShowInstalled()}
	var out []string
	for _, f := range marketFilters(kind) {
		out = append(out, labels[f])
	}
	return out
}

// marketSortLabels are the sorts' names.
func marketSortLabels() []string {
	return []string{locales.LibrarySortNewest(), locales.LibrarySortAToZ()}
}

// marketQueryOf is the search of kind's tab, made at its first use.
func (s *shell) marketQueryOf(kind addons.Kind) *marketQuery {
	if s.marketQueries == nil {
		s.marketQueries = map[addons.Kind]*marketQuery{}
	}
	q := s.marketQueries[kind]
	if q == nil {
		q = &marketQuery{text: ui.NewSignal(""), filter: ui.NewSignal(0), sort: ui.NewSignal(marketNewest)}
		s.marketQueries[kind] = q
	}
	return q
}

// forgetMarketQueries lets go of the tabs' searches, as the marketplace closes.
func (s *shell) forgetMarketQueries() {
	for _, q := range s.marketQueries {
		q.clear()
		q.sort.Set(marketNewest)
		q.told = ""
	}
}

// clear empties the search and chooses all, the sort as it is.
func (q *marketQuery) clear() {
	q.text.Set("")
	q.filter.Set(0)
}

// narrows tells whether the search or the filter hide some of the add-ons.
func (q *marketQuery) narrows() bool {
	return strings.TrimSpace(q.text.Get()) != "" || q.filter.Get() != 0
}

// marketShown are the entries of kind that hold every word of text, in their
// name, author, tags or description, and that filter keeps, in the order of
// sort: the newest first, those of one day in the registry's order and those
// without a day last, or by name. installed tells whether an add-on is.
func marketShown(entries []addons.Entry, kind addons.Kind, text string, filter, sort int, installed func(id string) bool) []addons.Entry {
	words := strings.Fields(fold(text))
	keep := marketAll
	if filters := marketFilters(kind); filter >= 0 && filter < len(filters) {
		keep = filters[filter]
	}
	var out []addons.Entry
	for _, e := range entries {
		hay := fold(strings.Join(append([]string{e.Name, e.Author, e.Description}, e.Tags...), " "))
		if !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(hay, w) }) && marketKeeps(keep, e, installed) {
			out = append(out, e)
		}
	}
	slices.SortStableFunc(out, func(a, b addons.Entry) int {
		if sort == marketByName {
			return strings.Compare(fold(a.Name), fold(b.Name))
		}
		return -strings.Compare(marketDay(a), marketDay(b))
	})
	return out
}

// marketKeeps tells whether the filter keep keeps e.
func marketKeeps(keep string, e addons.Entry, installed func(id string) bool) bool {
	switch keep {
	case marketDark, marketLight:
		return e.Scheme == keep
	case marketInstalled:
		return installed(e.ID)
	}
	return true
}

// marketDay is the day e reached the registry, "" for one it doesn't tell, or
// that doesn't read.
func marketDay(e addons.Entry) string {
	if _, err := time.Parse(time.DateOnly, e.Added); err != nil {
		return ""
	}
	return e.Added
}

// marketControls are the search box and the sort of a Marketplace page, which
// its Clear the search and filters gives the focus to.
type marketControls struct{ box, sort ui.Element }

// marketTools shows the search box, the sort and the chips of kind's tab, and
// keeps the box and the sort in ctl.
func (s *shell) marketTools(kind addons.Kind, q *marketQuery, ctl *marketControls) {
	k := &s.lk
	ui.Column().Key("market-tools-"+string(kind)).Style(style.Gap(12), style.Margin(0, 0, 16)).Children(func() {
		ui.Row().Style(style.Wrap(true), style.Gap(12), style.Align(style.Center)).Children(func() {
			placeholder := locales.MarketplaceSearchThemes()
			if kind == addons.KindPlugin {
				placeholder = locales.MarketplaceSearchPlugins()
			}
			in := s.filterBox("market-search-"+string(kind), placeholder, placeholder, q.text, false, func() { q.text.Set("") })
			ctl.box = in.Element
			in.OnChange(func() { q.typedAt = ui.Current().Now() })
			labels := marketSortLabels()
			label := func() string { return labels[min(max(q.sort.Peek(), 0), len(labels)-1)] }
			chosen := ui.NewSignal(label())
			// The sort forgotten as the Marketplace closed shows as Back
			// brings back the page the router kept, which isn't made again.
			ui.Watch(q.sort.Get, func(int, int) {
				if l := label(); chosen.Peek() != l {
					chosen.Set(l)
				}
			})
			ctl.sort = s.selectOf(chosen, labels).Key("market-sort-" + string(kind)).Style(k.wideField(180)).Label(locales.TrackToolsSortBy()).OnChange(func() {
				if i := slices.Index(labels, chosen.Peek()); i >= 0 {
					q.sort.Set(i)
				}
			})
		})
		s.chips(marketFilterLabels(kind), nil, q.filter)
	})
}

// marketTell tells screen readers how many add-ons show, of how many, once the
// typing pauses for tellAfter, and each time a chip or the sort changes it: or
// that none matches. Called as the cards are made again, it tells nothing
// twice.
func (s *shell) marketTell(kind addons.Kind, q *marketQuery) {
	// A Marketplace the router keeps under the page tells nothing: the one
	// that shows does.
	// Read untracked: following it would make the cards again each time the
	// page hides or shows, which drops a card's focus.
	pg := s.cur
	if !ui.Untrack(pg.showing) {
		return
	}
	c := ui.Current()
	now := strings.TrimSpace(q.text.Peek()) + "\x00" + strconv.Itoa(q.filter.Peek()) + "\x00" + strconv.Itoa(q.shown)
	if q.told == now {
		return
	}
	narrows := strings.TrimSpace(q.text.Peek()) != "" || q.filter.Peek() != 0
	tell := func() {
		// Nor once another tab or page shows.
		if q.told == now || !ui.Untrack(pg.showing) {
			return
		}
		q.told = now
		switch {
		case !narrows:
		case q.shown == 0 && kind == addons.KindPlugin:
			c.Announce(locales.MarketplaceNoPluginMatches())
		case q.shown == 0:
			c.Announce(locales.MarketplaceNoThemeMatches())
		default:
			c.Announce(locales.MarketplaceShown(q.shown, q.entries))
		}
	}
	if wait := tellAfter - c.Now().Sub(q.typedAt); wait > 0 {
		ui.OnCleanup(c.After(wait, tell))
		return
	}
	tell()
}
