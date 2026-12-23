package main

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/ownbg"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// pictureFile writes a PNG of one colour, or a GIF of frames of the colours
// with delay each, and returns its path.
func pictureFile(t testing.TB, name string, delay int, colours ...color.RGBA) string {
	t.Helper()
	var b bytes.Buffer
	if len(colours) == 1 {
		img := image.NewRGBA(image.Rect(0, 0, 64, 36))
		draw.Draw(img, img.Rect, image.NewUniform(colours[0]), image.Point{}, draw.Src)
		png.Encode(&b, img)
	} else {
		g := &gif.GIF{}
		for _, c := range colours {
			img := image.NewPaletted(image.Rect(0, 0, 64, 36), color.Palette{c})
			g.Image, g.Delay = append(g.Image, img), append(g.Delay, delay)
		}
		gif.EncodeAll(&b, g)
	}
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// pictureBehind makes the picture at path the one behind the app of s, and
// returns a window of its ground alone.
func pictureBehind(t *testing.T, s *shell, path string, prefs ui.Preferences) *ui.Tester {
	t.Helper()
	name, _, err := s.svc.System.ChooseBackground(path)
	if err != nil {
		t.Fatal(err)
	}
	s.useBackground(name)
	// As the picture at the start, it doesn't fade in, which paints it again
	// and again whatever changes.
	s.own.chosen = ""
	s.setPref(func(st *settings.Settings) { st.Background.Blur = 0 })
	tt := ui.NewTesterWith(func() {
		s.ground(ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(s.lk.bg)))
	}, 128, 72, ui.TesterOptions{Preferences: prefs})
	tt.Frame()
	drain(s)
	tt.Frame()
	tt.Advance(time.Second)
	return tt
}

// middle is the colour of the middle of the window.
func middle(tt *ui.Tester) color.RGBA {
	img := tt.Image()
	return img.RGBAAt(img.Rect.Dx()/2, img.Rect.Dy()/2)
}

// TestOwnPictureIsTheGround lays the picture behind the window, dimmed by
// the ground's colour as the setting says, keeps muted text readable over a
// bright one by dimming it further, and shows the theme's ground again
// once it is off.
func TestOwnPictureIsTheGround(t *testing.T) {
	s := newTestShell(t)
	wear(s, "mix", nil)
	tt := pictureBehind(t, s, pictureFile(t, "dark.png", 0, color.RGBA{40, 40, 40, 255}), ui.Preferences{})
	// 40% of the black ground over 40.
	if got := middle(tt); got.R < 22 || got.R > 26 {
		t.Errorf("a grey picture shows as %v, want about 24", got)
	}
	s.setPref(func(st *settings.Settings) { st.Background.Dim = 0 })
	tt.Frame()
	if got := middle(tt); got.R < 38 || got.R > 42 {
		t.Errorf("with no dim it shows as %v, want about 40", got)
	}
	// Muted text reads over the brightest part, whatever the slider says.
	tt = pictureBehind(t, s, pictureFile(t, "bright.png", 0, color.RGBA{255, 255, 255, 255}), ui.Preferences{})
	s.setPref(func(st *settings.Settings) { st.Background.Dim = 10 })
	tt.Frame()
	held := s.pictureDim(s.own.main.built)
	if held <= 10 {
		t.Fatalf("a white picture is dimmed to %v%%", held)
	}
	g := inksOf(&s.lk)
	if !g.readOn(mix(color.NRGBA{255, 255, 255, 255}, g.bg, held/100)) {
		t.Errorf("the muted text doesn't read over the white picture at %v%%", held)
	}
	s.setPref(func(st *settings.Settings) { st.Background.On = false })
	tt.Frame()
	if got := middle(tt); got.R != 0 {
		t.Errorf("with the picture off the ground shows %v", got)
	}
}

// TestOwnPicturePanels makes the panels as translucent as Panels says while
// the picture shows, and leaves them as the theme makes them otherwise.
func TestOwnPicturePanels(t *testing.T) {
	s := newTestShell(t)
	fill := style.RGB(11, 11, 11)
	if got := s.panelFill(fill); got != fill {
		t.Errorf("without a picture a panel is %v", got)
	}
	pictureBehind(t, s, pictureFile(t, "p.png", 0, color.RGBA{50, 90, 130, 255}), ui.Preferences{})
	if got := s.panelFill(fill); got.A != 179 {
		t.Errorf("at 70%% a panel is %v", got)
	}
	s.setPref(func(st *settings.Settings) { st.Background.Panels = 100 })
	if got := s.panelFill(fill); got.A != 255 {
		t.Errorf("at 100%% a panel is %v", got)
	}
}

