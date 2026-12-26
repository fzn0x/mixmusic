package main

import (
	"fmt"
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/colorfile"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// moreContrast has the system ask for more contrast, or no longer, while t runs.
func moreContrast(t *testing.T, s *shell, more bool) {
	was := systemContrast
	t.Cleanup(func() { systemContrast = was })
	systemContrast = func() bool { return more }
	s.restyle()
}

// TestStrongContrast checks that every built-in theme, in every layout, with
// the accents of many artworks and with a colour file, has its text at 7:1 in
// the high contrast form, on every surface, and its borders at 4.5:1.
func TestStrongContrast(t *testing.T) {
	s := newTestShell(t)
	files := map[string]colorfile.Colors{"": {}}
	for _, name := range colorFiles {
		files[name] = testColors(t, name)
	}
	for _, th := range s.inv.Themes {
		for _, layout := range settings.Layouts {
			for file, colours := range files {
				for _, art := range contrastArtworks {
					if file != "" && (art != "" || layout != settings.LayoutBlend) {
						continue
					}
					for _, white := range []string{"false", "true"} {
						if white == "true" && th.ID != "mix" {
							continue
						}
						st := settings.Default()
						st.FollowSystem, st.Theme, st.Layout, st.Contrast = false, th.ID, layout, settings.ContrastHigh
						st.ThemeOptions = map[string]map[string]string{th.ID: {"white-tiles": white}}
						if file != "" {
							st.ColorSource = settings.ColorsFile
						}
						k := newLook(st, s.inv.Themes, true, art, colours)
						what := fmt.Sprintf("%s, %s, artwork %q, file %q, white tiles %s", th.ID, layout, art, file, white)
						if !k.strong || k.line != 2 || k.glass || k.tonal || k.fx != (effects{italic: k.fx.italic, prompt: k.fx.prompt, material: k.fx.material}) {
							t.Fatalf("%s: the look isn't its high contrast form: %+v", what, k.fx)
						}
						roles := []contrastRole{
							{"ink on the accent", k.accentText, k.accent, 7},
							{"ink on what is chosen", k.selectedText, k.selected, 7},
							{"secondary ink on what is chosen", k.selectedSub, k.selected, 7},
							{"ink on an error's toast", k.accentText, k.danger, 7},
						}
						for i := range 4 {
							roles = append(roles, contrastRole{fmt.Sprintf("ink on tile %d", i+1), k.tileText, k.tile(i), 7})
						}
						for _, g := range []contrastRole{{role: "the ground", bg: k.bg}, {role: "surface", bg: k.surface}, {role: "surface-2", bg: k.surface2}, {role: "surface-3", bg: k.surface3}, {role: "a menu", bg: k.raised}} {
							if g.bg.A != 255 {
								t.Errorf("%s: %s shows what is under it", what, g.role)
							}
							for name, c := range map[string]contrastRole{"text": {ink: k.text}, "muted text": {ink: k.muted}, "the accent": {ink: k.accent}, "errors": {ink: k.danger}, "success": {ink: k.success}, "YouTube's mark": {ink: k.youtube}, "Spotify's mark": {ink: k.spotify}} {
								roles = append(roles, contrastRole{name + " on " + g.role, c.ink, g.bg, 7})
							}
							for name, tint := range map[string]style.Color{"a row under the pointer": k.hover, "a button held": k.press, "a row selected": k.picked(true), "a line found": k.tint(0.3)} {
								roles = append(roles, contrastRole{"text on " + name + " on " + g.role, k.text, col(over(nrgba(tint), nrgba(g.bg))), 7})
							}
							for name, ink := range map[string]style.Color{"a title not chosen": k.faint(0.38, 3), "words to come": k.lyricsDimInk(), "words sung before": k.lyricsPastInk()} {
								roles = append(roles, contrastRole{name + " on " + g.role, col(over(nrgba(ink), nrgba(g.bg))), g.bg, 7})
							}
							roles = append(roles, contrastRole{"a border on " + g.role, k.border, g.bg, 4.5}, contrastRole{"the ring on " + g.role, k.theme.Focus, g.bg, 7})
						}
						checkContrast(t, what, roles)
					}
				}
			}
		}
	}
}

// TestStrongFollows has the look take its high contrast form as the system asks
// for more contrast, while the window shows, and as the setting says, whatever
// the system does.
func TestStrongFollows(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	show(s, tt, "/settings/appearance")
	if s.lk.strong {
		t.Fatal("the look has its high contrast form, and nothing asked for it")
	}
	moreContrast(t, s, true)
	drain(s)
	tt.Frame()
	if !s.lk.strong || !s.look.Peek().strong || !s.cardLook("daylight").strong {
		t.Error("the system asks for more contrast, and the look or the themes' cards don't follow")
	}
	choose := func(choice int, strong bool) {
		t.Helper()
		reveal(tt, "High contrast")
		choices := segmentsOf(t, tt, "High contrast")
		if len(choices) != len(settings.Contrasts) {
			t.Fatalf("High contrast has the choices %v", choices)
		}
		r := choices[choice].Bounds
		tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
		s.refresh() // as the settings saved have the window do
		drain(s)
		tt.Frame()
		if s.lk.strong != strong {
			t.Errorf("with High contrast %q, the look's high contrast form is %v", choices[choice].Name, s.lk.strong)
		}
	}
	choose(2, false)
	moreContrast(t, s, false)
	choose(1, true)
	choose(0, false)
}

// TestStrongCoversNothing lays nothing under the words in the high contrast form:
// no cover, light or pattern of any theme, in any layout, on any page, nor under
// the full-screen lyrics.
func TestStrongCoversNothing(t *testing.T) {
	s := newTestShell(t)
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := tester(t, s)
	for _, path := range []string{"/", "/now-playing"} {
		show(s, tt, path)
		bare := func(id string, layout settings.Layout, ground settings.Ground) {
			t.Helper()
			s.set.Layout, s.set.Contrast, s.set.NowPlayingGround, s.set.GlassGround = layout, settings.ContrastHigh, ground, ground
			s.set.FollowSystem, s.set.Theme = false, id
			s.lk = newLook(s.worn(), s.inv.Themes, true, "", colorfile.Colors{})
			if s.wholeGround(false) != nil || s.wholeGround(true) != nil || s.nowGroundPaint() != nil {
				t.Errorf("%s, %s, the ground %q: something lies under the words of %s", id, layout, ground, path)
			}
		}
		for _, th := range s.inv.Themes {
			bare(th.ID, settings.LayoutBlend, settings.GroundTheme)
		}
		for _, ground := range settings.Grounds {
			bare("mix", settings.LayoutBlend, ground)
			bare("mix", settings.LayoutGlass, ground)
		}
		s.refresh()
	}
	for _, st := range lyricStyles {
		s, tt := stageOn(t, stageSong, 15200*time.Millisecond, false)
		s.setPref(func(set *settings.Settings) {
			set.LyricsStyle, set.LyricsBall, set.Contrast = st.id, false, settings.ContrastHigh
		})
		s.restyle()
		drain(s)
		tt.Frame()
		tt.Advance(time.Second)
		img := tt.Image()
		for _, at := range [][2]int{{3, 3}, {img.Rect.Dx() - 4, 300}, {3, img.Rect.Dy() - 4}} {
			if c := img.RGBAAt(at[0], at[1]); c.R|c.G|c.B != 0 {
				t.Errorf("%q: the full-screen lyrics' ground is %v at %v, not black", st.id, c, at)
			}
		}
	}
	// Nor under their preview in the settings.
	track := testTracks[0]
	track.Artwork = []media.Image{{URL: stageCoverURL, Width: 600, Height: 600}}
	s = newTestShell(t)
	s.art.src = stageCover{white: true}
	s.p.PlayTracks([]media.Track{track}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
	tt = tester(t, s)
	show(s, tt, "/settings/appearance")
	strongIn(t, s, tt, "mix")
	if !reveal(tt, locales.LyricsPreviewLabel()) {
		t.Fatal("no preview of the lyrics")
	}
	tt.Advance(2 * time.Second)
	r := stageFound(t, tt, locales.LyricsPreviewLabel())
	if c := tt.Image().RGBAAt(int(r.X+r.W)-20, int(r.Y)+20); c.R|c.G|c.B != 0 {
		t.Errorf("the ground of the lyrics' preview is %v, not black", c)
	}
}

// strongIn has s wear theme in its high contrast form.
func strongIn(t *testing.T, s *shell, tt *ui.Tester, theme string) {
	t.Helper()
	rearrange(t, s, tt, func(set *settings.Settings) {
		set.FollowSystem, set.Theme, set.Contrast = false, theme, settings.ContrastHigh
	})
	drain(s)
	tt.Frame()
	tt.Advance(time.Second)
	if !s.lk.strong {
		t.Fatal("the look isn't its high contrast form")
	}
}

// TestStrongLines draws the lines of the lyrics around the one sung whole and
// sharp in the high contrast form, whatever Other lines says, in the now playing
// sheet too.
func TestStrongLines(t *testing.T) {
	for _, way := range []settings.LyricOthers{"", settings.LyricOthersSame, settings.LyricOthersDim, settings.LyricOthersBlur} {
		for _, sheet := range []bool{false, true} {
			for _, reading := range []bool{false, true} {
				look := lineLook{on: true, focus: 3, way: way, sheet: sheet, reading: reading, strong: true}
				for i := range 9 {
					if d := look.draw(i); d.opacity != 1 || d.blur != 0 {
						t.Errorf("Other lines %q, in the sheet %v, reading %v: line %d draws as %+v", way, sheet, reading, i, d)
					}
				}
			}
		}
	}
}

// TestStrongStageRing rings each control of the full-screen lyrics in their ink,
// in a light theme too, whose own ring is as dark as their ground.
func TestStrongStageRing(t *testing.T) {
	for _, theme := range []string{"daylight", "mix"} {
		s, tt := stageOn(t, stageSong, 15200*time.Millisecond, false)
		strongIn(t, s, tt, theme)
		playsAt(t, s, youTubeOpus)
		settle(tt)
		seen := map[string]bool{}
		for range 20 {
			tt.Key(0, ui.KeyTab)
			settle(tt)
			a := hasFocusNow(tt)
			if a.Name == locales.LyricsFullScreen() || seen[a.Name] {
				continue // where the focus starts, which is nothing to press
			}
			if a.Name == locales.EpisodeLyrics() {
				continue // they ring the line that the keys are on (lyricsKeysRow)
			}
			seen[a.Name] = true
			b := a.UnclippedBounds
			if got := tt.Image().At(int(b.X)-4, int(b.Y+b.H/2)); !nearInk(got, stageInk) {
				t.Errorf("%s: the ring of %q is %v", theme, a.Name, got)
			}
		}
		if !seen[locales.LyricsStageClose()] || !seen[locales.PlayerSeek()] || !seen[opusBadge] {
			t.Errorf("%s: Tab went to %v alone", theme, seen)
		}
	}
}

// TestStrongStageTranslation keeps the translation under a line that rests as
// strong as the line, on the black of the full-screen lyrics.
func TestStrongStageTranslation(t *testing.T) {
	s := newTestShell(t)
	track := testTracks[0]
	s.loads["lyrics:"+track.ID] = &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{
		Synced: true, Source: "Unison", Language: "ja",
		Lines:       []lyrics.Line{{TimeMs: 0, Text: "Jimen ni hizamazuki"}, {TimeMs: 14000, Text: "Awaremi motome"}, {TimeMs: 24000, Text: "Demo kotae wa shizuka"}},
		Translation: &lyrics.Translation{From: "ja", To: "en", Lines: []lyrics.TranslatedLine{{Text: "Kneeling on the ground"}, {Text: "Seeking compassion"}, {Text: "But the answer is silent"}}},
	}}
	s.p.PlayTracks([]media.Track{track}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
	tt := testerOf(t, s, 1280, 820)
	rearrange(t, s, tt, func(set *settings.Settings) { set.LyricsTranslateMode = settings.TranslateUnder })
	s.toggleStage()
	strongIn(t, s, tt, "mix")
	if got := readsOnBlack(t, tt, "But the answer is silent"); got < strongText {
		t.Errorf("the translation of a line that rests reads at %.2f:1", got)
	}
}

// readsOnBlack is the contrast with black of the brightest ink of the text name.
func readsOnBlack(t *testing.T, tt *ui.Tester, name string) float64 {
	t.Helper()
	r := stageFound(t, tt, name)
	img, most := tt.Image(), uint8(0)
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			most = max(most, img.RGBAAt(x, y).G)
		}
	}
	return contrast(color.NRGBA{most, most, most, 255}, black)
}

