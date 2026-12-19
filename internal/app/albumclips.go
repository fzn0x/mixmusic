package app

// The clips of albums plugins give (#927): an album's own short video,
// which loops muted in place of its cover in the sleeve of moving covers
// (movingcovers.go), after its song's own (songclips.go). MixMusic finds
// none itself, and asks no service of its own for one: a plugin's album
// function (internal/plugins) gets the track that plays and answers with
// the renditions of the album's clip, of which MixMusic takes one, as it
// would of a source of its own, fetches it whole and keeps it in the same
// store, by the plugin that gave it and the album, so that each source is
// asked once of an album. Nothing is asked while moving covers or plugins'
// clips are off, nor while data saver is on, the connection is metered or
// the network is gone.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"

	"github.com/fzn0x/mixmusic/internal/clips"
	"github.com/fzn0x/mixmusic/internal/media"
)

// An AlbumClipSource gives the clips of albums: a plugin's.
type AlbumClipSource interface {
	// Key names the source in the store of clips, as its plugin, the
	// plugin's version and its own ID: what it gave, and the albums it gave
	// none for, are kept under it, and another version is asked anew.
	Key() string
	// AlbumClips returns the renditions of the clip of the album q asks
	// for, or ErrNoClip when it has none, as ClipSource's Clips does.
	AlbumClips(ctx context.Context, q ClipQuery) ([]ClipRendition, error)
}

// albumSource is a source of albums' clips asked of one track: the key of
// the album's clip it gave in the store, and the way to ask it.
type albumSource struct {
	// prefix names the source in the store, "" for Options.Clips.
	prefix string
	clips  func(ctx context.Context, q ClipQuery) ([]ClipRendition, error)
}

// keyOf is the key in the store of the clip of the album named album,
// by clipKey.
func (s albumSource) keyOf(album string) string {
	if s.prefix == "" {
		return album
	}
	return "album:" + s.prefix + ":" + album
}

// albumClipSources returns the plugins' sources of albums' clips: none
// while the settings don't let plugins' clips show. Moving covers off
// isn't left out here, as the store they fill stays on disk and the
// settings keep offering it: albumSources leaves it out of what is asked.
func (a *App) albumClipSources() []AlbumClipSource {
	c := a.songClips.Load()
	if c == nil || *c == nil || !a.settings.Get().SongClips {
		return nil
	}
	return (*c).AlbumClipSources()
}

// albumSources returns the sources of albums' clips to ask, in order:
// Options.Clips, then the plugins', which aren't asked while moving
// covers are off.
func (a *App) albumSources() []albumSource {
	var out []albumSource
	if a.opts.Clips != nil {
		out = append(out, albumSource{clips: a.opts.Clips.Clips})
	}
	if !a.settings.Get().MovingCovers {
		return out
	}
	for _, src := range a.albumClipSources() {
		out = append(out, albumSource{prefix: src.Key(), clips: src.AlbumClips})
	}
	return out
}

// clipStatusError is a clip's host answering with a status that isn't 200.
type clipStatusError struct{ code int }

func (e clipStatusError) Error() string {
	return fmt.Sprintf("the moving cover's host answered HTTP %d", e.code)
}

// clipGone reports whether err says the clip will not come, however often
// it is asked: too large, or gone from its host (404, 410). Any other
// answer, as 401, 403, 408, 429 or a 5xx, may pass.
func clipGone(err error) bool {
	var st clipStatusError
	return errors.Is(err, clips.ErrTooLarge) || errors.As(err, &st) && (st.code == http.StatusNotFound || st.code == http.StatusGone)
}

// clipFlight shares one ask of a source, and the fetch it leads to, among
// the tracks of an album that come at once, as an album's songs do.
type clipFlight struct {
	mu    sync.Mutex
	calls map[string]*clipCall
	// waiting counts the callers that wait for another's answer.
	waiting int
}

type clipCall struct {
	done chan struct{}
	v    VideoSource
	err  error
}

// do runs fn once for the key at a time: a caller that comes while it
// runs waits for its answer, unless ctx ends first.
func (f *clipFlight) do(ctx context.Context, key string, fn func() (VideoSource, error)) (VideoSource, error) {
	f.mu.Lock()
	if c, ok := f.calls[key]; ok {
		f.waiting++
		f.mu.Unlock()
		defer func() {
			f.mu.Lock()
			f.waiting--
			f.mu.Unlock()
		}()
		select {
		case <-c.done:
			return c.v, c.err
		case <-ctx.Done():
			return VideoSource{}, ctx.Err()
		}
	}
	c := &clipCall{done: make(chan struct{})}
	if f.calls == nil {
		f.calls = map[string]*clipCall{}
	}
	f.calls[key] = c
	f.mu.Unlock()
	c.v, c.err = fn()
	f.mu.Lock()
	delete(f.calls, key)
	f.mu.Unlock()
	close(c.done)
	return c.v, c.err
}

