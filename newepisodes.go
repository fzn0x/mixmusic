package main

// New episodes in Library › Podcasts (#647): the episodes that came out
// since MixMusic first checked their show, which the app checks for
// (internal/app/newepisodes.go), and the count of each show's on its
// tile.

import (
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// newEpisodesShown returns the new episodes not played, the newest first,
// read again once they or where episodes were left changed.
func (s *shell) newEpisodesShown() []media.Track {
	l := &s.podcasts
	col := s.svc.Collection
	if v, at := col.NewEpisodesVersion(), col.PositionsVersion(); !l.newRead || l.newAt != v || l.newPlaces != at {
		l.newRead, l.newAt, l.newPlaces = true, v, at
		l.news = col.NewEpisodes()
	}
	return l.news
}

// newCountOf is how many new episodes of the show id the user hasn't
// played, which its tile shows.
func (s *shell) newCountOf(id string) int {
	n := 0
	for _, t := range s.newEpisodesShown() {
		if t.Episode != nil && t.Episode.Show.ID == id {
			n++
		}
	}
	return n
}

// newEpisodesSection lists the new episodes not played, under their
// title, while there are any; it has the shows checked, as Library ›
// Podcasts shows, app.NewEpisodesStale after the last check.
func (s *shell) newEpisodesSection() {
	s.svc.Collection.CheckNewEpisodes(app.NewEpisodesStale)
	news := s.newEpisodesShown()
	if len(news) == 0 {
		return
	}
	s.sectionTitle(locales.PodcastsNewEpisodes())
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Column().Margin(0, 0, 48).Children(func() {
		s.episodeList("new-episodes", news, episodeListOptions{show: true})
	})
}