// TestStrongPanelLines keeps the lines away from the one sung as strong in the
// lyrics panel, whatever Other lines says.
func TestStrongPanelLines(t *testing.T) {
	s := newTestShell(t)
	track := testTracks[0]
	s.loads["lyrics:"+track.ID] = &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{Synced: true, Source: "Unison", Lines: []lyrics.Line{
		{TimeMs: 0, Text: "Lanterns drift"}, {TimeMs: 14000, Text: "Over the bay"}, {TimeMs: 24000, Text: "Nobody waits"}, {TimeMs: 34000, Text: "Nobody sleeps"}, {TimeMs: 44000, Text: "Until the morning"}}}}
	s.p.PlayTracks([]media.Track{track}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
	tt := testerOf(t, s, 1280, 820)
	if !s.panelOpen("lyrics") {
		s.togglePanel("lyrics")
	}
	for _, way := range []settings.LyricOthers{settings.LyricOthersDim, settings.LyricOthersBlur} {
		rearrange(t, s, tt, func(set *settings.Settings) { set.LyricsOthers = way })
		strongIn(t, s, tt, "mix")
		if got := readsOnBlack(t, tt, "Until the morning"); got < strongText {
			t.Errorf("Other lines %q: the last line reads at %.2f:1", way, got)
		}
	}
}

