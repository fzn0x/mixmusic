package output

import (
	"encoding/binary"
	"errors"
	"math"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakePhone is a phone's output, as internal/phoneaudio's: Write waits while
// it holds ahead frames, until the test plays some, and Delay is what it
// holds and its latency.
type fakePhone struct {
	mu      sync.Mutex
	changed sync.Cond
	latency int
	// What the stream did.
	rate, ahead   int
	opens, closes int
	samples       []float32 // every sample written, in order
	writes        []int     // the bytes of each write
	held          int
	waiting       int // writes waiting for room
	// What it did on a USB device: the device it opened, "" while it
	// plays on the phone, in format, and the bytes written to it.
	device      string
	format      usbFormat
	deviceOpens int
	raw         []byte
	// What it does.
	openErr, writeErr error
	// usb are the USB devices it lists, route how it plays one it opens,
	// deviceErr why it can't open one.
	usb       []usbDevice
	route     usbRoute
	deviceErr error
	// lists counts the times the stream listed the USB devices.
	lists int
}

func newFakePhone() *fakePhone {
	f := &fakePhone{latency: 480}
	f.changed.L = &f.mu
	return f
}

func (f *fakePhone) Open(rate, ahead int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rate, f.ahead = rate, ahead
	f.device, f.format, f.held = "", usbFormat{}, 0
	if errors.Is(f.writeErr, errDeviceGone) {
		f.writeErr = nil
	}
	f.opens++
	return f.openErr
}

func (f *fakePhone) Devices() []usbDevice {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lists++
	return slices.Clone(f.usb)
}

// checked waits until the stream looked for its device twice more, as it
// does each checkInterval: what it did at the first is done.
func (f *fakePhone) checked(t *testing.T) {
	t.Helper()
	f.mu.Lock()
	n := f.lists
	f.mu.Unlock()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		f.mu.Lock()
		done := f.lists >= n+2
		f.mu.Unlock()
		if done {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("waited for the stream's checks")
		}
	}
}

func (f *fakePhone) OpenDevice(id string, format usbFormat, ahead int) (usbRoute, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deviceOpens++
	if f.deviceErr != nil {
		return usbRoute{}, f.deviceErr
	}
	f.rate, f.ahead = format.rate, ahead
	f.device, f.format, f.held = id, format, 0
	return f.route, nil
}

// frame is the bytes of a frame the fake takes now. Under mu.
func (f *fakePhone) frame() int {
	if f.device == "" {
		return 8
	}
	return f.format.channels * f.format.samples.bytes()
}

func (f *fakePhone) Write(b []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for f.held >= f.ahead && f.writeErr == nil {
		f.waiting++
		f.changed.Broadcast()
		f.changed.Wait()
		f.waiting--
	}
	if f.writeErr != nil {
		return f.writeErr
	}
	f.writes = append(f.writes, len(b))
	if f.device != "" {
		f.raw = append(f.raw, b...)
	} else {
		for i := 0; i+4 <= len(b); i += 4 {
			f.samples = append(f.samples, math.Float32frombits(binary.NativeEndian.Uint32(b[i:])))
		}
	}
	f.held += len(b) / f.frame()
	f.changed.Broadcast()
	return nil
}

func (f *fakePhone) Delay() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.held + f.latency
}

func (f *fakePhone) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closes++
	f.changed.Broadcast()
	return nil
}

// play has the fake output play frames of what it holds.
func (f *fakePhone) play(frames int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.held = max(0, f.held-frames)
	f.changed.Broadcast()
}

// fail has Write fail with err from now on.
func (f *fakePhone) fail(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.writeErr = err
	f.changed.Broadcast()
}

// waitFull waits until the fake holds ahead frames, and the stream waits to
// write the next period: it told Delay after the last.
func (f *fakePhone) waitFull(t *testing.T) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		f.mu.Lock()
		for f.ahead == 0 || f.held < f.ahead || f.waiting == 0 {
			f.changed.Wait()
		}
		f.mu.Unlock()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the stream never filled the output")
	}
}

