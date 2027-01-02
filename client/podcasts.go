package main

// Podcasts: a show's page with its episodes, the episodes' rows, the
// search's podcasts and Library › Podcasts.

import (
	"cmp"
	"context"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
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
	// ver counts what came of its pages, which the list follows; again
	// reads the next page while the view wants every one.
	ver   *ui.Signal[int]
	again func()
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
		e = &episodePages{of: first, at: first.answers, episodes: slices.Clip(first.value.Episodes), more: first.value.More, ver: ui.NewSignal(0)}
		s.podcasts.more[key] = e
	}
	return e
}

// loadMoreEpisodes reads the page of episodes after those e holds.
func (s *shell) loadMoreEpisodes(e *episodePages, show media.Ref) {
	e.loading, e.failed = true, false
	e.ver.Set(e.ver.Peek() + 1)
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
				s.tell(noticeOf(err))
			case e.more == more:
				e.episodes = append(e.episodes, page.Episodes...)
				e.more = page.More
			}
			e.ver.Set(e.ver.Peek() + 1)
			if err == nil && e.again != nil {
				e.again()
			}
		})
	}()
}

// podcastPage is a podcast's page: its head, then its episodes, the
// newest first.
func (s *shell) podcastPage(id string) {
	key := "podcast:" + id
	k := &s.lk
	s.pageScroll(func() {
		s.island(func() {
			res := fetch(s, key, func(ctx context.Context) (media.Podcast, error) { return s.svc.Catalog.Podcast(ctx, id) })
			switch {
			case !res.done:
				s.pageHeader(locales.PodcastsKind(), nil, nil)
				s.loading()
				return
			case res.err != nil:
				s.pageHeader(locales.PodcastsKind(), nil, nil)
				s.problem(res.err, func() { s.forget(key) })
				return
			}
			p := res.value
			pages := s.episodesOf(key, res)
			s.pageHeader(p.Title, nil, nil)
			facts := []fact{{text: locales.PodcastsKind()}, {artists: p.Authors}}
			if p.EpisodeCount > 0 {
				facts = append(facts, fact{text: locales.PodcastsEpisodeCount(p.EpisodeCount)})
			}
			following := s.followsPodcast(p)
			h := headProps{art: p.Artwork, source: p.Source, facts: facts, description: p.Description,
				keep: &following, keepLabel: locales.PodcastsFollow(), keptLabel: locales.PodcastsFollowing(), keeping: s.keeping[key],
				onKeep: func(on bool) { s.followPodcast(key, p, &res.value.Saved, on) },
				menu:   s.withEpisodeDownloads(s.collectionMenu(p.Title, nil, p.URL, p.Source, ""), pages.episodes),
			}
			if len(pages.episodes) > 0 {
				h.play = func() { s.p.PlayTracks(episodeQueue(pages.episodes, 0, s.episodePlayed), 0) }
				if i := s.resumeIndex(pages); i >= 0 {
					h.playLabel = locales.PodcastsResume()
					h.play = func() { s.p.PlayTracks(episodeQueue(pages.episodes, i, s.episodePlayed), 0) }
				}
			}
			s.collectionHead(h)
			if p.Source == media.SourceSpotify {
				// A web session that can't stream plays them with no choice of
				// Settings › Playback: a sign-in with a Client ID does (#1516).
				// Spotify Soloist, signed in on its own, plays them whatever the
				// session.
				words, path := "", ""
				if sp := s.accounts().Spotify; sp.WebSession && !sp.Streaming && s.spotifyPlays() != settings.SpotifyPlaybackSoloist {
					words, path = locales.PodcastsSpotifyWebSession(mark(0, locales.PodcastsSettingsAccounts())), "/settings/accounts"
				} else if !s.svc.Catalog.SpotifyEpisodesPlay() {
					words, path = locales.PodcastsSpotifyOnly(mark(0, locales.PodcastsSettingsPlayback())), "/settings/playback"
				}
				if words != "" {
					s.linkedText(func() {
						inlineMessage(words, func(text string) {
							s.linkOf(text, path)
						})
					}).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Margin(0, 0, 16))
				}
			}
			s.podcastEpisodes(key, pages, media.Ref{ID: p.ID, Name: p.Title})
		})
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
			defer s.touch()
			delete(s.keeping, key)
			if err != nil {
				s.tell(noticeOf(err))
				return
			}
			if on {
				s.tell(notice(locales.PodcastsFollowed(p.Title)))
			} else {
				s.tell(notice(locales.PodcastsUnfollowed(p.Title)))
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
		l.changed()
	}
}

// episodeListOptions say what an episode list shows.
type episodeListOptions struct {
	// show names each episode's show, for a list of several shows'.
	show  bool
	empty string
	// name is the list's for screen readers, as its page or its heading
	// names it.
	name string
	// remove offers to take each episode out of Keep listening, on its
	// row and in its menu (#647).
	remove bool
	// all are the episodes the queue goes on from, newest first, when
	// the list shows some of them, or in another order: a show's page,
	// searched (podcastview.go).
	all []media.Track
	// markRoom reserves the offline-mark column when any row of the list
	// shows a mark.
	markRoom func() bool
}

// episodeList lists episodes: their artwork, title, day, length and what
// is left of them, the playing one flooded with the accent. Playing one
// plays the list from it. The list makes the rows in view only, as the
// page scrolls it.
func (s *shell) episodeList(key string, episodes []media.Track, o episodeListOptions) {
	if len(episodes) == 0 {
		s.emptyLine(o.empty)
		return
	}
	o.markRoom = s.markRoomNow(key, episodes)
	now := time.Now()
	type item struct {
		i   int
		key string
	}
	items := make([]item, len(episodes))
	for i, t := range episodes {
		items[i] = item{i, key + "-" + count(i) + "-" + t.ID}
	}
	n := s.rowStops(s.pagePath+" "+key, trackKeys(episodes), s.episodeRowHeight())
	s.foundOthers(n)
	list := ui.List(items, func(it item) string { return it.key }, func(it item, r ui.ListRow) {
		placeRow(r.Element(), func() (int, int) { return it.i + 1, len(episodes) })
		n.row(r.Element(), episodes[it.i].ID, func() int { return it.i })
		s.episodeRow(r.Element(), key, it.i, episodes, o, now)
	}).RowHeight(s.episodeRowHeight()).MadeWhileShown(func(item) bool { return true }).Label(cmp.Or(o.name, locales.PodcastsEpisodes()))
	n.hold(list.Element, func(i int) { list.Keep(func() []int { return []int{i} }) })
}

// episodeRowHeight is the height of an episode's row: a track row's, and
// room for the second line.
func (s *shell) episodeRowHeight() float32 { return max(s.lk.row, 64) }

// episodeRow is the row of episode i. Its line in the list, line, is named
// by all it shows (nameRow).
func (s *shell) episodeRow(line ui.Element, key string, i int, episodes []media.Track, o episodeListOptions, now time.Time) {
	k := &s.lk
	t := episodes[i]
	current := func() bool { return s.playsNow(t.ID) }
	facts := s.episodeSays(t, o.show, now)
	// Its show names it too, in a list of several shows', and the rest tells of it.
	name, about := t.Title, facts
	if o.show && t.Episode != nil && t.Episode.Show.Name != "" {
		name, about = rowSays(name, facts[0]), facts[1:]
	}
	s.nameRow(line, t, current, is(rowSays(append([]string{t.Title}, facts...)...)), "")
	hov := ui.NewSignal(false)
	row := ui.Row().Key(key+"-"+count(i)+"-"+t.ID).Style(style.Height(s.episodeRowHeight()), style.Padding(0, 8), style.Gap(16), style.Radius(k.radiusSm),
		style.Background(func() style.Color {
			if current() {
				return k.selected
			}
			return style.Transparent
		}),
		s.hoverWhile(func() bool { return !current() }, style.Background(k.hover)))
	s.rowHover(row, hov)
	ink := func() style.Color {
		if current() {
			return k.selectedText
		}
		return k.text
	}
	sub := func() style.Color {
		if current() {
			return k.selectedSub
		}
		return k.muted
	}
	play := func() {
		list, at := episodes, i
		if j := slices.IndexFunc(o.all, func(x media.Track) bool { return x.ID == t.ID }); j >= 0 {
			list, at = o.all, j
		}
		if current() {
			s.p.Toggle()
		} else {
			s.p.PlayTracks(episodeQueue(list, at, s.episodePlayed), 0)
		}
	}
	enterPlays(line, play)
	s.rowRing(line, row, current)
	row.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Clicks == 2 {
			play()
		}
	})
	menu := func(m *ui.Menu) {
		s.trackMenu(m, t)
		if o.remove {
			m.Item(locales.PodcastsRemoveFromKeepListening()).OnClick(func() {
				s.unlisten(t)
			})
		}
	}
	s.rowMenu(line, row, menu)
	s.queueKeys(line, t)
	const art = 48
	row.Children(func() {
		s.rowButton(line, name, func() string { return rowSays(append([]string{s.rowPlays(current())}, about...)...) }, play).
			PositionInSet(i+1, len(episodes))
		lead := s.rowPlay(key+"-play-"+count(i)).Style(style.Width(art), style.Height(art), style.NoShrink(true), style.Cursor(style.CursorPointer))
		lead.Label(func() string {
			if current() && s.playing.Get() {
				return locales.PodcastsPauseTitle(t.Title)
			}
			return locales.PodcastsPlayTitle(t.Title)
		}).OnClick(func() {
			play()
		})
		lead.Children(func() {
			s.cover(key+"-cover-"+count(i), t.Artwork, art, false)
			ui.DynamicOn(func() string {
				switch {
				case current() && s.playing.Get():
					return "pause"
				case current() || hov.Get():
					return "play"
				}
				return ""
			}, func(name string) {
				if name == "" {
					return
				}
				ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(art), style.Height(art), style.Background(k.scrim), style.Radius(k.scrimRadius()), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Icon(icon(name)).Style(style.FontSize(16), style.TextColor(k.text))
				})
			})
		})
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(4)).AccessHidden(true).Children(func() {
			ui.Text(t.Title).Style(style.FontSize(k.bodySize()), style.TextColor(ink), k.rowName(), style.MinWidth(0))
			ui.Text(strings.Join(facts, " · ")).Style(style.FontSize(k.smallSize()), style.TextColor(sub), style.SingleLine(true), style.MinWidth(0))
		})
		ui.Dynamic(func() { s.sourceMark(t.Source, current()).AccessHidden(true) })
		ui.Dynamic(func() {
			s.downloadMarkWith(key+"-dl-"+count(i), t, current(), offlineMarkOptions{reserve: o.markRoom})
		})
		// The length's column, which is no wider on a phone: large text leaves
		// it out there, as a track's row does (tracks.go).
		slot := k.wide(64)
		if s.phone.on {
			slot = 64
		}
		// Under the pointer, the queue's button takes the length's place
		// (queuebutton.go).
		ui.Show(func() bool { return s.queueButtonShows(key, hov.Get()) }, func() {
			s.rowQueueButton(key+"-queue-"+count(i), t, slot, s.episodeRowHeight())
		}, func() {
			if s.phone.on && k.large() {
				return
			}
			ui.Text(rowLength(t)).Style(style.FontSize(k.smallSize()), style.TextColor(sub), style.FontFeatures("tnum"), style.Width(slot), style.TextAlign(style.End), style.NoShrink(true)).AccessHidden(true)
		})
		if o.remove {
			remove := s.iconButton(key+"-remove-"+count(i), "close", locales.PodcastsRemoveTitle(t.Title), false, 16)
			remove.OnClick(func() {
				s.unlisten(t)
			})
			if !onPhone {
				remove.Style(style.Opacity(func() float32 {
					if hov.Get() || remove.FocusVisible() {
						return 1
					}
					return 0
				}))
			}
		}
		more := s.rowMenuOn(s.iconButton(key+"-more-"+count(i), "more", locales.PodcastsMoreFor(t.Title), false, 18), menu)
		more.Style(style.Opacity(func() float32 {
			if hov.Get() || more.FocusVisible() {
				return 1
			}
			return 0
		}))
	})
}

