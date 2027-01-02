package app

// The ends of songs, for crossfades and Automix (#551): the player asks
// the app to measure where a song's sound starts or ends, and its beats
// and key there (internal/automix), from what is on this computer of its
// audio: a file of the computer, a download, the cache's copy, or the
// bytes the engine downloaded of it so far, never more, as a read past
// them would start its download again there (stream.Proxy.Downloaded).
// One measurement runs at a time, a fraction of a second of work for a
// song's last 70 seconds or first 45, which it decodes as they come into
// an envelope a few hundred kilobytes long. What it finds is kept in
// mixpoints.json in the cache folder, by video ID or a file's path and
// modification time, mixpointsKept songs at most, the latest. Automix
// also asks when songs sing: their synced lyrics tell.

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/automix"
	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/internal/stream"
)

// mixpointsKept is how many songs' ends mixpoints.json keeps at most.
const mixpointsKept = 2500

// errNotMeasurable is why a song's end can't be measured: its audio is
// a live stream's, or of no song MixMusic knows.
var errNotMeasurable = errors.New("not the audio of a song to measure")

// mixpoints keeps the ends of songs measured.
type mixpoints struct {
	// running lets one measurement run at a time.
	running sync.Mutex

	mu     sync.Mutex
	loaded bool
	closed bool
	file   *store.File[map[string]keptMix]
	kept   map[string]keptMix
	// open opens the audio of a song to measure, by the key of its URL,
	// in place of mixSource: a test's.
	open func(key string) (io.ReadSeekCloser, error)
}

// keptMix is what mixpoints.json keeps of a song: when it was last
// measured, in Unix seconds, and its ends.
type keptMix struct {
	At    int64     `json:"at"`
	Start *keptEdge `json:"start,omitempty"`
	End   *keptEdge `json:"end,omitempty"`
}

// keptEdge is an automix.Edge as the file keeps it: its times in
// milliseconds, the beats' in microseconds, the confidences to a
// hundredth.
type keptEdge struct {
	From     int64   `json:"from"`
	To       int64   `json:"to"`
	Sound    int64   `json:"sound"`
	First    int64   `json:"first,omitempty"`
	Period   int64   `json:"period,omitempty"`
	Beats    int     `json:"beats,omitempty"`
	Beat     float64 `json:"beat,omitempty"`
	Downbeat int     `json:"downbeat,omitempty"`
	Down     float64 `json:"down,omitempty"`
	Key      int     `json:"key,omitempty"`
	KeyConf  float64 `json:"keyConf,omitempty"`
}

func keptEdgeOf(e automix.Edge) *keptEdge {
	g := e.Grid
	return &keptEdge{
		From: e.From.Milliseconds(), To: e.To.Milliseconds(), Sound: e.Sound.Milliseconds(),
		First: g.First.Microseconds(), Period: g.Period.Microseconds(), Beats: g.Beats,
		Beat: hundredths(g.Confidence), Downbeat: g.Downbeat, Down: hundredths(g.DownbeatConfidence),
		Key: int(e.Key), KeyConf: hundredths(e.KeyConfidence),
	}
}

func (k keptEdge) edge() automix.Edge {
	return automix.Edge{
		From: time.Duration(k.From) * time.Millisecond, To: time.Duration(k.To) * time.Millisecond,
		Sound: time.Duration(k.Sound) * time.Millisecond,
		Grid: automix.Grid{
			First: time.Duration(k.First) * time.Microsecond, Period: time.Duration(k.Period) * time.Microsecond,
			Beats: k.Beats, Confidence: k.Beat, Downbeat: k.Downbeat, DownbeatConfidence: k.Down,
		},
		Key: automix.Key(k.Key), KeyConfidence: k.KeyConf,
	}
}

func hundredths(v float64) float64 { return math.Round(v*100) / 100 }

// mixKey returns the key a song's ends are kept by, of the URL of its
// audio: its video's ID, or a file's path and modification time, which a
// file changed changes. It fails for a live stream's, and what is no
// song's.
func mixKey(rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}
	if native, ok := strings.CutPrefix(u.Path, "/file/"); ok {
		path, ok := localfiles.PathOf(media.ID(media.SourceFile, native))
		if !ok {
			return "", errNotMeasurable
		}
		info, err := os.Stat(path)
		if err != nil {
			return "", err
		}
		return "file:" + path + "@" + strconv.FormatInt(info.ModTime().UnixNano(), 10), nil
	}
	videoID, ok := strings.CutPrefix(u.Path, stream.Path(""))
	videoID = strings.TrimSuffix(strings.TrimSuffix(videoID, stream.SurroundSuffix), stream.AACSuffix)
	// Each audio track of a video, at its audio key, is measured apart.
	if !ok || !stream.ValidKey(videoID) {
		return "", errNotMeasurable
	}
	return "yt:" + videoID, nil
}

