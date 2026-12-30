package main

import (
	"context"
	"net/url"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// exploreTabs are the tabs of Explore, by their ids; exploreTabLabels are
// their names, in the language the app shows.
var exploreTabs = []string{"new", "charts", "moods"}

func exploreTabLabels() []string {
	return []string{locales.ExploreTabNew(), locales.ExploreTabCharts(), locales.ExploreTabMoods()}
}

// moodPath is the page of a mood or a genre.
func moodPath(params string) string { return "/mood/" + url.PathEscape(params) }

// explorePage shows what is new on YouTube Music, its charts, and its
// moods and genres, each opening on playlists of its own: the page of
// route r, of the tab its tab names. The header and its tabs stay as the
// tabs change (sectionView).
func (s *shell) explorePage(r *ui.Route) {
	pick, follow := s.sectionPivot("/explore", r.Param("tab"), func() []string { return exploreTabs })
	s.pageScroll(func() {
		s.pageHeader(locales.ExploreTitle(), exploreTabLabels(), pick)
		s.sectionView(r, func(tab string) {
			follow(tab)
			name := exploreTabs[max(slices.Index(exploreTabs, tab), 0)]
			if name == "charts" {
				s.chartsCountry()
			}
			s.island(func() {
				switch name {
				case "new":
					s.shelvesOf("explore", "what is new", s.svc.Catalog.Explore)
				case "charts":
					s.shelvesOf("charts", "the charts", s.svc.Catalog.Charts)
				case "moods":
					s.moods(s.sectionLevel())
				}
			})
		})
	})
}

// shelvesOf shows the shelves load gives.
func (s *shell) shelvesOf(key, what string, load func(ctx context.Context) ([]media.Shelf, error)) {
	res := fetch(s, key, load)
	switch {
	case !res.done:
		s.loading()
	case res.err != nil:
		s.problem(res.err, func() { s.forget(key) })
	case len(res.value) == 0:
		s.emptyLine(locales.ExploreNothingHere())
	default:
		s.shelves(key, res.value)
	}
	_ = what
}

// moods shows the moods and genres as flat tiles, by group, whose titles are
// headings of level.
func (s *shell) moods(level int) {
	res := fetch(s, "moods", s.svc.Catalog.Moods)
	switch {
	case !res.done:
		s.loading()
		return
	case res.err != nil:
		s.problem(res.err, func() { s.forget("moods") })
		return
	}
	n := 0
	for gi, g := range res.value {
		s.sectionHeadAt(g.Title, level, nil)
		s.moodGrid("moods-"+count(gi), 48, func() {
			for mi, m := range g.Moods {
				tone := n % 4
				n++
				s.moodTile("mood-"+count(gi)+"-"+count(mi), tone, m.Title, locales.ExploreMoodPlaylists(m.Title), func() {
					s.navigate(moodPath(m.Params))
				})
			}
		})
	}
}

// moodGrid lays the tiles tiles makes in columns, with room under them.
func (s *shell) moodGrid(key string, under float32, tiles func()) {
	ui.Box().Key(key).Style(style.Dynamic(func() style.Attr { return style.Columns(style.Repeat(s.moodColumns(), style.Fr(1))) }), style.GapX(8), style.GapY(8)).Style(style.Margin(0, 0, under)).Children(tiles)
}

func (s *shell) moodColumns() int {
	least := 2
	if s.crowded() {
		least = 1
	}
	return max(least, int((s.paneWidth()-2*s.lk.gutter)/s.lk.wide(180)))
}

// moodTile is a flat tile of title, label telling what it opens, which
// runs onClick.
func (s *shell) moodTile(key string, tone int, title, label string, onClick func()) {
	k := &s.lk
	t := s.buttonBase().Key(key).Style(style.Height(k.tall(72, k.size(1.375), k.size(1.375))+24), style.Padding(12), style.Align(style.Start), style.Justify(style.Start), style.Background(k.tile(tone)), style.Radius(k.radius), style.Cursor(style.CursorPointer),
		s.pressLook(0.97, 0.97)).Label(label)
	t.OnClick(onClick)
	t.Children(func() {
		ui.Text(k.words(title)).Style(style.FontSize(k.size(1.375)), style.FontWeight(style.Weight(k.titleWeight())), style.Font(k.display), style.TextColor(k.tileText), style.MaxLines(2))
	})
}

// moodPage shows the playlists of a mood or a genre.
func (s *shell) moodPage(params string) {
	key := "mood:" + params
	s.pageScroll(func() {
		s.island(func() {
			res := fetch(s, key, func(ctx context.Context) (app.MoodPage, error) { return s.svc.Catalog.Mood(ctx, params) })
			title := locales.ExploreMood()
			if res.done && res.err == nil && res.value.Title != "" {
				title = res.value.Title
			}
			s.pageHeader(title, nil, nil)
			switch {
			case !res.done:
				s.loading()
			case res.err != nil:
				s.problem(res.err, func() { s.forget(key) })
			default:
				s.shelves(key, res.value.Shelves)
			}
		})
	})
}

// listOnYouTube lists the playlists of the user's library on YouTube
// Music; tests answer for YouTube.
var listOnYouTube = func(s *shell, ctx context.Context) ([]media.Playlist, error) {
	return s.svc.Collection.YouTubePlaylists(ctx)
}

// youtubePlaylists returns the playlists of the user's library on YouTube
// Music, which the library shows and the track menu adds to.
func (s *shell) youtubePlaylists() *loaded[[]media.Playlist] {
	list := listOnYouTube
	return wholeList(s, "youtube:playlists", func(ctx context.Context) ([]media.Playlist, error) { return list(s, ctx) })
}

// keepYouTubePlaylists fetches the user's playlists on YouTube Music once
// they're signed in, before any track menu opens: the system's menus show
// what they held as they opened, so a menu that asked for them itself
// said "Loading your playlists…" until it opened again (#260). Signed
// out, nothing is asked; signing in or out, or choosing another channel,
// forgets them, and they're asked for again.
func (s *shell) keepYouTubePlaylists() {
	if s.accounts().YouTube.SignedIn {
		s.youtubePlaylists()
	}
}

// addToMenus are the track menu's ways to keep a track: in a mix, or in a
// YouTube Music playlist of the user's.
func (s *shell) addToMenus(m *ui.Menu, tracks []media.Track) {
	s.submenu(m, locales.ExploreAddToMix(), func(m *ui.Menu) { s.mixItems(m, tracks) })
	if !s.accounts().YouTube.SignedIn || len(tracks) != 1 || media.Owned(tracks[0].Source) {
		return
	}
	t := tracks[0]
	s.submenu(m, locales.ExploreAddToYouTube(), func(m *ui.Menu) {
		m.Item(locales.ExploreNewPlaylist()).OnClick(func() {
			s.promptName(locales.ExploreNewYouTubePlaylist(), locales.RailName(), t.Title, locales.RailCreate(), func(name string) {
				s.createYouTubePlaylist(name, []media.Track{t}, nil)
			})
		})
		s.youtubePlaylistItems(m, func(p media.Playlist) { s.addToYouTubePlaylist(p, t) })
	})
}

// youtubePlaylistItems are the items of a menu that lists the user's
// playlists on YouTube Music they may add to, each running chosen once
// it's chosen; or that they're still loading, or couldn't be.
func (s *shell) youtubePlaylistItems(m *ui.Menu, chosen func(p media.Playlist)) {
	own := s.youtubePlaylists()
	switch {
	case own.waiting():
		// Only until the answer the window asked for ahead comes.
		m.Item(locales.ExploreLoadingPlaylists()).Disabled(true)
		return
	case !listCame(own.err):
		// Asked again, as a refresh asks, unless they already are:
		// they may be there the next time the menu opens.
		own.refresh()
		m.Item(locales.ExploreLoadPlaylistsFailed()).Disabled(true)
		return
	}
	editable := slices.DeleteFunc(slices.Clone(own.shown()), func(p media.Playlist) bool { return !p.Editable })
	if len(editable) > 0 {
		m.Separator()
	}
	for _, p := range editable {
		m.Item(playlistLabel(p)).OnClick(func() {
			chosen(p)
		})
	}
	if len(editable) == 0 && !own.growing() {
		m.Item(locales.ExploreNoPlaylists()).Disabled(true)
	}
	// Of a list that came in part, those that came, and how many.
	s.shortListItem(m, "youtube:playlists", "playlists", media.SourceYouTube, own.err)
	// Of one that still comes, those read so far, and that it goes on.
	if own.growing() {
		m.Separator()
		m.Item(locales.LibraryLoadingMore()).Disabled(true)
	}
}

// playlistLabel is the name of a playlist the user may add to, as a menu
// lists it: one they collaborate on tells whose it is.
func playlistLabel(p media.Playlist) string {
	if p.Collaborative && !p.Mine && p.Owner != "" {
		return p.Title + " · " + p.Owner
	}
	return p.Title
}

// mixItems are the items of Add to mix, of a track's menu or of the bar
// of the tracks selected: New mix…, then the user's mixes.
func (s *shell) mixItems(m *ui.Menu, tracks []media.Track) {
	m.Item(locales.ExploreNewMixItem()).OnClick(func() {
		s.newMixOf(tracks)
	})
	mixes := s.svc.Collection.Playlists()
	if len(mixes) > 0 {
		m.Separator()
	}
	for _, p := range mixes {
		item := m.Item(p.Title)
		if s.pinned(p.ID) {
			item.Icon(pinMenuIcon())
		}
		item.OnClick(func() { s.addToMix(p, tracks) })
	}
}

// addToMix adds tracks to a mix, but those it holds already, which the
// toast offers to add anyway (toldMixAdd).
func (s *shell) addToMix(p media.Playlist, tracks []media.Track) {
	go func() {
		held, err := s.svc.Collection.AddToMix(p.ID, tracks)
		s.update(func() {
			s.touch()
			s.toldMixAdd(p, tracks, held, err)
		})
	}()
}

// createYouTubePlaylist makes a playlist of tracks on YouTube Music, named
// title, and runs done with it, if any, as a save of the queue does
// (savequeue.go): in writes of 50, with how far it is in finding the
// Spotify tracks there, and how many went in, and why the others didn't.
func (s *shell) createYouTubePlaylist(title string, tracks []media.Track, done func(media.Playlist)) {
	if done == nil {
		done = func(media.Playlist) {}
	}
	s.saveOnService(saveTarget{create: media.SourceYouTube, title: title, made: done}, tracks, app.SaveOptions{})
}

// newMixOf asks for the name of a mix of tracks, the first's title to
// start with, and makes it, staying where the user is.
func (s *shell) newMixOf(tracks []media.Track) {
	value := ""
	if len(tracks) > 0 {
		value = tracks[0].Title
	}
	s.promptName(locales.RailNewMix(), locales.RailName(), value, locales.RailCreate(), func(name string) {
		p, err := s.svc.Collection.CreatePlaylist(name, "", tracks)
		if err != nil {
			s.tell(noticeOf(err))
			return
		}
		s.touch()
		s.tell(notice(locales.ExploreCreated(p.Title)))
	})
}
