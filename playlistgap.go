package main

// The gap between a playlist's count and its rows (#625): its service
// counts items MixMusic can't list, and the settings may hide songs. Once
// the playlist is read, a muted line under its header says how many, and
// of what kind, so the count and the list agree. Any service fills
// media.Playlist.Unplayable, and the line tells the same for each.

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// hiddenBy is how many tracks of a playlist a setting hides, by its title.
type hiddenBy struct {
	setting string
	count   int
}

// hiddenBy counts the tracks that shownPlaylist leaves out of the playlist of
// key, by the setting that hides them: the first where more than one does
// (media.Filter.Why). They are counted once, as their list is made: a blocked
// artist takes a look at every name.
func (s *shell) hiddenBy(key string) (out []hiddenBy) {
	m, _ := s.loads[key+" shown"].(*shownList)
	if m == nil {
		return nil
	}
	if m.why == nil {
		m.why = map[string]int{}
		for _, t := range m.of {
			m.why[m.filter.Why(t)]++
		}
	}
	for _, r := range []struct {
		reason  string
		setting func() string
	}{
		{media.HideExplicit.Name, locales.ExplicitHideTitle},
		{media.HideMusicVideos.Name, locales.VideosHideTitle},
		{media.HideBlockedArtists, locales.BlockedTitle},
		{media.MadeWithAIName, locales.SkipAITitle},
	} {
		if n := m.why[r.reason]; n > 0 {
			out = append(out, hiddenBy{r.setting(), n})
		}
	}
	return out
}

// gapText says what the playlist leaves out of its count: the items of
// left, which can't play here, and those each setting of hidden hides, which it
// names, for the user to find. It's "" when nothing is left out.
func gapText(noun string, left media.Unplayable, hidden []hiddenBy) string {
	var parts []string
	if n := left.Total(); n > 0 {
		var kinds []string
		if left.Local > 0 {
			kinds = append(kinds, locales.PlaylistGapLocalFiles(left.Local))
		}
		if left.Episodes > 0 {
			kinds = append(kinds, locales.PlaylistGapEpisodes(left.Episodes))
		}
		if left.Gone > 0 {
			kinds = append(kinds, locales.PlaylistGapGone(left.Gone))
		}
		parts = append(parts, locales.PlaylistGapCantPlay(n, noun, and(kinds)))
	}
	for _, h := range hidden {
		parts = append(parts, locales.PlaylistGapHiddenBy(h.count, h.setting))
	}
	return strings.Join(parts, " ")
}

// gapLine shows gapText under the header of the playlist of key, which r reads,
// once all of it is read: not while it loads, nor after it failed or was cut,
// which the line of readLine tells. shown are the tracks the page lists.
func (s *shell) gapLine(key string, r *playlistRead, shown []media.Track, noun string) {
	if r.reading || r.err != nil || r.p.Cut {
		return
	}
	var hidden []hiddenBy
	if len(shown) < len(r.p.Tracks) { // but not in the user's own, which list them
		hidden = s.hiddenBy(key)
	}
	text := gapText(noun, r.p.Unplayable, hidden)
	if text == "" {
		return
	}
	k := &s.lk
	ui.Text(text).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(640)).Style(style.Margin(0, 0, 16))
}

// shortReadAbove and shortReadShare tell when a YouTube Music playlist
// that was read to its end came up short (#627): its header counts more
// than shortReadAbove songs, and fewer than shortReadShare of them came.
// A smaller gap stays quiet, since the count may hold videos that are
// hidden or no longer available.
const (
	shortReadAbove = 100
	shortReadShare = 0.9
)

// readShort tells whether p, read to its end with no error and no cut,
// holds far fewer tracks than its service counts, so that the page can't
// look complete. Only YouTube Music is told: Spotify's count holds items
// MixMusic leaves out, which the line of gapText names.
func readShort(p media.Playlist) bool {
	return p.Source == media.SourceYouTube && !p.Cut && p.More == "" &&
		p.TrackCount > shortReadAbove && float64(len(p.Tracks)) < shortReadShare*float64(p.TrackCount)
}

// shortLine tells that r, a playlist read to its end, came up short, with
// Try again: it loads the playlist from its first page, since no next page
// is left to read on from.
func (s *shell) shortLine(r *playlistRead, noun string) {
	k := &s.lk
	text := locales.PlaylistGapShort(len(r.p.Tracks), noun, r.p.TrackCount)
	ui.Row().Style(style.Gap(12)).Style(style.Margin(0, 0, 16)).Children(func() {
		ui.Text(text).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(640))
		s.button("retry", locales.WidgetsTryAgain(), false).OnClick(func() {
			s.refetch(strings.TrimSuffix(r.key, " read"))
		})
	})
}