// mixKeyOf is mixKey, which also keys a track of a cue sheet, by the part
// of its file it plays.
func (a *App) mixKeyOf(rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}
	native, _ := strings.CutPrefix(u.Path, "/file/")
	id := media.ID(media.SourceFile, native)
	if a.localFiles == nil || !localfiles.IsPart(id) {
		return mixKey(rawURL)
	}
	p, ok := a.localFiles.Part(id)
	if !ok {
		return "", errNotMeasurable
	}
	info, err := os.Stat(p.Path)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("part:%d-%d:%s@%d", p.From, p.To, p.Path, info.ModTime().UnixNano()), nil
}

// partOfKey is the part of a file that a key of mixKeyOf names.
func partOfKey(key string) (localfiles.Part, bool) {
	var p localfiles.Part
	rest, ok := strings.CutPrefix(key, "part:")
	at, path, ok2 := strings.Cut(rest, ":")
	if _, err := fmt.Sscanf(at, "%d-%d", &p.From, &p.To); !ok || !ok2 || err != nil {
		return localfiles.Part{}, false
	}
	p.Path = path[:max(0, strings.LastIndexByte(path, '@'))]
	return p, true
}

// mixSource opens what is on this computer of the audio of the song of
// key, to measure.
func (a *App) mixSource(key string) (io.ReadSeekCloser, error) {
	if m := &a.mixpoints; m.open != nil {
		return m.open(key)
	}
	if rest, ok := strings.CutPrefix(key, "file:"); ok {
		path := rest[:strings.LastIndexByte(rest, '@')]
		return store.OpenShared(path)
	}
	if p, ok := partOfKey(key); ok {
		return openPart(p)
	}
	videoID, _ := strings.CutPrefix(key, "yt:")
	if a.proxy == nil {
		return nil, stream.ErrNotDownloaded
	}
	return a.proxy.Downloaded(videoID)
}

var (
	_ player.Mixer = playerServices{}
	_ player.Sung  = playerServices{}
)

// Measure measures part of the song whose audio url plays, from what is
// on this computer of it, as player.Mixer: what was measured before, of
// the same song, at once.
func (s playerServices) Measure(ctx context.Context, src player.Source, rawURL string, part automix.Part) (automix.Edge, error) {
	if src.Live {
		return automix.Edge{}, errNotMeasurable
	}
	key, err := s.a.mixKeyOf(rawURL)
	if err != nil {
		return automix.Edge{}, err
	}
	m := &s.a.mixpoints
	if e, ok := m.known(s.a, key, part); ok {
		return e, nil
	}
	m.running.Lock()
	defer m.running.Unlock()
	if e, ok := m.known(s.a, key, part); ok {
		return e, nil
	}
	if err := ctx.Err(); err != nil {
		return automix.Edge{}, err
	}
	r, err := s.a.mixSource(key)
	if err != nil {
		return automix.Edge{}, err
	}
	defer r.Close()
	start := time.Now()
	e, err := measureEdge(ctx, r, part)
	if err != nil {
		return automix.Edge{}, err
	}
	log.Printf("mixmusic: measured the %s of %s in %v: its sound %s at %v, %.1f BPM (%.2f), key %d (%.2f)",
		partName(part), key, time.Since(start).Round(time.Millisecond), partVerb(part), e.Sound.Round(time.Millisecond),
		e.Grid.Tempo(), e.Grid.Confidence, e.Key, e.KeyConfidence)
	m.keep(key, part, e)
	return e, nil
}

// Measured is Measure of what was measured before, as player.Mixer.
func (s playerServices) Measured(src player.Source, rawURL string, part automix.Part) (automix.Edge, bool) {
	key, err := s.a.mixKeyOf(rawURL)
	if err != nil || src.Live {
		return automix.Edge{}, false
	}
	return s.a.mixpoints.known(s.a, key, part)
}

func partName(part automix.Part) string {
	if part == automix.Start {
		return "start"
	}
	return "end"
}

func partVerb(part automix.Part) string {
	if part == automix.Start {
		return "starting"
	}
	return "ending"
}

// measureEdge measures part of the song whose audio r holds: its first
// automix.StartSpan, or its last automix.EndSpan, which needs its length.
func measureEdge(ctx context.Context, r io.ReadSeeker, part automix.Part) (automix.Edge, error) {
	st, err := audio.OpenStretches(r)
	if err != nil {
		return automix.Edge{}, err
	}
	length := st.Length()
	from, to := time.Duration(0), automix.StartSpan
	if part == automix.End {
		if length <= 0 {
			return automix.Edge{}, fmt.Errorf("%w: its length is unknown", errNotMeasurable)
		}
		from, to = max(0, length-automix.EndSpan), length
	}
	m := automix.NewMeter(audio.Rate, from)
	if err := st.Read(from, to, m.Write); err != nil {
		return automix.Edge{}, err
	}
	if err := ctx.Err(); err != nil {
		return automix.Edge{}, err
	}
	// A file that ends before its length, as one cut short, holds no end
	// to measure.
	if length > 0 && from+m.Length() < min(to, length)-time.Second {
		return automix.Edge{}, fmt.Errorf("%w: its audio ends at %v of %v", errNotMeasurable, from+m.Length(), length)
	}
	if part == automix.Start {
		return m.Start(), nil
	}
	return m.End(), nil
}

