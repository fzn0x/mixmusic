package app

import (
	"context"
	"os"
	"slices"
	"sync"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
)

// The quality of what plays (#1605), kept as it changes, so that a view may
// read it in each frame, and be told of the next: Track info, which reads
// the files of a track, is too much for that.

// nowQuality is what the app keeps of the quality of what plays.
type nowQuality struct {
	mu sync.Mutex
	// plays is what q is the quality of.
	plays playsAs
	q     AudioQuality
	// finding is set while findQuality runs, one at a time, and again once
	// the player told of a change meanwhile.
	finding, again bool
	watchers       []*func()
}

// playsAs is all the quality of what plays hangs on: another one is worked
// out once it changes.
type playsAs struct {
	track, uid string
	mode       player.Mode
	// url is the audio the engine plays, as it loaded it, once ready: it
	// opened it.
	url    string
	ready  bool
	device string
	// heard is what Spotify's own player tells of what it plays.
	heard      SpotifyHeard
	output     audio.Played
	outputRate int
}

// FollowQuality keeps the quality of what p plays, from now on, for
// NowQuality and WatchQuality: the app does so with its own player.
func (a *App) FollowQuality(p *player.Player) {
	p.Subscribe(func(player.Event) { a.qualityMayChange(p) })
	(&Player{a}).WatchQuality(a.presence.qualityChanged)
	a.OnCast(func(string) { a.qualityMayChange(p) })
}

// playsNow is what p plays, and how, and the track and source to work its
// quality out from: a nil source while its audio opens, and with nothing
// to play.
func (a *App) playsNow(p *player.Player) (playsAs, media.Track, *player.Source) {
	st := p.State()
	cur, ok := st.Current()
	if !ok {
		return playsAs{}, media.Track{}, nil
	}
	as := playsAs{track: cur.Track.ID, uid: cur.UID}
	src := st.Source
	if src == nil {
		return as, cur.Track, nil
	}
	as.mode = src.Mode
	if src.Mode == player.ModeSpotify {
		as.heard = a.spotifyHeard(cur.Track.ID)
	}
	if src.Mode != player.ModeStream {
		return as, cur.Track, src
	}
	if d, ok := (&Player{a}).CastingTo(); ok {
		as.device = d.Name
		return as, cur.Track, src
	}
	l, _, ok := enginePlays(a, src)
	if !ok || !l.Ready {
		return as, cur.Track, nil
	}
	as.url, as.ready, as.output, as.outputRate = l.URL, true, l.Played, l.Rate
	return as, cur.Track, src
}

// qualityMayChange works out the quality again, beside the caller, the
// player's goroutine, when what plays, or how, isn't what it is of.
func (a *App) qualityMayChange(p *player.Player) {
	as, _, _ := a.playsNow(p)
	n := &a.nowQuality
	n.mu.Lock()
	defer n.mu.Unlock()
	switch {
	case n.finding:
		n.again = true
	case as != n.plays:
		n.finding = true
		go a.findQuality(p)
	}
}

// findQuality works out the quality of what plays, again when the player
// told of a change meanwhile, and tells who watches it of each.
func (a *App) findQuality(p *player.Player) {
	n := &a.nowQuality
	for again := true; again; {
		n.mu.Lock()
		n.again = false
		was, q := n.plays, n.q
		n.mu.Unlock()

		as, t, src := a.playsNow(p)
		switch {
		case as == was:
		case as.ready && was.uid == as.uid && was.url == as.url && q.Bitrate > 0:
			// The same audio, on another output: its stream may be forgotten
			// since, or the settings ask for another now.
			q.Output, q.OutputRate = as.output, as.outputRate
		case src == nil:
			q = AudioQuality{}
		default:
			q = a.qualityNow(t, src, as)
		}

		n.mu.Lock()
		changed := n.q != q || was.track != as.track
		n.plays, n.q = as, q
		watchers := n.watchers
		n.mu.Unlock()
		if changed {
			for _, fn := range watchers {
				(*fn)()
			}
		}

		n.mu.Lock()
		again = n.again
		n.finding = again
		n.mu.Unlock()
	}
}

// qualityNow is the quality of t, which plays from src as as tells. It reads
// no file: the engine opened it, and told what it holds.
func (a *App) qualityNow(t media.Track, src *player.Source, as playsAs) AudioQuality {
	if as.device != "" {
		return AudioQuality{Device: as.device}
	}
	info, err := a.trackInfo(context.Background(), t, src, sizedTrackFile)
	if err != nil {
		return AudioQuality{}
	}
	if info.Engine == nil {
		// A station, of which Track info tells no more than where it is.
		info.engine(a, src)
	}
	if info.Plays == PlaysEngine && (info.Engine == nil || !info.Engine.Ready) {
		return AudioQuality{}
	}
	if f := info.File; f != nil {
		f.Format = info.Engine.Format
	}
	return QualityOf(info)
}

// sizedTrackFile is readTrackFile without reading the file: its size alone.
func sizedTrackFile(kind FileKind, path string, _ bool) *TrackFile {
	tf := &TrackFile{Kind: kind, Path: path}
	if fi, err := os.Stat(path); err == nil {
		tf.Size = fi.Size()
	}
	return tf
}

// NowQuality is the quality of what plays, and the ID of its track: the
// zero AudioQuality while it loads, or nothing plays. A view may read it in
// each frame.
func (p *Player) NowQuality() (AudioQuality, string) {
	n := &p.a.nowQuality
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.q, n.plays.track
}

// NowPlays is the part of TrackInfo that tells how the engine plays what
// plays, and on what output: no Engine while it opens it, or while Spotify's
// player, a cast device or nothing plays. It reads no file, so that a view may
// follow it.
func (p *Player) NowPlays() TrackInfo {
	info := TrackInfo{Plays: PlaysEngine, Playing: true}
	pl := p.a.goPlayer.Load()
	if pl == nil {
		return info
	}
	if as, _, src := p.a.playsNow(pl); as.ready {
		info.engine(p.a, src)
	}
	return info
}

// WatchQuality has fn told, from any goroutine, when the quality of what
// plays changes, until cancel: a call under way as cancel returns may still
// come. fn must return quickly.
func (p *Player) WatchQuality(fn func()) (cancel func()) {
	n, f := &p.a.nowQuality, &fn
	n.mu.Lock()
	n.watchers = append(slices.Clone(n.watchers), f)
	n.mu.Unlock()
	return func() {
		n.mu.Lock()
		n.watchers = slices.DeleteFunc(slices.Clone(n.watchers), func(g *func()) bool { return g == f })
		n.mu.Unlock()
	}
}
