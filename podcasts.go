package main

// Podcasts: a show's page with its episodes, the episodes' rows, the
// search's podcasts and Library › Podcasts.

import (
	"context"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

func podcastPath(id string) string { return "/podcast/" + url.PathEscape(id) }

// podcastPages is what the podcasts' pages keep between frames.
type podcastPages struct {
	// more are the episodes of the podcasts' pages, by the pages' keys.
	more map[string]*episodePages
	// search is the search's podcasts merged for its scope, of the answer
	// at of of.
	search struct {
		of     *loaded[app.PodcastSearch]
		at     int
		scope  int
		merged media.PodcastResults
	}
	// listening are the episodes in progress, as of the positions'
	// version listeningAt; listened tells that it was read.
	listening   []media.Track
	listeningAt uint64
	listened    bool
	// views are how the shows' pages list their episodes, by the pages'
	// keys (podcastview.go).
	views map[string]*episodeView
	// news are the new episodes not played, as of their version newAt and
	// the positions' newPlaces; newRead tells that they were read
	// (newepisodes.go).
	news             []media.Track
	newAt, newPlaces uint64
	newRead          bool
	// downloaded are the episodes downloaded, the newest first, as of the
	// downloads' version downloadedAt (episodedownloads.go).
	downloaded   []media.Track
	downloadedAt uint64
	downloadedOK bool
}

// episodePages are the episodes a podcast's page lists: its first page, of
// answer at of of, then the pages loaded after it, and what reads the
// next, while loading.
type episodePages struct {
	of       *loaded[media.Podcast]
	at       int
	episodes []media.Track
	more     string
	loading  bool
	// failed is set once a page failed to read, which stops reading every
	// page (loadAllEpisodes) until Load more reads it.
	failed bool
	// resume is the first of episodes left partway, or -1, as of the
	// positions' version resumeAt and resumeOf episodes; resumed tells
	// that it was found.
	resume   int
	resumeAt uint64
	resumeOf int
	resumed  bool
}

// resumeIndex returns the first of the episodes e lists that the user
// left partway, or -1, found again once they or where they were left
// changed.
func (s *shell) resumeIndex(e *episodePages) int {
	if v := s.svc.Collection.PositionsVersion(); !e.resumed || e.resumeAt != v || e.resumeOf != len(e.episodes) {
		e.resume, e.resumeAt, e.resumeOf, e.resumed = s.resumable(e.episodes), v, len(e.episodes), true
	}
	return e.resume
}

// episodesOf returns the episodes the page of key lists, starting again
// from the first page when that is a new answer, as after a refresh.
func (s *shell) episodesOf(key string, first *loaded[media.Podcast]) *episodePages {
	if s.podcasts.more == nil {
		s.podcasts.more = map[string]*episodePages{}
	}
	e := s.podcasts.more[key]
	if e == nil || e.of != first || e.at != first.answers {
		e = &episodePages{of: first, at: first.answers, episodes: slices.Clip(first.value.Episodes), more: first.value.More}
		s.podcasts.more[key] = e
	}
	return e
}

// loadMoreEpisodes reads the page of episodes after those e holds.
func (s *shell) loadMoreEpisodes(e *episodePages, show media.Ref) {
	e.loading, e.failed = true, false
	more := e.more
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		page, err := s.svc.Catalog.MoreEpisodes(ctx, show, more)
		s.update(func() {
			e.loading = false
			switch {
			case err != nil:
				e.failed = true
				s.notes = append(s.notes, noticeOf(err))
			case e.more == more:
				e.episodes = append(e.episodes, page.Episodes...)
				e.more = page.More
			}
		})
	}()
}

