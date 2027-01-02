package app

// The network, as the player waits for it, and the computer's sleep.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/stream"
)

// resolveCheck is how long yt-dlp looks for a stream before MixMusic
// checks the network beside it: yt-dlp takes a minute and more to give up
// on a network that drops what it sends.
var resolveCheck = 3 * time.Second

// watchNetwork has the player follow the network and the computer's
// sleep, as MyGo tells them. A change of the network the system tells only
// has MixMusic check it: the system counts a network behind a captive
// portal as online, and one without a route out may still answer. The
// handlers run on the main thread, and only pass on what came.
//
// Downloads wait on a metered connection, unless the settings let them go
// on, as the system tells it: MyGo's Network is asked here alone, as it
// waits for the app's loop, which tests don't run.
func (a *App) watchNetwork() {
	st := mygo.Network.Status()
	a.setMetered(st.Metered)
	a.localScans.offline.Store(!st.Online)
	mygo.Network.OnChanged(func(st mygo.NetworkStatus) {
		a.online.Kick()
		a.plexNetworkChanged()
		a.setMetered(st.Metered)
		a.localScans.offline.Store(!st.Online)
		// The windows tell once the network went.
		go a.online.Check(context.Background())
	})
	mygo.Power.OnSuspend(a.suspended)
	mygo.Power.OnResume(a.resumed)
}

// resumed takes in the computer waking, or a phone's app being seen again.
func (a *App) resumed() {
	a.voice.away.Store(false)
	a.sight.found()
	// Sleep may have left the connections kept for reuse dead.
	if t, ok := http.DefaultTransport.(*http.Transport); ok {
		t.CloseIdleConnections()
	}
	a.proxy.HTTP.CloseIdleConnections()
	// The computer may have woken on another network (serverplex.go).
	a.plexNetworkChanged()
	a.online.Kick()
	if p := a.goPlayer.Load(); p != nil {
		p.Woke()
	}
	// The Discord app may have come meanwhile, on a phone.
	a.presence.woke()
}

// suspended takes in the computer going to sleep: what MixMusic plays
// pauses (Player.Sleeping). MyGo tells the same as a phone's app goes to
// the background, where music plays on (#888), so phones skip that.
func (a *App) suspended() {
	// A take of the microphone stops: a phone's app in the background
	// hears none, and a computer asleep would wake to a take gone stale.
	a.cancelMicrophoneTake()
	if onPhone {
		a.voice.away.Store(true)
		a.sight.lost()
		return
	}
	if p := a.goPlayer.Load(); p != nil {
		p.Sleeping()
	}
}

// Metered reports whether the system tells the connection is metered, as a
// phone's mobile data: the streams take the quality chosen for it then
// (settings.Playback.StreamsIn).
func (a *App) Metered() bool { return a.metered.Load() }

// OnMetered has fn told, from any goroutine, as the connection turns metered
// or no longer is, until cancel: a call under way as cancel returns may still
// come. fn must return quickly.
func (a *App) OnMetered(fn func()) (cancel func()) { return a.meteredWatch.add(fn) }

// watchList is who is told of a change.
type watchList struct {
	mu  sync.Mutex
	fns []*func()
}

// add has fn told of each change until cancel.
func (l *watchList) add(fn func()) (cancel func()) {
	f := &fn
	l.mu.Lock()
	l.fns = append(slices.Clone(l.fns), f)
	l.mu.Unlock()
	return func() {
		l.mu.Lock()
		l.fns = slices.DeleteFunc(slices.Clone(l.fns), func(g *func()) bool { return g == f })
		l.mu.Unlock()
	}
}

// tell tells them of a change.
func (l *watchList) tell() {
	l.mu.Lock()
	fns := l.fns
	l.mu.Unlock()
	for _, fn := range fns {
		(*fn)()
	}
}

// setMetered takes in whether the connection is metered.
func (a *App) setMetered(metered bool) {
	if a.metered.Swap(metered) != metered {
		// Once the streams take the quality of the connection.
		defer a.meteredWatch.tell()
	}
	s := a.settings.Get()
	a.downloads.SetMetered(metered, s.DownloadOnMetered)
	a.applyQuality(s)
	a.followQuality(s)
}

