// Package phoneaudio is the audio of phones and tablets, a native module of
// MixMusic's own: an AVAudioEngine on iOS and iPadOS, in swift/, and an
// AudioTrack on Android, in kotlin/, which internal/audio/output plays the
// engine's audio through (docs/architecture/audio.md); and the phone's media
// session, which internal/nowplaying shows what plays in, on the lock
// screen, and hears the controls of: MPNowPlayingInfoCenter and
// MPRemoteCommandCenter on iOS, a MediaSession in a service of media
// playback on Android.
//
// MyGo's native modules are experimental: a release of MyGo may change what
// it generates here, phoneaudio_native.go and the files named .mygo., which
// mygo build and mygo dev make again. AGENTS.md says how to change the module.
package phoneaudio

import (
	"io"
	"time"

	"github.com/egoist/mygo/native"
)

var (
	// ErrStopped is returned by Write once the output stopped of itself, as
	// for a phone call: it plays again once opened again.
	ErrStopped = native.NewError("stopped")
	// ErrClosed is returned by Write before Open, and after Close.
	ErrClosed = native.NewError("closed")
	// ErrInterrupted is returned by Write once the system took the audio
	// for a while, as for a phone call on an iPhone: the output plays again
	// once opened again, as the Session's Listen asks to play after.
	ErrInterrupted = native.NewError("interrupted")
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

// Command is what the phone's media controls ask of the player: those of
// the lock screen, Control Center and the notification, of headphones,
// Bluetooth and keyboards, and the audio session's, which pauses for a
// phone call or headphones unplugged, and plays after a call.
type Command string

const (
	CommandPlay     Command = "play"
	CommandPause    Command = "pause"
	CommandToggle   Command = "toggle"
	CommandNext     Command = "next"
	CommandPrevious Command = "previous"
	// CommandSeek moves to the position Listen's ask is given.
	CommandSeek Command = "seek"
)

// NowPlaying is what the phone's media controls show of what plays.
type NowPlaying struct {
	Title   string
	Artists []string
	Album   string
	// Cover is the track's cover, as a PNG or a JPEG, or empty.
	Cover    []byte
	Duration time.Duration
	// Position is where the track is, as Show is called: the controls move
	// it on at Rate while Playing.
	Position time.Duration
	// Rate is the speed the track plays at: 1 is its own.
	Rate    float64
	Playing bool
}

// Session is the phone's media session, for MixMusic's own audio engine,
// which plays through Output: the system shows what plays in its media
// controls, and passes on what they ask. On Android it keeps a service of
// media playback in the foreground while music plays, with its
// notification, so that the system lets it play with the screen off, and
// holds the audio focus, which other apps' sound ducks or pauses it for.
//
//mygo:native
type Session interface {
	// Listen calls ask with what the media controls and the audio session
	// ask, the position along with CommandSeek, until the subscription
	// closes.
	Listen(ask func(command Command, position time.Duration)) io.Closer
	// Show shows what plays, as of now.
	Show(info NowPlaying) error
	// Clear shows nothing, as when nothing is loaded, and lets the phone
	// sleep.
	Clear()
	// Close ends the session.
	Close() error
}
