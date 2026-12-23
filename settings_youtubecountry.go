package main

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/style"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/youtube"
	"github.com/fzn0x/mixmusic/locales"
)

// The country of YouTube Music (#650), in Settings › Accounts › YouTube
// Music, signed in or out: System, the computer's region, then each
// country YouTube has content of, by its name in the language shown. The
// app sends it with every request (internal/app/country.go); once it
// changes, by the setting or as the computer's region does, Home and
// Explore ask again (followCountry).

// youtubeCountryRow chooses the country of YouTube Music's content.
func (s *shell) youtubeCountryRow() {
	title := locales.AccountSettingsYouTubeCountryTitle()
	_, system := s.svc.Accounts.YouTubeCountry()
	codes, labels := s.countries.of(system)
	chosen := labels[0]
	if i := slices.Index(codes, s.set.YouTubeCountry); i > 0 {
		chosen = labels[i]
	}
	s.row(title, locales.AccountSettingsYouTubeCountryDesc(), func() {
		// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.selectOf(&chosen, labels).Style(style.Width(260)).Label(title).Changed() {
			if i := slices.Index(labels, chosen); i >= 0 {
				s.set.YouTubeCountry = codes[i]
				s.save()
				s.followCountry()
			}
		}
	}, "country", "region", "location", "charts", "explore")
}

// countryList is the Country list, as made for the language shown and the
// computer's country: it changes with them alone.
type countryList struct {
	locale, system string
	codes, labels  []string
}

// of returns the codes of the Country list and their labels, made again
// once the language shown or the computer's country changed.
func (l *countryList) of(system string) (codes, labels []string) {
	if locale := i18n.Locale(); l.codes == nil || l.locale != locale || l.system != system {
		l.locale, l.system = locale, system
		l.codes, l.labels = countryChoices(system)
	}
	return l.codes, l.labels
}

// countryChoices are the codes of the Country list, and their labels:
// System first, "", named with system, the computer's own, then the
// countries by their names.
func countryChoices(system string) (codes, labels []string) {
	codes = slices.Clone(youtube.Regions)
	names := make(map[string]string, len(codes))
	for _, code := range codes {
		names[code] = locales.CountryName(code)
	}
	slices.SortFunc(codes, func(a, b string) int {
		return media.CompareText(names[a], names[b])
	})
	codes = append([]string{""}, codes...)
	labels = make([]string, len(codes))
	labels[0] = locales.AccountSettingsYouTubeCountrySystem(locales.CountryName(system))
	for i, code := range codes[1:] {
		labels[i+1] = names[code]
	}
	return codes, labels
}

// youtubeCountryKeys are the loads of the pages of YouTube Music whose
// content is a country's: Home's shelves of YouTube Music, and Explore.
func youtubeCountryKey(key string) bool {
	switch key {
	case "home:youtube", "explore", "charts", "moods":
		return true
	}
	return strings.HasPrefix(key, "mood:") || strings.HasPrefix(key, "more:")
}

// followCountry has the pages of YouTube Music ask again once the country
// of its content changed, by the setting or as the computer's region did:
// they go on showing what they hold until the answers come.
func (s *shell) followCountry() {
	country, _ := s.svc.Accounts.YouTubeCountry()
	if s.country != "" && country != s.country {
		for key := range s.loads {
			if youtubeCountryKey(key) {
				s.refetch(key)
			}
		}
	}
	s.country = country
}
