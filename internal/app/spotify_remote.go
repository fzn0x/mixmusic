package app

// A phone's sign-in to Spotify from a computer it controls, paired
// (#1041): MyGo reads no web view's cookies on phones, so the sp_dc of a
// web session never came out of the phone's own sign-in window. The phone
// asks the computer for its Spotify web session (remote.ServiceSpotify),
// which its user allows there (remotesignin.go), and signs in with its
// sp_dc as with one pasted (spotifySignInSPDC), as the Spotify account the
// computer uses.

import (
	"context"

	"github.com/fzn0x/mixmusic/internal/remote"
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
	return rc.a.spotifySignInSPDC(ctx, spDC, spKey, spT)
}
