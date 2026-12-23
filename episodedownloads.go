package main

// Downloaded episodes (#683): Library › Podcasts lists the episodes of
// YouTube Music downloaded, which play from their files, offline too, and
// each episode's menu and row, and a show's page, download them on the
// queue songs use (downloads.go). Delete once played is in Settings ›
// Playback › Downloads.

import (
	"cmp"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/downloads"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(downloadRows, 40, (*shell).deletePlayedRow) }

// deletePlayedRow is the switch Delete once played: a downloaded episode
// goes once it counts as played. Turned on, it removes those played
// already.
func (s *shell) deletePlayedRow() {
	s.row(locales.DownloadDeletePlayedTitle(), deviceWords(locales.DownloadDeletePlayedDesc, locales.DownloadDeletePlayedDescDevice), func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.DeletePlayedEpisodes).Label(locales.DownloadDeletePlayedTitle()).Changed() {
			s.save()
			if s.set.DeletePlayedEpisodes {
				s.svc.Downloads.RemovePlayed()
			}
		}
	}, "podcast episode played remove")
}

// downloadedEpisodes returns the episodes downloaded, the newest first by
// the day they came out, then by title: made again only once the
// downloads change.
func (s *shell) downloadedEpisodes() []media.Track {
	l := &s.podcasts
	if v := s.kept.Version(); !l.downloadedOK || l.downloadedAt != v {
		l.downloadedOK, l.downloadedAt = true, v
		l.downloaded = nil
		for _, t := range s.kept.Tracks() {
			if t.IsEpisode() {
				l.downloaded = append(l.downloaded, t)
			}
		}
		slices.SortStableFunc(l.downloaded, func(a, b media.Track) int {
			return cmp.Or(-strings.Compare(episodeReleased(a), episodeReleased(b)), compareText(a.Title, b.Title))
		})
	}
	return l.downloaded
}

// downloadedEpisodesSection lists the episodes downloaded, under their
// title, while there are any, with the tools of a list of episodes: a
// search, and the sort by the day released, the title or the length.
func (s *shell) downloadedEpisodesSection() {
	episodes := s.downloadedEpisodes()
	if len(episodes) == 0 {
		return
	}
	s.sectionTitle(locales.DownloadsPodcastsTitle())
	view := s.trackToolsWith("downloaded-episodes", "list", episodes, trackToolsOptions{episodes: true, reverse: true})
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Column().Margin(0, 0, 48).Children(func() {
		s.episodeList("downloaded-episodes-list", view.tracks, episodeListOptions{show: true, empty: locales.DownloadsNoMatch(s.searching("downloaded-episodes"))})
	})
}

// downloadEpisodes downloads the episodes of a show's page that aren't
// downloaded yet, those of YouTube Music, on the queue songs use, with the
// same wait for a metered connection and for the network.
func (s *shell) downloadEpisodes(episodes []media.Track) {
	todo := s.episodesToDownload(episodes)
	if len(todo) == 0 {
		return
	}
	s.confirmDownload(todo, func() {
		s.svc.Downloads.Add(todo)
		msg := locales.DownloadsStartingEpisodes(len(todo))
		if len(todo) == 1 {
			msg = locales.DownloadsStartingTrack(todo[0].Title)
		}
		s.notes = append(s.notes, notice(msg))
	})
}

// episodesToDownload are the episodes of episodes that download and aren't
// downloaded, nor waiting to be: Spotify's play only from Spotify.
func (s *shell) episodesToDownload(episodes []media.Track) []media.Track {
	var todo []media.Track
	for _, t := range s.downloadableOf(episodes) {
		if s.kept.State(t.ID).Kind == downloads.None {
			todo = append(todo, t)
		}
	}
	return todo
}

// withEpisodeDownloads adds Download episodes to the menu of a show's
// page: the episodes the page lists that aren't downloaded.
func (s *shell) withEpisodeDownloads(menu func(m *ui.Menu), episodes []media.Track) func(m *ui.Menu) {
	return func(m *ui.Menu) {
		menu(m)
		n := len(s.episodesToDownload(episodes))
		if n == 0 {
			return
		}
		m.Separator()
		m.Item(locales.PodcastsDownloadEpisodes(n)).OnClick(func() {
			s.downloadEpisodes(episodes)
		})
	}
}
