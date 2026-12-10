package output

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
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
