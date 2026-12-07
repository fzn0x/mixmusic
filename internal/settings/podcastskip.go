package settings

import "slices"

// PodcastSkip is how far the skip buttons, the arrow keys and the command
// palette's Back and Forward move in an episode, in seconds (#647): one of
// SkipChoices each. Songs move by SongSkip.
type PodcastSkip struct {
	// Back is how far Skip back goes, 15 at first.
	Back int `json:"back"`
	// Forward is how far Skip forward goes, 30 at first.
	Forward int `json:"forward"`
}

// SkipChoices are the seconds Skip back and Skip forward offer.
var SkipChoices = []int{5, 10, 15, 30, 60}

// SongSkip is how far the arrow keys and the command palette's Back and
// Forward move in a song, in seconds.
const SongSkip = 10

// defaultPodcastSkip is how far episodes skip in a new install.
func defaultPodcastSkip() PodcastSkip { return PodcastSkip{Back: 15, Forward: 30} }

// clean is p with the seconds of a new install in place of those that
// aren't among SkipChoices, as in settings from before the skips.
func (p PodcastSkip) clean() PodcastSkip {
	d := defaultPodcastSkip()
	if !slices.Contains(SkipChoices, p.Back) {
		p.Back = d.Back
	}
	if !slices.Contains(SkipChoices, p.Forward) {
		p.Forward = d.Forward
	}
	return p
}
