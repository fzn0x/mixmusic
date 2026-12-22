package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/audio"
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
	if !settings.ASIODrivers {
		t.Skip("this build plays through no ASIO driver")
	}
	const name = "Interface"
	fallback := " " + locales.AsioFallback()
	failure := &output.ASIOFailure{Call: "init", Message: "no device"}
	hardware := &output.ASIOFailure{Call: "createBuffers", Err: errors.New("asio: the hardware doesn't work (ASE_HWMalfunction)")}
	host := &output.ASIOFailure{Call: "CoInitializeEx", Err: errors.New("HRESULT 0x80010106")}
	for _, c := range []struct {
		err  error
		want string
	}{
		{&output.ASIOOutputs{First: 2, Outputs: 2}, locales.AsioNoOutputs(name, 3, 4) + fallback},
		{output.ErrASIO32Bit, locales.Asio32Bit(name) + fallback},
		{output.ErrASIOX64, locales.AsioX64(name) + fallback},
		{fmt.Errorf("%w (HRESULT 0x800700C1)", output.ErrASIOX64), locales.AsioX64(name) + fallback},
		{output.ErrASIOMissing, locales.AsioMissing(name) + fallback},
		{output.ErrASIOFormat, locales.AsioFormat(name) + fallback},
		{output.ErrASIOStalled, locales.AsioStopped(name) + fallback},
		{output.ErrASIOHung, locales.AsioStopped(name) + fallback},
		{output.ErrASIOResets, locales.AsioStopped(name) + fallback},
		{failure, locales.AsioFailed(name, "init: no device") + fallback},
		{hardware, locales.AsioFailed(name, "createBuffers: the hardware doesn't work (ASE_HWMalfunction)") + fallback},
		{output.ErrASIOBusy, locales.AsioStopped(name) + fallback},
		{output.ErrASIOPanel, locales.AsioPanelHolds(name) + fallback},
		// Another driver's own settings hold the driver that played.
		{&output.ASIOPanelHeld{Name: "Other"}, locales.AsioPanelHolds("Other") + fallback},
		{&output.ASIOPanelHeld{}, locales.AsioPanelHolds(name) + fallback},
		// The host's own calls for the driver, and a driver's call that
		// panicked.
		{host, locales.AsioFailed(name, "CoInitializeEx: HRESULT 0x80010106") + fallback},
		{errors.New("output: ASIO: CoInitializeEx: HRESULT 0x80010106"), locales.AsioFailed(name, "CoInitializeEx: HRESULT 0x80010106") + fallback},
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
	// What the speaker button's menu and Track info say names no ASIO
	// but in the driver's own words, outside the logo's places.
	for _, err := range []error{failure, hardware, host, output.ErrASIOBusy, output.ErrASIOStalled} {
		if got := asioWhy(name, err); strings.Contains(got, "ASIO") {
			t.Errorf("%v: %q names ASIO", err, got)
		}
	}
	// Nor does what failed of a driver, of an error MixMusic's host made
	// without the driver's method.
	if got := asioDetail(errors.New("output: ASIO: CreateEvent: no memory")); got != "CreateEvent: no memory" {
		t.Errorf("what failed of the host's own error: %q", got)
	}
}

