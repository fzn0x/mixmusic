package main

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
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
	// A frame may come before the window follows what the app tells: the
	// row shows the country chosen in it too.
	if err := tt.Click("Argentina"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if l, _ := tt.AccessByRole(ui.RolePopUpButton, title); l.Value != "Argentina" {
		t.Errorf("Argentina just chosen, the row shows %q", l.Value)
	}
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

// TestChartsCountry chooses the country over Explore's charts (#1703), whose
// own charts then load in place of the last country's, while the list keeps
// the focus and follows the country chosen elsewhere. New and Moods & genres,
// which no country changes, have no list.
func TestChartsCountry(t *testing.T) {
	was := startLoad
	startLoad = func(func()) {} // no answer comes
	t.Cleanup(func() { startLoad = was })
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 900)
	title := locales.AccountSettingsYouTubeCountryTitle()
	list := func() (ui.AccessInfo, bool) { return tt.AccessByRole(ui.RolePopUpButton, title) }
	for _, tab := range []string{"/explore", "/explore/moods"} {
		show(s, tt, tab)
		if _, ok := list(); ok {
			t.Errorf("%s has a list of countries", tab)
		}
	}
	old, explore := &loaded[[]media.Shelf]{done: true}, &loaded[[]media.Shelf]{done: true}
	s.loads["charts"], s.loads["explore"] = old, explore
	show(s, tt, "/explore/charts")
	_, system := s.svc.Accounts.YouTubeCountry()
	first := locales.AccountSettingsYouTubeCountrySystem(locales.CountryName(system))
	if l, ok := list(); !ok || l.Value != first {
		t.Fatalf("over the charts, the list shows %q, %v, not %q", l.Value, ok, first)
	}
	if !tt.HasText(locales.ExploreNothingHere()) {
		t.Fatalf("the charts it has don't show: %q", tt.Texts())
	}

	click(t, s, tt, first)
	click(t, s, tt, "Argentina")
	drain(s)
	tt.Frame()
	if c := s.svc.Preferences.Get().YouTubeCountry; c != "AR" {
		t.Errorf("the country saved is %q", c)
	}
	if country, _ := s.svc.Accounts.YouTubeCountry(); country != "AR" {
		t.Errorf("YouTube Music is asked for %s", country)
	}
	if now, _ := s.loads["charts"].(*loaded[[]media.Shelf]); now == nil || now == old || now.asks != 1 || now.done {
		t.Errorf("the charts of the last country stay: %+v", now)
	}
	if tt.HasText(locales.ExploreNothingHere()) {
		t.Error("the last country's charts show while the new ones load")
	}
	if l, _ := list(); l.Value != "Argentina" || !tt.Focused(title) {
		t.Errorf("the list shows %q, with the focus %v", l.Value, tt.Focused(title))
	}

	// The computer's own country by its name, then as System's.
	s.set.YouTubeCountry = system
	s.save()
	s.refresh()
	drain(s)
	tt.Frame()
	of := &loaded[[]media.Shelf]{done: true}
	s.loads["charts"] = of
	drain(s)
	tt.Frame()
	click(t, s, tt, locales.CountryName(system))
	tt.Key(0, ui.KeyHome)
	tt.Key(0, ui.KeyEnter)
	drain(s)
	tt.Frame()
	if c := s.svc.Preferences.Get().YouTubeCountry; c != "" {
		t.Errorf("the country saved is %q, not System's", c)
	}
	if s.loads["charts"] != any(of) || of.again || of.asks > 0 {
		t.Error("the charts of the same country are asked for again")
	}

	// Chosen in the settings meanwhile, as in another window.
	if _, err := s.svc.Preferences.Update(func(set *settings.Settings) { set.YouTubeCountry = "JP" }); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	drain(s)
	tt.Frame()
	if l, _ := list(); l.Value != "Japan" {
		t.Errorf("with Japan chosen elsewhere, the list shows %q", l.Value)
	}
	if s.loads["charts"] == any(of) || tt.HasText(locales.ExploreNothingHere()) {
		t.Error("with Japan chosen elsewhere, the last country's charts stay under its name")
	}
}

// TestChartsCountryFitsAPhone keeps the list on the narrowest phone's screen.
func TestChartsCountryFitsAPhone(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 320, 640)
	show(s, tt, "/explore/charts")
	l, ok := tt.AccessByRole(ui.RolePopUpButton, locales.AccountSettingsYouTubeCountryTitle())
	// Cut off by the edge, it would end right at it.
	if !ok || l.Bounds.X < 8 || l.Bounds.X+l.Bounds.W > 320-8 || l.Bounds.W < 120 {
		t.Errorf("the list of countries is at %+v, %v", l.Bounds, ok)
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
