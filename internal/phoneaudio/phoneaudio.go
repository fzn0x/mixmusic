// Package phoneaudio is the audio of phones and tablets, a native module of
// MixMusic's own: an AVAudioEngine on iOS and iPadOS, in swift/, and an
// AudioTrack on Android, in kotlin/, which internal/audio/output plays the
// engine's audio through (docs/architecture/audio.md), bit-perfect to a
// USB DAC on Android 14 and later (#1198), and on any Android through
// MixMusic's own driver (#1209), whose DACs USB lists and opens; and the
// phone's media session, which internal/nowplaying shows what plays in, on the lock
// screen, and hears the controls of: MPNowPlayingInfoCenter and
// MPRemoteCommandCenter on iOS, a MediaSession in a service of media
// playback on Android.
//
// MyGo's native modules are experimental: a release of MyGo may change what
// it generates here, phoneaudio_native.go and the files named .mygo., which
// mygo build and mygo dev make again. AGENTS.md says how to change the module.
package phoneaudio

import (
	"context"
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
	// ErrGone is returned by Write once the USB device the output plays
	// on, as OpenDevice opened it, is gone, as when it's unplugged: the
	// output plays again once opened again, on the phone.
	ErrGone = native.NewError("gone")
	// ErrNoMicrophone is returned by Microphone's Open where the phone has
	// no input to hear.
	ErrNoMicrophone = native.NewError("noMicrophone")
	// ErrMicrophoneBusy is returned by Open while a call, or another app,
	// holds the microphone.
	ErrMicrophoneBusy = native.NewError("microphoneBusy")
	// ErrMicrophoneRefused is returned by Open where the user refused
	// MixMusic the microphone's permission, or has not given it.
	ErrMicrophoneRefused = native.NewError("microphoneRefused")
	// ErrUSBRefused is returned by USB's Allow where the user didn't
	// allow MixMusic to use a USB DAC, and by its Open where MixMusic isn't
	// allowed to since the DAC was plugged in.
	ErrUSBRefused = native.NewError("usbRefused")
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
	// float32s, left then right, in the phone's byte order, or, once
	// OpenDevice opened the output, frames of its Format. It waits while
	// the output holds ahead frames already, and returns ErrStopped once the
	// output stopped of itself, ErrGone once its USB device is unplugged.
	Write(samples []byte) error
	// Delay returns how many frames written aren't heard yet: those the
	// output holds, and the system's own latency after them.
	Delay() int
	// Devices lists the USB audio devices plugged in, as DACs, with the
	// formats Android's mixer can play to each: on Android 14 and later,
	// which can play to them bit-perfect, and none before, or on iOS.
	Devices() []Device
	// OpenDevice starts the output on the USB device of id, as Devices
	// lists it, in f, one of the formats it lists for it, to hold about
	// ahead frames, as Open does: Android's mixer plays to the device in
	// f, as it is where f is BitPerfect, and Write takes frames of f. It
	// returns how Android plays it. On iOS it returns
	// errors.ErrUnsupported.
	OpenDevice(id string, f Format, ahead int) (Route, error)
	// WatchDevices calls changed each time an audio output device is
	// plugged in or out, as a USB DAC, until the subscription closes.
	WatchDevices(changed func()) io.Closer
	// Close stops the output, and drops what it holds. On a USB device, it
	// clears the format it asked Android's mixer for.
	Close() error
}

// Device is a USB audio device plugged into an Android phone, as a DAC.
type Device struct {
	// ID tells the device from the others, from one time it's plugged in
	// to the next: "usb:" and its name.
	ID string
	// Name is what Android calls the device: its product name.
	Name string
	// Formats are those Android's mixer can play to the device in, as
	// Android lists them (AudioManager.getSupportedMixerAttributes).
	Formats []Format
}

// Format is a format Android's mixer can play to a USB device in
// (AudioMixerAttributes): samples of Bits, little-endian integers, those
// of 24 bits packed in 3 bytes, or floats of 32 bits where Float, at Rate
// frames a second, of Channels, interleaved.
type Format struct {
	Bits     int
	Float    bool
	Rate     int
	Channels int
	// BitPerfect is set where the mixer sends what the output writes to
	// the device as it is, with nothing mixed in, no volume and no effects
	// (MIXER_BEHAVIOR_BIT_PERFECT); else it mixes at the format.
	BitPerfect bool
}