// TestOwnPictureMiniPlayer leaves the mini player the theme's ground when
// In the mini player is off.
func TestOwnPictureMiniPlayer(t *testing.T) {
	s := newTestShell(t)
	pictureBehind(t, s, pictureFile(t, "m.png", 0, color.RGBA{50, 90, 130, 255}), ui.Preferences{})
	tt := partTester(t, s, func() {
		s.groundOf(ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(s.lk.bg)), true)
	}, 128, 72)
	tt.Frame()
	tt.Advance(time.Second)
	if middle(tt).B == 0 {
		t.Error("the mini player shows no picture")
	}
	s.setPref(func(st *settings.Settings) { st.Background.MiniPlayer = false })
	tt.Frame()
	if got := middle(tt); got.B != 0 {
		t.Errorf("the mini player shows %v with the setting off", got)
	}
}

// TestOwnPictureMissing forgets a copy that isn't there at start, and says
// why in its group.
func TestOwnPictureMissing(t *testing.T) {
	s := newTestShell(t)
	s.setPref(func(st *settings.Settings) { st.Background.File = "picture-0123456789ab.png" })
	tt := partTester(t, s, func() {
		s.ground(ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(s.lk.bg)))
	}, 128, 72)
	tt.Frame()
	drain(s)
	if s.set.Background.File != "" || s.own.gone == "" {
		t.Errorf("the missing copy is kept: %q, %q", s.set.Background.File, s.own.gone)
	}
}

// TestOwnGIFMoves plays a GIF's frames at their delays, holds the first
// under reduced motion, and asks for no frame once the ground isn't painted.
func TestOwnGIFMoves(t *testing.T) {
	red, blue := color.RGBA{200, 0, 0, 255}, color.RGBA{0, 0, 200, 255}
	s := newTestShell(t)
	tt := pictureBehind(t, s, pictureFile(t, "m.gif", 10, red, blue), ui.Preferences{})
	s.setPref(func(st *settings.Settings) { st.Background.Dim = 0 })
	// Every frame is drawn beside the main thread, which delivers them to
	// the next frame.
	until(t, s, tt, "every frame", func() bool { return s.own.main.built != nil && s.own.main.built.full })
	if b := s.own.main.built; len(b.r.Frames) != 2 {
		t.Fatalf("the frames didn't come: %+v", b)
	}
	seen := map[uint8]bool{}
	for range 12 {
		tt.Advance(60 * time.Millisecond)
		g := middle(tt)
		seen[g.R] = true
	}
	if len(seen) < 2 {
		t.Errorf("the GIF stood still: %v", seen)
	}
	s = newTestShell(t)
	still := pictureBehind(t, s, pictureFile(t, "m.gif", 10, red, blue), ui.Preferences{ReduceMotion: true})
	s.setPref(func(st *settings.Settings) { st.Background.Dim = 0 })
	until(t, s, still, "every frame", func() bool { return s.own.main.built != nil && s.own.main.built.full })
	first := middle(still)
	still.Advance(500 * time.Millisecond)
	if got := middle(still); got != first || still.FrameRequested() {
		t.Errorf("under reduced motion the GIF moved from %v to %v", first, got)
	}
}

// TestChooseBackgroundFromSettings chooses a picture in Settings ›
// Appearance, keeps its copy in the data folder, shows Change… and Remove
// for it, and finds the group by "wallpaper".
func TestChooseBackgroundFromSettings(t *testing.T) {
	s := newTestShell(t)
	path := pictureFile(t, "wall.png", 0, color.RGBA{10, 80, 160, 255})
	saved := openFileDialog
	openFileDialog = func(mygo.OpenDialogOptions) ([]string, error) { return []string{path}, nil }
	t.Cleanup(func() { openFileDialog = saved })
	tt := tester(t, s)
	show(s, tt, "/settings/appearance")
	click(t, s, tt, "Choose picture…")
	until(t, s, tt, "the picture", func() bool { return s.set.Background.File != "" })
	if !settings.ValidBackgroundFile(s.set.Background.File) || s.svc.Preferences.Get().Background.File != s.set.Background.File {
		t.Fatalf("no picture kept: %q", s.set.Background.File)
	}
	if _, err := os.Stat(s.svc.System.BackgroundFile(s.set.Background.File)); err != nil {
		t.Errorf("no copy in the data folder: %v", err)
	}
	tt.Frame()
	tt.Advance(time.Second)
	for _, want := range []string{"Change…", "Remove", "Blur", "Panels"} {
		if !tt.HasText(want) {
			t.Errorf("Settings › Appearance lacks %q: %q", want, tt.Texts())
		}
	}
	for _, q := range []string{"wallpaper", "photo", "background"} {
		show(s, tt, settingsPath("", q))
		if !tt.HasText("Blur") {
			t.Errorf("searching %q doesn't find the group: %q", q, tt.Texts())
		}
	}
	s.removeBackground()
	if s.set.Background.File != "" {
		t.Error("Remove kept the picture")
	}
	if entries, _ := os.ReadDir(filepath.Dir(s.svc.System.BackgroundFile("picture-0123456789ab.png"))); len(entries) != 0 {
		t.Errorf("Remove left %d files", len(entries))
	}
}

