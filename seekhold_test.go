package main

import (
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// quietTrack's stream sounds only once a test tells its time (testStream).
var quietTrack = testTrack("yt:quiet1", "Held back", "M83", "Hurry Up, We're Dreaming", media.SourceYouTube)

// seekSheet is an Android phone's window, w by h, with the system's bars
// when insets is set, playing track, its now playing sheet open: and the
// sheet's seek bar.
func seekSheet(t *testing.T, w, h int, insets bool, track media.Track) (*shell, *ui.Tester, ui.Rect) {
	t.Helper()
	asDevice(t, "android", w, h)
	s := newTestShell(t)
	s.p.PlayTracks([]media.Track{track}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	s.p.Time(250*time.Millisecond, 0)
	s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
	tt := testerOf(t, s, w, h)
	if insets {
		tt.SetInsets(24, 0, 48, 0)
	}
	s.openNowSheet()
	tt.Frame()
	settle(tt)
	bar, ok := tt.Find(locales.PlayerSeek())
	if !ok {
		t.Fatalf("the sheet has no seek bar: %q", tt.Texts())
	}
	return s, tt, bar
}

// dragAcross presses the seek bar at (x, y) and drags it across by 48 DIPs.
func dragAcross(tt *ui.Tester, x, y float32) {
	tt.FingerDown(x, y)
	for i := float32(1); i <= 4; i++ {
		tt.FingerMove(x+i*12, y)
		tt.Advance(16 * time.Millisecond)
	}
}

// breakStream has the stream of the track that plays break off, and
// returns, once the track loads again, the source it played from.
func breakStream(t *testing.T, s *shell, tt *ui.Tester) *player.Source {
	t.Helper()
	was := s.p.State().Source
	s.p.Error(errors.New("the stream broke off"))
	s.settle(t, func(st player.State) bool { return st.Loading })
	tt.Frame()
	return was
}

// soundAgain waits for the stream that broke off from was to be found
// again, as the player tries it after a second, and has it sound.
func soundAgain(t *testing.T, s *shell, tt *ui.Tester, was *player.Source) {
	t.Helper()
	s.settle(t, func(st player.State) bool { return st.Source != nil && st.Source != was })
	s.p.Time(s.p.State().Position+500*time.Millisecond, 0)
	s.settle(t, func(st player.State) bool { return !st.Loading })
	for range 3 {
		tt.Frame()
		s.drain()
	}
}

// TestPhoneSeekHoldsTheFinger keeps a finger dragging the now playing
// sheet's seek bar back and forth on it, a little down or up as a thumb
// goes, until it lifts, where it seeks (#1222). Back over where it went
// down, a little down or up, the finger went to the sheet, which went down
// with it, or on a shorter phone to the page, which scrolled: the drag
// ended, and the bar went back to where the track played. A finger that
// goes down or up from the bar at first still takes the sheet down, or
// scrolls the page.
func TestPhoneSeekHoldsTheFinger(t *testing.T) {
	for _, d := range []struct {
		name   string
		w, h   int
		insets bool
		dy     float32
	}{
		{"a tall phone, in the sheet", 393, 873, false, 1},
		{"a short phone, on a page that scrolls", 360, 560, true, -1},
	} {
		t.Run(d.name, func(t *testing.T) {
			s, tt, bar := seekSheet(t, d.w, d.h, d.insets, testTracks[0])
			x, y := bar.X+bar.W/2, bar.Y+bar.H/2
			tt.FingerDown(x, y)
			mid := s.seekTo
			// Across, back over where it went down and past it, and across
			// again, a little further down, or up, all along.
			var at float64
			for _, p := range [][2]float32{{12, 2}, {24, 4}, {48, 6}, {24, 8}, {2, 12}, {-24, 12}, {-48, 12}, {-10, 14}, {60, 14}} {
				tt.FingerMove(x+p[0], y+d.dy*p[1])
				tt.Advance(16 * time.Millisecond)
				now, _ := tt.Find(locales.PlayerSeek())
				switch at = s.seekTo; {
				case !s.seeking:
					t.Fatalf("at %+.0f, %+.0f from where it went down, the finger let go of the bar, at %.1f s",
						p[0], d.dy*p[1], s.seekTo)
				case p[0] > 4 && at <= mid, p[0] < -4 && at >= mid:
					t.Fatalf("at %+.0f across, the bar is at %.1f s, from %.1f s", p[0], at, mid)
				case !s.phone.sheet || s.phone.pages.Page != sheetPlaying || abs32(now.Y-bar.Y) > 0.5:
					t.Fatalf("at %+.0f, %+.0f, the sheet open %v at page %d, the bar went from %v to %v",
						p[0], d.dy*p[1], s.phone.sheet, s.phone.pages.Page, bar.Y, now.Y)
				}
			}
			tt.FingerUp(x+60, y+d.dy*14)
			settle(tt)
			s.drain()
			if got := s.p.State().Position.Seconds(); got < at-1 || got > at+1 || !s.phone.sheet {
				t.Errorf("let go at %.1f s, the track is at %.1f s, the sheet open %v", at, got, s.phone.sheet)
			}

			// Down, or up, from the bar at first.
			fingerSwipe(tt, x, y, x+4, y+d.dy*140)
			now, _ := tt.Find(locales.PlayerSeek())
			switch {
			case d.dy > 0 && s.phone.sheet:
				t.Error("a swipe down from the seek bar left the sheet open")
			case d.dy < 0 && (!s.phone.sheet || now.Y > bar.Y-20):
				t.Errorf("a swipe up from the seek bar left the bar at %v, from %v, the sheet open %v", now.Y, bar.Y, s.phone.sheet)
			}
		})
	}
}

// TestPhoneSeekHoldsThroughALoad keeps a drag of the sheet's seek bar
// going while the track loads again in the middle of it, as when its
// stream broke off, and seeks where the finger let go once the track
// sounds (#1222): disabled while the track loaded, the bar let go of the
// finger, and went back to where the track played. A finger that goes
// down on the bar while the track loads drags nothing.
func TestPhoneSeekHoldsThroughALoad(t *testing.T) {
	s, tt, bar := seekSheet(t, 393, 873, false, quietTrack)
	x, y := bar.X+bar.W/2, bar.Y+bar.H/2
	dragAcross(tt, x, y)
	was := breakStream(t, s, tt)
	last := s.seekTo
	for _, dx := range []float32{40, 0, -40, -60} {
		tt.FingerMove(x+dx, y)
		tt.Advance(16 * time.Millisecond)
		if !s.seeking || s.seekTo >= last || s.phone.pages.Page != sheetPlaying {
			t.Fatalf("at %+.0f across, as the track loads, the bar held %v at %.1f s, from %.1f s, the sheet at page %d",
				dx, s.seeking, s.seekTo, last, s.phone.pages.Page)
		}
		last = s.seekTo
	}
	tt.FingerUp(x-60, y)
	tt.Frame()
	s.drain()
	if st := s.p.State(); !st.Loading || !s.seeking || s.seekTo != last || st.Position.Seconds() > 1 {
		t.Fatalf("let go as the track loads, at %.1f s: loading %v at %v, the bar held %v at %.1f s",
			last, st.Loading, st.Position, s.seeking, s.seekTo)
	}
	// Once the stream is back, and sounds, the track seeks there.
	soundAgain(t, s, tt, was)
	if got := s.p.State().Position.Seconds(); got < last-1 || got > last+1 || s.seeking {
		t.Fatalf("let go at %.1f s, the track sounded at %.1f s, the bar held %v", last, got, s.seeking)
	}

	// A track that loads, and doesn't sound yet, doesn't move.
	s.p.PlayTracks([]media.Track{quietTrack}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing && st.Loading })
	tt.Frame()
	settle(tt)
	fingerSwipe(tt, x, y, x+48, y)
	s.drain()
	if st := s.p.State(); st.Position != 0 || s.seeking {
		t.Errorf("a drag on the bar of a track that loads moved it to %v, the bar held %v", st.Position, s.seeking)
	}
}
