package app

// Spotify tracks in MixMusic through Spotify Soloist (#1629): Soloist, which
// MixMusic gets and runs (soloist.go), is then MixMusic's own Spotify device,
// as the hidden Spotify page is on Windows and macOS (spotifyhere.go), on
// Linux too. The player plays on it as on that page; it follows what Soloist
// tells over its local API, as Soloist tells each change, rather than asking.
// Soloist signs in through Spotify Connect: once the listener chose
// MixMusic in a Spotify app on this network, it keeps that sign-in.
//
// Soloist plays a track in its album: at the track's end it goes on to the
// album's next by itself, and Spotify resumes on a Soloist that starts what
// the account last played there. MixMusic pauses what it didn't ask for.

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/soloist"
	"github.com/fzn0x/mixmusic/internal/spotify"
	"github.com/fzn0x/mixmusic/internal/volume"
	"github.com/fzn0x/mixmusic/locales"
)

// soloistStarts is how long Soloist may take to start and to answer,
// soloistSounds how long a track it was told to play may take to move, and
// soloistStill how long one it plays may stand still, before it failed.
var (
	soloistStarts = 30 * time.Second
	soloistSounds = 10 * time.Second
	soloistStill  = 10 * time.Second
	// soloistLetGo is how long after the player last used Soloist, which
	// plays nothing, MixMusic lets go of it, as the player went on to other
	// music: Soloist ends minutes later (soloist.Manager), unless a Spotify
	// track comes first. A track paused keeps it, as the player asks it
	// what it plays all the while.
	soloistLetGo = 10 * time.Second
	// soloistRestores is how long Soloist may take, from its start, to sign
	// in again with the account it keeps: until then it tells it has none.
	// It took 0.5 to 4 s on a home network.
	soloistRestores = 10 * time.Second
	// soloistPauses is how long Soloist may take to pause as MixMusic lets
	// go of it.
	soloistPauses = 2 * time.Second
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
	// played tells that a track played with this use, and began is when its
	// Soloist started.
	played bool
	began  time.Time
	// dialing is the connection under way, and left counts the times
	// MixMusic let go of Soloist (Stop): a connection made meanwhile isn't
	// kept.
	dialing *soloistDial
	left    int
	// stopping closes once the last Stop paused Soloist, which a connection
	// made after waits for: the pause comes before the next track's play.
	stopping <-chan struct{}
	// used is when the player last used Soloist, starting counts the
	// tracks it starts there, and inflight holds the numbers (plays) of those.
	used     time.Time
	starting int
	inflight map[int]bool
	// plays counts the tracks Soloist was told to play: one a later play, or
	// Stop, overtook leaves Soloist alone. over closes as the next overtakes
	// the last.
	plays int
	over  chan struct{}
	// playing is the ID of the track it was last told to play, and started,
	// and uri what Soloist told it plays it by: Spotify may play its copy for
	// the listener's country. wentOn tells that Soloist went on by itself
	// past it, and was paused. failing is the ID of the track that failed,
	// fails times.
	playing, uri, failing string
	wentOn                bool
	fails                 int
	// asked is the URI of the track the player last told it to play:
	// Spotify may resume another before it, as Soloist starts.
	asked string
	// renewing is set while Soloist may start anew, as the settings' audio
	// changed (audioChanged), and renewAgain once they changed again since.
	// audioKey is the settings' audio last told (soloistAudioKey).
	renewing, renewAgain bool
	audioKey             string
}

// soloistDial is a connection to Soloist under way: done closes once it is
// made, as client, or failed, as err.
type soloistDial struct {
	done   chan struct{}
	client *soloist.Client
	err    error
}

// soloistUse is a use of Soloist that keeps it running (soloist.Session).
type soloistUse interface {
	Release()
	// Played tells that a track played with it, and Restart ends it, as it
	// failed to play.
	Played()
	Restart()
	// Started is when its Soloist started, and PID its process ID.
	Started() time.Time
	PID() uint32
}

