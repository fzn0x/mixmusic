// Package phoneaudio is the audio output of phones and tablets, a native
// module of MixMusic's own: an AVAudioEngine on iOS and iPadOS, in swift/,
// and an AudioTrack on Android, in kotlin/. internal/audio/output plays the
// engine's audio through it there (docs/architecture/audio.md).
//
// MyGo's native modules are experimental: a release of MyGo may change what
// it generates here, phoneaudio_native.go and the files named .mygo., which
// mygo build and mygo dev make again. AGENTS.md says how to change the module.
package phoneaudio

import "github.com/egoist/mygo/native"

var (
	// ErrStopped is returned by Write once the output stopped of itself, as
	// for a phone call: it plays again once opened again.
	ErrStopped = native.NewError("stopped")
	// ErrClosed is returned by Write before Open, and after Close.
	ErrClosed = native.NewError("closed")
)

// Output is the phone's audio output: frames of float32 stereo at the rate
// Open takes, through the system's playback of music, which plays them on
// the speaker, headphones, Bluetooth or AirPlay, as the user chose there.
//
//mygo:native
type Output interface {
	// Open starts the output at rate frames a second, to hold about ahead
	// frames before they are heard. On iOS it takes the audio session for
	// music, which plays with the side switch on silent, and in the
	// background.
	Open(rate int, ahead int) error
	// Write plays samples after those written before: frames of two
	// float32s, left then right, in the phone's byte order. It waits while
	// the output holds ahead frames already, and returns ErrStopped once the
	// output stopped of itself.
	Write(samples []byte) error
	// Delay returns how many frames written aren't heard yet: those the
	// output holds, and the system's own latency after them.
	Delay() int
	// Close stops the output, and drops what it holds.
	Close() error
}
