package app

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// toneSource is the audio of a WAV file in memory, as the engine opens it.
type toneSource struct{ *bytes.Reader }

func (toneSource) Wake()        {}
func (toneSource) Close() error { return nil }

// switchingApp is a quiet app whose engine plays a tone into no device,
// and records the device each output it starts asks for, and whether to
// itself, as startNativeWith reads them; tests choose through choose.
type switchingApp struct {
	a      *App
	e      *audio.Engine
	mu     sync.Mutex
	starts []string
	// bits are the bits each output started asked for, which only an
	// engine that plays the tracks' samples as they are asks for.
	bits []int
	// firsts are the first outputs of the driver each output started
	// asked for.
	firsts []int
	// gate, while set, holds each output that starts until it closes.
	gate chan struct{}
}

func newSwitchingApp(t *testing.T) *switchingApp {
	t.Helper()
	w := &switchingApp{a: newQuietApp(t, nil)}
	tone := toneWAV(60)
	open := func(context.Context, string, func() bool) (audio.Source, error) {
		return toneSource{bytes.NewReader(tone)}, nil
	}
	start := func(o audio.OutputOptions) (audio.Output, error) {
		w.mu.Lock()
		w.starts = append(w.starts, fmt.Sprintf("%s %v", w.a.chosenOutput().ID, w.a.exclusiveOutput()))
		w.bits = append(w.bits, o.Bits)
		w.firsts = append(w.firsts, w.a.chosenOutput().FirstOutput)
		gate := w.gate
		w.mu.Unlock()
		if gate != nil {
			<-gate
		}
		return startSilentAt(o.Rate, o.Render)
	}
	w.e = audio.NewEngineOf(open, start, engineEvents{w.a})
	t.Cleanup(w.e.Close)
	w.a.nativeOnce.Do(func() { w.a.native = w.e })
	return w
}

// choose has the settings choose the output device d.
func (w *switchingApp) choose(t *testing.T, d settings.OutputDevice) {
	t.Helper()
	if _, err := (&Preferences{w.a}).Update(func(s *settings.Settings) { s.OutputDevice = d }); err != nil {
		t.Fatal(err)
	}
}

// settled waits for the output to open as the settings last asked
// (outputwork.go).
func (w *switchingApp) settled(t *testing.T) {
	t.Helper()
	q := &w.a.output.work
	waitFor(t, "the output to open again", func() bool {
		q.mu.Lock()
		defer q.mu.Unlock()
		return !q.running
	})
}

// took returns the outputs started since the last call.
func (w *switchingApp) took() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := w.starts
	w.starts, w.bits, w.firsts = nil, nil, nil
	return out
}

