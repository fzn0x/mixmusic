package output

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio/usbaudio"
	"github.com/fzn0x/mixmusic/internal/audio/usbaudio/usbfs"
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

// TestDACClaimsLast reads the DAC, and asks which driver has each of its
// interfaces, before it claims it, and lets it go as Android's driver
// binds it again: the streaming interface released first, AudioControl
// last, then asked again, then closed.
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
		if want := []string{"open", "descriptors", "driver 0", "driver 1", "claim 0", "claim 1"}; !slices.Equal(steps, want) || !configured {
			t.Errorf("did %v, its configuration read %v; want %v, read", steps, configured, want)
		}
		if !slices.Equal(x.control, []int{0}) || !slices.Equal(x.audio, []int{0, 1}) || !slices.Equal(x.had, []int{0, 1}) {
			t.Errorf("AudioControl %v, audio %v, Android's %v; want 0, 0 and 1, 0 and 1", x.control, x.audio, x.had)
		}
		h.give(x)
		h.letGo()
		d.mu.Lock()
		steps = d.steps[len(steps):]
		d.mu.Unlock()
		if want := []string{"release 1", "release 0", "driver 0", "driver 1", "close"}; !slices.Equal(steps, want) {
			t.Errorf("let go: %v, want %v", steps, want)
		}
		if got := d.driversNow(); !allBound(got) {
			t.Errorf("let go: %v, want Android's driver on both", got)
		}
	})
}

// compact returns steps with each run of the same step once.
func compact(steps []string) []string { return slices.Compact(slices.Clone(steps)) }

// TestDACRecordFirst has the DAC's record on disk before the driver claims
// it, its levels before it sets its volume first, and gone once the DAC is
// given back, the levels first, and Android's driver seen to have it: the
// whole order, as the DAC saw it.
func TestDACRecordFirst(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastVolume(t)
		d := k.newDAC(k.alt24)
		d.volume = newVolume(-3, -60, 0, 0.5)
		d.records = &keeper{path: filepath.Join(t.TempDir(), "devices.json"), giveBack: nothingChanged}
		h := d.holder()
		x, v := heldVolume(t, h, d, 0.5)
		_ = v.stream.close()
		h.drop(x)
		d.mu.Lock()
		steps := compact(d.steps)
		d.mu.Unlock()
		want := []string{"open", "descriptors", "driver 0", "driver 1", "claim 0+record", "claim 1+record", "level+levels",
			"release 1+record", "release 0+record", "driver 0+record", "driver 1+record", "close+record"}
		if !slices.Equal(steps, want) {
			t.Errorf("did\n%v\nwant\n%v", steps, want)
		}
		if _, err := os.Stat(d.records.path); !os.IsNotExist(err) {
			t.Errorf("the record stayed: %v", err)
		}
	})
}

