//go:build darwin && !ios && (amd64 || arm64)

package output

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// hogTarget returns the device a test takes in hog mode: one that isn't
// the default, else, with MIXMUSIC_HOG_DEFAULT=1, the default one, whose
// other apps then go silent for a moment. It opens the device, so it runs
// only with MIXMUSIC_AUDIO=1.
func hogTarget(t *testing.T) (Device, uint32) {
	t.Helper()
	if os.Getenv("MIXMUSIC_AUDIO") != "1" {
		t.Skip("MIXMUSIC_AUDIO=1 runs the tests that open the audio device")
	}
	devices, err := Devices()
	if err != nil {
		t.Skip(err)
	}
	var dev Device
	for _, d := range devices {
		if !d.Default || dev.ID == "" && os.Getenv("MIXMUSIC_HOG_DEFAULT") == "1" {
			dev = d
		}
	}
	if dev.ID == "" {
		t.Skip("no output device but the default one: MIXMUSIC_HOG_DEFAULT=1 takes it")
	}
	if err := loadHog(); err != nil {
		t.Fatal(err)
	}
	id, _, ok := outputDevice(dev.ID)
	if !ok {
		t.Fatalf("%q isn't there", dev.ID)
	}
	return dev, id
}

// deviceState is what a test reads of a device: its hog mode, its rate,
// its physical format and its volume.
type deviceState struct {
	owner  int32
	rate   float64
	format audioStreamBasicDescription
	levels string
}

func stateOf(t *testing.T, id uint32) deviceState {
	t.Helper()
	var s deviceState
	getProperty(id, kAudioDevicePropertyHogMode, kAudioObjectPropertyScopeGlobal, 0, &s.owner)
	getProperty(id, kAudioDevicePropertyNominalSampleRate, kAudioObjectPropertyScopeGlobal, 0, &s.rate)
	if streams := listProperty[uint32](id, kAudioDevicePropertyStreams, kAudioDevicePropertyScopeOutput); len(streams) > 0 {
		getProperty(streams[0], kAudioStreamPropertyPhysicalFormat, kAudioObjectPropertyScopeGlobal, 0, &s.format)
	}
	if v, levels, mute := openCoreAudioVolume(id); v != nil {
		s.levels = fmt.Sprint(levels, mute)
	}
	return s
}

// otherRate is a rate the device lists other than the one it plays at,
// for a test to ask for, 0 for none.
func otherRate(id uint32, now float64) int {
	streams := listProperty[uint32](id, kAudioDevicePropertyStreams, kAudioDevicePropertyScopeOutput)
	if len(streams) == 0 {
		return 0
	}
	for _, l := range listProperty[audioStreamRangedDescription](streams[0], kAudioStreamPropertyAvailablePhysicalFormats, kAudioObjectPropertyScopeGlobal) {
		lf := listedOf(l)
		for _, r := range []int{44100, 96000, 88200, 48000} {
			if lf.channels > 0 && float64(r) != now && lf.least <= float64(r) && float64(r) <= lf.most {
				return r
			}
		}
	}
	return 0
}

