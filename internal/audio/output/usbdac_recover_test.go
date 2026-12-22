package output

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio/usbaudio"
	"github.com/fzn0x/mixmusic/internal/audio/usbaudio/usbfs"
)

// The next start of a MixMusic that was killed as its driver held a USB
// DAC (#1209, recoverDAC): the kernel released the DAC without binding
// Android's driver, so other apps don't play to it, at the level MixMusic
// had it at. The start finds it by its record, and gives it back, its
// levels first.

// recovering returns a keeper of the file at path that gives the DACs of
// its records back as the next start does, through d's USB host.
func recovering(d *fakeDAC, path string) *keeper {
	return &keeper{path: path, giveBack: nothingChanged,
		renew: func(r deviceRecord) (deviceRecord, bool) { return recoverDAC(fakeUSBHost{d}, r) }}
}

// holdOnce has h take d, play to it at 0.1 of its own volume, stop, and
// let it go, as a stream does: whatever fails, as after a kill.
func holdOnce(h *dacHolder, d *fakeDAC) {
	x, err := h.take(d.now())
	if err != nil {
		return
	}
	if ds, _, err := playDAC(x, 96000, 24, false); err == nil {
		if ds.volume != nil {
			_ = ds.volume.open(0.1)
		}
		_ = ds.close()
	}
	h.drop(x)
}

// killedDAC returns a fake DAC of k at -3 dB that a MixMusic held, as
// holdOnce does, killed at its step at, from 1, none for 0, and the file of its
// records: what that MixMusic writes after, the file doesn't get.
func killedDAC(t *testing.T, k dacKind, at int) (*fakeDAC, string) {
	t.Helper()
	d := k.newDAC(k.alt24)
	d.volume = newVolume(-3, -60, 0, 0.5)
	path := filepath.Join(t.TempDir(), "devices.json")
	dead := &keeper{path: path, giveBack: nothingChanged}
	d.records, d.killAt = dead, at
	d.killed = func() {
		dead.mu.Lock()
		defer dead.mu.Unlock()
		dead.path = ""
	}
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		d.playing(stop, nil)
	}()
	holdOnce(d.holder(), d)
	close(stop)
	<-done
	return d, path
}

// TestDACKilledEachStep kills MixMusic at each step of a hold in turn, as
// the DAC sees them, and starts it again on the same file: each time the
// DAC ends with Android's driver, at the level it was found at, with no
// record left, and never two links open at once.
func TestDACKilledEachStep(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastVolume(t)
		d, _ := killedDAC(t, k, 0)
		steps := slices.Clone(d.steps)
		if !slices.ContainsFunc(steps, func(s string) bool { return strings.HasPrefix(s, "level") }) {
			t.Fatalf("held: %v, want its volume set", steps)
		}
		t.Logf("killed at each of %v", steps)
		for at := 1; at <= len(steps); at++ {
			d, path := killedDAC(t, k, at)
			if !slices.ContainsFunc(d.steps, func(s string) bool { return strings.HasPrefix(s, "killed") }) {
				t.Fatalf("not killed at %d, %s", at, steps[at-1])
			}
			recovering(d, path).recover()
			db, _ := d.volumeAt()
			_, err := os.Stat(path)
			d.mu.Lock()
			most := d.most
			d.mu.Unlock()
			if got := d.driversNow(); !allBound(got) || db != -3 || !os.IsNotExist(err) || most != 1 {
				t.Errorf("killed at %s: drivers %v, at %.2f dB, file %v, %d links at once; want Android's, -3, none, 1",
					steps[at-1], got, db, err, most)
			}
		}
	})
}

