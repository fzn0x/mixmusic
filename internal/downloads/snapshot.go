package downloads

import (
	"cmp"
	"context"
	"maps"
	"path/filepath"
	"slices"
	"sync/atomic"

	"github.com/fzn0x/mixmusic/internal/media"
)

// Kind is where the download of a track is.
type Kind int

const (
	// None: the track isn't downloaded.
	None Kind = iota
	// Waiting: it waits its turn, or for what holds the downloads.
	Waiting
	// Downloading: it downloads now.
	Downloading
	// Done: it plays without the network.
	Done
	// Failed: it couldn't download, for Why.
	Failed
)

// TrackState is where the download of a track is.
type TrackState struct {
	Kind Kind
	// Progress is how far a download under way came, from 0 to 1, or -1
	// before its size is known.
	Progress float64
	// Why is why it failed, in plain words, and Reason the reason, one of
	// the Reason constants, when the windows tell it in their language,
	// or "".
	Why, Reason string
}

// Kept is a track downloaded: the video whose audio plays for it, the
// audio key of that audio, of the video in the audio language it was
// downloaded in (#663), the track that plays, which is a Spotify track's
// recording on YouTube Music, and its file.
type Kept struct {
	Video string
	Audio string
	Track media.Track
	Path  string
	file  *file
}

// Job is a track that downloads, waits to, or failed, as the downloads
// page lists it.
type Job struct {
	Track media.Track
	State TrackState
	// Phase tells what a download under way does, when it isn't fetching
	// the audio: PhaseFinding, or "".
	Phase string
	// Again is set for a track that plays meanwhile, from the file it was
	// downloaded in before (again.go).
	Again bool
}

// PhaseFinding is the Phase of a Spotify track's download that finds its
// recording on YouTube Music.
const PhaseFinding = "finding its recording on YouTube Music"

// CollectionView is a collection downloaded, and how many of its tracks
// play without the network.
type CollectionView struct {
	Collection
	Kept, Waiting, Failed int
}

// Status is what the downloads hold and do, for the downloads page and the
// settings.
type Status struct {
	// Tracks are the tracks downloaded, in Bytes.
	Tracks int
	Bytes  int64
	// Waiting counts the tracks that download or wait to, and Failed those
	// that failed.
	Waiting, Failed int
	// BatchDone counts the tracks downloaded since the downloads last had
	// nothing to do: "12 of 57", of BatchDone+Waiting.
	BatchDone int
	Paused    bool
	// Hold is why the downloads wait, in English, or "" when they don't.
	Hold string
	// HoldKind is the hold that keeps them waiting, one of the Hold
	// constants, or "", and HoldArgs what it tells, for the windows to
	// say it in their language.
	HoldKind string
	HoldArgs []string
	// Folder is the folder the downloads are in, and Problem why it can't
	// be used, or "".
	Folder, Problem string
	// Chosen is set while Folder isn't Options.Default: on a phone, an SD
	// card's or a USB drive's (#1440).
	Chosen bool
	// Jobs are the downloads under way, then the next ones that wait, up
	// to maxJobs; FailedJobs those that failed, up to maxJobs.
	Jobs, FailedJobs []Job
}

// maxJobs bounds the downloads a Status lists of each kind.
const maxJobs = 50

// Snapshot is what the downloads hold and do at one moment: the windows
// read it in each frame, which costs a map lookup a track. A nil Snapshot
// holds nothing.
type Snapshot struct {
	// version changes with what the downloads hold, and their state.
	version uint64
	states  map[string]TrackState
	running map[string]*job
	kept    map[string]Kept
	// again and renewing are states and running of the tracks that download
	// again, which play meanwhile.
	again    map[string]TrackState
	renewing map[string]*job
	// originals are the tracks downloaded, as they were asked for.
	originals map[string]media.Track
	// files are the downloaded audio by video ID, and art the covers kept
	// by their addresses: absolute paths. live are the videos found live,
	// by ID.
	files       map[string]string
	art         map[string]string
	live        map[string]bool
	status      Status
	tracks      []media.Track
	collections []CollectionView
	byID        map[string]int
}

