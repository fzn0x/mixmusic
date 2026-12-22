package app

// ASIO drivers on Windows, on x64 and on Arm (#928): the drivers the
// registry lists, which Settings › Playback offers beside the output
// devices, each with why it can't play where it can't, how many outputs
// the driver chosen has, as its output told, for the choice of its pair of
// outputs, and its own settings, its control panel.

import (
	"context"

	"github.com/fzn0x/mixmusic/internal/audio/output"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// ASIODrivers lists the ASIO drivers installed, by name, each with why
// MixMusic can't play through it where it can't: none but in a build that
// plays through them (settings.ASIODrivers).
func (p *Player) ASIODrivers(ctx context.Context) ([]output.ASIODriver, error) {
	if !settings.ASIODrivers {
		return nil, nil
	}
	if list := p.a.opts.ASIODrivers; list != nil {
		return list()
	}
	return output.ASIODrivers()
}

// ASIOPanel has the ASIO driver chosen show its own settings, its control
// panel, where its maker has its size of buffer and more chosen, beside
// the windows, which don't wait for it, as a driver may load slowly, and a
// modal panel's call returns only once it closes. It tells done why the
// driver can't show them, or nil once they show, as far as can be told:
// from another goroutine, or at once while no driver is chosen. Once they
// close, the output opens again,
// on the driver, while the system's default device plays in its place:
// the settings may have changed what kept it from playing, or held it, as
// a modal panel does.
func (p *Player) ASIOPanel(done func(err error)) {
	a := p.a
	d := a.settings.Get().OutputDevice
	if !d.PlaysASIO() {
		done(output.ErrASIOUnavailable)
		return
	}
	show := output.ASIOPanel
	if f := a.opts.ASIOPanel; f != nil {
		show = f
	}
	go func() {
		closed, err := show(d.ID)
		done(err)
		if err != nil {
			return
		}
		<-closed
		a.asioPanelClosed()
	}()
}

// asioPanelClosed has the output open again once the own settings of an
// ASIO driver closed, while the system's default device plays in place of
// the driver chosen: that driver, or another chosen as they showed, which
// the panel held too, as a modal one holds the driver that played, and
// drivers play for one stream at a time.
func (a *App) asioPanelClosed() {
	o := &a.output
	o.mu.Lock()
	again := o.fallback && o.chosen.PlaysASIO()
	o.mu.Unlock()
	e := a.nativeEngine()
	if !again || e == nil {
		return
	}
	o.work.do(e.ReopenOutput)
}

// asioNote tells the user that the ASIO driver d can't play, and the
// system's default device plays in its place, as it did: the driver isn't
// gone, as a device unplugged is, and it may not come back, as a driver for
// 32-bit apps only won't. Output device, the speaker button's menu and
// Track info say why.
func asioNote(d settings.OutputDevice) string {
	name := d.Name
	if name == "" {
		name = locales.OutputChoiceChosen()
	}
	return locales.AsioFellBack(name)
}

// sameOutput reports whether a and b are one choice of output: the same
// device, on the same outputs of an ASIO driver.
func sameOutput(a, b settings.OutputDevice) bool {
	return a.ID == b.ID && a.FirstOutput == b.FirstOutput
}

// keepOutputs keeps the outputs of the ASIO driver d as an output told
// them, m.Outputs, for Exclusive to tell while the choice of its outputs
// shows, through the device's other outputs and its fallbacks, until
// MixMusic quits.
func (o *outputState) keepOutputs(d settings.OutputDevice, m output.Mode) {
	if !d.IsASIO() || m.Outputs <= 0 {
		return
	}
	if o.excl.outputs == nil {
		o.excl.outputs = map[string]int{}
	}
	o.excl.outputs[d.ID] = m.Outputs
}
