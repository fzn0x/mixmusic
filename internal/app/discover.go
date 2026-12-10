package app

// New music through ListenBrainz (#669): while Settings › Playback › Sound
// › Find new music through ListenBrainz is on and Autoplay plays is
// Balanced or Discover, autoplay and the Picked for you shelf (#593) carry
// up to 3 songs of artists like the two the user plays most, which
// MusicBrainz and ListenBrainz find (internal/discover) and YouTube
// Music's search matches. The radios the user starts, and plugins', never
// carry them. Nothing is asked while the setting is off, Autoplay plays is
// Familiar or a private session is on, and a pass runs in the background,
// so that a radio never waits for it: the songs it finds join the autoplay
// or the shelf that comes after it.

import (
	"context"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/discover"
	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/match"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// These bound the use of the services; tests shorten some.
var (
	// discoverMatches are the most recordings a pass has YouTube Music's
	// search match.
	discoverMatches = 3
	// discoverArtists are how many of the most played artists a pass
	// starts from.
	discoverArtists = 2
	// discoverEvery is how long the songs found stand before a pass runs
	// again, discoverRetry when the last found none.
	discoverEvery = time.Hour
	discoverRetry = 10 * time.Minute
	// discoverBudget bounds a pass, the matching of its recordings
	// included.
	discoverBudget = 90 * time.Second
	// discoverKept is how long the match of a recording is kept.
	discoverKept = 24 * time.Hour
)

// discoverBook holds the songs found, the matches made, and the pass that
// runs.
type discoverBook struct {
	mu      sync.Mutex
	ready   []media.Track
	ran     time.Time
	running bool
	closed  bool
	cancel  context.CancelFunc
	done    chan struct{}
	matched map[string]matchedRecording

	client *discover.Client
	// The parts below are replaced in tests: the clock, the artists the
	// user plays most, the pass of the services and the match of a
	// recording on YouTube Music.
	now     func() time.Time
	artists func() []string
	pass    func(ctx context.Context, names []string) ([]discover.Recording, error)
	find    func(ctx context.Context, t media.Track) (match.Found, error)
}

// matchedRecording is a recording's match on YouTube Music, or that there
// is none.
type matchedRecording struct {
	track media.Track
	ok    bool
	at    time.Time
}

// discoveryOn reports whether new music may be looked for: the setting is
// on, Autoplay plays leans to new artists (Balanced or Discover, not
// Familiar), YouTube Music is on, which finds the songs, and no private
// session is.
func (a *App) discoveryOn() bool {
	s := a.settings.Get().Clean()
	return s.FindNewMusic && s.AutoplayPlays != settings.AutoplayFamiliar &&
		s.YouTubeMusicOn && a.matcher != nil && !a.privateSession().On
}

// discovered returns the songs found that wait to be offered, and starts a
// pass in the background when one is due. It never waits for the services.
// Each song is offered once.
func (a *App) discovered() []media.Track {
	b := &a.discovery
	on := a.discoveryOn()
	b.mu.Lock()
	defer b.mu.Unlock()
	if !on || b.closed {
		b.ready = nil
		return nil
	}
	if b.now == nil {
		b.now = time.Now
	}
	out := b.ready
	b.ready = nil
	now := b.now()
	wait := discoverEvery
	if len(out) == 0 {
		wait = discoverRetry
	}
	if !b.running && (b.ran.IsZero() || now.Sub(b.ran) >= wait) {
		b.running, b.ran = true, now
		var ctx context.Context
		ctx, b.cancel = context.WithTimeout(context.Background(), discoverBudget)
		b.done = make(chan struct{})
		go a.discoverPass(ctx, b.done)
	}
	return out
}

// discoverPass asks the services for recordings like those of the artists
// played most, and has YouTube Music's search match up to discoverMatches
// of them.
func (a *App) discoverPass(ctx context.Context, done chan struct{}) {
	b := &a.discovery
	defer func() {
		b.mu.Lock()
		b.running = false
		b.mu.Unlock()
		close(done)
	}()
	if b.client == nil && b.pass == nil {
		b.mu.Lock()
		if b.client == nil {
			b.client = discover.New(a.userAgent())
		}
		b.mu.Unlock()
	}
	artists, pass, find := b.artists, b.pass, b.find
	if artists == nil {
		artists = a.discoveryArtists
	}
	if pass == nil {
		pass = b.client.Find
	}
	if find == nil {
		find = func(ctx context.Context, t media.Track) (match.Found, error) {
			return a.matcher.Find(ctx, t, match.FindOptions{})
		}
	}
	names := artists()
	if len(names) == 0 || !a.discoveryOn() {
		return
	}
	recs, err := pass(ctx, names)
	if err != nil && len(recs) == 0 {
		return // offline, or a service failed or holds back: stay silent
	}
	var found []media.Track
	tries := 0
	for _, r := range recs {
		if m, ok := b.recall(r.MBID); ok {
			if m.ok {
				found = append(found, m.track)
			}
			continue
		}
		if tries == discoverMatches {
			break
		}
		tries++
		want := media.Track{Title: r.Title, DurationMs: r.LengthMs}
		for _, n := range r.Artists {
			want.Artists = append(want.Artists, media.Ref{Name: n})
		}
		f, err := find(ctx, want)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Printf("mixmusic: matching a recording found through ListenBrainz: %v", err)
			continue
		}
		ok := f.Verdict == match.Sure && f.Track.Source == media.SourceYouTube
		b.remember(r.MBID, f.Track, ok)
		if ok {
			found = append(found, f.Track)
		}
	}
	b.mu.Lock()
	b.ready = found
	b.mu.Unlock()
}

