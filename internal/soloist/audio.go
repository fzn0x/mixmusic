package soloist

// Audio is how Soloist sounds, as MixMusic's own player does (#1635): the
// output device, exclusive mode, and loudness normalization. Soloist is
// started with it, and a Soloist started with other Audio is started anew
// when next used.
type Audio struct {
	// Device is the output device, as the system's audio names it: the
	// WASAPI endpoint's ID on Windows, the device's UID on macOS, the
	// node's name with PipeWire. Empty, it is the system's default.
	Device string
	// Exclusive asks the device for itself, so a track reaches it at its
	// own sample rate.
	Exclusive bool
	// Loudness is the level Soloist evens loudness to: LoudnessQuiet,
	// LoudnessNormal or LoudnessLoud. Empty, it plays each track as loud as
	// it was made.
	Loudness string
}

// Soloist's levels of loudness normalization, as Spotify's apps offer them:
// -19, -14 and -11 LUFS.
const (
	LoudnessQuiet  = "quiet"
	LoudnessNormal = "normal"
	LoudnessLoud   = "loud"
)

// args are Soloist's arguments for a.
func (a Audio) args() []string {
	var args []string
	if a.Device != "" {
		args = append(args, "--audio-device", a.Device)
	}
	if a.Exclusive {
		args = append(args, "--exclusive")
	}
	// Always told: Soloist keeps the choice of its last run else ("auto").
	normalization := "off"
	if a.Loudness != "" {
		normalization = a.Loudness
	}
	return append(args, "--volume-normalization", normalization)
}

// audio is the Audio to start Soloist with now.
func (m *Manager) audio() Audio {
	if m.Audio == nil {
		return Audio{}
	}
	return m.Audio()
}

// Outdated tells whether the Soloist that runs was started with other Audio
// than m.Audio returns now: the next Use starts it anew. One that ends
// already isn't.
func (m *Manager) Outdated() bool {
	m.mu.Lock()
	p := m.proc
	ending := p != nil && p.stopped != nil
	m.mu.Unlock()
	return p != nil && !ending && p.audio != m.audio()
}

// Exclusive returns what closes as the Soloist that runs ends, and whether
// it holds its device to itself.
func (m *Manager) Exclusive() (ended <-chan struct{}, holds bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.proc == nil || !m.proc.audio.Exclusive {
		return nil, false
	}
	return m.proc.ended, true
}
