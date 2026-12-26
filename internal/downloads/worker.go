package downloads

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/fzn0x/mixmusic/internal/match"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/stream"
	"github.com/fzn0x/mixmusic/internal/tools"
	"github.com/fzn0x/mixmusic/mp4"
	"github.com/fzn0x/mixmusic/webm"
)

var (
	// errBusy is returned for a track whose audio another worker downloads:
	// it shares the file once done.
	errBusy = errors.New("downloads: another download fetches this audio")
	// errBadAudio is returned for audio that came whole, and doesn't play.
	errBadAudio = errors.New("the audio that came can't play")
	// errOriginal is returned for a video's original audio, found in place of
	// the track in another language that a file holds (losesDub).
	errOriginal = errors.New("YouTube gives its original audio alone in this quality")
	// errNotYouTube is returned for a track of no video.
	errNotYouTube = errors.New("only tracks of YouTube Music, and Spotify tracks through their recording there, download")
	// errNoMatcher is returned for a Spotify track where nothing finds its
	// recording.
	errNoMatcher = errors.New("nothing here finds the recordings of Spotify tracks")
	// errHidden is returned for a track the settings hide, or whose
	// recording they hide, as explicit.
	errHidden = errors.New("it's explicit, and the settings hide explicit content")
)

// minBest is the bitrate a track the cache holds needs, in kbit/s, to be
// downloaded at the best quality from the cache: the cache keeps a track
// in the quality it played in, and data saver's are about 50 kbit/s.
const minBest = 96

// work downloads what waits, one track at a time, until the manager
// closes.
func (m *Manager) work() {
	for {
		j := m.next()
		if j == nil {
			return
		}
		err := m.fetch(j)
		m.finish(j, err)
	}
}

// next returns the next download, once one may start, or nil once the
// manager closed.
func (m *Manager) next() *job {
	for {
		m.mu.Lock()
		j, wait, kick := m.pick()
		m.mu.Unlock()
		if j != nil {
			return j
		}
		var timer *time.Timer
		var due <-chan time.Time
		if wait > 0 {
			timer = time.NewTimer(wait)
			due = timer.C
		}
		select {
		case <-m.ctx.Done():
		case <-kick:
		case <-due:
		}
		if timer != nil {
			timer.Stop()
		}
		if m.ctx.Err() != nil {
			return nil
		}
	}
}

// pick starts the download of the track asked for first that waits, or
// returns how long to wait for one, 0 until told, and what tells. Its
// caller holds mu.
func (m *Manager) pick() (*job, time.Duration, chan struct{}) {
	if m.ctx.Err() != nil {
		return nil, 0, m.kick
	}
	if why, until := m.held(); why != "" {
		var wait time.Duration
		if !until.IsZero() {
			wait = max(time.Until(until), time.Millisecond)
		}
		return nil, wait, m.kick
	}
	var first *entry
	var firstID string
	var soonest time.Time
	now := time.Now()
	for id, e := range m.idx.Tracks {
		if e.Failed != "" || m.jobs[id] != nil || m.done(e) && e.Again == "" {
			continue
		}
		if v := e.video(); v != "" && m.busy[v] {
			continue
		}
		if at, ok := m.nextAt[id]; ok && now.Before(at) {
			if soonest.IsZero() || at.Before(soonest) {
				soonest = at
			}
			continue
		}
		// What plays already, and downloads again, goes after what doesn't.
		if first == nil || m.renews(first) && !m.renews(e) || m.renews(first) == m.renews(e) && e.Seq < first.Seq {
			first, firstID = e, id
		}
	}
	if first == nil {
		var wait time.Duration
		if !soonest.IsZero() {
			wait = max(time.Until(soonest), time.Millisecond)
		}
		return nil, wait, m.kick
	}
	ctx, cancel := context.WithCancelCause(m.ctx)
	j := &job{id: firstID, seq: first.Seq, track: first.Track, recording: first.Recording, quality: cmp.Or(first.Again, first.Quality),
		again: m.renews(first), language: first.Language, cancel: cancel}
	j.size.Store(-1)
	j.ctx = ctx
	if v := first.video(); v != "" {
		m.busy[v] = true
		j.video = v
	}
	m.jobs[firstID] = j
	m.publish()
	return j, 0, nil
}

// hides reports whether the settings hide t, as explicit.
func (m *Manager) hides(t media.Track) bool { return m.opts.Hides != nil && m.opts.Hides(t) }