// podcastPage is a podcast's page: its head, then its episodes, the
// newest first.
func (s *shell) podcastPage(id string) {
	key := "podcast:" + id
	res := fetch(s, key, func(ctx context.Context) (media.Podcast, error) { return s.svc.Catalog.Podcast(ctx, id) })
	switch {
	case !res.done:
		s.pageLoading(locales.PodcastsKind())
		return
	case res.err != nil:
		s.pageProblem(locales.PodcastsKind(), res.err, key)
		return
	}
	p := res.value
	pages := s.episodesOf(key, res)
	episodes := pages.episodes
	k := &s.lk
	s.pageScroll(func() {
		s.pageHeader(p.Title, nil, nil)
		facts := []fact{{text: locales.PodcastsKind()}, {artists: p.Authors}}
		if p.EpisodeCount > 0 {
			facts = append(facts, fact{text: locales.PodcastsEpisodeCount(p.EpisodeCount)})
		}
		following := s.followsPodcast(p)
		h := headProps{art: p.Artwork, source: p.Source, facts: facts, description: p.Description,
			keep: &following, keepLabel: locales.PodcastsFollow(), keptLabel: locales.PodcastsFollowing(), keeping: s.keeping[key],
			onKeep: func(on bool) { s.followPodcast(key, p, &res.value.Saved, on) },
			menu:   s.withEpisodeDownloads(s.collectionMenu(p.Title, nil, p.URL, p.Source, ""), episodes),
		}
		if len(episodes) > 0 {
			h.play = func() { s.p.PlayTracks(episodeQueue(episodes, 0, s.episodePlayed), 0) }
			if i := s.resumeIndex(pages); i >= 0 {
				h.playLabel = locales.PodcastsResume()
				h.play = func() { s.p.PlayTracks(episodeQueue(episodes, i, s.episodePlayed), 0) }
			}
		}
		s.collectionHead(h)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if p.Source == media.SourceSpotify && !s.svc.Catalog.SpotifyEpisodesPlay() {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			ui.RichText(func() {
				inlineMessage(locales.PodcastsSpotifyOnly(mark(0, locales.PodcastsSettingsPlayback())), func(text string) {
					s.linkOf(text, "/settings/playback")
				})
			}).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted)).Margin(0, 0, 16)
		}
		s.podcastEpisodes(key, pages, media.Ref{ID: p.ID, Name: p.Title})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if pages.more != "" && (!s.viewOf(key).wantsAll() || pages.failed) {
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			ui.Row().Margin(16, 0, 0).Children(func() {
				s.button("more-episodes", locales.PodcastsLoadMore(), false).Disabled(pages.loading).OnClick(func() {
					s.loadMoreEpisodes(pages, media.Ref{ID: p.ID, Name: p.Title})
				})
			})
		}
	})
}

// resumable returns the first of episodes the user left partway, or -1.
func (s *shell) resumable(episodes []media.Track) int {
	for i, t := range episodes {
		if pos, ok := s.svc.Collection.Position(t.ID); ok && pos.Started() {
			return i
		}
	}
	return -1
}

// episodeQueue is what starting the episode at at of episodes queues: the
// show's episodes from that one forward in time, so that the next newer
// episode follows it, whatever order the page shows, and none of those the
// user heard, but the one they chose (#589).
func episodeQueue(episodes []media.Track, at int, played func(media.Track) bool) []media.Track {
	if at < 0 || at >= len(episodes) {
		return episodes
	}
	chosen := episodes[at]
	ordered := slices.Clone(episodes)
	if anyReleased(ordered) {
		slices.SortStableFunc(ordered, func(a, b media.Track) int {
			ra, rb := episodeReleased(a), episodeReleased(b)
			if ra == "" || rb == "" {
				// An episode whose day the service doesn't tell keeps the
				// page's order around the ones it does.
				return 0
			}
			return strings.Compare(ra, rb)
		})
	} else {
		// The page lists its episodes newest first: forward in time is
		// its order turned round.
		slices.Reverse(ordered)
	}
	start := slices.IndexFunc(ordered, func(t media.Track) bool { return t.ID == chosen.ID })
	if start < 0 {
		return []media.Track{chosen}
	}
	out := make([]media.Track, 0, len(ordered)-start)
	for _, t := range ordered[start:] {
		if t.ID != chosen.ID && played(t) {
			continue
		}
		out = append(out, t)
	}
	return out
}

// episodeReleased is the day an episode came out, as its service told it:
// a day, else a month, else a year.
func episodeReleased(t media.Track) string {
	if t.Episode == nil {
		return ""
	}
	return t.Episode.Released
}

