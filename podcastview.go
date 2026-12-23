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
func (s *shell) episodeTools(key string, v *episodeView) {
	k := &s.lk
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Row().Key(key+"-tools").Style(style.Gap(12), style.Wrap(true), style.Align(style.Center)).Margin(0, 0, 16).Children(func() {
		s.filterBox(key+"-search", locales.PodcastsSearchEpisodes(), locales.PodcastsSearchEpisodes(), &v.query, false, func() { v.query = "" })
		way, glyph := locales.LibrarySortNewest(), "sort-down"
		if v.oldest {
			way, glyph = locales.LibrarySortOldest(), "sort-up"
		}
		// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): .Radius(k.round(36)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		b := s.buttonBase().Style(style.Height(36), style.Padding(0, 12, 0, 12), style.Gap(6), style.Radius(k.round(36)), style.Cursor(style.CursorPointer)).Label(way)
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if b.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			b.Background(k.hover)
		}
		// TODO(mygo 1.0): this handler changes v.oldest, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		b.OnClick(func() {
			v.oldest = !v.oldest
		})
		b.Children(func() {
			// TODO(mygo 1.0): .TextColor(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(icon(glyph)).Style(style.FontSize(16), style.TextColor(k.text))
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(way).Style(style.FontSize(k.smallSize()), style.TextColor(k.text), style.SingleLine(true))
		})
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.PodcastsHidePlayed()).Style(style.FontSize(k.smallSize()))
			// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.switchOf(&s.set.HidePlayedEpisodes).Label(locales.PodcastsHidePlayed()).Changed() {
				s.save()
			}
		})
	})
}

// podcastEpisodes lists the episodes of a show's page as its view has
// them, under its tools: while the oldest first waits for every page, a
// line that says so, and while a search does, its matches so far.
func (s *shell) podcastEpisodes(key string, pages *episodePages, show media.Ref) {
	k := &s.lk
	v := s.viewOf(key)
	s.loadAllEpisodes(pages, v, show)
	if len(pages.episodes) > 0 {
		s.episodeTools(key, v)
	}
	waiting := v.wantsAll() && pages.more != "" && !pages.failed
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if waiting && v.oldest {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.PodcastsLoadingRest()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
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
	s.episodeList("episodes", shown, o)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if waiting {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Text(locales.PodcastsLoadingRest()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted)).Margin(12, 0, 0)
	}
}
