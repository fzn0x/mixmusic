package app

// The loudness of the music on this computer (#923). Even loudness brings
// a file to its level as it does YouTube Music's tracks: from its
// ReplayGain or R128 tags, which the index reads, else from MixMusic's
// own measure of it, by EBU R128 (internal/loudness), which the index
// keeps (localfiles/loudness.go). The files whose tags tell nothing are
// measured in the background after each scan, one at a time, on a thread
// of low priority where the system has one that can't starve the rest of
// the app, and paced to a share of a processor, while the settings ask:
// Measure files' loudness, under Even loudness. A file that plays before
// its measure is taken is measured first, at once, and the engine glides
// it to its level once it's known (audio.Engine.SetMeasure).

import (
	"context"
	"errors"
	"io"
	"log"
	"math"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/loudness"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/store"
)

const (
	// measureWork and measureRest pace the measures of the background:
	// after measureWork of work, a rest of measureRest, so that they take
	// a third of a processor at most.
	measureWork = 50 * time.Millisecond
	measureRest = 2 * measureWork
)

// fileMeasures measures the files of the index whose loudness it doesn't
// know: from the app's start, and after each change to the index, while
// on, as the settings ask; first those playing, as first holds them.
type fileMeasures struct {
	mu      sync.Mutex
	on      bool
	started bool
	first   []string
	wake    chan struct{}
	ctx     context.Context
	cancel  context.CancelFunc
	done    chan struct{}
	unwatch func()
}

// startMeasures starts measuring the files of the index, as MixMusic
// starts, while the settings ask.
func (a *App) startMeasures() {
	m := &a.fileMeasures
	m.mu.Lock()
	if m.started || a.localFiles == nil {
		m.mu.Unlock()
		return
	}
	m.started = true
	m.on = measuresWanted(a.settings.Get())
	m.wake = make(chan struct{}, 1)
	m.ctx, m.cancel = context.WithCancel(context.Background())
	m.done = make(chan struct{})
	m.unwatch = a.localFiles.Watch(a.nudgeMeasures)
	go a.measureLoop(m.ctx, m.done)
	m.mu.Unlock()
	a.nudgeMeasures()
}

// measuresWanted reports whether the settings s ask for the files to be
// measured: Measure files' loudness, while Even loudness is on.
func measuresWanted(s settings.Settings) bool { return s.Loudness && s.MeasureLoudness }

// followMeasures measures the files, or stops, as on tells.
func (a *App) followMeasures(on bool) {
	m := &a.fileMeasures
	m.mu.Lock()
	changed := m.on != on
	m.on = on
	m.mu.Unlock()
	if changed && on {
		a.nudgeMeasures()
	}
}

// nudgeMeasures has the files measured that aren't: what the index holds
// changed, or measures were asked for.
func (a *App) nudgeMeasures() {
	m := &a.fileMeasures
	m.mu.Lock()
	wake := m.wake
	m.mu.Unlock()
	if wake == nil {
		return
	}
	select {
	case wake <- struct{}{}:
	default:
	}
}

// measuring reports whether the files are measured now, as the settings
// ask.
func (a *App) measuring() bool {
	m := &a.fileMeasures
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.started && m.on
}

// measureFirst has the file at path, which plays and whose loudness isn't
// known, measured before the others.
func (a *App) measureFirst(path string) {
	m := &a.fileMeasures
	m.mu.Lock()
	if !m.started || !m.on || slices.Contains(m.first, path) {
		m.mu.Unlock()
		return
	}
	m.first = append(m.first, path)
	m.mu.Unlock()
	a.nudgeMeasures()
}

// takeFirst returns the file to measure before the others, if one waits.
func (a *App) takeFirst() (string, bool) {
	m := &a.fileMeasures
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.first) == 0 || !m.on {
		return "", false
	}
	p := m.first[0]
	m.first = m.first[1:]
	return p, true
}

// stopMeasures stops measuring, waits for the measure under way, and
// saves the measures taken, as MixMusic quits.
func (a *App) stopMeasures() {
	m := &a.fileMeasures
	m.mu.Lock()
	started, cancel, done, unwatch := m.started, m.cancel, m.done, m.unwatch
	m.mu.Unlock()
	if !started {
		return
	}
	unwatch()
	cancel()
	<-done
	a.localFiles.FlushMeasures()
}

// measureLoop measures the files the index doesn't know the loudness of,
// as nudges ask, until ctx ends: on a thread of its own, of low priority
// where the system has one.
func (a *App) measureLoop(ctx context.Context, done chan struct{}) {
	defer close(done)
	// The thread is the loop's alone, of low priority, and ends with it.
	runtime.LockOSThread()
	lowerThreadPriority()
	m := &a.fileMeasures
	for {
		select {
		case <-ctx.Done():
			return
		case <-m.wake:
		}
		a.measureAll(ctx)
	}
}

// measureAll measures, one at a time, the files that play first, then
// those the index doesn't know the loudness of, an album at a time, while
// the settings ask and no scan runs: a scan's end nudges the loop again.
func (a *App) measureAll(ctx context.Context) {
	x := a.localFiles
	defer x.FlushMeasures()
	var todo []string
	listed := false
	for ctx.Err() == nil && a.measuring() {
		path, first := a.takeFirst()
		if !first {
			if x.Status().Scanning {
				return
			}
			if !listed {
				todo, listed = x.Unmeasured(), true
			}
			if len(todo) == 0 {
				return
			}
			path, todo = todo[0], todo[1:]
		}
		a.measureOne(ctx, path, !first)
	}
}