// TestDACRecordKept keeps the record a MixMusic that was killed left as it
// is, as the next takes the DAC: which interfaces Android's driver had
// before that claim, not none, as now, and the levels the DAC was found at.
func TestDACRecordKept(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastVolume(t)
		d := k.newDAC(k.alt24)
		d.volume = newVolume(-3, -60, 0, 0.5)
		d.records = &keeper{path: filepath.Join(t.TempDir(), "devices.json"), giveBack: nothingChanged}
		_, v := heldVolume(t, d.holder(), d, 0.1)
		_ = v.stream.close()
		d.kill()
		before, _ := d.records.record(d.info.id)

		d.records = &keeper{path: d.records.path, giveBack: nothingChanged}
		x, err := d.holder().take(d.now())
		if err != nil {
			t.Fatal(err)
		}
		d.mu.Lock()
		asked := slices.ContainsFunc(d.steps[slices.IndexFunc(d.steps, func(s string) bool { return strings.HasPrefix(s, "killed") }):], func(s string) bool { return strings.HasPrefix(s, "driver") })
		d.mu.Unlock()
		after, _ := d.records.record(d.info.id)
		if asked || !slices.Equal(x.had, []int{0, 1}) || !reflect.DeepEqual(before, after) {
			t.Errorf("asked again %v, Android's %v, record %+v; want not asked, 0 and 1, as it was: %+v", asked, x.had, after.USB, before.USB)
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

// TestDACRecordWhileHeld keeps the record of a DAC held whose levels went
// back as it plays, as its volume failed: without them, for the claim.
func TestDACRecordWhileHeld(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastVolume(t)
		d := k.newDAC(k.alt24)
		d.volume = newVolume(-3, -60, 0, 0.5)
		h := d.holder()
		x, v := heldVolume(t, h, d, 0.1)
		defer h.drop(x)
		defer v.stream.close()
		if err := x.volumesBack(); err != nil {
			t.Fatal(err)
		}
		r, ok := d.records.record(d.info.id)
		if !ok || r.USB == nil || len(r.USB.Volumes) > 0 || !slices.Equal(r.USB.Control, []int{0}) || !slices.Equal(r.USB.Had, []int{0, 1}) {
			t.Errorf("held, its levels back: %+v, %v; want the record of the claim alone", r.USB, ok)
		}
	})
}

// TestDACRecordLevelsKept keeps the record of a DAC whose levels didn't go
// back as it was let go, levels and all, for the next take, which gives
// them back.
func TestDACRecordLevelsKept(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastVolume(t)
		d := k.newDAC(k.alt24)
		d.volume = newVolume(-3, -60, 0, 0.5)
		h := d.holder()
		x, v := heldVolume(t, h, d, 0.1)
		_ = v.stream.close()
		d.mu.Lock()
		d.volume.fails = func(int, int) bool { return true }
		d.mu.Unlock()
		h.drop(x)
		r, ok := d.records.record(d.info.id)
		if !ok || r.USB == nil || len(r.USB.Volumes) == 0 {
			t.Fatalf("let go at its own level: %+v, %v; want the record with its levels", r.USB, ok)
		}
		if !r.USB.Released {
			t.Error("the record kept isn't marked released")
		}
		d.mu.Lock()
		d.volume.fails = nil
		d.mu.Unlock()
		x, err := h.take(d.now())
		if err != nil {
			t.Fatal(err)
		}
		if r, _ := d.records.record(d.info.id); r.USB == nil || r.USB.Released {
			t.Errorf("claimed again: %+v; want the record not released", r.USB)
		}
		h.drop(x)
		if db, _ := d.volumeAt(); db != -3 {
			t.Errorf("at %.2f dB, want the -3 it was found at", db)
		}
		if _, ok := d.records.record(d.info.id); ok {
			t.Error("the record stayed once the levels went back")
		}
	})
}

// claimed reports whether steps claim the DAC.
func claimed(steps []string) bool {
	return slices.ContainsFunc(steps, func(s string) bool { return strings.HasPrefix(s, "claim ") })
}

// givenBack has h take d and let it go, and returns what the DAC saw from
// the let-go on.
func givenBack(t *testing.T, h *dacHolder, d *fakeDAC) []string {
	t.Helper()
	x, err := h.take(d.now())
	if err != nil {
		t.Fatal(err)
	}
	d.mu.Lock()
	from := len(d.steps)
	d.mu.Unlock()
	h.drop(x)
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.steps[from:])
}