// counting renders frames whose samples count the periods rendered, from
// 1, and remembers the channels it was asked for.
type counting struct {
	periods  atomic.Int64
	channels atomic.Int64
}

func (c *counting) render(out []float32, ch int) {
	n := c.periods.Add(1)
	c.channels.Store(int64(ch))
	for i := range out {
		out[i] = float32(n)
	}
}

// TestPhoneStreamRate plays at the rate its Options ask: the output opens
// at it, 40 ms of it ahead, and takes periods of 10 ms of it.
func TestPhoneStreamRate(t *testing.T) {
	f := newFakePhone()
	var c counting
	s, err := openPhone(f, Options{Render: c.render, Rate: 44100}, errPhoneInterrupted)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		go func() {
			for range 100 {
				f.play(441)
				time.Sleep(time.Millisecond)
			}
		}()
		s.Stop()
	}()
	f.waitFull(t)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.rate != 44100 || f.ahead != 1764 {
		t.Errorf("opened at %d Hz, %d frames ahead; want 44100, 1764", f.rate, f.ahead)
	}
	if len(f.writes) == 0 || f.writes[0] != 441*2*4 {
		t.Errorf("writes of %v bytes, want %d: 10 ms of float32 stereo", f.writes, 441*2*4)
	}
	if got, want := s.Delay(), time.Duration(f.held+f.latency)*time.Second/44100; got != want {
		t.Errorf("Delay() = %v, want %v", got, want)
	}
}