// anyReleased reports whether any of episodes tells the day it came out.
func anyReleased(episodes []media.Track) bool {
	for _, t := range episodes {
		if episodeReleased(t) != "" {
			return true
		}
	}
	return false
}

// episodePlayed reports whether the user heard an episode to its end: as
// MixMusic noted where they left it, else as its service told.
func (s *shell) episodePlayed(t media.Track) bool {
	if pos, ok := s.svc.Collection.Position(t.ID); ok {
		return pos.Played
	}
	return t.Episode != nil && t.Episode.Played
}

// followsPodcast reports whether the user follows the podcast p: in
// MixMusic, or on its service, signed in there, as p's page tells or the
// podcasts saved there do, which Library › Podcasts lists.
func (s *shell) followsPodcast(p media.Podcast) bool {
	if !s.signedIn(p.Source) {
		return s.svc.Collection.Follows(p.ID)
	}
	// The list is asked for as the page shows, before the user follows or
	// stops, which then goes into it: what came of it, if not all.
	saved := s.savedOn(p.Source)
	return s.svc.Collection.Follows(p.ID) || p.Saved ||
		saved.done && listCame(saved.err) && slices.ContainsFunc(saved.value, func(x media.Podcast) bool { return x.ID == p.ID })
}

// followPodcast follows the podcast of the page of key, or stops: in
// MixMusic, and on its service where the user signed in, as saved, the
// page's word, and the podcasts saved there then tell.
func (s *shell) followPodcast(key string, p media.Podcast, saved *bool, on bool) {
	s.keeping[key] = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		err := s.svc.Collection.SetPodcastFollowed(ctx, p, on)
		s.update(func() {
			delete(s.keeping, key)
			if err != nil {
				s.notes = append(s.notes, noticeOf(err))
				return
			}
			if on {
				s.notes = append(s.notes, notice(locales.PodcastsFollowed(p.Title)))
			} else {
				s.notes = append(s.notes, notice(locales.PodcastsUnfollowed(p.Title)))
			}
			if s.signedIn(p.Source) {
				*saved = on
				s.savedChanged(p, on)
			}
		})
	}()
}

// savedOn returns the podcasts the user saved on the service source, asked
// for once for Library › Podcasts and the shows' pages.
func (s *shell) savedOn(source media.Source) *loaded[[]media.Podcast] {
	if source == media.SourceSpotify {
		return fetch(s, "spotify:podcasts", s.svc.Collection.SpotifyPodcasts)
	}
	return wholeList(s, "youtube:podcasts", s.svc.Collection.YouTubePodcasts)
}

// savedChanged writes into the podcasts saved on p's service, as fetched,
// that the user followed p there or stopped, rather than read the list
// again, which the service may answer as it was a moment before. A list
// still on its way, or that failed, is asked for again, once it's needed;
// one that came in part takes the change too.
func (s *shell) savedChanged(p media.Podcast, on bool) {
	key := string(p.Source) + ":podcasts"
	l, ok := s.loads[key].(*loaded[[]media.Podcast])
	switch {
	case !ok:
	case !l.done || !listCame(l.err):
		s.refetch(key)
	default:
		saved := slices.DeleteFunc(slices.Clone(l.value), func(x media.Podcast) bool { return x.ID == p.ID })
		if on {
			saved = slices.Insert(saved, 0, p.Summary())
		}
		l.value = saved
	}
}

// episodeListOptions say what an episode list shows.
type episodeListOptions struct {
	// show names each episode's show, for a list of several shows'.
	show  bool
	empty string
	// remove offers to take each episode out of Keep listening, on its
	// row and in its menu (#647).
	remove bool
	// all are the episodes the queue goes on from, newest first, when
	// the list shows some of them, or in another order: a show's page,
	// searched (podcastview.go).
	all []media.Track
	// markRoom reserves the offline-mark column when any row of the list
	// shows a mark.
	markRoom bool
}

