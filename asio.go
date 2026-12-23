package main

// ASIO drivers on Windows, on x64 and on Arm (#928), in the windows:
// Settings › Playback › Sound lists them after the output devices, those
// that can't play with why, picks the pair of outputs of one with four or
// more, opens the driver's own settings, its control panel, and shows
// Steinberg's ASIO Compatible logo whenever it lists them, as Steinberg's
// ASIO Usage Guidelines ask of every place that turns ASIO on or sets it
// up (§1f); Settings › About shows it beside the ASIO SDK's license (§1e),
// and Track info beside the line that names ASIO. The speaker button's
// menu and the mini player's panel, which can't show it, name the driver
// chosen alone, never offer one; the menu opens its settings, by its
// name. Builds that play through no ASIO driver show none of it
// (settings.ASIODrivers).

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/audio/output"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// asioDriversKey is the key the ASIO drivers load at.
const asioDriversKey = "asio-drivers"

// asioPlaying is how MixMusic's own player plays on the ASIO driver
// chosen, as Exclusive tells it: how it plays, or why it can't, and the
// outputs the driver has; tests replace it.
var asioPlaying = func(s *shell) app.Exclusive { return s.svc.Player.Exclusive() }

// asioDrivers is the ASIO drivers, as they loaded last; nil in a build
// that plays through none.
func (s *shell) asioDrivers() *loaded[[]output.ASIODriver] {
	if !settings.ASIODrivers {
		return nil
	}
	return fetch(s, asioDriversKey, s.svc.Player.ASIODrivers)
}

// asioListed is the ASIO drivers that loaded, and whether they did.
func (s *shell) asioListed() ([]output.ASIODriver, bool) {
	l := s.asioDrivers()
	if l == nil {
		return nil, false
	}
	return l.value, l.done && l.err == nil
}

// asioShown reports whether the output device's section offers ASIO
// drivers, and so shows the logo: while the registry lists one, or one is
// chosen.
func asioShown(drivers []output.ASIODriver, chosen settings.OutputDevice) bool {
	return settings.ASIODrivers && (len(drivers) > 0 || chosen.IsASIO())
}

// asioChoices lists the ASIO drivers MixMusic's own player can play
// through, by name, as the output device's list offers them after the
// devices, and the driver chosen, which keeps its outputs, while it can't
// play or isn't listed: not connected once the drivers are. offer lists
// every driver that can play, with what it is; else the one chosen alone,
// by its name, as a menu that can't show the logo names it.
func asioChoices(drivers []output.ASIODriver, listed bool, chosen settings.OutputDevice, offer bool) []outputChoice {
	if !settings.ASIODrivers {
		return nil
	}
	detail := ""
	if offer {
		detail = locales.AsioDriver()
	}
	var (
		listing []output.ASIODriver
		found   bool
	)
	names := map[string]int{}
	for _, d := range drivers {
		on := chosen.IsASIO() && d.ID == chosen.ID
		found = found || on
		if !on && (!offer || d.Unavailable != nil) {
			continue
		}
		listing = append(listing, d)
		names[d.Name]++
	}
	var out []outputChoice
	seen := map[string]int{}
	for _, d := range listing {
		// Drivers of one name are told apart by a number, as devices are.
		label := d.Name
		if names[d.Name] > 1 {
			seen[d.Name]++
			label = fmt.Sprintf("%s · %d", d.Name, seen[d.Name])
		}
		on := chosen.IsASIO() && d.ID == chosen.ID
		c := outputChoice{Device: settings.OutputDevice{ID: d.ID, Name: d.Name}, Label: label, Detail: detail, Chosen: on}
		if on {
			c.Device = chosen
		}
		out = append(out, c)
	}
	if chosen.IsASIO() && !found {
		c := outputChoice{Device: chosen, Label: deviceName(chosen), Detail: detail, Chosen: true}
		if listed {
			c.Detail = locales.OutputChoiceNotConnected()
		}
		out = append(out, c)
	}
	return out
}

// asioUnavailable tells why MixMusic can't play through the driver of the
// name, as the registry lists it, err its Unavailable.
func asioUnavailable(name string, err error) string {
	switch {
	case errors.Is(err, output.ErrASIO32Bit):
		return locales.Asio32Bit(name)
	case errors.Is(err, output.ErrASIOX64):
		return locales.AsioX64(name)
	case errors.Is(err, output.ErrASIOMissing):
		return locales.AsioMissing(name)
	}
	return locales.AsioFailed(name, asioDetail(err))
}

// asioDetail is what failed of a driver, as AsioFailed tells it: the
// driver's method and its own words, or the error's, without the
// "output: ASIO:" of MixMusic's own errors, so that ASIO shows only
// beside the logo, and the driver's words in its own name.
func asioDetail(err error) string {
	var failure *output.ASIOFailure
	if !errors.As(err, &failure) {
		return strings.TrimPrefix(strings.TrimPrefix(err.Error(), "output: "), "ASIO: ")
	}
	why := failure.Message
	if why == "" && failure.Err != nil {
		why = strings.TrimPrefix(strings.TrimPrefix(failure.Err.Error(), "asio: "), "output: ")
	}
	if why == "" {
		return failure.Call
	}
	return failure.Call + ": " + why
}

