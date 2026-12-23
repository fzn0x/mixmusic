package main

import (
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// Which music services MixMusic shows (#951): a switch for each in
// Settings › Accounts › Music services, above the sign-ins, and the same
// choice on the first start of a new install (welcome.go). A service
// that's off leaves Home, search, Explore, the library and the settings,
// and the app asks it nothing as the user's account.

func init() { addSettings("accounts", 5, (*shell).serviceSettings) }

// musicService is a service the user shows or not: its name, the key of
// its control, its setting, and what showing it brings.
type musicService struct {
	name, key, description string
	on                     *bool
}

// musicServices are the services the user chooses among.
func (s *shell) musicServices() []musicService {
	return []musicService{
		{"Spotify", "service-spotify", locales.ServicesSpotifyDesc(), &s.set.SpotifyOn},
		{"YouTube Music", "service-youtube", locales.ServicesYouTubeDesc(), &s.set.YouTubeMusicOn},
	}
}

// serviceSettings are the switches of the music services, in Settings ›
// Accounts.
func (s *shell) serviceSettings() {
	s.group(locales.ServicesTitle(), func() {
		for _, m := range s.musicServices() {
			s.row(m.name, m.description, func() {
				// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				if s.switchOf(m.on).Label(m.name).Changed() {
					s.servicesChanged()
				}
			}, "music services", "turn off", "disable", "hide", "drm", "widevine")
		}
	})
}

// servicesChanged saves which services show, and has the pages ask again:
// what they hold is of the services shown before.
func (s *shell) servicesChanged() {
	s.save()
	clear(s.loads)
}

// uses reports whether the service of source shows: music on this computer
// always does, as does "" for every source.
func (s *shell) uses(source media.Source) bool {
	switch source {
	case media.SourceSpotify:
		return s.set.SpotifyOn
	case media.SourceYouTube:
		return s.set.YouTubeMusicOn
	}
	return true
}

// searchScopesShown are the labels of searchScopes, "" for those of a
// service that's off: YouTube's own search goes with YouTube Music.
func (s *shell) searchScopesShown() []string {
	labels := searchScopeLabels()
	if !s.set.SpotifyOn {
		labels[1] = ""
	}
	if !s.set.YouTubeMusicOn {
		labels[2], labels[youtubeScope] = "", ""
	}
	return labels
}

// remoteNav is the rail's entry of the computers a phone, a tablet or a TV
// controls (#900).
var remoteNav = navItem{"remote", locales.RemoteTitle, "devices", remoteComputersPath}

// navShown are the rail's entries: Explore is YouTube Music's, and on a
// phone's system, where the page of the computers it controls works, a
// window with the rail, a tablet's or the TV's, has that page before
// Settings (#1288); the phone's own layout has it in More (morePages).
func (s *shell) navShown() []navItem {
	remote := onPhone && !s.phoneWindow()
	shown := make([]navItem, 0, len(nav)+2)
	for _, n := range nav {
		switch {
		case n.id == "explore" && !s.set.YouTubeMusicOn:
			continue
		case n.id == "stats" && onPhone:
			// A computer's rail has no room for more: Radio is there
			// from Library, and the command palette (#924).
			shown = append(shown, radioNav)
		case n.id == "settings" && remote:
			shown = append(shown, remoteNav)
		}
		shown = append(shown, n)
	}
	return shown
}