// TestDACGivenBack proves Android's driver has the DAC back once it's let
// go: where it doesn't on AudioControl, or on the streaming interface, as
// with AudioControl released first, the driver claims it all again and
// releases it, once; where it still doesn't, Settings say so, and the
// record stays for the next start, until the DAC is plugged in again, or
// given back.
func TestDACGivenBack(t *testing.T) {
	for _, c := range []struct {
		name                 string
		unbound, controlOnly int
		again, back          bool
	}{
		{"at once", 0, 0, false, true},
		{"the second time", 1, 0, true, true},
		{"AudioControl alone, then both", 0, 1, true, true},
		{"never", 2, 0, true, false},
		{"AudioControl alone, twice", 0, 2, true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			eachKind(t, func(t *testing.T, k dacKind) {
				d := k.newDAC(k.alt16)
				d.unbound, d.controlOnly = c.unbound, c.controlOnly
				told := make(chan struct{}, 8)
				defer WatchGivenBack(func() { told <- struct{}{} })()
				defer clearNotBack(d.info.key())
				h := d.holder()
				steps := givenBack(t, h, d)
				again := claimed(steps)
				if again != c.again || !slices.Contains(steps, "close") || steps[len(steps)-1] != "close" {
					t.Errorf("let go: %v; want claimed again %v, closed last", steps, c.again)
				}
				_, kept := d.records.record(d.info.id)
				if got := NotGivenBack(); kept == c.back || (got == "") != c.back {
					t.Fatalf("Android has it back %v: record kept %v, Settings say %q", c.back, kept, got)
				}
				if c.back {
					if got := d.driversNow(); !allBound(got) {
						t.Errorf("back: %v", got)
					}
					return
				}
				if got := NotGivenBack(); got != "Tiny DAC" {
					t.Errorf("Settings say %q, want the DAC's name", got)
				}
				select {
				case <-told:
				case <-time.After(5 * time.Second):
					t.Error("Settings weren't told")
				}
				// Taken again, it's the driver's, and Settings say nothing of
				// it: then given back.
				x, err := h.take(d.now())
				if err != nil {
					t.Fatal(err)
				}
				if got := NotGivenBack(); got != "" {
					t.Errorf("taken again: Settings say %q", got)
				}
				h.drop(x)
				if got := NotGivenBack(); got != "" {
					t.Errorf("given back: Settings say %q", got)
				}
				d.unbound = 2
				givenBack(t, h, d)
				d.unplug()
				h.list()
				if got := NotGivenBack(); got != "" {
					t.Errorf("unplugged: Settings say %q", got)
				}
			})
		})
	}
}

// TestDACGivenBackHad waits for no streaming interface that Android's
// driver didn't have before the driver claimed it: it may pass over one it
// can't read.
func TestDACGivenBackHad(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		d := k.newDAC(k.alt16)
		d.drivers = map[int]string{0: sndUSBAudio, 1: ""}
		d.claimers = map[int]*fakeLink{}
		d.controlOnly = 3
		steps := givenBack(t, d.holder(), d)
		if claimed(steps) || slices.Contains(steps, "driver 1") {
			t.Errorf("let go: %v; want AudioControl alone asked, once", steps)
		}
		if _, ok := d.records.record(d.info.id); ok || NotGivenBack() != "" {
			t.Errorf("the record stayed %v, Settings say %q", ok, NotGivenBack())
		}
	})
}

// TestDACGivenBackUnknown takes a driver that can't be asked for one not
// known: Settings say nothing, the record goes, and the DAC isn't claimed
// again.
func TestDACGivenBackUnknown(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		d := k.newDAC(k.alt16)
		d.driverErr = usbfs.Errno(13) // EACCES, as SELinux may answer
		d.unbound = 2
		steps := givenBack(t, d.holder(), d)
		if claimed(steps) {
			t.Errorf("let go: %v; want no claim again", steps)
		}
		if _, ok := d.records.record(d.info.id); ok || NotGivenBack() != "" {
			t.Errorf("the record stayed %v, Settings say %q", ok, NotGivenBack())
		}
	})
}

// TestDACGivenBackApp leaves a DAC alone whose interface stays usbfs's,
// once claimed again: an app's own driver has it. The record stays, and
// Settings say nothing.
func TestDACGivenBackApp(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		d := k.newDAC(k.alt16)
		d.stuck = map[int]bool{1: true}
		steps := givenBack(t, d.holder(), d)
		if !claimed(steps) {
			t.Errorf("let go: %v; want it claimed again, once", steps)
		}
		if _, ok := d.records.record(d.info.id); !ok || NotGivenBack() != "" {
			t.Errorf("the record stayed %v, Settings say %q; want it kept, nothing said", ok, NotGivenBack())
		}
	})
}

