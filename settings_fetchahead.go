package main

import (
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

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
		chosen := ui.NewSignal(labels[n-1])
		s.selectOf(chosen, labels).Style(style.Width(160)).Key("fetch-ahead").Label(locales.CacheFetchAheadTitle()).OnChange(func() {
			if i := slices.Index(labels, chosen.Peek()); i >= 0 {
				s.set.FetchAhead = i + 1
				s.save()
			}
		})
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
		s.toggle(func(st *settings.Settings) *bool { return &st.FetchAheadOnMetered }, title).Key("fetch-metered")
	}, "prefetch hotspot cellular metered")
}
