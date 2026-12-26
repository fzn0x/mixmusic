package audio

import (
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// Cue is how Load, Preload and Crossfade start a track, beside its URL.
// Its zero value starts a track from its start, at its own speed, and Load
// holds it there until Play. A new way to start a track is a new field,
// whose zero value starts it as before: the callers that don't use it
// don't change.
type Cue struct {
	// Start is where Load and Crossfade start the track, past the silence
	// before its sound, as a crossfade starts it (#551). Preload starts it
	// from its start.
	Start time.Duration
	// Autoplay has Load play the track at once, rather than hold it at
	// Start until Play. Crossfade always plays it.
	Autoplay bool
	// LoopFrom and LoopTo are the part Load has the track repeat, as SetLoop
	// does, but from Start, which is in it: none, when it is shorter than
	// MinLoop.
	LoopFrom, LoopTo time.Duration
	// Speed is the speed the track plays at, from MinSpeed to MaxSpeed, at
	// its own pitch: 1, or 0, is its own speed.
	Speed float64
	// Track is the track, for an output that shows what plays, as a cast
	// device's screen: the engine plays without it.
	Track *media.Track
	// Follow has Preload arm the track to follow the one that plays on its
	// very next sample, without a crossfade: as that one ends, the track
	// plays on from there at full level, with no fade-in, and the engine
	// tells Followed in place of Playing(false) and Ended (follow.go).
	// Load, Crossfade, Stop and Unload disarm it.
	Follow bool
	// Glide has a track that follows start at the loudness the one before
	// plays at, under Even loudness, and glide to its own, as the songs of
	// one album do, so that the album doesn't step in level.
	Glide bool
	// Album has Even loudness bring the track to its level from its
	// album's loudness, when its source tells it (AlbumMeasured), as a
	// song of an album played in order does, so that a quiet song stays
	// quiet within its album (#923).
	Album bool
	// At has Crossfade start the fade as the track that plays reaches it,
	// within a quantum, rather than at once: the track it fades into
	// waits on the idle deck, and the engine tells Mixed as it starts
	// (mix.go). The track that plays ending first starts it there.
	At time.Duration
	// Blend has Crossfade blend the two tracks as it says, rather than
	// fade them evenly (mix.go).
	Blend *Blend
	// Mood is the sound mood the track plays in (mood.go): its zero value
	// plays it as it is. Under a mood's Shift, the track plays at Speed,
	// and at its Blend's, on the mood's tape, its pitch moving with it.
	Mood Mood
}
