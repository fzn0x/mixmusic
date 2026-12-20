package main

import (
	"errors"
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/audio/output"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// testDrivers are the ASIO drivers of the tests: one that plays, one
// installed for 32-bit apps only, and one whose file is gone.
var testDrivers = []output.ASIODriver{
	{Device: output.Device{ID: "asio:{232685C6-6548-49D8-846D-4141A3EF7560}", Name: "ASIO4ALL v2"}},
	{Device: output.Device{ID: "asio:{00000000-0000-0000-0000-000000000032}", Name: "Old interface"}, Unavailable: output.ErrASIO32Bit},
	{Device: output.Device{ID: "asio:{00000000-0000-0000-0000-0000000000AB}", Name: "Gone driver"}, Unavailable: output.ErrASIOMissing},
}

// TestASIOChoices offers the ASIO drivers that play, after the devices,
// and the driver chosen though it can't play, with its pair of outputs, or
// as not connected once the drivers are listed; a menu, which can't show
// the logo, names the driver chosen alone, by its name (#928).
func TestASIOChoices(t *testing.T) {
	if !settings.ASIODrivers {
		t.Skip("this build plays through no ASIO driver")
	}
	titles := func(cs []outputChoice) (out []string) {
		for _, c := range cs {
			title := c.title()
			if c.Chosen {
				title = "* " + title
			}
			out = append(out, title)
		}
		return out
	}
	driver := locales.AsioDriver()
	asio4all := settings.OutputDevice{ID: testDrivers[0].ID, Name: "ASIO4ALL v2", FirstOutput: 2}
	old := settings.OutputDevice{ID: testDrivers[1].ID, Name: "Old interface"}
	for _, c := range []struct {
		name   string
		listed bool
		chosen settings.OutputDevice
		offer  bool
		want   []string
	}{
		{"offered", true, settings.OutputDevice{}, true, []string{"ASIO4ALL v2 · " + driver}},
		{"chosen", true, asio4all, true, []string{"* ASIO4ALL v2 · " + driver}},
		{"chosen, for 32-bit apps", true, old, true, []string{"ASIO4ALL v2 · " + driver, "* Old interface · " + driver}},
		{"uninstalled", true, settings.OutputDevice{ID: "asio:{00000000-0000-0000-0000-000000000099}", Name: "Interface"}, true,
			[]string{"ASIO4ALL v2 · " + driver, "* Interface · " + locales.OutputChoiceNotConnected()}},
		{"before they're listed", false, settings.OutputDevice{ID: "asio:{00000000-0000-0000-0000-000000000099}", Name: "Interface"},
			true, []string{"* Interface · " + driver}},
		{"a menu, the driver chosen", true, asio4all, false, []string{"* ASIO4ALL v2"}},
		{"a menu, none chosen", true, settings.OutputDevice{ID: "sp"}, false, nil},
	} {
		drivers := testDrivers
		if !c.listed {
			drivers = nil
		}
		got := asioChoices(drivers, c.listed, c.chosen, c.offer)
		if !slices.Equal(titles(got), c.want) {
			t.Errorf("%s:\n%q\nwant\n%q", c.name, titles(got), c.want)
		}
		for _, o := range got {
			if o.Chosen && o.Device != c.chosen {
				t.Errorf("%s: the driver chosen is %+v, want %+v, its outputs kept", c.name, o.Device, c.chosen)
			}
		}
	}
	// The devices' choices leave the driver chosen to asioChoices.
	if got := outputChoices(nil, true, asio4all); len(got) != 1 || got[0].Chosen {
		t.Errorf("the devices' choices on an ASIO driver: %+v", got)
	}
}

// TestASIOWhy tells why an ASIO driver chosen can't play, and that the
// system's default device plays in its place; errors not of a driver's
// are exclusive mode's (#928).
func TestASIOWhy(t *testing.T) {
	const name = "Interface"
	fallback := " " + locales.AsioFallback()
	failure := &output.ASIOFailure{Call: "init", Message: "no device"}
	for _, c := range []struct {
		err  error
		want string
	}{
		{&output.ASIOOutputs{First: 2, Outputs: 2}, locales.AsioNoOutputs(name, 3, 4) + fallback},
		{output.ErrASIO32Bit, locales.Asio32Bit(name) + fallback},
		{output.ErrASIOMissing, locales.AsioMissing(name) + fallback},
		{output.ErrASIOFormat, locales.AsioFormat(name) + fallback},
		{output.ErrASIOStalled, locales.AsioStopped(name) + fallback},
		{output.ErrASIOHung, locales.AsioStopped(name) + fallback},
		{output.ErrASIOResets, locales.AsioStopped(name) + fallback},
		{failure, locales.AsioFailed(name, failure.Error()) + fallback},
		{output.ErrASIOBusy, locales.AsioFailed(name, output.ErrASIOBusy.Error()) + fallback},
		{output.ErrExclusiveBusy, ""},
		{errors.New("output: WASAPI: error 0x88890020"), ""},
	} {
		if got := asioWhy(name, c.err); got != c.want {
			t.Errorf("%v: %q, want %q", c.err, got, c.want)
		}
	}
	if got := exclusiveWhy(name, output.ErrASIO32Bit, 44100); got != locales.Asio32Bit(name)+fallback {
		t.Errorf("Exclusive mode's words for a driver for 32-bit apps: %q", got)
	}
}