// known returns part of the song of key as measured before.
func (m *mixpoints) known(a *App, key string, part automix.Part) (automix.Edge, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.load(a)
	k, ok := m.kept[key]
	e := k.End
	if part == automix.Start {
		e = k.Start
	}
	if !ok || e == nil {
		return automix.Edge{}, false
	}
	return e.edge(), true
}

// keep keeps part of the song of key as measured, in the file, which
// keeps the latest mixpointsKept.
func (m *mixpoints) keep(key string, part automix.Part, e automix.Edge) {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	k := m.kept[key]
	k.At = time.Now().Unix()
	if part == automix.Start {
		k.Start = keptEdgeOf(e)
	} else {
		k.End = keptEdgeOf(e)
	}
	m.kept[key] = k
	if len(m.kept) > mixpointsKept {
		keys := slices.Collect(maps.Keys(m.kept))
		slices.SortFunc(keys, func(a, b string) int { return cmp.Compare(m.kept[b].At, m.kept[a].At) })
		for _, key := range keys[mixpointsKept:] {
			delete(m.kept, key)
		}
	}
	file, save := m.file, maps.Clone(m.kept)
	m.mu.Unlock()
	if file != nil {
		if err := file.Set(save); err != nil {
			log.Printf("mixmusic: keeping the ends of songs: %v", err)
		}
	}
}

// load reads mixpoints.json, once. Its caller holds m.mu.
func (m *mixpoints) load(a *App) {
	if m.loaded {
		return
	}
	m.loaded = true
	m.kept = map[string]keptMix{}
	if a.opts.CacheDir == "" {
		return // a test's app keeps them in memory
	}
	f, err := store.Open(filepath.Join(a.opts.CacheDir, "mixpoints.json"), map[string]keptMix{})
	if err != nil {
		log.Printf("mixmusic: reading the ends of songs: %v", err)
		return
	}
	m.file = f
	maps.Copy(m.kept, f.Get())
}

// stopMixpoints waits for the measurement under way, and keeps none from
// then on, as the app closes.
func (a *App) stopMixpoints() {
	m := &a.mixpoints
	m.running.Lock()
	defer m.running.Unlock()
	m.mu.Lock()
	m.closed = true
	m.mu.Unlock()
}

// longestLine is how long a synced line is taken to be sung at most,
// when the next comes later.
const longestLine = 8 * time.Second

// Vocals returns when track sings, as its lyrics tell, as player.Sung:
// each line from its time to the next's, or its words' own times, of
// synced lyrics; nowhere, of lyrics that mark it instrumental; unknown, of
// lyrics that are neither.
func (s playerServices) Vocals(ctx context.Context, track media.Track) (automix.Vocals, error) {
	l, err := (&Catalog{s.a}).Lyrics(ctx, track)
	if err != nil {
		return automix.Vocals{}, err
	}
	if l.Instrumental {
		return automix.Vocals{Known: true}, nil
	}
	if !l.Synced {
		return automix.Vocals{}, nil
	}
	var spans []automix.Span
	for i, line := range l.Lines {
		if strings.TrimSpace(line.Text) == "" {
			continue
		}
		from := time.Duration(line.TimeMs) * time.Millisecond
		to := from + longestLine
		if i+1 < len(l.Lines) {
			to = min(to, time.Duration(l.Lines[i+1].TimeMs)*time.Millisecond)
		}
		if w := line.Words; len(w) > 0 {
			from = time.Duration(w[0].StartMs) * time.Millisecond
			to = max(from, time.Duration(w[len(w)-1].EndMs)*time.Millisecond)
		}
		if to > from {
			spans = append(spans, automix.Span{From: from, To: to})
		}
	}
	return automix.Vocals{Spans: spans, Known: true}, nil
}

// SchedulesMixes reports that the engine starts a crossfade at a time of
// the track that plays, as player.MixScheduler.
func (s engineStream) SchedulesMixes() bool { return true }

// SchedulesMixes reports whether the engine starts a crossfade at a time
// of the track that plays: not while guests of the room this computer
// hosts listen, whose crossfades wait for them (roomfade.go).
func (s roomStream) SchedulesMixes() bool {
	h := s.a.hostedRoom()
	return h == nil || h.server.Listeners() == 0
}

var (
	_ player.MixScheduler = engineStream{}
	_ player.MixScheduler = roomStream{}
)

// Mixed tells the player that a crossfade it asked to start at a time of
// the track that plays started, into the track of url, as
// audio.MixEvents.
func (e engineEvents) Mixed(url string) {
	if m, ok := e.to().(audio.MixEvents); ok {
		m.Mixed(url)
	}
}

var _ audio.MixEvents = engineEvents{}
