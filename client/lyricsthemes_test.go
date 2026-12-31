package main

import (
	"encoding/json"
	"image/color"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

// installLyricsTheme installs a theme of id and name, as the Mix theme
// colours it, whose theme.json has part, as JSON, for its lyrics, and has the
// window read it.
func installLyricsTheme(t *testing.T, s *shell, id, name, part string) {
	t.Helper()
	var mix addons.Theme
	for _, th := range s.inv.Themes {
		if th.ID == "mix" {
			mix = th
		}
	}
	if mix.ID == "" {
		t.Fatal("no Mix theme")
	}
	mix.ID, mix.Name, mix.Builtin, mix.Files, mix.Preview = id, name, false, nil, ""
	data, err := json.Marshal(mix)
	if err != nil {
		t.Fatal(err)
	}
	var manifest map[string]json.RawMessage
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	delete(manifest, "builtin")
	manifest["lyrics"] = json.RawMessage(part)
	if data, err = json.Marshal(manifest); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(s.svc.System.Info().DataDir, "addons", "themes", id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "theme.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	s.svc.Addons.Reload()
	s.refresh()
}

// TestThemeLyricStyle makes a theme's style of the lyrics: Spotlight, but for
// what the part sets, in its bounds, a colour too dark to read left out, and
// the ground as dark as the colours sung need, at least, on a white cover.
func TestThemeLyricStyle(t *testing.T) {
	if got := lyricStyles[0].scrim; got != float32(addons.DefaultLyricsGround) {
		t.Errorf("Spotlight's ground is %v, and a theme's part takes %v", got, addons.DefaultLyricsGround)
	}
	num := func(v float64) *float64 { return &v }
	th := addons.Theme{ID: "lit", Name: "Lit", Author: "A", Lyrics: &addons.Lyrics{
		Weight: 1000, Size: 0.5, LineHeight: 1.3, Sung: "#202020", Unsung: "#ffffff55",
		Singers: &addons.Singers{First: "#ffd400", Second: "#7fdbff"},
		Fade:    num(0.5), Blur: num(40), Glow: num(0), Cover: num(24), Ground: num(0.6),
	}}
	st := themeLyricStyle(th)
	spot := lyricStyles[0]
	if st.id != settings.ThemeLyricStyle("lit") || st.title() != "Lit" || st.description() != "A" || st.theme != "lit" {
		t.Errorf("the style is %q, named %q, %q, of %q", st.id, st.title(), st.description(), st.theme)
	}
	if st.weight != 900 || st.size != float32(addons.LyricsSize.Min) || st.leading != 1.3 || st.dim != 0.5 ||
		st.blur != float32(addons.LyricsBlur.Max) || st.glow != 0 || st.cover != 24 || st.family != spot.family || st.later != spot.later {
		t.Errorf("the style is %+v", st)
	}
	// #202020 reads on no ground: the words sung are the stage's.
	if st.ink.IsSet() || st.sung(noVoice) != stageInk || st.sung(firstVoice) == stageInk || st.sung(bothVoices) != stageInk {
		t.Errorf("the inks sung are %v, %v, %v", st.sung(noVoice), st.sung(firstVoice), st.sung(bothVoices))
	}
	if st.laterInk(firstVoice) != st.unsung || st.restInk(secondVoice) != st.unsung {
		t.Errorf("the words to come are %v, the lines away %v", st.laterInk(firstVoice), st.restInk(secondVoice))
	}
	for _, ink := range []color.NRGBA{nrgba(st.sung(firstVoice)), nrgba(st.sung(secondVoice)), nrgba(stageInk), nrgba(stageDim)} {
		if !addons.Reads(ink, float64(st.scrim)) {
			t.Errorf("%v doesn't read on a ground of %v", ink, st.scrim)
		}
	}
	if st.scrim <= 0.6 {
		t.Errorf("the ground stays %v for yellow", st.scrim)
	}
	// The high contrast form has the stage's inks.
	if strong := st.in(true); strong.sung(firstVoice) != stageInk || strong.laterInk(noVoice) != stageInk.Alpha(strong.later) || strong.restInk(firstVoice) != stageInk {
		t.Errorf("more contrast: %v, %v, %v", strong.sung(firstVoice), strong.laterInk(noVoice), strong.restInk(firstVoice))
	}
	// Without the part's colours, a style's inks are the stage's.
	if spot.sung(firstVoice) != stageInk || spot.laterInk(noVoice) != stageInk.Alpha(spot.later) || spot.restInk(noVoice) != stageInk {
		t.Errorf("Spotlight's inks are %v, %v, %v", spot.sung(firstVoice), spot.laterInk(noVoice), spot.restInk(noVoice))
	}
}

// TestDuetVoice tells a duet's voices apart as their sides are.
func TestDuetVoice(t *testing.T) {
	ly := lyrics.Lyrics{Singers: []lyrics.Singer{{ID: "v1", Kind: "person"}, {ID: "v1000", Kind: "group"}, {ID: "v2", Kind: "person"}, {ID: "v3"}}}
	for id, want := range map[string]int{"v1": firstVoice, "v2": secondVoice, "v3": firstVoice, "v1000": bothVoices, "": noVoice, "v9": noVoice} {
		if got := duetVoice(ly, id); got != want {
			t.Errorf("%q sings in voice %d, not %d", id, got, want)
		}
	}
	if got := duetVoice(lyrics.Lyrics{Singers: ly.Singers[:1]}, "v1"); got != noVoice {
		t.Errorf("one singer sings in voice %d", got)
	}
	// Only where Settings sets a duet's singers apart.
	s := newTestShell(t)
	for _, apart := range []bool{true, false} {
		s.setPref(func(st *settings.Settings) { st.LyricsDuets = apart })
		want := noVoice
		if apart {
			want = secondVoice
		}
		if got := s.lineVoice(ly, lyrics.Line{Text: "la", Singer: "v2"}); got != want {
			t.Errorf("singers apart %v: the second sings in voice %d", apart, got)
		}
	}
}

// TestThemeLyricStyleChosen lists a theme's style in Settings under its name
// once it is installed, without choosing it, shows the lyrics in it once the
// listener does, in its inks, and in Spotlight once the theme goes, which the
// setting keeps for it to come back.
func TestThemeLyricStyleChosen(t *testing.T) {
	s, tt := stageOn(t, stageSong, 15200*time.Millisecond, false)
	was := s.set.LyricsStyle
	installLyricsTheme(t, s, "sunlit", "Sunlit Words", `{"sung": "#ffd400", "ground": 0.8}`)
	if s.set.LyricsStyle != was {
		t.Errorf("installing the theme chose its style, %q", s.set.LyricsStyle)
	}
	id := settings.ThemeLyricStyle("sunlit")
	styles := s.lk.lyricStyles()
	if n := len(styles); n != len(lyricStyles)+1 || styles[n-1].id != id {
		t.Fatalf("the styles are %d, the last %q", n, styles[n-1].id)
	}
	if got := lyricStyleChoices(styles)[len(styles)-1].title; got != "Sunlit Words" {
		t.Errorf("Settings call it %q", got)
	}
	found := false
	for _, c := range s.lyricStyleCommands() {
		found = found || c.id == "lyrics.style."+string(id)
	}
	if !found {
		t.Error("the command palette has no command for the theme's style")
	}

	// As Settings chooses it.
	s.set.LyricsStyle = id
	s.save()
	drain(s)
	tt.Frame()
	tt.Advance(time.Second)
	s.p.Time(15200*time.Millisecond, 200*time.Second)
	drain(s)
	tt.Frame()
	if got := s.lk.lyricStyle(s.set.LyricsStyle); got.theme != "sunlit" || got.scrim != 0.8 {
		t.Fatalf("the stage's style is %q, its ground %v", got.id, got.scrim)
	}
	// The words sung are the theme's yellow: much more red than blue.
	r, ok := tt.Find("Slow wind over the pier")
	if !ok {
		t.Fatalf("the stage doesn't show the line sung: %q", tt.Texts())
	}
	img := tt.Image()
	best := color.RGBA{}
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+min(r.W, 120)); x++ {
			if c := img.RGBAAt(x, y); c.R > best.R {
				best = c
			}
		}
	}
	if best.R < 200 || int(best.B) > int(best.R)/2 {
		t.Errorf("the words sung are %v, not the theme's yellow", best)
	}

	// The theme goes: the lyrics are in Spotlight, and the setting stays.
	if err := os.RemoveAll(filepath.Join(s.svc.System.Info().DataDir, "addons", "themes", "sunlit")); err != nil {
		t.Fatal(err)
	}
	s.svc.Addons.Reload()
	s.refresh()
	drain(s)
	tt.Frame()
	if got := s.lk.lyricStyle(s.set.LyricsStyle); got.id != lyricStyles[0].id || s.set.LyricsStyle != id {
		t.Errorf("without the theme, the stage's style is %q, and the setting %q", got.id, s.set.LyricsStyle)
	}
}
