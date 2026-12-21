//go:build windows && (amd64 || arm64) && !noasio

package output

// The outputs of an ASIO driver a stream plays on (#928), on the fake
// driver of asio_fake_windows_test.go: the pair Options.FirstOutput asks
// for, and how many the driver has, which Mode tells where the stream
// plays on the driver and where it can't.

import (
	"errors"
	"runtime"
	"slices"
	"testing"
)

// openFakeOn opens a stream on the fake driver f's outputs from first, and
// returns it and what it tells, and the goroutines before.
func openFakeOn(t *testing.T, f *fakeASIO, first int) (*Stream, *counted, int) {
	t.Helper()
	goroutines := runtime.NumGoroutine()
	c := &counted{}
	useFake(t, f, c.fallback)
	s, err := Open(Options{
		Render: c.render, Device: asioPrefix + fakeCLSID, FirstOutput: first, Rate: 48000,
		Moved: func(fallback bool) {
			c.mu.Lock()
			c.moved = append(c.moved, fallback)
			c.mu.Unlock()
		},
		Mode: func(m Mode) {
			c.mu.Lock()
			c.modes = append(c.modes, m)
			c.mu.Unlock()
		},
	})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return s, c, goroutines
}

// TestASIOPlaysOutputsAsked plays on the third and fourth outputs of a
// driver of six, as Options ask, and tells the driver has six.
func TestASIOPlaysOutputsAsked(t *testing.T) {
	f := newFakeASIO()
	f.outputs = 6
	s, told, goroutines := openFakeOn(t, f, 2)
	played(t, f, 6)
	f.mu.Lock()
	infos := slices.Clone(f.infos)
	f.mu.Unlock()
	s.Stop()
	checkClean(t, f, goroutines)
	if len(infos) != 2 || infos[0].ChannelNum != 2 || infos[1].ChannelNum != 3 {
		t.Errorf("buffers %+v, want outputs 2 and 3, counted from 0", infos)
	}
	moved, modes, reasons := told.told()
	if !slices.Equal(moved, []bool{false}) || len(modes) != 1 || !modes[0].Exclusive || modes[0].Outputs != 6 ||
		len(reasons) != 0 {
		t.Errorf("told moved %v, modes %+v, reasons %v; want the driver's 6 outputs, played to alone", moved, modes, reasons)
	}
}

// TestASIOTellsOutputsFallingBack asks for outputs 5 and 6 of a driver of
// four: the stream plays on the default device, says why, and tells that
// the driver has four, so that another pair can be chosen.
func TestASIOTellsOutputsFallingBack(t *testing.T) {
	f := newFakeASIO()
	f.outputs = 4
	s, told, goroutines := openFakeOn(t, f, 4)
	waitFor(t, "the default device playing", func() bool {
		moved, _, _ := told.told()
		return slices.Contains(moved, true)
	})
	s.Stop()
	checkClean(t, f, goroutines)
	_, modes, reasons := told.told()
	var few *ASIOOutputs
	if len(reasons) != 1 || !errors.As(reasons[0], &few) || *few != (ASIOOutputs{First: 4, Outputs: 4}) ||
		!errors.Is(reasons[0], ErrASIOOutputs) {
		t.Fatalf("reasons %v, want outputs 5 and 6 of 4", reasons)
	}
	if len(modes) == 0 {
		t.Fatal("no mode told")
	}
	if last := modes[len(modes)-1]; last.Exclusive || last.Outputs != 4 || last.Shared != reasons[0] {
		t.Errorf("last mode %+v, want shared, for %v, of a driver of 4 outputs", last, reasons[0])
	}
}
