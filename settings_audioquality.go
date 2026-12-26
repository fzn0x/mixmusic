package main

import (
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// Audio quality, in Settings › Playback (#1604): how many bits the streams
// of YouTube Music take, on any connection and on a metered one, as a
// phone's mobile data, and when they are asked for as the user's account,
// which High takes.

// qualityRows are the rows of Settings › Playback › Audio quality.
const qualityRows = "playback › Audio quality"

func init() {
	addSettings("playback", 15, (*shell).audioQualitySettings)
	addSettings(qualityRows, 10, (*shell).streamingQualityRow)
	addSettings(qualityRows, 20, (*shell).meteredQualityRow)
	addSettings(qualityRows, 90, (*shell).losslessHint)
}

// audioQualitySettings show the rows of the audio's quality.
func (s *shell) audioQualitySettings() {
	s.group(locales.AudioQualityTitle(), func() { s.settingsOf(qualityRows) })
}

// asksForHigh reports whether MixMusic can ask for High here, as the user's
// YouTube Music account: not on a phone, which runs no yt-dlp (#887), nor
// with YouTube Music off. High would be Normal by another name there.
func (s *shell) asksForHigh() bool { return !onPhone && s.set.YouTubeMusicOn }

// streamQualities are the qualities to choose from, the smallest first.
func (s *shell) streamQualities() []settings.Quality {
	if !s.asksForHigh() {
		return []settings.Quality{settings.QualitySaver, settings.QualityNormal}
	}
	return []settings.Quality{settings.QualitySaver, settings.QualityNormal, settings.QualityBest}
}

// shownQuality is q among streamQualities: QualityBest is the best there
// is, so Normal where MixMusic can't ask for High.
func (s *shell) shownQuality(q settings.Quality) settings.Quality {
	if q == settings.QualityBest && !s.asksForHigh() {
		return settings.QualityNormal
	}
	return q
}

// qualityName names a quality with about how many bits it takes on YouTube
// Music; "", over a metered connection, is Same as streaming.
func qualityName(q settings.Quality) string {
	switch q {
	case "":
		return locales.AudioQualitySame()
	case settings.QualitySaver:
		return locales.AudioQualityAt(locales.AudioQualitySaver(), 50)
	case settings.QualityNormal:
		return locales.AudioQualityAt(locales.AudioQualityNormal(), 130)
	}
	return locales.AudioQualityAt(locales.AudioQualityHigh(), 256)
}

// qualityAbout tells what a quality is on YouTube Music.
func qualityAbout(q settings.Quality) string {
	switch q {
	case settings.QualitySaver:
		return locales.AudioQualitySaverAbout()
	case settings.QualityNormal:
		return locales.AudioQualityNormalAbout()
	}
	return locales.AudioQualityHighAbout()
}

// qualitySelect chooses one of qualities, now at the one shown, and hands
// choose the one the user picks.
func (s *shell) qualitySelect(key, label string, qualities []settings.Quality, now settings.Quality, choose func(settings.Quality)) {
	names := make([]string, len(qualities))
	for i, q := range qualities {
		names[i] = qualityName(q)
	}
	chosen := ui.NewSignal(names[slices.Index(qualities, s.shownQuality(now))])
	s.selectOf(chosen, names).Style(style.Width(260)).Key(key).Label(label).OnChange(func() {
		choose(qualities[slices.Index(names, chosen.Peek())])
		s.save()
	})
}

// streamingQualityRow chooses the quality of the streams, tells what it is
// on YouTube Music, and what High waits for.
func (s *shell) streamingQualityRow() {
	title, qualities := locales.AudioQualityStreaming(), s.streamQualities()
	words := []string{"quality", "bitrate", "best"}
	for _, q := range qualities {
		words = append(words, qualityName(q), qualityAbout(q))
	}
	s.row(title, qualityAbout(s.shownQuality(s.set.Quality)), func() {
		s.qualitySelect("quality", title, qualities, s.set.Quality, func(q settings.Quality) { s.set.Quality = q })
	}, words...)
	if s.highWaits() {
		s.hint(locales.AudioQualityHighWaits(audioAsAccountTitle(), locales.AudioAsAccountEvery()))
	}
}

// highWaits reports whether High is chosen, on any connection or a metered
// one, while MixMusic doesn't ask for it, so that Normal plays: Play audio
// as your account isn't on Every track, or nobody is signed in to YouTube
// Music.
func (s *shell) highWaits() bool {
	return s.asksForHigh() && s.choosesHigh() && !s.givesHigh()
}

// givesHigh reports whether MixMusic asks for High where it is chosen: with
// Play audio as your account on Every track, while signed in to YouTube Music.
func (s *shell) givesHigh() bool { return s.set.AudioAsAccount && s.accounts().YouTube.SignedIn }

// choosesHigh reports whether the settings choose High, on any connection
// or a metered one.
func (s *shell) choosesHigh() bool {
	return s.set.Quality == settings.QualityBest || s.set.OnMetered() == settings.QualityBest
}

// meteredQualityRow chooses the quality of the streams over a metered
// connection, which on a phone is its mobile data: at first, as Streaming
// has it.
func (s *shell) meteredQualityRow() {
	title, about := locales.AudioQualityMetered(), locales.AudioQualityMeteredAbout()
	if onPhone {
		title, about = locales.AudioQualityMobile(), locales.AudioQualityMobileAbout()
	}
	qualities := append([]settings.Quality{""}, s.streamQualities()...)
	words := []string{"cellular", "metered", "hotspot", "bitrate"}
	for _, q := range qualities {
		words = append(words, qualityName(q))
	}
	s.row(title, about, func() {
		s.qualitySelect("metered-quality", title, qualities, s.set.OnMetered(), s.set.SetOnMetered)
	}, words...)
}

// losslessHint tells why there is no lossless choice here, and where
// lossless audio plays.
func (s *shell) losslessHint() { s.hint(locales.AudioQualityLossless()) }
