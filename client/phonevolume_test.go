package main

import "testing"

// TestPhoneStartsFull turns a phone's volume all the way up as MixMusic
// starts, where a computer's backup or a room left it down, or at 0: it
// shows no slider to turn it up. A tablet's, a TV's and a computer's stay,
// and so does a foldable's, open as MixMusic starts and closed later
// (#1811).
func TestPhoneStartsFull(t *testing.T) {
	upright, wide := [2]int{390, 844}, [2]int{841, 701}
	for _, c := range []struct {
		name      string
		phone, tv bool
		screen    [2]int
		volume    float64
		want      float64
	}{
		{"a phone", true, false, upright, 0.5, 1},
		{"a phone, silent", true, false, upright, 0, 1},
		{"a phone on its side", true, false, [2]int{844, 390}, 0.5, 1},
		{"a tablet", true, false, wide, 0.5, 0.5},
		{"a TV", true, true, [2]int{960, 540}, 0.5, 0.5},
		{"a computer", false, false, upright, 0.5, 0.5},
	} {
		t.Run(c.name, func(t *testing.T) {
			was := television
			television = func() bool { return c.tv }
			t.Cleanup(func() { television = was })
			screen, ready := c.screen, false
			s, _ := screenTurns(t, c.phone, &screen, &ready)
			s.p.SetVolume(c.volume)
			s.settle(t, volumeNear(c.volume))
			tt := testerOf(t, s, screen[0], screen[1])
			tt.Frame()
			ready = true
			tt.Resize(float32(screen[0]), float32(screen[1])-40)
			tt.Frame()
			tt.Frame()
			s.settle(t, volumeNear(c.want))
			if c.screen != wide {
				return
			}
			// Closed: the phone's layout, and the volume as it was.
			screen = upright
			tt.Resize(390, 844)
			tt.Frame()
			tt.Frame()
			drain(s)
			if v := s.p.State(); !volumeNear(c.want)(v) {
				t.Errorf("a foldable closed plays at %v, want %v", v.Volume, c.want)
			}
		})
	}
}