// episodeList lists episodes: their artwork, title, day, length and what
// is left of them, the playing one flooded with the accent. Playing one
// plays the list from it.
func (s *shell) episodeList(key string, episodes []media.Track, o episodeListOptions) {
	if len(episodes) == 0 {
		s.emptyLine(o.empty)
		return
	}
	row := s.episodeRowHeight()
	cur, hasCur := s.st.Current()
	list := ui.Column().Key(key)
	from, to := s.nearRows(key, list, len(episodes), row)
	o.markRoom = s.downloadMarkRoom(key, episodes, cur.Track.ID, hasCur)
	now := time.Now()
	list.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if from > 0 {
			// TODO(mygo 1.0): .Height(float32(from) * row) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Height(float32(from) * row))
		}
		for i := from; i < to; i++ {
			s.episodeRow(key, i, episodes, hasCur && cur.Track.ID == episodes[i].ID, o, now)
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if to < len(episodes) {
			// TODO(mygo 1.0): .Height(float32(len(episodes)-to) * row) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Height(float32(len(episodes)-to) * row))
		}
	})
}

// episodeRowHeight is the height of an episode's row: a track row's, and
// room for the second line.
func (s *shell) episodeRowHeight() float32 { return max(s.lk.row, 64) }

func (s *shell) episodeRow(key string, i int, episodes []media.Track, current bool, o episodeListOptions, now time.Time) {
	k := &s.lk
	t := episodes[i]
	// TODO(mygo 1.0): .Height(s.episodeRowHeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	row := ui.Row().Key(key+"-"+count(i)+"-"+t.ID).Style(style.Height(s.episodeRowHeight()), style.Padding(0, 8), style.Gap(16), style.Radius(k.radiusSm))
	ink, sub := k.text, k.muted
	switch {
	case current:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(k.selected)
		ink, sub = k.selectedText, k.selectedSub
	case hovers(row):
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(k.hover)
	}
	play := func() {
		list, at := episodes, i
		if j := slices.IndexFunc(o.all, func(x media.Track) bool { return x.ID == t.ID }); j >= 0 {
			list, at = o.all, j
		}
		if current {
			s.p.Toggle()
		} else {
			s.p.PlayTracks(episodeQueue(list, at, s.episodePlayed), 0)
		}
	}
	// TODO(mygo 1.0): DoubleClicked() is gone: use .OnPointer and the event's click count
	if row.DoubleClicked() {
		play()
	}
	menu := func(m *ui.Menu) {
		s.trackMenu(m, t)
		// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
		if o.remove && m.Item(locales.PodcastsRemoveFromKeepListening()).Chosen() {
			s.unlisten(t)
		}
	}
	row.ContextMenu(menu)
	s.queueKeys(row, t)
	hovered := hovers(row)
	const art = 48
	row.Children(func() {
		// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
		lead := s.buttonBase().Style(style.Width(art), style.Height(art), style.NoShrink(true), style.Cursor(style.CursorPointer))
		label := locales.PodcastsPlayTitle(t.Title)
		if current && s.st.Playing {
			label = locales.PodcastsPauseTitle(t.Title)
		}
		lead.Label(label).OnClick(func() {
			play()
		})
		lead.Children(func() {
			s.cover(key+"-cover-"+count(i), t.Artwork, art, false)
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if hovered || current {
				name := "play"
				if current && s.st.Playing {
					name = "pause"
				}
				// TODO(mygo 1.0): .Background(k.scrim) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(k.scrimRadius()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(art), style.Height(art), style.Background(k.scrim), style.Radius(k.scrimRadius()), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					// TODO(mygo 1.0): .TextColor(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(icon(name)).Style(style.FontSize(16), style.TextColor(k.text))
				})
			}
		})
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(4)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(t.Title).Style(style.FontSize(k.bodySize()), style.TextColor(ink), style.MaxLines(1), style.MinWidth(0))
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(sub) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(s.episodeLine(t, o.show, now)).Style(style.FontSize(k.smallSize()), style.TextColor(sub), style.SingleLine(true), style.MinWidth(0))
		})
		s.sourceMark(t.Source, current)
		s.downloadMarkWith(key+"-dl-"+count(i), t, current, offlineMarkOptions{reserve: o.markRoom})
		duration := ""
		if t.DurationMs > 0 {
			duration = clockLength(ms(t.DurationMs))
		}
		// Under the pointer, the queue's button takes the length's place
		// (queuebutton.go).
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if s.queueButtonShows(key, hovered) {
			s.rowQueueButton(key+"-queue-"+count(i), t, 64, s.episodeRowHeight())
		} else {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(sub) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(duration).Style(style.FontSize(k.smallSize()), style.TextColor(sub), style.FontFeatures("tnum"), style.Width(64), style.TextAlign(style.End), style.NoShrink(true))
		}
		if o.remove {
			remove := s.iconButton(key+"-remove-"+count(i), "close", locales.PodcastsRemoveTitle(t.Title), false, 16)
			remove.OnClick(func() {
				s.unlisten(t)
			})
			if !hovered && !remove.FocusVisible() && !onPhone {
				// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
				remove.Style(ui.LiveOpacity(0))
			}
		}
		more := s.rowMenu(s.iconButton(key+"-more-"+count(i), "more", locales.PodcastsMoreFor(t.Title), false, 18), key+"-more-"+count(i), menu)
		if !hovered && !more.FocusVisible() {
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			more.Style(ui.LiveOpacity(0))
		}
	})
}