// measureOne measures the file at path, paced when paced, keeps its
// measure, and tells the engine, which may play it.
func (a *App) measureOne(ctx context.Context, path string, paced bool) {
	x := a.localFiles
	e, ok := x.Entry(path)
	if !ok || e.Skipped != "" || e.Gain != nil {
		return
	}
	if l, ok := x.Loudness(path); ok && l.From == localfiles.FromMeasure {
		return // measured since it was listed
	}
	f, err := store.OpenShared(path)
	if err != nil {
		return // gone, or held: a later run measures it
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.Size() != e.Size || info.ModTime().UnixNano() != e.Modified {
		return // changed since the scan, which reads it again
	}
	var pace *measurePace
	if paced {
		pace = &measurePace{}
	}
	m, err := measureAudio(ctx, f, pace)
	switch {
	case errors.Is(err, errCalledOff):
		return
	case err != nil:
		// A file the decoder can't read to its end is measured as far as
		// it reads, as it plays so far; one it can't read at all has no
		// loudness, until it changes.
		log.Printf("mixmusic: measuring the loudness of %s: %v", path, err)
	}
	if !x.KeepMeasure(path, e.Size, e.Modified, m) {
		return
	}
	a.measuredNow(path)
}

// measuredNow tells the engine how loud the file at path is, now that it
// was measured, for a deck that plays it to glide to its level.
func (a *App) measuredNow(path string) {
	if a.goPlayer.Load() == nil {
		return
	}
	e := a.nativeEngine()
	l, ok := a.localFiles.Loudness(path)
	if e == nil || !ok {
		return
	}
	album := math.NaN()
	if l.HasAlbum {
		album = l.Album
	}
	e.SetMeasure(fileEngineURL(path), l.Track, album)
	// Each track of its cue sheet plays at the loudness of the file.
	if entry, ok := a.localFiles.Entry(path); ok {
		for _, t := range entry.Sheet {
			e.SetMeasure(fileURLOf(localfiles.PartID(path, t.Number)), l.Track, album)
		}
	}
}

// fileEngineURL is the address the engine plays the file at path from, as
// prepareFile and fileSource give it.
func fileEngineURL(path string) string { return fileURLOf(localfiles.TrackID(path)) }

// errCalledOff is why a measure was called off: MixMusic quits.
var errCalledOff = errors.New("the measure was called off")

// measureAudio measures the audio of a file, as the engine decodes it,
// pausing as pace has it when it's set. With an error, it returns the
// measure of what was measured before it: of a file the engine can't
// play, silent. A measure ctx calls off is errCalledOff.
func measureAudio(ctx context.Context, r io.ReadSeeker, pace *measurePace) (localfiles.Measure, error) {
	s, err := audio.OpenSamples(r)
	if err != nil {
		return localfiles.Measure{Silent: true}, err
	}
	rate := s.Format().SampleRate
	if rate <= 0 {
		rate = audio.Rate
	}
	var meter *loudness.Meter
	var failed error
	err = s.Read(func(pcm []float32, ch int) bool {
		if meter == nil {
			if meter, failed = loudness.New(rate, ch); failed != nil {
				return false
			}
		}
		meter.Write(pcm)
		if ctx.Err() != nil {
			return false
		}
		pace.step(ctx)
		return true
	})
	switch {
	case ctx.Err() != nil:
		return localfiles.Measure{}, errCalledOff
	case failed != nil:
		return localfiles.Measure{Silent: true}, failed
	case meter == nil:
		return localfiles.Measure{Silent: true}, err
	}
	lufs, ok := meter.Integrated()
	if !ok {
		return localfiles.Measure{Silent: true}, err
	}
	return localfiles.Measure{LUFS: lufs, Peak: meter.TruePeak(), Blocks: meter.Blocks().Encode()}, err
}

// measurePace paces a measure of the background: after measureWork of
// work, it rests for measureRest. A nil measurePace doesn't pace.
type measurePace struct{ since time.Time }

func (p *measurePace) step(ctx context.Context) {
	if p == nil {
		return
	}
	now := time.Now()
	if p.since.IsZero() {
		p.since = now
		return
	}
	if now.Sub(p.since) < measureWork {
		return
	}
	t := time.NewTimer(measureRest)
	select {
	case <-t.C:
	case <-ctx.Done():
		t.Stop()
	}
	p.since = time.Now()
}

// fileLoudness is a file as the engine reads it, whose loudness the index
// knows: its track's, and its album's when known.
type fileLoudness struct {
	fileSource
	l localfiles.Loudness
}

func (f fileLoudness) Loudness() (float64, bool) { return f.l.Track, true }

func (f fileLoudness) AlbumLoudness() (float64, bool) { return f.l.Album, f.l.HasAlbum }

// withLoudness is src, the file at path, with its loudness, as the index
// knows it: of one it doesn't know, which the engine plays at its own
// level meanwhile, the measure is asked for first.
func (a *App) withLoudness(path string, src fileSource) audio.Source {
	if l, ok := a.localFiles.Loudness(path); ok {
		return fileLoudness{src, l}
	}
	if e, ok := a.localFiles.Entry(path); ok && e.Skipped == "" && e.Gain == nil {
		a.measureFirst(path)
	}
	return src
}

// fileLoudnessOf returns how loud the file at path is, as the index
// knows it, and whether MixMusic measures it meanwhile, as the settings
// ask, when it doesn't: for Track info.
func (a *App) fileLoudnessOf(path string) (l localfiles.Loudness, ok, measuring bool) {
	if a.localFiles == nil {
		return localfiles.Loudness{}, false, false
	}
	if l, ok := a.localFiles.Loudness(path); ok {
		return l, true, false
	}
	e, indexed := a.localFiles.Entry(path)
	return localfiles.Loudness{}, false, indexed && e.Skipped == "" && e.Gain == nil && !a.localFiles.HasMeasure(path) && a.measuring()
}
