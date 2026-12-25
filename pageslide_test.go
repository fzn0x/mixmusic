package main

import (
	"image"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// TestPagesKeepTheGround has the ground of the Glass layout stay behind the
// pages as they change, on a computer and on a phone: a page that slid hid it
// under the theme's flat background until it was there, and the window went
// dark and lit up again.
func TestPagesKeepTheGround(t *testing.T) {
	for _, c := range []struct {
		name  string
		phone bool
		w, h  int
		page  image.Rectangle
	}{
		{"computer", false, 1280, 820, image.Rect(1230, 60, 1275, 700)},
		{"phone", true, 390, 844, image.Rect(0, 90, 390, 640)},
	} {
		t.Run(c.name, func(t *testing.T) {
			defer func(was bool) { onPhone = was }(onPhone)
			onPhone = c.phone
			s := glassShell(t, "glass-dark", false)
			s.phone.on = c.phone
			s.setPref(func(st *settings.Settings) { st.NowPlayingGround = settings.GroundMoving })
			base := coverServer(t, s)
			song := testTracks[0]
			song.Artwork = []media.Image{{URL: base + "/cover/3.png", Width: 300, Height: 300}}
			list := longPlaylist(s, "yt:PLlong", "Late night drive", 40)
			tt := testerOf(t, s, c.w, c.h)
			s.p.PlayTracks([]media.Track{song}, 0)
			s.settle(t, func(st player.State) bool { return st.Playing })
			drain(s)
			tt.Frame()
			tt.Advance(2 * time.Second)
			artCame(s, tt)
			tt.Advance(2 * time.Second)
			// Paused, the cover holds still: only the pages move.
			s.p.Pause()
			s.settle(t, func(st player.State) bool { return !st.Playing })
			drain(s)
			tt.Advance(6 * time.Second)
			light := func() float64 {
				img, sum, n := tt.Image(), 0, 0
				for y := c.page.Min.Y; y < c.page.Max.Y; y += 3 {
					for x := c.page.Min.X; x < c.page.Max.X; x += 3 {
						p := img.RGBAAt(x, y)
						sum, n = sum+int(p.R)+int(p.G)+int(p.B), n+1
					}
				}
				return float64(sum) / float64(3*n)
			}
			changes := func(what string, change func()) {
				t.Helper()
				was, least := light(), 255.0
				change()
				drain(s)
				for range 30 {
					least = min(least, light())
					tt.Advance(16 * time.Millisecond)
					drain(s)
				}
				tt.Advance(2 * time.Second)
				if is := light(); least < 0.85*min(was, is) {
					t.Errorf("%s: the page goes from a light of %.0f to %.0f through %.0f", what, was, is, least)
				}
			}
			changes("to a playlist", func() { s.navigate(playlistPath(list.ID)) })
			changes("back", func() { s.router.Back() })
			changes("to the settings", func() { s.navigate("/settings") })
			if !c.phone {
				changes("to Now playing", func() { s.navigate("/now-playing") })
			}
		})
	}
}