// TestDACRecoveredLevels gives back the level a MixMusic killed as it
// played left, before it gives the DAC back, and reads it.
func TestDACRecoveredLevels(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastVolume(t)
		d := k.newDAC(k.alt24)
		d.volume = newVolume(-3, -60, 0, 0.5)
		path := filepath.Join(t.TempDir(), "devices.json")
		d.records = &keeper{path: path, giveBack: nothingChanged}
		_, v := heldVolume(t, d.holder(), d, 0.1)
		_ = v.stream.close()
		d.kill()
		if db, _ := d.volumeAt(); !near(db, -23) {
			t.Fatalf("killed at %.2f dB, want -23", db)
		}
		d.mu.Lock()
		from := len(d.steps)
		d.mu.Unlock()
		recovering(d, path).recover()
		d.mu.Lock()
		steps := d.steps[from:]
		for i := range steps {
			steps[i], _, _ = strings.Cut(steps[i], "+")
		}
		steps = compact(steps)
		d.mu.Unlock()
		want := []string{"open", "descriptors", "driver 0", "driver 1", "claim 0", "claim 1", "level",
			"release 1", "release 0", "driver 0", "driver 1", "close"}
		if !slices.Equal(steps, want) {
			t.Errorf("did\n%v\nwant\n%v", steps, want)
		}
		if db, _ := d.volumeAt(); db != -3 {
			t.Errorf("at %.2f dB, want -3", db)
		}
	})
}

// recordOf returns the record of a claim of d, as the driver keeps it
// before its first claim, with its volume at db where levels is set.
func recordOf(d *fakeDAC, levels bool, db float64) deviceRecord {
	r := deviceRecord{Device: d.info.id, USB: &usbRecord{Path: d.info.path, Boot: 7, Vendor: d.info.vendor, Product: d.info.product,
		Config: 1, Control: []int{0}, Had: []int{0, 1}}}
	if levels {
		v := volumesOf(d.dev.Configs[0])[dacUnitID{0, 2}][0]
		l := make([]usbaudio.Level, len(v.Channels))
		for i := range l {
			l[i] = usbaudio.Level(db * 256)
		}
		r.USB.Volumes = []usbVolumeRecord{{Interface: 0, Unit: 2, Levels: l}}
	}
	return r
}

// TestDACRecoveryVoid forgets a record of a DAC unplugged since, of
// another start of Android, of another product, or in another
// configuration: it opens nothing, but to read the configuration, and
// claims nothing.
func TestDACRecoveryVoid(t *testing.T) {
	for _, c := range []struct {
		name   string
		change func(r *usbRecord, d *fakeDAC)
		opens  int
	}{
		{"unplugged", func(_ *usbRecord, d *fakeDAC) { d.gone = true }, 0},
		{"plugged in again", func(r *usbRecord, _ *fakeDAC) { r.Path = "/dev/bus/usb/001/009" }, 0},
		{"another start of Android", func(r *usbRecord, _ *fakeDAC) { r.Boot = 6 }, 0},
		{"a start of Android not known", func(r *usbRecord, d *fakeDAC) { r.Boot, d.boot = 0, -1 }, 0},
		{"another product", func(r *usbRecord, _ *fakeDAC) { r.Product++ }, 0},
		{"another configuration", func(r *usbRecord, _ *fakeDAC) { r.Config = 2 }, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			eachKind(t, func(t *testing.T, k dacKind) {
				d := k.newDAC(k.alt16)
				d.volume = newVolume(-23, -60, 0, 0.5)
				r := recordOf(d, true, -3)
				c.change(r.USB, d)
				path := filepath.Join(t.TempDir(), "devices.json")
				next := recovering(d, path)
				next.put(r)
				next.recover()
				d.mu.Lock()
				steps := slices.Clone(d.steps)
				d.mu.Unlock()
				if _, ok := next.record(r.Device); ok || claimed(steps) || d.opens != c.opens {
					t.Errorf("kept %v, did %v, opened %d times; want it forgotten, nothing claimed, opened %d times", ok, steps, d.opens, c.opens)
				}
				if db, _ := d.volumeAt(); db != -23 {
					t.Errorf("at %.2f dB, want it left at -23", db)
				}
			})
		})
	}
}

// TestDACRecoveryAsksNot keeps the record of a DAC that MixMusic isn't
// allowed to use, and asks for nothing: the next take does.
func TestDACRecoveryAsksNot(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		d := k.newDAC(k.alt16)
		d.info.allowed = false
		k2 := recovering(d, filepath.Join(t.TempDir(), "devices.json"))
		k2.put(recordOf(d, false, 0))
		k2.recover()
		if asks, opens, _ := d.counts(); asks != 0 || opens != 0 {
			t.Errorf("asked %d times, opened %d", asks, opens)
		}
		if _, ok := k2.record(d.info.id); !ok {
			t.Error("the record went")
		}
	})
}