var (
	// errSoloistUnpaired is the error of a track Soloist can't play until
	// the listener chose it in a Spotify app.
	errSoloistUnpaired = errors.New("choose MixMusic among the devices of a Spotify app on this network, once, for Spotify Soloist to play")
	// errSoloistStopped is that of a track Soloist stopped playing: it
	// stood still, or ended.
	errSoloistStopped = errors.New("Spotify Soloist stopped playing the track")
	// errSoloistOvertaken is that of a track that another one played after
	// it overtook, or that MixMusic no longer plays on Soloist (Stop).
	errSoloistOvertaken = errors.New("another track took Spotify Soloist")
)

// connected returns the connection to Soloist's API, which it starts Soloist
// for, and connects to, the first time. The connection is made beside the
// track that asks for it, which may be overtaken meanwhile, and the lock
// isn't held while it is: the settings, which let go of Soloist, don't wait.
func (s *soloistPlay) connected(ctx context.Context, play int) (*soloist.Client, error) {
	s.mu.Lock()
	// One overtaken starts no Soloist.
	if s.overtaken(play) {
		s.mu.Unlock()
		return nil, overtaken()
	}
	if s.client != nil {
		select {
		case <-s.client.Done():
			s.let()
		default:
			c := s.client
			s.mu.Unlock()
			return c, nil
		}
	}
	dial := s.dialing
	if dial == nil {
		dial = &soloistDial{done: make(chan struct{})}
		s.dialing = dial
		go s.dial(dial, s.left, s.stopping)
	}
	s.mu.Unlock()
	select {
	case <-dial.done:
		return dial.client, dial.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// dial starts Soloist, unless it runs, and connects to it, for d, unless
// MixMusic let go of it since it counted left.
func (s *soloistPlay) dial(d *soloistDial, left int, stopping <-chan struct{}) {
	defer close(d.done)
	if stopping != nil {
		<-stopping
	}
	ctx, cancel := context.WithTimeout(context.Background(), soloistStarts)
	defer cancel()
	client, use, err := soloistConnects(ctx, s.a)
	switch {
	case errors.Is(err, soloist.ErrNotInstalled) || errors.Is(err, soloist.ErrNoKey) || errors.Is(err, soloist.ErrBadKey):
		err = worded(err.Error(), locales.SoloistSetUpFirst(), err)
	case err != nil:
		// It starts again at the next track: the manager tried it twice.
		err = worded(err.Error(), locales.SoloistWontStart(), err)
	}
	s.mu.Lock()
	if s.dialing == d {
		s.dialing = nil
	}
	// Let go of since, or connected by another: this one goes.
	if err == nil && (s.left != left || s.client != nil) {
		err = overtaken()
		s.mu.Unlock()
		client.Close()
		use.Release()
		d.err = err
		return
	}
	if err == nil {
		s.client, s.use, s.played, s.began, s.used = client, use, false, use.Started(), time.Now()
		s.playing, s.uri, s.wentOn = "", "", false
	}
	s.mu.Unlock()
	d.client, d.err = client, err
	if err == nil {
		go s.follow(client)
		// The visualizer hears this Soloist, not the one before.
		if l := s.a.listen.Load(); l != nil {
			l.again()
		}
	}
}

// pid is the process ID of the Soloist the player plays on, 0 for none.
func (s *soloistPlay) pid() uint32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.use == nil {
		return 0
	}
	return s.use.PID()
}

// soloistOutdated tells whether the Soloist that runs was started with
// other audio than the settings ask for now (soloist.Manager.Outdated).
// Tests tell it themselves.
var soloistOutdated = func(a *App) bool { return a.soloistState().manager.Outdated() }

// audioChanged starts Soloist anew as the settings s changed what it plays
// on, or how (soloistAudioKey), if it was started with other audio than
// they ask for now and the player plays on it (anew). It returns at once,
// as the settings change as a slider moves. Settings that change again
// meanwhile are looked at once it's done.
func (s *soloistPlay) audioChanged(set settings.Settings) {
	key := soloistAudioKey(set)
	s.mu.Lock()
	defer s.mu.Unlock()
	if key == s.audioKey {
		return
	}
	s.audioKey = key
	if s.client == nil && s.dialing == nil {
		return // the next Soloist starts with the settings' audio
	}
	if s.renewing {
		s.renewAgain = true
		return
	}
	s.renewing = true
	go func() {
		for again := true; again; {
			s.anew()
			s.mu.Lock()
			again, s.renewAgain = s.renewAgain, false
			s.renewing = again
			s.mu.Unlock()
		}
	}()
}

// soloistAudioKey is what of the settings s decides Soloist's audio.
func soloistAudioKey(s settings.Settings) string {
	return fmt.Sprint(s.OutputDevice.ID, s.ExclusiveMode, s.Loudness, s.LoudnessLevel)
}

// anew lets go of the Soloist the player plays on, as Stop does, once it
// was started with other audio than the settings ask for now, and has the
// player play its track there again from where it was
// (player.HereFailed), on a Soloist started anew: the next connection
// waits for the pause, and soloist.Manager.Use ends the one before, whose
// end counts no failure. Paused first, Spotify doesn't resume it on the
// next. A track that starts there, or a connection under way, goes first.
func (s *soloistPlay) anew() {
	give := time.Now().Add(soloistStarts)
	s.mu.Lock()
	for (s.starting > 0 || s.dialing != nil) && time.Now().Before(give) {
		s.mu.Unlock()
		time.Sleep(20 * time.Millisecond)
		s.mu.Lock()
	}
	ours := s.client != nil
	s.mu.Unlock()
	// Asked after the wait: a connection made meanwhile may have started
	// it with the settings' audio.
	if !ours || !soloistOutdated(s.a) {
		return
	}
	s.mu.Lock()
	id := s.playing
	s.mu.Unlock()
	log.Printf("mixmusic: starting Spotify Soloist anew, with the output device, exclusive mode and loudness chosen")
	s.Stop()
	if id != "" {
		soloistHereFailed(s.a, nil)
	}
}

// yield pauses Soloist, while it plays on a device it has to itself, as
// MixMusic's own player takes the device next (#1635), and waits for it to
// tell it paused, soloistPauses at most: paused, it lets go of the device
// (seen live on Windows, 0.3 s after the pause).
func (s *soloistPlay) yield() {
	if _, holds := soloistHolds(s.a); !holds {
		return
	}
	c := s.open()
	if c == nil || !sounds(c.State()) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), soloistPauses)
	defer cancel()
	if c.Command(ctx, "pause", nil) != nil {
		return
	}
	for sounds(c.State()) {
		changed := c.Changed()
		if !sounds(c.State()) {
			return
		}
		select {
		case <-changed:
		case <-c.Done():
			return
		case <-ctx.Done():
			return
		}
	}
}

