package app

// Playing the tracks of the user's music server (#641) in MixMusic's own
// engine: from the offline cache when it holds them, else from the server,
// the file as it keeps it or a transcode as the settings ask, which joins
// the cache once it came whole. Its address carries no sign-in: the engine
// opens it here, by the track's ID (openSourced).

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/sources"
	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/internal/stream"
	"github.com/fzn0x/mixmusic/locales"
)

// sourcedPath is the start of the path of the audio of a track of a
// source reached by its API, which the engine opens: /src/<source>/<id>,
// the source's own ID of the track in base64.
const sourcedPath = "/src/"

// sourcedURL is the address of the audio of the track of source whose own
// ID is native.
func sourcedURL(source media.Source, native string) string {
	return schemeURL(streamScheme) + strings.TrimPrefix(sourcedPath, "/") + string(source) + "/" +
		base64.RawURLEncoding.EncodeToString([]byte(native))
}

// sourcedOf reads the source and the own ID of a track of the path of
// sourcedURL.
func sourcedOf(path string) (media.Source, string, bool) {
	rest, ok := strings.CutPrefix(path, sourcedPath)
	if !ok {
		return "", "", false
	}
	source, enc, ok := strings.Cut(rest, "/")
	native, err := base64.RawURLEncoding.DecodeString(enc)
	if !ok || err != nil || len(native) == 0 || !apiSource(media.Source(source)) {
		return "", "", false
	}
	return media.Source(source), string(native), true
}

// serverQuality is the quality the settings stream the server's tracks at,
// over the connection there is.
func (a *App) serverQuality() sources.Quality {
	if a.settings == nil {
		return sources.Original
	}
	return a.serverQualityOf(a.settings.Get())
}

// serverQualityOf is serverQuality under the settings set.
func (a *App) serverQualityOf(set settings.Settings) sources.Quality {
	return sources.Quality(set.ServerQualityIn(a.metered.Load()))
}

// serverAnyCopy reports whether a copy the offline cache keeps of a track of
// c's server plays at any quality: while the server doesn't answer, and as
// meteredCopies tells.
func (a *App) serverAnyCopy(c *serverConn) bool {
	return a.offline() || c.isDown() || a.settings != nil && a.meteredCopies(a.settings.Get())
}

// meteredCopies reports whether a copy of any quality spares the metered
// connection there is, once a quality was chosen for it in the settings set
// (#1620).
func (a *App) meteredCopies(set settings.Settings) bool {
	return a.metered.Load() && set.ServerQualityOnMetered != 0
}

// serverCacheKey is the name the offline cache keeps the audio of the
// track native of c's server by, at quality q.
func serverCacheKey(c *serverConn, native string, q sources.Quality) string {
	return stream.TrackKey("srv", c.creds.identity()+"\x00"+native+"\x00"+strconv.Itoa(int(q)))
}

// serverQualities are the qualities the cache may keep a track of a server at,
// the best first.
var serverQualities = []sources.Quality{sources.Original, sources.High, sources.Medium, sources.Low}

// serverCached returns the file the offline cache holds of the track
// native, and its key there: of quality q, or, when any is, of another, as one
// played while the settings asked for it.
func (a *App) serverCached(c *serverConn, native string, q sources.Quality, any bool) (path, key string, ok bool) {
	if a.cache == nil {
		return "", "", false
	}
	key = serverCacheKey(c, native, q)
	if path, _, ok = a.cache.Find(key); ok || !any {
		return path, key, ok
	}
	for _, other := range serverQualities {
		key = serverCacheKey(c, native, other)
		if path, _, ok = a.cache.Find(key); ok {
			return path, key, true
		}
	}
	return "", "", false
}

// sourcedOffline reports whether a track of a source reached by its API
// plays without it: the offline cache holds it.
func (a *App) sourcedOffline(t media.Track) bool {
	if t.Source.FromPlugin() {
		return a.pluginOffline(t)
	}
	c := a.serverConnection()
	_, native, err := media.ParseID(t.ID)
	if t.Source != media.SourceServer || c == nil || err != nil {
		return false
	}
	_, _, ok := a.serverCached(c, native, a.serverQuality(), true)
	return ok
}

// serverDown reports whether the server didn't answer lately.
func (c *serverConn) isDown() bool {
	at := c.down.Load()
	return at != 0 && time.Since(time.Unix(0, at)) < serverDownFor
}

// serverDownFor is how long a server that didn't answer is taken as down:
// its tracks play from the offline cache meanwhile, of any quality.
const serverDownFor = time.Minute