// asioWhy tells why MixMusic plays on the system's default device in place
// of the ASIO driver of the name, err as the output said it, and that it
// does: "" for an error not of a driver's, and in a build that plays
// through none, whose stream takes a driver's ID for a device that isn't
// there.
func asioWhy(name string, err error) string {
	if !settings.ASIODrivers {
		return ""
	}
	var (
		few     *output.ASIOOutputs
		failure *output.ASIOFailure
		held    *output.ASIOPanelHeld
		why     string
	)
	switch {
	case errors.As(err, &few):
		why = locales.AsioNoOutputs(name, few.First+1, few.First+2)
	case errors.Is(err, output.ErrASIO32Bit), errors.Is(err, output.ErrASIOX64), errors.Is(err, output.ErrASIOMissing):
		why = asioUnavailable(name, err)
	case errors.Is(err, output.ErrASIOFormat):
		why = locales.AsioFormat(name)
	case errors.As(err, &held) && held.Name != "":
		// Another driver's settings hold the one that played, which
		// the driver of the name waits for.
		why = locales.AsioPanelHolds(held.Name)
	case errors.Is(err, output.ErrASIOPanel):
		why = locales.AsioPanelHolds(name)
	case errors.Is(err, output.ErrASIOStalled), errors.Is(err, output.ErrASIOHung), errors.Is(err, output.ErrASIOResets),
		// A driver another stream holds, as while one hangs.
		errors.Is(err, output.ErrASIOBusy):
		why = locales.AsioStopped(name)
	case errors.As(err, &failure):
		why = locales.AsioFailed(name, asioDetail(failure))
	case err != nil && strings.HasPrefix(err.Error(), "output: ASIO: "):
		// The host's own error, which isn't of a driver's method.
		why = locales.AsioFailed(name, asioDetail(err))
	default:
		return ""
	}
	return why + " " + locales.AsioFallback()
}

// asioLogoBitmap is Steinberg's ASIO Compatible logo, its PNG from the
// ASIO SDK as it is (asiologo_windows.go), decoded the first time it
// shows; nil in a build without it.
var asioLogoBitmap = sync.OnceValue(func() *ui.Bitmap {
	if len(asioLogoPNG) == 0 {
		return nil
	}
	b, err := ui.DecodeBitmap(asioLogoPNG)
	if err != nil {
		return nil
	}
	return b
})

// asioLogo shows the ASIO Compatible logo width wide, as Steinberg made
// it: its colours, its square corners, and its white box of the
// trademark's words, only sized.
func asioLogo(width float32) {
	b := asioLogoBitmap()
	if b == nil {
		return
	}
	w, h := ui.ImageSize(b)
	// TODO(mygo 1.0): .Size(width * h / w) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Image(b).Style(style.Width(width), style.Height(width*h/w), style.NoShrink(true), style.AlignSelf(style.Start)).Label(locales.AsioLogo())
}

// asioWords are what Settings' search finds the ASIO drivers by, beside
// their note's words.
var asioWords = []string{"asio", "driver", "steinberg", "interface", "outputs", "channels", "control panel", "buffer size",
	"latency"}

// asioSettings are the parts of the output device's section that set up
// ASIO drivers, under its row, while it offers them: the pair of outputs
// of the driver chosen, when it has two pairs or more, its own settings,
// and the logo, with what the drivers do, Steinberg's trademark, and why
// those that can't play can't.
func (s *shell) asioSettings(drivers []output.ASIODriver) {
	k := &s.lk
	s.asioOutputsRow()
	s.asioPanelRow(drivers)
	ui.Row().Style(style.Gap(16), style.Align(style.Start), style.Padding(12, 0)).Children(func() {
		asioLogo(88)
		ui.Column().Style(style.Gap(4), style.Grow(1), style.Shrink(1), style.MinWidth(0), style.MaxWidth(620)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.AsioNote()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, d := range asioNotes(drivers) {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(asioUnavailable(d.Name, d.Unavailable)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Opacity(asideOpacity))
			}
			// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.AsioTrademark()).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted))
		})
	})
}

// asioNotes are the drivers whose note tells why they can't play: all that
// can't, but a driver for x64 apps only of the name of one that plays, as
// a maker's for x64 beside its own for Arm. The list keeps that one, for
// a driver chosen to be found.
func asioNotes(drivers []output.ASIODriver) []output.ASIODriver {
	plays := map[string]bool{}
	for _, d := range drivers {
		if d.Unavailable == nil {
			plays[d.Name] = true
		}
	}
	var out []output.ASIODriver
	for _, d := range drivers {
		if d.Unavailable != nil && !(errors.Is(d.Unavailable, output.ErrASIOX64) && plays[d.Name]) {
			out = append(out, d)
		}
	}
	return out
}