// TestOutputSwitchOpensOnce has the output open once as an ASIO driver
// gives way to a device, with Exclusive mode's switch off, and back: never
// on the device to itself, as the driver played, nor on the driver as the
// device played (#928).
func TestOutputSwitchOpensOnce(t *testing.T) {
	if !settings.ExclusiveModes || !settings.ASIODrivers {
		t.Skip("this build plays through no ASIO driver")
	}
	w := newSwitchingApp(t)
	driver := settings.OutputDevice{ID: "asio:{232685C6-6548-49D8-846D-4141A3EF7560}", Name: "ASIO4ALL v2"}
	dac := settings.OutputDevice{ID: "dac", Name: "USB DAC"}
	w.choose(t, driver)
	if err := w.e.Load("tone.wav", audio.Cue{Autoplay: true}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the tone to play", func() bool { return w.e.Position() > 100*time.Millisecond })
	w.settled(t)
	w.took()
	w.choose(t, dac)
	w.settled(t)
	if got := w.took(); !slices.Equal(got, []string{"dac false"}) {
		t.Errorf("from the driver to the DAC, the output opened as %q, want once, shared", got)
	}
	w.choose(t, driver)
	w.settled(t)
	if got := w.took(); !slices.Equal(got, []string{driver.ID + " true"}) {
		t.Errorf("from the DAC to the driver, the output opened as %q, want once, alone", got)
	}
}

// TestOutputSwitchBesideTheWindow chooses an ASIO driver while the tone
// plays, whose output takes its time to open, as a driver loading does: the
// settings are saved, and the choice returns, before it opened, so that
// the window that chose doesn't wait for the driver (#928).
func TestOutputSwitchBesideTheWindow(t *testing.T) {
	if !settings.ExclusiveModes || !settings.ASIODrivers {
		t.Skip("this build plays through no ASIO driver")
	}
	w := newSwitchingApp(t)
	if err := w.e.Load("tone.wav", audio.Cue{Autoplay: true}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the tone to play", func() bool { return w.e.Position() > 100*time.Millisecond })
	w.settled(t)
	w.took()
	gate := make(chan struct{})
	w.mu.Lock()
	w.gate = gate
	w.mu.Unlock()
	driver := settings.OutputDevice{ID: "asio:{232685C6-6548-49D8-846D-4141A3EF7560}", Name: "ASIO4ALL v2"}
	saved := make(chan error, 1)
	go func() {
		_, err := (&Preferences{w.a}).Update(func(s *settings.Settings) { s.OutputDevice = driver })
		saved <- err
	}()
	select {
	case err := <-saved:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		close(gate)
		<-saved
		t.Fatal("choosing the driver waited for its output to open")
	}
	if got := w.a.chosenOutput(); got != driver {
		t.Errorf("the engine opens %+v", got)
	}
	close(gate)
	w.settled(t)
	if got := w.took(); !slices.Equal(got, []string{driver.ID + " true"}) {
		t.Errorf("the output opened as %q, want once, on the driver alone", got)
	}
}

// gated holds each output that starts from now until open is called, and
// returns open.
func (w *switchingApp) gated() (open func()) {
	gate := make(chan struct{})
	w.mu.Lock()
	w.gate = gate
	w.mu.Unlock()
	return func() {
		w.mu.Lock()
		w.gate = nil
		w.mu.Unlock()
		close(gate)
	}
}

// started waits for n outputs to have started since the last took.
func (w *switchingApp) started(t *testing.T, n int) {
	t.Helper()
	waitFor(t, fmt.Sprintf("%d outputs to start", n), func() bool {
		w.mu.Lock()
		defer w.mu.Unlock()
		return len(w.starts) >= n
	})
}

// playing has the tone play on the device d, the output settled.
func (w *switchingApp) playing(t *testing.T, d settings.OutputDevice) {
	t.Helper()
	w.choose(t, d)
	if err := w.e.Load("tone.wav", audio.Cue{Autoplay: true}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the tone to play", func() bool { return w.e.Position() > 100*time.Millisecond })
	w.settled(t)
	w.took()
}

// TestOutputSwitchPairsMerge chooses three pairs of an ASIO driver's
// outputs while the output opens on the first: the output opens once more,
// on the last, not once for each pair that was chosen meanwhile (#928).
func TestOutputSwitchPairsMerge(t *testing.T) {
	if !settings.ExclusiveModes || !settings.ASIODrivers {
		t.Skip("this build plays through no ASIO driver")
	}
	w := newSwitchingApp(t)
	driver := settings.OutputDevice{ID: "asio:{232685C6-6548-49D8-846D-4141A3EF7560}", Name: "ASIO4ALL v2"}
	w.playing(t, driver)
	open := w.gated()
	for _, first := range []int{2, 4, 6} {
		d := driver
		d.FirstOutput = first
		w.choose(t, d)
		if first == 2 {
			w.started(t, 1)
		}
	}
	open()
	w.settled(t)
	w.mu.Lock()
	firsts := slices.Clone(w.firsts)
	w.mu.Unlock()
	if len(firsts) > 2 || len(firsts) == 0 || firsts[len(firsts)-1] != 6 {
		t.Errorf("the output opened on the pairs from %v, want at most twice, the last on 6", firsts)
	}
}

// TestOutputSwitchJobsReversed runs the work two choices queued in the
// order they weren't made, as two goroutines choosing at once can queue
// it, a window's save and remote control's: the engine still plays the
// tracks' samples as they are exactly while the app says it plays alone
// (#928).
func TestOutputSwitchJobsReversed(t *testing.T) {
	if !settings.ExclusiveModes || !settings.ASIODrivers {
		t.Skip("this build plays through no ASIO driver")
	}
	w := newSwitchingApp(t)
	driver := settings.OutputDevice{ID: "asio:{232685C6-6548-49D8-846D-4141A3EF7560}", Name: "ASIO4ALL v2"}
	dac := settings.OutputDevice{ID: "dac", Name: "USB DAC"}
	w.playing(t, driver)
	open := w.gated()
	second := driver
	second.FirstOutput = 2
	w.choose(t, second)
	w.started(t, 1)
	w.choose(t, dac)
	first := w.queued(t)
	fourth := driver
	fourth.FirstOutput = 4
	w.choose(t, fourth)
	last := w.queued(t)
	open()
	w.settled(t)
	w.took()
	last()
	first()
	w.mu.Lock()
	bits := slices.Clone(w.bits)
	w.mu.Unlock()
	alone := w.a.exclusiveOutput()
	if !alone {
		t.Fatal("the driver chosen last doesn't play alone")
	}
	if len(bits) == 0 || bits[len(bits)-1] == 0 {
		t.Errorf("the outputs opened asking for bits %v, the last not as the tracks are, though the driver plays alone", bits)
	}
}

// queued takes the work the last choice queued out of the work, for the
// test to run.
func (w *switchingApp) queued(t *testing.T) func() {
	t.Helper()
	q := &w.a.output.work
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.next == nil {
		t.Fatal("the choice queued no work")
	}
	f := q.next
	q.next = nil
	return f
}

// TestASIOPanelTriesAgain opens the own settings of the ASIO driver
// chosen, while the system's default device plays in its place: the
// output opens again on the driver once they close, not before, and not
// once the driver plays (#928).
func TestASIOPanelTriesAgain(t *testing.T) {
	if !settings.ExclusiveModes || !settings.ASIODrivers {
		t.Skip("this build plays through no ASIO driver")
	}
	w := newSwitchingApp(t)
	var (
		mu     sync.Mutex
		asked  []string
		closed chan struct{}
	)
	w.a.opts.ASIOPanel = func(id string) (<-chan struct{}, error) {
		mu.Lock()
		defer mu.Unlock()
		asked = append(asked, id)
		return closed, nil
	}
	open := func() {
		t.Helper()
		mu.Lock()
		closed = make(chan struct{})
		mu.Unlock()
		errs := make(chan error, 1)
		(&Player{w.a}).ASIOPanel(func(err error) { errs <- err })
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	driver := settings.OutputDevice{ID: "asio:{232685C6-6548-49D8-846D-4141A3EF7560}", Name: "ASIO4ALL v2"}
	w.playing(t, driver)
	// The driver gave way to the system's default device.
	w.a.outputMoved(driver, true)
	open()
	time.Sleep(100 * time.Millisecond)
	if got := w.took(); len(got) != 0 {
		t.Errorf("the output opened as %q before the panel closed", got)
	}
	mu.Lock()
	close(closed)
	mu.Unlock()
	w.started(t, 1)
	w.settled(t)
	if got := w.took(); !slices.Equal(got, []string{driver.ID + " true"}) {
		t.Errorf("once the panel closed, the output opened as %q, want once, on the driver", got)
	}

	// Once the driver plays, a panel that closes leaves the output be.
	w.a.outputMoved(driver, false)
	open()
	mu.Lock()
	close(closed)
	mu.Unlock()
	time.Sleep(200 * time.Millisecond)
	w.settled(t)
	if got := w.took(); len(got) != 0 {
		t.Errorf("the driver plays, and the output opened again as %q", got)
	}
	mu.Lock()
	defer mu.Unlock()
	if !slices.Equal(asked, []string{driver.ID, driver.ID}) {
		t.Errorf("panels asked of %q", asked)
	}
}

// TestASIOPanelFreesAnother opens the own settings of the ASIO driver that
// plays, and chooses another driver while they show, which gives way to
// the system's default device, as the panel holds the first: once they
// close, the output opens again on the driver chosen, once (#928).
func TestASIOPanelFreesAnother(t *testing.T) {
	if !settings.ExclusiveModes || !settings.ASIODrivers {
		t.Skip("this build plays through no ASIO driver")
	}
	w := newSwitchingApp(t)
	closed := make(chan struct{})
	w.a.opts.ASIOPanel = func(string) (<-chan struct{}, error) { return closed, nil }
	first := settings.OutputDevice{ID: "asio:{232685C6-6548-49D8-846D-4141A3EF7560}", Name: "ASIO4ALL v2"}
	other := settings.OutputDevice{ID: "asio:{00000000-0000-0000-0000-0000000000B2}", Name: "Other driver"}
	w.playing(t, first)
	errs := make(chan error, 1)
	(&Player{w.a}).ASIOPanel(func(err error) { errs <- err })
	if err := <-errs; err != nil {
		t.Fatal(err)
	}
	w.choose(t, other)
	w.settled(t)
	w.took()
	// The panel holds the first driver: the other gave way.
	w.a.outputMoved(other, true)
	close(closed)
	w.started(t, 1)
	time.Sleep(100 * time.Millisecond)
	w.settled(t)
	if got := w.took(); !slices.Equal(got, []string{other.ID + " true"}) {
		t.Errorf("once the first driver's panel closed, the output opened as %q, want once, on the other", got)
	}
}

// TestASIOPanelNotADriver asks for the own settings of a device that isn't
// an ASIO driver: none show.
func TestASIOPanelNotADriver(t *testing.T) {
	a := newQuietApp(t, func(o *Options) {
		o.ASIOPanel = func(string) (<-chan struct{}, error) {
			t.Error("asked a device that isn't a driver for its panel")
			return nil, nil
		}
	})
	errs := make(chan error, 1)
	(&Player{a}).ASIOPanel(func(err error) { errs <- err })
	if err := <-errs; err == nil {
		t.Error("the system's default device showed a driver's panel")
	}
}
