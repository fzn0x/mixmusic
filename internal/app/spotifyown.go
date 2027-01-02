package app

// MixMusic's own Spotify device (#1629): the one the player plays Spotify
// tracks on in MixMusic itself, which the settings choose. In MixMusic plays
// them on Spotify's player in a hidden page (spotifyhere.go), on Windows and
// macOS; In MixMusic through Spotify Soloist plays them on Soloist
// (soloistplay.go), on the computers Spotify has Soloist for. The player has
// one such device, this one, which plays each track on the one the settings
// choose, and sends the commands that follow to the one it last played on:
// the settings may have changed meanwhile.

import (
	"context"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// The devices MixMusic's own plays on, as App.ownOn tells the last.
const (
	ownNone int32 = iota
	ownHere
	ownSoloist
)

// ownSpotify is MixMusic's own Spotify device, the one the settings choose.
type ownSpotify struct{ a *App }

// ownDevice is a device MixMusic's own plays on.
type ownDevice interface {
	player.Device
	Settle() time.Duration
	AskEvery() time.Duration
}

// soloistChosen tells whether the settings play Spotify tracks on Soloist.
func (o ownSpotify) soloistChosen() bool {
	return o.a.spotifyPlays(o.a.settings.Get()) == settings.SpotifyPlaybackSoloist
}

// chosen is the device the settings choose.
func (o ownSpotify) chosen() ownDevice {
	if o.soloistChosen() {
		return soloistDevice{&o.a.soloistPlay}
	}
	return hereDevice{&o.a.here}
}

// device is the device it last played on, or nil.
func (o ownSpotify) device() ownDevice {
	switch o.a.ownOn.Load() {
	case ownSoloist:
		return soloistDevice{&o.a.soloistPlay}
	case ownHere:
		return hereDevice{&o.a.here}
	}
	return nil
}

func (o ownSpotify) Play(ctx context.Context, t media.Track, at time.Duration) error {
	return o.PlayAhead(ctx, t, at, nil)
}

// PlayAhead plays t, and on the page the tracks ahead after it: Soloist plays
// one at a time (PlaysAhead). Where the page can't play, as a settings file
// from another computer may choose it, the track plays from YouTube Music.
func (o ownSpotify) PlayAhead(ctx context.Context, t media.Track, at time.Duration, ahead []media.Track) error {
	if o.soloistChosen() {
		o.a.ownOn.Store(ownSoloist)
		return soloistDevice{&o.a.soloistPlay}.Play(ctx, t, at)
	}
	if !spotifyPlaysHere {
		return player.ErrSpotifyNotHere
	}
	o.a.ownOn.Store(ownHere)
	return hereDevice{&o.a.here}.PlayAhead(ctx, t, at, ahead)
}

// PlaysAhead tells whether the device the settings choose plays the tracks
// after the one it's told to by itself: Soloist plays one at a time.
func (o ownSpotify) PlaysAhead() bool { return !o.soloistChosen() }

// Hush silences what the device went on to by itself: Soloist pauses.
func (o ownSpotify) Hush(ctx context.Context) error {
	switch d := o.device().(type) {
	case hereDevice:
		return d.Hush(ctx)
	case nil:
		return nil
	default:
		return d.Pause(ctx)
	}
}

func (o ownSpotify) Pause(ctx context.Context) error {
	if d := o.device(); d != nil {
		return d.Pause(ctx)
	}
	return nil
}

func (o ownSpotify) Resume(ctx context.Context) error {
	if d := o.device(); d != nil {
		return d.Resume(ctx)
	}
	return nil
}

func (o ownSpotify) Seek(ctx context.Context, at time.Duration) error {
	if d := o.device(); d != nil {
		return d.Seek(ctx, at)
	}
	return nil
}

func (o ownSpotify) SetVolume(ctx context.Context, v float64) error {
	if d := o.device(); d != nil {
		return d.SetVolume(ctx, v)
	}
	return nil
}

func (o ownSpotify) State(ctx context.Context) (*player.DeviceState, error) {
	if d := o.device(); d != nil {
		return d.State(ctx)
	}
	return nil, nil
}

func (o ownSpotify) Settle() time.Duration   { return o.chosen().Settle() }
func (o ownSpotify) AskEvery() time.Duration { return o.chosen().AskEvery() }