// setPhase tells what a job does.
func (m *Manager) setPhase(j *job, phase string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if j.phase != phase {
		j.phase = phase
		m.publish()
	}
}

// fetch downloads the track of j: it finds a Spotify track's recording,
// shares the file of a track of the same recording, takes it from the
// cache, or downloads it. A track the settings hide, or whose recording
// they hide, doesn't. One downloaded again does download.
func (m *Manager) fetch(j *job) error {
	if m.hides(j.track) {
		return errHidden
	}
	rec := j.recording
	if rec == nil && j.track.Source == media.SourceYouTube {
		t := j.track
		rec = &t
	}
	if rec == nil {
		if m.opts.Matcher == nil {
			return errNoMatcher
		}
		m.setPhase(j, PhaseFinding)
		found, err := m.opts.Matcher.Match(j.ctx, j.track)
		if err != nil {
			return err
		}
		rec = &found
		m.mu.Lock()
		if e := m.idx.Tracks[j.id]; e != nil {
			e.Recording = rec
			m.changed()
		}
		m.mu.Unlock()
		m.setPhase(j, "")
	}
	if m.hides(*rec) {
		return errHidden
	}
	_, video, err := media.ParseID(rec.ID)
	if err != nil || rec.Source != media.SourceYouTube || !stream.ValidVideoID(video) {
		return errNotYouTube
	}
	// Its audio is kept by its audio key, in the language it was asked in.
	video = stream.AudioKey(video, j.language)
	m.mu.Lock()
	if j.video != video {
		if m.busy[video] {
			m.mu.Unlock()
			return errBusy
		}
		m.busy[video] = true
		j.video = video
	}
	shared := m.idx.Files[video] != nil
	dir := m.dir
	m.mu.Unlock()
	if !j.again && (shared || m.fromCache(j, dir, video)) {
		return nil
	}
	return m.download(j, dir, video, *rec)
}

// fromCache takes the audio of video from the offline cache, and reports
// whether it did: at data saver whatever it holds, at Normal and High only
// what isn't data saver's, and in AAC only that while the settings ask for it.
func (m *Manager) fromCache(j *job, dir, video string) bool {
	if m.opts.Cache == nil {
		return false
	}
	path, mime, ok := m.opts.Cache.Find(video)
	if !ok || j.quality != "saver" && mime != "audio/mp4" && m.opts.AAC != nil && m.opts.AAC() {
		return false
	}
	a, err := inspect(path, -1)
	if err != nil || j.quality != "saver" && a.bitrate > 0 && a.bitrate < minBest {
		return false
	}
	name := m.nameFor(video, a.format)
	final := filepath.Join(dir, filepath.FromSlash(name))
	if ok, err := m.opts.Cache.Take(video, final); !ok || err != nil {
		return false
	}
	if a, err = inspect(final, a.bytes); err != nil {
		os.Remove(final)
		return false
	}
	// The cache keeps a video's audio by the track it is of.
	m.keep(video, &file{Path: name, Bytes: a.bytes, Format: a.format, Codec: a.codec, Bitrate: a.bitrate, Quality: j.quality,
		Track: j.language, Cached: true, Done: time.Now()})
	return true
}