// hasFocusNow is what has the focus.
func hasFocusNow(tt *ui.Tester) ui.AccessInfo {
	for _, a := range tt.AccessAll() {
		if a.Focused {
			return a
		}
	}
	return ui.AccessInfo{}
}

// TestStrongFieldsAndSegments rings what the theme's ring can't go around: a
// segment, inside the track that clips it, and a text field, whose border is as
// wide as the others.
func TestStrongFieldsAndSegments(t *testing.T) {
	for _, theme := range []string{"daylight", "mix"} {
		s := newTestShell(t)
		tt := tester(t, s)
		show(s, tt, "/settings/appearance")
		strongIn(t, s, tt, theme)
		k := &s.lk
		// at is what shows x in from the start of the box b, half way down.
		at := func(b ui.Rect, x int) color.Color { return tt.Image().At(int(b.X)+x, int(b.Y+b.H/2)) }

		var a ui.AccessInfo
		for range 150 {
			tt.Key(0, ui.KeyTab)
			settle(tt)
			if a = hasFocusNow(tt); a.Role == ui.RoleRadio && len(segmentsOf(t, tt, "High contrast")) == len(settings.Contrasts) && a.Bounds.Y == segmentsOf(t, tt, "High contrast")[0].Bounds.Y {
				break
			}
		}
		if a.Role != ui.RoleRadio {
			t.Fatal("Tab doesn't reach High contrast")
		}
		if got := at(a.Bounds, 2); !nearInk(got, k.theme.Resolve(k.selectedText)) {
			t.Errorf("%s: the ring of the segment chosen is %v, not %v", theme, got, k.theme.Resolve(k.selectedText))
		}

		search, ok := tt.AccessByRole(ui.RoleSearch, locales.TopbarSearch())
		if !ok {
			t.Fatal("no search box")
		}
		if got := at(search.Bounds, 3); nearInk(got, k.text) {
			t.Errorf("%s: the search box has its ring without the focus", theme)
		}
		s.searchBox.Focus()
		settle(tt)
		if got := at(search.Bounds, 3); !nearInk(got, k.text) {
			t.Errorf("%s: the ring of the search box is %v, not %v", theme, got, k.text)
		}

		// A dialog's text field, which has the focus as it opens.
		s.promptName("A new mix", "Name of the mix", "", "Make it", func(string) {})
		drain(s)
		tt.Frame()
		tt.Advance(time.Second)
		field, ok := tt.AccessByRole(ui.RoleTextField, "Name of the mix")
		if !ok || !field.Focused {
			t.Fatalf("no text field with the focus: %q", tt.Texts())
		}
		if got := at(field.Bounds, 3); !nearInk(got, k.text) {
			t.Errorf("%s: the ring of a text field is %v, not %v", theme, got, k.text)
		}
		tt.Key(0, ui.KeyTab)
		settle(tt)
		if got := at(field.Bounds, 1); !nearInk(got, k.border) {
			t.Errorf("%s: the border of a text field is %v, not %v", theme, got, k.border)
		}
		if got := at(field.Bounds, 3); nearInk(got, k.border) {
			t.Errorf("%s: a text field keeps its ring without the focus", theme)
		}
		tt.Key(0, ui.KeyEscape)
		drain(s)
		tt.Advance(time.Second)

		// The palette's, bare else.
		tt.Key(ui.Cmd, ui.KeyK)
		drain(s)
		tt.Frame()
		tt.Advance(time.Second)
		if field = hasFocusNow(tt); field.Name != locales.CmdViewPalette() {
			t.Fatalf("the palette opens with the focus on %q", field.Name)
		}
		if got := at(field.Bounds, 3); !nearInk(got, k.text) {
			t.Errorf("%s: the ring of the palette's field is %v, not %v", theme, got, k.text)
		}
	}
}

