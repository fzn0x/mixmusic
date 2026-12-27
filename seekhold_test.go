package main

import (
	"errors"
	"math"
	"sync/atomic"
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
	tt.FingerDown(pt(x, y))
	for i := float32(1); i <= 4; i++ {
		tt.FingerMove(pt(x+i*12, y))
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
// again, as the player tries it after a second, and has it sound. As an
// engine does, it first tells the time it opens the stream at, less what
// its output holds, with a frame between. Once it returns, the player has
// taken in what its last frames asked, as the seek that waited (sought).
func soundAgain(t *testing.T, s *shell, tt *ui.Tester, was *player.Source) {
	t.Helper()
	s.settle(t, func(st player.State) bool { return st.Source != nil && st.Source != was })
	at := s.p.State().Position
	s.p.Time(at-40*time.Millisecond, 0)
	s.settle(t, func(st player.State) bool { return st.Position == at-40*time.Millisecond })
	tt.Frame()
	drain(s)
	s.p.Time(at+500*time.Millisecond, 0)
	s.settle(t, func(st player.State) bool { return !st.Loading })
	for range 3 {
		tt.Frame()
		drain(s)
	}
	sought(s)
}

// sought waits for the player to take in what the frames before asked of
// it, as the seek of a seek bar let go of: it does beside the main thread,
// so the track's position read at once may be from before the seek.
func sought(s *shell) { s.p.Await() }

// TestPhoneSeekHoldsTheFinger keeps a finger dragging the now playing
// sheet's seek bar back and forth on it, a little down or up as a thumb
// goes, until it lifts, where it seeks (#1222). Back over where it went
// down, a little down or up, the finger went to the sheet, which went down
// with it, or on a shorter phone to the page, which scrolled: the drag
// ended, and the bar went back to where the track played. So did a short or
// a sloping drag there (shortDrags).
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
		// Across, back over where it went down and past it, and across
		// again, a little further down, or up, all along.
		paths := map[string][][2]float32{"": {{12, 2}, {24, 4}, {48, 6}, {24, 8}, {2, 12}, {-24, 12}, {-48, 12}, {-10, 14}, {60, 14}}}
		for name, path := range shortDrags {
			paths[", "+name] = path
		}
		for name, path := range paths {
			t.Run(d.name+name, func(t *testing.T) {
				holdsTheFinger(t, d.w, d.h, d.insets, d.dy, path)
			})
		}
	}
}

// holdsTheFinger is TestPhoneSeekHoldsTheFinger's drag along path, whose
// moves off the bar go dy's way.
func holdsTheFinger(t *testing.T, w, h int, insets bool, dy float32, path [][2]float32) {
	t.Helper()
	s, tt, bar := seekSheet(t, w, h, insets, testTracks[0])
	x, y := bar.X+bar.W/2, bar.Y+bar.H/2
	tt.FingerDown(pt(x, y))
	mid := s.seekSig().Peek()
	var at float64
	for _, p := range path {
		tt.FingerMove(pt(x+p[0], y+dy*p[1]))
		tt.Advance(16 * time.Millisecond)
		now, _ := tt.Find(locales.PlayerSeek())
		switch at = s.seekSig().Peek(); {
		case !s.seeking:
			t.Fatalf("at %+.0f, %+.0f from where it went down, the finger let go of the bar, at %.1f s",
				p[0], dy*p[1], s.seekSig().Peek())
		case p[0] > 4 && at <= mid, p[0] < -4 && at >= mid:
			t.Fatalf("at %+.0f across, the bar is at %.1f s, from %.1f s", p[0], at, mid)
		case !s.phone.sheet.Peek() || s.phone.pages.Peek() != sheetPlaying || abs32(now.Y-bar.Y) > 0.5:
			t.Fatalf("at %+.0f, %+.0f, the sheet open %v at page %d, the bar went from %v to %v",
				p[0], dy*p[1], s.phone.sheet.Peek(), s.phone.pages.Peek(), bar.Y, now.Y)
		}
	}
	last := path[len(path)-1]
	tt.FingerUp(pt(x+last[0], y+dy*last[1]))
	settle(tt)
	drain(s)
	sought(s)
	if got := s.p.State().Position.Seconds(); got < at-1 || got > at+1 || !s.phone.sheet.Peek() {
		t.Errorf("let go at %.1f s, the track is at %.1f s, the sheet open %v", at, got, s.phone.sheet.Peek())
	}
}