// Route is how Android plays an output that OpenDevice opened.
type Route struct {
	// Preferred is set when Android took the format asked for as the
	// device's mixer's (setPreferredMixerAttributes).
	Preferred bool
	// BitPerfect is set when the device's mixer reads back bit-perfect
	// (getPreferredMixerAttributes).
	BitPerfect bool
	// Routed is set when the output plays on the device
	// (AudioTrack.getRoutedDevice).
	Routed bool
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
	// Line is the line of the lyrics sung now, which Android's controls
	// show in place of the title, while Title and Artists stay the track's
	// for the apps, the cars and the headphones that read them (#1814): ""
	// for none, and on iOS, whose controls have no field for it.
	Line string
	// Cover is the track's cover, as a PNG or a JPEG, or empty.
	Cover    []byte
	Duration time.Duration
	// Position is where the track is, as Show is called: the controls move
	// it on at Rate while Playing.
	Position time.Duration
	// Rate is the speed the track plays at: 1 is its own.
	Rate    float64
	Playing bool
	// Waiting is set while the track waits for the network, to play on once
	// it answers: Playing isn't set then. Android's controls show it as
	// playing, stopped where it is, so that they can pause it, and keep the
	// service in the foreground for a while, as Android cuts an app in the
	// background off the network, which the track would then wait for until
	// MixMusic is opened (#1590).
	Waiting bool
}

// Words are what Android's notification of the music says besides what
// plays, in the app's language (#1921). iOS names its controls itself.
type Words struct {
	// Channel names the notification's channel, in Android's settings.
	Channel string
	// Previous, Play, Pause and Next name its buttons, for TalkBack: on
	// Android 12 and older, as later ones draw and name them themselves.
	Previous, Play, Pause, Next string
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
	// SetWords has the notification say words: before the first Show, and
	// again as the language changes, which renames the channel too, even
	// the one MixMusic made the last time it ran.
	SetWords(words Words)
	// Show shows what plays, as of now.
	Show(info NowPlaying) error
	// Clear shows nothing, as when nothing is loaded, and lets the phone
	// sleep.
	Clear()
	// ShowBrowse shows what a car's screen lists of MixMusic: Android
	// Auto's, which the session's media browser service answers (#1919).
	// The phone keeps it, so that a car that connects before MixMusic
	// starts lists the last one shown. iOS lists nothing.
	ShowBrowse(b Browse) error
	// ListenItems calls play with the ID of the BrowseItem the car's screen
	// chose, until the subscription closes.
	ListenItems(play func(id string)) io.Closer
	// Close ends the session.
	Close() error
}

// Browse is what a car's screen lists of MixMusic: the tracks after the
// one that plays, and those played last, each list under its name in the
// app's language. Current is the track that plays, or none, which
// Android's media controls show after a restart.
type Browse struct {
	UpNextName string
	UpNext     []BrowseItem
	RecentName string
	Recent     []BrowseItem
	Current    []BrowseItem
}

// BrowseItem is a track a car's screen lists, which plays once chosen: ID
// is what ListenItems' play gets then.
type BrowseItem struct {
	ID      string
	Title   string
	Artists []string
	Album   string
}

// Microphone is the phone's microphone, as song recognition hears the room
// through it (#1305): an AudioRecord on Android and an AVAudioEngine's
// input on iOS. It hears only between Open and Close, and never records
// otherwise; the permission to use it is asked before (internal/app).
//
//mygo:native
type Microphone interface {
	// Open starts hearing the phone's microphone, and calls heard with what
	// it hears: float32 mono samples at rate samples a second, in the
	// phone's byte order, in pieces of about 10 ms, from a thread of the
	// phone's own. heard must not block. On iOS it takes the audio session
	// for play and record, which pauses other apps' music; Close gives it
	// back. It returns ErrMicrophoneRefused, ErrMicrophoneBusy or
	// ErrNoMicrophone where the microphone can't be heard.
	Open(rate int, heard func(samples []byte)) error
	// Close stops hearing, and releases the microphone.
	Close() error
}

