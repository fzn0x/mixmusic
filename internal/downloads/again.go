package downloads

import (
	"fmt"
	"log"
	"slices"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/stream"
)

// A track downloaded can be downloaded again in another quality (#1618): it
// plays from the file it has until the new one is whole, which then takes its
// place, and keeps it when the download fails, or is cancelled. The new file
// has a name of its own, as the one before may be open, which Windows lets
// nothing take the name of.

// The qualities of a download.
const (
	best   = string(stream.QualityBest)
	normal = string(stream.QualityNormal)
	saver  = string(stream.QualitySaver)
)

// high reports whether itag is a format YouTube gives an account with Premium
// alone, of about 256 kbit/s: Opus or AAC-LC.
func high(itag int) bool { return itag == 774 || itag == 141 }

// minHigh is the bitrate, in kbit/s, from which audio is of what YouTube gives
// an account with Premium, about 256: the best it gives everyone is about 130.
const minHigh = 200

// rank orders the qualities, one unknown lowest.
func rank(quality string) int { return slices.Index([]string{saver, normal, best}, quality) }

// asked is the quality the audio of f was found in, as YouTube has the track:
// "" for one of the offline cache's, or of before, that doesn't tell.
func (f *file) asked() string {
	if f.Found == "" && !f.Cached && f.Quality != best {
		return f.Quality
	}
	return f.Found
}

// quality is the quality of the audio of f, as its bitrate tells, but that a
// quiet song takes fewer bits in High, whose formats tell it, and when asked for
// in better than data saver: "" when nothing tells.
func (f *file) quality() string {
	asked := f.asked()
	switch {
	case high(f.Itag):
		return best
	case f.Bitrate == 0:
		return asked
	case f.Bitrate >= minHigh:
		return best
	case f.Bitrate >= minBest, rank(asked) >= rank(normal), !f.Cached && f.Quality == best:
		return normal
	}
	return saver
}

// gains reports whether the audio of f would come in the quality to if it was
// downloaded again, unless it did already, as YouTube has the track, or came in
// another language.
func (f *file) gains(to string) bool {
	return f.quality() != "" && f.quality() != to && f.asked() != to && f.Not != to
}

// original is file.Track of a video's original audio.
const original = "original"

// losesDub reports whether s, found of the audio asked for in language to take
// the place of the file old, is the original audio of the video of rec, and old
// is another of its tracks, or may be, as a file of before doesn't tell: a song
// has one alone, and so does an official music video.
func losesDub(old *file, s stream.Stream, language string, rec media.Track) bool {
	if old == nil || language == "" || s.Track != "" || old.Track == original {
		return false
	}
	return old.Track != "" || rec.IsEpisode() || rec.Video && rec.VideoType != media.VideoOfficial
}

// otherAudio has the track e, of id, which YouTube has no audio of in its
// language in the quality it downloads again in, keep the file it has. Its
// caller holds mu.
func (m *Manager) otherAudio(id string, e *entry) {
	log.Printf("mixmusic: %s keeps its download: %v", id, errOriginal)
	if f := m.idx.Files[e.video()]; f != nil {
		c := *f // a snapshot shares f
		c.Not = e.Again
		m.idx.Files[e.video()] = &c
	}
	m.keepAsIs(id, e)
}

// Quality is the quality of the audio of k: "best", "normal" or "saver", or ""
// when it isn't known.
func (k Kept) Quality() string {
	if k.file == nil {
		return ""
	}
	return k.file.quality()
}

// Gains reports whether the track of k, downloaded again in the quality to,
// comes in another than it has: not one YouTube gave no other audio of. Nothing
// goes from High to Normal for having asked for High, which is what better
// tells: then only what is below to counts.
func (k Kept) Gains(to string, better bool) bool {
	return k.file != nil && k.file.gains(to) && (!better || rank(k.file.quality()) < rank(to))
}

