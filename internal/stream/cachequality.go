package stream

import (
	"context"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/mp4"
	"github.com/fzn0x/mixmusic/webm"
)

// The quality of what the cache keeps (#1606): the name of a video's audio
// tells the quality it was found in, after its audio key, as
// "dQw4w9WgXcQ.normal.webm", and that of a file kept before tells none: its
// bitrate does. A copy of a lower quality than the settings now ask for plays
// on until the better audio comes, whose file takes its place, and so does one
// in Opus while they ask for AAC (#1622). The key stays the same, so that
// whoever asks the cache for a track finds it at any quality.

// rank orders the qualities, the unknown one lowest.
func (q Quality) rank() int {
	switch q {
	case QualitySaver:
		return 1
	case QualityNormal:
		return 2
	case QualityBest:
		return 3
	}
	return 0
}

// SetFormat has the cache put copies in the format f before the others: in AAC
// before those in Opus. In FormatAuto a copy's quality alone tells.
func (c *Cache) SetFormat(f Format) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.format = f
}

// standing orders what the cache may hold of a key, in quality q and of the
// type mime, by which of two copies it keeps: 0 for an unknown quality.
func (c *Cache) standing(q Quality, mime string) int {
	c.mu.Lock()
	f := c.format
	c.mu.Unlock()
	n := q.rank()
	if n > 0 && f == FormatAAC && IsAAC(mime) {
		n += QualityBest.rank()
	}
	return n
}

// standingOf is the standing of the copy the cache holds of key, 0 for none.
func (c *Cache) standingOf(key string) int { return c.standing(c.held(key)) }

// IsAAC reports whether mime, the type of YouTube's stereo audio, is of AAC,
// which it serves in MP4.
func IsAAC(mime string) bool { return strings.HasPrefix(mime, "audio/mp4") }

// SetFormat changes the format of the streams found from now on, and of the
// copies the cache keeps before others.
func (p *Proxy) SetFormat(f Format) {
	p.Resolver.SetFormat(f)
	if p.Cache != nil {
		p.Cache.SetFormat(p.Resolver.Format())
	}
}

// found is the quality of s, a stereo stream asked for in the quality q: the
// best is what YouTube gives an account, and what it gives everyone is Normal.
// It is what the stream was asked for in, rather than its bitrate, so that the
// best YouTube has of a track, however low, isn't asked for again.
func (q Quality) found(s Stream) Stream {
	s.Quality = q
	if q == QualityBest && !s.AsAccount {
		s.Quality = QualityNormal
	}
	return s
}

const (
	// normalFrom and bestFrom are the bitrates, in kbit/s, from which a file
	// that doesn't tell its quality is of QualityNormal, and of QualityBest:
	// YouTube's are of about 50, 130 and 256.
	normalFrom = 96
	bestFrom   = 200
)

// keptQualities are the qualities a name tells, the best first, and
// keptMedia the types of the files that tell one: YouTube's.
var (
	keptQualities = []Quality{QualityBest, QualityNormal, QualitySaver}
	keptMedia     = []string{"audio/webm", "audio/mp4"}
)

// cutQuality cuts the quality a name's stem tells off it: "" when it tells
// none. No audio track's ID, nor what else follows a key, reads as one.
func cutQuality(stem string) (key string, q Quality) {
	for _, q := range keptQualities {
		if key, ok := strings.CutSuffix(stem, "."+string(q)); ok && ValidKey(key) {
			return key, q
		}
	}
	return stem, ""
}

// keptAs is a file the cache may keep the audio of a key in.
type keptAs struct {
	name, mime string
	quality    Quality // "" when the name tells none
}

// namesOf lists the files the cache may keep the audio of key in, the best
// first. One whose name tells no quality is older than those that do, and
// comes before data saver's, which never takes the place of another.
func namesOf(key string) []keptAs {
	var names []keptAs
	in := func(q Quality) {
		if !ValidKey(key) {
			return
		}
		for _, mime := range keptMedia {
			names = append(names, keptAs{key + "." + string(q) + extensions[mime], mime, q})
		}
	}
	in(QualityBest)
	in(QualityNormal)
	for mime, ext := range extensions {
		names = append(names, keptAs{key + ext, mime, ""})
	}
	in(QualitySaver)
	return names
}

// QualityOf returns the quality of the copy the cache holds of a video's
// stereo audio, by its key: as its name tells, or its bitrate. It is "" for one
// that tells neither, and for none.
func (c *Cache) QualityOf(key string) Quality {
	q, _ := c.held(key)
	return q
}