// TestOwnPictureShowsAsItComes shows the picture behind the window, and
// through its panels, as soon as it is read, a GIF's beside the main
// thread: with nothing else changing, the window is what it is made anew.
func TestOwnPictureShowsAsItComes(t *testing.T) {
	red, blue := color.RGBA{200, 0, 0, 255}, color.RGBA{0, 0, 200, 255}
	for _, c := range []struct {
		file    string
		layout  settings.Layout
		colours []color.RGBA
	}{
		{"m.png", settings.LayoutTiles, []color.RGBA{red}},
		{"m.gif", settings.LayoutTiles, []color.RGBA{red, blue}},
		{"m.png", settings.LayoutExpressive, []color.RGBA{red}},
	} {
		file, colours := c.file, c.colours
		s := newTestShell(t)
		s.setPref(func(st *settings.Settings) { st.Layout = c.layout })
		s.restyle()
		tt := testerOf(t, s, 1000, 700)
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		settle(tt)
		plain := tt.Image()
		name, _, err := s.svc.System.ChooseBackground(pictureFile(t, file, 10, colours...))
		if err != nil {
			t.Fatal(err)
		}
		s.update(func() { s.useBackground(name) })
		until(t, s, tt, "the picture of "+file, func() bool { return s.own.main.built != nil && s.own.main.built.full })
		settle(tt)
		got := tt.Image()
		s.layout.Set(s.layout.Peek() + 1)
		settle(tt)
		want := tt.Image()
		at := func(img *image.RGBA, x, y int) color.RGBA { return img.RGBAAt(x, y) }
		for what, p := range map[string]image.Point{"the page": {960, 400}, "the sidebar": {4, 400}, "the player bar": {floatMargin + 3, 660}} {
			if at(want, p.X, p.Y) == at(plain, p.X, p.Y) {
				t.Errorf("%s: %s shows nothing of the picture: %v", file, what, at(want, p.X, p.Y))
			}
			if g, w := at(got, p.X, p.Y), at(want, p.X, p.Y); g != w {
				t.Errorf("%s: %s is %v until it is made again, not %v", file, what, g, w)
			}
		}
	}
}

// TestOwnPictureShowsThroughParts shows the picture, as it comes, through a
// row pinned over a page, as the ground around it does, and through an open
// dialog.
func TestOwnPictureShowsThroughParts(t *testing.T) {
	s := newTestShell(t)
	parts := func() *ui.Tester {
		tt := partTester(t, s, func() {
			root := ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(s.lk.bg))
			s.ground(root)
			root.Children(func() {
				s.groundOn(ui.Row().Style(style.Width(style.Fill), style.Height(40)))
				s.frosted(ui.Column()).Style(style.Width(style.Fill), style.Height(40))
			})
		}, 128, 120)
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		settle(tt)
		return tt
	}
	at := func(tt *ui.Tester, y int) color.RGBA { return tt.Image().RGBAAt(64, y) }
	tt := parts()
	plain := at(tt, 60)
	name, _, err := s.svc.System.ChooseBackground(pictureFile(t, "m.png", 0, color.RGBA{200, 0, 0, 255}))
	if err != nil {
		t.Fatal(err)
	}
	s.update(func() { s.useBackground(name) })
	until(t, s, tt, "the picture", func() bool { return s.own.main.built != nil })
	settle(tt)
	if row, ground := at(tt, 20), at(tt, 100); row != ground {
		t.Errorf("the pinned row is %v on a ground of %v", row, ground)
	}
	if got, want := at(tt, 60), at(parts(), 60); got != want || got == plain {
		t.Errorf("the dialog is %v until it is made again, not %v; without the picture %v", got, want, plain)
	}
}

// framesHeld holds back every frame of the GIFs drawn from here on, until
// the function it returns lets them come.
func framesHeld(t *testing.T) (come func()) {
	gate, draw := make(chan struct{}), everyFrame
	everyFrame = func(cp *ownbg.Copy, key ownKey) (*ownbg.Rendered, error) {
		<-gate
		return draw(cp, key)
	}
	come = sync.OnceFunc(func() { close(gate) })
	t.Cleanup(func() {
		come()
		everyFrame = draw
	})
	return come
}

