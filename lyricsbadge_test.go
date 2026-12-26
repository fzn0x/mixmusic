package main

import (
	"fmt"
	"image/color"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// losslessFile is the quality of a file without loss, whose badges are the widest.
var losslessFile = app.AudioQuality{From: app.FromFile, Codec: "FLAC", Container: "FLAC", SampleRate: 96000, BitDepth: 24, Channels: 2}

var (
	opusBadge     = locales.QualityBadgeLabel(youTubeOpus.Long())
	losslessBadge = locales.QualityBadgeLabel("Lossless, FLAC, 24-bit, 96 kHz")
)

// hasBadge finds the badge named name, a button.
func hasBadge(tt *ui.Tester, name string) (ui.Rect, bool) {
	a, ok := tt.AccessByRole(ui.RoleButton, name)
	return a.Bounds, ok && !a.Offscreen
}

// TestStageBadgeOpensTheSheet has the badge of the full-screen lyrics, in a wide
// window, a tall one and a phone's, a button under the artist that keeps clear of
// the close button and opens the Audio quality sheet over the lyrics. The sheet
// closes back to them, with the focus on the badge. As the badge comes nothing
// moves, and no screen reader says it.
func TestStageBadgeOpensTheSheet(t *testing.T) {
	for _, c := range []struct {
		name  string
		w, h  int
		phone bool
	}{{"wide", 1280, 820, false}, {"small and wide", 640, 360, false}, {"tall", 700, 1000, false}, {"a phone", 360, 800, true}, {"a phone on its side", 800, 360, true}} {
		t.Run(c.name, func(t *testing.T) {
			if c.phone {
				asDevice(t, "android", c.w, c.h)
			}
			s, tt := stageOn(t, stageSong, 15200*time.Millisecond, false)
			tt.Resize(float32(c.w), float32(c.h))
			frame := func() {
				drain(s)
				tt.Advance(time.Second)
			}
			places := func() []string {
				var at []string
				for _, a := range tt.AccessAll() {
					// Not the lyrics' lines, which glide.
					if !a.Offscreen && a.Name != opusBadge && (a.Role == ui.RoleButton || a.Role == ui.RoleSlider || a.Name == testTracks[0].Title) {
						at = append(at, fmt.Sprintf("%v %q %v", a.Role, a.Name, a.Bounds))
					}
				}
				return at
			}
			playsAt(t, s, app.AudioQuality{})
			frame()
			tt.Announcements()
			before := places()
			playsAt(t, s, youTubeOpus)
			frame()
			at, ok := hasBadge(tt, opusBadge)
			if !ok {
				t.Fatalf("no badge: %q", tt.Texts())
			}
			for i, after := range places() {
				if i >= len(before) || after != before[i] {
					t.Errorf("as the badge comes, there is %s, before it %s", after, before[min(i, len(before)-1)])
				}
			}
			if said := tt.Announcements(); len(said) > 0 {
				t.Errorf("the badge is read out: %q", said)
			}
			closer, ok := hasBadge(tt, locales.LyricsStageClose())
			if !ok || at.H != qualityButtonHigh || at.X < 0 || at.Y < 0 || at.X+at.W > closer.X && at.Y-6 < closer.Y+closer.H {
				t.Errorf("the badge is at %v, the close button at %v", at, closer)
			}
			// At its top edge, over the row it is in.
			tt.ClickAt(pt(at.X+at.W/2, at.Y+2))
			frame()
			if !s.qualityOpen().Peek() || !s.stageOpen().Peek() || !tt.HasText(locales.TrackInfoFormat()) {
				t.Fatalf("a click opens the sheet: %v, over the lyrics: %v: %q", s.qualityOpen().Peek(), s.stageOpen().Peek(), tt.Texts())
			}
			tt.Key(0, ui.KeyEscape)
			frame()
			if s.qualityOpen().Peek() || !s.stageOpen().Peek() {
				t.Fatalf("Escape leaves the sheet open: %v, and the lyrics: %v", s.qualityOpen().Peek(), s.stageOpen().Peek())
			}
			if c.phone {
				return // no Tab there
			}
			focusOn(t, tt, opusBadge)
			tt.Key(0, ui.KeyEnter)
			frame()
			// The badge is another one by the time the sheet closes.
			playsAt(t, s, losslessFile)
			frame()
			tt.Key(0, ui.KeyEscape)
			frame()
			if got := focusedName(tt); s.qualityOpen().Peek() || got != losslessBadge {
				t.Errorf("after the sheet, open: %v, the focus is on %q", s.qualityOpen().Peek(), got)
			}
		})
	}
}

// TestLyricsBadgesRead keeps the badge's words at 4.5:1 at least: on the stage
// over a white cover in every style, and in the floating lyrics' toolbar over a
// white window, at rest, under the pointer and pressed.
func TestLyricsBadgesRead(t *testing.T) {
	white := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	reads := func(where string, in badgeInks, ground color.NRGBA) {
		t.Helper()
		for _, look := range []struct {
			name    string
			ink, on style.Color
		}{{"at rest", in.ink, style.RGBA(0, 0, 0, 0)}, {"under the pointer", in.lit, in.hover}, {"pressed", in.lit, in.press}} {
			on := over(nrgba(look.on), ground)
			if got := contrast(over(nrgba(look.ink), on), on); got < 4.5 {
				t.Errorf("%s, the badge %s reads at %.2f:1", where, look.name, got)
			}
		}
	}
	for _, st := range lyricStyles {
		cover := white
		if st.clear {
			cover = groundReadable(white, st.inks())
		}
		reads(string(st.id), stageBadge, over(color.NRGBA{A: uint8(255 * st.scrim)}, cover))
	}
	strip := over(nrgba(style.RGBA(0, 0, 0, floatingHoverBackdrop)), white)
	reads("the toolbar", floatingBadge, over(nrgba(floatingBarGround), strip))
}

// TestStageBadgeDeviceName ends a cast device's long name in "…" before the lyrics
// beside it, and before the close button on a phone.
func TestStageBadgeDeviceName(t *testing.T) {
	const long = "Living Room Samsung Soundbar Q990D with a longer name still, which goes on for as long as a listener likes"
	for _, phone := range []bool{false, true} {
		w, h := float32(1280), float32(820)
		if phone {
			asDevice(t, "android", 360, 800)
			w, h = 360, 800
		}
		s, tt := stageOn(t, stageSong, 15200*time.Millisecond, false)
		tt.Resize(w, h)
		playsAt(t, s, youTubeOpus)
		drain(s)
		settle(tt)
		end := stageFound(t, tt, stageSong[0].Text).X
		if phone {
			end = stageFound(t, tt, locales.LyricsStageClose()).X
		}
		for _, device := range []string{"Kitchen", long} {
			q := app.AudioQuality{Codec: "Opus", Device: device}
			playsAt(t, s, q)
			drain(s)
			settle(tt)
			at, ok := hasBadge(tt, locales.QualityBadgeLabel(q.Long()))
			if !ok || at.W < 60 || at.X < 0 || at.X+at.W > end {
				t.Errorf("a phone: %v: %q: the badge is at %v, and has to end at %v", phone, device, at, end)
			}
			word, ok := tt.Find(qualityMarks(q)[0].word)
			if !ok || word.X < at.X || word.X+word.W > at.X+at.W {
				t.Errorf("a phone: %v: %q: the word is at %v, the badge at %v", phone, device, word, at)
			}
		}
	}
}

// TestLyricsBadgeInk draws the badge of the full-screen lyrics in white under the
// pointer and as it is pressed, by a finger too, and dimmer else.
func TestLyricsBadgeInk(t *testing.T) {
	for _, phone := range []bool{false, true} {
		if phone {
			asDevice(t, "android", 390, 844)
		}
		s, tt := stageOn(t, stageSong, 15200*time.Millisecond, false)
		if phone {
			tt.Resize(390, 844)
		}
		playsAt(t, s, youTubeOpus)
		drain(s)
		settle(tt)
		at, ok := hasBadge(tt, opusBadge)
		if !ok {
			t.Fatal("no badge")
		}
		brightest := func() uint8 {
			settle(tt)
			img, most := tt.Image(), uint8(0)
			for y := int(at.Y); y < int(at.Y+at.H); y++ {
				for x := int(at.X); x < int(at.X+at.W); x++ {
					most = max(most, img.RGBAAt(x, y).G)
				}
			}
			return most
		}
		middle := pt(at.X+at.W/2, at.Y+at.H/2)
		if got := brightest(); got > 240 {
			t.Errorf("a phone: %v: at rest, the badge is as bright as %d", phone, got)
		}
		if !phone {
			tt.MoveTo(middle)
			if got := brightest(); got < 250 {
				t.Errorf("under the pointer, the badge is no brighter than %d", got)
			}
		}
		tt.Press(middle, 0)
		if got := brightest(); got < 250 {
			t.Errorf("a phone: %v: pressed, the badge is no brighter than %d", phone, got)
		}
		tt.Release(middle)
	}
}

// TestFloatingBadge has the badge in the toolbar of the floating lyrics ask the
// main window for the sheet, where the strip has room for it beside the buttons
// and the lyrics' credit, which is as wide as without it. Locked, the strip has
// none.
func TestFloatingBadge(t *testing.T) {
	x := newFloatingTest(t, floatingSong)
	asked := 0
	x.f.quality = func() { asked++ }
	playsAt(t, x.s, losslessFile)
	if x.frame(); x.tt.HasText("Lossless") {
		t.Error("the badge shows without the toolbar")
	}
	x.hover(true)
	x.click(losslessBadge)
	if asked != 1 || x.s.qualityOpen().Peek() {
		t.Errorf("a click on the badge asked for the sheet %d times, and opened it in the strip: %v", asked, x.s.qualityOpen().Peek())
	}
	tools := []string{locales.FloatingLyricsLock(), locales.FloatingLyricsSmaller(), locales.FloatingLyricsLarger(), locales.FloatingLyricsBackdrop(),
		locales.PlayerPrevious(), locales.PlayerNext(), locales.FloatingLyricsHide()}
	credit := func() ui.Rect {
		for _, a := range x.tt.AccessAll() {
			if strings.Contains(a.Name, "LRCLIB") {
				return a.Bounds
			}
		}
		return ui.Rect{}
	}
	fits, plain := float32(0), map[float32]float32{}
	for _, on := range []bool{false, true} {
		x.set(func(s *shell) { s.set.LyricsQuality = on })
		for w := float32(floatingMinWidth); w <= floatingWidth; w += 8 {
			x.tt.Resize(w, floatingHeight)
			x.tt.MoveTo(pt(w/2, floatingHeight-10))
			x.frame()
			c := credit()
			for _, name := range tools {
				a, ok := x.tt.AccessNamed(name)
				if r := a.Bounds; !ok || r != a.UnclippedBounds || r.X < 8 || r.X+r.W > w-8 {
					t.Errorf("%v wide, the badge on: %v: %q is at %+v", w, on, name, a)
				}
			}
			b, ok := hasBadge(x.tt, losslessBadge)
			if !on {
				if plain[w] = c.W; ok {
					t.Errorf("%v wide: a badge switched off", w)
				}
				continue
			}
			if c.W != plain[w] || c.X+c.W > w-8 {
				t.Errorf("%v wide, the badge %v: the credit is at %v, and %v wide without the badge", w, ok, c, plain[w])
			}
			if ok && (b.X+b.W > c.X || b.X < x.at(locales.FloatingLyricsHide()).X) {
				t.Errorf("%v wide: the badge is at %v, the credit at %v", w, b, c)
			}
			if ok && fits == 0 {
				fits = w
			}
			if ok != (fits > 0) {
				t.Errorf("%v wide, the badge goes again: it showed at %v", w, fits)
			}
		}
	}
	if fits < 480 || fits > 700 {
		t.Errorf("the badge shows from %v wide", fits)
	}
	x.tt.Resize(floatingWidth, floatingHeight)
	x.set(func(s *shell) { s.setPref(func(st *settings.Settings) { st.FloatingLyricsLocked = true }) })
	x.hover(true)
	if _, ok := hasBadge(x.tt, losslessBadge); ok {
		t.Error("locked, the strip has the badge, which takes clicks")
	}
}

// at is where the toolbar has the control called name.
func (x *floatingTest) at(name string) ui.Rect {
	x.t.Helper()
	a, ok := x.tt.AccessNamed(name)
	if !ok {
		x.t.Fatalf("no %q: %q", name, x.tt.Texts())
	}
	return a.Bounds
}

// TestFloatingButtonsStay keeps the toolbar's buttons in place from the frame it
// comes in, whatever the song's badge and credit are: a second click on Next is
// not on the button that hides the strip. The credit is the song's own.
func TestFloatingButtonsStay(t *testing.T) {
	x := newFloatingTest(t, floatingSong)
	other := floatingSong
	other.Source = "Unison"
	x.s.loads["lyrics:"+testTracks[1].ID] = &loaded[lyrics.Lyrics]{done: true, value: other}
	playsAt(t, x.s, youTubeOpus)
	x.frame()
	x.tt.MoveTo(pt(floatingWidth/2, floatingHeight-10))
	x.tt.Frame()
	next, hide := x.at(locales.PlayerNext()), x.at(locales.FloatingLyricsHide())
	stay := func(when string) {
		t.Helper()
		if n, h := x.at(locales.PlayerNext()), x.at(locales.FloatingLyricsHide()); n != next || h != hide {
			t.Errorf("%s, Next goes from %v to %v and the button that hides from %v to %v", when, next, n, hide, h)
		}
	}
	credits := func(want string) {
		t.Helper()
		if all := strings.Join(x.tt.Texts(), " | "); strings.Contains(all, "LRCLIB") != (want == "LRCLIB") || strings.Contains(all, "Unison") != (want == "Unison") {
			t.Errorf("the credit isn't %q: %s", want, all)
		}
	}
	x.hover(true)
	stay("with the badge")
	credits("LRCLIB")
	for i, q := range []app.AudioQuality{{}, losslessFile} {
		playsAt(t, x.s, q)
		x.frame()
		stay([]string{"while the quality isn't known", "with a wider badge"}[i])
	}
	x.click(locales.PlayerNext())
	x.s.settle(t, func(st player.State) bool { return st.Index == 1 })
	x.frame()
	stay("at the next song")
	credits("Unison")
	x.click(locales.PlayerNext())
	x.s.settle(t, func(st player.State) bool { return st.Index == 2 })
	playsAt(t, x.s, app.AudioQuality{})
	x.frame()
	stay("at a song with no lyrics")
	credits("")
}

// TestLyricsBadgeSwitch hides the badge in both views with the switch of
// Settings › Playback › Lyrics, on at first, and gives its room back.
func TestLyricsBadgeSwitch(t *testing.T) {
	x := newFloatingTest(t, floatingSong)
	playsAt(t, x.s, youTubeOpus)
	x.hover(true)
	stage, stageT := stageOn(t, stageSong, 15200*time.Millisecond, false)
	playsAt(t, stage, youTubeOpus)
	settle(stageT)
	if _, ok := hasBadge(x.tt, opusBadge); !ok {
		t.Fatal("the strip has no badge at first")
	}
	if _, ok := hasBadge(stageT, opusBadge); !ok {
		t.Fatal("the full-screen lyrics have no badge at first")
	}
	seek := stageFound(t, stageT, locales.PlayerSeek())
	x.set(func(s *shell) { s.set.LyricsQuality = false })
	stage.set.LyricsQuality = false
	stage.save()
	drain(stage)
	settle(stageT)
	if _, ok := hasBadge(x.tt, opusBadge); ok || x.tt.HasText("Opus") {
		t.Errorf("switched off, the strip has the badge: %q", x.tt.Texts())
	}
	if stageT.HasText("Opus") {
		t.Errorf("switched off, the full-screen lyrics have the badge: %q", stageT.Texts())
	}
	// The names and the player are in the middle of the window's height. The
	// badge's row is only as high as its outlines, with the gap over it.
	row := stage.lk.captionSize() + 8 + 2
	if got := stageFound(t, stageT, locales.PlayerSeek()); seek.Y-got.Y < row/2-1 || seek.Y-got.Y > row/2+1 {
		t.Errorf("switched off, the line of the song goes from %v to %v, for a row %v high", seek, got, row)
	}
}

// TestLyricsBadgeRow shows the switch among the lyrics' settings. A phone's row
// says nothing of the floating lyrics, which it has none of.
func TestLyricsBadgeRow(t *testing.T) {
	for _, phone := range []bool{false, true} {
		if phone {
			asDevice(t, "android", 390, 844)
		}
		s := newTestShell(t)
		tt := testerOf(t, s, 1100, 3000)
		show(s, tt, "/settings/playback")
		settle(tt)
		if want := phone; tt.HasText(locales.LyricsLookQualityDesc()) == want || tt.HasText(locales.LyricsLookQualityDescDevice()) != want {
			t.Errorf("a phone: %v: the row's words: %q", phone, strings.Join(tt.Texts(), " | "))
		}
		clickRole(t, s, tt, ui.RoleSwitch, locales.LyricsLookQuality())
		if s.svc.Preferences.Get().LyricsQuality {
			t.Errorf("a phone: %v: the switch left the badge on", phone)
		}
	}
}

// TestAudioQualityFromTheStrip opens the sheet in the main window, over the page
// it shows and over its full-screen lyrics, as the floating lyrics ask for it.
func TestAudioQualityFromTheStrip(t *testing.T) {
	s, tt := qualityWindow(t, testTracks[0], youTubeOpus, 1280, 1000)
	show(s, tt, "/library")
	for _, stage := range []bool{false, true} {
		if stage {
			s.toggleStage()
			settle(tt)
		}
		s.open(app.AudioQualityPath)
		drain(s)
		settle(tt)
		if !tt.HasText(locales.TrackInfoFormat()) || s.router.Path() != "/library" || s.stageOpen().Peek() != stage {
			t.Errorf("over the lyrics: %v: no sheet at %q: %q", stage, s.router.Path(), tt.Texts())
		}
		tt.Key(0, ui.KeyEscape)
		settle(tt)
		if s.qualityOpen().Peek() {
			t.Fatal("Escape leaves the sheet open")
		}
	}
}
