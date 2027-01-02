package app

import (
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// Signed in to Spotify with a web session (sp_dc), MixMusic has no
// permission to stream Spotify's audio, so the Spotify tracks the user
// chose to play in MixMusic play from their recording on YouTube Music
// instead (#948), as do those chosen to play on Spotify Connect, whose Web
// API refuses the session's token (#1518). The choice stays as the user set it, for a sign-in with
// a Client ID later; what plays follows the session: the track's details
// and Identify take the choice that applies (spotifyPlays), and the player
// and the windows' notes and locks too (PlayerSpotifyPlays, #1516). The
// player tells why, once a web session, with how to play them from Spotify
// (#1513). Spotify's episodes play no way with such a session, On Spotify
// Connect neither, whose Web API refuses its token (#1514): they ask for a
// sign-in with a Client ID (errSpotifyEpisodeWebSession).

// webSessionToldName is the file in the data folder that says the player
// told so for the web session signed in now.
const webSessionToldName = "spotify-web-session-told"

// webSessionCantStream reports whether MixMusic is signed in to Spotify
// with a web session that has no permission to stream.
func (a *App) webSessionCantStream() bool {
	return a.spotify != nil && a.spotify.IsWebSession() && !a.spotify.Granted("streaming")
}

// spotifyPlays is how Spotify tracks play with the settings s: as
// s.SpotifyPlays chooses, but from YouTube Music where they would play
// from Spotify, in MixMusic or on Spotify Connect, while the web session
// signed in can't stream (#1518).
func (a *App) spotifyPlays(s settings.Settings) settings.SpotifyPlayback {
	mode := soloistOr(s.SpotifyPlays())
	if fromSpotify(mode) && a.webSessionCantStream() {
		return settings.SpotifyPlaybackMatch
	}
	return mode
}

// fromSpotify reports whether mode plays Spotify tracks from Spotify: In
// MixMusic or On Spotify Connect. A web session plays them neither way:
// it has no permission to stream, and Spotify's Web API, which Spotify
// Connect takes, answers its token with 429 (#1514).
func fromSpotify(mode settings.SpotifyPlayback) bool {
	return mode == settings.SpotifyPlaybackHere || mode == settings.SpotifyPlaybackConnect
}

// sessionSettings is s with the choice of how Spotify tracks play that
// applies, spotifyPlays, for what tells how a track plays: never saved.
func (a *App) sessionSettings(s settings.Settings) settings.Settings {
	if mode := a.spotifyPlays(s); mode != s.SpotifyPlays() {
		s.SpotifyPlayback = mode
	}
	return s
}

// playSettings is s as the player takes it, never saved: Spotify tracks
// play as PlayerSpotifyPlays has them with the sign-in. A web session's
// sign-in or sign-out then leaves what plays as it was, rather than load
// the song again: under In MixMusic, signed out plays from YouTube Music
// too, and under On Spotify Connect, the player takes the session's change
// at the next track (followSpotifySession, player.SessionChanged).
func (a *App) playSettings(s settings.Settings) settings.Settings {
	if mode := PlayerSpotifyPlays(s.SpotifyPlays(), a.spotifySession()); mode != s.SpotifyPlays() {
		s.SpotifyPlayback = mode
	}
	if onPhone {
		// A phone, whose own buttons set the volume, has no switch of it:
		// a computer's backup may have it on (#1568).
		s.PauseAtZero = false
	}
	return s
}

// PlayerSpotifyPlays is how the player plays Spotify tracks, with mode,
// the settings' choice (settings.Settings.SpotifyPlays), and sp, the
// Spotify sign-in: from YouTube Music where they would play in MixMusic
// while signed out, where they fall back to their recording anyway, or
// from Spotify, in MixMusic or on Spotify Connect, while the web session
// signed in can't stream (#1518). The windows ask it with the sign-in they
// show, for what reaches Spotify tracks (#1516) and whether Spotify
// Connect's devices show; it changes with the settings and the sign-in
// alone.
func PlayerSpotifyPlays(mode settings.SpotifyPlayback, sp SpotifyAccount) settings.SpotifyPlayback {
	mode = soloistOr(mode)
	if mode == settings.SpotifyPlaybackHere && !sp.SignedIn || fromSpotify(mode) && sp.WebSession && !sp.Streaming {
		return settings.SpotifyPlaybackMatch
	}
	return mode
}

// spotifySession is the Spotify sign-in, as PlayerSpotifyPlays takes it.
func (a *App) spotifySession() SpotifyAccount {
	if a.spotify == nil {
		return SpotifyAccount{}
	}
	return SpotifyAccount{SignedIn: a.spotify.SignedIn(), WebSession: a.spotify.IsWebSession(), Streaming: a.spotify.Granted("streaming")}
}

// followSpotifySession has the player follow a sign-in to Spotify or out
// of it, which can change how Spotify tracks play: a web session's play
// from YouTube Music. A move onto Spotify Connect or off it waits for the
// next track (player.SessionChanged).
func (a *App) followSpotifySession() {
	if a.settings == nil {
		return
	}
	if p := a.goPlayer.Load(); p != nil {
		p.SessionChanged(a.roomSettings(a.playSettings(a.settings.Get())).SetAside())
	}
}

// webSessionHidesSpotify reports whether Spotify tracks play from YouTube
// Music only because MixMusic is signed in with a web session: mode, as
// the settings play them, plays them in MixMusic, which this system does,
// or on Spotify Connect (#1518), and the session can't stream.
func (a *App) webSessionHidesSpotify(mode settings.SpotifyPlayback) bool {
	return (mode == settings.SpotifyPlaybackHere && spotifyPlaysHere || mode == settings.SpotifyPlaybackConnect) && a.webSessionCantStream()
}

// tellWebSessionPlays has the player tell that Spotify tracks play from
// YouTube Music while signed in with a web session, and how to play them
// from Spotify, once a web session: a file in the data folder keeps that
// it did across runs, until the next sign-in or sign-out. Before the
// player is there, it waits for the next time.
func (a *App) tellWebSessionPlays() {
	p := a.goPlayer.Load()
	if p == nil || a.webSessionTold.Load() {
		return
	}
	path := a.webSessionToldPath()
	if path != "" {
		if _, err := os.Stat(path); err == nil {
			a.webSessionTold.Store(true)
			return
		}
	}
	if a.webSessionTold.Swap(true) {
		return
	}
	p.Tell(player.Notice{Message: locales.PlaybackSpotifyWebSessionHint()})
	if path != "" {
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			log.Printf("mixmusic: keeping that the web session was told: %v", err)
		}
	}
}

// forgetWebSessionTold lets the player tell again, as MixMusic signs in to
// Spotify or out of it.
func (a *App) forgetWebSessionTold() {
	a.webSessionTold.Store(false)
	if path := a.webSessionToldPath(); path != "" {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			log.Printf("mixmusic: forgetting that the web session was told: %v", err)
		}
	}
}

// webSessionToldPath is the path of webSessionToldName, or "" without a
// data folder.
func (a *App) webSessionToldPath() string {
	if a.opts.DataDir == "" {
		return ""
	}
	return filepath.Join(a.opts.DataDir, webSessionToldName)
}
