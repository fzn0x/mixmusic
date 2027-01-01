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
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/soloist"
	"github.com/fzn0x/mixmusic/internal/spotify"
	"github.com/fzn0x/mixmusic/internal/volume"
	"github.com/fzn0x/mixmusic/locales"
)

// soloistStarts is how long Soloist may take to start and to answer, and
// soloistSounds how long a track it was told to play may take to move, and
// one it plays may stand still, before it failed.
var (
	soloistStarts = 30 * time.Second
	soloistSounds = 10 * time.Second
	// soloistLetGo is how long after the player last used Soloist, which
	// plays nothing, MixMusic lets go of it, as the player went on to other
	// music: Soloist ends minutes later (soloist.Manager), unless a Spotify
	// track comes first. A track paused keeps it, as the player asks it
	// what it plays all the while.
	soloistLetGo = 10 * time.Second
	// soloistRestores is how long Soloist, just connected to, may take to
	// sign in again with the account it keeps: it tells it has none until
	// then, about half a second after it starts.
	soloistRestores = 5 * time.Second
)

// soloistTries is how many times a track is started on Soloist, which is
// started anew after each failure, before it plays from YouTube Music.
const soloistTries = 3

// soloistPlay is Soloist as a device: the connection to its API, and the use
// of it that keeps it running, while Spotify tracks play on it.
type soloistPlay struct {
	a *App

	mu     sync.Mutex
	client *soloist.Client
	use    soloistUse
	// played tells that a track played with this use.
	played bool
	// used is when the player last used Soloist, and starting counts the
	// tracks it starts there; opened is when the connection to it opened.
	used, opened time.Time
	starting     int
	// playing is the ID of the track it was last told to play, and started;
	// failing that of the track that failed, fails times.
	playing, failing string
	fails            int
}

// soloistUse is a use of Soloist that keeps it running (soloist.Session).
type soloistUse interface {
	Release()
	// Played tells that a track played with it, and Restart ends it, as it
	// failed to play.
	Played()
	Restart()
}

var (
	// errSoloistUnpaired is the error of a track Soloist can't play until
	// the listener chose it in a Spotify app.
	errSoloistUnpaired = errors.New("choose MixMusic among the devices of a Spotify app on this network, once, for Spotify Soloist to play")
	// errSoloistStopped is that of a track Soloist stopped playing: it
	// stood still, or ended.
	errSoloistStopped = errors.New("Spotify Soloist stopped playing the track")
)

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
	client, use, err := soloistConnects(ctx, s.a)
	if err != nil {
		if errors.Is(err, soloist.ErrNotInstalled) || errors.Is(err, soloist.ErrNoKey) || errors.Is(err, soloist.ErrBadKey) {
			return nil, worded(err.Error(), locales.SoloistSetUpFirst(), err)
		}
		return nil, err
	}
	s.client, s.use, s.played = client, use, false
	s.used, s.opened = time.Now(), time.Now()
	go s.follow(client)
	return client, nil
}

// starts takes in that the player starts a track on Soloist, until the
// function it returns.
func (s *soloistPlay) starts() (done func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.starting++
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.starting--
		s.used = time.Now()
	}
}

// touch takes in that the player uses Soloist.
func (s *soloistPlay) touch() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.used = time.Now()
}

// idle lets go of Soloist, c, once the player no longer used it for
// soloistLetGo and it plays nothing, as one a Spotify app plays on plays
// on, and tells whether it did; else how long until it looks again.
func (s *soloistPlay) idle(c *soloist.Client) (again time.Duration, let bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.client != c {
		return 0, true
	}
	if left := soloistLetGo - time.Since(s.used); left > 0 || s.starting > 0 {
		return max(left, soloistLetGo/10), false
	}
	if sounds(c.State()) {
		return soloistLetGo, false
	}
	s.let()
	return 0, true
}

// soloistConnects starts Soloist, unless it runs, and connects to its API,
// for the use it returns. Tests connect to a Soloist of their own.
var soloistConnects = func(ctx context.Context, a *App) (*soloist.Client, soloistUse, error) {
	session, err := a.soloistState().manager.Use(ctx)
	if err != nil {
		return nil, nil, err
	}
	client, err := soloist.Connect(ctx, session.Addr)
	if err != nil {
		session.Release()
		return nil, nil, err
	}
	return client, session, nil
}