// TestOwnGIFMovesOnceItsFramesCome plays a GIF whose frames come long after
// its first one shows, as a big one's do, with nothing else painting.
func TestOwnGIFMovesOnceItsFramesCome(t *testing.T) {
	come := framesHeld(t)
	s := newTestShell(t)
	tt := pictureBehind(t, s, pictureFile(t, "m.gif", 10, color.RGBA{200, 0, 0, 255}, color.RGBA{0, 0, 200, 255}), ui.Preferences{})
	s.setPref(func(st *settings.Settings) { st.Background.Dim = 0 })
	until(t, s, tt, "the first frame", func() bool { return s.own.main.built != nil })
	settle(tt)
	if s.own.main.built.full {
		t.Fatal("every frame is there already")
	}
	come()
	until(t, s, tt, "every frame", func() bool { return s.own.main.built.full })
	seen := map[uint8]bool{}
	for range 12 {
		tt.Advance(60 * time.Millisecond)
		seen[middle(tt).R] = true
	}
	if len(seen) < 2 {
		t.Errorf("the GIF stands still once its frames came: %v", seen)
	}
}

// TestSliderHeldAsFramesCome drags Contrast while a GIF's frames, drawn
// again for the Blur just set, come: the drag goes on.
func TestSliderHeldAsFramesCome(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 3600)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	show(s, tt, "/settings/appearance")
	name, _, err := s.svc.System.ChooseBackground(pictureFile(t, "m.gif", 10, color.RGBA{200, 0, 0, 255}, color.RGBA{0, 0, 200, 255}))
	if err != nil {
		t.Fatal(err)
	}
	s.update(func() { s.useBackground(name) })
	until(t, s, tt, "every frame", func() bool { return s.own.main.built != nil && s.own.main.built.full })
	settle(tt)
	come := framesHeld(t)
	s.setPref(func(st *settings.Settings) { st.Background.Blur = 30 })
	until(t, s, tt, "the frames to be drawn again", func() bool { return s.own.main.busy })
	settle(tt)
	var b ui.Rect
	for _, a := range tt.AccessAll() {
		if a.Name == locales.BackgroundContrast() && a.Max > 0 {
			b = a.Bounds
		}
	}
	if b.W == 0 {
		t.Fatalf("no Contrast slider: %q", tt.Texts())
	}
	y := b.Y + b.H/2
	tt.PressButton(ui.Point{X: b.X + 2, Y: y}, 0, 1)
	tt.Frame()
	tt.MoveTo(ui.Point{X: b.X + b.W*0.3, Y: y})
	tt.Frame()
	come()
	// Not until, whose drain has the window follow the settings, which a
	// drag saves only as it ends.
	for deadline := time.Now().Add(5 * time.Second); s.own.main.busy; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the frames never came")
		}
		tt.Frame()
	}
	settle(tt)
	end := ui.Point{X: b.X + b.W - 2, Y: y}
	tt.MoveTo(end)
	tt.Frame()
	if got := s.set.Background.Contrast; got != settings.BackgroundLevelMax {
		t.Errorf("the drag stopped at %d as the frames came, not %d", got, settings.BackgroundLevelMax)
	}
	tt.ReleaseButton(end, 0)
}

// TestDimNoteFollowsTheDrawing holds the note under Dim, which says how far
// the picture is dimmed to keep the text readable, to the picture as drawn
// brighter.
func TestDimNoteFollowsTheDrawing(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 3600)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	show(s, tt, "/settings/appearance")
	name, _, err := s.svc.System.ChooseBackground(pictureFile(t, "g.png", 0, color.RGBA{120, 120, 120, 255}))
	if err != nil {
		t.Fatal(err)
	}
	s.update(func() { s.useBackground(name) })
	until(t, s, tt, "the picture", func() bool { return s.own.main.built != nil })
	was := 0
	for _, bright := range []int{100, 150} {
		s.setPref(func(st *settings.Settings) { st.Background.Dim, st.Background.Brightness = 0, bright })
		drain(s)
		settle(tt)
		drain(s)
		settle(tt)
		held := int(s.pictureDim(s.own.main.built) + 0.5)
		if held <= was {
			t.Fatalf("at a brightness of %d%% the picture is held at %d%%, after %d%%", bright, held, was)
		}
		if want := locales.BackgroundDimDescription() + " " + locales.BackgroundDimHeld(held); !tt.HasText(want) {
			t.Errorf("at a brightness of %d%% Settings lacks %q", bright, want)
		}
		was = held
	}
}
