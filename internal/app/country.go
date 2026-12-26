package app

// The country of YouTube Music (#650): Settings › Accounts › YouTube Music
// chooses the country whose charts, releases and home it shows, signed in
// or out, which every request sends as gl, but the searches for a song to play
// (youtube.Here), and the charts as the country of their own menu
// (youtube.Client.SetRegion). The language stays English, whose words the
// parsers read. At first, and while the setting is "", the country is the
// computer's region, where YouTube has content of it, else the United States:
// it follows the region as the user changes it.

import (
	"sync"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/youtube"
)

// systemRegion is the locale of the computer's regional formats, as
// mygo.App.Region has it, or "" before the app is ready, when asking
// would wait for the main thread: tests answer for it.
var systemRegion = func() string {
	if !mygo.App.IsReady() {
		return ""
	}
	return mygo.App.Region().Locale
}

// countryState is the country YouTube Music shows the content of, as
// applyCountry last set it.
type countryState struct {
	mu   sync.Mutex
	code string
}

// youtubeCountry is the country the settings s have YouTube Music show,
// and the computer's own, which "" chooses: the region of the locale of
// its formats, where YouTube has content of it, else the United States.
func youtubeCountry(s settings.Settings) (country, system string) {
	system = youtube.RegionOf(systemRegion())
	if youtube.IsRegion(s.YouTubeCountry) {
		return s.YouTubeCountry, system
	}
	return system, system
}

// applyCountry has YouTube Music show the content of the country the
// settings s choose, and tells whether it changed.
func (a *App) applyCountry(s settings.Settings) bool {
	code, _ := youtubeCountry(s)
	a.country.mu.Lock()
	changed := a.country.code != code
	a.country.code = code
	a.country.mu.Unlock()
	if changed {
		a.youtube.SetRegion(code)
	}
	return changed
}

// followCountry sets the country once the app is ready, which may read
// the computer's region then, and again as the user changes the region,
// while the settings follow it: the windows ask YouTube Music again.
func (a *App) followCountry() {
	a.applyCountry(a.settings.Get().Clean())
	mygo.App.OnRegionChanged(func(mygo.Region) {
		if a.applyCountry(a.settings.Get().Clean()) {
			notify()
		}
	})
}

// YouTubeCountry is the country YouTube Music shows the content of, by
// its code, as "ID", and the computer's own, which the setting's "" means.
func (s *Accounts) YouTubeCountry() (country, system string) {
	_, system = youtubeCountry(s.a.settings.Get().Clean())
	s.a.country.mu.Lock()
	defer s.a.country.mu.Unlock()
	return s.a.country.code, system
}
