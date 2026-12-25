package app

// Playing the tracks of the sources of music plugins add (#918) in
// MixMusic's own engine, so that the equalizer, crossfades, Even loudness,
// the visualizer and the offline cache work as for any track: from the
// offline cache when it holds them, else from the stream the source gives,
// an https address with its headers, which joins the cache once it came
// whole. Its address carries nothing of the stream: the engine opens it
// here, by the track's ID (openPluginTrack). A track the source gives none
// of the audio of plays from its recording on YouTube Music, as a Spotify
// track does (errPlaysRecording).

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/sources"
	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/internal/stream"
)

// errPlaysRecording is what a track of a plugin's source prepares to when
// the source gives none of its audio: it plays from its recording on
// YouTube Music.
var errPlaysRecording = errors.New("the track plays from its recording")

// pluginStreamFresh is how long a stream a source gave serves the engine,
// which opens the track as it starts, a moment after Prepare found it: a
// service's addresses of audio last minutes, and the engine asks again
// past it.
const pluginStreamFresh = time.Minute

// maxFoundKept bounds the streams found the app keeps for Track info.
const maxFoundKept = 64

// pluginStreams fetches the audio of the plugins' sources, through the
// system's proxy as http.DefaultTransport does: no timeout, as a track
// takes minutes to come; the reader gives up on a stall. Redirects stay
// on https when the first request used https, and cross-origin hops drop
// Authorization and Cookie headers.
var pluginStreams = &http.Client{
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		if len(via) > 0 {
			first := via[0].URL
			if strings.EqualFold(first.Scheme, "https") && !strings.EqualFold(req.URL.Scheme, "https") {
				return errors.New("redirect to non-https address isn't allowed")
			}
			if !sameOriginURL(req.URL, first) {
				req.Header.Del("Authorization")
				req.Header.Del("Cookie")
			}
		}
		return nil
	},
}

func sameOriginURL(a, b *url.URL) bool {
	if a == nil || b == nil {
		return false
	}
	port := func(u *url.URL) string {
		if p := u.Port(); p != "" {
			return p
		}
		if strings.EqualFold(u.Scheme, "https") {
			return "443"
		}
		if strings.EqualFold(u.Scheme, "http") {
			return "80"
		}
		return ""
	}
	return strings.EqualFold(a.Scheme, b.Scheme) &&
		strings.EqualFold(a.Hostname(), b.Hostname()) &&
		port(a) == port(b)
}

// pluginTrackKey is what the streams found of the track native of source
// are kept by.
func pluginTrackKey(source media.Source, native string) string {
	return string(source) + "\x00" + native
}

// pluginCacheKey is the name the offline cache keeps the audio of the
// track native of source by.
func pluginCacheKey(source media.Source, native string) string {
	return stream.TrackKey("plg", pluginTrackKey(source, native))
}

// keep keeps what the source answered for the audio of t, whose own ID is
// native: s, or none.
func (m *musicPlugins) keep(t media.Track, native string, s sources.Stream, none bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.found == nil || len(m.found) >= maxFoundKept {
		m.found = map[string]foundStream{}
	}
	m.found[pluginTrackKey(t.Source, native)] = foundStream{stream: s, track: t, none: none, at: time.Now()}
	m.version.Add(1)
}

// lastFound returns what the source answered last for the audio of the
// track native of source.
func (m *musicPlugins) lastFound(source media.Source, native string) (foundStream, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	f, ok := m.found[pluginTrackKey(source, native)]
	return f, ok
}

// pluginCached returns the file the offline cache holds of the track
// native of source.
func (a *App) pluginCached(source media.Source, native string) (string, bool) {
	if a.cache == nil {
		return "", false
	}
	path, _, ok := a.cache.Find(pluginCacheKey(source, native))
	return path, ok
}

// playsRecording reports whether t, of a plugin's source, plays from its
// recording on YouTube Music: its source gives no audio, or none of t the
// last time it was asked, and the offline cache doesn't hold it.
func (a *App) playsRecording(t media.Track) bool {
	_, native, err := media.ParseID(t.ID)
	if !t.Source.FromPlugin() || err != nil {
		return false
	}
	if _, ok := a.pluginCached(t.Source, native); ok {
		return false
	}
	if s, ok := a.musicPlugins.get(t.Source); ok && s.Stream == nil {
		return true
	}
	f, ok := a.musicPlugins.lastFound(t.Source, native)
	return ok && f.none
}

// pluginNoCache reports whether the stream found last for the track native
// of source forbids keeping its audio in the offline cache.
func (a *App) pluginNoCache(source media.Source, native string) bool {
	f, ok := a.musicPlugins.lastFound(source, native)
	return ok && !f.none && f.stream.NoCache
}

// evictPluginCache removes any cached audio and offline-tracks record for the
// track native of source.
func (a *App) evictPluginCache(source media.Source, native string) {
	key := pluginCacheKey(source, native)
	if a.cache != nil {
		a.cache.Remove(key)
	}
	a.deleteRecord(key)
}

// pluginOffline reports whether t, of a plugin's source, plays without the
// network from the offline cache.
func (a *App) pluginOffline(t media.Track) bool {
	_, native, err := media.ParseID(t.ID)
	if err != nil || a.pluginNoCache(t.Source, native) {
		return false
	}
	_, ok := a.pluginCached(t.Source, native)
	return ok
}

