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
	w.starts = nil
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