// TestCancelledSeekGoesBack takes the finger away from a seek bar as the system
// does, the track paused: nothing seeks on a phone or in an iPad's mini player,
// and the bar shows where the track is. It showed the track's start, and the
// arrows went on from there. On a computer's touch screen the bar seeks to where
// the finger had it, as for each press that ends there, not to the start.
func TestCancelledSeekGoesBack(t *testing.T) {
	for _, c := range []struct {
		name string
		view func(t *testing.T) (*shell, *ui.Tester)
		held bool
	}{
		{"a phone's sheet", func(t *testing.T) (*shell, *ui.Tester) {
			s, tt, _ := seekSheet(t, 393, 873, false, testTracks[0])
			return s, tt
		}, false},
		{"an iPad's mini player", func(t *testing.T) (*shell, *ui.Tester) {
			asDevice(t, "ios", 820, 1180)
			s := playing(t)
			tt, _ := miniAt(t, s, 100, 100, 420, 132)
			return s, tt
		}, false},
		{"a computer's touch screen", func(t *testing.T) (*shell, *ui.Tester) {
			s := playing(t)
			return s, tester(t, s)
		}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, tt := c.view(t)
			s.p.Seek(20 * time.Second)
			s.p.Await()
			s.p.Pause()
			s.settle(t, func(st player.State) bool { return !st.Playing })
			drain(s)
			settle(tt)
			a, ok := tt.AccessByRole(ui.RoleSlider, locales.PlayerSeek())
			if !ok {
				t.Fatalf("no seek bar: %q", tt.Texts())
			}
			was := s.p.State().Position.Seconds()
			tt.FingerDown(pt(a.Bounds.X+a.Bounds.W/2, a.Bounds.Y+a.Bounds.H/2))
			tt.Advance(100 * time.Millisecond)
			want := was
			if at := s.seekSig().Peek(); c.held {
				want = at
			} else if math.Abs(at-was) < 5 {
				t.Fatalf("the finger leaves the bar at %v s", at)
			}
			tt.FingerCancel()
			settle(tt)
			drain(s)
			sought(s)
			drain(s)
			if bar, at := s.seekSig().Peek(), s.p.State().Position.Seconds(); math.Abs(bar-want) > 1 || math.Abs(at-want) > 1 {
				t.Errorf("paused at %v s, the bar shows %v s and the track is at %v s, want %v s", was, bar, at, want)
			}
		})
	}
}

