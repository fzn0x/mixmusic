package main

import "github.com/egoist/mygo/ui"

const (
	// volumeStep is how far a notch of the wheel over a volume control
	// turns the volume, as Volume up and Volume down do: about 3 dB on the
	// Natural curve (internal/volume).
	volumeStep = 0.05
	// volumeScroll is how far a touchpad scrolls over a volume control, in
	// DIPs, for each volumeStep.
	volumeScroll = 50
)

// muteIcon is the icon of the mute button of a player muted or not, at
// volume: the speaker, crossed out while nothing sounds.
func muteIcon(muted bool, volume float64) string {
	if muted || volume == 0 {
		return "volumeMute"
	}
	return "volume"
}

// playerMuteIcon is muteIcon of this player.
func (s *shell) playerMuteIcon() string {
	st := s.play.Get()
	return muteIcon(st.Muted, st.Volume)
}

// muteToggle has b, a button of the speaker's icon, mute the player and unmute
// it. Its name stays "Mute", which is on or off (#1822).
func (s *shell) muteToggle(b ui.Element) ui.Element {
	return s.asToggle(b, func() bool { return s.play.Get().Muted }, func() { s.p.ToggleMute() })
}

// wheelVolume has the wheel over e turn the volume up and down: each notch
// of a mouse wheel by volumeStep, and a touchpad by volumeStep for each
// volumeScroll it scrolls, not as it glides on after the fingers lift.
// Turning it up unmutes, from the volume before; turning it down leaves a
// muted player muted. With Ctrl or Super held, the wheel does what it does
// elsewhere.
func (s *shell) wheelVolume(e ui.Element) ui.Element {
	var rest float32
	return e.OnScroll(func(ev ui.ScrollEvent) bool {
		if ev.DY == 0 || ev.Mods&(ui.Ctrl|ui.Super) != 0 {
			return false
		}
		if ev.Momentum {
			return true
		}
		steps := 1
		switch {
		case ev.Precise:
			rest += ev.DY
			steps = int(rest / volumeScroll)
			rest -= float32(steps) * volumeScroll
		case ev.DY < 0:
			steps = -1
		}
		// Down the page is down the volume.
		by := -float64(steps) * volumeStep
		if by == 0 || by < 0 && s.p.State().Muted {
			return true
		}
		s.p.ChangeVolume(by)
		return true
	})
}