// Snapshot returns what the downloads hold and do now.
func (m *Manager) Snapshot() *Snapshot {
	if m == nil {
		return nil
	}
	return m.snap.Load()
}

// Version changes with what the downloads hold, and their state, not with
// the progress of those under way.
func (s *Snapshot) Version() uint64 {
	if s == nil {
		return 0
	}
	return s.version
}

// Track returns a track downloaded, as it was asked for: a Spotify track
// as Spotify's.
func (s *Snapshot) Track(id string) (media.Track, bool) {
	if s == nil {
		return media.Track{}, false
	}
	t, ok := s.originals[id]
	return t, ok
}

// Any reports whether the downloads hold or wait for anything.
func (s *Snapshot) Any() bool { return s != nil && len(s.states) > 0 }

// State returns where the download of a track is.
func (s *Snapshot) State(trackID string) TrackState {
	if s == nil {
		return TrackState{}
	}
	if j, ok := s.running[trackID]; ok {
		return TrackState{Kind: Downloading, Progress: j.progress()}
	}
	return s.states[trackID]
}

// Lookup returns the download of a track, once it plays without the
// network.
func (s *Snapshot) Lookup(trackID string) (Kept, bool) {
	if s == nil {
		return Kept{}, false
	}
	k, ok := s.kept[trackID]
	return k, ok
}

// Status returns what the downloads hold and do.
func (s *Snapshot) Status() Status {
	if s == nil {
		return Status{}
	}
	return s.status
}

// Tracks returns the tracks downloaded, the last downloaded first. Don't
// change it.
func (s *Snapshot) Tracks() []media.Track {
	if s == nil {
		return nil
	}
	return s.tracks
}

// Collections returns the collections downloaded, the last first.
func (s *Snapshot) Collections() []CollectionView {
	if s == nil {
		return nil
	}
	return s.collections
}

// Collection returns the collection downloaded of id, if it is.
func (s *Snapshot) Collection(id string) (CollectionView, bool) {
	if s == nil {
		return CollectionView{}, false
	}
	i, ok := s.byID[id]
	if !ok {
		return CollectionView{}, false
	}
	return s.collections[i], true
}

// AlbumTracks returns the tracks of an album, the music videos that its
// download lists in the place of songs (Album.Videos) among them: they play
// from the download, and their songs would download beside them.
func (s *Snapshot) AlbumTracks(a media.Album) []media.Track {
	c, held := s.Collection("album:" + a.ID)
	if !held || len(a.Videos) == 0 {
		return a.Tracks
	}
	out := slices.Clone(a.Tracks)
	for i, t := range out {
		if v, ok := a.Videos[t.ID]; ok && slices.Contains(c.Tracks, v.ID) && !slices.Contains(c.Tracks, t.ID) {
			out[i] = v
		}
	}
	return out
}

// Missing counts the tracks, of those a collection holds now, that its
// download doesn't hold: those added to it since, but live streams, which
// it leaves out.
func (s *Snapshot) Missing(id string, tracks []media.Track) int {
	if _, ok := s.Collection(id); !ok {
		return len(tracks)
	}
	n := 0
	for _, t := range tracks {
		if s.Live(t.ID) {
			continue
		}
		if st, ok := s.states[t.ID]; !ok || st.Kind == None {
			if _, running := s.running[t.ID]; !running {
				n++
			}
		}
	}
	return n
}

// NotHeld returns the tracks, of those a collection holds now, that its
// download never held: those added to it since it was downloaded, in
// their order, but live streams, which it leaves out, and a track once.
// The ones it held, whatever became of their download, are not among
// them, as SyncCollection leaves them as they are. A collection not
// downloaded holds none, so all of them are returned.
func (s *Snapshot) NotHeld(id string, tracks []media.Track) []media.Track {
	v, held := s.Collection(id)
	had := make(map[string]bool, len(v.Tracks))
	if held {
		for _, tid := range v.Tracks {
			had[tid] = true
		}
	}
	var out []media.Track
	for _, t := range tracks {
		if t.ID == "" || had[t.ID] || s.Live(t.ID) {
			continue
		}
		had[t.ID] = true
		out = append(out, t)
	}
	return out
}

