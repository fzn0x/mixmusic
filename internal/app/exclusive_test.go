package app

import (
	"errors"
	"sync"
	"testing"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/audio/output"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// TestExclusiveFromSettings takes the device chosen to itself while
// Exclusive mode is on, where the system can, and never the system's
// default, whose devices then list those to itself too; the player then
// hears the settings with the effects set aside, which keep their values.
func TestExclusiveFromSettings(t *testing.T) {
	a := newQuietApp(t, nil)
	p := &Player{a}
	set := func(change func(*settings.Settings)) {
		t.Helper()
		st := a.settings.Get()
		change(&st)
		if _, err := (&Preferences{a}).Set(st); err != nil {
			t.Fatal(err)
		}
	}
	set(func(st *settings.Settings) { st.ExclusiveMode, st.Crossfade, st.SongSpeed = true, 6, 1.5 })
	if a.exclusiveOutput() || p.Exclusive().On {
		t.Error("exclusive on the system's default device")
	}
	// The switch is on, greyed out: the devices listed are those a stream
	// to itself plays on too, for one of them to be chosen (#659).
	if a.exclusiveAsked() != settings.ExclusiveModes {
		t.Errorf("the switch on lists the devices to itself: %v, where the system can %v", a.exclusiveAsked(), settings.ExclusiveModes)
	}
	dac := settings.OutputDevice{ID: "dac", Name: "USB DAC"}
	set(func(st *settings.Settings) { st.OutputDevice = dac })
	on := settings.ExclusiveModes
	if a.exclusiveOutput() != on || p.Exclusive().On != on || p.Exclusive().Device != dac {
		t.Errorf("on the DAC, where the system can %v: %v, %+v", on, a.exclusiveOutput(), p.Exclusive())
	}
	got := playerServices{a}.Settings()
	if on && (got.Crossfade != 0 || got.SongSpeed != 1) {
		t.Errorf("the player hears a crossfade of %d s at the speed %v", got.Crossfade, got.SongSpeed)
	}
	if st := a.settings.Get(); st.Crossfade != 6 || st.SongSpeed != 1.5 {
		t.Errorf("the settings lost their crossfade and speed: %d, %v", st.Crossfade, st.SongSpeed)
	}
}

// outputSettled waits for the output's work asked for so far to end: it
// tells the windows once more as it ran, beside the settings that asked
// for it (outputwork.go).
func outputSettled(t *testing.T, a *App) {
	t.Helper()
	until(t, "the output's work to end", func() bool {
		w := &a.output.work
		w.mu.Lock()
		defer w.mu.Unlock()
		return !w.running && w.next == nil
	})
}

// TestOutputMode hears how an output that asked for the device to itself
// plays: the engine hears it, and the windows, once for each change; a
// mode of a device chosen before is the engine's alone; and choosing
// another device forgets it.
func TestOutputMode(t *testing.T) {
	if !settings.ExclusiveModes {
		t.Skip("this system takes no device to itself")
	}
	a := newQuietApp(t, nil)
	p := &Player{a}
	dac := settings.OutputDevice{ID: "dac", Name: "USB DAC"}
	st := a.settings.Get()
	st.ExclusiveMode, st.OutputDevice = true, dac
	if _, err := (&Preferences{a}).Set(st); err != nil {
		t.Fatal(err)
	}
	outputSettled(t, a)
	var mu sync.Mutex
	told, played := 0, []audio.Played{}
	defer a.OnExclusive(func() { mu.Lock(); told++; mu.Unlock() })()
	opts := audio.OutputOptions{Channels: 2, Bits: 16, Played: func(pl audio.Played) { mu.Lock(); played = append(played, pl); mu.Unlock() }}

	exclusive := output.Mode{Exclusive: true, Bits: 16, Rate: output.Rate, Channels: 2, DeviceVolume: true}
	a.outputMode(dac, opts, exclusive)
	a.outputMode(dac, opts, exclusive)
	if x := p.Exclusive(); !x.Told || !x.Mode.Equal(exclusive) {
		t.Errorf("told %+v", x)
	}
	busy := output.Mode{Rate: output.Rate, Channels: 2, Shared: output.ErrExclusiveBusy}
	a.outputMode(dac, opts, busy)
	a.outputMode(settings.OutputDevice{ID: "old"}, opts, exclusive)
	mu.Lock()
	if told != 2 || len(played) != 4 || !played[0].Exclusive || !played[0].DeviceVolume || played[0].Bits != 16 || played[2].Exclusive {
		t.Errorf("the windows were told %d times, the engine %+v", told, played)
	}
	mu.Unlock()
	if x := p.Exclusive(); !errors.Is(x.Mode.Shared, output.ErrExclusiveBusy) {
		t.Errorf("after the busy device: %+v", x)
	}

	// An output asked for a track's 44.1 kHz, which plays at 88.2 kHz in
	// its place: the engine hears the rate, the windows the rate asked.
	cd := opts
	cd.Rate = 44100
	doubled := output.Mode{Exclusive: true, Bits: 24, Rate: 88200, Channels: 2}
	a.outputMode(dac, cd, doubled)
	mu.Lock()
	if last := played[len(played)-1]; last.Rate != 88200 || told != 3 {
		t.Errorf("the engine heard %+v, the windows were told %d times", last, told)
	}
	mu.Unlock()
	if x := p.Exclusive(); x.Asked != 44100 || x.Mode.Rate != 88200 {
		t.Errorf("at 88.2 kHz for 44.1: %+v", x)
	}
	// The same mode for another rate asked tells the windows again.
	cd.Rate = 22050
	a.outputMode(dac, cd, doubled)
	mu.Lock()
	if told != 4 {
		t.Errorf("the windows were told %d times", told)
	}
	mu.Unlock()

	st.OutputDevice = settings.OutputDevice{ID: "speakers", Name: "Speakers"}
	if _, err := (&Preferences{a}).Set(st); err != nil {
		t.Fatal(err)
	}
	if x := p.Exclusive(); x.Told || x.Device.ID != "speakers" {
		t.Errorf("on another device: %+v", x)
	}
}
