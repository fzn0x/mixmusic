package main

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings("playback", 40, (*shell).musicVideoSettings) }

// videoRows are the rows of Settings › Playback › Music videos, which
// register from their features' files.
const videoRows = "playback › Music videos"

// musicVideoSettings show the rows of music videos, in Settings ›
// Playback: their picture, and whether they show at all (#650).
func (s *shell) musicVideoSettings() {
	s.group(locales.VideosGroup(), func() { s.settingsOf(videoRows) })
}

// videoSwitch is toggle for a setting that shows videos. Turned on, it asks
// for the web view first: where there is none, nothing is saved, and the row,
// made again, is off and says why.
func (s *shell) videoSwitch(field func(*settings.Settings) *bool, label string) ui.Element {
	on := ui.NewSignal(*field(&s.set))
	return s.switchOf(on, label).OnChange(func() {
		if !on.Peek() || s.videoProblem() == "" {
			*field(&s.set) = on.Peek()
			s.save()
		}
		s.touch()
	})
}

func init() { addSettings(videoRows, 10, (*shell).showVideoRow) }

// showVideoRow shows the picture of music videos on the now playing page.
func (s *shell) showVideoRow() {
	desc := locales.VideosDesc()
	problem := s.videoMissing()
	if problem != "" {
		desc = problem
	}
	s.row(locales.VideosShow(), desc, func() {
		s.videoSwitch(func(st *settings.Settings) *bool { return &st.MusicVideos }, locales.VideosShow()).Key("music-videos").Disabled(problem != "")
	})
}

func init() { addSettings(videoRows, 12, (*shell).songVideoRow) }

// songVideoRow shows the music video of songs over their own sound (#686),
// off at first.
func (s *shell) songVideoRow() {
	desc := locales.VideosSongsDesc()
	problem := s.videoMissing()
	if problem != "" {
		desc = problem
	}
	s.row(locales.VideosSongs(), desc, func() {
		s.videoSwitch(func(st *settings.Settings) *bool { return &st.SongVideos }, locales.VideosSongs()).Key("song-videos").Disabled(problem != "")
	}, "song", "picture")
}

func init() { addSettings(videoRows, 15, (*shell).videoQualitySetting) }

// videoQualitySetting is the row of the pictures' quality, under the
// switch that shows them, which it follows.
func (s *shell) videoQualitySetting() { s.videoQualityRow(s.videoMissing() != "") }

// videoQualityRow chooses the height of the pictures of music videos
// (#602): Auto, or one of settings.VideoQualities, which the quality menu
// beside the video button chooses too.
func (s *shell) videoQualityRow(disabled bool) {
	labels := []string{locales.VideosQualityAuto()}
	first := labels[0]
	for _, n := range settings.VideoQualities {
		labels = append(labels, heightLabel(n))
		if n == s.set.MusicVideoQuality {
			first = heightLabel(n)
		}
	}
	chosen := ui.NewSignal(first)
	s.row(locales.VideosQuality(), locales.VideosQualityDesc(), func() {
		s.selectOf(chosen, labels).Key("video-quality").Style(s.lk.wideField(160)).Label(locales.VideosQuality()).Disabled(disabled).OnChange(func() {
			lines := 0
			if i := slices.Index(labels, chosen.Peek()); i > 0 {
				lines = settings.VideoQualities[i-1]
			}
			s.setVideoQuality(lines)
		})

	}, "resolution", "1080p", "4k")
}

func init() { addSettings(videoRows, 16, (*shell).meteredVideoQualityRow) }

// meteredVideoQualityRow chooses the height of the pictures of music videos
// over a metered connection, which on a phone is its mobile data (#1620): at
// first, as Video quality has it.
func (s *shell) meteredVideoQualityRow() {
	title, about := locales.VideosQualityMetered(), locales.VideosQualityMeteredAbout()
	if onPhone {
		title, about = locales.VideosQualityMobile(), locales.VideosQualityMobileAbout()
	}
	lines := append([]int{0}, settings.VideoQualitiesOnMetered...)
	if n := s.set.MusicVideoQualityOnMetered; !slices.Contains(lines, n) {
		// Chosen in the menu beside the video button.
		lines = slices.Insert(lines, 1, n)
		slices.SortFunc(lines[1:], func(a, b int) int { return b - a })
	}
	labels := make([]string, len(lines))
	for i, n := range lines {
		switch n {
		case 0:
			labels[i] = locales.VideosQualitySame()
		case settings.VideoSmallest:
			labels[i] = locales.VideosQualitySmallest()
		default:
			labels[i] = heightLabel(n)
		}
	}
	chosen := ui.NewSignal(labels[slices.Index(lines, s.set.MusicVideoQualityOnMetered)])
	s.row(title, about, func() {
		s.selectOf(chosen, labels).Key("video-quality-metered").Style(s.lk.wideField(260)).Label(title).Disabled(s.videoMissing() != "").OnChange(func() {
			s.setMeteredVideoQuality(lines[slices.Index(labels, chosen.Peek())])
		})
	}, "cellular", "metered", "hotspot", "resolution")
}
