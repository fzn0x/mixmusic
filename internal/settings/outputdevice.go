package settings

import "strings"

// OutputDevice is the audio output device of this computer that MixMusic's
// own player plays on, as Settings › Playback chooses it.
type OutputDevice struct {
	// ID is the system's ID of the device: its endpoint ID on Windows, its
	// UID on macOS, and on Linux the name of its PulseAudio sink, or
	// "alsa:" and its ALSA name; or, on Windows, "asio:" and the CLSID of
	// an ASIO driver (asio.go). Empty, the player plays on the system's
	// default device, and follows it as it changes.
	ID string `json:"id"`
	// Name is the device's name as the system told it when it was chosen,
	// which shows while the device isn't there.
	Name string `json:"name"`
	// FirstOutput is the first of the two outputs of an ASIO driver that
	// play, counted from 0, as Settings › Playback's Outputs chooses them:
	// 0 plays outputs 1 and 2, 2 plays 3 and 4 (#928). It is 0 for other
	// devices, and kept with the device chosen, so another device chosen
	// plays its first two again.
	FirstOutput int `json:"firstOutput,omitempty"`
}

// clean is d with its name trimmed, and none for the system's default; the
// outputs of an ASIO driver are a pair, from the first, and other devices
// have none.
func (d OutputDevice) clean() OutputDevice {
	d.ID = strings.TrimSpace(d.ID)
	if d.ID == "" {
		return OutputDevice{}
	}
	d.Name = strings.TrimSpace(d.Name)
	if !d.IsASIO() || d.FirstOutput < 0 || d.FirstOutput%2 != 0 || d.FirstOutput > maxFirstOutput {
		d.FirstOutput = 0
	}
	return d
}