// TestDACRecoveryFound leaves a DAC alone that Android's driver has back,
// or another app's: it claims nothing. Android's, the record goes, but
// where it holds levels that didn't go back, which the next take gives
// back; an app's, it stays. AudioControl Android's alone, the streaming
// interface not, isn't back: the recovery goes on.
func TestDACRecoveryFound(t *testing.T) {
	for _, c := range []struct {
		name          string
		drivers       map[int]string
		levels, claim bool
		kept          bool
	}{
		{"Android's", map[int]string{0: sndUSBAudio, 1: sndUSBAudio}, false, false, false},
		{"Android's, its levels not back", map[int]string{0: sndUSBAudio, 1: sndUSBAudio}, true, false, true},
		{"an app's", map[int]string{0: usbfsDriver, 1: ""}, true, false, true},
		{"AudioControl alone", map[int]string{0: sndUSBAudio, 1: ""}, true, true, false},
		{"none", map[int]string{0: "", 1: ""}, true, true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			eachKind(t, func(t *testing.T, k dacKind) {
				d := k.newDAC(k.alt16)
				d.volume = newVolume(-23, -60, 0, 0.5)
				d.drivers, d.claimers = maps.Clone(c.drivers), map[int]*fakeLink{}
				k2 := recovering(d, filepath.Join(t.TempDir(), "devices.json"))
				k2.put(recordOf(d, c.levels, -3))
				k2.recover()
				d.mu.Lock()
				steps := slices.Clone(d.steps)
				d.mu.Unlock()
				_, kept := k2.record(d.info.id)
				if claimed(steps) != c.claim || kept != c.kept {
					t.Errorf("did %v, kept %v; want claimed %v, kept %v", steps, kept, c.claim, c.kept)
				}
				if c.claim {
					if db, _ := d.volumeAt(); db != -3 || !allBound(d.driversNow()) {
						t.Errorf("at %.2f dB, drivers %v; want -3, Android's", db, d.driversNow())
					}
				}
			})
		})
	}
}

// TestDACRecoveryNotBack keeps the record of a DAC Android's driver doesn't
// bind again, claimed and released once more, and Settings say so; one
// whose drivers can't be asked is given back all the same, and its record
// goes, as nothing tells otherwise.
func TestDACRecoveryNotBack(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		d := k.newDAC(k.alt16)
		d.drivers, d.claimers = map[int]string{0: "", 1: ""}, map[int]*fakeLink{}
		d.unbound = 2
		defer clearNotBack(d.info.key())
		k2 := recovering(d, filepath.Join(t.TempDir(), "devices.json"))
		k2.put(recordOf(d, false, 0))
		k2.recover()
		if _, ok := k2.record(d.info.id); !ok || NotGivenBack() != "Tiny DAC" {
			t.Errorf("kept %v, Settings say %q; want it kept, the DAC named", ok, NotGivenBack())
		}

		d = k.newDAC(k.alt16)
		d.drivers, d.claimers = map[int]string{0: "", 1: ""}, map[int]*fakeLink{}
		d.driverErr = usbfs.Errno(13)
		k2 = recovering(d, filepath.Join(t.TempDir(), "devices.json"))
		k2.put(recordOf(d, false, 0))
		k2.recover()
		d.mu.Lock()
		steps := slices.Clone(d.steps)
		d.mu.Unlock()
		if _, ok := k2.record(d.info.id); ok || !claimed(steps) || !slices.Contains(steps, "release 0") {
			t.Errorf("kept %v, did %v; want it claimed, released and forgotten", ok, steps)
		}
	})
}

