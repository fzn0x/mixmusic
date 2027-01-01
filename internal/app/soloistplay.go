package app

// Spotify tracks in MixMusic through Spotify Soloist (#1629): Soloist, which
// MixMusic gets and runs (soloist.go), is then MixMusic's own Spotify device,
// as the hidden Spotify page is on Windows and macOS (spotifyhere.go), on
// Linux too. The player plays on it as on that page; it follows what Soloist
// tells over its local API, as Soloist tells each change, rather than asking.
// Soloist signs in through Spotify Connect: once the listener chose
// MixMusic in a Spotify app on this network, it keeps that sign-in.

import (
	"context"
	"errors"
	"math"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/soloist"
	"github.com/fzn0x/mixmusic/internal/volume"
	"github.com/fzn0x/mixmusic/locales"
)

// soloistStarts is how long Soloist may take to start and to answer, and
// soloistSounds how long a track it was told to play may take to be the one
// it plays.
var (
	soloistStarts = 30 * time.Second
	soloistSounds = 10 * time.Second
)

// soloistPlay is Soloist as a device: the connection to its API, and the use
// of it that keeps it running, while Spotify tracks play on it.
type soloistPlay struct {
	a *App

	mu     sync.Mutex
	client *soloist.Client
	// release ends the use of Soloist that keeps it running.
	release func()
}

// errSoloistUnpaired is the error of a track Soloist can't play until the
// listener chose it in a Spotify app.
var errSoloistUnpaired = errors.New("choose MixMusic among the devices of a Spotify app on this network, once, for Spotify Soloist to play")

// connected returns the connection to Soloist's API, which it starts Soloist
// for, and connects to, the first time.
func (s *soloistPlay) connected(ctx context.Context) (*soloist.Client, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.client != nil {
		select {
		case <-s.client.Done():
			s.let()
		default:
			return s.client, nil
		}
	}
	ctx, cancel := context.WithTimeout(ctx, soloistStarts)
	defer cancel()
	client, release, err := soloistConnects(ctx, s.a)
	if err != nil {
		return nil, err
	}
	s.client, s.release = client, release
	go s.follow(client)
	return client, nil
}

// soloistConnects starts Soloist, unless it runs, and connects to its API:
// release ends the use that keeps it running. Tests connect to a Soloist of
// their own.
var soloistConnects = func(ctx context.Context, a *App) (*soloist.Client, func(), error) {
	session, err := a.soloistState().manager.Use(ctx)
	if err != nil {
		return nil, nil, err
	}
	client, err := soloist.Connect(ctx, session.Addr)
	if err != nil {
		session.Release()
		return nil, nil, err
	}
	return client, session.Release, nil
}

// let lets go of Soloist: the connection, and the use that keeps it running.
// s.mu is held.
func (s *soloistPlay) let() {
	if s.client != nil {
		s.client.Close()
	}
	if s.release != nil {
		s.release()
	}
	s.client, s.release = nil, nil
}

// Stop lets go of Soloist, as Spotify tracks no longer play on it: it ends
// once nothing else uses it (soloist.Manager).
func (s *soloistPlay) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.let()
}

// follow tells the player each change of what Soloist plays, until the
// connection ends.
func (s *soloistPlay) follow(c *soloist.Client) {
	was := c.State()
	for {
		select {
		case <-c.Done():
			return
		case <-c.Changed():
		}
		st := c.State()
		if st.URI != was.URI || st.Status != was.Status {
			if p := s.a.goPlayer.Load(); p != nil {
				p.HereChanged()
			}
		}
		was = st
	}
}

// open returns the connection to Soloist if there is one, without starting
// it.
func (s *soloistPlay) open() *soloist.Client {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.client == nil {
		return nil
	}
	select {
	case <-s.client.Done():
		return nil
	default:
		return s.client
	}
}

// soloistDevice is the player's Device of Soloist.
type soloistDevice struct{ s *soloistPlay }

