package output

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/audio/usbaudio"
)

// TestKeeper checks the records of the devices streams changed: kept in
// their file before the change, the first of a device kept over a later
// one, forgotten once given back, and at the next start given back from
// the file, but for a device that isn't there, which keeps its record
// until a stream takes it.
func TestKeeper(t *testing.T) {
	path := filepath.Join(t.TempDir(), "devices.json")
	var gave []string
	there := map[string]bool{"dac": true}
	k := &keeper{path: path, giveBack: func(r deviceRecord) bool {
		gave = append(gave, r.Device)
		return there[r.Device]
	}}
	k.keep(deviceRecord{Device: "dac", Rate: 44100, Levels: []channelLevel{{Channel: 1, DB: -12}}})
	k.keep(deviceRecord{Device: "dac", Rate: 96000})
	k.keep(deviceRecord{Device: "hdmi", Rate: 48000, Mute: true})
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("no file after keeping: %v", err)
	}

	// The next start reads the file, as after a crash.
	next := &keeper{path: path, giveBack: k.giveBack}
	next.recover()
	if !slices.Equal(gave, []string{"dac", "hdmi"}) {
		t.Errorf("gave back %v", gave)
	}
	again := &keeper{path: path}
	again.load()
	if len(again.held) != 1 || again.held["hdmi"].Rate != 48000 || !again.held["hdmi"].Mute {
		t.Errorf("kept %+v, want hdmi's record alone", again.held)
	}
	if _, ok := again.held["dac"]; ok {
		t.Errorf("dac's record stayed after it was given back")
	}

	// hdmi is there again as a stream takes it: it gets back what it had
	// first, and its record goes.
	there["hdmi"] = true
	gave = nil
	next.leftover("hdmi")
	if !slices.Equal(gave, []string{"hdmi"}) {
		t.Errorf("gave back %v before taking hdmi", gave)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("the file stayed with no records: %v", err)
	}

	// A record kept and dropped as a stream gives the device back leaves
	// nothing.
	next.keep(deviceRecord{Device: "dac", Rate: 44100})
	next.drop("dac")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("the file stayed after the record was dropped: %v", err)
	}
}

// TestKeptVolumeGone checks a device unplugged while a stream had it
// turned down: the stream can't give it back its level as it closes, so
// its record stays, with the level the device took last, for when it's
// back. Then the next stream that takes it gives it back what it had
// first, unless its user turned it since: their level stays. A device
// there as the stream closes gets its level back from the stream alone,
// and its record goes: a mute its user set meanwhile stays.
func TestKeptVolumeGone(t *testing.T) {
	// The device, its level and its mute, and whether it's there, given
	// back as each system's giveBack does.
	there, level, muted, gave := true, -5.0, false, 0
	saved := records
	records = &keeper{path: filepath.Join(t.TempDir(), "devices.json"), giveBack: func(r deviceRecord) bool {
		if !there {
			return false
		}
		if !r.turned(level) {
			level, muted = r.Levels[0].DB, r.Mute
			gave++
		}
		return true
	}}
	t.Cleanup(func() { records = saved })
	// stream plays to the device, whose volume rounds down to step, at
	// the gain 0.1, -20 dB, and closes: unplugged first for unplug, and
	// muted by its user meanwhile for mute.
	stream := func(step float64, unplug, mute bool) *fakeVolume {
		t.Helper()
		records.leftover("dac")
		records.keep(deviceRecord{Device: "dac", Levels: []channelLevel{{DB: level}}})
		f := &fakeVolume{level: level, had: level, step: step}
		k := keepVolume(newOwnVolume(f, volumeRange{min: -60, max: 6}, level, false), "dac")
		k.open(1)
		k.set(0.1)
		f.mute, muted = mute, mute
		level = f.level
		if unplug {
			there, f.gone = false, true
		}
		k.release()
		if !unplug {
			level = f.level
		}
		return f
	}
	held := func() (deviceRecord, bool) {
		k := &keeper{path: records.path}
		k.load()
		r, ok := k.held["dac"]
		return r, ok
	}

	// Its volume has steps of 3 dB: -20 dB asked is -21 dB taken.
	stream(3, true, false)
	r, ok := held()
	if !ok {
		t.Fatal("the record of a device that wasn't there to get its level back was dropped")
	}
	if r.Levels[0].DB != -5 || r.Left == nil || *r.Left != -21 {
		t.Errorf("kept %+v, want -5 dB, left at -21 dB, as the device took it", r)
	}

	// It's back at the level the stream left it at: the next stream on it
	// gives it back what it had first, then reads that as its own.
	there = true
	records.leftover("dac")
	if gave != 1 || level != -5 {
		t.Errorf("the device is at %v dB after %d give-backs, want -5 dB", level, gave)
	}
	if _, ok := held(); ok {
		t.Error("the record stayed after the device got its level back")
	}

	// Unplugged again, and its user turned it to -8 dB before the next
	// stream: that level stays, and the next stream reads it as its own.
	stream(0, true, false)
	there, level, gave = true, -8, 0
	records.leftover("dac")
	if gave != 0 || level != -8 {
		t.Errorf("the device is at %v dB after %d give-backs, want its user's -8 dB", level, gave)
	}
	if _, ok := held(); ok {
		t.Error("the record of a device its user turned stayed")
	}

	// There as the stream closes, muted by its user as it played: the
	// stream gives it back its level, nothing else does, the mute stays,
	// and the record goes.
	f := stream(0, false, true)
	if gave != 0 || f.level != -8 || !f.mute || !muted {
		t.Errorf("closed at %v dB, mute %v, after %d give-backs; want -8 dB, still muted, none", f.level, f.mute || muted, gave)
	}
	if _, ok := held(); ok {
		t.Error("the record stayed after the stream gave the device back its level")
	}
}

