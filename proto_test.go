package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestProto draws Selawik and the icons, for a look at how MyGo renders
// them, when MIXMUSIC_RENDER names a folder.
func TestProto(t *testing.T) {
	dir := os.Getenv("MIXMUSIC_RENDER")
	if dir == "" {
		t.Skip("MIXMUSIC_RENDER names no folder")
	}
	registerFonts()
	bg, ink, accent := s.Hex("#000000"), s.Hex("#ffffff"), s.Hex("#00bde3")
	view := func() {
		c := ui.Current()
		th := *ui.DarkTheme()
		th.Background, th.Text, th.Accent, th.Font = bg, ink, accent, face
		c.SetTheme(&th)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(bg), s.Padding(24), s.Gap(16)).Children(func() {
			ui.Text("home").Style(s.FontSize(96), s.FontWeight(300), s.LetterSpacing(-0.045*96), s.TextColor(ink))
			ui.Row().Style(s.Gap(24)).Children(func() {
				for _, w := range []int{300, 400, 600, 700} {
					// TODO(mygo 1.0): .FontWeight(w) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Textf("Selawik %d", w).Style(s.FontSize(22), s.FontWeight(s.Weight(w)), s.TextColor(ink))
				}
				ui.Text("Semilight").Style(s.Font(faceSemilight), s.FontSize(22), s.TextColor(ink))
			})
			ui.Row().Style(s.Gap(12)).Children(func() {
				for _, n := range []string{"home", "search", "compass", "library", "stats", "store", "settings", "play", "pause", "shuffle", "repeat", "heart", "queue", "lyrics", "volume"} {
					// TODO(mygo 1.0): .Border(ink.Alpha(0.85)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(s.Width(42), s.Height(42), s.BorderWidth(2), s.BorderColor(ink.Alpha(0.85)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Icon(icon(n)).Style(s.FontSize(20), s.TextColor(ink))
					})
				}
			})
			ui.Row().Style(s.Gap(12)).Children(func() {
				ui.Box().Style(s.Width(42), s.Height(42), s.Background(accent), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Icon(icon("home")).Style(s.FontSize(20), s.TextColor(bg))
				})
				ui.Text("home").Style(s.FontSize(17), s.Font(faceSemilight), s.TextColor(accent))
				ui.Text("Ünïcødé — 日本語 — 3:28").Style(s.FontSize(15), s.TextColor(ink))
			})
		})
	}
	img := ui.Render(view, 900, 320, 1)
	f, err := os.Create(filepath.Join(dir, "proto.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}