// prepareSourced finds how a track of a source reached by its API plays:
// from the offline cache, or from the source. Of a source that doesn't
// answer, or that the user signed out of, it fails with a
// player.SourceDown, so that the queue passes over its other tracks the
// cache doesn't hold; while the network is gone, with player.ErrOffline.
func (a *App) prepareSourced(ctx context.Context, track media.Track) (PlaybackSource, error) {
	if track.Source.FromPlugin() {
		return a.preparePluginTrack(ctx, track)
	}
	_, native, err := media.ParseID(track.ID)
	if err != nil {
		return PlaybackSource{}, err
	}
	down := func(t media.Track) bool { return t.Source == track.Source && !a.sourcedOffline(t) }
	c := a.serverConnection()
	if c == nil {
		return PlaybackSource{}, &player.SourceDown{Message: locales.ServerSignedOut(), Down: down, Err: errSourceSignedOut}
	}
	q := a.serverQuality()
	src := PlaybackSource{Mode: PlaybackStream, URL: sourcedURL(track.Source, native), Track: track}
	if _, _, ok := a.serverCached(c, native, q, a.serverAnyCopy(c)); ok {
		src.Cached = true
		return src, nil
	}
	if a.offline() {
		return PlaybackSource{}, player.ErrOffline
	}
	s, err := c.src.Stream(ctx, native, q)
	if err != nil {
		if unreachable(err) && ctx.Err() == nil {
			c.down.Store(time.Now().UnixNano())
			return PlaybackSource{}, &player.SourceDown{Message: locales.ServerUnreachable(), Down: down, Err: err}
		}
		return PlaybackSource{}, a.sourceErr(track.Source, err)
	}
	c.down.Store(0)
	c.keepStream(serverStreamKey(native, q), s)
	return src, nil
}

// serverStreamKey is what a connection keeps the stream of the track native at
// quality q by.
func serverStreamKey(native string, q sources.Quality) string {
	return native + "\x00" + strconv.Itoa(int(q))
}

// openSourced opens, for the engine, the audio of the track native of
// source: the offline cache's copy, else the stream prepareSourced found,
// or one found now, which joins the cache once it came whole.
func (a *App) openSourced(ctx context.Context, source media.Source, native string, interrupted func() bool) (audio.Source, error) {
	if source.FromPlugin() {
		return a.openPluginTrack(ctx, source, native, interrupted)
	}
	c := a.serverConnection()
	if source != media.SourceServer || c == nil {
		return nil, a.signedOutOf(source)
	}
	q := a.serverQuality()
	if path, _, ok := a.serverCached(c, native, q, a.serverAnyCopy(c)); ok {
		if f, err := store.OpenShared(path); err == nil {
			now := time.Now()
			os.Chtimes(path, now, now) // played again: the last to go
			c.opens(native, openedAs{quality: q, copy: path})
			return newFileSource(f), nil
		}
	}
	s, ok := c.stream(serverStreamKey(native, q))
	if !ok {
		var err error
		if s, err = c.src.Stream(ctx, native, q); err != nil {
			return nil, a.sourceErr(source, err)
		}
		c.keepStream(serverStreamKey(native, q), s)
	}
	_, client := a.serverClients()
	key := serverCacheKey(c, native, q)
	r, err := sources.Open(ctx, client, s, sources.Options{
		Interrupted: interrupted,
		Keep: func(data []byte, mime string) {
			if a.cache != nil && mime != "" {
				a.cache.Put(key, mime, data)
			}
		},
	})
	if err != nil {
		var se *sources.StatusError
		if errors.As(err, &se) && (se.Status == http.StatusUnauthorized || se.Status == http.StatusForbidden) && c.creds.Kind != ServerPlex {
			name := c.creds.Name
			return nil, wordedLater(fmt.Sprintf("%s refused the user name or the password", name),
				func() string { return locales.ServerErrorPassword(name) }, err)
		}
		return nil, a.sourceErr(source, err)
	}
	c.opens(native, openedAs{quality: q})
	return r, nil
}

// TrackServer is what Track info tells of a track of the user's music
// server: the server, and the stream found last, if any.
type TrackServer struct {
	// Name names the server, as "Navidrome", and Host is its host.
	Name, Host string
	// Found is set once a stream of the track was found, of which the
	// rest tells: whether it is the file as the server keeps it or a
	// transcode, its kind, as an extension, its bitrate in kbit/s and
	// sample rate in Hz, 0 when unknown.
	Found      bool
	Original   bool
	Format     string
	Bitrate    int
	SampleRate int
}

// sourcedTrackInfo is Track info of a track of the user's music server: the
// server, the stream found last of it, and the offline cache's copy,
// which plays it, if any: of what plays, as the engine opened it, over
// another connection than the one there is maybe.
func (a *App) sourcedTrackInfo(t media.Track, now *player.Source, info TrackInfo, read fileReader) TrackInfo {
	c := a.serverConnection()
	_, native, err := media.ParseID(t.ID)
	if c == nil || err != nil {
		return info
	}
	q := a.serverQuality()
	path, _, cached := a.serverCached(c, native, q, a.serverAnyCopy(c))
	var other *sources.Stream
	if o, ok := c.openedAs(native); ok && now != nil {
		q, path, cached, other = o.quality, o.copy, o.copy != "", o.stream
	}
	info.Server = &TrackServer{Name: c.creds.Name, Host: c.creds.host()}
	s, ok := c.stream(serverStreamKey(native, q))
	if other != nil {
		s, ok = *other, true
	}
	if ok {
		info.Server.Found, info.Server.Original, info.Server.Format = true, s.Original, s.Format
		info.Server.Bitrate, info.Server.SampleRate = s.Bitrate, s.SampleRate
	}
	if cached {
		info.File = read(FileCache, path, false)
	}
	info.engine(a, now)
	return info
}