// TestDACRecoveryLevelsOnce gives a DAC's levels back once: where Android
// doesn't take the DAC back, the record stays without them, so that the
// starts after, and the next stream, leave its knob alone, turned since.
func TestDACRecoveryLevelsOnce(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		d := k.newDAC(k.alt16)
		d.volume = newVolume(-23, -60, 0, 0.5)
		d.drivers, d.claimers = map[int]string{0: "", 1: ""}, map[int]*fakeLink{}
		d.unbound = 2
		defer clearNotBack(d.info.key())
		next := recovering(d, filepath.Join(t.TempDir(), "devices.json"))
		next.put(recordOf(d, true, -3))
		next.recover()
		r, ok := next.record(d.info.id)
		if db, _ := d.volumeAt(); db != -3 || !ok || len(r.USB.Volumes) > 0 || !r.USB.Released {
			t.Fatalf("at %.2f dB, record %+v, %v; want -3, kept, released, without its levels", db, r.USB, ok)
		}
		d.turn(-10)
		next = recovering(d, next.path)
		next.recover()
		if db, _ := d.volumeAt(); db != -10 {
			t.Errorf("at %.2f dB once turned, want the -10 its knob has", db)
		}
		if _, ok := next.record(d.info.id); ok || !allBound(d.driversNow()) {
			t.Errorf("kept %v, drivers %v; want it given back", ok, d.driversNow())
		}
	})
}

// TestDACRecoveryReleased leaves a DAC to Android's driver, which may play
// on it, where the start can't ask which driver has it, once a give-back
// released it after its last claim: its levels stay for the next stream.
// One no give-back released since its claim, it claims and gives back.
func TestDACRecoveryReleased(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		for _, released := range []bool{true, false} {
			d := k.newDAC(k.alt16)
			d.volume = newVolume(-23, -60, 0, 0.5)
			d.driverErr = usbfs.Errno(13)
			next := recovering(d, filepath.Join(t.TempDir(), "devices.json"))
			r := recordOf(d, true, -3)
			r.USB.Released = released
			next.put(r)
			next.recover()
			d.mu.Lock()
			steps := slices.Clone(d.steps)
			d.mu.Unlock()
			kept, ok := next.record(d.info.id)
			db, _ := d.volumeAt()
			switch {
			case released && (claimed(steps) || !ok || len(kept.USB.Volumes) == 0 || db != -23):
				t.Errorf("released: did %v, kept %+v, %v, at %.2f dB; want no claim, the record with its levels, -23", steps, kept.USB, ok,
					db)
			case !released && (!claimed(steps) || ok || db != -3):
				t.Errorf("not released: did %v, kept %v, at %.2f dB; want it claimed, forgotten, -3", steps, ok, db)
			}
		}
	})
}

// TestDACTakeWaitsForRecovery has a stream that takes the DAC wait for the
// recovery that gives it back at start, under the records' lock: never two
// links at once, which would take the interfaces from each other.
func TestDACTakeWaitsForRecovery(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		defer func(was time.Duration) { dacGrace = was }(dacGrace)
		dacGrace = time.Hour
		d := k.newDAC(k.alt16)
		d.drivers, d.claimers = map[int]string{0: "", 1: ""}, map[int]*fakeLink{}
		path := filepath.Join(t.TempDir(), "devices.json")
		k2 := recovering(d, path)
		k2.put(recordOf(d, false, 0))
		k2 = recovering(d, path)
		d.pauseAt, d.pause, d.paused = "claim", make(chan struct{}), make(chan struct{})
		waits := make(chan struct{})
		k2.waits = func() { close(waits) }
		// As KeepRecords does: the lock is the recovery's from here.
		k2.mu.Lock()
		recovered := make(chan struct{})
		go func() {
			defer close(recovered)
			defer k2.mu.Unlock()
			k2.recoverLocked()
		}()
		<-d.paused
		h := d.holder()
		h.records = k2
		taken := make(chan error, 1)
		go func() {
			x, err := h.take(d.now())
			if err == nil {
				h.give(x)
			}
			taken <- err
		}()
		// The take waits, or, were it not to, opens the DAC a second time.
		waitDAC(t, d, "the take to wait, or open", func() bool {
			select {
			case <-waits:
				return true
			default:
				return d.opens > 1
			}
		})
		close(d.pause)
		<-recovered
		if err := <-taken; err != nil {
			t.Fatal(err)
		}
		d.mu.Lock()
		most := d.most
		d.mu.Unlock()
		if most != 1 {
			t.Errorf("%d links open at once, want 1", most)
		}
	})
}
