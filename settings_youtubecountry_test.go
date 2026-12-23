package main

import (
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/youtube"
	"github.com/fzn0x/mixmusic/locales"
)

// TestYouTubeCountrySetting chooses the country of YouTube Music's content
// in Settings › Accounts › YouTube Music, signed out: System at first, then
// a country, which is kept, and has Home and Explore ask again.
func TestYouTubeCountrySetting(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 2400)
	show(s, tt, "/settings/accounts")
	title := locales.AccountSettingsYouTubeCountryTitle()
	if !tt.HasText(title) || !tt.HasText(locales.AccountSettingsYouTubeCountryDesc()) {
		t.Fatalf("no Country in the accounts: %q", tt.Texts())
	}
	_, system := s.svc.Accounts.YouTubeCountry()
	first := locales.AccountSettingsYouTubeCountrySystem(locales.CountryName(system))
	if !tt.HasText(first) {
		t.Errorf("Country at first isn't %q: %q", first, tt.Texts())
	}
	explore := &loaded[[]media.Shelf]{done: true}
	home := &loaded[[]media.Shelf]{done: true}
	library := &loaded[[]media.Playlist]{done: true}
	s.loads["explore"], s.loads["home:youtube"], s.loads["library"] = explore, home, library
	drain(s)
	tt.Frame()
	click(t, s, tt, first)
	click(t, s, tt, "Argentina")
	until(t, s, tt, "Argentina saved", func() bool { return s.svc.Preferences.Get().YouTubeCountry == "AR" })
	if country, _ := s.svc.Accounts.YouTubeCountry(); country != "AR" {
		t.Errorf("YouTube Music asks for %s", country)
	}
	// The window follows what the app tells of the change, as it does.
	s.refresh()
	drain(s)
	tt.Frame()
	// A page that shows asks at once, which a load asked for again says by
	// its count of asks.
	again := func(l *loaded[[]media.Shelf]) bool { return l.again || l.asks > 0 }
	if !again(explore) || !again(home) || library.again || library.asks > 0 {
		t.Errorf("asked again: Explore %v, Home %v, the library %v", again(explore), again(home), library.again || library.asks > 0)
	}
	if !tt.HasText("Argentina") || tt.HasText(first) {
		t.Errorf("Country doesn't show Argentina: %q", tt.Texts())
	}
}

// TestCountryChoices lists System first, then every country of YouTube's
// content once, by its name.
func TestCountryChoices(t *testing.T) {
	codes, labels := countryChoices("ID")
	if len(codes) != len(youtube.Regions)+1 || codes[0] != "" || labels[0] != locales.AccountSettingsYouTubeCountrySystem("Indonesia") {
		t.Fatalf("the list starts %q, %q", codes[:2], labels[:2])
	}
	if !slices.IsSortedFunc(labels[1:], media.CompareText) {
		t.Errorf("the countries aren't by name: %q", labels[1:])
	}
	if len(slices.Compact(slices.Sorted(slices.Values(labels)))) != len(labels) {
		t.Error("two countries go by one name")
	}
	if i := slices.Index(codes, "JP"); i < 0 || labels[i] != "Japan" {
		t.Errorf("Japan at %d", i)
	}
}
