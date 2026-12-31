package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/locales"
)

// drawnMarket is the registry of community/registry-2.json, whose themes tell
// their faces, corners and facts, and Dracula what it is based on.
func drawnMarket(t *testing.T) addons.Registry {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "community", "registry-2.json"))
	if err != nil {
		t.Fatal(err)
	}
	var reg addons.Registry
	if err := json.Unmarshal(data, &reg); err != nil {
		t.Fatal(err)
	}
	return reg
}

// TestEntryTheme draws a registry's theme with the faces, corners and lyrics
// it tells, and leaves out those MixMusic's reader refuses, which a registry
// that isn't MixMusic's may write.
func TestEntryTheme(t *testing.T) {
	reg := drawnMarket(t)
	e := reg.Themes[slices.IndexFunc(reg.Themes, func(e addons.Entry) bool { return e.ID == "dracula" })]
	shade := 0.8
	e.Lyrics = &addons.Lyrics{Weight: 500, Shade: &shade}
	th := entryTheme(e)
	if th.Fonts.Display == "" || th.Radius != "8px" || th.Lyrics == nil || th.Lyrics.Weight != 500 || th.Colors["bg"] != "#282a36" {
		t.Errorf("Dracula drawn as %+v", th)
	}
	e.Fonts = &addons.Fonts{Body: "x; color: red"}
	e.Radius = "8px; y"
	e.Lyrics = &addons.Lyrics{Weight: 50}
	if th := entryTheme(e); th.Fonts != (addons.Fonts{}) || th.Radius != "" || th.Lyrics != nil || th.Colors["bg"] != "#282a36" {
		t.Errorf("a registry's faces, corners and lyrics MixMusic refuses: drawn as %+v", th)
	}
}

// TestMarketCardsDrawn draws each theme's card as a player in its own look,
// read as one, its licence and what it's based on with links; a theme with a
// picture keeps it.
func TestMarketCardsDrawn(t *testing.T) {
	s := newTestShell(t)
	reg := drawnMarket(t)
	s.loads["registry"] = &loaded[addons.Registry]{done: true, answers: 1, value: reg}
	tt := testerOf(t, s, 1100, 1400)
	show(s, tt, "/marketplace/themes")
	cards := map[string]ui.AccessInfo{}
	for _, e := range reg.Themes {
		if a, ok := tt.AccessByRole(ui.RoleGroup, e.Name); ok {
			cards[e.Name] = a
		}
	}
	if len(cards) != len(reg.Themes) {
		t.Fatalf("theme cards read as one: %d of %d", len(cards), len(reg.Themes))
	}
	if got, want := cards["Dracula"].Description, locales.MarketplaceCardAbout("dark", "abuamar142", "no"); !strings.HasPrefix(got, want+"\n") {
		t.Errorf("Dracula's card is read as %q, want %q", got, want)
	}
	if got, want := cards["Paper Mint"].Description, locales.MarketplaceCardAbout("light", "MixMusic community", "no"); !strings.HasPrefix(got, want+"\n") {
		t.Errorf("Paper Mint's card is read as %q, want %q", got, want)
	}
	texts := tt.Texts()
	if !slices.Contains(texts, locales.MarketplaceLicense("MIT OR GPL-3.0-only")) {
		t.Errorf("no licence: %q", texts)
	}
	if _, ok := tt.AccessByRole(ui.RoleLink, "Dracula"); !ok {
		t.Errorf("no link to what Dracula is based on: %q", texts)
	}
	if dir := os.Getenv("MIXMUSIC_RENDER"); dir != "" {
		renderTo(t, s, tt, dir, "marketplace-cards")
	}
}

// TestMarketCardsArrows moves the focus between the cards with the arrows,
// Home and End, and Tab into a card's buttons.
func TestMarketCardsArrows(t *testing.T) {
	s := newTestShell(t)
	reg := drawnMarket(t)
	s.loads["registry"] = &loaded[addons.Registry]{done: true, answers: 1, value: reg}
	tt := testerOf(t, s, 1100, 900)
	show(s, tt, "/marketplace/themes")
	names := entryNames(marketShown(reg.Themes, addons.KindTheme, "", 0, marketNewest, func(string) bool { return false }))
	if err := tt.Focus(names[0]); err != nil {
		t.Fatalf("the first card, %s: %v", names[0], err)
	}
	at := func(want string, how string) {
		t.Helper()
		if got := focusedNow(tt); got.Name != want || got.Role != ui.RoleGroup {
			t.Errorf("%s: the focus is on %q, a %v, want %s's card", how, got.Name, got.Role, want)
		}
	}
	for _, step := range []struct {
		key  ui.Key
		want string
	}{
		{ui.KeyRight, names[1]}, {ui.KeyDown, names[2]}, {ui.KeyLeft, names[1]}, {ui.KeyUp, names[0]},
		{ui.KeyUp, names[0]}, {ui.KeyEnd, names[len(names)-1]}, {ui.KeyRight, names[len(names)-1]}, {ui.KeyHome, names[0]},
	} {
		pressKey(s, tt, 0, step.key)
		drain(s)
		settle(tt)
		at(step.want, fmt.Sprintf("key %d", step.key))
	}
	pressKey(s, tt, 0, ui.KeyTab)
	if got := focusedNow(tt); got.Role != ui.RoleButton {
		t.Errorf("Tab from a card goes to %q, a %v, not its button", got.Name, got.Role)
	}
}
