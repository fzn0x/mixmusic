package main

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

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
	s.row(locales.AccountSettingsYouTubeCountryTitle(), locales.AccountSettingsYouTubeCountryDesc(), func() {
		s.countrySelect("youtube-country")
	}, "country", "region", "location", "charts", "explore")
}

// countrySelect is the Country list, under key: it saves the country
// chosen, and has the pages ask again. It shows the country chosen
// elsewhere meanwhile, as in another window.
func (s *shell) countrySelect(key string) ui.Element {
	_, system := s.svc.Accounts.YouTubeCountry()
	codes, labels := s.countries.of(system)
	labelOf := func(code string) string { return labels[max(slices.Index(codes, code), 0)] }
	chosen := ui.NewSignal(labelOf(s.set.YouTubeCountry))
	// The signal says that the settings changed; s.set has the country the
	// user just chose before the signal does.
	ui.Watch(func() string { s.prefs.Get(); return labelOf(s.set.YouTubeCountry) }, func(now, _ string) { chosen.Set(now) })
	return s.selectOf(chosen, labels).Key(key).Style(s.lk.wideField(260)).Label(locales.AccountSettingsYouTubeCountryTitle()).OnChange(func() {
		if i := slices.Index(labels, chosen.Peek()); i >= 0 {
			s.set.YouTubeCountry = codes[i]
			s.save()
			s.followCountry()
		}
	})
}

// chartsCountry chooses the country of the charts under it (#1703): the
// setting of Settings › Accounts › YouTube Music. New and Moods & genres
// have none over them: YouTube Music answers those by the listener's
// network, whatever country is asked. It stays as the charts are made
// again, with the focus, and is made anew only as the computer's own
// country, which System names, changes.
func (s *shell) chartsCountry() {
	k := &s.lk
	ui.Row().Key("charts-country-row").Style(style.Gap(12), style.Align(style.Center), style.Margin(0, 0, 24)).Children(func() {
		// The list says its name to screen readers itself.
		ui.Text(locales.AccountSettingsYouTubeCountryTitle()).AccessHidden(true).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true), style.NoShrink(true))
		ui.DynamicOn(func() string {
			s.prefs.Get() // set at each change the app tells of
			_, system := s.svc.Accounts.YouTubeCountry()
			return system
		}, func(string) {
			s.countrySelect("charts-country").Style(style.MinWidth(0), style.Shrink(1))
		})
	})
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
// they go on showing what they hold until the answers come, but for the
// charts, which are a country's alone: the last one's go at once.
func (s *shell) followCountry() {
	country, _ := s.svc.Accounts.YouTubeCountry()
	if s.country != "" && country != s.country {
		for key := range s.loads {
			switch {
			case key == "charts":
				s.forget(key)
			case youtubeCountryKey(key):
				s.refetch(key)
			}
		}
	}
	s.country = country
}
