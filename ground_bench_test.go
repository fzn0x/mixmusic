package main

import (
	"image/color"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// BenchmarkGround times a frame of the home page as it scrolls over the
// grounds of the themes that paint one under the whole window, and over
// Mix's, which paints none, for a measure: a ground that shades the
// window many times over makes every frame slow to draw (#325).
func BenchmarkGround(b *testing.B) {
	for _, theme := range []string{"mix", "aurora", "glasshouse", "glass-dark", "greenroom", "sakura", "terminal", "anime", "mochi"} {
		b.Run(theme, func(b *testing.B) {
			s := newTestShell(b)
			wear(s, theme, nil)
			tt := testerOf(b, s, 1280, 820)
			s.loads["home:youtube"] = &loaded[[]media.Shelf]{done: true, value: shelves(10, 25)}
			show(s, tt, "/")
			scrollFrames(b, tt)
		})
	}
}

// BenchmarkGroundPicture times the same frame over the picture of the
// user's own, a still and a GIF, which should stay within a tenth of Mix's
// time (#667).
func BenchmarkGroundPicture(b *testing.B) {
	red, blue := color.RGBA{200, 40, 40, 255}, color.RGBA{40, 40, 200, 255}
	for name, file := range map[string]string{"picture": pictureFile(b, "a.png", 0, red), "gif": pictureFile(b, "a.gif", 4, red, blue, red, blue)} {
		b.Run(name, func(b *testing.B) {
			s := newTestShell(b)
			wear(s, "mix", nil)
			bg, _, err := s.svc.System.ChooseBackground(file)
			if err != nil {
				b.Fatal(err)
			}
			s.useBackground(bg)
			tt := testerOf(b, s, 1280, 820)
			s.loads["home:youtube"] = &loaded[[]media.Shelf]{done: true, value: shelves(10, 25)}
			show(s, tt, "/")
			time.Sleep(200 * time.Millisecond)
			drain(s)
			scrollFrames(b, tt)
		})
	}
}