// held returns the quality of the copy the cache holds of key, as QualityOf
// does, and its type: "" for none.
func (c *Cache) held(key string) (q Quality, mime string) {
	path, mime, ok := c.find(key)
	if !ok {
		return "", ""
	}
	if _, q := cutQuality(strings.TrimSuffix(filepath.Base(path), extensions[mime])); q != "" {
		return q, mime
	}
	return c.measured(path, mime), mime
}

// measured is the quality the bitrate of the file at path tells, of the type
// mime, or "".
func (c *Cache) measured(path, mime string) Quality {
	f, err := store.OpenShared(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	forget := c.keepOpen(f)
	if forget == nil {
		return ""
	}
	defer forget()
	st, err := f.Stat()
	if err != nil {
		return ""
	}
	length := lengthOf(f, mime)
	if length <= 0 {
		return ""
	}
	switch kbit := float64(st.Size()) * 8 / 1000 / length.Seconds(); {
	case kbit < normalFrom:
		return QualitySaver
	case kbit < bestFrom:
		return QualityNormal
	}
	return QualityBest
}

// lengthOf is how long the audio of f lasts, as its header tells, or 0.
func lengthOf(f io.ReadSeeker, mime string) time.Duration {
	switch mime {
	case "audio/webm":
		if r, err := webm.NewReader(f); err == nil {
			return r.Duration()
		}
	case "audio/mp4":
		if r, err := mp4.NewReader(f); err == nil {
			return r.Duration()
		}
	}
	return 0
}

// searched lists the files the cache may keep the audio of key in, in the
// order find looks for them: namesOf's, but those in AAC first while it is
// asked for, as standing has them. More than one is there when the copy
// before couldn't go, open as it was on Windows.
func (c *Cache) searched(key string) []keptAs {
	names := namesOf(key)
	c.mu.Lock()
	aac := c.format == FormatAAC
	c.mu.Unlock()
	if aac {
		slices.SortStableFunc(names, func(a, b keptAs) int {
			switch {
			case IsAAC(a.mime) == IsAAC(b.mime):
				return 0
			case IsAAC(a.mime):
				return -1
			}
			return 1
		})
	}
	return names
}

// Gains reports whether audio of the quality q and the type mime is worth
// keeping for key: the cache holds none of it, or a copy known to be of a lower
// quality, or in Opus while AAC is asked for and mime is of AAC.
func (c *Cache) Gains(key string, q Quality, mime string) bool {
	if !c.Has(key) {
		return true
	}
	held := c.standingOf(key)
	return held > 0 && held < c.standing(q, mime)
}

// GainsAtOnce reports whether what YouTube gives everyone, as the resolver asks
// for it, gains over the cache's copy of key (Gains).
func (p *Proxy) GainsAtOnce(key string) bool {
	mime := "audio/webm"
	if p.Resolver.Format() == FormatAAC {
		mime = "audio/mp4"
	}
	return p.Cache.Gains(key, QualityNormal, mime)
}

// Low reports whether the cache's copy of a video's stereo audio, by its key,
// is of a lower quality than YouTube would be asked for now, or in Opus while
// AAC is asked for: false for none, and for one in Opus of a video the resolver
// found no AAC of.
func (p *Proxy) Low(key string) bool {
	if p.Cache == nil {
		return false
	}
	asked := p.Resolver.Quality()
	if asked == QualitySaver {
		return false
	}
	held, mime := p.Cache.held(key)
	if held != "" && !IsAAC(mime) && p.Resolver.Format() == FormatAAC {
		if s, ok := p.Resolver.Known(key); !ok || IsAAC(s.MimeType) {
			return true
		}
	}
	switch held {
	case QualitySaver:
		return true
	case QualityNormal:
		// Only an account may have better.
		return asked == QualityBest && p.Resolver.asksAsAccount(key, asked)
	}
	return false
}

// WantsBest reports whether the user is to have better audio of a video, by its
// audio key, than YouTube gives everyone, as their account may: also while
// YouTube refused that account the video, which isn't asked for again soon.
func (r *Resolver) WantsBest(key string) bool {
	if r.Quality() != QualityBest {
		return false
	}
	cookies, why := r.accountSession(key, QualityBest, asking{})
	return cookies != nil || why == accountMarked
}

// copyAfter is how long the better stream of a song has to start coming, once
// YouTube serves it, before the cache's copy plays. Tests replace it.
var copyAfter = 4 * time.Second

// errCopyChosen and errLate are why the better stream of a song that was to
// start with it is given up for the copy.
var (
	errCopyChosen = errors.New("the copy was chosen since")
	errLate       = errors.New("it didn't start in time")
)

// betterChosen is that a song plays from the better stream, until undo is
// called, which ends ctx.
type betterChosen struct {
	ctx  context.Context
	undo context.CancelFunc
}

// PlayBetter has the audio of key play from the better stream the resolver
// holds of it, in place of the cache's copy, when on is set, or from the copy:
// as whoever readies the song chose, for its requests to go by. A song that
// waits for the better stream to start takes the copy once that is chosen.
func (p *Proxy) PlayBetter(key string, on bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	chosen, was := p.better[key]
	switch {
	case !on && was:
		chosen.undo()
		delete(p.better, key)
	case on && !was:
		if p.better == nil {
			p.better = map[string]betterChosen{}
		}
		ctx, undo := context.WithCancel(context.Background())
		p.better[key] = betterChosen{ctx, undo}
	}
}

// tryBetter returns the context in which a request of ctx asks for the better
// stream of key: it ends once the copy is chosen, or copyAfter after YouTube
// was to serve that stream. came has neither end it any more, and tells whether
// one did already. done lets go of it.
func (p *Proxy) tryBetter(ctx context.Context, key string) (try context.Context, came func() bool, done func()) {
	p.mu.Lock()
	chosen, ok := p.better[key]
	p.mu.Unlock()
	try, end := context.WithCancelCause(ctx)
	if !ok {
		end(errCopyChosen)
		return try, func() bool { return false }, func() {}
	}
	s, _ := p.Resolver.Known(key)
	late := time.AfterFunc(copyAfter+max(0, time.Until(s.Available)), func() { end(errLate) })
	stay := context.AfterFunc(chosen.ctx, func() { end(errCopyChosen) })
	came = func() bool { return late.Stop() && stay() }
	return try, came, func() { late.Stop(); stay(); end(nil) }
}

// Beats reports whether s, a stream found of the audio of key, may play in
// place of the cache's copy: of the same audio track, and a better quality, or
// in AAC where that is asked for and the copy isn't.
func (p *Proxy) Beats(key string, s Stream) bool {
	video, _ := SplitKey(key)
	return p.Cache != nil && !s.Live && AudioKey(video, s.Track) == key && p.Cache.Gains(key, s.Quality, s.MimeType)
}

// outdone reports whether the audio of key plays from the better stream the
// resolver holds in place of the cache's copy, as PlayBetter chose, and still
// may (Upgrades).
func (p *Proxy) outdone(key string) bool {
	p.mu.Lock()
	_, chosen := p.better[key]
	p.mu.Unlock()
	if !chosen || !p.upgrades() || !p.Cache.Has(key) {
		return false
	}
	s, ok := p.Resolver.Known(key)
	return ok && p.Beats(key, s)
}

func (p *Proxy) upgrades() bool { return p.Upgrades != nil && p.Upgrades() }

// Playing reports whether audio of the proxy's path path is open, as of a song
// that plays, or is about to.
func (p *Proxy) Playing(path string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.sources[path] != nil
}

// Copy returns the file of the cache that the stereo audio of a video plays
// from: false when the cache holds none, or a better stream plays in its place,
// as the one open tells, or else as ServeHTTP would choose.
func (p *Proxy) Copy(key string) (path string, ok bool) {
	if p.Cache == nil {
		return "", false
	}
	path, mime, ok := p.Cache.Find(key)
	if !ok {
		return "", false
	}
	p.mu.Lock()
	s := p.sources[Path(key)]
	p.mu.Unlock()
	if s != nil {
		s.mu.Lock()
		from := s.stream
		_, here := s.startedHere()
		s.mu.Unlock()
		switch {
		case here:
			return path, true
		case from != nil:
			// The copy of what plays, once that came whole.
			return path, IsAAC(mime) == IsAAC(from.MimeType) && !p.Cache.Gains(key, from.Quality, from.MimeType)
		}
	}
	return path, !p.outdone(key)
}

// serveCopy answers r with the cache's copy of key, if it holds one that is
// the file src started with, if it did.
func (p *Proxy) serveCopy(src client, w http.ResponseWriter, r *http.Request, key string) bool {
	return p.Cache != nil && src.fromHere(func() bool { return p.Cache.Serve(w, r, key) })
}
