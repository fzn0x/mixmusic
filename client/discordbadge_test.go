package main

import (
	"image/color"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
)

// TestDiscordBadgeIcons draws the preview's badges of Spotify and YouTube
// Music as tools/discordbadges draws them for Discord (#1874): each its
// service's icon, filling the badge, with its cut-outs, Spotify's waves in
// black and YouTube Music's ring and play in white, square as a large
// picture and round as a small one.
func TestDiscordBadgeIcons(t *testing.T) {
	const size = 96
	tt := ui.NewTester(func() {
		ui.Column().Children(func() {
			discordBadgeBox("spotify", app.BadgeSpotify, "Spotify badge", size, false)
			discordBadgeBox("youtube", app.BadgeYouTube, "YouTube Music badge", size, true)
		})
	}, size, 2*size)
	t.Cleanup(tt.Close)
	tt.Frame()
	img := tt.Image()
	var (
		green, red   = style.RGB(0x1e, 0xd7, 0x60), style.RGB(0xff, 0x00, 0x00)
		black, white = style.RGB(0, 0, 0), style.RGB(0xff, 0xff, 0xff)
	)
	type point struct {
		x, y float32 // in the icon's view, 24 across
		want style.Color
	}
	for _, c := range []struct {
		label  string
		points []point
	}{
		{"Spotify badge", []point{
			{0.3, 0.3, discordBadgeGround}, {12, 3, green}, {1.5, 12, green}, {12, 9.6, green}, {12, 18, green},
			{12, 7.5, black}, {12, 11.5, black}, {12, 15.3, black},
		}},
		{"YouTube Music badge", []point{
			{12, 3, red}, {1.5, 12, red}, {7.5, 12, red},
			{12, 12 - 6.67, white}, {12 + 6.67, 12, white}, {11.7, 12, white},
		}},
	} {
		r, ok := tt.Find(c.label)
		if !ok {
			t.Fatalf("no badge is named %q", c.label)
		}
		if r.W != size || r.H != size {
			t.Errorf("%s is at %v", c.label, r)
		}
		for _, p := range c.points {
			got := img.RGBAAt(int(r.X+p.x*size/24), int(r.Y+p.y*size/24))
			if !badgeInk(got, p.want) {
				t.Errorf("%s at (%g, %g) is %v, want %v", c.label, p.x, p.y, got, p.want)
			}
		}
	}
}

// badgeInk tells whether got is want, but for a few steps of each channel.
func badgeInk(got color.RGBA, want style.Color) bool {
	d := func(a, b uint8) bool { return max(a, b)-min(a, b) <= 8 }
	return d(got.R, want.R) && d(got.G, want.G) && d(got.B, want.B)
}