// TestDACIdle lets a DAC go that no music plays to, as the screen goes
// off, MixMusic is left, or swiped away, inside dacGrace: at once where no
// stream plays to it, given back to Android. One a stream plays music to
// stays, and so after the stream, for the next track in another format.
func TestDACIdle(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		defer func(was time.Duration) { dacGrace = was }(dacGrace)
		dacGrace = time.Hour
		d := k.newDAC(k.alt16)
		h, x := held(t, d)
		if !d.goIdle(true, false) {
			t.Error("idle didn't answer at once")
		}
		h.give(x)
		if y, err := h.take(d.now()); err != nil || y != x {
			t.Fatalf("taken for the next track: %p, %v; want the same, held", y, err)
		}
		if _, _, closes := d.counts(); closes != 0 {
			t.Fatalf("let go %d times while music played", closes)
		}
		h.give(x)
		if !d.goIdle(false, false) {
			t.Error("idle didn't answer at once")
		}
		if _, _, closes := d.counts(); closes != 1 || !allBound(d.driversNow()) {
			t.Errorf("idle: closed %d times, drivers %v; want once, Android's", closes, d.driversNow())
		}
		if _, ok := d.records.record(d.info.id); ok {
			t.Error("the record stayed")
		}
	})
}

// TestDACIdlePaused lets a DAC go as soon as the stream on it stops that
// plays no music, as for a second after a pause, before the engine stops
// its output: not dacGrace after, as the screen went off, or MixMusic was
// left, in that second. A stream that plays music keeps the DAC, for the
// next track.
func TestDACIdlePaused(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		defer func(grace, wait time.Duration) { dacGrace, idleWait = grace, wait }(dacGrace, idleWait)
		dacGrace, idleWait = time.Hour, 20*time.Millisecond
		d := k.newDAC(k.alt16)
		h, x := held(t, d)
		if d.goIdle(false, false) {
			t.Error("idle said the DAC was let go while a stream had it")
		}
		if _, _, closes := d.counts(); closes != 0 {
			t.Fatalf("let go %d times while a stream had it", closes)
		}
		h.give(x)
		if _, _, closes := d.counts(); closes != 1 || !allBound(d.driversNow()) {
			t.Errorf("the stream stopped: closed %d times, drivers %v; want once at once, Android's", closes, d.driversNow())
		}

		d = k.newDAC(k.alt16)
		h, x = held(t, d)
		if !d.goIdle(true, false) {
			t.Error("idle didn't answer at once while music played")
		}
		h.give(x)
		if y, err := h.take(d.now()); err != nil || y != x {
			t.Errorf("taken for the next track: %p, %v; want the same, held", y, err)
		}
		if _, _, closes := d.counts(); closes != 0 {
			t.Errorf("let go %d times while music played", closes)
		}
	})
}

// TestDACIdleQuit has the stream that holds the DAC, playing no music,
// stop at once as MixMusic is swiped away, which lets the DAC go before the
// process ends, within idleWait.
func TestDACIdleQuit(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		defer func(was time.Duration) { dacGrace = was }(dacGrace)
		dacGrace = time.Hour
		d := k.newDAC(k.alt16)
		h, x := held(t, d)
		stopped := make(chan struct{})
		h.stops(x, func() {
			close(stopped)
			go h.give(x)
		})
		if !d.goIdle(false, true) {
			t.Error("idle didn't wait for the DAC to be let go")
		}
		select {
		case <-stopped:
		default:
			t.Error("the stream didn't stop")
		}
		if _, _, closes := d.counts(); closes != 1 || !allBound(d.driversNow()) {
			t.Errorf("quit: closed %d times, drivers %v; want once, Android's", closes, d.driversNow())
		}
		// The give is done with the holder's lock: then nothing logs.
		h.mu.Lock()
		defer h.mu.Unlock()
	})
}

