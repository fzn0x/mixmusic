package main

import (
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// lightIn is how light the part r of the window is, of 255.
func lightIn(tt *ui.Tester, r image.Rectangle) float64 {
	img, sum, n := tt.Image(), 0, 0
	for y := r.Min.Y; y < r.Max.Y; y += 3 {
		for x := r.Min.X; x < r.Max.X; x += 3 {
			p := img.RGBAAt(x, y)
			sum, n = sum+int(p.R)+int(p.G)+int(p.B), n+1
		}
	}
	return float64(sum) / float64(3*n)
}

// keepsLight has the part r of the window as light as it is before change and
// after it, in every frame between.
func keepsLight(t *testing.T, s *shell, tt *ui.Tester, r image.Rectangle, what string, change func()) {
	t.Helper()
	was, least := lightIn(tt, r), 255.0
	change()
	drain(s)
	for range 30 {
		least = min(least, lightIn(tt, r))
		tt.Advance(16 * time.Millisecond)
		drain(s)
	}
	tt.Advance(2 * time.Second)
	if is := lightIn(tt, r); least < 0.85*min(was, is) {
		t.Errorf("%s: the page goes from a light of %.0f to %.0f through %.0f", what, was, is, least)
	}
}

// coverPlays plays a song whose cover the ground moves, and pauses it once it
// shows: then only the pages move.
func coverPlays(t *testing.T, s *shell, tt *ui.Tester) {
	t.Helper()
	song := testTracks[0]
	song.Artwork = []media.Image{{URL: coverServer(t, s) + "/cover/3.png", Width: 300, Height: 300}}
	s.p.PlayTracks([]media.Track{song}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	drain(s)
	tt.Frame()
	tt.Advance(2 * time.Second)
	artCame(s, tt)
	tt.Advance(2 * time.Second)
	s.p.Pause()
	s.settle(t, func(st player.State) bool { return !st.Playing })
	drain(s)
	tt.Advance(6 * time.Second)
	if s.coverGround.moving.cur == nil {
		t.Fatal("no moving cover shows behind the pages")
	}
}

// asPhone has the test's shells be a phone's until it ends.
func asPhone(t *testing.T) {
	was := onPhone
	onPhone = true
	t.Cleanup(func() { onPhone = was })
}

// ownPicture has a grey picture of the user's own behind the app.
func ownPicture(t *testing.T, s *shell, tt *ui.Tester) {
	t.Helper()
	name, _, err := s.svc.System.ChooseBackground(pictureFile(t, "grey.png", 0, color.RGBA{120, 120, 160, 255}))
	if err != nil {
		t.Fatal(err)
	}
	s.useBackground(name)
	drain(s)
	tt.Frame()
	tt.Advance(3 * time.Second)
	drain(s)
}

// besidePages is where a window 1280 by 820 shows the ground alone, at the end
// of its pages: their cards are lighter than it.
var besidePages = image.Rect(1260, 60, 1275, 700)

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
		{"computer", false, 1280, 820, besidePages},
		{"phone", true, 390, 844, image.Rect(0, 90, 390, 640)},
	} {
		t.Run(c.name, func(t *testing.T) {
			if c.phone {
				asPhone(t)
			}
			s := glassShell(t, "glass-dark", false)
			s.phone.on = c.phone
			s.setPref(func(st *settings.Settings) { st.GlassGround = settings.GroundMoving })
			list := longPlaylist(s, "yt:PLlong", "Late night drive", 40)
			tt := testerOf(t, s, c.w, c.h)
			coverPlays(t, s, tt)
			home := lightIn(tt, c.page)
			keepsLight(t, s, tt, c.page, "to a playlist", func() { s.navigate(playlistPath(list.ID)) })
			keepsLight(t, s, tt, c.page, "back", func() { s.router.Back() })
			keepsLight(t, s, tt, c.page, "to the settings", func() { s.navigate("/settings") })
			if c.phone {
				return
			}
			keepsLight(t, s, tt, c.page, "to Now playing", func() { s.navigate("/now-playing") })
			// It is veiled there as on the others, not lighter.
			if is := lightIn(tt, c.page); is < 0.9*home || is > 1.1*home {
				t.Errorf("the ground has a light of %.0f on Now playing, and of %.0f on Home", is, home)
			}
		})
	}
}