// TestStrongStageCredit has the links of the credit under the full-screen lyrics
// read on their black, and ringed there, in a light theme too.
func TestStrongStageCredit(t *testing.T) {
	for _, theme := range []string{"daylight", "mix"} {
		s, tt := stageOn(t, stageSong[:2], 15200*time.Millisecond, false)
		l := s.loads["lyrics:"+testTracks[0].ID].(*loaded[lyrics.Lyrics])
		l.value.SourceURL = "https://unison.test/song"
		strongIn(t, s, tt, theme)
		link := func() ui.AccessInfo {
			t.Helper()
			for _, a := range tt.AccessAll() {
				if a.Role == ui.RoleLink && a.Name == "Unison" {
					return a
				}
			}
			t.Fatal("the credit has no link")
			return ui.AccessInfo{}
		}
		// lit counts the points of the link's box, and round it, in the ink.
		lit := func() (n int) {
			b, img := link().UnclippedBounds, tt.Image()
			for y := int(b.Y) - 5; y < int(b.Y+b.H)+5; y++ {
				for x := int(b.X) - 5; x < int(b.X+b.W)+5; x++ {
					if nearInk(img.At(x, y), stageInk) {
						n++
					}
				}
			}
			return n
		}
		rests := lit()
		if rests == 0 {
			t.Errorf("%s: the credit's link doesn't read", theme)
		}
		for range 30 {
			if tt.Key(0, ui.KeyTab); link().Focused {
				break
			}
		}
		settle(tt)
		if !link().Focused {
			t.Fatal("Tab doesn't reach the credit's link")
		}
		if got := lit(); got < rests+100 {
			t.Errorf("%s: %d points of the credit's link in the ink, %d with the focus: no ring", theme, rests, got)
		}
	}
}

