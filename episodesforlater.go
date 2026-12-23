package main

// Episodes for later (#647): signed in to YouTube Music, Library ›
// Podcasts lists the account's Episodes for later, and a card opens its
// own New episodes; an episode's menu saves it for later there, or takes
// it out (internal/app/episodesforlater.go).

import (
	"context"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// laterKey is the key of the episodes saved for later, as fetched.
const laterKey = "youtube:later"

// youtubeNewEpisodesCard is the card of YouTube Music's own New episodes,
// signed in there, which opens its list.
func (s *shell) youtubeNewEpisodesCard() {
	open, _ := s.artTile("youtube-new-episodes", nil, locales.PodcastsNewEpisodes(), sourceName(media.SourceYouTube),
		media.SourceYouTube, false, false, false, nil)
	if open {
		s.navigate(playlistPath(media.ID(media.SourceYouTube, app.YouTubeNewEpisodesID)))
	}
}

// laterEpisodes returns the episodes saved for later on YouTube Music,
// asked for once, while the user is signed in there.
func (s *shell) laterEpisodes() *loaded[[]media.Track] {
	return wholeList(s, laterKey, s.svc.Collection.EpisodesForLater)
}

// episodesForLater lists the episodes saved for later on YouTube Music,
// under their title, while there are any.
func (s *shell) episodesForLater() {
	later := s.laterEpisodes()
	list := later.shown()
	if len(list) == 0 {
		return
	}
	s.sectionTitle(locales.PodcastsEpisodesForLater())
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Column().Margin(0, 0, 48).Children(func() {
		s.episodeList("episodes-for-later", list, episodeListOptions{show: true})
	})
}

// laterItem is the item of an episode's menu that saves it for later on
// YouTube Music, or takes it out of those saved: for YouTube Music's
// episodes, signed in there.
func (s *shell) laterItem(m *ui.Menu, t media.Track) {
	if t.Source != media.SourceYouTube || !t.IsEpisode() || !s.accounts().YouTube.SignedIn {
		return
	}
	later := s.laterEpisodes()
	saved := false
	for _, x := range later.shown() {
		if x.ID == t.ID {
			saved = true
		}
	}
	label := locales.PodcastsSaveForLater()
	if saved {
		label = locales.PodcastsRemoveFromSaved()
	}
	m.Item(label).OnClick(func() {
		s.saveForLater(t, !saved)
	})
}

// saveForLater saves an episode for later on YouTube Music, or takes it
// out, beside the main thread, and reads the list again once it did.
func (s *shell) saveForLater(t media.Track, on bool) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		err := s.svc.Collection.SetSavedForLater(ctx, t, on)
		s.update(func() {
			switch {
			case err != nil:
				s.notes = append(s.notes, noticeOf(err))
				return
			case on:
				s.notes = append(s.notes, notice(locales.PodcastsSavedForLater(t.Title)))
			default:
				s.notes = append(s.notes, notice(locales.PodcastsRemovedFromSaved(t.Title)))
			}
			s.laterChanged(t, on)
		})
	}()
}

// laterChanged writes into the episodes saved for later, as fetched, that
// t was saved or taken out, rather than read the list again, which
// YouTube Music may answer as it was a moment before; a list still on its
// way, or that failed, is asked for again.
func (s *shell) laterChanged(t media.Track, on bool) {
	l, ok := s.loads[laterKey].(*loaded[[]media.Track])
	switch {
	case !ok:
	case !l.done || !listCame(l.err):
		s.refetch(laterKey)
	default:
		later := slices.DeleteFunc(slices.Clone(l.value), func(x media.Track) bool { return x.ID == t.ID })
		if on {
			later = slices.Insert(later, 0, t)
		}
		l.value = later
	}
}