// episodeSays is what an episode's row says under its title: its show,
// when the list is of several shows', the day it came out, its length,
// and what is left of it, or that it was played.
func (s *shell) episodeSays(t media.Track, show bool, now time.Time) []string {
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
	return parts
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
	if id := t.Episode.Show.ID; id != "" {
		m.Item(locales.PodcastsGoToPodcast()).OnClick(func() {
			s.navigate(podcastPath(id))
		})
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
	s.artTileOf(key, p.Artwork, p.Title, sub, p.Source, false, false, true, "play", locales.TilesPlay(p.Title), func(m *ui.Menu) {
		m.Item(locales.PodcastsOpen()).OnClick(func() {
			s.navigate(podcastPath(p.ID))
		})
		m.Item(locales.PodcastsPlay()).OnClick(func() {
			s.playPodcast(p.ID)
		})
		s.copyLinkItem(m, p.URL)
	}, x, func() {
		s.navigate(podcastPath(p.ID))
	}, func() {
		s.playPodcast(p.ID)
	})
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
				s.tell(noticeOf(err))
			case len(p.Episodes) == 0:
				s.tell(notice(locales.PodcastsNothingToPlay()))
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
	if len(res.value.Errors) > 0 {
		s.alertText(strings.Join(res.value.Errors, " · ")).Style(style.FontSize(k.smallSize()), style.TextColor(k.danger), style.Margin(0, 0, 16))
	}
	r := s.mergedPodcasts(res)
	if len(r.Podcasts) > 0 {
		ui.Column().Style(style.Margin(0, 0, 48)).Children(func() {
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
	if listening := s.listening(); len(listening) > 0 {
		s.sectionTitle(locales.PodcastsKeepListening())
		ui.Column().Style(style.Margin(0, 0, 48)).Children(func() {
			s.episodeList("keep-listening", listening, episodeListOptions{show: true, remove: true, name: locales.PodcastsKeepListening()})
		})
	}
	if accounts.YouTube.SignedIn {
		s.episodesForLater()
	}
	following := s.svc.Collection.Podcasts()
	if len(following) == 0 {
		ui.Text(k.words(locales.PodcastsNothingFollowed())).Style(style.FontSize(k.bigSize()), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display), style.TextColor(k.accent))
		ui.Text(locales.PodcastsFollowHint()).
			Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())), style.MaxWidth(640), style.Margin(0, 0, 48))
		if accounts.YouTube.SignedIn {
			ui.Column().Style(style.Margin(0, 0, 48)).Children(func() { s.tileWrap(func() { s.youtubeNewEpisodesCard() }) })
		}
	} else {
		s.sectionTitle(locales.PodcastsFollowingTitle())
		ui.Column().Style(style.Margin(0, 0, 48)).Children(func() {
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
	s.tellAction(actionToast{locales.PodcastsRemovedFromKeepListening(t.Title), locales.PlayerUndo(), func() {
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