// episodeLine is what an episode's row says under its title: its show,
// when the list is of several shows', the day it came out, its length,
// and what is left of it, or that it was played.
func (s *shell) episodeLine(t media.Track, show bool, now time.Time) string {
	var parts []string
	if e := t.Episode; e != nil {
		if show && e.Show.Name != "" {
			parts = append(parts, e.Show.Name)
		}
		if day := releasedLabel(e.Released, now); day != "" {
			parts = append(parts, day)
		}
	}
	if t.DurationMs > 0 {
		parts = append(parts, longDuration(ms(t.DurationMs)))
	}
	if pos, ok := s.svc.Collection.Position(t.ID); ok {
		switch {
		case pos.Played:
			parts = append(parts, locales.PodcastsPlayed())
		case pos.Left() > 0:
			parts = append(parts, locales.PodcastsLeft(longDuration(pos.Left())))
		}
	} else if e := t.Episode; e != nil && e.Played {
		parts = append(parts, locales.PodcastsPlayed())
	}
	return strings.Join(parts, " · ")
}

// releasedLabel writes the day an episode came out, as Oct 26, with its
// year when it isn't now's, or its month or year alone when that is all
// its service tells, in the language's way.
func releasedLabel(day string, now time.Time) string {
	if t, err := time.Parse(time.DateOnly, day); err == nil {
		if t.Year() == now.Year() {
			return dateIn(t, "MMMd")
		}
		return dateIn(t, "yMMMd")
	}
	if t, err := time.Parse("2006-01", day); err == nil {
		return dateIn(t, "yMMM")
	}
	return day
}

// episodeItems are the items of an episode's menu: go to its show, and
// mark it played or not.
func (s *shell) episodeItems(m *ui.Menu, t media.Track) {
	if t.Episode == nil {
		return
	}
	// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
	if id := t.Episode.Show.ID; id != "" && m.Item(locales.PodcastsGoToPodcast()).Chosen() {
		s.navigate(podcastPath(id))
	}
	played := t.Episode.Played
	if pos, ok := s.svc.Collection.Position(t.ID); ok {
		played = pos.Played
	}
	label := locales.PodcastsMarkPlayed()
	if played {
		label = locales.PodcastsMarkUnplayed()
	}
	m.Item(label).OnClick(func() {
		s.svc.Collection.SetPlayed(t, !played)
	})
	s.laterItem(m, t)
}

