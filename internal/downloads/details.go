package downloads

// The details of the episodes downloaded (#683): the app keeps each
// downloaded episode's details, its description with its chapters, beside
// its audio, as "audio/<video ID>.details.json", so that they show offline,
// after a restart too. They move with the folder, and go with the audio,
// as the lyrics of a song do (lyrics.go).

import (
	"path/filepath"
	"strings"

	"github.com/fzn0x/mixmusic/internal/store"
)

// detailsExt ends the name of the file of a video's details, in place of
// its audio's extension.
const detailsExt = ".details.json"

// detailsOf is the path in the folder of the details of the audio at p, a
// path in the folder too, as "audio/<video ID>.webm".
func detailsOf(p string) string { return strings.TrimSuffix(p, filepath.Ext(p)) + detailsExt }

// DetailsFile returns the file that keeps the details of a video
// downloaded, beside its audio, whether it's there or not, and whether
// the downloads hold the video's audio: "" when they don't.
func (s *Snapshot) DetailsFile(video string) (string, bool) {
	p, ok := s.VideoFile(video)
	if !ok {
		return "", false
	}
	return strings.TrimSuffix(p, filepath.Ext(p)) + detailsExt, true
}

// WriteDetails writes data, the details of a video, beside its audio, as
// DetailsFile names it, and reports whether the downloads hold that audio:
// when they don't, or once they closed, nothing is written.
func (m *Manager) WriteDetails(video string, data []byte) (bool, error) {
	return m.writeBeside(video, detailsOf, data)
}

// writeBeside writes data to the file beside the audio of video that name
// names, as detailsOf does, while the downloads hold that audio and
// haven't closed, and reports whether it did. It holds mu throughout, so
// that the audio removed meanwhile doesn't leave the file behind
// (dropVideo), nor the downloads closed have it written after.
func (m *Manager) writeBeside(video string, name func(string) string, data []byte) (bool, error) {
	if m == nil {
		return false, nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	f, ok := m.idx.Files[video]
	if !ok || m.ctx.Err() != nil {
		return false, nil
	}
	return true, store.WriteFile(filepath.Join(m.dir, filepath.FromSlash(name(f.Path))), data)
}
