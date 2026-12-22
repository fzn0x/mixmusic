package output

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio/usbaudio"
)

// MixMusic's own driver of USB DACs hands a DAC back to Android (#1209):
// it reads the DAC before it claims it, releases its streaming interfaces
// first and AudioControl last, which has Android's own driver bind them
// again, as the fake DAC's drivers follow Linux.

// releaseIn releases the interfaces of the link in the order given, as
// another driver than MixMusic's might.
func (l *fakeLink) releaseIn(order ...int) {
	d := l.d
	d.mu.Lock()
	defer d.mu.Unlock()
	control, _ := d.audio()
	for _, i := range order {
		if d.claimers[i] != l {
			continue
		}
		delete(d.claimers, i)
		d.drivers[i] = ""
		if slices.Contains(control, i) {
			d.bindFree()
		}
	}
}

// allBound reports whether Android's driver has each of the DAC's audio
// interfaces.
func allBound(drivers map[int]string) bool {
	for _, name := range drivers {
		if name != sndUSBAudio {
			return false
		}
	}
	return len(drivers) > 0
}

// TestFakeDACDrivers has the fake DAC's drivers follow Linux, as the
// emulator's kernels showed them (#1491): a claim takes Android's driver
// from every interface; released, the streaming interface first and
// AudioControl last, both are Android's again; AudioControl first, the
// streaming interface stays without a driver; a MixMusic killed leaves
// both without one.
func TestFakeDACDrivers(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		d := k.newDAC(k.alt16)
		host := fakeUSBHost{d}
		if got := d.driversNow(); !allBound(got) || len(got) != 2 {
			t.Fatalf("plugged in: %v, want Android's on both", got)
		}
		open := func() *fakeLink {
			t.Helper()
			link, err := host.Open(d.info.id)
			if err != nil {
				t.Fatal(err)
			}
			if err := link.Claim(); err != nil {
				t.Fatal(err)
			}
			if got := d.driversNow(); got[0] != usbfsDriver || got[1] != usbfsDriver {
				t.Fatalf("claimed: %v, want usbfs on both", got)
			}
			return link.(*fakeLink)
		}
		l := open()
		l.releaseIn(0, 1)
		if got := d.driversNow(); got[0] != sndUSBAudio || got[1] != "" {
			t.Errorf("AudioControl released first: %v, want the streaming interface without a driver", got)
		}
		_ = l.Close()
		l = open()
		_ = l.Release()
		if got := d.driversNow(); !allBound(got) {
			t.Errorf("released, AudioControl last: %v, want Android's on both", got)
		}
		_ = l.Close()
		open()
		d.kill()
		if got := d.driversNow(); got[0] != "" || got[1] != "" {
			t.Errorf("killed: %v, want no driver on either", got)
		}
	})
}

// TestDACClaimsLast reads the DAC before it claims it, and lets it go as
// Android's driver binds it again: the streaming interface released
// first, AudioControl last, then closed.
func TestDACClaimsLast(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		defer func(was time.Duration) { dacGrace = was }(dacGrace)
		dacGrace = time.Hour
		d := k.newDAC(k.alt16)
		h, x := held(t, d)
		d.mu.Lock()
		steps := slices.Clone(d.steps)
		configured := slices.ContainsFunc(d.controls, func(c usbaudio.Setup) bool { return c.Request == getConfiguration })
		d.mu.Unlock()
		if !slices.Equal(steps, []string{"open", "descriptors", "claim"}) || !configured {
			t.Errorf("did %v, its configuration read %v; want it opened and read, then claimed", steps, configured)
		}
		h.give(x)
		h.letGo()
		d.mu.Lock()
		steps = d.steps[3:]
		d.mu.Unlock()
		if want := []string{"release 1", "release 0", "close"}; !slices.Equal(steps, want) {
			t.Errorf("let go: %v, want %v", steps, want)
		}
		if got := d.driversNow(); !allBound(got) {
			t.Errorf("let go: %v, want Android's driver on both", got)
		}
	})
}

// TestDACClaimRefused lets a DAC go whose claim was refused, Android's
// again, and tries it again after a while.
func TestDACClaimRefused(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		d := k.newDAC(k.alt16)
		d.claimFails = 1
		h := d.holder()
		_, err := h.take(d.info)
		var r *dacRetry
		if !errors.As(err, &r) || !strings.Contains(err.Error(), "claimInterface refused") {
			t.Errorf("took it: %v, want a try again", err)
		}
		if got := d.driversNow(); !allBound(got) {
			t.Errorf("refused: %v, want Android's driver on both", got)
		}
		if _, _, closes := d.counts(); closes != 1 {
			t.Errorf("closed %d times, want once", closes)
		}
		d.mu.Lock()
		links := d.links
		d.mu.Unlock()
		if links != 0 {
			t.Errorf("%d links left open", links)
		}
	})
}
