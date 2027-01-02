package app

// Skip silence (#552): the engine passes over the silences of the tracks
// it plays as Settings › Playback › Speed asks (audio.Engine.SetSilence),
// but while this computer follows the host of a listening room, whose
// guests keep every sample, in step with it. A cast device and Spotify's
// players play the audio themselves, every sample of it, and the engine
// plays a live stream as it's broadcast. The engine reads ahead in what is
// on this computer of a track to find whether a silence lasts to its end:
// a file of the computer reads it apart from the engine's reads.

import (
	"io"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// silenceOf is what the engine passes over of the silences of the tracks
// it plays, as s says.
func silenceOf(s settings.Settings) audio.Silence {
	switch {
	case !s.SkipSilence:
		return audio.SilenceKept
	case s.SkipSilenceEnds:
		return audio.SilenceAtEnds
	}
	return audio.SilenceSkipped
}

// applySilence has e, if any, pass over the silences s says: none while
// this computer follows a host (roomSettings).
func (a *App) applySilence(e *audio.Engine, s settings.Settings) {
	if e != nil {
		e.SetSilence(silenceOf(a.roomSettings(s)))
	}
}

// Ahead reads the file apart from the engine's reads, as audio.Ahead asks:
// all of it is there.
func (s fileSource) Ahead() (io.ReadSeekCloser, error) {
	info, err := s.Stat()
	if err != nil {
		return nil, err
	}
	return aheadFile{io.NewSectionReader(s.File, 0, info.Size()), s}, nil
}

// aheadFile is a read of a fileSource, of, apart from its own: its Close
// leaves the file open.
type aheadFile struct {
	*io.SectionReader
	of fileSource
}

func (aheadFile) Close() error { return nil }

// Part returns the part of the file that plays, whose end the silence
// lasts to.
func (f aheadFile) Part() (from, to time.Duration) { return f.of.Part() }

var _ audio.Ahead = fileSource{}
