package stream

import "errors"

// Asking as the account only when YouTube asks to sign in (#644): Play
// audio as your account is a choice of Off, Only when YouTube asks to
// sign in, and Every track. The middle one finds every stream signed out,
// as fast as Off, and asks as the account, once, only for a video the
// signed-out ways can't find, as YouTube asks to sign in to play it: its
// "Please sign in", its check of age, a channel's members only, YouTube
// Music Premium's members only, and its check of bots, which an account
// passes too. While the choice is Off, the toast of such a track offers
// to play it as the account once (AsAccountOnce). An account refused
// such a video isn't asked for it again for refusalMark.

// maxOnceAsAccount bounds how many videos the resolver keeps of those the
// user asked to play as their account once, before they play.
const maxOnceAsAccount = 100

// asking is how a resolve asks for the stream of a video as the account:
// again, after the signed-out ways (againAsAccount), rather than before
// them, and once, for a video the user asked to play as their account
// once (AsAccountOnce), which asks before them, as Every track does.
type asking struct{ again, once bool }

// SetAsAccountWhenAsked has the resolver ask for the stream of a video as
// the user's YouTube Music account only once the signed-out ways can't
// find it, as YouTube asks to sign in to play it, from now on, while
// SetAsAccount doesn't ask for every one. The streams found as the
// account are found again, and the marks of the videos the account was
// refused go.
func (r *Resolver) SetAsAccountWhenAsked(on bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.whenAsked == on {
		return
	}
	r.whenAsked = on
	r.refusedAsAccount = nil
	for videoID, res := range r.calls {
		select {
		case <-res.done:
			if res.err == nil && res.stream.AsAccount {
				delete(r.calls, videoID)
			}
		default: // running: it ends as it was asked
		}
	}
}

// AsAccountOnce has the next resolve of a video ask for its stream as the
// user's YouTube Music account first, as Every track does, once: the
// toast of a track YouTube asks to sign in to play offers it while Play
// audio as your account is off (OffersAccount). The stream found so is
// kept as any other, until it is about to expire.
func (r *Resolver) AsAccountOnce(videoID string) {
	if !ValidVideoID(videoID) {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.onceAsAccount == nil || len(r.onceAsAccount) >= maxOnceAsAccount {
		r.onceAsAccount = map[string]bool{}
	}
	r.onceAsAccount[videoID] = true
}

// takeOnce reports whether the user asked to play a video as their account
// once (AsAccountOnce), which a resolve of any of its audio keys then
// takes.
func (r *Resolver) takeOnce(videoID string) bool {
	videoID, _ = SplitKey(videoID)
	r.mu.Lock()
	defer r.mu.Unlock()
	once := r.onceAsAccount[videoID]
	delete(r.onceAsAccount, videoID)
	return once
}

// everyTrack reports whether the user asks for every stream of quality as
// their account (every).
func (r *Resolver) everyTrack(quality Quality) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.every(quality)
}

// every reports whether the user asks for every stream of quality as their
// account (SetAsAccount): but at QualityNormal, whose streams YouTube gives
// signed out too, faster, so that Every track asks there as Only when
// YouTube asks to sign in does. It runs under the resolver's mutex.
func (r *Resolver) every(quality Quality) bool {
	return r.asAccount && quality != QualityNormal
}

// asksToSignIn reports whether err, why the signed-out ways found no
// stream, is YouTube asking to sign in to play the video: its sign-in
// wall (signInWall), or its check of bots, which passes as an account.
func asksToSignIn(err error) bool {
	if signInWall(err) {
		return true
	}
	var f failure
	bot, _ := plainError("not a bot")
	return errors.As(err, &f) && f.msg == bot
}

// markAsked remembers that YouTube refused the account a video it asked to
// sign in to play (err), when it was asked as the account, before or
// after the signed-out ways, as the user asks only then or for the video
// once: the account isn't asked for it again for refusalMark. Every
// track's runs leave no mark: its marks are of the streams YouTube
// refused (refused).
func (r *Resolver) markAsked(videoID string, quality Quality, err error, first, again accountTry) {
	if !asksToSignIn(err) || first.skip != "" && again.skip != "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.every(quality) {
		r.mark(videoID)
	}
}
