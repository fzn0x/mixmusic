package main

// A show's page lists its episodes the newest first, or the oldest first,
// with those played or not, and finds them by the words typed (#647). The
// oldest first, and a search, load every page of the show first: its pages
// come the newest first.

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// episodeView is how a show's page lists its episodes, which it keeps
// while MixMusic runs: the oldest first, and the words searched. Hide
// played is the settings', of every show.
type episodeView struct {
	oldest bool
	query  string
}

// viewOf returns how the page of key lists its episodes.
func (s *shell) viewOf(key string) *episodeView {
	if s.podcasts.views == nil {
		s.podcasts.views = map[string]*episodeView{}
	}
	v := s.podcasts.views[key]
	if v == nil {
		v = &episodeView{}
		s.podcasts.views[key] = v
	}
	return v
}

// wantsAll reports whether the view lists every episode of the show: the
// oldest first, or a search.
func (v *episodeView) wantsAll() bool { return v.oldest || strings.TrimSpace(v.query) != "" }

// shownEpisodes are the episodes of e the view lists, played tells, with
// hide played: those that match its words, in its order.
func shownEpisodes(e []media.Track, v *episodeView, hidePlayed bool, played func(media.Track) bool) []media.Track {
	query := strings.TrimSpace(v.query)
	shown := make([]media.Track, 0, len(e))
	for _, t := range e {
		if hidePlayed && played(t) {
			continue
		}
		if query != "" && !library.Matches(episodeWords(t), query) {
			continue
		}
		shown = append(shown, t)
	}
	if v.oldest {
		slices.Reverse(shown)
	}
	return shown
}

// episodeWords are the words of an episode a search of its show reads:
// its title and its description.
func episodeWords(t media.Track) string {
	if t.Episode == nil || t.Episode.Description == "" {
		return t.Title
	}
	return t.Title + " " + t.Episode.Description
}

// loadAllEpisodes reads the show's next page, while the view wants every
// episode and the show has more, one page at a time, as each frame after
// one comes in asks for the next. A page that fails stops it, until Load
// more reads it again.
func (s *shell) loadAllEpisodes(e *episodePages, v *episodeView, show media.Ref) {
	if v.wantsAll() && e.more != "" && !e.loading && !e.failed {
		s.loadMoreEpisodes(e, show)
	}
}

// episodeTools are the tools above a show's episodes: their order, Hide
// played, and the search of their words.
func (s *shell) episodeTools(c *ui.Context, key string, v *episodeView) {
	k := &s.lk
	ui.Row(c.Key(key+"-tools")).Gap(12).Wrap().AlignItems(ui.Center).Margin(0, 0, 16).Children(func() {
		s.filterBox(c, key+"-search", locales.PodcastsSearchEpisodes(), locales.PodcastsSearchEpisodes(), &v.query, false, func() { v.query = "" })
		way, glyph := locales.LibrarySortNewest(), "sort-down"
		if v.oldest {
			way, glyph = locales.LibrarySortOldest(), "sort-up"
		}
		b := s.buttonBase(c.Key(key + "-order")).Height(36).PaddingX(12).Gap(6).Radius(k.round(36)).Label(way).Cursor(ui.CursorPointer)
		if b.Hovered() {
			b.Background(k.hover)
		}
		if b.Clicked() {
			v.oldest = !v.oldest
		}
		b.Children(func() {
			ui.Icon(c, icon(glyph)).FontSize(16).TextColor(k.text)
			ui.Text(c, way).FontSize(k.smallSize()).TextColor(k.text).SingleLine()
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, locales.PodcastsHidePlayed()).FontSize(k.smallSize())
			if s.switchOf(c.Key(key+"-hide-played"), &s.set.HidePlayedEpisodes).Label(locales.PodcastsHidePlayed()).Changed() {
				s.save()
			}
		})
	})
}

// podcastEpisodes lists the episodes of a show's page as its view has
// them, under its tools: while the oldest first waits for every page, a
// line that says so, and while a search does, its matches so far.
func (s *shell) podcastEpisodes(c *ui.Context, key string, pages *episodePages, show media.Ref) {
	k := &s.lk
	v := s.viewOf(key)
	s.loadAllEpisodes(pages, v, show)
	if len(pages.episodes) > 0 {
		s.episodeTools(c, key, v)
	}
	waiting := v.wantsAll() && pages.more != "" && !pages.failed
	if waiting && v.oldest {
		ui.Text(c, locales.PodcastsLoadingRest()).FontSize(k.smallSize()).TextColor(k.muted)
		return
	}
	shown := shownEpisodes(pages.episodes, v, s.set.HidePlayedEpisodes, s.episodePlayed)
	empty := locales.PodcastsNoEpisodes()
	switch {
	case strings.TrimSpace(v.query) != "":
		empty = locales.PodcastsNoMatch()
	case s.set.HidePlayedEpisodes && len(pages.episodes) > 0:
		empty = locales.PodcastsNothingUnplayed()
	}
	o := episodeListOptions{empty: empty}
	if len(shown) != len(pages.episodes) || v.oldest {
		// The queue goes on from the show, whatever the list shows.
		o.all = pages.episodes
	}
	s.episodeList(c, "episodes", shown, o)
	if waiting {
		ui.Text(c, locales.PodcastsLoadingRest()).FontSize(k.smallSize()).TextColor(k.muted).Margin(12, 0, 0)
	}
}