// let lets go of Soloist: the connection, and the use that keeps it running.
// s.mu is held.
func (s *soloistPlay) let() {
	if s.client != nil {
		s.client.Close()
	}
	if s.use != nil {
		s.use.Release()
	}
	s.client, s.use = nil, nil
}

// failed takes in that the track id failed on Soloist, and tells whether it
// is to be started again. Soloist, unless c ended or is another than the one
// that runs, is started anew, as the next track may play there.
func (s *soloistPlay) failed(c *soloist.Client, id string) (again bool) {
	s.mu.Lock()
	if s.failing != id {
		s.failing, s.fails = id, 0
	}
	s.fails++
	again = s.fails < soloistTries
	var use soloistUse
	if s.client == c {
		use = s.use
		s.use = nil
		s.let()
	}
	s.mu.Unlock()
	if use != nil {
		use.Restart()
		use.Release()
	}
	return again
}

// asked takes in that the track id is to play: one that failed each time
// it was started is tried as many times again, as the listener asks it
// anew.
func (s *soloistPlay) asked(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failing == id && s.fails >= soloistTries {
		s.failing, s.fails = "", 0
	}
}

// started takes in that the track id plays on Soloist through c.
func (s *soloistPlay) started(c *soloist.Client, id string) {
	s.mu.Lock()
	s.playing = id
	if s.failing != id {
		s.failing, s.fails = "", 0
	}
	var use soloistUse
	if s.client == c && !s.played {
		s.played = true
		use = s.use
	}
	s.mu.Unlock()
	if use != nil {
		use.Played()
	}
}

// Stop lets go of Soloist, as Spotify tracks no longer play on it: it ends
// once nothing else uses it (soloist.Manager).
func (s *soloistPlay) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.let()
}

// follow tells the player each change of what Soloist plays, until the
// connection ends. A track it says it plays but that stands still for
// soloistSounds failed, as one does where Soloist ends as it plays: it is
// started again (soloistDevice.Play), or plays from YouTube Music.
func (s *soloistPlay) follow(c *soloist.Client) {
	was := c.State()
	still := time.NewTimer(soloistSounds)
	still.Stop()
	defer still.Stop()
	standing := false
	idle := time.NewTimer(soloistLetGo)
	defer idle.Stop()
	for {
		select {
		case <-idle.C:
			again, let := s.idle(c)
			if let {
				return
			}
			idle.Reset(again)
			continue
		case <-c.Done():
			if sounds(was) {
				s.failedUnder(c)
			}
			return
		case <-still.C:
			if st := c.State(); standsStill(st) && s.failedUnder(c) {
				return
			}
			standing = false
			continue
		case <-c.Changed():
		}
		st := c.State()
		if st.URI != was.URI || st.Status != was.Status {
			if p := s.a.goPlayer.Load(); p != nil {
				p.HereChanged()
			}
		}
		switch {
		case standsStill(st) && !standing:
			still.Reset(soloistSounds)
			standing = true
		case !standsStill(st):
			still.Stop()
			standing = false
		}
		was = st
	}
}

// sounds tells whether Soloist, as st tells, plays or is to.
func sounds(st soloist.State) bool {
	return st.Known && st.URI != "" && (st.Status == "playing" || st.Status == "buffering")
}

// moves tells whether what Soloist plays, as st tells, moves on.
func moves(st soloist.State) bool { return st.Status == "playing" && st.Speed > 0 }

// standsStill tells whether Soloist, as st tells, says it plays a track but
// it doesn't move.
func standsStill(st soloist.State) bool { return sounds(st) && !moves(st) }

// failedUnder takes in that the track Soloist plays through c failed there,
// unless MixMusic let go of c meanwhile, and tells whether it did: the
// player plays it again, or, once it failed soloistTries times, from YouTube
// Music.
func (s *soloistPlay) failedUnder(c *soloist.Client) bool {
	s.mu.Lock()
	ours, id := s.client == c, s.playing
	s.mu.Unlock()
	if !ours || id == "" {
		return false
	}
	var why error
	if !s.failed(c, id) {
		why = stopped()
	}
	soloistHereFailed(s.a, why)
	return true
}

