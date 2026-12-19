package app

// A phone's sign-in to Spotify from a computer it controls, paired
// (#1041), beside its own sign-in window (#1251). The phone asks the computer for its Spotify web session (remote.ServiceSpotify),
// which its user allows there (remotesignin.go), and signs in with its
// sp_dc as with one pasted (spotifySignInSPDC), as the Spotify account the
// computer uses.

import (
	"context"
	"errors"

	"github.com/fzn0x/mixmusic/internal/remote"
	"github.com/fzn0x/mixmusic/internal/spotify"
	"github.com/fzn0x/mixmusic/locales"
)

// SpotifySignIn signs MixMusic in to Spotify with the web session of the
// computer id, which this one controls, paired, once its user allows it
// there.
func (rc *Remote) SpotifySignIn(ctx context.Context, id string) (AccountsStatus, error) {
	ctx, cancel := context.WithTimeout(ctx, remoteSignInFor)
	defer cancel()
	si, err := rc.signInFrom(ctx, id, remote.ServiceSpotify)
	if err != nil {
		return AccountsStatus{}, err
	}
	var spDC, spKey, spT string
	for _, c := range si.Cookies {
		switch c.Name {
		case "sp_dc":
			spDC = c.Value
		case "sp_key":
			spKey = c.Value
		case "sp_t":
			spT = c.Value
		}
	}
	if spDC == "" {
		// A computer that handed over another sign-in in its place.
		return AccountsStatus{}, remote.ErrNotSignedIn
	}
	status, err := rc.a.spotifySignInSPDC(ctx, spDC, spKey, spT)
	if errors.Is(err, spotify.ErrInvalidSPDC) {
		// The session Spotify refused is the computer's: it signs in again
		// there, as this device has no cookie to copy (#1420).
		name := ""
		if kept, ok := rc.a.paired(id); ok {
			name = kept.Name
		}
		err = wordedLater("Spotify refused the sign-in the computer gave", func() string {
			if name == "" {
				// Unpaired while it waited for Allow, or nameless.
				return locales.AccountSettingsSpotifyHandOverRefused(locales.RemoteThatComputer())
			}
			return locales.AccountSettingsSpotifyHandOverRefused(name)
		}, err)
	}
	return status, err
}