// TestPhoneSeekSwipeFromTheBar takes the sheet down, or scrolls the page,
// by a swipe down or up that starts on the seek bar, and seeks nothing: the
// bar went to where the finger landed, and the track went there as the
// sheet or the page took the finger (#1222). The finger lands a frame
// before it moves, as a phone draws one, or in the same.
func TestPhoneSeekSwipeFromTheBar(t *testing.T) {
	for _, d := range []struct {
		name   string
		w, h   int
		insets bool
		dy     float32
	}{
		{"down, in the sheet of a tall phone", 393, 873, false, 1},
		{"up, on the page of a short phone", 360, 560, true, -1},
	} {
		for _, pause := range []time.Duration{0, 16 * time.Millisecond} {
			t.Run(d.name, func(t *testing.T) {
				s, tt, bar := seekSheet(t, d.w, d.h, d.insets, testTracks[0])
				before := s.p.State().Position
				x, y := bar.X+bar.W/2, bar.Y+bar.H/2
				tt.FingerDown(pt(x, y))
				tt.Advance(pause)
				for i := float32(1); i <= 4; i++ {
					tt.Frame()
					tt.FingerMove(pt(x+i, y+d.dy*70*i))
				}
				tt.FingerUp(pt(x+4, y+d.dy*280))
				settle(tt)
				drain(s)
				tt.Frame()
				drain(s)
				now, _ := tt.Find(locales.PlayerSeek())
				sought(s)
				switch after := s.p.State().Position; {
				case after-before > 5*time.Second || s.seeking:
					t.Errorf("after %v, the swipe moved the track from %v to %v, the bar held %v", pause, before, after, s.seeking)
				case d.dy > 0 && s.phone.sheet.Peek():
					t.Errorf("after %v, a swipe down from the seek bar left the sheet open", pause)
				case d.dy < 0 && (!s.phone.sheet.Peek() || now.Y > bar.Y-20):
					t.Errorf("after %v, a swipe up from the seek bar left the bar at %v, from %v, the sheet open %v",
						pause, now.Y, bar.Y, s.phone.sheet.Peek())
				}
			})
		}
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
	last := s.seekSig().Peek()
	for _, dx := range []float32{40, 0, -40, -60} {
		tt.FingerMove(pt(x+dx, y))
		tt.Advance(16 * time.Millisecond)
		if !s.seeking || s.seekSig().Peek() >= last || s.phone.pages.Peek() != sheetPlaying {
			t.Fatalf("at %+.0f across, as the track loads, the bar held %v at %.1f s, from %.1f s, the sheet at page %d",
				dx, s.seeking, s.seekSig().Peek(), last, s.phone.pages.Peek())
		}
		last = s.seekSig().Peek()
	}
	tt.FingerUp(pt(x-60, y))
	tt.Frame()
	drain(s)
	if st := s.p.State(); !st.Loading || !s.seeking || s.seekSig().Peek() != last || st.Position.Seconds() > 1 {
		t.Fatalf("let go as the track loads, at %.1f s: loading %v at %v, the bar held %v at %.1f s",
			last, st.Loading, st.Position, s.seeking, s.seekSig().Peek())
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
	drain(s)
	if st := s.p.State(); st.Position != 0 || s.seeking {
		t.Errorf("a drag on the bar of a track that loads moved it to %v, the bar held %v", st.Position, s.seeking)
	}
}

// TestPhoneSeekLeavesTheNextTrack seeks nothing with a drag of the seek
// bar that the next track came in the middle of: let go there, it took the
// next track to where the finger had dragged the one before.
func TestPhoneSeekLeavesTheNextTrack(t *testing.T) {
	next := testTrack("yt:quiet2", "Wait", "M83", "Hurry Up, We're Dreaming", media.SourceYouTube)
	s, tt, bar := seekSheet(t, 393, 873, false, quietTrack)
	s.p.Enqueue([]media.Track{next})
	drain(s)
	x, y := bar.X+bar.W/2, bar.Y+bar.H/2
	dragAcross(tt, x, y)
	first, _ := s.p.State().Current()
	s.p.Next()
	s.settle(t, func(st player.State) bool { c, _ := st.Current(); return st.Loading && c.UID != first.UID })
	tt.Frame()
	tt.FingerMove(pt(x+40, y))
	tt.Advance(16 * time.Millisecond)
	tt.FingerUp(pt(x+40, y))
	tt.Frame()
	drain(s)
	if s.seeking {
		t.Errorf("the next track loads, and the bar holds %.1f s of the one before", s.seekSig().Peek())
	}
	s.p.Time(500*time.Millisecond, 0)
	s.settle(t, func(st player.State) bool { return !st.Loading })
	for range 3 {
		tt.Frame()
		drain(s)
	}
	sought(s)
	if cur, _ := s.p.State().Current(); cur.Track.ID != next.ID || s.p.State().Position > 5*time.Second {
		t.Errorf("%s plays from %v: the drag of the track before sought it", cur.Track.ID, s.p.State().Position)
	}
}

// TestPhoneSeekWaitsWithoutTheSheet seeks where the bar was let go of as
// the track loaded once it sounds, though the sheet closed meanwhile, and
// not again as it opens later on: the seek waited on the bar of the sheet,
// and took the track back there whenever the sheet showed it again.
func TestPhoneSeekWaitsWithoutTheSheet(t *testing.T) {
	s, tt, bar := seekSheet(t, 393, 873, false, quietTrack)
	x, y := bar.X+bar.W/2, bar.Y+bar.H/2
	dragAcross(tt, x, y)
	was := breakStream(t, s, tt)
	tt.FingerUp(pt(x+48, y))
	tt.Frame()
	drain(s)
	held := s.seekSig().Peek()
	s.phone.sheet.Set(false)
	tt.Frame()
	settle(tt)
	soundAgain(t, s, tt, was)
	if got := s.p.State().Position.Seconds(); got < held-1 || got > held+1 || s.seeking {
		t.Fatalf("let go at %.1f s, the sheet closed, the track sounded at %.1f s, the bar held %v", held, got, s.seeking)
	}
	later := time.Duration((held + 10) * float64(time.Second))
	s.p.Time(later, 0)
	s.settle(t, func(st player.State) bool { return st.Position == later })
	s.openNowSheet()
	tt.Frame()
	settle(tt)
	drain(s)
	sought(s)
	if got := s.p.State().Position.Seconds(); got < held+9 {
		t.Errorf("opening the sheet again took the track from %.1f s to %.1f s", held+10, got)
	}
}

// TestPhoneSeekEndsWithTheSheet ends a drag of the sheet's seek bar,
// without a seek, once back closes the sheet under the finger: the seek
// stayed held, and every seek bar showed where the drag was from then on.
func TestPhoneSeekEndsWithTheSheet(t *testing.T) {
	s, tt, bar := seekSheet(t, 393, 873, false, testTracks[0])
	x, y := bar.X+bar.W/2, bar.Y+bar.H/2
	dragAcross(tt, x, y)
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	drain(s)
	if s.phone.sheet.Peek() || s.seeking {
		t.Fatalf("back left the sheet open %v, the seek held %v", s.phone.sheet.Peek(), s.seeking)
	}
	tt.FingerUp(pt(x+48, y))
	settle(tt)
	drain(s)
	sought(s)
	if got := s.p.State().Position; got > 5*time.Second || s.seeking {
		t.Errorf("the finger lifted, the track went to %v, the seek held %v", got, s.seeking)
	}
}

// TestPhoneSeekWaitDropsOnPrevious drops the seek that waited for the
// track to load once Previous starts it over, half a minute in: the track
// went to where the bar was let go of as it sounded.
func TestPhoneSeekWaitDropsOnPrevious(t *testing.T) {
	s, tt, bar := seekSheet(t, 393, 873, false, quietTrack)
	s.p.Time(30*time.Second, 0)
	s.settle(t, func(st player.State) bool { return st.Position == 30*time.Second })
	tt.Frame()
	x, y := bar.X+bar.W/2, bar.Y+bar.H/2
	dragAcross(tt, x, y)
	breakStream(t, s, tt)
	tt.FingerUp(pt(x+48, y))
	tt.Frame()
	drain(s)
	before, _ := s.p.State().Current()
	s.p.Previous()
	s.settle(t, func(st player.State) bool { return st.Position == 0 })
	tt.Frame()
	drain(s)
	if after, _ := s.p.State().Current(); after.UID != before.UID || s.seeking {
		t.Fatalf("Previous: the same entry %v, the bar held %v", after.UID == before.UID, s.seeking)
	}
	s.p.Time(500*time.Millisecond, 0)
	s.settle(t, func(st player.State) bool { return !st.Loading })
	for range 3 {
		tt.Frame()
		drain(s)
	}
	sought(s)
	if got := s.p.State().Position; got > 5*time.Second {
		t.Errorf("Previous started the track over, and the seek let go of before took it to %v", got)
	}
}

// TestPhoneSeekWaitDropsWhenLate drops the seek that waited for the track
// to load once it sounded and played on without frames, as with the phone
// locked: the first frame back took the track to where the bar had been let
// go of, minutes before.
func TestPhoneSeekWaitDropsWhenLate(t *testing.T) {
	s, tt, bar := seekSheet(t, 393, 873, false, quietTrack)
	x, y := bar.X+bar.W/2, bar.Y+bar.H/2
	dragAcross(tt, x, y)
	was := breakStream(t, s, tt)
	tt.FingerUp(pt(x+48, y))
	tt.Frame()
	drain(s)
	held := s.seekSig().Peek()
	// No frame from here: the stream comes back, sounds and plays on.
	s.settle(t, func(st player.State) bool { return st.Source != nil && st.Source != was })
	s.p.Time(s.p.State().Position+500*time.Millisecond, 0)
	s.settle(t, func(st player.State) bool { return !st.Loading })
	s.p.Time(3*time.Minute, 0)
	s.settle(t, func(st player.State) bool { return st.Position == 3*time.Minute })
	tt.Frame()
	drain(s)
	tt.Frame()
	drain(s)
	sought(s)
	if got := s.p.State().Position; got < 3*time.Minute || s.seeking {
		t.Errorf("three minutes in, the first frame took the track to %v (let go at %.1f s), the bar held %v", got, held, s.seeking)
	}
}

// testLoops has the test shells' streams loop a part as the player asks
// (testStream.SetLoop): off, a loop fails, as on a stream that can't.
var testLoops atomic.Bool

// SetLoop loops the part from from to to, while testLoops is set.
func (s *testStream) SetLoop(from, to time.Duration) bool { return testLoops.Load() }

// ClearLoop ends the loop.
func (s *testStream) ClearLoop() {}

// TestPhoneSeekSwipeLeavesTheLoop leaves an A-B loop and where the track
// is alone as a swipe down from the seek bar, by a handle of the loop,
// takes the sheet down: the handle took the press, and set the loop again
// where the finger landed as the sheet took it, which sought its start.
func TestPhoneSeekSwipeLeavesTheLoop(t *testing.T) {
	testLoops.Store(true)
	t.Cleanup(func() { testLoops.Store(false) })
	s, tt, bar := seekSheet(t, 393, 873, false, testTracks[0])
	s.p.SetLoop(60*time.Second, 120*time.Second)
	s.settle(t, func(st player.State) bool { return st.Loop.Active() })
	s.p.Time(70*time.Second, 0)
	s.settle(t, func(st player.State) bool { return st.Position == 70*time.Second })
	redraw(s)
	settle(tt)
	bar, _ = tt.Find(locales.PlayerSeek())
	// Near A, the handle's reach from it.
	pad := float32(10)
	x := bar.X + pad + (bar.W-2*pad)*60/211 + 4
	y := bar.Y + bar.H/2
	flick(tt, x, y, x+4, y+280)
	drain(s)
	tt.Frame()
	drain(s)
	sought(s)
	st := s.p.State()
	if s.phone.sheet.Peek() || st.Loop == nil || *st.Loop != (player.Loop{From: 60 * time.Second, To: 120 * time.Second}) || st.Position != 70*time.Second {
		t.Errorf("a swipe down by A: the sheet open %v, the loop %+v, the track at %v", s.phone.sheet.Peek(), st.Loop, st.Position)
	}
}

// TestSeekBarsHoldOne seeks once, where the bar pressed is let go of, with
// two seek bars showing: the Now playing page's over the player bar's, by
// the mouse of a computer and by the finger of an Android tablet in the
// computer's layout, and the now playing sheet's over the player bar of a
// tablet's two panes. The bar not held, which shares the seek, sought
// where the other was dragged in every frame.
func TestSeekBarsHoldOne(t *testing.T) {
	for _, d := range []struct {
		name  string
		os    string
		w, h  int
		sheet bool
	}{
		{"a computer's Now playing", "", 1280, 820, false},
		{"an Android tablet's Now playing", "android", 1280, 800, false},
		{"the sheet of a tablet's two panes", "android", 800, 1280, true},
	} {
		t.Run(d.name, func(t *testing.T) {
			if d.os != "" {
				asDevice(t, d.os, d.w, d.h)
			}
			s := newTestShell(t)
			s.p.PlayTracks(testTracks[:1], 0)
			s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
			tt := testerOf(t, s, d.w, d.h)
			var bar ui.Rect
			if d.sheet {
				s.openNowSheet()
				tt.Frame()
				settle(tt)
				// The sheet's, over the player bar's at the foot.
				bar.Y = float32(d.h)
				for _, a := range tt.AccessAll() {
					if a.Name == locales.PlayerSeek() && a.Bounds.H > 0 && a.Bounds.Y < bar.Y {
						bar = a.Bounds
					}
				}
			} else {
				show(s, tt, "/now-playing")
				bar, _ = tt.Find(locales.PlayerSeek())
			}
			x, y := bar.X+bar.W/2, bar.Y+bar.H/2
			down, move, up := tt.FingerDown, tt.FingerMove, tt.FingerUp
			if d.os == "" {
				down, move, up = func(p ui.Point) { tt.MoveTo(p); tt.Press(p, 0) }, tt.MoveTo, tt.Release
			}
			down(pt(x, y))
			for i := float32(1); i <= 6; i++ {
				move(pt(x+i*12, y))
				tt.Advance(16 * time.Millisecond)
				drain(s)
				sought(s)
				if got := s.p.State().Position; got > 5*time.Second || !s.seeking {
					t.Fatalf("held, %.0f across, the track went to %v, the bar held %v", i*12, got, s.seeking)
				}
			}
			at := s.seekSig().Peek()
			up(pt(x+72, y))
			settle(tt)
			drain(s)
			sought(s)
			if got := s.p.State().Position.Seconds(); got < at-1 || got > at+1 || s.seeking {
				t.Errorf("let go at %.1f s, the track is at %.1f s, the bar held %v", at, got, s.seeking)
			}
		})
	}
}