// preparePluginTrack finds how a track of a plugin's source plays: from the
// offline cache, else from the stream the source gives; errPlaysRecording
// when it gives none, for the track to play from its recording. While its
// plugin is off, it fails with a player.SourceDown, so that the queue
// passes over the source's other tracks the cache doesn't hold; while the
// network is gone, with player.ErrOffline.
func (a *App) preparePluginTrack(ctx context.Context, track media.Track) (PlaybackSource, error) {
	_, native, err := media.ParseID(track.ID)
	if err != nil {
		return PlaybackSource{}, err
	}
	src := PlaybackSource{Mode: PlaybackStream, URL: sourcedURL(track.Source, native), Track: track}
	if !a.pluginNoCache(track.Source, native) {
		if _, ok := a.pluginCached(track.Source, native); ok {
			src.Cached = true
			return src, nil
		}
	}
	s, ok := a.musicPlugins.get(track.Source)
	if !ok {
		off := a.pluginSourceOff(track.Source)
		down := func(t media.Track) bool { return t.Source == track.Source && !a.pluginOffline(t) }
		return PlaybackSource{}, &player.SourceDown{Message: ErrorWords(off), Down: down, Err: off}
	}
	if s.Stream == nil {
		return PlaybackSource{}, errPlaysRecording
	}
	if a.offline() {
		return PlaybackSource{}, player.ErrOffline
	}
	st, err := within(ctx, pluginSourceWait, func(ctx context.Context) (sources.Stream, error) { return s.Stream(ctx, native, track) })
	switch {
	case errors.Is(err, ErrNoStream):
		a.musicPlugins.keep(track, native, sources.Stream{}, true)
		return PlaybackSource{}, errPlaysRecording
	case err != nil:
		return PlaybackSource{}, a.offlineErr(ctx, a.pluginSourceErr(track.Source, err))
	}
	a.musicPlugins.keep(track, native, st, false)
	if st.NoCache {
		src.NoCache = true
		a.evictPluginCache(track.Source, native)
	}
	return src, nil
}

// openPluginTrack opens, for the engine, the audio of the track native of
// source, a plugin's: the offline cache's copy, else the stream
// preparePluginTrack found, while it is fresh, or one the source finds
// now, which joins the cache once it came whole.
func (a *App) openPluginTrack(ctx context.Context, source media.Source, native string, interrupted func() bool) (audio.Source, error) {
	if !a.pluginNoCache(source, native) {
		if path, ok := a.pluginCached(source, native); ok {
			if f, err := store.OpenShared(path); err == nil {
				now := time.Now()
				os.Chtimes(path, now, now) // played again: the last to go
				return newFileSource(f), nil
			}
		}
	}
	f, ok := a.musicPlugins.lastFound(source, native)
	if !ok || f.none || time.Since(f.at) > pluginStreamFresh {
		s, running := a.musicPlugins.get(source)
		if !running {
			return nil, a.pluginSourceOff(source)
		}
		if s.Stream == nil {
			return nil, ErrNoStream
		}
		t := f.track
		if t.ID == "" {
			t = media.Track{ID: media.ID(source, native), Source: source}
		}
		st, err := within(ctx, pluginSourceWait, func(ctx context.Context) (sources.Stream, error) { return s.Stream(ctx, native, t) })
		if err != nil {
			return nil, a.pluginSourceErr(source, err)
		}
		a.musicPlugins.keep(t, native, st, false)
		f.stream = st
	}
	key := pluginCacheKey(source, native)
	opts := sources.Options{Interrupted: interrupted}
	if f.stream.NoCache {
		a.evictPluginCache(source, native)
	} else {
		opts.Keep = func(data []byte, mime string) {
			if a.cache != nil && mime != "" {
				a.cache.Put(key, mime, data)
			}
		}
	}
	r, err := sources.Open(ctx, pluginStreams, f.stream, opts)
	if err != nil {
		return nil, a.pluginSourceErr(source, err)
	}
	return r, nil
}

// TrackPlugin is what Track info tells of a track of a plugin's source of
// music: the source and its plugin, and the stream found last, if any.
type TrackPlugin struct {
	// Source names the source, as its plugin does, and Plugin the plugin.
	Source, Plugin string
	// Found is set once a stream of the track was found, of which the rest
	// tells: its kind, as an extension, its bitrate in kbit/s and its
	// sample rate in Hz, as the source tells them, 0 when it doesn't.
	Found      bool
	Format     string
	Bitrate    int
	SampleRate int
}

// pluginTrackInfo is Track info of a track of a plugin's source: the
// source, the stream found last of it, and the offline cache's copy, which
// plays it, if any. It reports false for a track that plays from its
// recording on YouTube Music, whose info the caller goes on with, info
// naming the source.
func (a *App) pluginTrackInfo(t media.Track, now *player.Source, info *TrackInfo, read fileReader) bool {
	info.Plugin = &TrackPlugin{Source: a.pluginSourceName(t.Source), Plugin: a.pluginName(t.Source)}
	_, native, err := media.ParseID(t.ID)
	if err != nil {
		return true
	}
	if a.playsRecording(t) {
		return false
	}
	if f, ok := a.musicPlugins.lastFound(t.Source, native); ok && !f.none {
		info.Plugin.Found, info.Plugin.Format = true, f.stream.Format
		info.Plugin.Bitrate, info.Plugin.SampleRate = f.stream.Bitrate, f.stream.SampleRate
	}
	if !a.pluginNoCache(t.Source, native) {
		if path, ok := a.pluginCached(t.Source, native); ok {
			info.File = read(FileCache, path, false)
		}
	}
	info.engine(a, now)
	return true
}