// podcastTile is a podcast's tile: it opens its page, and its play circle
// plays its newest episode, or the one the user left partway. Its cover
// shows how many new episodes of it the user hasn't played (#647).
func (s *shell) podcastTile(key string, p media.Podcast) {
	sub := names(p.Authors)
	if sub == "" {
		sub = locales.PodcastsPodcast()
	}
	x := tileExtras{badge: s.newCountOf(p.ID)}
	open, play := s.artTileOf(key, p.Artwork, p.Title, sub, p.Source, false, false, true, "play", locales.TilesPlay(p.Title), func(m *ui.Menu) {
		m.Item(locales.PodcastsOpen()).OnClick(func() {
			s.navigate(podcastPath(p.ID))
		})
		m.Item(locales.PodcastsPlay()).OnClick(func() {
			s.playPodcast(p.ID)
		})
		s.copyLinkItem(m, p.URL)
	}, x)
	switch {
	case play:
		s.playPodcast(p.ID)
	case open:
		s.navigate(podcastPath(p.ID))
	}
}

// playPodcast fetches a podcast's newest episodes and plays them: from the
// first the user left partway, or from the newest.
func (s *shell) playPodcast(id string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		p, err := s.svc.Catalog.Podcast(ctx, id)
		s.update(func() {
			switch {
			case err != nil:
				s.notes = append(s.notes, noticeOf(err))
			case len(p.Episodes) == 0:
				s.notes = append(s.notes, notice(locales.PodcastsNothingToPlay()))
			default:
				at := max(s.resumable(p.Episodes), 0)
				s.p.PlayTracks(episodeQueue(p.Episodes, at, s.episodePlayed), 0)
			}
		})
	}()
}

// podcastSearch shows the podcasts and the episodes the search finds, of
// the services of scope.
func (s *shell) podcastSearch(q string) {
	key := "search-podcasts:" + q
	res := fetch(s, key, func(ctx context.Context) (app.PodcastSearch, error) { return s.svc.Catalog.SearchPodcasts(ctx, q) })
	switch {
	case !res.done:
		s.loading()
		return
	case res.err != nil:
		s.problem(res.err, func() { s.forget(key) })
		return
	}
	k := &s.lk
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(res.value.Errors) > 0 {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Text(strings.Join(res.value.Errors, " · ")).Style(style.FontSize(k.smallSize()), style.TextColor(k.danger)).Margin(0, 0, 16)
	}
	r := s.mergedPodcasts(res)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(r.Podcasts) > 0 {
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Column().Margin(0, 0, 48).Children(func() {
			s.tileWrap(func() {
				for i, p := range r.Podcasts {
					s.podcastTile("podcast-"+count(i), p)
				}
			})
		})
	}
	s.sectionTitle(locales.PodcastsEpisodes())
	s.episodeList("search-episodes", r.Episodes, episodeListOptions{show: true, empty: locales.PodcastsNoMatch()})
}

// mergedPodcasts are the podcasts of res of the services of the search's
// scope, made once for each answer and scope.
func (s *shell) mergedPodcasts(res *loaded[app.PodcastSearch]) media.PodcastResults {
	m := &s.podcasts.search
	if m.of != res || m.at != res.answers || m.scope != s.searchScope {
		m.of, m.at, m.scope = res, res.answers, s.searchScope
		switch r := res.value; s.searchScope {
		case 1:
			m.merged = r.Spotify
		case 2:
			m.merged = r.YouTube
		default:
			m.merged = media.PodcastResults{
				Podcasts: interleave(r.Spotify.Podcasts, r.YouTube.Podcasts),
				Episodes: interleave(r.Spotify.Episodes, r.YouTube.Episodes),
			}
		}
	}
	return m.merged
}

// podcastCount is how many podcasts and episodes the search of q found,
// once it did, for its pivot; -1 before, as the search asks only once the
// pivot shows.
func (s *shell) podcastCount(q string) int {
	res, ok := s.loads["search-podcasts:"+q].(*loaded[app.PodcastSearch])
	if !ok || !res.done || res.err != nil {
		return -1
	}
	r := s.mergedPodcasts(res)
	return len(r.Podcasts) + len(r.Episodes)
}