// TestDACIdleBounded answers idle within idleWait, as the swipe's main
// thread waits for it, though the DAC takes longer to be let go: it is,
// after.
func TestDACIdleBounded(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		defer func(grace, wait time.Duration) { dacGrace, idleWait = grace, wait }(dacGrace, idleWait)
		dacGrace, idleWait = time.Hour, 20*time.Millisecond
		d := k.newDAC(k.alt16)
		h, x := held(t, d)
		h.give(x)
		d.mu.Lock()
		d.pauseAt, d.pause, d.paused = "release 0", make(chan struct{}), make(chan struct{})
		d.mu.Unlock()
		answered := make(chan bool, 1)
		go func() { answered <- d.goIdle(false, false) }()
		<-d.paused
		select {
		case done := <-answered:
			if done {
				t.Error("idle said the DAC was let go, as it waits")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("idle waited for the DAC")
		}
		close(d.pause)
		waitDAC(t, d, "the DAC let go", func() bool { return d.closes == 1 })
		// The holder's lock is idle's to its end: then nothing logs.
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.held != nil {
			t.Error("still held")
		}
	})
}

// logged has the driver's log kept for the test, and returns it.
func logged(t *testing.T) func() []string {
	t.Helper()
	var mu sync.Mutex
	var lines []string
	saved := dacLog
	dacLog = func(format string, args ...any) {
		mu.Lock()
		defer mu.Unlock()
		lines = append(lines, fmt.Sprintf(format, args...))
	}
	t.Cleanup(func() { dacLog = saved })
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(lines)
	}
}

// TestDACGapLogged logs a gap in the URBs that come back as a stream
// plays, as when a phone froze MixMusic, with the screen's state before the
// gap and after, as turning the screen on thaws it; not the URBs' pace.
func TestDACGapLogged(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastClock(t)
		defer func(was time.Duration) { gapTime = was }(gapTime)
		gapTime = 300 * time.Millisecond
		lines := logged(t)
		d := k.newDAC(k.alt16)
		d.screenOff = true
		h, x := held(t, d)
		defer h.drop(x)
		s, _, err := playDAC(x, 48000, 16, false)
		if err != nil {
			t.Fatal(err)
		}
		defer s.close()
		s.start()
		playURBs(t, d, 10)
		gaps := func() []string {
			var out []string
			for _, l := range lines() {
				if strings.Contains(l, "no URB came back") {
					out = append(out, l)
				}
			}
			return out
		}
		if got := gaps(); len(got) > 0 {
			t.Fatalf("logged a gap at the URBs' pace: %v", got)
		}
		at := time.Now()
		waitDAC(t, d, "a gap", func() bool { return time.Since(at) > 2*gapTime })
		// The screen turned on, which ends a freeze of MixMusic's on some
		// phones: the gap was with the screen off.
		d.mu.Lock()
		d.screenOff = false
		d.mu.Unlock()
		d.play(1)
		waitDAC(t, d, "the gap logged", func() bool { return len(gaps()) > 0 })
		if got := gaps(); len(got) != 1 || !strings.Contains(got[0], "the screen off, on now") {
			t.Errorf("logged %v, want one gap, the screen off, on now", got)
		}
	})
}

