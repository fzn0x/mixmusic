package settings

import "runtime"

// ExclusiveModes reports whether MixMusic's own player can take an output
// device to itself: on 64-bit computers, in WASAPI's exclusive mode on
// Windows (#658), Core Audio's hog mode on macOS, and on a card's raw ALSA
// device on Linux (#659); and on Android, a USB DAC, bit-perfect, from
// Android 14 (#1198), which lists none before.
const ExclusiveModes = (runtime.GOOS == "windows" || runtime.GOOS == "darwin" || runtime.GOOS == "linux" ||
	runtime.GOOS == "android") && NativeAudio

// PlaysExclusive reports whether MixMusic's own player takes the output
// device to itself: ExclusiveMode is on, a device is chosen, not the
// system's default, and the system can; or an ASIO driver is chosen, which
// plays to its device alone whatever ExclusiveMode says, in a build that
// plays through one (#928).
func (s Settings) PlaysExclusive() bool {
	return ExclusiveModes && s.OutputDevice.ID != "" && (s.ExclusiveMode || s.OutputDevice.PlaysASIO())
}

// SetAside returns s with what changes the samples set aside while
// PlaysExclusive, so that the tracks reach the device as they are: the
// equalizer and the stages after it, the correction of headphones, the
// reverb and the echo, Volume levelling, Even loudness, the speeds, the
// pitch of songs and Keep the pitch, Skip silence, the sound mood, the
// crossfade and Automix, which play as they do while
// off. The settings themselves keep them, for when it's off. A stage
// added later that changes the samples is set aside here too.
func (s Settings) SetAside() Settings {
	if !s.PlaysExclusive() {
		return s
	}
	p := &s.Playback
	p.SetCrossfade(0)
	p.Automix = false
	p.Normalize, p.Loudness = false, false
	p.SongSpeed, p.PodcastSpeed = 1, 1
	p.Pitch, p.KeepPitch = 0, true
	p.SkipSilence = false
	p.SoundMood.Mood = MoodOff
	q := &p.Equalizer
	q.Enabled, q.Effects = false, false
	q.Balance, q.Mono, q.Crossfeed, q.Width = 0, false, 0, 100
	q.Headphones = Headphones{}
	q.Reverb.On, q.Echo.On = false, false
	return s
}
