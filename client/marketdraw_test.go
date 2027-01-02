package main

import (
	"encoding/json"
	"fmt"
	"image/color"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/internal/settings"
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
	// A colour this version doesn't know keeps the faces and the corners.
	e.Colors = maps.Clone(e.Colors)
	e.Colors["tile-5"] = "#123456"
	if th := entryTheme(e); th.Fonts.Display == "" || th.Radius != "8px" {
		t.Errorf("with a colour of a later version: drawn as %+v", th)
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
	drain(s)
	settle(tt)
	if got := focusedNow(tt); got.Role == ui.RoleGroup {
		t.Errorf("Tab from a card goes to %q, a %v, not into it", got.Name, got.Role)
	}
}

// drawnColours are the colours of the pixels the drawing of a card holds: the
// top 120 DIPs of the card named name, in a window width DIPs wide.
func drawnColours(t *testing.T, tt *ui.Tester, name string, width int) map[color.RGBA]bool {
	t.Helper()
	card, ok := tt.AccessByRole(ui.RoleGroup, name)
	if !ok {
		t.Fatalf("no card %s", name)
	}
	img := tt.Image()
	scale := float32(img.Bounds().Dx()) / float32(width)
	out := map[color.RGBA]bool{}
	for y := card.Bounds.Y + 4; y < card.Bounds.Y+116; y++ {
		for x := card.Bounds.X + 4; x < card.Bounds.X+card.Bounds.W-4; x++ {
			c := img.RGBAAt(int(x*scale), int(y*scale))
			out[c] = true
		}
	}
	return out
}

// TestMarketDrawingColours draws a theme's card in its own colours, its
// ground, tiles and accent, in every layout, in the high contrast form, and
// on a phone. The accent is the layout's, which may make it read on the
// surface.
func TestMarketDrawingColours(t *testing.T) {
	reg := drawnMarket(t)
	// A theme of the test's own, the newest, whose accent is none of its
	// tiles nor its words: whatever the community adds, it shows first, on
	// a phone too, and a drawing without its accent fails.
	subject := reg.Themes[slices.IndexFunc(reg.Themes, func(e addons.Entry) bool { return e.ID == "dracula" })]
	subject.ID, subject.Name, subject.Added = "test-subject", "Test Subject", "2099-01-01"
	subject.Colors = maps.Clone(subject.Colors)
	subject.Colors["accent"] = "#e91e63"
	reg.Themes = append(reg.Themes, subject)
	first := marketShown(reg.Themes, addons.KindTheme, "", 0, marketNewest, func(string) bool { return false })[0]
	if first.ID != subject.ID {
		t.Fatalf("the first card is %s", first.ID)
	}
	base := map[string]color.RGBA{}
	for _, key := range []string{"bg", "tile-1", "tile-2", "tile-3", "tile-4"} {
		c, _ := parseColor(first.Colors[key])
		base[key] = color.RGBA{c.R, c.G, c.B, 255}
	}
	type run struct {
		name     string
		layout   settings.Layout
		contrast settings.Contrast
		phone    bool
	}
	var runs []run
	for _, l := range settings.Layouts {
		runs = append(runs, run{string(l), l, "", false})
	}
	runs = append(runs, run{"high contrast", "", settings.ContrastHigh, false}, run{"a phone", "", "", true})
	for _, r := range runs {
		t.Run(r.name, func(t *testing.T) {
			w, h := 1100, 900
			if r.phone {
				asDevice(t, "android", 390, 900)
				w = 390
			}
			s := newTestShell(t)
			s.setPref(func(st *settings.Settings) {
				if r.layout != "" {
					st.Layout = r.layout
				}
				if r.contrast != "" {
					st.Contrast = r.contrast
				}
			})
			s.loads["registry"] = &loaded[addons.Registry]{done: true, answers: 1, value: reg}
			want := maps.Clone(base)
			a := s.entryLook(entryTheme(first)).accent
			want["accent"] = color.RGBA{a.R, a.G, a.B, 255}
			tt := testerOf(t, s, w, h)
			show(s, tt, "/marketplace/themes")
			got := drawnColours(t, tt, first.Name, w)
			if dir := os.Getenv("MIXMUSIC_RENDER"); dir != "" {
				renderTo(t, s, tt, dir, "drawing-"+r.name)
			}
			for key, c := range want {
				if !got[c] {
					t.Errorf("%s's %s, %v, isn't drawn", first.Name, key, c)
				}
			}
		})
	}
}

// TestEntryLookByValue makes a theme's look once for what it tells: the same
// entry read twice, whose lyrics' part holds pointers, is one look; one whose
// lyrics changed, or drawn in another layout, is another.
func TestEntryLookByValue(t *testing.T) {
	reg := drawnMarket(t)
	i := slices.IndexFunc(reg.Themes, func(e addons.Entry) bool { return e.Lyrics != nil && e.Lyrics.Shade != nil })
	if i < 0 {
		t.Fatal("no theme of the registry sets its lyrics' shade")
	}
	data, err := json.Marshal(reg.Themes[i])
	if err != nil {
		t.Fatal(err)
	}
	var a, b addons.Entry
	if json.Unmarshal(data, &a) != nil || json.Unmarshal(data, &b) != nil {
		t.Fatal("can't read it back")
	}
	if entryTheme(a).Lyrics == nil {
		t.Fatalf("%s's lyrics aren't drawn", a.ID)
	}
	s := newTestShell(t)
	s.set.Layout = settings.LayoutTiles
	look := s.entryLook(entryTheme(a))
	if s.entryLook(entryTheme(b)) != look {
		t.Errorf("%s, read twice, is made twice", a.ID)
	}
	*b.Lyrics.Shade = *a.Lyrics.Shade/2 + 0.1
	if s.entryLook(entryTheme(b)) == look {
		t.Errorf("%s with other lyrics is drawn as before", a.ID)
	}
	// In another layout, whose accent reads on its surface as that layout
	// has it.
	subject := reg.Themes[slices.IndexFunc(reg.Themes, func(e addons.Entry) bool { return e.ID == "dracula" })]
	subject.Colors = maps.Clone(subject.Colors)
	subject.Colors["accent"] = "#e91e63"
	tiles := s.entryLook(entryTheme(subject))
	s.set.Layout = settings.LayoutGlass
	glass := s.entryLook(entryTheme(subject))
	if glass == tiles || glass.accent == tiles.accent {
		t.Errorf("the glass layout draws %v, as tiles does %v", glass.accent, tiles.accent)
	}
}

// TestMarketCardStates reads a theme's card as installed, with an update, or
// in use, with an update too.
func TestMarketCardStates(t *testing.T) {
	s := newTestShell(t)
	reg := drawnMarket(t)
	s.loads["registry"] = &loaded[addons.Registry]{done: true, answers: 1, value: reg}
	i := slices.IndexFunc(reg.Themes, func(e addons.Entry) bool { return e.ID == "dracula" })
	e := reg.Themes[i]
	tt := testerOf(t, s, 1100, 900)
	read := func() string {
		t.Helper()
		show(s, tt, "/library")
		show(s, tt, "/marketplace/themes")
		a, _ := tt.AccessByRole(ui.RoleGroup, "Dracula")
		return a.Description
	}
	for _, c := range []struct {
		name, state string
		do          func()
	}{
		{"not installed", marketNotInstalled, func() {}},
		{"an older version installed", marketOutdated, func() {
			old := e
			old.Version = "0.9.0"
			installTheme(t, s, old)
		}},
		{"installed", marketInstalledNow, func() { installTheme(t, s, e) }},
		{"worn", marketWorn, func() { wear(s, e.ID, nil) }},
		// In use, with an update, which its Update button tells of.
		{"worn, with an update", marketWorn, func() {
			old := e
			old.Version = "0.9.0"
			installTheme(t, s, old) // which reads the settings again
			wear(s, e.ID, nil)
		}},
	} {
		c.do()
		if got, want := read(), marketAbout(e, c.state); !strings.HasPrefix(got, want+"\n") {
			t.Errorf("%s: read as %q, want %q first", c.name, got, want)
		}
	}
}

// TestMarketCardsArrowsRightToLeft swaps Left and Right in a language read
// right to left, and leaves the arrows to a card's buttons.
func TestMarketCardsArrowsRightToLeft(t *testing.T) {
	s := newTestShell(t)
	reg := drawnMarket(t)
	s.loads["registry"] = &loaded[addons.Registry]{done: true, answers: 1, value: reg}
	tt := testerOf(t, s, 1100, 900)
	tt.SetDirection(ui.RightToLeft)
	show(s, tt, "/marketplace/themes")
	names := entryNames(marketShown(reg.Themes, addons.KindTheme, "", 0, marketNewest, func(string) bool { return false }))
	if err := tt.Focus(names[0]); err != nil {
		t.Fatal(err)
	}
	pressKey(s, tt, 0, ui.KeyLeft)
	settle(tt)
	if got := focusedNow(tt).Name; got != names[1] {
		t.Errorf("Left, right to left, went to %q, want %s", got, names[1])
	}
	pressKey(s, tt, 0, ui.KeyTab)
	drain(s)
	settle(tt)
	// Its first control: the link to what it's based on, or a button.
	button := focusedNow(tt)
	if button.Role == ui.RoleGroup {
		t.Fatalf("Tab went to %q, a %v, not into the card", button.Name, button.Role)
	}
	pressKey(s, tt, 0, ui.KeyRight)
	settle(tt)
	if got := focusedNow(tt); got.Name != button.Name || got.Bounds != button.Bounds {
		t.Errorf("an arrow on a card's control moved the focus to %q", got.Name)
	}
}
