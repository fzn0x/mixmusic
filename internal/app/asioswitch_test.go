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
		w.mu.Unlock()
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
	w.took()
	w.choose(t, dac)
	if got := w.took(); !slices.Equal(got, []string{"dac false"}) {
		t.Errorf("from the driver to the DAC, the output opened as %q, want once, shared", got)
	}
	w.choose(t, driver)
	if got := w.took(); !slices.Equal(got, []string{driver.ID + " true"}) {
		t.Errorf("from the DAC to the driver, the output opened as %q, want once, alone", got)
	}
}
