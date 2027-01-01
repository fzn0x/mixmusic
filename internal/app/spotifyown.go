package app

// MixMusic's own Spotify device (#1629): the one the player plays Spotify
// tracks on in MixMusic itself, which the settings choose. In MixMusic plays
// them on Spotify's player in a hidden page (spotifyhere.go), on Windows and
// macOS; In MixMusic through Spotify Soloist plays them on Soloist
// (soloistplay.go), on the computers Spotify has Soloist for. The player has
// one such device, this one, which hands each command to the one the
// settings choose as it comes.

import (
	"context"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// ownSpotify is MixMusic's own Spotify device, the one the settings choose.
type ownSpotify struct{ a *App }

// soloistChosen tells whether the settings play Spotify tracks on Soloist.
func (o ownSpotify) soloistChosen() bool {
	return o.a.spotifyPlays(o.a.settings.Get()) == settings.SpotifyPlaybackSoloist
}

// device is the device the settings choose.
func (o ownSpotify) device() interface {
	player.Device
	Settle() time.Duration
	AskEvery() time.Duration
} {
	if o.soloistChosen() {
		return soloistDevice{&o.a.soloistPlay}
	}
	return hereDevice{&o.a.here}
}

func (o ownSpotify) Play(ctx context.Context, t media.Track, at time.Duration) error {
	return o.PlayAhead(ctx, t, at, nil)
}

// PlayAhead plays t, and on the page the tracks ahead after it: Soloist plays
// one at a time, and the player tells it the next as it ends.
func (o ownSpotify) PlayAhead(ctx context.Context, t media.Track, at time.Duration, ahead []media.Track) error {
	if o.soloistChosen() {
		return soloistDevice{&o.a.soloistPlay}.Play(ctx, t, at)
	}
	return hereDevice{&o.a.here}.PlayAhead(ctx, t, at, ahead)
}

// Hush silences what the device went on to by itself: Soloist goes on to
// nothing by itself, and pauses.
func (o ownSpotify) Hush(ctx context.Context) error {
	if o.soloistChosen() {
		return soloistDevice{&o.a.soloistPlay}.Pause(ctx)
	}
	return hereDevice{&o.a.here}.Hush(ctx)
}

func (o ownSpotify) Pause(ctx context.Context) error  { return o.device().Pause(ctx) }
func (o ownSpotify) Resume(ctx context.Context) error { return o.device().Resume(ctx) }
func (o ownSpotify) Seek(ctx context.Context, at time.Duration) error {
	return o.device().Seek(ctx, at)
}
func (o ownSpotify) SetVolume(ctx context.Context, v float64) error {
	return o.device().SetVolume(ctx, v)
}
func (o ownSpotify) State(ctx context.Context) (*player.DeviceState, error) {
	return o.device().State(ctx)
}
func (o ownSpotify) Settle() time.Duration   { return o.device().Settle() }
func (o ownSpotify) AskEvery() time.Duration { return o.device().AskEvery() }
