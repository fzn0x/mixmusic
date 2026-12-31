package main

import (
	"encoding/json"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/internal/ripple"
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
	if got := lyricStyles[0].scrim; got != float32(addons.DefaultLyricsShade) {
		t.Errorf("Spotlight's ground is %v, and a theme's part takes %v", got, addons.DefaultLyricsShade)
	}
	num := func(v float64) *float64 { return &v }
	th := addons.Theme{ID: "lit", Name: "Lit", Author: "A", Lyrics: &addons.Lyrics{
		Weight: 1000, Size: 0.5, LineHeight: 1.3, Sung: "#202020", Unsung: "#ffffff55",
		Singers: &addons.Singers{First: "#ffd400", Second: "#7fdbff"},
		Fade:    num(0.5), Blur: num(40), Glow: num(0), Cover: num(24), Shade: num(0.6),
	}}
	st := themeLyricStyle(th)
	spot := lyricStyles[0]
	if st.id != settings.ThemeLyricStyle("lit") || st.title() != "Lit" || st.description() != themeBy(th) || st.theme != "lit" {
		t.Errorf("the style is %q, named %q, %q, of %q", st.id, st.title(), st.description(), st.theme)
	}
	if st.weight != 900 || st.size != float32(addons.LyricsSize.Min) || st.leading != 1.3 || st.dim != 0.5 ||
		st.blur != float32(addons.LyricsBlur.Max) || st.glow != 0 || st.cover != 24 || st.family != spot.family {
		t.Errorf("the style is %+v", st)
	}
	// #202020 reads on no ground: the words sung are the stage's.
	if st.ink.IsSet() || st.sung(noVoice) != stageInk || st.sung(firstVoice) == stageInk || st.sung(bothVoices) != stageInk {
		t.Errorf("the inks sung are %v, %v, %v", st.sung(noVoice), st.sung(firstVoice), st.sung(bothVoices))
	}
	// The words to come are as faint as the next line: the unsung ink at the
	// fade of the line next to the one sung.
	if next, _ := ripple.Depth(1); st.later != st.dim*next {
		t.Errorf("the words to come are %v as strong, the next line %v", st.later, st.dim*next)
	}
	if st.laterInk(firstVoice) != st.unsung.Alpha(st.later) || st.restInk(secondVoice) != st.unsung {
		t.Errorf("the words to come are %v, the lines away %v", st.laterInk(firstVoice), st.restInk(secondVoice))
	}
	for _, ink := range []color.NRGBA{nrgba(st.sung(firstVoice)), nrgba(st.sung(secondVoice)), nrgba(stageInk), nrgba(stageDim)} {
		if !addons.Reads(ink, float64(st.scrim)) {
			t.Errorf("%v doesn't read on a ground of %v", ink, st.scrim)
		}
	}
	if st.scrim <= 0.62 {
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
	installLyricsTheme(t, s, "sunlit", "Sunlit Words", `{"sung": "#ffd400", "shade": 0.8}`)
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
	if best := brightestIn(t, tt, "Slow wind over the pier"); best.R < 200 || int(best.B) > int(best.R)/2 {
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
	tt.Advance(time.Second)
	if c := brightestIn(t, tt, "Slow wind over the pier"); c.R < 200 || int(c.R)-int(c.B) > 20 {
		t.Errorf("without the theme, the words sung are %v, not white", c)
	}
}

// brightestIn is the reddest pixel of the start of text, as the stage shows it.
func brightestIn(t *testing.T, tt *ui.Tester, text string) color.RGBA {
	t.Helper()
	r, ok := tt.Find(text)
	if !ok {
		t.Fatalf("the stage doesn't show %q: %q", text, tt.Texts())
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
	return best
}

// pressChoice presses the choice named name, a radio of Settings in the group
// of seen, another choice of it, which comes before: the first such radio
// past seen, as the theme's card, before, has its name too. The page scrolls,
// up or down, until it shows in the upper part of the window, clear of the
// player bar, as reveal has a row.
func pressChoice(t *testing.T, s *shell, tt *ui.Tester, seen, name string) {
	t.Helper()
	b := tt.Image().Bounds()
	w, h := float32(b.Dx()), float32(b.Dy())
	var a ui.AccessInfo
	for range 200 {
		from, ok := tt.AccessByRole(ui.RoleRadio, seen)
		if !ok {
			t.Fatalf("no choice %q: %q", seen, tt.Texts())
		}
		a = ui.AccessInfo{}
		for _, x := range tt.AccessAll() {
			if x.Role == ui.RoleRadio && x.Name == name && x.Bounds.Y >= from.Bounds.Y && (a.Name == "" || x.Bounds.Y < a.Bounds.Y) {
				a = x
			}
		}
		if a.Name == "" {
			t.Fatalf("no choice %q past %q", name, seen)
		}
		if a.Bounds.Y >= 0 && a.Bounds.Y+a.Bounds.H <= 0.6*h {
			break
		}
		step := float32(revealStep)
		if a.Bounds.Y < 0 {
			step = -step
		}
		tt.Scroll(pt(w/2, h/2), 0, step)
	}
	if a.Bounds.Y < 0 || a.Bounds.Y+a.Bounds.H > h {
		t.Fatalf("the choice %q doesn't come into view: %+v", name, a.Bounds)
	}
	at := pt(a.Bounds.X+a.Bounds.W/2, a.Bounds.Y+a.Bounds.H/2)
	tt.Press(at, 0)
	tt.Release(at)
	drain(s)
	tt.Frame()
}

// TestThemeLyricStyleSettings chooses a theme's style in Settings and in the
// command palette, keeps it, and, once its theme went, chooses Spotlight with
// a press on it, which the theme installed again doesn't change.
func TestThemeLyricStyleSettings(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	installLyricsTheme(t, s, "sunlit", "Sunlit Words", `{"sung": "#ffd400"}`)
	id := settings.ThemeLyricStyle("sunlit")
	show(s, tt, "/settings/appearance")
	// The tests wear Tiles, whose own words are lowercase: not a theme's name.
	pressChoice(t, s, tt, s.lk.words("Glow"), "Sunlit Words")
	if got := s.set.LyricsStyle; got != id {
		t.Errorf("choosing the theme's style leaves %q", got)
	}
	if got := newShell(s.a, s.p).set.LyricsStyle; got != id {
		t.Errorf("the style kept is %q", got)
	}
	runCommand(t, s, tt, "lyrics.style."+string(settings.LyricStyleCalm))
	runCommand(t, s, tt, "lyrics.style."+string(id))
	if got := newShell(s.a, s.p).set.LyricsStyle; got != id {
		t.Errorf("the palette's command leaves %q", got)
	}

	if err := os.RemoveAll(filepath.Join(s.svc.System.Info().DataDir, "addons", "themes", "sunlit")); err != nil {
		t.Fatal(err)
	}
	s.svc.Addons.Reload()
	s.refresh()
	show(s, tt, "/settings/appearance")
	pressChoice(t, s, tt, s.lk.words("Spotlight"), s.lk.words("Spotlight"))
	if got := newShell(s.a, s.p).set.LyricsStyle; got != settings.LyricStyleSpotlight {
		t.Errorf("Spotlight pressed after the theme went leaves %q", got)
	}
	installLyricsTheme(t, s, "sunlit", "Sunlit Words", `{"sung": "#ffd400"}`)
	if got := s.set.LyricsStyle; got != settings.LyricStyleSpotlight {
		t.Errorf("the theme installed again chose %q", got)
	}
}

// TestThemeLyricInksAsTheSongGoesOn follows the next line of a theme's style
// as it becomes the one sung: its words to come are as faint as it was, with
// the theme's fade or its unsung ink, so that they don't jump or dip.
func TestThemeLyricInksAsTheSongGoesOn(t *testing.T) {
	song := slices.Clone(stageSong)
	next := "Lifts me, sets me down again"
	song[4].Text = next
	song[4].Words = []lyrics.Word{word("Lifts", 21000, 21400), word("me,", 21400, 21800), word("sets", 21800, 22200), word("me", 22200, 22600), word("down", 22600, 23000), word("again", 23000, 23500)}
	for _, part := range []string{`{"fade": 0.8}`, `{"fade": 0.3}`, `{"unsung": "rgba(255, 255, 255, 0.45)"}`, `{"fade": 0.5, "unsung": "#ffd400"}`} {
		s, tt := stageOn(t, song, 15200*time.Millisecond, false)
		installLyricsTheme(t, s, "lit", "Lit", part)
		s.setPref(func(set *settings.Settings) { set.LyricsStyle, set.LyricsBall = settings.ThemeLyricStyle("lit"), false })
		drain(s)
		tt.Frame()
		tt.Advance(2 * time.Second)
		// share is how much of the ground's way to full brightness the
		// brightest of the line's words is, past its first letters.
		share := func() (best float64) {
			t.Helper()
			r, ok := tt.Find(next)
			if !ok {
				t.Fatalf("%s: the stage doesn't show %q: %q", part, next, tt.Texts())
			}
			img := tt.Image()
			for y := int(r.Y); y < int(r.Y+r.H); y++ {
				ground := float64(img.RGBAAt(int(r.X)-4, y).R)
				for x := int(r.X + r.W/4); x < int(r.X+r.W); x++ {
					best = max(best, (float64(img.RGBAAt(x, y).R)-ground)/(255-ground))
				}
			}
			return best
		}
		s.p.Time(18600*time.Millisecond, 200*time.Second)
		var shares []float64
		for range 24 {
			shares = append(shares, share())
			drain(s)
			tt.Advance(33 * time.Millisecond)
		}
		if s.stage.moved.now != 4 {
			t.Fatalf("%s: the song didn't go on to the next line, but is at %d", part, s.stage.moved.now)
		}
		first, last := shares[0], shares[len(shares)-1]
		if math.Abs(first-last) > 0.08 || slices.Min(shares) < min(first, last)-0.03 {
			t.Errorf("%s: the words of the line that becomes the one sung go from %.2f to %.2f, through %.2f", part, first, last, slices.Min(shares))
		}
	}
}

// TestThemeLyricMotion makes a theme's ground, the size of its lines not sung
// and the motion of its words, each in its bounds (#1632), and has a ground the
// theme holds still stand still on the stage while music plays.
func TestThemeLyricMotion(t *testing.T) {
	num := func(v float64) *float64 { return &v }
	off := false
	st := themeLyricStyle(addons.Theme{ID: "calm", Name: "Calm", Lyrics: &addons.Lyrics{
		Ground: &addons.LyricsGround{Moving: &off, Speed: num(3), Warp: num(0.25), Saturation: num(0.1)}, Rest: num(0.5), Motion: "wave",
	}})
	if !st.still || st.pace != 1.5 || st.calm != 0.75 || st.vivid != float32(addons.LyricsSaturation.Min)-1 || st.rest != 0.8 || st.motion != motionWave {
		t.Errorf("the style is %+v", st)
	}
	if got := st.depthAt(2, false).scale; got != 0.8 {
		t.Errorf("a line not sung is %v of the size, not 0.8", got)
	}
	if got := lyricStyles[0].depthAt(2, false).scale; got != ripple.Waiting {
		t.Errorf("Spotlight's lines not sung are %v of the size", got)
	}
	if motion := themeLyricStyle(addons.Theme{ID: "x", Lyrics: &addons.Lyrics{Motion: "dip"}}).motion; motion != motionDip {
		t.Errorf("dip is %v", motion)
	}

	s, tt := stageOn(t, stageSong, 15200*time.Millisecond, true)
	installLyricsTheme(t, s, "still", "Still Ground", `{"ground": {"moving": false}}`)
	s.setPref(func(set *settings.Settings) { set.LyricsStyle = settings.ThemeLyricStyle("still") })
	// The ground may have moved at full speed before the style changed, and
	// eases to a stop.
	until(t, s, tt, "the cover", func() bool { return s.stage.ground.cur != nil })
	for range 40 {
		if tt.Advance(250 * time.Millisecond); !s.stage.ground.clock.Moving() {
			break
		}
	}
	was := s.stage.ground.clock.Time()
	tt.Advance(3 * time.Second)
	if now := s.stage.ground.clock.Time(); now != was || s.stage.ground.clock.Moving() {
		t.Errorf("the theme's still ground moved from %v to %v while music plays", was, now)
	}

	// A ground of half the speed, half the warp and weaker colours draws so,
	// and moves about half as far as Spotlight's in the same time; one of no
	// warp, whose picture doesn't change, not at all.
	installLyricsTheme(t, s, "slow", "Slow Ground", `{"ground": {"speed": 0.5, "warp": 0.5, "saturation": 0.4}}`)
	installLyricsTheme(t, s, "flat", "Flat Ground", `{"ground": {"warp": 0}}`)
	gain := func(style settings.LyricStyle) float64 {
		s.setPref(func(set *settings.Settings) { set.LyricsStyle = style })
		tt.Advance(2 * time.Second)
		from := s.stage.ground.clock.Time()
		tt.Advance(3 * time.Second)
		return s.stage.ground.clock.Time() - from
	}
	slow := gain(settings.ThemeLyricStyle("slow"))
	if look := s.stage.ground.drawn.Look; math.Abs(float64(look.Calm)-0.5) > 1e-6 || math.Abs(float64(look.Vivid)+0.6) > 1e-6 {
		t.Errorf("the slow ground draws with %+v", look)
	}
	if own := gain(settings.LyricStyleSpotlight); own <= 0 || slow/own < 0.35 || slow/own > 0.65 {
		t.Errorf("the slow ground moves %v, and Spotlight's %v", slow, own)
	}
	if flat := gain(settings.ThemeLyricStyle("flat")); flat > 0.05 {
		t.Errorf("a ground of no warp moves %v", flat)
	}
}