// TestOldPagesKeepTheGround has pages made before a ground came keep it as
// Back shows them again: as a song starts, or as a picture is chosen.
func TestOldPagesKeepTheGround(t *testing.T) {
	page := besidePages
	t.Run("a song started", func(t *testing.T) {
		s := glassShell(t, "mix", false)
		s.setPref(func(st *settings.Settings) { st.GlassGround = settings.GroundMoving })
		list := longPlaylist(s, "yt:PLlong", "Late night drive", 40)
		tt := testerOf(t, s, 1280, 820)
		s.navigate(playlistPath(list.ID))
		drain(s)
		tt.Advance(2 * time.Second)
		coverPlays(t, s, tt)
		keepsLight(t, s, tt, page, "back", func() { s.router.Back() })
	})
	t.Run("a picture chosen", func(t *testing.T) {
		s := newTestShell(t)
		wear(s, "mix", nil)
		tt := testerOf(t, s, 1280, 820)
		s.navigate("/settings/appearance")
		drain(s)
		tt.Advance(2 * time.Second)
		ownPicture(t, s, tt)
		keepsLight(t, s, tt, image.Rect(300, 60, 900, 700), "back", func() { s.router.Back() })
	})
}

// TestBackGestureKeepsTheGround has the ground stay behind both pages of a
// phone while a finger goes back, on a page that moves by itself too, as one
// that loads, and as the gesture is let go of.
func TestBackGestureKeepsTheGround(t *testing.T) {
	asPhone(t)
	s := newTestShell(t)
	s.phone.on = true
	wear(s, "mix", nil)
	s.loads["playlist:yt:PLslow"] = &loaded[media.Playlist]{}
	list := longPlaylist(s, "yt:PLlong", "Late night drive", 40)
	tt := testerOf(t, s, 390, 844)
	ownPicture(t, s, tt)
	page := image.Rect(260, 116, 388, 148) // beside the heading, where the ground shows
	for _, path := range []string{playlistPath(list.ID), playlistPath("yt:PLslow")} {
		s.navigate(path)
		drain(s)
		tt.Advance(4 * time.Second)
		was, least := lightIn(tt, page), 255.0
		frames := func(n int) {
			for range n {
				tt.Advance(16 * time.Millisecond)
				drain(s)
				least = min(least, lightIn(tt, page))
			}
		}
		g := s.router.BeginBack()
		g.Update(0.1)
		frames(5)
		g.Update(0.2)
		frames(5)
		g.Cancel()
		frames(20)
		if least < 0.85*was {
			t.Errorf("%s: a gesture going back takes the page from a light of %.0f to %.0f", path, was, least)
		}
		g = s.router.BeginBack()
		g.Update(0.3)
		frames(3)
		g.Finish()
		frames(20)
		if least < 0.85*min(was, lightIn(tt, page)) {
			t.Errorf("%s: going back by a gesture takes the page from a light of %.0f to %.0f", path, was, least)
		}
		tt.Advance(2 * time.Second)
	}
}

// TestPagesPaintTheGroundOnce has a ground that lets some of the theme's
// background through, as Greenroom's wash, lie behind a phone's page once: at
// first, after the pages slid, and as the page is painted again.
func TestPagesPaintTheGroundOnce(t *testing.T) {
	asPhone(t)
	for _, theme := range []string{"greenroom", "anime"} {
		s := newTestShell(t)
		s.phone.on = true
		wear(s, theme, nil)
		list := longPlaylist(s, "yt:PLlong", "Late night drive", 40)
		tt := testerOf(t, s, 390, 844)
		tt.Advance(3 * time.Second)
		side := image.Rect(0, 60, 12, 640) // nothing but the ground
		was := lightIn(tt, side)
		for _, path := range []string{"/library", playlistPath(list.ID)} {
			s.navigate(path)
			drain(s)
			tt.Advance(16 * time.Millisecond)
			for range 20 {
				tt.Advance(16 * time.Millisecond)
			}
			tt.Advance(2 * time.Second)
			slid := lightIn(tt, side)
			tt.Scroll(pt(200, 400), 0, 1)
			tt.Advance(time.Second)
			if again := lightIn(tt, side); slid < again-0.5 || slid > again+0.5 || slid < was-0.5 || slid > was+0.5 {
				t.Errorf("%s, %s: the ground has a light of %.1f at first, %.1f after the slide and %.1f painted again", theme, path, was, slid, again)
			}
		}
	}
}
