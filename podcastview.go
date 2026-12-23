package main

// A show's page lists its episodes the newest first, or the oldest first,
// with those played or not, and finds them by the words typed (#647). The
// oldest first, and a search, load every page of the show first: its pages
// come the newest first.

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// episodeView is how a show's page lists its episodes, which it keeps
// while MixMusic runs: the oldest first, and the words searched. Hide
// played is the settings', of every show.
type episodeView struct {
	oldest *ui.Signal[bool]
	query  *ui.Signal[string]
}

// viewOf returns how the page of key lists its episodes.
func (s *shell) viewOf(key string) *episodeView {
	if s.podcasts.views == nil {
		s.podcasts.views = map[string]*episodeView{}
	}
	v := s.podcasts.views[key]
	if v == nil {
		v = &episodeView{oldest: ui.NewSignal(false), query: ui.NewSignal("")}
		s.podcasts.views[key] = v
	}
	return v
}

// wantsAll reports whether the view lists every episode of the show: the
// oldest first, or a search.
func (v *episodeView) wantsAll() bool {
	return v.oldest.Get() || strings.TrimSpace(v.query.Get()) != ""
}

// shownEpisodes are the episodes of e the view lists, played tells, with
// hide played: those that match its words, in its order.
func shownEpisodes(e []media.Track, v *episodeView, hidePlayed bool, played func(media.Track) bool) []media.Track {
	query := strings.TrimSpace(v.query.Get())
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
	if v.oldest.Get() {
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
// episode and the show has more, one page at a time, as each page that
// comes in asks for the next. A page that fails stops it, until Load more
// reads it again.
func (s *shell) loadAllEpisodes(e *episodePages, v *episodeView, show media.Ref) {
	if v.wantsAll() && e.more != "" && !e.loading && !e.failed {
		s.loadMoreEpisodes(e, show)
	}
}

// episodeTools are the tools above a show's episodes: their order, Hide
// played, and the search of their words.
func (s *shell) episodeTools(key string, v *episodeView) {
	k := &s.lk
	ui.Row().Key(key+"-tools").Style(style.Gap(12), style.Wrap(true), style.Align(style.Center), style.Margin(0, 0, 16)).Children(func() {
		s.filterBox(key+"-search", locales.PodcastsSearchEpisodes(), locales.PodcastsSearchEpisodes(), v.query, false, func() { v.query.Set("") })
		b := s.buttonBase().Key(key+"-order").Style(style.Height(36), style.Padding(0, 12, 0, 12), style.Gap(6), style.Radius(k.round(36)), style.Cursor(style.CursorPointer),
			s.hover(style.Background(k.hover))).Label(func() string {
			if v.oldest.Get() {
				return locales.LibrarySortOldest()
			}
			return locales.LibrarySortNewest()
		})
		b.OnClick(func() {
			v.oldest.Set(!v.oldest.Peek())
		})
		b.Children(func() {
			way := func(label, glyph string) func() {
				return func() {
					ui.Icon(icon(glyph)).Style(style.FontSize(16), style.TextColor(k.text))
					ui.Text(label).Style(style.FontSize(k.smallSize()), style.TextColor(k.text), style.SingleLine(true))
				}
			}
			ui.Show(v.oldest, way(locales.LibrarySortOldest(), "sort-up"), way(locales.LibrarySortNewest(), "sort-down"))
		})
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Text(locales.PodcastsHidePlayed()).Style(style.FontSize(k.smallSize()))
			s.toggle(func(st *settings.Settings) *bool { return &st.HidePlayedEpisodes }, locales.PodcastsHidePlayed()).Key(key + "-hide-played")
		})
	})
}

// podcastEpisodes lists the episodes of a show's page as its view has
// them, under its tools: while the oldest first waits for every page, a
// line that says so, and while a search does, its matches so far. The
// tools stay as the list follows them and the pages that come in.
func (s *shell) podcastEpisodes(key string, pages *episodePages, show media.Ref) {
	k := &s.lk
	v := s.viewOf(key)
	if len(pages.episodes) > 0 {
		s.episodeTools(key, v)
	}
	// The oldest first and a search read every page of the show.
	pages.again = func() { s.loadAllEpisodes(pages, v, show) }
	ui.Watch(v.wantsAll, func(want, _ bool) {
		if want {
			pages.again()
		}
	})
	ui.Dynamic(func() {
		pages.ver.Get()
		waiting := v.wantsAll() && pages.more != "" && !pages.failed
		if waiting && v.oldest.Get() {
			ui.Text(locales.PodcastsLoadingRest()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			return
		}
		shown := shownEpisodes(pages.episodes, v, s.set.HidePlayedEpisodes, s.episodePlayed)
		empty := locales.PodcastsNoEpisodes()
		switch {
		case strings.TrimSpace(v.query.Get()) != "":
			empty = locales.PodcastsNoMatch()
		case s.set.HidePlayedEpisodes && len(pages.episodes) > 0:
			empty = locales.PodcastsNothingUnplayed()
		}
		o := episodeListOptions{empty: empty}
		if len(shown) != len(pages.episodes) || v.oldest.Get() {
			// The queue goes on from the show, whatever the list shows.
			o.all = pages.episodes
		}
		s.episodeList("episodes", shown, o)
		if waiting {
			ui.Text(locales.PodcastsLoadingRest()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Margin(12, 0, 0))
		}
		if pages.more != "" && (!v.wantsAll() || pages.failed) {
			ui.Row().Style(style.Margin(16, 0, 0)).Children(func() {
				s.button("more-episodes", locales.PodcastsLoadMore(), false).Disabled(pages.loading).OnClick(func() {
					s.loadMoreEpisodes(pages, show)
				})
			})
		}
	})
}
