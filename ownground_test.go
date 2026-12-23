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
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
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
	s.setPref(func(st *settings.Settings) { st.Background.Blur = 0 })
	tt := ui.NewTesterWith(func() {
		// TODO(mygo 1.0): .Background(s.lk.bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		s.ground(ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(s.lk.bg)))
	}, 128, 72, ui.TesterOptions{Preferences: prefs})
	tt.Frame()
	s.drain()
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
	tt := ui.NewTester(func() {
		// TODO(mygo 1.0): .Background(s.lk.bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
	tt := ui.NewTester(func() {
		// TODO(mygo 1.0): .Background(s.lk.bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		s.ground(ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(s.lk.bg)))
	}, 128, 72)
	tt.Frame()
	s.drain()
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
	for range 50 {
		time.Sleep(10 * time.Millisecond)
		s.drain()
		tt.Frame()
		if s.own.main.built != nil && s.own.main.built.full {
			break
		}
	}
	if b := s.own.main.built; b == nil || !b.full || len(b.r.Frames) != 2 {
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
	for range 50 {
		time.Sleep(10 * time.Millisecond)
		s.drain()
		still.Frame()
		if b := s.own.main.built; b != nil && b.full {
			break
		}
	}
	first := middle(still)
	still.Advance(500 * time.Millisecond)
	if got := middle(still); got != first || still.FramePending() {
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
	for range 100 {
		time.Sleep(10 * time.Millisecond)
		s.drain()
		if s.set.Background.File != "" {
			break
		}
	}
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
