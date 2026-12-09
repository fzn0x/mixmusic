package downloads

// The details of the episodes downloaded (#683): the app keeps each
// downloaded episode's details, its description with its chapters, beside
// its audio, as "audio/<video ID>.details.json", so that they show offline,
// after a restart too. They move with the folder, and go with the audio,
// as the lyrics of a song do (lyrics.go).

import (
	"path/filepath"
	"strings"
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