// TestAudioInterfaces lists the audio interfaces of the configuration a
// DAC is in, not another's, each once whatever its alt settings, and its
// AudioControl interface apart: what the link claims, and Android's driver
// has to have again.
func TestAudioInterfaces(t *testing.T) {
	iface := func(n, alt, class, subclass byte) []byte { return []byte{9, 4, n, alt, 0, class, subclass, 0, 0} }
	config := func(value byte, ifaces ...[]byte) []byte {
		body := slices.Concat(ifaces...)
		total := 9 + len(body)
		return append([]byte{9, 2, byte(total), byte(total >> 8), byte(len(ifaces)), value, 0, 0x80, 50}, body...)
	}
	raw := slices.Concat([]byte{18, 1, 0, 2, 0, 0, 0, 64, 0x34, 0x12, 0x78, 0x56, 0, 1, 1, 2, 3, 2},
		config(1, iface(0, 0, 1, 1), iface(1, 0, 1, 2), iface(1, 1, 1, 2), iface(2, 0, 1, 3), iface(3, 0, 3, 0)),
		config(2, iface(0, 0, 1, 1), iface(4, 0, 1, 2)))
	for _, c := range []struct {
		config        int
		control, want []int
	}{
		{1, []int{0}, []int{0, 1, 2}},
		{2, []int{0}, []int{0, 4}},
		{3, nil, nil},
	} {
		control, all := audioInterfaces(raw, c.config)
		if !slices.Equal(control, c.control) || !slices.Equal(all, c.want) {
			t.Errorf("configuration %d: %v, %v; want %v, %v", c.config, control, all, c.control, c.want)
		}
	}
	if control, all := audioInterfaces(raw[:20], 1); control != nil || all != nil {
		t.Errorf("cut short: %v, %v", control, all)
	}
}

// TestDACCloseCountsNoCancelled counts no packet failed of the URBs a
// stream's close kills, in alt setting 0, as their packets come back with a
// status: they didn't fail, the stream stopped. Those that fail as it
// plays count.
func TestDACCloseCountsNoCancelled(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastClock(t)
		lines := logged(t)
		d := k.newDAC(k.alt16)
		d.lossy = func(n int) bool { return n == 0 }
		h, x := held(t, d)
		defer h.drop(x)
		s, _, err := playDAC(x, 48000, 16, false)
		if err != nil {
			t.Fatal(err)
		}
		s.start()
		playURBs(t, d, 2*dataURBs)
		d.mu.Lock()
		flying := len(d.flight)
		d.mu.Unlock()
		if err := s.close(); err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(lines(), func(l string) bool { return strings.Contains(l, "URBs sent") })
		if i < 0 {
			t.Fatal("close logged nothing")
		}
		// The first URB played lost each of its packets.
		want := fmt.Sprintf(", %d packets failed,", k.per*int(urbTime/time.Millisecond))
		if l := lines()[i]; flying == 0 || !strings.Contains(l, want) {
			t.Errorf("%d URBs in flight as it closed, logged %q; want %q", flying, l, want)
		}
	})
}

// TestDACRecordNotWritten claims no DAC whose record isn't on disk, as on a
// full or read-only disk: a MixMusic killed would leave it with no driver,
// and no start would give it back. The stream plays through Android, and
// the driver tries again later; nothing of the record stays in memory.
func TestDACRecordNotWritten(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		file := filepath.Join(t.TempDir(), "file")
		if err := os.WriteFile(file, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		d := k.newDAC(k.alt16)
		// A folder that can't be made: a file is where it would be.
		d.records = &keeper{path: filepath.Join(file, "devices.json"), giveBack: nothingChanged}
		h := d.holder()
		for range 2 {
			_, err := h.take(d.now())
			var r *dacRetry
			if !errors.As(err, &r) || !strings.Contains(err.Error(), "record wasn't kept") {
				t.Errorf("taken: %v, want a try again for the record", err)
			}
			// Tried again at once, as after the wait.
			h.mu.Lock()
			delete(h.retry, d.info.key())
			h.mu.Unlock()
		}
		d.mu.Lock()
		steps := slices.Clone(d.steps)
		links := d.links
		d.mu.Unlock()
		if claimed(steps) || links != 0 || !allBound(d.driversNow()) {
			t.Errorf("did %v, %d links open, drivers %v; want no claim, none open, Android's", steps, links, d.driversNow())
		}
		if _, ok := d.records.record(d.info.id); ok {
			t.Error("a record that isn't on disk stays in memory")
		}
	})
}
