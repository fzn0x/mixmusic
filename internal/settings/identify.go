package settings

// Identify is how song recognition names songs (#637), as the group
// Identify a song of Settings › Playback and its sheet set it. The key of
// the service lives in the system's credential store, not here.
type Identify struct {
	// Play plays a song once it's named: Play a song once it's named. It is
	// off at first.
	Play bool `json:"play"`
	// History keeps the songs named in Library › Identified: Keep a
	// history. It is on at first.
	History bool `json:"history"`
	// Source is what the last take heard, as IdentifySources names it,
	// which the tray and a global shortcut hear: IdentifyComputer at first.
	Source string `json:"source"`
}

// The sources a take hears.
const (
	// IdentifyComputer hears what this computer plays.
	IdentifyComputer = "computer"
	// IdentifyMicrophone hears the room through the microphone (#638),
	// only while a take runs.
	IdentifyMicrophone = "microphone"
	// IdentifyMixMusic hears what MixMusic played last.
	IdentifyMixMusic = "mixmusic"
	// IdentifyFile reads a file: the tray and a global shortcut, which
	// can't ask for one, hear this computer instead.
	IdentifyFile = "file"
)

// IdentifySources are the sources a take hears, in the order its sheet
// lists them.
var IdentifySources = []string{IdentifyComputer, IdentifyMicrophone, IdentifyMixMusic, IdentifyFile}

func defaultIdentify() Identify { return Identify{History: true, Source: IdentifyComputer} }

// clean is i with a source of IdentifySources.
func (i Identify) clean() Identify {
	switch i.Source {
	case IdentifyComputer, IdentifyMicrophone, IdentifyMixMusic, IdentifyFile:
	default:
		i.Source = IdentifyComputer
	}
	return i
}
