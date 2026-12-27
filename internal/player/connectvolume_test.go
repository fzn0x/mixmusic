package player

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// slowVolumeDevice takes a while to set the volume 0.4, as a device on a
// busy network may.
type slowVolumeDevice struct{ fakeDevice }

func (d *slowVolumeDevice) SetVolume(ctx context.Context, v float64) error {
	if v == 0.4 {
		time.Sleep(30 * time.Millisecond)
	}
	return d.fakeDevice.SetVolume(ctx, v)
}

// TestConnectVolumeInOrder sets a Spotify Connect device to the volume
// asked last, though the one asked before it takes a while: the sleep
// timer's silent end, right after a fade's step, left a device a little
// loud on a busy Mac (TestSleepFadeEndsSilent).
func TestConnectVolumeInOrder(t *testing.T) {
	d := &slowVolumeDevice{}
	p := &Player{ctx: context.Background()}
	c := &connectEngine{p: p, device: d, track: &media.Track{}}
	c.setVolume(0.4)
	c.setVolume(0)
	for deadline := time.Now().Add(2 * time.Second); !d.has("volume 0"); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the device never got the volume 0")
		}
	}
	time.Sleep(60 * time.Millisecond)
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.calls) == 0 || d.calls[len(d.calls)-1] != "volume 0" || slices.Index(d.calls, "volume 0") != len(d.calls)-1 {
		t.Errorf("the device's volumes went %q", d.calls)
	}
}

// TestDeviceAtMost fades a Spotify Connect device from no louder than the
// most a phone at full volume lets it, and puts it back there, not all the
// way up; the volume set in MixMusic goes to it as it is (#1811).
func TestDeviceAtMost(t *testing.T) {
	quickDevice(t)
	h := sleepHarness(t, 30, false, func(f *fakeServices) { f.prepare, f.settings.Volume = onDevice, 1 })
	sleepSecond = 4 * time.Millisecond
	h.p.DeviceAtMost(0.75)
	h.p.PlayTracks([]media.Track{spotifyTrack("1")}, 0)
	h.wait("the device playing", func(p *Player) bool { return p.connect.active() && p.s.Playing })
	if v := h.p.State().Volume; v != 1 {
		t.Errorf("the phone plays at %v, not full", v)
	}
	h.p.StartSleep(SleepTimer{Mode: SleepMinutes, N: 1})
	h.on(func(p *Player) {
		// A fade of a minute, which the timer's end cuts short.
		p.fadeOut(time.Minute)
		p.sleepStop()
	})
	last := func() string {
		h.device.mu.Lock()
		defer h.device.mu.Unlock()
		for _, c := range slices.Backward(h.device.calls) {
			if strings.HasPrefix(c, "volume ") {
				return c
			}
		}
		return ""
	}
	h.wait("paused", func(*Player) bool { return h.device.has("pause") })
	h.wait("the volume back", func(*Player) bool { return last() == "volume 0.75" })
	h.device.mu.Lock()
	calls := slices.Clone(h.device.calls)
	h.device.mu.Unlock()
	for _, c := range calls {
		if at, ok := strings.CutPrefix(c, "volume "); ok {
			if v, err := strconv.ParseFloat(at, 64); err != nil || v > 0.75 {
				t.Errorf("the device was set to %q: %q", c, calls)
			}
		}
	}
	// What the user sets goes to it as it is, up to full.
	h.p.SetVolume(1)
	h.wait("the volume the user set", func(*Player) bool { return last() == "volume 1" })
}

// TestFullVolume turns a phone's volume all the way up, saved so, and leaves
// the Spotify Connect device that plays where it is told to (#1811).
func TestFullVolume(t *testing.T) {
	quickDevice(t)
	saveVolumeAfter = time.Millisecond
	t.Cleanup(func() { saveVolumeAfter = 600 * time.Millisecond })
	h := newHarness(t, Saved{}, func(f *fakeServices) { f.prepare, f.settings.Volume = onDevice, 0.25 })
	h.p.PlayTracks([]media.Track{spotifyTrack("1")}, 0)
	h.wait("the device playing", func(p *Player) bool { return p.connect.active() && p.s.Playing })
	h.p.FullVolume(0.5)
	h.wait("the device's volume", func(*Player) bool { return h.device.has("volume 0.5") })
	if v := h.p.State().Volume; v != 1 {
		t.Errorf("the phone plays at %v, not full", v)
	}
	h.wait("the volume saved", func(p *Player) bool { return p.svc.Settings().Volume == 1 })
	if h.device.has("volume 1") {
		t.Error("the device was turned all the way up")
	}
}
