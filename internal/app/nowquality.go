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
	// plays is what q is the quality of, and next what the player told
	// last, which find looks at beside it, one at a time.
	plays, next playsAs
	q           AudioQuality
	finding     bool
	watchers    []*func()
}

// playsAs is all the quality of what plays hangs on: another one is worked
// out once it changes.
type playsAs struct {
	track, uid string
	mode       player.Mode
	// url is the audio the engine plays, once ready: it opened it.
	url        string
	ready      bool
	device     string
	output     audio.Played
	outputRate int
}

// followQuality keeps the quality of what p plays, from now on.
func (a *App) followQuality(p *player.Player) {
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
	if src.Mode != player.ModeStream {
		return as, cur.Track, src
	}
	if d, ok := (&Player{a}).CastingTo(); ok {
		as.device = d.Name
		return as, cur.Track, src
	}
	l, ok := engineLoaded(a)
	if !ok || !l.Ready || l.URL == "" || l.URL != src.URL && l.URL != src.SurroundURL {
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
	if as == n.next {
		return
	}
	n.next = as
	if !n.finding {
		n.finding = true
		go a.findQuality(p)
	}
}

// findQuality works out the quality of what plays until nothing changed
// meanwhile, and tells who watches it of each.
func (a *App) findQuality(p *player.Player) {
	n := &a.nowQuality
	for {
		as, t, src := a.playsNow(p)
		var q AudioQuality
		if src != nil {
			q = a.qualityNow(t, src, as)
		}
		n.mu.Lock()
		if q.Bitrate == 0 && as.ready && n.plays.uid == as.uid && n.plays.url == as.url {
			// The stream it was found of may be forgotten since.
			q.Bitrate, q.Average = n.q.Bitrate, n.q.Average
		}
		changed := n.q != q || n.plays.track != as.track
		n.plays, n.q = as, q
		again := n.next != as
		n.finding = again
		watchers := n.watchers
		n.mu.Unlock()
		if changed {
			for _, fn := range watchers {
				(*fn)()
			}
		}
		if !again {
			return
		}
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
	q := QualityOf(info)
	if t.Source == media.SourceRadio {
		q.From = FromRadio
	}
	return q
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

// WatchQuality has fn told, from any goroutine, when the quality of what
// plays changes, until cancel. fn must return quickly.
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
