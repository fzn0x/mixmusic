package app

// A song the offline cache keeps at a lower quality than the settings now ask
// for (#1606), as one kept at data saver before Streaming quality was raised:
// it plays in the better quality when YouTube gives that in time, and the better
// audio then takes the place of the copy. Which of the two plays is chosen once,
// as the song is readied (Player.better), and the proxy goes by it. A song asked
// to play now starts at once, from the copy when that is as good as what YouTube
// gives at once: its better audio is fetched once it was heard and plays no
// more (songPlays), so that no file changes under a song. Offline, over a metered
// connection and on a cast device, which is told a song's type ahead, the copy
// plays. A lower quality chosen since leaves the cache as it is. A copy in Opus
// counts as lower while the settings ask for AAC (#1622).

import (
	"context"
	"slices"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/stream"
)

// heardAfter is how much of a song plays before it counts as heard: one skipped
// before, or that waits paused, fetches nothing.
const heardAfter = 10 * time.Second

// maxHeardLow is how many songs heard from a lower copy wait at most for their
// better audio.
const maxHeardLow = 20

// heardStep is the most a song's position moves on between two reports of what
// plays, which come each second: further, the user sought.
const heardStep = 4 * time.Second

// startedLow is the song asked to play last, when the cache holds a lower copy
// of it: how much of it was heard, and its position then.
type startedLow struct {
	song      toFetch
	heard, at time.Duration
}

// askedFor is what tells the quality streams are asked for in, and their format.
type askedFor struct {
	quality   stream.Quality
	format    stream.Format
	asAccount bool
	metered   bool
}

// playsBetter reports whether a better stream may play in place of a copy of
// the cache's, and take its place there (stream.Proxy.Upgrades).
func (a *App) playsBetter() bool {
	return !a.metered.Load() && !a.offline() && !a.cast.remote.Load()
}

// lowCopy reports whether the audio of key plays from a copy of the cache's of
// a lower quality than the settings ask for: a download plays before it.
func (a *App) lowCopy(key string) bool {
	return !a.downloads.Snapshot().HasVideo(key) && a.proxy.Low(key)
}

// mayReplace reports whether the cache's copy of key may give its place to a
// better one now: not while it plays, or is about to.
func (a *App) mayReplace(key string) bool {
	return a.playsBetter() && !a.proxy.Playing(stream.Path(key))
}

// better chooses whether the audio of key, for track, plays from the cache's
// copy, which is of a lower quality (lowCopy), or from the better stream it
// returns, found by until: signedOut as resolveFirst tells. A song asked to play
// now waits for no stream when only the user's account may have a better one, as
// the copy is what it would start with, nor for YouTube to serve the one found.
// One that comes after itself, as the queue may hold it twice, plays from the
// copy again when that plays now.
func (p *Player) better(ctx context.Context, until time.Time, track media.Track, key string) (s stream.Stream, signedOut, ok bool) {
	a := p.a
	now, low := player.PlaysNow(ctx), a.playsBetter() && a.lowCopy(key)
	if now {
		a.starts(track, key, low)
	}
	defer func() { a.proxy.PlayBetter(key, ok && !signedOut) }()
	if !low {
		return stream.Stream{}, false, false
	}
	if !now && a.proxy.Playing(stream.Path(key)) {
		if _, copied := a.proxy.Copy(key); copied {
			return stream.Stream{}, false, false
		}
	}
	if now && !a.proxy.GainsAtOnce(key) {
		s, ok = a.resolver.Known(key)
	} else {
		ask, cancel := context.WithDeadline(ctx, until)
		defer cancel()
		var err error
		if now {
			s, signedOut, err = a.resolveFirst(ask, key)
		} else {
			s, err = a.resolveStream(ask, key)
		}
		ok = err == nil
	}
	ok = ok && a.proxy.Beats(key, s) && !(now && time.Now().Before(s.Available))
	return s, signedOut, ok
}

