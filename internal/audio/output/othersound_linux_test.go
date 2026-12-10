//go:build linux && !android && (amd64 || arm64)

package output

import (
	"os"
	"os/exec"
	"testing"
	"time"
	"unsafe"
)

// TestSinkInputLayout lays out pa_sink_input_info as libpulse's
// introspect.h does on 64-bit systems, up to the fields the reading reads.
func TestSinkInputLayout(t *testing.T) {
	var i paSinkInputInfo
	for _, c := range []struct {
		name      string
		got, want uintptr
	}{
		{"client", unsafe.Offsetof(i.client), 20},
		{"sink", unsafe.Offsetof(i.sink), 24},
		{"proplist", unsafe.Offsetof(i.proplist), 344},
		{"corked", unsafe.Offsetof(i.corked), 352},
	} {
		if c.got != c.want {
			t.Errorf("%s at %d, want %d", c.name, c.got, c.want)
		}
	}
}

// TestHeardOf counts the uncorked streams of other apps on the sink
// MixMusic plays on, and a call's on any sink.
func TestHeardOf(t *testing.T) {
	other := sinkInput{sink: 1, client: 7, app: "Firefox", binary: "firefox"}
	with := func(f func(*sinkInput)) []sinkInput {
		in := other
		f(&in)
		return []sinkInput{in}
	}
	for _, c := range []struct {
		name    string
		inputs  []sinkInput
		exclude []string
		want    OtherSound
	}{
		{"another app's stream", []sinkInput{other}, nil, OtherSound{Sound: true}},
		{"nothing", nil, nil, OtherSound{}},
		{"corked", with(func(in *sinkInput) { in.corked = true }), nil, OtherSound{}},
		{"MixMusic's own", with(func(in *sinkInput) { in.app, in.binary = pulseApp, "mixmusic" }), nil, OtherSound{}},
		{"a module's", with(func(in *sinkInput) { in.client = paInvalidIndex }), nil, OtherSound{}},
		{"an event's", with(func(in *sinkInput) { in.role = "event" }), nil, OtherSound{}},
		{"on another sink", with(func(in *sinkInput) { in.sink = 2 }), nil, OtherSound{}},
		{"a call on another sink", with(func(in *sinkInput) { in.sink, in.role = 2, "phone" }), nil, OtherSound{Sound: true, Call: true}},
		{"an app excluded by binary", []sinkInput{other}, []string{"FIREFOX"}, OtherSound{}},
		{"an app excluded by name", with(func(in *sinkInput) { in.app, in.binary = "Spotify", "" }), []string{"spotify"}, OtherSound{}},
		{"another excluded", []sinkInput{other}, []string{"spotify", ""}, OtherSound{Sound: true}},
	} {
		if got := heardOf(c.inputs, 1, c.exclude); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
	if got := heardOf([]sinkInput{other}, paInvalidIndex, nil); got.Sound {
		t.Error("a stream counted with no sink known")
	}
}

// TestWatchOtherSound has paplay play a silent file, as another app would,
// on the default sink, and the reading tell a stream plays within a second
// of its start, and none within a second of its end. The test's own
// stream, which carries MixMusic's name, never counts. With
// MIXMUSIC_AUDIO=1, where a PulseAudio server, or PipeWire's, answers.
func TestWatchOtherSound(t *testing.T) {
	if os.Getenv("MIXMUSIC_AUDIO") != "1" {
		t.Skip("MIXMUSIC_AUDIO=1 runs the tests that open the audio device")
	}
	if !OtherSoundAvailable() {
		t.Skip("no PulseAudio server answers")
	}
	paplay, err := exec.LookPath("paplay")
	if err != nil {
		t.Skip(err)
	}
	var r reading
	stop, err := WatchOtherSound(WatchOptions{Changed: r.changed})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	own, err := Start(2, func(out []float32, _ int) { clear(out) }, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer own.Stop()
	time.Sleep(1500 * time.Millisecond)
	if r.now().Sound {
		t.Fatalf("MixMusic's own stream counted: %+v", r.seen)
	}
	cmd := exec.Command(paplay, silentWAV(t, 3))
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()
	took := waitFor(t, "paplay's stream read", 3*time.Second, func() bool { return r.now().Sound })
	t.Logf("paplay's stream read after %v", took.Round(time.Millisecond))
	if took > time.Second {
		t.Errorf("paplay's stream read after %v, more than a second", took)
	}
	done := make(chan time.Time, 1)
	go func() {
		cmd.Wait()
		done <- time.Now()
	}()
	ended := <-done
	waitFor(t, "no stream once paplay ends", 3*time.Second, func() bool { return !r.now().Sound })
	r.mu.Lock()
	gone := r.at.Sub(ended)
	t.Logf("paplay's end read %v after it exited; readings told: %+v", gone.Round(time.Millisecond), r.seen)
	r.mu.Unlock()
	if gone > time.Second {
		t.Errorf("paplay's end read %v after it exited, more than a second", gone)
	}
	// Stopping ends the reading's goroutine and its connection.
	stop()
	stop()
}
