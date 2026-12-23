package main

// What the settings hide, in Settings › Playback: explicit content (#427),
// music videos and YouTube Music's playlists of Shorts (#650), and the songs
// YouTube labels as made with AI that MixMusic knows (#648), one filter
// that every reason to hide plugs into (media.Filter). The lists the
// services make leave out what it hides, one filter for each kind of list,
// as the pages read them: what a search found and what the search box
// suggests, the shelves (of Home, Explore, the moods and genres and the
// now playing page), an artist's page, the playlists and mixes that aren't
// the user's own, the new releases of the artists they follow and the
// songs suggested for a playlist. The user's own lists, the library and
// the queue list them, dimmed, with a note of why. The player passes over
// them (internal/player/explicit.go and videos.go): never an explicit song,
// but a music video or a song made with AI the user chose plays. Radios
// leave them out in the app, but for the songs made with AI, which the
// player passes over. The songs and albums of the artists the user blocked
// (#649, blockartist.go) are one more reason, which the lists leave out
// the same way, and whose tile the shelves leave out too.

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// filter is what the settings leave out of the lists the services make:
// what they hide, the artists the user blocked (#649), and while Skip
// songs made with AI is on, the songs whose AI label MixMusic knows
// (#648), one more reason in the same filter.
func (s *shell) filter() media.Filter { return s.ai.filter(s) }

// aiView keeps the filter with its reason of AI labels, which the windows
// ask for each row they draw, and as of when the labels count: of the page
// as it loaded, so that a label learned while it's open (as the player
// checks the queue) takes effect at its next load, a page left or
// refreshed or a new search, and no row moves under the pointer.
type aiView struct {
	asOf     time.Time
	at       string // the page asOf is of
	on       bool
	base, of media.Filter
}

// reload has the labels learned until now count.
func (v *aiView) reload() { v.asOf, v.of = time.Now(), media.Filter{} }

// filter is the settings' filter of s, with the blocked artists, and the
// reason of AI labels while the setting is on. The AI reason goes last, on
// top: the blocked one's key tells when the blocklist changed, which base
// then isn't the Same, while the AI one's has none to tell its labels by.
func (v *aiView) filter(s *shell) media.Filter {
	base := s.blockedFilter(s.set.Hiding())
	if !s.set.SkipAI || s.svc.Catalog == nil {
		v.on = false
		return base
	}
	if at := s.router.Location(); at != v.at || !v.on || v.asOf.IsZero() {
		v.at, v.on = at, true
		v.reload()
	}
	if !v.of.HidesFor(media.MadeWithAIName) || !v.base.Same(base) {
		v.of, v.base = base.With(s.svc.Catalog.MadeWithAI(v.asOf)), base
	}
	return v.of
}

// hides reports whether the settings hide the track t, for any reason.
func (s *shell) hides(t media.Track) bool { return s.filter().Track(t) }

// neverPlays reports whether the settings keep t from playing even when
// the user chooses it: an explicit song or video, while they hide
// explicit content.
func (s *shell) neverPlays(t media.Track) bool { return s.set.HideExplicit && t.ExplicitSong() }

// hidesAlbum reports whether the settings hide the album a.
func (s *shell) hidesAlbum(a media.Album) bool { return s.filter().Album(a) }

// shownResults are what a search found, without what the settings hide.
func (s *shell) shownResults(r media.SearchResults) media.SearchResults {
	if f := s.filter(); f.Hides() {
		return f.Results(r)
	}
	return r
}

// shownItems are the items of a shelf, or suggested, without what the
// settings hide.
func (s *shell) shownItems(items []media.Item) []media.Item { return s.filter().Items(items) }

// shownShelf is the shelf sh without what the settings hide, and whether
// it still shows: one of nothing else doesn't.
func (s *shell) shownShelf(sh media.Shelf) (media.Shelf, bool) {
	items := s.shownItems(sh.Items)
	if len(items) == len(sh.Items) {
		return sh, true
	}
	sh.Items = items
	return sh, len(items) > 0
}

// shownArtist is an artist's page without what the settings hide.
func (s *shell) shownArtist(a media.Artist) media.Artist {
	if f := s.filter(); f.Hides() {
		return f.Artist(a)
	}
	return a
}

// shownList is a playlist's tracks without those the settings hide, kept
// by the loads beside the page's own: the same list from frame to frame,
// which the track tools' view keeps, made again once the tracks or the
// filter change.
type shownList struct {
	of, shown []media.Track
	filter    media.Filter
	asOf      time.Time // the labels it counts
}

