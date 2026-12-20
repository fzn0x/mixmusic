package app

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/audio/output"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// TestASIODriversListed lists the ASIO drivers the registry has, as a test
// gives them, those that can't play with why, in a build that plays
// through them, and none in other builds, whatever the registry has
// (#928).
func TestASIODriversListed(t *testing.T) {
	drivers := []output.ASIODriver{
		{Device: output.Device{ID: "asio:{232685C6-6548-49D8-846D-4141A3EF7560}", Name: "ASIO4ALL v2"}},
		{Device: output.Device{ID: "asio:{00000000-0000-0000-0000-000000000032}", Name: "Old interface"},
			Unavailable: output.ErrASIO32Bit},
	}
	a := newQuietApp(t, func(o *Options) {
		o.ASIODrivers = func() ([]output.ASIODriver, error) { return drivers, nil }
	})
	got, err := (&Player{a}).ASIODrivers(context.Background())
	var want []output.ASIODriver
	if settings.ASIODrivers {
		want = drivers
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("listed %+v, %v; want %+v", got, err, want)
	}
}

// TestASIOOutputsKept plays an ASIO driver chosen alone, Exclusive mode's
// switch off, and keeps the outputs it told it has while other outputs of
// it, or another device, are chosen: the pair chosen reopens the output,
// and forgets how the last one played (#928).
func TestASIOOutputsKept(t *testing.T) {
	if !settings.ExclusiveModes || !settings.ASIODrivers {
		t.Skip("this build plays through no ASIO driver")
	}
	a := newQuietApp(t, nil)
	p := &Player{a}
	choose := func(d settings.OutputDevice) {
		t.Helper()
		st := a.settings.Get()
		st.OutputDevice = d
		if _, err := (&Preferences{a}).Set(st); err != nil {
			t.Fatal(err)
		}
	}
	driver := settings.OutputDevice{ID: "asio:{232685C6-6548-49D8-846D-4141A3EF7560}", Name: "ASIO4ALL v2"}
	choose(driver)
	if !a.exclusiveOutput() || !p.Exclusive().On {
		t.Fatalf("the driver doesn't play alone: %+v", p.Exclusive())
	}
	opts := audio.OutputOptions{Channels: 2, Bits: 24, Rate: 48000}
	alone := output.Mode{Exclusive: true, Bits: 24, Rate: 48000, Channels: 2, Outputs: 6}
	a.outputMode(driver, opts, alone)
	if x := p.Exclusive(); !x.Told || x.Outputs != 6 {
		t.Errorf("told %+v, want 6 outputs", x)
	}

	headphones := driver
	headphones.FirstOutput = 2
	choose(headphones)
	if got := a.chosenOutput(); got != headphones {
		t.Errorf("the engine opens %+v, want outputs 3 and 4", got)
	}
	// The output of outputs 1 and 2, as it stops, isn't how the pair
	// chosen plays.
	a.outputMode(driver, opts, alone)
	if x := p.Exclusive(); x.Told || x.Outputs != 6 || x.Device != headphones {
		t.Errorf("on outputs 3 and 4: %+v, want none told yet, and the driver's 6 outputs", x)
	}

	choose(settings.OutputDevice{ID: "dac", Name: "USB DAC"})
	if x := p.Exclusive(); x.On || x.Outputs != 0 {
		t.Errorf("on a device, Exclusive mode's switch off: %+v", x)
	}
	choose(headphones)
	if x := p.Exclusive(); x.Outputs != 6 {
		t.Errorf("back on the driver: %+v, want its 6 outputs", x)
	}
}

// TestASIONote tells, as an ASIO driver chosen can't play, that the
// system's default device plays in its place, not that the driver went
// away until it's back: one for 32-bit apps only never comes back (#928).
func TestASIONote(t *testing.T) {
	a := newQuietApp(t, nil)
	driver := settings.OutputDevice{ID: "asio:{00000000-0000-0000-0000-000000000032}", Name: "Old interface"}
	if _, err := (&Preferences{a}).Update(func(s *settings.Settings) { s.OutputDevice = driver }); err != nil {
		t.Fatal(err)
	}
	notes := make(chan string, 4)
	defer a.OnOutputDevice(func(note string) { notes <- note })()
	a.outputMoved(driver, true)
	a.outputMoved(driver, false)
	want := locales.AsioFellBack("Old interface")
	if !settings.ASIODrivers {
		want = locales.OutputGone("Old interface")
	}
	for _, w := range []string{want, locales.OutputBack("Old interface")} {
		select {
		case got := <-notes:
			if got != w {
				t.Errorf("note %q, want %q", got, w)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("no note, want %q", w)
		}
	}
}
