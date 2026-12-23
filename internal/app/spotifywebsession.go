package app

import (
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// Signed in to Spotify with a web session (sp_dc), MixMusic has no
// permission to stream Spotify's audio, so the Spotify tracks the user
// chose to play in MixMusic play from their recording on YouTube Music
// instead (#948). The player tells so once a run, with how to play them
// from Spotify: a sign-in with a Client ID (#1513).

// webSessionHidesSpotify reports whether Spotify tracks play from YouTube
// Music only because MixMusic is signed in with a web session: mode, as
// the settings play Spotify tracks, plays them in MixMusic, which this
// system does, and the session can't stream.
func (a *App) webSessionHidesSpotify(mode settings.SpotifyPlayback) bool {
	return mode == settings.SpotifyPlaybackHere && spotifyPlaysHere && a.webSessionCantStream()
}

// webSessionCantStream reports whether MixMusic is signed in to Spotify
// with a web session that has no permission to stream.
func (a *App) webSessionCantStream() bool {
	return a.spotify.IsWebSession() && !a.spotify.Granted("streaming")
}

// tellWebSessionPlays has the player tell, once a run, that Spotify tracks
// play from YouTube Music while signed in with a web session, and how to
// play them from Spotify. Before the player is there, it waits for the
// next time.
func (a *App) tellWebSessionPlays() {
	p := a.goPlayer.Load()
	if p == nil || a.webSessionTold.Swap(true) {
		return
	}
	p.Tell(player.Notice{Message: locales.PlaybackSpotifyWebSessionHint()})
}