// Gaining returns the tracks downloaded that Gains is true of, but those that
// download again already, or that hides, if set, tells don't download, one for
// each file, the last downloaded first, and how many bytes their files take.
func (s *Snapshot) Gaining(to string, better bool, hides func(media.Track) bool) (tracks []media.Track, bytes int64) {
	if s == nil {
		return nil, 0
	}
	seen := map[string]bool{}
	for _, t := range s.tracks {
		k := s.kept[t.ID]
		if _, again := s.Again(t.ID); again || seen[k.Audio] || !k.Gains(to, better) {
			continue
		}
		if hides != nil && (hides(t) || hides(k.Track)) {
			continue
		}
		seen[k.Audio] = true
		tracks = append(tracks, t)
		bytes += k.file.Bytes
	}
	return tracks, bytes
}

// Again returns where the download of a track downloaded before is, as it
// downloads again, and whether it does: State tells that it plays meanwhile.
func (s *Snapshot) Again(trackID string) (TrackState, bool) {
	if s == nil {
		return TrackState{}, false
	}
	if j, ok := s.renewing[trackID]; ok {
		return TrackState{Kind: Downloading, Progress: j.progress()}, true
	}
	st, ok := s.again[trackID]
	return st, ok
}

// JobState returns where the download of a track that Status lists is: Again's,
// or State's.
func (s *Snapshot) JobState(trackID string) TrackState {
	if st, ok := s.Again(trackID); ok {
		return st
	}
	return s.State(trackID)
}

// Again downloads tracks downloaded before again, in quality, and returns how
// many: they play from the files they have until then.
func (m *Manager) Again(quality string, trackIDs ...string) int {
	if m == nil || rank(quality) < 0 {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, id := range trackIDs {
		e, ok := m.idx.Tracks[id]
		if !ok || !m.done(e) || e.Again == quality && e.Failed == "" {
			continue
		}
		if j := m.jobs[id]; j != nil {
			j.cancel(errHeld)
		}
		e.Again, e.Failed, e.Reason = quality, "", ""
		delete(m.tries, id)
		delete(m.nextAt, id)
		n++
	}
	m.wake()
	m.changed()
	return n
}

// KeepAsIs has tracks that download again keep the files they have.
func (m *Manager) KeepAsIs(trackIDs ...string) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, id := range trackIDs {
		if e, ok := m.idx.Tracks[id]; ok && m.renews(e) {
			m.keepAsIs(id, e)
		}
	}
	m.changed()
}

// keepAsIs is KeepAsIs of the track e, of id, which downloads again. Its caller
// holds mu.
func (m *Manager) keepAsIs(id string, e *entry) {
	e.Again, e.Failed, e.Reason = "", "", ""
	delete(m.tries, id)
	delete(m.nextAt, id)
	if j := m.jobs[id]; j != nil {
		j.cancel(errKept)
	} else {
		m.tidy(e.video())
	}
}

// renews reports whether e downloads again, or waits to, or failed to, while it
// plays. Its caller holds mu.
func (m *Manager) renews(e *entry) bool { return e.Again != "" && m.done(e) }

// nameFor is the path in the folder that the audio of video, of the container
// format, gets: "audio/<video>.webm", unless that is the file it plays from, or
// one that is still to go, else "audio/<video>.2.webm" and so on, which is no
// name of the offline cache's, in whose folder the downloads may be.
func (m *Manager) nameFor(video, format string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	taken := func(p string) bool {
		f := m.idx.Files[video]
		return f != nil && sameFileName(f.Path, p) || slices.ContainsFunc(m.idx.Pending, func(q string) bool { return sameFileName(q, p) })
	}
	name := "audio/" + video + extension(format)
	for n := 2; taken(name); n++ {
		name = fmt.Sprintf("audio/%s.%d%s", video, n, extension(format))
	}
	return name
}

// replace takes in f in place of old, the file the audio of video played from,
// for every track that plays it. A song that is playing from old goes on in it:
// ServeReplaced serves it, and it goes at the next start. Its caller holds mu.
func (m *Manager) replace(video string, old, f *file, playing bool) {
	for _, e := range m.idx.Tracks {
		if e.video() == video && e.Again == f.Quality {
			e.Again, e.Quality, e.Failed, e.Reason = "", f.Quality, "", ""
		}
	}
	if old == nil || old.Path == f.Path {
		return
	}
	if playing {
		if m.replaced == nil {
			m.replaced = map[string][]*file{}
		}
		m.replaced[video] = append(m.replaced[video], old)
		m.idx.Pending = append(m.idx.Pending, old.Path)
		return
	}
	m.remove(old.Path)
}