// TestASIOTrackInfoLine names ASIO and the driver in Track info's Output
// device row while the track plays through an ASIO driver, bit-perfect or
// not as the host tells, and why the driver can't play while it can't; a
// device of Exclusive mode keeps its words (#928).
func TestASIOTrackInfoLine(t *testing.T) {
	if !settings.ASIODrivers {
		t.Skip("this build plays through no ASIO driver")
	}
	driver := settings.OutputDevice{ID: testDrivers[0].ID, Name: "ASIO4ALL v2"}
	hires := audio.Format{Codec: "FLAC", SampleRate: 96000, BitDepth: 24, Channels: 2}
	alone := output.Mode{Exclusive: true, Bits: 24, Rate: 96000, Channels: 2, Outputs: 2}
	line := func(d settings.OutputDevice, m output.Mode, l audio.Loaded) (string, bool) {
		info := app.TrackInfo{Playing: true, Engine: &l, Exclusive: &app.Exclusive{On: true, Device: d, Told: true, Mode: m}}
		return exclusiveLine(info), asioLine(info)
	}
	format := locales.TrackInfoListAnd("96 kHz", locales.TrackInfoBitDepth(24))
	if got, logo := line(driver, alone, audio.Loaded{Format: hires, Gain: 1}); got != locales.AsioTrackInfo("ASIO4ALL v2", format,
		locales.TrackInfoBitPerfect()) || !logo {
		t.Errorf("bit-perfect through the driver: %q, logo %v", got, logo)
	}
	// The driver has no volume: MixMusic's below full changes the samples.
	if got, _ := line(driver, alone, audio.Loaded{Format: hires, Gain: 0.25, Volume: 0.8}); got != locales.AsioTrackInfo("ASIO4ALL v2",
		format, locales.TrackInfoVolumeAt("80")) {
		t.Errorf("MixMusic's volume at 80%%: %q", got)
	}
	shared := output.Mode{Rate: 96000, Channels: 2, Shared: output.ErrASIOStalled}
	if got, logo := line(driver, shared, audio.Loaded{Format: hires, Gain: 1}); got != locales.AsioStopped("ASIO4ALL v2")+" "+
		locales.AsioFallback() || logo {
		t.Errorf("the driver stopped: %q, logo %v", got, logo)
	}
	dac := settings.OutputDevice{ID: "dac", Name: "USB DAC"}
	if got, logo := line(dac, alone, audio.Loaded{Format: hires, Gain: 1}); got != locales.TrackInfoOutputAlone("USB DAC", format,
		locales.TrackInfoBitPerfect()) || logo {
		t.Errorf("a device of Exclusive mode: %q, logo %v", got, logo)
	}
}

// TestASIOButtonLabel names an ASIO driver that can't play by its name on
// the device button, not as not connected, which it isn't: its menu says
// why; a device that isn't there still says so (#928).
func TestASIOButtonLabel(t *testing.T) {
	driver := settings.OutputDevice{ID: testDrivers[1].ID, Name: "Old interface"}
	want := locales.OutputChoiceButton("Old interface")
	if !settings.ASIODrivers {
		// A build without ASIO takes a driver's ID for a device that isn't
		// there.
		want = locales.OutputChoiceButtonFallback("Old interface")
	}
	if got := outputButtonLabel(driver, true); got != want {
		t.Errorf("a driver that can't play: %q, want %q", got, want)
	}
	if got := outputButtonLabel(settings.OutputDevice{ID: "dac", Name: "USB DAC"}, true); got != locales.OutputChoiceButtonFallback("USB DAC") {
		t.Errorf("a DAC unplugged: %q", got)
	}
}

// TestASIOPanelWhy tells why an ASIO driver shows no settings of its own,
// as a toast tells it, naming no ASIO (#928).
func TestASIOPanelWhy(t *testing.T) {
	const name = "Interface"
	failed := &output.ASIOFailure{Call: "controlPanel", Message: "no device"}
	for _, c := range []struct {
		err  error
		want string
	}{
		{output.ErrASIONoPanel, locales.AsioPanelNone(name)},
		{failed, locales.AsioPanelFailed(name, "controlPanel: no device")},
		{output.ErrASIOHung, locales.AsioStopped(name)},
		{output.ErrASIO32Bit, locales.Asio32Bit(name)},
	} {
		got := asioPanelWhy(name, c.err)
		if got != c.want {
			t.Errorf("%v: %q, want %q", c.err, got, c.want)
		}
		if strings.Contains(got, "ASIO") {
			t.Errorf("%v: %q names ASIO", c.err, got)
		}
	}
}