// applyQuality has the streams found from now on take the quality and the
// format of the settings s, over the connection there is, and 5.1 surround
// with them (surroundAside).
func (a *App) applyQuality(s settings.Settings) {
	a.resolver.SetQuality(stream.Quality(a.streamQuality(s)))
	a.proxy.SetFormat(stream.Format(s.StreamFormat))
	// 5.1 takes yt-dlp, which phones don't run: its switch hides there,
	// and settings brought over from a computer don't turn it on.
	aside := a.surroundAside(s)
	a.resolver.SetSurround(s.Surround && !onPhone && !aside)
	if p := a.goPlayer.Load(); p != nil && aside {
		p.ForgetSurroundFound()
	}
}

// asksForAAC reports whether the streams are asked for in AAC (#1622).
func (a *App) asksForAAC() bool { return a.resolver.Format() == stream.FormatAAC }

// streamQuality is the quality the streams take under the settings s:
// Quality's, or, over a metered connection, as a phone's mobile data, the
// one they choose for it (#914, #1604).
func (a *App) streamQuality(s settings.Settings) settings.Quality {
	q := s.StreamsIn(a.metered.Load())
	if onPhone && q == settings.QualityNormal {
		// A phone never asks as the account, so its best is Normal: the
		// streams found stay as the connection goes from one to the other.
		return settings.QualityBest
	}
	return q
}

// surroundAside reports whether data saver sets 5.1 surround aside under
// the settings s: its streams take 384 kbit/s, near eight times data
// saver's. The 5.1 audio in the offline cache plays still (#1604).
func (a *App) surroundAside(s settings.Settings) bool {
	return a.streamQuality(s) == settings.QualitySaver
}

// offlineErr returns err, why something that needs the network failed, as
// player.ErrOffline when a check finds the network gone: the player waits
// for it then.
func (a *App) offlineErr(ctx context.Context, err error) error {
	if err == nil || a.online == nil || errors.Is(err, player.ErrOffline) ||
		errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	if a.online.Check(ctx) {
		return err
	}
	return fmt.Errorf("%w: %v", player.ErrOffline, err)
}

// resolveStream has yt-dlp find the stream of a video, and returns it. Once
// it took resolveCheck, the network is checked beside it, and when it
// doesn't answer, resolveStream returns player.ErrOffline at once: yt-dlp's
// run goes on, and what it finds stays for the next try.
func (a *App) resolveStream(ctx context.Context, videoID string) (stream.Stream, error) {
	s, _, err := a.resolveWith(ctx, func(ctx context.Context) (stream.Stream, bool, error) {
		s, err := a.resolver.Resolve(ctx, videoID)
		return s, false, err
	})
	return s, err
}

// resolveFirst is resolveStream for the track that plays now
// (player.PlaysNow): one found as the user's account may start with the
// stream found signed out, which signedOut tells (ResolveFirst, #955).
func (a *App) resolveFirst(ctx context.Context, videoID string) (s stream.Stream, signedOut bool, err error) {
	return a.resolveWith(ctx, func(ctx context.Context) (stream.Stream, bool, error) {
		return a.resolver.ResolveFirst(ctx, videoID)
	})
}

// resolveWith returns what resolve finds, as resolveStream tells.
func (a *App) resolveWith(ctx context.Context, resolve func(context.Context) (stream.Stream, bool, error)) (stream.Stream, bool, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	type found struct {
		s         stream.Stream
		signedOut bool
		err       error
	}
	done := make(chan found, 1)
	go func() {
		s, signedOut, err := resolve(ctx)
		done <- found{s, signedOut, err}
	}()
	if a.online == nil {
		f := <-done
		return f.s, f.signedOut, f.err
	}
	t := time.NewTimer(resolveCheck)
	defer t.Stop()
	select {
	case f := <-done:
		return f.s, f.signedOut, a.offlineErr(ctx, f.err)
	case <-t.C:
	}
	gone := make(chan struct{})
	go func() {
		if !a.online.Check(ctx) && ctx.Err() == nil {
			close(gone)
		}
	}()
	select {
	case f := <-done:
		return f.s, f.signedOut, a.offlineErr(ctx, f.err)
	case <-gone:
		return stream.Stream{}, false, player.ErrOffline
	}
}