// soloistHolds returns what closes as the Soloist that runs ends, and
// whether it holds its device to itself. Tests tell it themselves.
var soloistHolds = func(a *App) (<-chan struct{}, bool) {
	if !a.soloistRuns() {
		return nil, false
	}
	return a.soloistState().manager.Exclusive()
}

// starts takes in that the player starts a track, its play, on Soloist,
// until the function it returns.
func (s *soloistPlay) starts(play int) (done func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.starting++
	if s.inflight == nil {
		s.inflight = map[int]bool{}
	}
	s.inflight[play] = true
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.starting--
		delete(s.inflight, play)
		s.used = time.Now()
	}
}

// play counts a track the player starts on Soloist, which overtakes the one
// before, and returns its number, and what closes as it is overtaken.
func (s *soloistPlay) play() (int, <-chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.overtake()
	return s.plays, s.over
}

// overtake has the track that plays last overtaken. s.mu is held.
func (s *soloistPlay) overtake() {
	s.plays++
	if s.over != nil {
		close(s.over)
	}
	s.over = make(chan struct{})
}

// startingBefore tells whether a track the player started before its play
// numbered upTo still starts on Soloist.
func (s *soloistPlay) startingBefore(upTo int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for play := range s.inflight {
		if play < upTo {
			return true
		}
	}
	return false
}

// overtaken tells whether the track the player started as play was
// overtaken since. s.mu is held.
func (s *soloistPlay) overtaken(play int) bool { return play != s.plays }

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
	s.playing, s.uri, s.wentOn, s.asked = "", "", false, ""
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

// askedAgain takes in that the track id is to play: one that failed each
// time it was started is tried as many times again, as the listener asks it
// anew.
func (s *soloistPlay) askedAgain(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failing == id && s.fails >= soloistTries {
		s.failing, s.fails = "", 0
	}
}

