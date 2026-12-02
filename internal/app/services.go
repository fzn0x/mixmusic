package app

// The user chooses which music services MixMusic shows (#951): a service
// that's off acts signed out, keeping its sign-in (apply), Spotify's player
// and its DRM don't open (settings.Settings.SpotifyPlays), and what
// YouTube Music would show signed out isn't asked for either.

// youtubeMusicOn reports whether YouTube Music shows: its home, search,
// suggestions and podcasts. Without settings, as in some tests, it does.
func (a *App) youtubeMusicOn() bool {
	return a.settings == nil || a.settings.Get().YouTubeMusicOn
}
