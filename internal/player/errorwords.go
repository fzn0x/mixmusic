package player

import (
	"errors"
	"strings"
	"sync/atomic"
	"unicode"
	"unicode/utf8"

	"github.com/fzn0x/mixmusic/locales"
)

// errorWords says the errors the notices and a failure's details tell, as
// the windows do in their language (#800). The logs, the state's Error and
// the Copy of a failure's details keep the errors' English.
type errorWords struct {
	words atomic.Pointer[func(error) string]
	// settings tells the errors the playback settings change (#577).
	settings atomic.Pointer[func(error) bool]
	// account tells the errors of a track the user's account may play
	// once (#644).
	account atomic.Pointer[func(error) bool]
	// proxy tells the errors that failed at the proxy (#660).
	proxy atomic.Pointer[func(error) bool]
}

// errSpotifyNotHere is why a Spotify track plays from YouTube Music where
// MixMusic can't play Spotify itself.
var errSpotifyNotHere = errors.New("Spotify can't play inside MixMusic on this computer")

// ErrSpotifyNotHere is what MixMusic's own Spotify device returns where the
// way the settings choose can't play on this computer, as a settings file
// from another one may say: the track plays from YouTube Music, as where
// MixMusic has no such device.
var ErrSpotifyNotHere = errSpotifyNotHere

// say is err in the words set, or as Go says it; the player's own errors
// it says in the interface's language.
func (w *errorWords) say(err error) string {
	if err == errSpotifyNotHere {
		return locales.PlayerSpotifyNotHere()
	}
	if fn := w.words.Load(); fn != nil && *fn != nil {
		return (*fn)(err)
	}
	return err.Error()
}

// inSettings reports whether the playback settings change err, as set.
func (w *errorWords) inSettings(err error) bool {
	if fn := w.settings.Load(); fn != nil && *fn != nil {
		return (*fn)(err)
	}
	return false
}

// asAccount reports whether the user's account may play the track that
// failed for err, once, as set.
func (w *errorWords) asAccount(err error) bool {
	if fn := w.account.Load(); fn != nil && *fn != nil {
		return (*fn)(err)
	}
	return false
}

// atProxy reports whether err failed at the proxy, as set.
func (w *errorWords) atProxy(err error) bool {
	if fn := w.proxy.Load(); fn != nil && *fn != nil {
		return (*fn)(err)
	}
	return false
}

// SetErrorWords has the player say the errors of its notices with words,
// as the windows do in their language; nil says them as Go does.
func (p *Player) SetErrorWords(words func(error) string) { p.errorWords.words.Store(&words) }

// sentenceStart is text with its first letter a capital, for a reason
// that opens a notice: the reasons' messages start in lowercase, as most
// sit inside another. yt-dlp keeps its name.
func sentenceStart(text string) string {
	if strings.HasPrefix(text, "yt-dlp") {
		return text
	}
	r, n := utf8.DecodeRuneInString(text)
	return string(unicode.ToUpper(r)) + text[n:]
}

// SetSettingsErrors has the notice of a track that couldn't play for an
// error inSettings reports offer the playback settings (Notice.Settings),
// which change it, as for a track YouTube plays only to signed-in
// viewers, whose words tell what to change there; nil offers them for
// none.
func (p *Player) SetSettingsErrors(inSettings func(error) bool) {
	p.errorWords.settings.Store(&inSettings)
}

// SetAccountErrors has the notice of a track that couldn't play for an
// error asAccount reports tell that the user's account may play it once
// (Notice.AsAccount), as one YouTube asks to sign in to play while Play
// audio as your account is off; nil tells it of none.
func (p *Player) SetAccountErrors(asAccount func(error) bool) {
	p.errorWords.account.Store(&asAccount)
}

// SetProxyErrors has the notice of a track that couldn't play for an
// error atProxy reports tell that it failed at the proxy MixMusic
// connects through (Notice.Proxy), whose settings change it (#660); nil
// tells it of none.
func (p *Player) SetProxyErrors(atProxy func(error) bool) {
	p.errorWords.proxy.Store(&atProxy)
}