// USB is the USB audio devices plugged into an Android phone, as MixMusic's
// own driver of USB DACs reaches them (#1209): Android's USB host
// (UsbManager), which lists them, asks the user to allow MixMusic to use
// one, and opens it. Java has no isochronous transfers, so
// internal/audio/output sends the DAC's packets itself, through Linux's
// usbfs, on the file descriptor of the DAC Open opened
// (internal/audio/usbaudio/usbfs). iOS has no implementation.
//
//mygo:native
type USB interface {
	// Devices lists the USB devices plugged in that play audio, as
	// Android's USB host lists them, which asks no permission: those with
	// an audio streaming interface whose isochronous endpoint sends to the
	// device.
	Devices() []DAC
	// Allow asks the user to allow MixMusic to use the DAC of id, as
	// Devices lists it, and waits for the answer, which Android keeps until the
	// DAC is unplugged: where MixMusic is allowed already, it returns at
	// once. It returns ErrUSBRefused where the user didn't allow it, and
	// ErrGone where the DAC isn't plugged in.
	Allow(ctx context.Context, id string) error
	// Open opens the DAC of id, which MixMusic is allowed to use, and
	// claims none of its interfaces: Android's own driver keeps playing to
	// it until the connection's Claim. It returns ErrUSBRefused where
	// MixMusic isn't allowed to use it, and ErrGone where it isn't plugged
	// in.
	Open(id string) (USBConnection, error)
	// Level returns Android's API level (Build.VERSION.SDK_INT): 34 for
	// Android 14, from which Android lists the formats of a DAC's mixer.
	Level() int
	// Boot returns how many times Android has started
	// (Settings.Global.BOOT_COUNT), or 0 where it doesn't tell: the paths
	// of DACs start again as it does.
	Boot() int
	// ScreenOn reports whether the screen is on, as its broadcasts told it
	// last since WatchIdle, else as PowerManager.isInteractive tells it:
	// the driver logs it beside a gap in a DAC's packets, as some phones
	// freeze an app with the screen off, and looks at it each second, so
	// it asks Android nothing then.
	ScreenOn() bool
	// MediaVolume returns the media volume (STREAM_MUSIC) of the device
	// Android plays music to now, which its volume buttons set: the
	// driver plays at it, times MixMusic's own.
	MediaVolume() Volume
	// WatchMediaVolume calls changed each time the media volume may have
	// changed, until the subscription closes.
	WatchMediaVolume(changed func()) io.Closer
	// WatchFocus calls lost each time MixMusic's media session loses the
	// audio focus, for good or for a while, as to a call or another app's
	// music, which pauses it: the driver lets the DAC go at once then,
	// until the subscription closes.
	WatchFocus(lost func()) io.Closer
	// WatchIdle calls idle each time the driver is to let a DAC go that no
	// music plays to, before a phone may freeze or end MixMusic with the
	// DAC claimed: as the screen goes off, as MixMusic is left for another
	// app, and, quitting, on the main thread, as its task is swiped away
	// from the recent apps, before its process ends; playing tells whether
	// the media session plays. idle returns once the DAC is let go, or half
	// a second at most, and reports whether it was, until the subscription
	// closes.
	WatchIdle(idle func(playing, quit bool) bool) io.Closer
}

// Volume is Android's media volume: its step, Index, of Max, and, where
// Android tells it (Android 9 and later), its level, in dB, on headphones
// of USB.
type Volume struct {
	Index, Max int
	DB         float64
	HasDB      bool
}

// DAC is a USB device plugged into an Android phone that plays audio, as
// USB's Devices lists it.
type DAC struct {
	// ID tells the device from the others, from one time it's plugged in
	// to the next: "usb:" and its product name, as Device's.
	ID string
	// Name is its product name.
	Name string
	// Path is where Android's USB host has the device, as
	// /dev/bus/usb/001/002: another each time it's plugged in.
	Path string
	// Version is the version of the USB Audio Class it plays by, as its
	// audio streaming interfaces that play tell it: 2 where one follows
	// Audio 2.0; else 1 where one follows Audio 1.0, or has a protocol of
	// no version, which Linux takes for 1.0's; else 3, for Audio 3.0
	// alone, which MixMusic's driver doesn't play.
	Version int
	// Allowed is set while MixMusic may use it: the user allowed it since
	// it was plugged in.
	Allowed bool
	// Vendor and Product are its idVendor and idProduct, which tell its
	// model from another of the same product name.
	Vendor, Product int
}

// USBConnection is a DAC that USB's Open opened. Close releases what Claim
// claimed, as Release does, and closes the DAC.
type USBConnection interface {
	io.Closer
	// FD returns the file descriptor of the DAC's usbfs device, which stays
	// open until Close. Nothing in Kotlin transfers on it: Go alone sends
	// and reaps its packets, and asks which driver has each interface.
	FD() int
	// Claim claims each of the DAC's audio interfaces, its AudioControl
	// interface first, from Android's own driver too, once Android stopped
	// playing music: Android's audio doesn't play to it then, until
	// Release. Where one is refused, it releases those it claimed, as
	// Release does, and fails.
	Claim() error
	// Release releases the interfaces Claim claimed, the streaming
	// interfaces first and AudioControl last, as Android's own driver
	// binds on AudioControl and passes over the streaming interfaces still
	// claimed then: Android has each bound again as it's released. The
	// file descriptor stays open, until Close.
	Release() error
}
