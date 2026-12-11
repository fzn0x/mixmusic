package main

import (
	"strconv"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// fileLoudnessLine tells how loud a file on this computer plays (#923):
// as its ReplayGain or R128 tags tell, or as MixMusic measured it, at its
// album's loudness when it plays within its album, and what Even loudness
// makes of it; or that MixMusic measures it, or has no measure of it. ok
// is false for a track that plays from no file of this computer's music.
func fileLoudnessLine(t media.Track, info app.TrackInfo) (line string, ok bool) {
	if t.Source != media.SourceFile && (info.File == nil || info.File.Kind != app.FileOwn) {
		return "", false
	}
	if !info.Measured {
		if info.Measuring {
			return locales.TrackInfoMeasuring(), true
		}
		return locales.TrackInfoNoMeasure(), true
	}
	var measure string
	switch info.LoudnessFrom {
	case localfiles.FromReplayGain:
		measure = locales.TrackInfoTagReplayGain(lkfs(info.LKFS))
	case localfiles.FromR128:
		measure = locales.TrackInfoTagR128(lkfs(info.LKFS))
	default:
		measure = locales.TrackInfoOwnMeasure(lkfs(info.LKFS))
	}
	if info.AlbumLevel {
		measure = locales.TrackInfoAlbumLevel(measure, lkfs(info.AlbumLKFS))
	}
	var even string
	switch {
	case !info.EvenLoudness:
		even = locales.TrackInfoEvenOff()
	case info.Trim < -0.05:
		even = locales.TrackInfoEvenDown(strconv.FormatFloat(-info.Trim, 'f', 1, 64))
	case info.Trim > 0.05:
		even = locales.TrackInfoEvenUp(strconv.FormatFloat(info.Trim, 'f', 1, 64))
	default:
		even = locales.TrackInfoEvenLeave(lkfs(info.LoudnessLevel))
	}
	return locales.TrackInfoMeasureEven(measure, even), true
}
