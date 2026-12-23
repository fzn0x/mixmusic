package main

import (
	"slices"

	"github.com/egoist/mygo/style"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// Fetching ahead (#550), in Settings › Playback › Offline cache: how many
// tracks coming up are fetched before their turn, the next one readied to
// play and those after it kept whole in the cache, and whether they are
// over a metered connection, which they aren't at first.

func init() {
	addSettings(cacheRows, 40, (*shell).fetchAheadRow)
	addSettings(cacheRows, 50, (*shell).fetchMeteredRow)
}

// fetchAheadRow chooses how many tracks are fetched ahead.
func (s *shell) fetchAheadRow() {
	s.row(locales.CacheFetchAheadTitle(), locales.CacheFetchAheadAbout(), func() {
		labels := make([]string, settings.MaxFetchAhead)
		for i := range labels {
			labels[i] = locales.CacheFetchAheadCount(i + 1)
		}
		n := min(max(s.set.FetchAhead, 1), settings.MaxFetchAhead)
		chosen := labels[n-1]
		// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.selectOf(&chosen, labels).Style(style.Width(160)).Label(locales.CacheFetchAheadTitle()).Changed() {
			if i := slices.Index(labels, chosen); i >= 0 {
				s.set.FetchAhead = i + 1
				s.save()
			}
		}
	}, "prefetch preload next tracks offline")
}

// fetchMeteredRow lets tracks be fetched ahead over a metered connection:
// on a phone, its mobile data.
func (s *shell) fetchMeteredRow() {
	title, about := locales.CacheFetchMetered(), locales.CacheFetchMeteredAbout()
	if onPhone {
		title, about = locales.CacheFetchMobileData(), locales.CacheFetchMobileDataAbout()
	}
	s.row(title, about, func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.FetchAheadOnMetered).Label(title).Changed() {
			s.save()
		}
	}, "prefetch hotspot cellular metered")
}
