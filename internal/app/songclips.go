package app

// The clips of songs (#635): a song's own short video, as Spotify's
// Canvas, which loops muted in place of its cover on the now playing
// page, in the sleeve and the loop of albums' moving covers
// (movingcovers.go), and before its album's. MixMusic finds none itself,
// and asks no service of its own for one: plugins give them
// (internal/plugins), at an https address or in a file of their own
// folder, while Settings › Playback lets them. A clip is kept whole in the
// store of moving covers, by its source and the song, and so is a song a
// source has none for, so that each source is asked once of a song.

import (
	"cmp"
	"context"
	"errors"
	"io"
	"strings"

	"github.com/fzn0x/mixmusic/internal/clips"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// SongClips gives the sources of songs' clips: the plugins' host, which
// comes after the app.
type SongClips interface {
	// SongClipSources returns the sources to ask, in the order they're
	// asked.
	SongClipSources() []SongClipSource
	// AlbumClipSources returns the sources of albums' clips to ask, in the
	// order they're asked (albumclips.go).
	AlbumClipSources() []AlbumClipSource
}

// A SongClipSource gives the clips of songs: a plugin's.
type SongClipSource interface {
	// Key names the source in the store of clips, as its plugin, the
	// plugin's version and its own ID: what it gave, and the songs it gave
	// none for, are kept under it, and another version is asked anew.
	Key() string
	// SongClip returns the clip of the song t, or ErrNoClip when it has
	// none.
	SongClip(ctx context.Context, t media.Track) (SongClip, error)
}

// SongClip is the clip of a song a source gives: at URL, which MixMusic
// fetches whole, or in a file of the source's own, which Open opens and
// File names.
type SongClip struct {
	URL  string
	File string
	Open func() (io.ReadCloser, error)
	// Mime is its type, video/mp4 when empty.
	Mime string
}

// SetSongClips has the songs' clips come from c: the plugins'.
func (a *App) SetSongClips(c SongClips) { a.songClips.Store(&c) }

// songClipSources returns the sources of songs' clips to ask: none while
// the settings don't let plugins' clips show.
func (a *App) songClipSources() []SongClipSource {
	c := a.songClips.Load()
	if c == nil || *c == nil || !a.settings.Get().SongClips {
		return nil
	}
	return (*c).SongClipSources()
}

// ClipSources names the sources of clips asked now, "" for none: the
// sleeve looks for the clip of what plays again once they change, as when
// a plugin that gives songs' clips starts, or stops being asked.
func (p *Player) ClipSources() string {
	var keys []string
	for _, src := range p.a.songClipSources() {
		keys = append(keys, src.Key())
	}
	keys = append(keys, p.a.albumClipKeys()...)
	return strings.Join(keys, "\n")
}

// songClip returns the clip of the song t from the first of its sources
// that has one: the one kept, else the one it gives, fetched whole or
// copied from its file, and kept, unless data saver is on, the connection
// is metered or the network is gone, as only kept clips play then. A kept
// clip that failed (o.Failed) goes, and its source is asked again, once:
// a clip it gives again is left out. ErrNoClip tells there is none.
func (a *App) songClip(ctx context.Context, t media.Track, o CoverClipOptions) (VideoSource, error) {
	sources := a.songClipSources()
	if len(sources) == 0 || t.ID == "" || t.IsEpisode() {
		return VideoSource{}, ErrNoClip
	}
	var errs []error
	for _, src := range sources {
		key := songClipKey(src, t)
		tried := ""
		if m, ok := a.clips.Match(key); ok {
			switch {
			case m.Miss():
				continue
			case o.Failed == "" || coverClip(m).Src != o.Failed:
				a.clips.Played(key)
				return songClipOf(m), nil
			}
			tried = m.Source
			a.clips.Forget(key)
		}
		if a.keptClipsOnly() {
			continue
		}
		c, err := src.SongClip(ctx, t)
		switch {
		case errors.Is(err, ErrNoClip):
			a.clips.Miss(key)
			continue
		case err != nil:
			errs = append(errs, err)
			continue
		case cmp.Or(c.URL, c.File) == tried:
			continue
		}
		m, err := a.keepSongClip(ctx, key, c)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		return songClipOf(m), nil
	}
	if len(errs) > 0 {
		return VideoSource{}, errors.Join(errs...)
	}
	return VideoSource{}, ErrNoClip
}

// keepSongClip keeps the clip c, of the song of key, in the store:
// fetched whole from its address, or copied from its file.
func (a *App) keepSongClip(ctx context.Context, key string, c SongClip) (clips.Match, error) {
	mime := cmp.Or(c.Mime, "video/mp4")
	if c.Open == nil {
		return a.fetchClip(ctx, key, ClipRendition{URL: c.URL, Mime: mime})
	}
	r, err := c.Open()
	if err != nil {
		return clips.Match{}, err
	}
	defer r.Close()
	return a.clips.Keep(key, clips.Match{Mime: mime, Source: c.File}, r)
}

// keptClipsOnly reports whether only the clips kept play: with data
// saver on, a metered connection, or no network.
func (a *App) keptClipsOnly() bool {
	return a.settings.Get().Quality == settings.QualitySaver || a.metered.Load() || a.online != nil && a.online.Offline()
}

// forgetSongClips forgets what the sources of songs' clips gave of t, for
// Find the moving cover again.
func (a *App) forgetSongClips(t media.Track) {
	for _, src := range a.songClipSources() {
		a.clips.Forget(songClipKey(src, t))
	}
}

// songClipOf is the clip of a song m keeps, for the page to loop.
func songClipOf(m clips.Match) VideoSource {
	v := coverClip(m)
	v.Song = true
	return v
}

// songClipKey names the clip of the song t that src gives in the store,
// apart from albums' keys, which hold a "|" after their artists.
func songClipKey(src SongClipSource, t media.Track) string {
	return "song:" + src.Key() + ":" + t.ID
}