func (b *discoverBook) recall(mbid string) (matchedRecording, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	m, ok := b.matched[mbid]
	if !ok || b.now().Sub(m.at) >= discoverKept {
		delete(b.matched, mbid)
		return matchedRecording{}, false
	}
	return m, true
}

func (b *discoverBook) remember(mbid string, t media.Track, ok bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.matched == nil || len(b.matched) >= 500 {
		b.matched = map[string]matchedRecording{}
	}
	b.matched[mbid] = matchedRecording{track: t, ok: ok, at: b.now()}
}

// discoveryArtists are the names of the artists the user plays most, the
// most first, at most discoverArtists: the only names that leave the
// computer, and never the play counts.
func (a *App) discoveryArtists() []string {
	var out []string
	for _, ap := range a.library.Stats(0).TopArtists {
		n := strings.TrimSpace(ap.Artist.Name)
		if n == "" || n == localfiles.UnknownArtist || strings.EqualFold(n, "various artists") {
			continue
		}
		if out = append(out, n); len(out) == discoverArtists {
			break
		}
	}
	return out
}

// stopDiscovery stops the pass under way as the app closes, and waits for
// it.
func (a *App) stopDiscovery() {
	b := &a.discovery
	b.mu.Lock()
	b.closed = true
	cancel, done := b.cancel, b.done
	b.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
}

// newSongs are the songs found that wait to be offered, kept as radios
// keep theirs (Hide explicit content, the songs disliked), without those
// of the keys in have.
func (c *Catalog) newSongs(have map[string]bool) []media.Track {
	var add []media.Track
	for _, t := range c.keptOfRadio(c.a.discovered()) {
		if k := player.SongKey(t); !have[k] {
			have[k] = true
			add = append(add, t)
		}
	}
	return add
}

// withDiscovered has the songs found carry the radio of seed, autoplay's:
// they leave out the seed's song and the radio's, and take every third
// place from the third, so that autoplay, which takes the first of a
// radio, reaches them.
func (c *Catalog) withDiscovered(seed media.Track, radio []media.Track) []media.Track {
	have := map[string]bool{player.SongKey(seed): true}
	for _, t := range radio {
		have[player.SongKey(t)] = true
	}
	add := c.newSongs(have)
	if len(add) == 0 {
		return radio
	}
	out := make([]media.Track, 0, len(radio)+len(add))
	out = append(out, radio...)
	for i, t := range add {
		at := min(2+3*i, len(out))
		out = append(out[:at], append([]media.Track{t}, out[at:]...)...)
	}
	return out
}