func (d soloistDevice) Play(ctx context.Context, t media.Track, at time.Duration) error {
	c, err := d.s.connected(ctx)
	if err != nil {
		return err
	}
	if !c.State().SignedIn {
		return worded(errSoloistUnpaired.Error(), locales.SoloistPairFirst(), errSoloistUnpaired)
	}
	_, id, err := media.ParseID(t.ID)
	if err != nil {
		return err
	}
	if err := c.Command(ctx, "set_volume", map[string]any{"volume": d.level()}); err != nil {
		return err
	}
	before, changed := c.State(), c.Changed()
	if err := c.Command(ctx, "play", map[string]any{"uri": "spotify:track:" + id}); err != nil {
		return err
	}
	// It plays once it tells another track, or the same one from anew:
	// Spotify may play its copy for the listener's country, of another ID,
	// which the player knows.
	wait, cancel := context.WithTimeout(ctx, soloistSounds)
	defer cancel()
	for st := c.State(); !startedAnew(before, st); st = c.State() {
		select {
		case <-changed:
			changed = c.Changed()
		case <-wait.Done():
			return worded("Spotify Soloist didn't start the track", locales.SoloistDidntStart(), context.Cause(wait))
		}
	}
	if at > 0 {
		return c.Command(ctx, "seek", map[string]any{"position_ms": at.Milliseconds()})
	}
	return nil
}

// startedAnew tells whether Soloist, which told before before a play, now
// tells a track it started: another, or the same from a new position.
func startedAnew(before, now soloist.State) bool {
	return now.URI != "" && now.Status != "idle" && (now.URI != before.URI || !now.At.Equal(before.At))
}

// do sends a command to Soloist, if it runs.
func (d soloistDevice) do(ctx context.Context, name string, fields map[string]any) error {
	c := d.s.open()
	if c == nil {
		return nil
	}
	return c.Command(ctx, name, fields)
}

func (d soloistDevice) Pause(ctx context.Context) error  { return d.do(ctx, "pause", nil) }
func (d soloistDevice) Resume(ctx context.Context) error { return d.do(ctx, "play", nil) }

func (d soloistDevice) Seek(ctx context.Context, at time.Duration) error {
	return d.do(ctx, "seek", map[string]any{"position_ms": at.Milliseconds()})
}

func (d soloistDevice) SetVolume(ctx context.Context, v float64) error {
	return d.do(ctx, "set_volume", map[string]any{"volume": d.percent(v)})
}

// level is the player's volume, 0 when muted, as Soloist takes it.
func (d soloistDevice) level() int {
	v := volume.Of(0.8)
	if p := d.s.a.goPlayer.Load(); p != nil {
		st := p.State()
		v = st.Volume
		if st.Muted {
			v = 0
		}
	}
	return d.percent(v)
}

// percent is the volume v, from 0 to 1, as Soloist takes it, from 0 to 100:
// the gain MixMusic's own player plays it at, on the settings' curve, so that
// both sound alike.
func (d soloistDevice) percent(v float64) int {
	return int(math.Round(d.s.a.settings.Get().VolumeCurve.Gain(v) * 100))
}

func (d soloistDevice) State(context.Context) (*player.DeviceState, error) {
	c := d.s.open()
	if c == nil {
		return nil, nil
	}
	st := c.State()
	if !st.Known || st.URI == "" || st.Status == "idle" {
		return nil, nil
	}
	track := &media.Track{ID: media.ID(media.SourceSpotify, spotifyIDOf(st.URI)), Source: media.SourceSpotify, Title: st.Name, DurationMs: int(st.Duration.Milliseconds())}
	return &player.DeviceState{Playing: st.Status == "playing" || st.Status == "buffering", Progress: st.PositionAt(time.Now()), Track: track}, nil
}

// spotifyIDOf is the ID of the Spotify URI uri: that of spotify:track:<id>.
func spotifyIDOf(uri string) string {
	for i := len(uri) - 1; i >= 0; i-- {
		if uri[i] == ':' {
			return uri[i+1:]
		}
	}
	return uri
}

// Settle is how long Soloist's reports may still tell what it played before
// a command: a moment, as it tells each change itself, and Play returns once
// the new track plays.
func (d soloistDevice) Settle() time.Duration { return time.Second }

// AskEvery is how often the player asks the device what it plays: its state
// is at hand, kept as Soloist tells it.
func (d soloistDevice) AskEvery() time.Duration { return time.Second }
