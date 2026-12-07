package automix

// SilentLevel is the level, in dBFS, under which audio is silence, and
// SilentFor how long a silence lasts for a song to have fallen silent in
// it, as the ends of songs are measured: Skip silence passes over the
// silences of the tracks the engine plays by the same (internal/audio,
// #552).
const (
	SilentLevel = silentLevel
	SilentFor   = silentFor
)
