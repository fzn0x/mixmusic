package player

import (
	"context"
	"slices"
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
