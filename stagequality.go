package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
)

// The quality of what plays, as the full-screen lyrics (lyricsstage.go) tell
// it under the artist (#1605).

// stageQuality is a line with the quality of the track playing, in the
// stage's quieter ink, which tells all that is known of it as the pointer
// rests on it, and to a screen reader. It changes with what plays, and makes
// nothing while the quality isn't known, as while a track loads: the column
// it is in then has no gap for it.
func (s *shell) stageQuality() {
	ui.DynamicOn(s.qualityPlaying, func(q app.AudioQuality) {
		words := stageQualityWords(q)
		if words == "" {
			return
		}
		all := q.Long()
		ui.Text(words).Key("stage-quality").Label(all).Tooltip(all).
			Style(style.FontSize(s.lk.captionSize()), style.TextColor(stageDim), style.MaxLines(1))
	})
}

// followQuality tells the views, until the call it returns, as the quality of
// what plays changes.
func (s *shell) followQuality() func() {
	return s.svc.Player.WatchQuality(func() { s.update(func() { s.qualityVer.Set(s.qualityVer.Peek() + 1) }) })
}

// qualityPlaying is the quality of the entry of the queue that plays, for a
// view to follow: the zero AudioQuality while it isn't known, or is still the
// one of the track before.
func (s *shell) qualityPlaying() app.AudioQuality {
	s.qualityVer.Get()
	q, of := s.svc.Player.NowQuality()
	if cur, ok := s.play.Get().Current(); !ok || cur.Track.ID != of {
		return app.AudioQuality{}
	}
	return q
}

// stageQualityWords are q's short words, and the codec of a lossless one,
// which they leave out: "Lossless 24/96 · FLAC", "Opus 130 kbit/s".
func stageQualityWords(q app.AudioQuality) string {
	words := q.Short()
	if !q.Lossless() || q.Codec == "" || q.Channels == 6 || q.Device != "" {
		return words
	}
	name := q.Codec
	if name == "PCM" && q.Container != "" {
		// A WAV or an AIFF file, by the name listeners know.
		name = q.Container
	}
	return words + " · " + name
}