// started takes in that the track id, the player's play, plays on Soloist
// through c, which tells it plays it as uri, unless it was overtaken.
func (s *soloistPlay) started(c *soloist.Client, play int, id, uri string) error {
	s.mu.Lock()
	if s.overtaken(play) || s.client != c {
		s.mu.Unlock()
		return overtaken()
	}
	s.playing, s.uri, s.wentOn = id, uri, false
	if s.failing != id {
		s.failing, s.fails = "", 0
	}
	var use soloistUse
	if !s.played {
		s.played = true
		use = s.use
	}
	s.mu.Unlock()
	if use != nil {
		use.Played()
	}
	return nil
}

// Stop lets go of Soloist, as Spotify tracks no longer play on it: it pauses,
// as Spotify would resume on it what it played, and ends once nothing else
// uses it (soloist.Manager). A track starting there meanwhile is overtaken,
// and Soloist pauses once it gave up, as it may have sent its play; a track
// played after connects once it did. done closes once it paused, or gave up:
// the settings don't wait for it.
func (s *soloistPlay) Stop() (done <-chan struct{}) {
	s.mu.Lock()
	s.left++
	s.overtake()
	upTo := s.plays
	c, use := s.client, s.use
	// A track played after this starts Soloist anew.
	s.client, s.use, s.dialing = nil, nil, nil
	s.playing, s.uri, s.wentOn, s.asked = "", "", false, ""
	paused := make(chan struct{})
	if c != nil {
		s.stopping = paused
	}
	s.mu.Unlock()
	if c == nil {
		close(paused)
		return paused
	}
	go func() {
		defer close(paused)
		for give := time.Now().Add(soloistPauses); s.startingBefore(upTo) && time.Now().Before(give); {
			time.Sleep(20 * time.Millisecond)
		}
		ctx, cancel := context.WithTimeout(context.Background(), soloistPauses)
		_ = c.Command(ctx, "pause", nil)
		cancel()
		c.Close()
		if use != nil {
			use.Release()
		}
	}()
	return paused
}

// follow tells the player each change of what Soloist plays, until the
// connection ends. A track it says it plays but that stands still for
// soloistStill failed, as one does where Soloist ends as it plays: it is
// started again (soloistDevice.Play), or plays from YouTube Music. What it
// plays by itself, not asked, it pauses (unasked).
func (s *soloistPlay) follow(c *soloist.Client) {
	changed := c.Changed()
	was := c.State()
	still := time.NewTimer(soloistStill)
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
		case <-changed:
		}
		// Taken before the state, it misses no change after it.
		changed = c.Changed()
		st := c.State()
		if s.unasked(c, st) {
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), soloistPauses)
				defer cancel()
				_ = c.Command(ctx, "pause", nil)
			}()
		}
		if st.URI != was.URI || st.Status != was.Status {
			if p := s.a.goPlayer.Load(); p != nil {
				p.HereChanged()
			}
		}
		if heardOf(st) != heardOf(was) {
			// Chosen in a Spotify app, as the listener turns Lossless on.
			soloistHeardChanged(s.a)
		}
		switch {
		case standsStill(st) && !standing:
			still.Reset(soloistStill)
			standing = true
		case !standsStill(st):
			still.Stop()
			standing = false
		}
		was = st
	}
}

// unasked tells whether Soloist, through c, as st tells, sounds what the
// player didn't ask for, which it is to pause: the next track of the album
// of the one it was told to play, which it went on to by itself, or what
// Spotify resumed on it as it started. A track starting is the player's.
func (s *soloistPlay) unasked(c *soloist.Client, st soloist.State) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.client != c || s.starting > 0 || !sounds(st) || st.URI == s.uri {
		return false
	}
	// The track asked for, which came after what Spotify resumed, is it.
	if s.asked != "" && st.URI == s.asked && s.playing != "" {
		s.uri, s.wentOn = st.URI, false
		return false
	}
	s.wentOn = true
	return true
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
	ours, id := s.client == c && !s.wentOn, s.playing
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

// soloistHeardChanged has the quality of what plays worked out again as soon
// as Soloist tells another, rather than at the player's next look at it, a
// second on: a variable for tests.
var soloistHeardChanged = func(a *App) {
	if p := a.goPlayer.Load(); p != nil {
		a.qualityMayChange(p)
	}
}

