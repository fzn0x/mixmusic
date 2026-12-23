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

// gapText says what the playlist leaves out of its count: the items of
// left, which can't play here, and hidden songs, which the settings hide.
// It's "" when nothing is left out.
func gapText(noun string, left media.Unplayable, hidden int) string {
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
	if hidden > 0 {
		parts = append(parts, locales.PlaylistGapHidden(hidden))
	}
	return strings.Join(parts, " ")
}

// gapLine shows gapText under the header of the playlist r reads, once all
// of it is read: not while it loads, nor after it failed or was cut, which
// the line of readLine tells. shown are the tracks the page lists.
func (s *shell) gapLine(r *playlistRead, shown []media.Track, noun string) {
	if r.reading || r.err != nil || r.p.Cut {
		return
	}
	text := gapText(noun, r.p.Unplayable, len(r.p.Tracks)-len(shown))
	if text == "" {
		return
	}
	k := &s.lk
	// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Text(text).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(640)).Margin(0, 0, 16)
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
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Row().Style(style.Gap(12)).Margin(0, 0, 16).Children(func() {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(text).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(640))
		s.button("retry", locales.WidgetsTryAgain(), false).OnClick(func() {
			s.refetch(strings.TrimSuffix(r.key, " read"))
		})
	})
}