// Live reports whether a track is of a video found live, as its broadcast
// went on: it doesn't download, as a live stream has no file to keep.
func (s *Snapshot) Live(trackID string) bool {
	if s == nil || len(s.live) == 0 {
		return false
	}
	source, video, err := media.ParseID(trackID)
	return err == nil && source == media.SourceYouTube && s.live[video]
}

// HasVideo reports whether the downloads hold the audio of a video.
func (s *Snapshot) HasVideo(video string) bool {
	if s == nil {
		return false
	}
	_, ok := s.files[video]
	return ok
}

// ArtworkFile returns the file that keeps the cover at url, if a download
// keeps it.
func (s *Snapshot) ArtworkFile(url string) (string, bool) {
	if s == nil {
		return "", false
	}
	p, ok := s.art[url]
	return p, ok
}

// Lookup returns the download of a track, once it plays without the
// network.
func (m *Manager) Lookup(trackID string) (Kept, bool) { return m.Snapshot().Lookup(trackID) }

// State returns where the download of a track is.
func (m *Manager) State(trackID string) TrackState { return m.Snapshot().State(trackID) }

// Status returns what the downloads hold and do.
func (m *Manager) Status() Status { return m.Snapshot().Status() }

// publish makes the snapshot again, and tells the watchers soon. Its
// caller holds mu.
func (m *Manager) publish() {
	m.seq++
	s := &Snapshot{version: m.seq, originals: map[string]media.Track{}, states: make(map[string]TrackState, len(m.idx.Tracks)), running: make(map[string]*job, len(m.jobs)),
		kept: map[string]Kept{}, files: make(map[string]string, len(m.idx.Files)), art: make(map[string]string, len(m.idx.Art)),
		byID: map[string]int{}, again: map[string]TrackState{}, renewing: map[string]*job{}}
	for video, f := range m.idx.Files {
		s.files[video] = filepath.Join(m.dir, filepath.FromSlash(f.Path))
	}
	for u, p := range m.idx.Art {
		s.art[u] = filepath.Join(m.dir, filepath.FromSlash(p))
	}
	if len(m.idx.Live) > 0 {
		s.live = maps.Clone(m.idx.Live)
	}
	st := &s.status
	st.Folder, st.Paused = m.dir, m.idx.Paused
	st.Chosen = m.opts.Default != "" && filepath.Clean(m.dir) != filepath.Clean(m.opts.Default)
	if m.err != nil {
		st.Problem, _ = m.held()
	}
	st.Hold, _ = m.held()
	var h hold
	st.HoldKind, h = m.holding()
	st.HoldArgs = h.args
	type queued struct {
		seq int64
		job Job
	}
	var done []*entry
	var waiting, failed []queued
	for id, e := range m.idx.Tracks {
		j, renews := m.jobs[id], m.renews(e)
		if j != nil && !(j.again && m.done(e)) {
			s.running[id] = j
			st.Waiting++
			continue
		}
		switch {
		case m.done(e):
			s.states[id] = TrackState{Kind: Done}
			t := e.Track
			if e.Recording != nil {
				t = *e.Recording
			}
			s.kept[id] = Kept{Video: e.videoID(), Audio: e.video(), Track: t, Path: s.files[e.video()],
				file: m.idx.Files[e.video()]}
			s.originals[id] = e.Track
			st.Tracks++
			done = append(done, e)
			switch {
			case !renews:
			case j != nil:
				s.renewing[id] = j
				st.Waiting++
			case e.Failed != "":
				s.again[id] = TrackState{Kind: Failed, Why: e.Failed, Reason: e.Reason}
				st.Failed++
				failed = append(failed, queued{e.Seq, Job{Track: e.Track, State: s.again[id], Again: true}})
			default:
				s.again[id] = TrackState{Kind: Waiting, Progress: -1}
				st.Waiting++
				waiting = append(waiting, queued{e.Seq, Job{Track: e.Track, State: s.again[id], Again: true}})
			}
		case e.Failed != "":
			s.states[id] = TrackState{Kind: Failed, Why: e.Failed, Reason: e.Reason}
			st.Failed++
			failed = append(failed, queued{e.Seq, Job{Track: e.Track, State: s.states[id]}})
		default:
			s.states[id] = TrackState{Kind: Waiting, Progress: -1}
			st.Waiting++
			waiting = append(waiting, queued{e.Seq, Job{Track: e.Track, State: s.states[id]}})
		}
	}
	for id := range s.running {
		s.states[id] = TrackState{Kind: Downloading, Progress: -1}
	}
	for _, f := range m.idx.Files {
		st.Bytes += f.Bytes
	}
	st.BatchDone = m.batchDone
	// The downloads under way, then those that wait, in their order.
	var running []*job
	for _, j := range m.jobs {
		running = append(running, j)
	}
	slices.SortFunc(running, func(a, b *job) int { return cmp.Compare(a.seq, b.seq) })
	for _, j := range running {
		if j.again && s.renewing[j.id] != j && s.running[j.id] != j {
			continue // its track keeps the file it has, as it ends
		}
		st.Jobs = append(st.Jobs, Job{Track: j.track, State: TrackState{Kind: Downloading, Progress: -1}, Phase: j.phaseNow(),
			Again: s.renewing[j.id] == j})
	}
	bySeq := func(a, b queued) int { return cmp.Compare(a.seq, b.seq) }
	// In the order they download in (pick).
	slices.SortFunc(waiting, func(a, b queued) int {
		if a.job.Again != b.job.Again {
			if b.job.Again {
				return -1
			}
			return 1
		}
		return bySeq(a, b)
	})
	for _, q := range waiting[:min(len(waiting), max(maxJobs-len(st.Jobs), 0))] {
		st.Jobs = append(st.Jobs, q.job)
	}
	slices.SortFunc(failed, bySeq)
	for _, q := range failed[:min(len(failed), maxJobs)] {
		st.FailedJobs = append(st.FailedJobs, q.job)
	}
	// The tracks downloaded, the last first.
	slices.SortFunc(done, func(a, b *entry) int { return cmp.Compare(b.Seq, a.Seq) })
	s.tracks = make([]media.Track, len(done))
	for i, e := range done {
		s.tracks[i] = e.Track
		// The time it was asked for is when it joined the downloads
		// (#1249): an index of an older MixMusic holds it too.
		if !e.Added.IsZero() {
			s.tracks[i].Added = e.Added.UnixMilli()
		}
	}
	cols := make([]*Collection, 0, len(m.idx.Collections))
	for _, c := range m.idx.Collections {
		cols = append(cols, c)
	}
	slices.SortFunc(cols, func(a, b *Collection) int { return cmp.Or(b.Added.Compare(a.Added), cmp.Compare(a.ID, b.ID)) })
	for _, c := range cols {
		v := CollectionView{Collection: *c}
		for _, id := range c.Tracks {
			switch s.State(id).Kind {
			case Done:
				v.Kept++
			case Waiting, Downloading:
				v.Waiting++
			case Failed:
				v.Failed++
			}
		}
		// An album none of whose downloads is left, each removed or cancelled,
		// isn't downloaded: it would keep the music videos it was downloaded
		// as (AlbumTracks), with no download to remove for its songs.
		if c.Kind == "album" && v.Kept+v.Waiting+v.Failed == 0 {
			continue
		}
		s.byID[c.ID] = len(s.collections)
		s.collections = append(s.collections, v)
	}
	m.snap.Store(s)
	m.tellSoon()
}

// job is a download under way.
type job struct {
	id        string
	seq       int64
	track     media.Track
	recording *media.Track
	quality   string
	again     bool   // it plays meanwhile (again.go)
	language  string // the audio language it was asked in (#663)
	video     string
	ctx       context.Context
	cancel    context.CancelCauseFunc
	// done and size are how far it came, size -1 until known; phase is
	// what it does, which mu guards.
	done, size atomic.Int64
	phase      string
	// from is where the download went on from, in its part.
	from atomic.Int64
}

// progressed reports whether bytes came in the job.
func (j *job) progressed() bool { return j.done.Load() > j.from.Load() }

// progress is how far the job came, from 0 to 1, or -1 before its size is
// known.
func (j *job) progress() float64 {
	size := j.size.Load()
	if size <= 0 {
		return -1
	}
	return min(float64(j.done.Load())/float64(size), 1)
}

func (j *job) phaseNow() string { return j.phase }