// TestStrongFullClose keeps the button that closes the full-screen player on a
// ground of its own, over a video too, and its names on a solid one.
func TestStrongFullClose(t *testing.T) {
	saved := fullScreenDisplay
	t.Cleanup(func() { fullScreenDisplay = saved })
	fullScreenDisplay = func(*shell) (float32, float32, bool) { return 1920, 1080, true }
	for _, theme := range []string{"daylight", "mix"} {
		track := musicVideo()
		s, tt, page, _ := videoShell(t, track)
		waitScript(t, s, page, "mv.load(")
		s.screen.win = &fakeScreen{s: s}
		strongIn(t, s, tt, theme)
		openFull(s, tt)
		s.setFullColumn(fullNone)
		drain(s)
		tt.Advance(time.Second)
		b, ok := tt.Find(locales.FullPlayerClose())
		if !ok {
			t.Fatal("no close button")
		}
		img := tt.Image()
		if got := img.At(int(b.X)+5, int(b.Y+b.H/2)); !nearInk(got, s.lk.bg) {
			t.Errorf("%s: the close button lies on %v, not on the theme's ground %v", theme, got, s.lk.bg)
		}
		if got := img.At(5, img.Rect.Dy()-5); !nearInk(got, s.lk.bg) {
			t.Errorf("%s: the names over the video lie on %v, not on the theme's ground %v", theme, got, s.lk.bg)
		}
		for range 30 {
			if tt.Key(0, ui.KeyTab); hasFocusNow(tt).Name == locales.FullPlayerClose() {
				break
			}
			settle(tt)
		}
		settle(tt)
		if got := tt.Image().At(int(b.X)+3, int(b.Y+b.H/2)); !nearInk(got, s.lk.text) {
			t.Errorf("%s: the ring inside the close button, with %q in focus, is %v, not %v", theme, hasFocusNow(tt).Name, got, s.lk.text)
		}
	}
}