// podcastLibrary is Library › Podcasts: the episodes the user left
// partway, the podcasts they follow, and those they saved on the services
// they signed in to.
func (s *shell) podcastLibrary() {
	k := &s.lk
	accounts := s.accounts()
	s.newEpisodesSection()
	s.downloadedEpisodesSection()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if listening := s.listening(); len(listening) > 0 {
		s.sectionTitle(locales.PodcastsKeepListening())
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Column().Margin(0, 0, 48).Children(func() {
			s.episodeList("keep-listening", listening, episodeListOptions{show: true, remove: true})
		})
	}
	if accounts.YouTube.SignedIn {
		s.episodesForLater()
	}
	following := s.svc.Collection.Podcasts()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(following) == 0 {
		// TODO(mygo 1.0): .FontSize(k.bigSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.displayWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(k.words(locales.PodcastsNothingFollowed())).Style(style.FontSize(k.bigSize()), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display), style.TextColor(k.accent))
		// TODO(mygo 1.0): .FontSize(k.subtitleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Text(locales.PodcastsFollowHint()).
			Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())), style.MaxWidth(640)).Margin(0, 0, 48)
		if accounts.YouTube.SignedIn {
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			ui.Column().Margin(0, 0, 48).Children(func() { s.tileWrap(func() { s.youtubeNewEpisodesCard() }) })
		}
	} else {
		s.sectionTitle(locales.PodcastsFollowingTitle())
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Column().Margin(0, 0, 48).Children(func() {
			s.tileWrap(func() {
				// YouTube Music's own New episodes leads, as there.
				if accounts.YouTube.SignedIn {
					s.youtubeNewEpisodesCard()
				}
				for i, p := range following {
					s.podcastTile("following-"+count(i), p)
				}
			})
		})
	}
	if accounts.Spotify.SignedIn {
		s.savedPodcasts("spotify", locales.PodcastsSavedOn(sourceName(media.SourceSpotify)), s.savedOn(media.SourceSpotify))
	}
	if accounts.YouTube.SignedIn {
		s.savedPodcasts("youtube", locales.PodcastsSavedOn(sourceName(media.SourceYouTube)), s.savedOn(media.SourceYouTube))
	}
}

// savedPodcasts is a shelf of the podcasts saved on a service, past those
// the user follows in MixMusic, which show above. A list that came in
// part shows what came, and says how much, with Try again.
func (s *shell) savedPodcasts(key, title string, saved *loaded[[]media.Podcast]) {
	switch {
	case saved.waiting():
		return
	case saved.err != nil:
		if !s.shortListLine(key+"-podcasts", "podcasts", media.Source(key), saved.err, func() { s.refetch(key + ":podcasts") }) {
			s.problem(saved.err, func() { s.forget(key + ":podcasts") })
			return
		}
	}
	list := saved.shown()
	var shown []int
	for i, p := range list {
		if !s.svc.Collection.Follows(p.ID) {
			shown = append(shown, i)
		}
	}
	if len(shown) == 0 {
		if saved.growing() {
			s.moreComing(key + "-podcasts")
		}
		return
	}
	s.shelf(key+"-podcasts", title, func() {
		s.nearShelfTiles(key+"-podcasts", len(shown), func(j int) {
			i := shown[j]
			s.podcastTile(key+"-podcast-"+count(i), list[i])
		})
	})
	if saved.growing() {
		s.moreComing(key + "-podcasts")
	}
}

// unlisten takes an episode out of Keep listening, keeping where it was
// left, with a toast whose undo brings it back (#647): it comes back as it
// plays again too.
func (s *shell) unlisten(t media.Track) {
	s.svc.Collection.SetListeningHidden(t.ID, true)
	s.actionToasts = append(s.actionToasts, actionToast{locales.PodcastsRemovedFromKeepListening(t.Title), locales.PlayerUndo(), func() {
		s.svc.Collection.SetListeningHidden(t.ID, false)
	}})
}

// listening returns the episodes in progress, the latest first, read again
// once where they were left changed.
func (s *shell) listening() []media.Track {
	l := &s.podcasts
	if v := s.svc.Collection.PositionsVersion(); !l.listened || l.listeningAt != v {
		l.listened, l.listeningAt = true, v
		// A new list: the player may hold the one before.
		l.listening = nil
		for _, pos := range s.svc.Collection.InProgress(20) {
			l.listening = append(l.listening, pos.Track)
		}
	}
	return l.listening
}
