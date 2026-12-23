package main

// The tracks of the offline cache (#550): Library › Downloads lists them
// under In the offline cache, below the downloads, and while there are
// none, with Play, Shuffle, search and Sort, the last played first, as
// the cache recorded them. Settings › Playback › Offline cache's Tracks
// kept shows them with Show. Reading them reads the cache's folder, so
// they're read beside the main thread, again once cachedFresh passed, or
// the downloads changed.

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// cachedFresh is how long the list of the cache's tracks shows before it's
// read again, as the page shows.
const cachedFresh = 5 * time.Second

// cachedList is the list of the tracks of the offline cache, as last read:
// when, of the downloads of version, and whether it's read now. reveal
// brings it into view once it shows, as Show asks.
type cachedList struct {
	tracks  []media.Track
	at      time.Time
	version uint64
	reading bool
	reveal  bool
}

// cachedTracks returns the tracks the offline cache keeps, as last read,
// having them read again beside the main thread once they're stale.
func (s *shell) cachedTracks() []media.Track {
	l := &s.cached
	v := s.kept.Version()
	if !l.reading && (l.at.IsZero() || time.Since(l.at) > cachedFresh || l.version != v) {
		l.reading = true
		go func() {
			tracks := s.svc.Downloads.Cached()
			s.update(func() {
				l.tracks, l.at, l.version, l.reading = tracks, time.Now(), v, false
			})
		}()
	}
	return l.tracks
}

// showCached opens the list of the cache's tracks, in Library ›
// Downloads.
func (s *shell) showCached() {
	s.cached.reveal = true
	s.downloadsOf = ""
	s.navigate("/library/downloads")
}

// cachedSection lists the tracks the offline cache keeps, with Play,
// Shuffle, search and Sort, when it keeps any.
func (s *shell) cachedSection() {
	k := &s.lk
	tracks := s.cachedTracks()
	if len(tracks) == 0 {
		return
	}
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	section := ui.Column().Key("downloads-cached").Margin(32, 0, 0)
	if s.cached.reveal {
		s.cached.reveal = false
		// TODO(mygo 1.0): .ScrollIntoView takes ui.ScrollIntoViewOptions{Align: …} in 1.0 (zero: as little as shows it) and returns nothing
		section.ScrollIntoView()
	}
	section.Children(func() {
		s.sectionHead(locales.DownloadsCachedTitle(), nil)
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Text(locales.DownloadsCachedLine()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(640)).Margin(0, 0, 16)
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Row().Style(style.Gap(8)).Margin(0, 0, 16).Children(func() {
			s.button("cached-play", locales.LibraryPlay(), true).OnClick(func() {
				s.p.PlayAll(tracks, false)
			})
			s.button("cached-shuffle", locales.LibraryShuffle(), false).OnClick(func() {
				s.shuffled(tracks)
			})
		})
		view := s.trackTools("downloads-cached", "list", tracks)
		s.trackList("downloads-cached", view.tracks, trackListOptions{art: true, album: true,
			empty: locales.DownloadsCachedNoMatch(s.searching("downloads-cached"))})
	})
}