// soloistHereFailed tells the player that the track it plays on Soloist
// failed there (player.HereFailed). Tests hear it themselves.
var soloistHereFailed = func(a *App, why error) {
	if p := a.goPlayer.Load(); p != nil {
		p.HereFailed(why)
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

// Play plays t on Soloist from at. Once it connected, a track that doesn't
// start, or doesn't move, is started again, on a Soloist started anew, up to
// soloistTries times in all, counting its failures as it played.
func (d soloistDevice) Play(ctx context.Context, t media.Track, at time.Duration) error {
	d.s.asked(t.ID)
	defer d.s.starts()()
	for {
		c, err := d.s.connected(ctx)
		if err != nil {
			return err
		}
		err = d.playOn(ctx, c, t, at)
		switch {
		case err == nil:
			d.s.started(c, t.ID)
			return nil
		case errors.Is(err, errSoloistUnpaired) || ctx.Err() != nil:
			return err
		case !d.s.failed(c, t.ID):
			return err
		}
	}
}

// playOn plays t on Soloist through c from at, and returns once it moves.
func (d soloistDevice) playOn(ctx context.Context, c *soloist.Client, t media.Track, at time.Duration) error {
	if !d.s.signedIn(ctx, c) {
		return unpaired()
	}
	if _, _, err := media.ParseID(t.ID); err != nil {
		return err
	}
	// Until it plays, what Soloist tells is of no track it started.
	d.s.mu.Lock()
	d.s.playing = ""
	d.s.mu.Unlock()
	if err := c.Command(ctx, "set_volume", map[string]any{"volume": d.level()}); err != nil {
		return asUnpaired(err)
	}
	before, changed := c.State(), c.Changed()
	// A podcast's episode plays by its own URI.
	if err := c.Command(ctx, "play", map[string]any{"uri": spotify.TrackURI(t)}); err != nil {
		return asUnpaired(err)
	}
	// It plays once it tells another track, or the same one from anew, and
	// that it moves: Spotify may play its copy for the listener's country,
	// of another ID, which the player knows.
	wait, cancel := context.WithTimeout(ctx, soloistSounds)
	defer cancel()
	for st := c.State(); !startedAnew(before, st) || !moves(st); st = c.State() {
		select {
		case <-changed:
			changed = c.Changed()
		case <-c.Done():
			return stopped()
		case <-wait.Done():
			return worded("Spotify Soloist didn't start the track", locales.SoloistDidntStart(), context.Cause(wait))
		}
	}
	if at > 0 {
		return c.Command(ctx, "seek", map[string]any{"position_ms": at.Milliseconds()})
	}
	return nil
}

// signedIn tells whether Soloist, through c, has a Spotify account to play
// for. One that just started tells it has none while it signs in again with
// the account it keeps, which it waits for, up to soloistRestores after the
// connection opened.
func (s *soloistPlay) signedIn(ctx context.Context, c *soloist.Client) bool {
	s.mu.Lock()
	until := s.opened.Add(soloistRestores)
	s.mu.Unlock()
	wait, cancel := context.WithDeadline(ctx, until)
	defer cancel()
	for {
		changed := c.Changed()
		if c.State().SignedIn {
			return true
		}
		select {
		case <-changed:
		case <-c.Done():
			return false
		case <-wait.Done():
			return false
		}
	}
}

// stopped is the error of a track Soloist stopped playing.
func stopped() error {
	return worded(errSoloistStopped.Error(), locales.SoloistStopped(), errSoloistStopped)
}

// unpaired is the error of a track Soloist can't play until the listener
// chose it in a Spotify app.
func unpaired() error {
	return worded(errSoloistUnpaired.Error(), locales.SoloistPairFirst(), errSoloistUnpaired)
}

// asUnpaired is err, or unpaired() where Soloist refused a command as nobody
// chose it in a Spotify app: starting it again wouldn't help.
func asUnpaired(err error) error {
	if errors.Is(err, soloist.ErrNotSignedIn) {
		return fmt.Errorf("%w: %w", unpaired(), err)
	}
	return err
}

// startedAnew tells whether Soloist, which told before before a play, now
// tells a track it started: another, or the same from a new position.
func startedAnew(before, now soloist.State) bool {
	return now.URI != "" && now.Status != "idle" && (now.URI != before.URI || !now.At.Equal(before.At))
}

// do sends a command to Soloist, if it runs.
func (d soloistDevice) do(ctx context.Context, name string, fields map[string]any) error {
	d.s.touch()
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
	d.s.touch()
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