// TestASIOWhyOfAnotherBuild says nothing of why a driver's ID chosen, as
// from a computer that plays through ASIO drivers, plays on the default
// device in a build that plays through none: it's a device that isn't
// there, which Output device's own words tell (#928).
func TestASIOWhyOfAnotherBuild(t *testing.T) {
	if got := exclusiveWhy("Interface", output.ErrASIOUnavailable, 44100); got != "" {
		t.Errorf("a build without ASIO: %q", got)
	}
}

// TestASIOPairs offers each pair of a driver's outputs, the pair chosen
// though the driver hasn't it, and no more than the settings keep (#928).
func TestASIOPairs(t *testing.T) {
	for _, c := range []struct {
		outputs, first int
		want           []int
	}{
		{2, 0, []int{0}},
		{3, 0, []int{0}},
		{8, 0, []int{0, 2, 4, 6}},
		{0, 4, []int{0, 2, 4}},
		{4, 6, []int{0, 2, 4, 6}},
	} {
		if got := asioPairs(c.outputs, c.first); !slices.Equal(got, c.want) {
			t.Errorf("%d outputs, from %d: %v, want %v", c.outputs, c.first, got, c.want)
		}
	}
	got := asioPairs(100000, 0)
	if len(got) != settings.MaxFirstOutput/2+1 || got[len(got)-1] != settings.MaxFirstOutput {
		t.Errorf("a driver of 100000 outputs: %d pairs, the last from %d", len(got), got[len(got)-1])
	}
}

// TestASIOChoicesX64Twin finds the x64 driver chosen beside the Arm driver
// of its name, as the list keeps it, and notes neither it nor an x64 twin
// unchosen (#928).
func TestASIOChoicesX64Twin(t *testing.T) {
	if !settings.ASIODrivers {
		t.Skip("this build plays through no ASIO driver")
	}
	drivers := []output.ASIODriver{
		{Device: output.Device{ID: "asio:{00000000-0000-0000-0000-000000000001}", Name: "Card USB"}},
		{Device: output.Device{ID: "asio:{00000000-0000-0000-0000-000000000002}", Name: "Card USB"}, Unavailable: output.ErrASIOX64},
		{Device: output.Device{ID: "asio:{00000000-0000-0000-0000-000000000003}", Name: "FlexASIO"}, Unavailable: output.ErrASIOX64},
	}
	chosen := settings.OutputDevice{ID: drivers[1].ID, Name: "Card USB"}
	got := asioChoices(drivers, true, chosen, true)
	for _, c := range got {
		if c.Detail == locales.OutputChoiceNotConnected() {
			t.Errorf("the x64 driver chosen is listed, yet %q: %+v", c.Detail, got)
		}
	}
	if len(got) != 2 || !got[1].Chosen || got[0].Chosen {
		t.Errorf("the driver chosen and the one that plays: %+v", got)
	}
	notes := asioNotes(drivers)
	if len(notes) != 1 || notes[0].Name != "FlexASIO" {
		t.Errorf("notes of the x64 twin and of FlexASIO: %+v, want FlexASIO alone", notes)
	}
}

// TestASIOChoicesOfOneName tells apart drivers of one name by a number, as
// devices of one name are, so that the list chooses the one picked (#928).
func TestASIOChoicesOfOneName(t *testing.T) {
	if !settings.ASIODrivers {
		t.Skip("this build plays through no ASIO driver")
	}
	drivers := []output.ASIODriver{
		{Device: output.Device{ID: "asio:{00000000-0000-0000-0000-000000000001}", Name: "Interface"}},
		{Device: output.Device{ID: "asio:{00000000-0000-0000-0000-000000000002}", Name: "Interface"}},
	}
	chosen := settings.OutputDevice{ID: drivers[1].ID, Name: "Interface"}
	got := asioChoices(drivers, true, chosen, true)
	driver := locales.AsioDriver()
	if len(got) != 2 || got[0].title() != "Interface · 1 · "+driver || got[1].title() != "Interface · 2 · "+driver ||
		got[0].Chosen || !got[1].Chosen {
		t.Errorf("two drivers of one name: %+v", got)
	}
}