// starts takes in that track, asked to play now, starts from the audio of key,
// low when the cache holds a lower copy of it: unless another one was asked for
// since, as this one's recording was searched for.
func (a *App) starts(track media.Track, key string, low bool) {
	a.mu.Lock()
	plays := a.nowPlaying.Track
	a.mu.Unlock()
	if plays != nil && plays.ID != track.ID {
		return
	}
	f := &a.keptOffline.ahead
	f.mu.Lock()
	defer f.mu.Unlock()
	f.started = nil
	if low {
		f.started = &startedLow{song: toFetch{track, key}}
	}
}

// songPlays takes in what plays. The better audio of a song that plays without
// it, from the lower copy or the stream found signed out, is to be fetched into
// the cache once heardAfter of it was heard, and it plays no more (songClosed).
func (a *App) songPlays(now player.Now) {
	song, ok := a.heardStarted(now)
	if !ok || !a.lowCopy(song.key) {
		return
	}
	if _, copied := a.proxy.Copy(song.key); !copied {
		return // the better stream plays
	}
	f := &a.keptOffline.ahead
	f.mu.Lock()
	defer f.mu.Unlock()
	if slices.ContainsFunc(f.heard, func(h toFetch) bool { return h.key == song.key }) {
		return
	}
	if len(f.heard) >= maxHeardLow {
		f.heard = f.heard[1:]
	}
	f.heard = append(f.heard, song)
}

// heardStarted adds what the song asked to play last was heard for, as now
// tells, and returns it once, when that is heardAfter.
func (a *App) heardStarted(now player.Now) (song toFetch, ok bool) {
	f := &a.keptOffline.ahead
	f.mu.Lock()
	defer f.mu.Unlock()
	s := f.started
	if s == nil || !now.Playing || now.Loading || now.Track == nil || now.Track.ID != s.song.track.ID {
		return toFetch{}, false
	}
	if step := now.Position - s.at; step > 0 && step <= heardStep {
		s.heard += step
	}
	if s.at = now.Position; s.heard < heardAfter {
		return toFetch{}, false
	}
	f.started = nil
	return s.song, true
}

// songClosed has the songs heard from a lower copy looked at, as the audio of
// one closes, which their better audio waits for (stream.Proxy.Closed).
func (a *App) songClosed() {
	f := &a.keptOffline.ahead
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.heard) > 0 {
		a.lookAhead(f)
	}
}

// heldLow reports whether t plays offline from a lower copy alone, which
// fetching ahead may replace.
func (a *App) heldLow(t media.Track) bool {
	video := a.keptVideo(t)
	if !stream.ValidVideoID(video) {
		return false
	}
	key := video
	if want := a.audioLanguage(); want != "" {
		if held, ok := a.heldKey(video, want); ok {
			key = held
		}
	}
	return a.mayReplace(key) && a.lowCopy(key)
}

// followQuality has the tracks ahead looked at again once the streams are asked
// for in another quality or format, by the settings s, or over another
// connection: those the cache holds lower are fetched again. The song that plays
// goes on in what the user chose (anotherquality.go).
func (a *App) followQuality(s settings.Settings) {
	now := askedFor{a.resolver.Quality(), a.resolver.Format(), s.AudioAsAccount, a.metered.Load()}
	f := &a.keptOffline.ahead
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.asked == now {
		return
	}
	if p := a.goPlayer.Load(); p != nil && f.asked.metered == now.metered {
		p.QualityChosen()
	}
	f.asked = now
	clear(f.tried)
	a.lookAhead(f)
}

// copyOf returns the file of the cache's copy that the audio of key plays from,
// of 5.1 surround audio or not: false when a better stream plays.
func (a *App) copyOf(key string, surround bool) (path string, ok bool) {
	if surround {
		path, _, ok = a.cache.Find(key)
		return path, ok
	}
	return a.proxy.Copy(key)
}