// shownPlaylist returns tracks, of the playlist p of key, without those
// the settings hide, unless p is the user's own: a mix of theirs, or a
// playlist they may change, which lists them dimmed.
func (s *shell) shownPlaylist(key string, p media.Playlist, tracks []media.Track) []media.Track {
	f := s.filter()
	if !f.Hides() || p.Source == media.SourceLocal || p.Editable {
		return tracks
	}
	m, _ := s.loads[key+" shown"].(*shownList)
	if m == nil || !m.filter.Same(f) || !m.asOf.Equal(s.ai.asOf) || len(m.of) != len(tracks) || len(tracks) > 0 && &m.of[0] != &tracks[0] {
		m = &shownList{of: tracks, shown: f.Of(p, tracks), filter: f, asOf: s.ai.asOf}
		s.loads[key+" shown"] = m
	}
	return m.shown
}

// shownVersions are the versions of an album that its page's switch
// offers, of g as their list gave them, and versions as their pages tell
// them where read: those the settings don't hide.
func (s *shell) shownVersions(g, versions []media.Album) ([]media.Album, []media.Album) {
	blocked := s.svc.Collection.Blocklist()
	if !s.set.HideExplicit && blocked.Empty() {
		return g, versions
	}
	var explicit []bool
	if s.set.HideExplicit {
		explicit = media.ExplicitVersions(versions)
	}
	var keptG, keptVersions []media.Album
	for i := range g {
		if !(explicit != nil && explicit[i]) && !blocked.Album(g[i]) && !blocked.Album(versions[i]) {
			keptG, keptVersions = append(keptG, g[i]), append(keptVersions, versions[i])
		}
	}
	return keptG, keptVersions
}

// shownGroup is g, the versions of an album as their list gave them,
// without those the settings hide.
func (s *shell) shownGroup(g []media.Album) []media.Album {
	shown, _ := s.shownVersions(g, g)
	return shown
}

// explicitBadge is the "e" of an explicit track, in ink.
func (s *shell) explicitBadge(ink style.Color) {
	// TODO(mygo 1.0): .FontSize(s.lk.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(locales.ExplicitBadge()).Style(style.FontSize(s.lk.captionSize()), style.TextColor(ink), style.Padding(0, 4), style.BorderWidth(1), style.BorderColor(ink), style.Radius(2), style.NoShrink(true)).Label(locales.ExplicitTagLabel())
}

// hiddenNote is the note of a row of t, a track the settings hide: why,
// for a music video or a song YouTube labels as made with AI, which still
// play, or a blocked artist's song, which a click plays too, else that
// they hide it.
func (s *shell) hiddenNote(t media.Track) string {
	switch s.filter().Why(t) {
	case media.HideMusicVideos.Name:
		return locales.VideosHiddenNote()
	case media.HideBlockedArtists:
		return locales.BlockedNote()
	case media.MadeWithAIName:
		return locales.AiHiddenNote()
	}
	return locales.ExplicitTagHidden()
}

// explicitMark marks the row of an explicit track, after its title: its
// "e".
func (s *shell) explicitMark(t media.Track, ink style.Color) {
	if t.Explicit {
		s.explicitBadge(ink)
	}
}

// artistLine is the line under the title of a track's row, of key: its
// artists, and while the settings hide it, a note that they do.
func (s *shell) artistLine(key string, t media.Track, ink style.Color) {
	if !s.hides(t) {
		s.artistLinks(key, t.Artists, ink)
		return
	}
	k := &s.lk
	// TODO(mygo 1.0): .Gap(k.smallSize() / 4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.MinWidth(0), style.Gap(k.smallSize()/4)).Children(func() {
		s.artistLinks(key, t.Artists, ink)
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("·").Style(style.FontSize(k.smallSize()), style.TextColor(ink), style.NoShrink(true))
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(s.hiddenNote(t)).Style(style.FontSize(k.smallSize()), style.TextColor(ink), style.SingleLine(true), style.NoShrink(true))
	})
}

// queueTitle is the title of an entry of the queue, with its "e" while the
// settings hide it, revealing truncated text on hover per settings.LongTitles.
func (s *shell) queueTitle(key string, t media.Track, hidden bool, ink, sub style.Color, hovered bool) {
	k := &s.lk
	if !hidden {
		s.hoverScrollText(key+"-title", t.Title, k.bodySize(), 0, ink, hovered)
		return
	}
	ui.Row().Style(style.Gap(6), style.MinWidth(0)).Children(func() {
		s.hoverScrollText(key+"-title", t.Title, k.bodySize(), 0, ink, hovered)
		s.explicitBadge(sub)
	})
}