// asioOutputsRow picks the two outputs of the ASIO driver chosen that
// play, while it has two pairs or more, as its output told, or plays other
// than its first two: each pair from the first, and the pair chosen,
// though the driver hasn't it, for its reason to show under the device.
func (s *shell) asioOutputsRow() {
	d := s.set.OutputDevice
	if !d.PlaysASIO() {
		return
	}
	firsts := asioPairs(asioPlaying(s).Outputs, d.FirstOutput)
	if len(firsts) < 2 {
		return
	}
	titles := make([]string, len(firsts))
	chosen := ""
	for i, first := range firsts {
		titles[i] = locales.AsioPair(first+1, first+2)
		if first == d.FirstOutput {
			chosen = titles[i]
		}
	}
	s.rowOf(locales.AsioOutputs(), locales.AsioOutputsDescription(deviceName(d)), func() {
		// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.selectOf(&chosen, titles).Style(style.Width(160), style.MinWidth(96), style.Shrink(1)).Label(locales.AsioOutputs()).Changed() {
			if i := slices.Index(titles, chosen); i >= 0 && firsts[i] != s.set.OutputDevice.FirstOutput {
				s.set.OutputDevice.FirstOutput = firsts[i]
				s.save()
			}
		}
	})
}

// asioPairs are the first outputs, from 0, of the pairs of a driver of
// outputs the Outputs row offers: each pair it has, and the pair first
// chosen, though it hasn't it, up to the last pair the settings keep
// (settings.MaxFirstOutput), so that a driver telling of thousands lists
// no more.
func asioPairs(outputs, first int) []int {
	outputs = min(max(outputs, first+2), settings.MaxFirstOutput+2)
	var out []int
	for f := 0; f+2 <= outputs; f += 2 {
		out = append(out, f)
	}
	return out
}

// asioPanelOffered reports whether the ASIO driver chosen can show its own
// settings, its control panel, from MixMusic: the registry lists it, and
// it can play, as drivers lists them.
func asioPanelOffered(drivers []output.ASIODriver, listed bool, chosen settings.OutputDevice) bool {
	if !listed || !chosen.PlaysASIO() {
		return false
	}
	for _, d := range drivers {
		if d.ID == chosen.ID {
			return d.Unavailable == nil
		}
	}
	return false
}

// asioPanelRow opens the own settings of the ASIO driver chosen, its
// control panel, while it can show them, under Output device, beside the
// logo.
func (s *shell) asioPanelRow(drivers []output.ASIODriver) {
	_, listed := s.asioListed()
	if !asioPanelOffered(drivers, listed, s.set.OutputDevice) {
		return
	}
	s.rowOf(locales.AsioPanel(), locales.AsioPanelDescription(deviceName(s.set.OutputDevice)), func() {
		s.button("asio-panel", locales.AsioPanelOpen(), false).OnClick(func() {
			s.openASIOPanel()
		})
	})
}

// asioPanelMenu opens the own settings of the ASIO driver chosen from the
// speaker button's menu, after its name, while it can show them: by its
// name, as the menu can't show the logo.
func (s *shell) asioPanelMenu(m *ui.Menu) {
	drivers, listed := s.asioListed()
	if !asioPanelOffered(drivers, listed, s.set.OutputDevice) {
		return
	}
	m.Item(locales.AsioPanelMenu(deviceName(s.set.OutputDevice))).ID("asio-panel").OnClick(func() {
		s.openASIOPanel()
	})
}

// openASIOPanel has the ASIO driver chosen show its own settings, beside
// the window, which doesn't wait for them, and tells why it can't in a
// toast.
func (s *shell) openASIOPanel() {
	name := deviceName(s.set.OutputDevice)
	s.svc.Player.ASIOPanel(func(err error) {
		if err == nil {
			return
		}
		s.update(func() { s.notes = append(s.notes, noticeOf(errors.New(asioPanelWhy(name, err)))) })
	})
}

// asioPanelWhy tells why the ASIO driver of the name shows no settings of
// its own, err as the output said it, in words that don't name ASIO, as a
// toast tells it.
func asioPanelWhy(name string, err error) string {
	switch {
	case errors.Is(err, output.ErrASIONoPanel):
		return locales.AsioPanelNone(name)
	case errors.Is(err, output.ErrASIO32Bit), errors.Is(err, output.ErrASIOX64), errors.Is(err, output.ErrASIOMissing):
		return asioUnavailable(name, err)
	case errors.Is(err, output.ErrASIOHung), errors.Is(err, output.ErrASIOBusy), errors.Is(err, output.ErrASIOStalled),
		errors.Is(err, output.ErrASIOUnavailable):
		return locales.AsioStopped(name)
	}
	return locales.AsioPanelFailed(name, asioDetail(err))
}

// asioAbout shows the logo in Settings › About, with Steinberg's
// trademark line, under the ASIO SDK's license, as Steinberg's guidelines
// ask of an app's About (§1e).
func (s *shell) asioAbout() {
	k := &s.lk
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	ui.Row().Style(style.Gap(16), style.Align(style.Center)).Padding(4, 0, 12).Children(func() {
		asioLogo(88)
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.AsioTrademark()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Shrink(1), style.MinWidth(0))
	})
}