// TestPhoneStream writes periods of 10 ms of stereo to the phone's output,
// as render made them, keeps 40 ms ahead of it, and tells as Delay what the
// output holds and its latency. It writes again as the output plays.
func TestPhoneStream(t *testing.T) {
	f := newFakePhone()
	var c counting
	s, err := openPhone(f, Options{Channels: Surround, Render: c.render, Failed: func(err error) { t.Errorf("the stream failed: %v", err) }}, errPhoneInterrupted)
	if err != nil {
		t.Fatal(err)
	}
	f.waitFull(t)

	f.mu.Lock()
	if f.rate != Rate || f.ahead != Rate*40/1000 {
		t.Errorf("opened at %d Hz, %d frames ahead; want %d, %d", f.rate, f.ahead, Rate, Rate*40/1000)
	}
	if len(f.writes) != 4 {
		t.Errorf("%d periods written to fill 40 ms, want 4", len(f.writes))
	}
	for i, n := range f.writes {
		if n != periodFrames*2*4 {
			t.Errorf("write %d of %d bytes, want %d: 10 ms of float32 stereo", i, n, periodFrames*2*4)
		}
	}
	for i, v := range f.samples {
		if want := float32(i/(periodFrames*2) + 1); v != want {
			t.Fatalf("sample %d is %v, want %v: the periods as render made them, in order", i, v, want)
		}
	}
	f.mu.Unlock()
	if ch := c.channels.Load(); ch != 2 {
		t.Errorf("render asked for %d channels, want 2: phones play stereo", ch)
	}
	// What it holds, then the latency, of 10 ms.
	if got, want := s.Delay(), 50*time.Millisecond; got != want {
		t.Errorf("Delay() = %v, want %v", got, want)
	}

	// As the output plays a period, the stream writes the next, and no
	// more: the fifth render is the fifth write's, and the sixth waits for
	// the output with its period.
	f.play(periodFrames)
	f.waitFull(t)
	f.mu.Lock()
	written := len(f.writes)
	f.mu.Unlock()
	if written != 5 {
		t.Errorf("%d periods written after one played, want 5", written)
	}

	stopped := make(chan struct{})
	go func() {
		s.Stop()
		close(stopped)
	}()
	// The output plays on, as a phone's does, so the stream's write ends.
	for {
		f.play(periodFrames)
		select {
		case <-stopped:
		case <-time.After(time.Millisecond):
			continue
		}
		break
	}
	rendered := c.periods.Load()
	time.Sleep(20 * time.Millisecond)
	if c.periods.Load() != rendered {
		t.Error("render was called after Stop")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.opens != 1 || f.closes != 1 {
		t.Errorf("the output opened %d times and closed %d, want once each", f.opens, f.closes)
	}
}

// errPhoneInterrupted is the fake output's error for a write the system
// interrupted, as phoneaudio.ErrInterrupted is the phone's.
var errPhoneInterrupted = errors.New("the system took the audio")

// TestPhoneStreamFails ends the stream once the phone's output stops of
// itself, or the system interrupts it, as for a phone call, or render
// panics: Failed is told why, the output closes, and Stop returns at once
// after.
func TestPhoneStreamFails(t *testing.T) {
	stopped := errors.New("the engine stopped")
	for _, tt := range []struct {
		name        string
		render      func([]float32, int)
		fail        error
		want        string
		interrupted bool
	}{
		{name: "the output stops", render: func(out []float32, _ int) { clear(out) }, fail: stopped, want: "the phone's audio output stopped: the engine stopped"},
		{name: "the system interrupts it", render: func(out []float32, _ int) { clear(out) }, fail: errPhoneInterrupted, want: "the system took the audio", interrupted: true},
		{name: "render panics", render: func([]float32, int) { panic("no") }, want: "rendering the audio failed: no"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakePhone()
			failed := make(chan error, 1)
			s, err := openPhone(f, Options{Render: tt.render, Failed: func(err error) { failed <- err }}, errPhoneInterrupted)
			if err != nil {
				t.Fatal(err)
			}
			if tt.fail != nil {
				f.waitFull(t)
				f.fail(tt.fail)
			}
			select {
			case err := <-failed:
				if !strings.Contains(err.Error(), tt.want) {
					t.Errorf("failed with %q, want %q", err, tt.want)
				}
				if tt.fail != nil && !errors.Is(err, tt.fail) {
					t.Errorf("failed with %v, which isn't the output's error", err)
				}
				if errors.Is(err, ErrInterrupted) != tt.interrupted {
					t.Errorf("failed with %v: interrupted %v, want %v", err, errors.Is(err, ErrInterrupted), tt.interrupted)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("Failed wasn't called")
			}
			s.Stop()
			f.mu.Lock()
			defer f.mu.Unlock()
			if f.closes != 1 {
				t.Errorf("the output closed %d times, want once", f.closes)
			}
		})
	}
}

// TestPhoneStreamOpenFails returns the error of an output that can't open,
// closed, and never renders.
func TestPhoneStreamOpenFails(t *testing.T) {
	f := newFakePhone()
	f.openErr = errors.New("no audio session")
	var c counting
	if _, err := openPhone(f, Options{Render: c.render, Failed: func(err error) { t.Errorf("Failed(%v)", err) }}, errPhoneInterrupted); !errors.Is(err, f.openErr) {
		t.Fatalf("openPhone: %v, want %v", err, f.openErr)
	}
	time.Sleep(20 * time.Millisecond)
	if c.periods.Load() != 0 {
		t.Error("rendered for an output that didn't open")
	}
	if f.closes != 1 {
		t.Errorf("the output closed %d times, want once", f.closes)
	}
}

// TestPhoneStreamStopsQuietly calls no Failed for a write that fails once
// Stop asked for the end, as one the output's Close cut short.
func TestPhoneStreamStopsQuietly(t *testing.T) {
	f := newFakePhone()
	s, err := openPhone(f, Options{Render: func(out []float32, _ int) { clear(out) }, Failed: func(err error) { t.Errorf("Failed(%v) after Stop", err) }}, errPhoneInterrupted)
	if err != nil {
		t.Fatal(err)
	}
	f.waitFull(t)
	s.stopping.Store(true)
	f.fail(errors.New("closed meanwhile"))
	s.Stop()
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closes != 1 {
		t.Errorf("the output closed %d times, want once", f.closes)
	}
}
