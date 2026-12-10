package settings

import "runtime"

// OtherAppsSupported reports whether MixMusic can tell that another app
// plays sound, so that the music pauses or lowers for it (#670): on 64-bit
// Windows, through its audio sessions, and on macOS and Linux, through the
// sound streams other apps hold open (#671), where the system answers,
// which output.OtherSoundAvailable tells as MixMusic runs.
const OtherAppsSupported = (runtime.GOOS == "windows" || runtime.GOOS == "darwin" || runtime.GOOS == "linux") && NativeAudio

// OtherAppsAction is what the music does while another app plays sound.
type OtherAppsAction string

const (
	// OtherAppsPause pauses the music. It is the choice at first.
	OtherAppsPause OtherAppsAction = "pause"
	// OtherAppsLower lowers it to OtherAppsLevel of the volume.
	OtherAppsLower OtherAppsAction = "lower"
)

// OtherAppsLevel is the share of the volume that the music plays at while
// OtherAppsLower holds it down: 20%.
const OtherAppsLevel = 0.2

// OtherApps is how the music gives way to another app's sound (#670), as
// the rows of Settings › Playback › Sound set it.
type OtherApps struct {
	// Pause pauses the music, or lowers it as Action says, while another
	// app plays sound: a video, a game or a call. It is off at first.
	Pause bool `json:"pause"`
	// Resume plays the music again, or brings it back up, once the other
	// app has been quiet for a while: only what Pause paused itself. It
	// works only while Pause is on, and is off at first.
	Resume bool `json:"resume"`
	// Action is what the music does: OtherAppsPause at first.
	Action OtherAppsAction `json:"action"`
}

// defaultOtherApps is the choice of a new install: nothing reacts, and
// when it does it pauses.
func defaultOtherApps() OtherApps { return OtherApps{Action: OtherAppsPause} }

// clean is o with Action one of the two, and Resume off while Pause is.
func (o OtherApps) clean() OtherApps {
	if o.Action != OtherAppsLower {
		o.Action = OtherAppsPause
	}
	if !o.Pause {
		o.Resume = false
	}
	return o
}

// ReactsToOtherApps reports whether the music gives way to another app's
// sound: Pause is on, and the system can tell.
func (s Settings) ReactsToOtherApps() bool { return OtherAppsSupported && s.OtherApps.Pause }
