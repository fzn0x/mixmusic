package settings

// AutoplayPlays is Autoplay plays, under Autoplay in Settings › Playback ›
// Sound (#593): how many of the songs autoplay adds are by artists new to
// the user. What the taste profile learns on this computer moves the
// share within its range.
type AutoplayPlays string

// The choices of Autoplay plays.
const (
	// AutoplayFamiliar leans on the artists the user plays: about 1 song
	// in 6 is by a new artist.
	AutoplayFamiliar AutoplayPlays = "familiar"
	// AutoplayBalanced is the default: about 1 in 3.
	AutoplayBalanced AutoplayPlays = "balanced"
	// AutoplayDiscover leans on new artists: about 1 in 2.
	AutoplayDiscover AutoplayPlays = "discover"
)

// AutoplayPlaysChoices lists the choices in the order Settings shows them.
var AutoplayPlaysChoices = []AutoplayPlays{AutoplayFamiliar, AutoplayBalanced, AutoplayDiscover}

// clean returns a, or Balanced for one that isn't a choice, as in the
// settings of versions before it.
func (a AutoplayPlays) clean() AutoplayPlays {
	for _, c := range AutoplayPlaysChoices {
		if a == c {
			return a
		}
	}
	return AutoplayBalanced
}
