package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/locales"
)

// searchedMarket is a registry of themes to search, filter and sort.
func searchedMarket() addons.Registry {
	return addons.Registry{Version: 2, Themes: []addons.Entry{
		{ID: "night-owl", Name: "Night Owl", Version: "1.0.0", Author: "Rosa", Description: "Deep blues for late hours.", Scheme: "dark", Added: "2026-11-02", Facts: addons.Facts{Tags: []string{"cool"}}},
		{ID: "paper", Name: "Paper", Version: "1.0.0", Author: "Ana", Description: "Ink on white.", Scheme: "light", Added: "2026-12-20", Facts: addons.Facts{Tags: []string{"minimal"}}},
		{ID: "cafe", Name: "Café", Version: "1.0.0", Author: "Rosa", Description: "Warm browns.", Scheme: "dark", Added: "2026-11-02", Facts: addons.Facts{Tags: []string{"warm"}}},
		{ID: "old", Name: "Aged", Version: "1.0.0", Author: "Bo", Description: "Before the registry told days.", Scheme: "light"},
	}}
}

// entryNames are the names of entries, in their order.
func entryNames(entries []addons.Entry) []string {
	var out []string
	for _, e := range entries {
		out = append(out, e.Name)
	}
	return out
}

// TestMarketShown keeps the add-ons that hold every word searched, in their
// name, author, tags or description, whatever their case and accents, of the
// filter chosen, in the order of the sort: newest first, one day's in the
// registry's order and those without a day last, or by name.
func TestMarketShown(t *testing.T) {
	entries := searchedMarket().Themes
	installed := func(id string) bool { return id == "paper" }
	for _, c := range []struct {
		name         string
		text         string
		filter, sort int
		want         []string
	}{
		{"all, newest first", "", 0, marketNewest, []string{"Paper", "Night Owl", "Café", "Aged"}},
		{"all, by name", "", 0, marketByName, []string{"Aged", "Café", "Night Owl", "Paper"}},
		{"an author", "rosa", 0, marketNewest, []string{"Night Owl", "Café"}},
		{"a tag", "MINIMAL", 0, marketNewest, []string{"Paper"}},
		{"words of the description, each", "late blues", 0, marketNewest, []string{"Night Owl"}},
		{"without its accent", "cafe", 0, marketNewest, []string{"Café"}},
		{"with it", "café", 0, marketNewest, []string{"Café"}},
		{"a word in none", "rosa white", 0, marketNewest, nil},
		{"dark", "", 1, marketByName, []string{"Café", "Night Owl"}},
		{"light", "", 2, marketNewest, []string{"Paper", "Aged"}},
		{"installed", "", 3, marketNewest, []string{"Paper"}},
		{"dark and searched", "owl", 1, marketNewest, []string{"Night Owl"}},
	} {
		if got := entryNames(marketShown(entries, addons.KindTheme, c.text, c.filter, c.sort, installed)); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	plugins := []addons.Entry{{ID: "timer", Name: "Timer"}, {ID: "lights", Name: "Lights"}}
	if got := entryNames(marketShown(plugins, addons.KindPlugin, "", 1, marketNewest, func(id string) bool { return id == "lights" })); !slices.Equal(got, []string{"Lights"}) {
		t.Errorf("the plugins' second chip, installed: %q", got)
	}
}

// shownCards are the names of the themes of searchedMarket the page shows.
func shownCards(tt *ui.Tester) []string {
	var out []string
	for _, n := range []string{"Night Owl", "Paper", "Café", "Aged"} {
		// As the layout writes names: in lower case in Blend.
		if slices.ContainsFunc(tt.Texts(), func(text string) bool { return strings.EqualFold(text, n) }) {
			out = append(out, n)
		}
	}
	return out
}

// TestMarketplaceSearches searches, filters and sorts the themes on the page,
// says so, says when nothing matches and clears it, and forgets it all once
// the marketplace closes; a link to a card that the search hides shows it.
func TestMarketplaceSearches(t *testing.T) {
	for _, c := range []struct {
		name, system string
		w, h         int
	}{
		{"a computer", "", 1100, 900},
		{"a phone", "android", 400, 900},
	} {
		t.Run(c.name, func(t *testing.T) {
			if c.system != "" {
				asDevice(t, c.system, c.w, c.h)
			}
			s := newTestShell(t)
			s.loads["registry"] = &loaded[addons.Registry]{done: true, answers: 1, value: searchedMarket()}
			tt := testerOf(t, s, c.w, c.h)
			show(s, tt, "/marketplace/themes")
			if got := shownCards(tt); len(got) != 4 {
				t.Fatalf("the cards at first: %q; %q", got, tt.Texts())
			}
			if err := tt.Click(locales.MarketplaceSearchThemes()); err != nil {
				t.Fatalf("no search box: %v; %q", err, tt.Texts())
			}
			typeInto(t, s, tt, "rosa")
			settle(tt)
			if got := shownCards(tt); !slices.Equal(got, []string{"Night Owl", "Café"}) {
				t.Errorf("searched for rosa: %q", got)
			}
			if !slices.Contains(tt.Texts(), locales.MarketplaceShown(2, 4)) {
				t.Errorf("no count of what shows: %q", tt.Texts())
			}
			// The box keeps the focus as the cards change.
			if got := focusedNow(tt); got.Name != locales.MarketplaceSearchThemes() {
				t.Errorf("the focus went to %q", got.Name)
			}
			if err := tt.Click(locales.MarketplaceLight()); err != nil {
				t.Fatal(err)
			}
			drain(s)
			settle(tt)
			if got := shownCards(tt); len(got) != 0 || !slices.Contains(tt.Texts(), locales.MarketplaceNoThemeMatches()) {
				t.Errorf("rosa's light themes, which are none: %q", tt.Texts())
			}
			pressButton(t, s, tt, locales.MarketplaceClearSearch())
			settle(tt)
			if got := shownCards(tt); len(got) != 4 || slices.Contains(tt.Texts(), locales.MarketplaceShown(4, 4)) {
				t.Errorf("cleared: %q", tt.Texts())
			}

			// A link to a card the search hides.
			if err := tt.Click(locales.MarketplaceSearchThemes()); err != nil {
				t.Fatal(err)
			}
			typeInto(t, s, tt, "paper")
			settle(tt)
			opens(s, tt, "/marketplace/themes?theme=cafe")
			drain(s)
			settle(tt)
			if got := shownCards(tt); !slices.Contains(got, "Café") {
				t.Errorf("the link's card is hidden: %q", got)
			}

			// Gone with the marketplace.
			typeInto(t, s, tt, "zzz")
			show(s, tt, "/library")
			show(s, tt, "/marketplace/themes")
			if got := shownCards(tt); len(got) != 4 {
				t.Errorf("back in the marketplace: %q", got)
			}
		})
	}
}
