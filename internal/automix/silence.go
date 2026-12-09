package automix

// SilentLevel is the level, in dBFS, under which audio is silence, and
// SilentFor how long a silence lasts for a song to have fallen silent in
// it, as the ends of songs are measured, by the level of 10 ms: Skip
// silence passes over the silences of the tracks the engine plays by the
// same level and length, but tests the peak of each sample (internal/audio,
// #552).
const (
	SilentLevel = silentLevel
	SilentFor   = silentFor
)