// spotifyHeard is what Spotify's own player tells of the audio of the track
// id, as the settings have Spotify tracks play: Soloist tells its tier, of
// the track it was told to play and started, as State has it. The web
// player tells nothing, nor does Soloist of another track: one the player
// loaded paused, which Soloist wasn't told to play, the next of the album
// it went on to by itself, or what Spotify resumed on it.
func (a *App) spotifyHeard(id string) SpotifyHeard {
	if id == "" || a.spotifyPlays(a.settings.Get()) != settings.SpotifyPlaybackSoloist {
		return SpotifyHeard{}
	}
	s := &a.soloistPlay
	c := s.open()
	if c == nil {
		return SpotifyHeard{}
	}
	st := c.State()
	s.mu.Lock()
	playing, uri := s.playing, s.uri
	s.mu.Unlock()
	if playing != id || st.URI != uri {
		return SpotifyHeard{}
	}
	return heardOf(st)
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
// soloistTries times in all, counting its failures as it played. A later
// track, or Stop, overtakes it: it then leaves Soloist alone.
func (d soloistDevice) Play(ctx context.Context, t media.Track, at time.Duration) error {
	d.s.askedAgain(t.ID)
	play, over := d.s.play()
	defer d.s.starts(play)()
	for {
		c, err := d.s.connected(ctx, play)
		if err != nil {
			return err
		}
		err = d.playOn(ctx, c, play, over, t, at)
		switch {
		case err == nil:
			return nil
		case errors.Is(err, errSoloistUnpaired) || errors.Is(err, errSoloistOvertaken) || ctx.Err() != nil:
			return err
		case !d.s.failed(c, t.ID):
			return didntStart(err)
		}
	}
}

// playOn plays t, the player's play, on Soloist through c from at, and
// returns once it moves, or as it is overtaken (over).
func (d soloistDevice) playOn(ctx context.Context, c *soloist.Client, play int, over <-chan struct{}, t media.Track, at time.Duration) error {
	if !d.s.signedIn(ctx, c) {
		return unpaired()
	}
	if _, _, err := media.ParseID(t.ID); err != nil {
		return err
	}
	// Until it plays, what Soloist tells is of no track it started.
	d.s.mu.Lock()
	if d.s.overtaken(play) {
		d.s.mu.Unlock()
		return overtaken()
	}
	d.s.playing, d.s.uri, d.s.wentOn, d.s.asked = "", "", false, spotify.TrackURI(t)
	d.s.mu.Unlock()
	if err := c.Command(ctx, "set_volume", map[string]any{"volume": d.level()}); err != nil {
		return d.asUnpaired(err)
	}
	before, changed := c.State(), c.Changed()
	// A podcast's episode plays by its own URI.
	if err := c.Command(ctx, "play", map[string]any{"uri": spotify.TrackURI(t)}); err != nil {
		return d.asUnpaired(err)
	}
	// It plays once it tells another track, or the same one from anew, and
	// that it moves: Spotify may play its copy for the listener's country,
	// of another ID, which is then the track's.
	wait, cancel := context.WithTimeout(ctx, soloistSounds)
	defer cancel()
	st := c.State()
	for ; !startedAnew(before, st) || !moves(st); st = c.State() {
		select {
		case <-changed:
			changed = c.Changed()
		case <-c.Done():
			return stopped()
		case <-over:
			return overtaken()
		case <-wait.Done():
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return worded("Spotify Soloist didn't start the track", locales.SoloistDidntStart(), context.Cause(wait))
		}
	}
	if err := d.s.started(c, play, t.ID, st.URI); err != nil {
		return err
	}
	if at > 0 {
		return c.Command(ctx, "seek", map[string]any{"position_ms": at.Milliseconds()})
	}
	return nil
}

// signedIn tells whether Soloist, through c, has a Spotify account to play
// for. One that just started tells it has none while it signs in again with
// the account it keeps, which it waits for, up to soloistRestores after it
// started: one that ran longer without an account has none.
func (s *soloistPlay) signedIn(ctx context.Context, c *soloist.Client) bool {
	s.mu.Lock()
	until := s.began.Add(soloistRestores)
	s.mu.Unlock()
	wait, cancel := context.WithDeadline(ctx, until)
	defer cancel()
	for {
		changed := c.Changed()
		if c.State().SignedIn {
			s.a.sawSoloistSignIn(true)
			return true
		}
		select {
		case <-changed:
		case <-c.Done():
			return false
		case <-wait.Done():
			if ctx.Err() == nil {
				s.a.sawSoloistSignIn(false)
			}
			return false
		}
	}
}

// sawSoloistSignIn keeps whether a Spotify app signed Soloist in, as MixMusic
// saw, for the settings to tell: they are told when it changes.
func (a *App) sawSoloistSignIn(in bool) {
	changed, err := a.soloistState().manager.SawSignIn(in)
	switch {
	case err != nil:
		log.Printf("mixmusic: keeping Spotify Soloist's sign-in: %v", err)
	case changed:
		go notify()
	}
}

// soloistHushes is how long after a Spotify app signed Soloist in MixMusic
// pauses what Spotify moves onto it: the app may hand it what it played.
var soloistHushes = 5 * time.Second

// PairSoloist starts Soloist, for the listener to sign it in from a Spotify
// app on the same network, choosing MixMusic among its devices, and returns
// once they did, or ctx ends. What the app then hands it is paused: MixMusic
// plays its own there.
func (a *App) PairSoloist(ctx context.Context) error {
	c, use, err := soloistConnects(ctx, a)
	if err != nil {
		if errors.Is(err, soloist.ErrNotInstalled) || errors.Is(err, soloist.ErrNoKey) || errors.Is(err, soloist.ErrBadKey) {
			return worded(err.Error(), locales.SoloistSetUpFirst(), err)
		}
		return worded(err.Error(), locales.SoloistWontStart(), err)
	}
	defer use.Release()
	defer c.Close()
	for {
		changed := c.Changed()
		if c.State().SignedIn {
			break
		}
		select {
		case <-changed:
		case <-c.Done():
			return worded("Spotify Soloist ended", locales.SoloistWontStart(), c.Err())
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	a.sawSoloistSignIn(true)
	hushed := time.After(soloistHushes)
	for {
		changed := c.Changed()
		if sounds(c.State()) {
			paused, cancel := context.WithTimeout(context.Background(), soloistPauses)
			_ = c.Command(paused, "pause", nil)
			cancel()
		}
		select {
		case <-changed:
		case <-hushed:
			return nil
		case <-c.Done():
			return nil
		case <-ctx.Done():
			return nil
		}
	}
}

// overtaken is the error of a track another overtook on Soloist, or that
// MixMusic let go of it for: the player plays it again, as it should.
func overtaken() error {
	return worded(errSoloistOvertaken.Error(), locales.SoloistStopped(), errSoloistOvertaken)
}

// didntStart is err, of a track Soloist didn't start soloistTries times, in
// words, as Soloist's own don't read as the listener's.
func didntStart(err error) error {
	var w *wordedError
	if errors.As(err, &w) {
		return err
	}
	return worded(err.Error(), locales.SoloistDidntStart(), err)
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
func (d soloistDevice) asUnpaired(err error) error {
	if errors.Is(err, soloist.ErrNotSignedIn) {
		d.s.a.sawSoloistSignIn(false)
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

// State tells what Soloist plays: the track it was told to play by that
// track's ID, though it plays Spotify's copy for the listener's country, and
// nothing once it went on by itself past it, and was paused.
func (d soloistDevice) State(context.Context) (*player.DeviceState, error) {
	d.s.touch()
	c := d.s.open()
	if c == nil {
		return nil, nil
	}
	st := c.State()
	d.s.mu.Lock()
	playing, uri, wentOn := d.s.playing, d.s.uri, d.s.wentOn
	d.s.mu.Unlock()
	if !st.Known || st.URI == "" || st.Status == "idle" || wentOn && st.URI != uri {
		return nil, nil
	}
	id := media.ID(media.SourceSpotify, spotifyIDOf(st.URI))
	if playing != "" && st.URI == uri {
		id = playing
	}
	track := &media.Track{ID: id, Source: media.SourceSpotify, Title: st.Name, DurationMs: int(st.Duration.Milliseconds())}
	if st.Artist != "" {
		track.Artists = []media.Ref{{Name: st.Artist}}
	}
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
