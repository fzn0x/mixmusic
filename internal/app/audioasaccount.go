package app

import (
	"net/http"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/stream"
)

// audioAsAccountSession returns the cookies of the user's YouTube Music
// session for the resolver to ask for streams as, while "Play audio as
// your account" is on (stream.Resolver.SetAsAccount): nil signed out,
// once YouTube ended the session, and while MixMusic uses another Google
// account of the session than its first. yt-dlp asks as the first one,
// as YouTube serves the watch page it reads to the first account of a
// session, which may not be the account the user chose, nor one that
// has Premium.
func (a *App) audioAsAccountSession() []*http.Cookie {
	if a.noAudioAsAccountSession() != "" {
		return nil
	}
	return a.youtube.Cookies()
}

// noAudioAsAccountSession tells why audioAsAccountSession gives no
// session, for the words of a track YouTube plays only to some signed-in
// viewers (stream.Resolver.NoSession): "" while it gives one.
func (a *App) noAudioAsAccountSession() string {
	switch {
	case !a.youtube.SignedIn():
		return stream.AccountSignedOut
	case a.youtube.Rejected():
		return stream.AccountEnded
	case a.youtube.AuthUser() != 0:
		return stream.AccountNotFirst
	}
	return ""
}

// AsAccountOnce has the next play of a track ask for its audio as the
// user's YouTube Music account, once: of a YouTube Music track, or of the
// recording found of a Spotify track. The toast of a track YouTube asks
// to sign in to play offers it while Play audio as your account is off
// (stream.OffersAccount, #644).
func (p *Player) AsAccountOnce(track media.Track) {
	yt, ok := p.a.matcher.Matched(track)
	if !ok {
		return
	}
	if _, videoID, err := media.ParseID(yt.ID); err == nil {
		p.a.resolver.AsAccountOnce(videoID)
	}
}