// download downloads the audio of video, rec's, into its part, going on from
// what the part holds of the same stream, checks it, and keeps it.
func (m *Manager) download(j *job, dir, video string, rec media.Track) error {
	if err := m.waitTurn(j.ctx); err != nil {
		return err
	}
	part := filepath.Join(dir, "audio", "."+video+".part")
	if err := os.MkdirAll(filepath.Dir(part), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(part, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	resume := func(s stream.Stream) (int64, error) {
		info, err := f.Stat()
		if err != nil {
			return 0, err
		}
		m.mu.Lock()
		was, old := m.idx.Parts[video], m.idx.Files[video]
		m.mu.Unlock()
		if j.again && losesDub(old, s, j.language, rec) {
			return 0, errOriginal
		}
		if n := info.Size(); n > 0 && n <= s.Size && was == s.Version() {
			_, err := f.Seek(0, io.SeekEnd)
			j.from.Store(n)
			j.done.Store(n)
			return n, err
		}
		if err := f.Truncate(0); err != nil {
			return 0, err
		}
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return 0, err
		}
		m.mu.Lock()
		m.idx.Parts[video] = s.Version()
		m.changed()
		m.mu.Unlock()
		return 0, nil
	}
	// It's fetched in the quality it was asked in, whatever playback
	// streams in now.
	ctx := stream.InQuality(j.ctx, stream.Quality(cmp.Or(j.quality, "best")))
	s, err := m.opts.Fetcher.Download(ctx, video, resume, f, func(done, size int64) {
		j.done.Store(done)
		j.size.Store(size)
		m.tellSoon()
	})
	// What came stays, whole or not, for the next try to go on from.
	if serr := f.Sync(); err == nil {
		err = serr
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	a, err := inspect(part, s.Size)
	if err != nil {
		log.Printf("mixmusic: the download of %s doesn't play: %v", video, err)
		os.Remove(part)
		m.mu.Lock()
		delete(m.idx.Parts, video)
		m.changed()
		m.mu.Unlock()
		return errBadAudio
	}
	name := m.nameFor(video, a.format)
	if err := os.Rename(part, filepath.Join(dir, filepath.FromSlash(name))); err != nil {
		return err
	}
	track := ""
	if j.language != "" {
		track = cmp.Or(s.Track, original)
	}
	m.keep(video, &file{Path: name, Bytes: a.bytes, Format: a.format, Codec: a.codec, Itag: s.Itag(), Bitrate: a.bitrate,
		Quality: j.quality, Found: string(s.Quality), Track: track, Done: time.Now()})
	return nil
}

// waitTurn waits until the download may ask YouTube for its stream:
// startGap after the one before.
func (m *Manager) waitTurn(ctx context.Context) error {
	m.mu.Lock()
	at := time.Now()
	if m.startAt.After(at) {
		at = m.startAt
	}
	m.startAt = at.Add(startGap)
	m.mu.Unlock()
	wait := time.Until(at)
	if wait <= 0 {
		return nil
	}
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// keep keeps the audio of video.
func (m *Manager) keep(video string, f *file) {
	playing := m.opts.Playing != nil && m.opts.Playing(video)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		// The folder went as it came (away.go): its index takes it in once
		// it's back, as the download that waits there.
		return
	}
	old := m.idx.Files[video]
	m.idx.Files[video] = f
	delete(m.idx.Parts, video)
	m.replace(video, old, f, playing)
	m.changed()
}

// finish takes in how the download of j went.
func (m *Manager) finish(j *job, err error) {
	cause := context.Cause(j.ctx)
	j.cancel(nil)
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.jobs, j.id)
	if j.video != "" {
		delete(m.busy, j.video)
	}
	e := m.idx.Tracks[j.id]
	switch {
	case e == nil: // removed meanwhile
	case err == nil:
		delete(m.tries, j.id)
		delete(m.nextAt, j.id)
		m.failing = 0
		m.batchDone++
		if j.again {
			break // it has its cover, and its lyrics
		}
		m.keepArtSoon(j.id)
		if m.opts.Done != nil && j.video != "" {
			videoID, _ := stream.SplitKey(j.video)
			go m.opts.Done(e.Track, videoID)
		}
	case errors.Is(cause, errKept), errors.Is(cause, errHeld), errors.Is(cause, errRemoved), m.ctx.Err() != nil:
		// It waits, and goes on from its part, or keeps the file it has.
	case errors.Is(err, errBusy):
		m.nextAt[j.id] = time.Now().Add(busyWait)
	case errors.Is(err, errOriginal) && m.renews(e):
		m.otherAudio(j.id, e)
	case errors.Is(err, stream.ErrLive) && m.renews(e):
		// Live again, it has no other file to give: it keeps the one it has.
		m.keepAsIs(j.id, e)
	case errors.Is(err, stream.ErrLive):
		videoID, _ := stream.SplitKey(j.video)
		m.leaveOut(videoID)
	default:
		if j.progressed() {
			// It came on before it failed, as on a slow, flaky network: its
			// tries start over, from what came.
			delete(m.tries, j.id)
			m.failing = 0
		}
		m.failed(j.id, e, err)
	}
	m.tidy(j.video)
	if !m.waiting() {
		m.batchDone = 0
	}
	m.wake()
	m.changed()
}

// tidy deletes the audio of video once no track plays it, as its last one was
// removed, or matched to another recording, while it downloaded, and the part of
// a new file for it once no track downloads it again. The files of a folder that
// went stay (away.go). Its caller holds mu.
func (m *Manager) tidy(video string) {
	if video == "" || m.err != nil || m.busy[video] {
		return
	}
	if !m.needed(video) {
		m.dropVideo(video)
		return
	}
	if !m.wanted(video) {
		delete(m.idx.Parts, video)
		os.Remove(m.partPath(video))
	}
}

// waiting reports whether a track waits to download. Its caller holds mu.
func (m *Manager) waiting() bool {
	for _, e := range m.idx.Tracks {
		if e.Failed == "" && (e.Again != "" || !m.done(e)) {
			return true
		}
	}
	return false
}

// failed takes in a download that failed with err: it waits for what holds
// every download, fails for good when it can't download, else tries again
// later. Its caller holds mu.
func (m *Manager) failed(id string, e *entry, err error) {
	why, reason := plain(err), reasonOf(err)
	now := time.Now()
	log.Printf("mixmusic: downloading %s: %s", id, why)
	switch {
	case errors.Is(err, stream.ErrThrottled):
		m.setHold(holdThrottled, true, "YouTube is turning down requests from this network for now; downloads go on in a while", now.Add(throttleFor))
	case diskFull(err):
		m.setHold(holdDisk, true, "The disk of your downloads is full: they go on once it has room", now.Add(diskFullFor))
	case errors.Is(err, tools.ErrPhone):
		e.Failed, e.Reason = "it can't download on phones and tablets yet", reason
	case errors.Is(err, tools.ErrNoYTDLP):
		e.Failed, e.Reason = "it needs yt-dlp, which Settings › Playback installs", reason
	case errors.Is(err, stream.ErrUnavailable), errors.Is(err, stream.ErrNoAudio), errors.Is(err, match.ErrNoMatch),
		errors.Is(err, errBadAudio), errors.Is(err, errNotYouTube), errors.Is(err, errNoMatcher), errors.Is(err, errHidden):
		e.Failed, e.Reason = why, reason
	case stream.IsNetwork(err) && m.opts.Network != nil:
		// Gone with the network, it waits for it, without spending a try.
		m.nextAt[id] = now.Add(busyWait)
		go m.checkNetwork(id, why, reason)
	default:
		m.retryLater(id, e, why, reason)
	}
}

// The reasons a download failed that the windows tell in their language,
// as TrackState.Reason has them. Another failure's reason is "", and its
// TrackState.Why tells it in the error's own words.
const (
	// ReasonNeedsYTDLP: yt-dlp isn't installed.
	ReasonNeedsYTDLP = "needsYTDLP"
	// ReasonPhone: only yt-dlp finds the track, which phones don't run.
	ReasonPhone = "phone"
	// ReasonRefused: YouTube refused to send the audio, which the windows
	// say without a yt-dlp to update where there is none (#1243).
	ReasonRefused = stream.ReasonRefused
	// ReasonRefusedOld: YouTube refused to send the audio while yt-dlp is
	// outdated, which updating may help with (#1520).
	ReasonRefusedOld = stream.ReasonRefusedOld
	// ReasonNoFormat: YouTube gave no audio, as ReasonRefused.
	ReasonNoFormat = stream.ReasonNoFormat
	// ReasonNoAudio: the video has no audio to download.
	ReasonNoAudio = "noAudio"
	// ReasonNoMatch: a Spotify track's recording wasn't found.
	ReasonNoMatch = "noMatch"
	// ReasonBadAudio: the audio that came can't play.
	ReasonBadAudio = "badAudio"
	// ReasonNotYouTube: the track is of no service that downloads.
	ReasonNotYouTube = "notYouTube"
	// ReasonNoMatcher: nothing finds Spotify tracks' recordings.
	ReasonNoMatcher = "noMatcher"
	// ReasonNetwork: the network went.
	ReasonNetwork = "network"
	// ReasonDiskFull: the disk is full.
	ReasonDiskFull = "diskFull"
	// ReasonExplicit: the track, or its recording, is explicit, and the
	// settings hide explicit content.
	ReasonExplicit = "explicit"
)

// reasonOf is the reason of err, a failure, or "" for another.
func reasonOf(err error) string {
	switch {
	case errors.Is(err, tools.ErrPhone):
		return ReasonPhone
	case errors.Is(err, tools.ErrNoYTDLP):
		return ReasonNeedsYTDLP
	case errors.Is(err, stream.ErrNoAudio):
		return ReasonNoAudio
	case errors.Is(err, match.ErrNoMatch):
		return ReasonNoMatch
	case errors.Is(err, errBadAudio):
		return ReasonBadAudio
	case errors.Is(err, errNotYouTube):
		return ReasonNotYouTube
	case errors.Is(err, errNoMatcher):
		return ReasonNoMatcher
	case errors.Is(err, errHidden):
		return ReasonExplicit
	case diskFull(err):
		return ReasonDiskFull
	case stream.IsNetwork(err):
		return ReasonNetwork
	}
	switch r := stream.Reason(err); r {
	case ReasonRefused, ReasonRefusedOld, ReasonNoFormat:
		return r
	}
	return ""
}

// retryLater has a download that failed for why, of reason, try again
// after the next of retryWaits, or fail once they ran out. Failures in a
// row, of any track, hold every download a while. Its caller holds mu.
func (m *Manager) retryLater(id string, e *entry, why, reason string) {
	n := m.tries[id]
	if n >= len(retryWaits) {
		e.Failed, e.Reason = why, reason
		delete(m.tries, id)
		delete(m.nextAt, id)
	} else {
		m.tries[id] = n + 1
		m.nextAt[id] = time.Now().Add(retryWaits[n])
	}
	m.failing++
	if m.failing >= failingAfter {
		m.setHold(holdFailing, true, "Downloads keep failing ("+why+"); they go on in a while", time.Now().Add(failingFor), reason, why)
	}
}

// checkNetwork asks whether the network answers, after a download failed
// as when it went: while it doesn't, every download waits for it.
func (m *Manager) checkNetwork(id, why, reason string) {
	if m.opts.Network.Check(m.ctx) {
		m.mu.Lock()
		defer m.mu.Unlock()
		if e := m.idx.Tracks[id]; e != nil && m.ctx.Err() == nil {
			m.retryLater(id, e, why, reason)
			m.changed()
		}
		return
	}
	if m.ctx.Err() != nil {
		return
	}
	m.mu.Lock()
	_, waits := m.holds[holdOffline]
	m.setHold(holdOffline, true, "Waiting for the network", time.Time{})
	m.publish()
	m.mu.Unlock()
	if waits {
		return
	}
	if err := m.opts.Network.Wait(m.ctx); err != nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.setHold(holdOffline, false, "", time.Time{})
	m.publish()
}

// plain says why a download failed, in plain words.
func plain(err error) string {
	switch {
	case errors.Is(err, match.ErrNoMatch), errors.Is(err, errBadAudio), errors.Is(err, errNotYouTube), errors.Is(err, errNoMatcher),
		errors.Is(err, errHidden):
		return err.Error()
	case diskFull(err):
		return "the disk is full"
	}
	return stream.PlainFailure(err)
}

// audio is what a file of audio holds.
type audio struct {
	format, codec string
	bytes         int64
	bitrate       int // kbit/s, 0 when its length is unknown
}

// ebml is the magic number WebM files start with.
var ebml = []byte{0x1a, 0x45, 0xdf, 0xa3}

// inspect checks that the file at path is audio the engine plays, of size
// bytes unless size is below 0: Opus in WebM, or AAC-LC in MP4.
func inspect(path string, size int64) (audio, error) {
	f, err := os.Open(path)
	if err != nil {
		return audio{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return audio{}, err
	}
	a := audio{bytes: info.Size()}
	if size >= 0 && a.bytes != size {
		return a, fmt.Errorf("%d bytes came of %d", a.bytes, size)
	}
	var head [8]byte
	if _, err := io.ReadFull(f, head[:]); err != nil {
		return a, fmt.Errorf("reading its start: %w", err)
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return a, err
	}
	var length time.Duration
	switch {
	case bytes.Equal(head[:4], ebml):
		r, err := webm.NewReader(f)
		if err != nil {
			return a, err
		}
		if c := r.Track().Codec; c != "A_OPUS" {
			return a, fmt.Errorf("%s in WebM", c)
		}
		a.format, a.codec, length = "webm", "opus", r.Duration()
	case mp4Box(string(head[4:])):
		r, err := mp4.NewReader(f)
		if err != nil {
			return a, err
		}
		if c := r.Track().Codec; c != "mp4a.40.2" {
			return a, fmt.Errorf("%s in MP4", c)
		}
		a.format, a.codec, length = "mp4", "mp4a.40.2", r.Duration()
	default:
		return a, errors.New("neither WebM nor MP4")
	}
	if length > 0 {
		a.bitrate = int(float64(a.bytes) * 8 / length.Seconds() / 1000)
	}
	return a, nil
}

// mp4Box reports whether name is the type of a box an MP4 file starts
// with, as the engine tells them.
func mp4Box(name string) bool {
	switch name {
	case "ftyp", "styp", "moov", "mdat", "free", "skip", "wide", "pdin", "uuid":
		return true
	}
	return false
}

// extension is the extension of the files of a container.
func extension(format string) string {
	if format == "mp4" {
		return ".m4a"
	}
	return ".webm"
}