// albumClip returns the clip of the album of t from the first of its
// sources that has one: the one kept, else the one it gives, fetched whole
// and kept, unless data saver is on, the connection is metered or the
// network is gone, as only kept clips play then. A kept clip that failed
// (o.Failed) goes, and its source is asked again, once, for another
// rendition: a plugin's source that has none left is kept as having none
// for the album, as one whose clip is too large or refused. ErrNoClip
// tells there is none.
func (a *App) albumClip(ctx context.Context, t media.Track, o CoverClipOptions) (VideoSource, error) {
	album := clipKey(t)
	if album == "" {
		return VideoSource{}, ErrNoClip
	}
	var errs []error
	for _, src := range a.albumSources() {
		if src.prefix != "" && t.IsEpisode() {
			// A podcast's episode has no album's clip.
			continue
		}
		key := src.keyOf(album)
		var tried []string
		if o.Failed != "" {
			// The clip that failed may have been the song's.
			if m, ok := a.clips.Match(key); ok && !m.Miss() && coverClip(m).Src == o.Failed {
				tried = append(tried, m.Source)
				a.clips.Forget(key)
			}
		}
		if m, ok := a.clips.Match(key); ok {
			if m.Miss() {
				continue
			}
			a.clips.Played(key)
			return coverClip(m), nil
		}
		if a.keptClipsOnly() {
			continue
		}
		v, err := a.clipFlight.do(ctx, key, func() (VideoSource, error) {
			if m, ok := a.clips.Match(key); ok {
				if m.Miss() {
					return VideoSource{}, ErrNoClip
				}
				return coverClip(m), nil
			}
			rs, err := src.clips(ctx, clipQuery(t))
			if err != nil {
				if errors.Is(err, ErrNoClip) {
					a.clips.Miss(key)
				}
				return VideoSource{}, err
			}
			// A rendition that is gone leaves the next to be tried, and the
			// album has none once all are.
			tried := slices.Clone(tried)
			for {
				r, ok := pickRendition(rs, o.Px, tried)
				if !ok {
					if len(tried) == 0 || src.prefix != "" {
						a.clips.Miss(key)
					}
					return VideoSource{}, ErrNoClip
				}
				m, err := a.fetchClip(ctx, key, r)
				switch {
				case err == nil:
					return coverClip(m), nil
				case src.prefix != "" && clipGone(err):
					tried = append(tried, r.URL)
				default:
					return VideoSource{}, err
				}
			}
		})
		switch {
		case errors.Is(err, ErrNoClip):
			continue
		case err != nil:
			errs = append(errs, err)
			continue
		}
		return v, nil
	}
	if len(errs) > 0 {
		return VideoSource{}, errors.Join(errs...)
	}
	return VideoSource{}, ErrNoClip
}

// BreakMovingCover tells that the clip of t's album that the page couldn't
// play, though asked twice, is src: its song's clips are forgotten, and
// the album's, when it was its clip, is kept as having none, so that no
// other song of the album asks for it, nor downloads it, again.
func (p *Player) BreakMovingCover(t media.Track, src string) {
	a := p.a
	a.forgetSongClips(t)
	album := clipKey(t)
	if album == "" {
		return
	}
	for _, s := range a.albumSources() {
		key := s.keyOf(album)
		if m, ok := a.clips.Match(key); ok && !m.Miss() && coverClip(m).Src == src {
			if s.prefix == "" {
				a.clips.Forget(key)
			} else {
				a.clips.Miss(key)
			}
		}
	}
}

// forgetAlbumClips forgets what the sources of albums' clips gave of the
// album of t, for Find the moving cover again.
func (a *App) forgetAlbumClips(t media.Track) {
	album := clipKey(t)
	if album == "" {
		return
	}
	for _, src := range a.albumSources() {
		a.clips.Forget(src.keyOf(album))
	}
}

// albumClipKeys names the sources of albums' clips asked now, for
// ClipSources.
func (a *App) albumClipKeys() []string {
	var keys []string
	for _, src := range a.albumSources() {
		if src.prefix != "" {
			keys = append(keys, "album:"+src.prefix)
		}
	}
	return keys
}
