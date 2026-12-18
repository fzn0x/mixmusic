package downloads

// The lyrics of the downloads (#550): the app keeps each downloaded song's
// lyrics beside its audio, as "audio/<video ID>.lyrics.json", so that they
// show offline, after a restart too. They move with the folder, and go
// with the audio. Options.Done tells the app of each download done, to
// look them up.

import (
	"path"
	"path/filepath"
	"strings"
)

// lyricsExt ends the name of the file of a video's lyrics, in place of
// its audio's extension.
const lyricsExt = ".lyrics.json"

// lyricsOf is the path in the folder of the lyrics of the audio at p, a
// path in the folder too, as "audio/<video ID>.webm".
func lyricsOf(p string) string { return strings.TrimSuffix(p, path.Ext(p)) + lyricsExt }

// LyricsFile returns the file that keeps the lyrics of a video downloaded,
// beside its audio, whether it's there or not, and whether the downloads
// hold the video's audio: "" when they don't.
func (s *Snapshot) LyricsFile(video string) (string, bool) {
	p, ok := s.VideoFile(video)
	if !ok {
		return "", false
	}
	return strings.TrimSuffix(p, filepath.Ext(p)) + lyricsExt, true
}

// WriteLyrics writes data, the lyrics of a video, beside its audio, as
// LyricsFile names it, and reports whether the downloads hold that audio:
// when they don't, or once they closed, nothing is written.
func (m *Manager) WriteLyrics(video string, data []byte) (bool, error) {
	return m.writeBeside(video, lyricsOf, data)
}