// TestHogStream plays a second of silence on a device to itself, in hog
// mode, at a rate other than the one it plays at where it lists one: Mode
// tells, before render plays, that it has it, at which rate and depth;
// the device is the process's, at that rate; an Audio Queue plays on it,
// as render is called for about as many frames as play; and stopping
// gives the device back its rate, its format, its volume and hog mode.
// Another process plays on it meanwhile, which Core Audio keeps going,
// unheard, as it does the other apps' audio: what it rendered is logged.
func TestHogStream(t *testing.T) {
	dev, id := hogTarget(t)
	before := stateOf(t, id)
	rate := otherRate(id, before.rate)
	if rate == 0 {
		rate = int(before.rate)
	}
	t.Logf("on %q: %+v; asking %d Hz", dev.Name, before, rate)
	var frames atomic.Int64
	var mu sync.Mutex
	var told []Mode
	s, err := Open(Options{
		Channels:  2,
		Render:    func(out []float32, ch int) { clear(out); frames.Add(int64(len(out) / ch)) },
		Failed:    func(err error) { t.Errorf("the stream failed: %v", err) },
		Device:    dev.ID,
		Exclusive: true,
		Bits:      16,
		Rate:      rate,
		Volume:    1,
		Mode: func(m Mode) {
			if frames.Load() != 0 {
				t.Errorf("Mode told %+v after render played", m)
			}
			mu.Lock()
			told = append(told, m)
			mu.Unlock()
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	time.Sleep(300 * time.Millisecond)
	during := stateOf(t, id)
	other := otherProcess(t, dev.ID)
	time.Sleep(700 * time.Millisecond)
	s.Stop()
	elapsed := time.Since(start)
	after := stateOf(t, id)
	mu.Lock()
	defer mu.Unlock()
	if len(told) == 0 {
		t.Fatal("Mode told nothing")
	}
	m := told[0]
	t.Logf("mode %+v; during %+v; another process rendered %d frames; after %+v", m, during, other, after)
	if !m.Exclusive {
		t.Fatalf("plays shared: %v", m.Shared)
	}
	if m.Rate != rate || m.Bits == 0 || m.Channels != 2 {
		t.Errorf("mode %+v, asked %d Hz", m, rate)
	}
	if during.owner != int32(os.Getpid()) || during.rate != float64(m.Rate) || int(during.format.bitsPerChannel) != m.Bits {
		t.Errorf("while it played, the device had %+v", during)
	}
	want := elapsed.Seconds() * float64(m.Rate)
	if got := float64(frames.Load()); got < want*0.8 || got > want*1.2+float64(m.Rate)/10 {
		t.Errorf("rendered %.0f frames in %v, want about %.0f: no queue plays on the device in hog mode", got, elapsed, want)
	}
	if after.owner != -1 || after.rate != before.rate || after.format != before.format || after.levels != before.levels {
		t.Errorf("after the stream, the device has %+v, not %+v", after, before)
	}
}

// otherProcess runs this test's TestHogHelper in a process of its own,
// which plays half a second of silence on the device of the UID uid, and
// returns how many frames it rendered.
func otherProcess(t *testing.T, uid string) int {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestHogHelper$", "-test.v")
	cmd.Env = append(os.Environ(), "MIXMUSIC_HOG_HELPER="+uid)
	out, _ := cmd.CombinedOutput()
	for line := range strings.SplitSeq(string(out), "\n") {
		if n, ok := strings.CutPrefix(strings.TrimSpace(line), "rendered "); ok {
			frames, _ := strconv.Atoi(strings.Fields(n)[0])
			return frames
		}
	}
	t.Logf("the other process: %s", out)
	return 0
}

// TestHogHelper is the other process of TestHogStream and TestHogCrash.
func TestHogHelper(t *testing.T) {
	uid := os.Getenv("MIXMUSIC_HOG_HELPER")
	if uid == "" {
		t.Skip("run by TestHogStream")
	}
	if path := os.Getenv("MIXMUSIC_HOG_CRASH"); path != "" {
		// Take the device and end, as a crash does, with its record kept.
		records.mu.Lock()
		records.path, records.loaded = path, false
		records.mu.Unlock()
		rate, _ := strconv.Atoi(os.Getenv("MIXMUSIC_HOG_RATE"))
		if _, err := takeHog(uid, 16, rate); err != nil {
			fmt.Println("took nothing:", err)
		}
		os.Exit(0)
	}
	var frames atomic.Int64
	s, err := Open(Options{Channels: 2, Render: func(out []float32, ch int) { clear(out); frames.Add(int64(len(out) / ch)) }, Device: uid})
	if err == nil {
		time.Sleep(500 * time.Millisecond)
		s.Stop()
	}
	fmt.Printf("rendered %d frames (%v)\n", frames.Load(), err)
}

// TestHogCrash takes a device in a process that ends with it taken, as a
// crash does: hog mode goes with the process, and the next start gives
// the device back the rate and the format it had, from the record the
// process kept.
func TestHogCrash(t *testing.T) {
	dev, id := hogTarget(t)
	before := stateOf(t, id)
	rate := otherRate(id, before.rate)
	if rate == 0 {
		t.Skip("the device lists no other rate")
	}
	path := filepath.Join(t.TempDir(), "devices.json")
	cmd := exec.Command(os.Args[0], "-test.run=^TestHogHelper$", "-test.v")
	cmd.Env = append(os.Environ(), "MIXMUSIC_HOG_HELPER="+dev.ID, "MIXMUSIC_HOG_CRASH="+path, "MIXMUSIC_HOG_RATE="+strconv.Itoa(rate))
	out, _ := cmd.CombinedOutput()
	time.Sleep(200 * time.Millisecond)
	crashed := stateOf(t, id)
	t.Logf("before %+v; after the crash %+v (%s)", before, crashed, strings.TrimSpace(string(out)))
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the process kept no record: %v", err)
	}
	if crashed.owner != -1 {
		t.Errorf("hog mode stayed with process %d after it ended", crashed.owner)
	}
	if crashed.rate == before.rate {
		t.Errorf("the process didn't change the rate: %v", crashed.rate)
	}
	records.mu.Lock()
	records.path, records.loaded, records.held = path, false, nil
	records.mu.Unlock()
	records.recover()
	time.Sleep(200 * time.Millisecond)
	after := stateOf(t, id)
	if after.rate != before.rate || after.format != before.format {
		t.Errorf("the next start left the device at %+v, not %+v", after, before)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("the record stayed: %v", err)
	}
	records.mu.Lock()
	records.path, records.loaded, records.held = "", false, nil
	records.mu.Unlock()
}

// TestHogVolume checks that a stream that has a device with a volume of
// its own to itself plays at it: opening never raises it, the stream sets
// it, and stopping gives the device the level it had.
func TestHogVolume(t *testing.T) {
	dev, id := hogTarget(t)
	v, levels, _ := openCoreAudioVolume(id)
	if v == nil {
		t.Skip("the device has no volume of its own")
	}
	had := v.had
	var mu sync.Mutex
	var told []Mode
	s, err := Open(Options{Channels: 2, Render: func(out []float32, _ int) { clear(out) }, Device: dev.ID, Exclusive: true, Volume: 1,
		Mode: func(m Mode) { mu.Lock(); told = append(told, m); mu.Unlock() }})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	mu.Lock()
	m := told[0]
	mu.Unlock()
	if !m.Exclusive || !m.DeviceVolume {
		s.Stop()
		t.Skipf("plays %+v", m)
	}
	level := func() float64 {
		w, _, _ := openCoreAudioVolume(id)
		return w.had
	}
	if now := level(); now > had+0.01 {
		t.Errorf("opening raised the volume from %v to %v dB", had, now)
	}
	s.SetDeviceVolume(0.01)
	time.Sleep(100 * time.Millisecond)
	now := level()
	s.Stop()
	after := level()
	t.Logf("had %v dB (%v), at the gain 0.01 %v dB, after %v dB", had, levels, now, after)
	if after != had {
		t.Errorf("after the stream, the volume is %v dB, not %v", after, had)
	}
	if had > -39 && now > -39 {
		t.Errorf("the gain 0.01 left the volume at %v dB", now)
	}
}