// TestTurned checks when a device's level is the one a stream left it at:
// within a step or so of it, and any level where no stream left one.
func TestTurned(t *testing.T) {
	left := -20.0
	r := deviceRecord{Device: "dac", Left: &left}
	for _, c := range []struct {
		db   float64
		want bool
	}{{-20, false}, {-20.5, false}, {-19, false}, {-21.4, false}, {-18, true}, {-30, true}, {0, true}} {
		if got := r.turned(c.db); got != c.want {
			t.Errorf("at %v dB, left at -20 dB: turned %v, want %v", c.db, got, c.want)
		}
	}
	if (deviceRecord{Device: "dac"}).turned(-60) {
		t.Error("a record no stream left a level in says the device was turned")
	}
}

// TestLetGo checks a record as the stream of its device lets the device
// go: noted with the level the stream left it at where the device didn't
// take back what it had, in the file too, and forgotten where it did. A
// stream that takes the device again sets its level itself, so the record
// keeps what the device had first, but not that level. A device with no
// record gets none.
func TestLetGo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "devices.json")
	k := &keeper{path: path}
	k.letGo("hdmi", false, -10)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("a file for a device with no record: %v", err)
	}
	read := func() deviceRecord {
		next := &keeper{path: path}
		next.load()
		return next.held["dac"]
	}
	k.keep(deviceRecord{Device: "dac", Levels: []channelLevel{{DB: -5}}})
	k.letGo("dac", false, -20)
	if r := read(); r.Left == nil || *r.Left != -20 || r.Levels[0].DB != -5 {
		t.Errorf("kept %+v, want -5 dB, left at -20 dB", r)
	}
	k.keep(deviceRecord{Device: "dac", Levels: []channelLevel{{DB: -20}}})
	if r := read(); r.Left != nil || r.Levels[0].DB != -5 {
		t.Errorf("kept %+v as a stream took the device again, want -5 dB, left at no level", r)
	}
	k.letGo("dac", true, -30)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("the file stayed after the device took back what it had: %v", err)
	}
}

// TestRelease checks that Release gives back each device held, and none
// that was forgotten.
func TestRelease(t *testing.T) {
	var gave []int
	forget1 := hold(func() { gave = append(gave, 1) })
	forget2 := hold(func() { gave = append(gave, 2) })
	forget1()
	Release()
	forget2()
	Release()
	if !slices.Equal(gave, []int{2}) {
		t.Errorf("gave back %v", gave)
	}
}

// TestKeeperRecordCopies checks that a USB DAC's record is a copy down to
// its lists: one its caller changes in place leaves the keeper's alone.
func TestKeeperRecordCopies(t *testing.T) {
	k := &keeper{}
	if err := k.put(deviceRecord{Device: "dac", USB: &usbRecord{Had: []int{1, 2}, Control: []int{0},
		Volumes: []usbVolumeRecord{{Unit: 2, Levels: []usbaudio.Level{-100}}}}}); err != nil {
		t.Fatal(err)
	}
	r, _ := k.record("dac")
	r.USB.Had[0], r.USB.Control[0], r.USB.Volumes[0].Unit, r.USB.Volumes[0].Levels[0] = 9, 9, 9, 9
	got, _ := k.record("dac")
	if u := got.USB; u.Had[0] != 1 || u.Control[0] != 0 || u.Volumes[0].Unit != 2 || u.Volumes[0].Levels[0] != -100 {
		t.Errorf("the keeper's record changed with its copy: %+v", *u)
	}
}
