package stream

import (
	"errors"
	"fmt"
	"iter"
)

// The words of a track YouTube plays only to some signed-in viewers (#577):
// signed-in viewers, signed-in adults, a channel's members or YouTube
// Music Premium's, which the user's account may pass (signInWall). They
// tell why it didn't play, and what to change for the account to be
// asked, or that it was, as asking as the account went, and never name a
// switch that is on.

// The ways asking as the user's account went for such a track, as Account
// names them, for the windows to tell in their language.
const (
	// AccountOff: Play audio as your account is off, while MixMusic is
	// signed in to YouTube Music.
	AccountOff = "off"
	// AccountSignIn: Play audio as your account is off, and MixMusic isn't
	// signed in to YouTube Music.
	AccountSignIn = "signIn"
	// AccountSignedOut: the switch is on, and MixMusic isn't signed in to
	// YouTube Music.
	AccountSignedOut = "signedOut"
	// AccountEnded: the switch is on, and YouTube ended the session, or it
	// lacks the cookies yt-dlp asks as: signing in again helps.
	AccountEnded = "ended"
	// AccountNotFirst: the switch is on, and MixMusic uses another Google
	// account of the session than its first, the one yt-dlp asks as.
	AccountNotFirst = "notFirst"
	// AccountSaver: the switch is on, and the streams are data saver's,
	// which never asks as the account.
	AccountSaver = "saver"
	// AccountNoTools: the switch is on, without yt-dlp or a JavaScript
	// runtime, which asking as the account takes.
	AccountNoTools = "noTools"
	// AccountRefused: the account was asked, and YouTube gave it no stream
	// that plays, or refused the one it gave a while ago.
	AccountRefused = "refused"
)

// Why a try as the account didn't ask, besides the Account constants.
const (
	// accountMarked: YouTube refused the stream of the video found as the
	// account less than refusalMark ago.
	accountMarked = "marked"
	// accountOnce: no run once more, after the signed-out ways: the video
	// has no refusal mark, so the account was asked first, or those met
	// no sign-in wall.
	accountOnce = "once"
	// accountLater: not first, as the user asks as the account only once
	// YouTube asks to sign in, after the signed-out ways (#644).
	accountLater = "later"
)

// ErrNeedsAccount is the kind of the failure of a track YouTube plays only
// to some signed-in viewers, whose words tell what to change in the
// settings for the user's account to be asked: signing in, Play audio as
// your account, more than data saver, a JavaScript runtime or the session's
// first Google account. It is an ErrUnavailable too.
var ErrNeedsAccount = fmt.Errorf("stream: YouTube sends this track only to some signed-in viewers: %w", ErrUnavailable)

// accountTry is how a resolve asked for the stream of a video as the
// account: why it didn't (skip), or why the stream found so wasn't taken
// (err).
type accountTry struct {
	// skip is one of the Account constants, accountMarked or accountOnce,
	// or "" when it asked.
	skip string
	err  error
}

// took reports whether the try asked as the account, and took the stream
// it found.
func (t accountTry) took() bool { return t.skip == "" && t.err == nil }

// notAsked are why a try didn't ask as the account, for the details.
var notAsked = map[string]string{
	AccountOff:       "Play audio as your account is off",
	AccountSignedOut: "MixMusic isn't signed in to YouTube Music",
	AccountEnded:     "YouTube ended the session, or it lacks its LOGIN_INFO or SAPISID cookie",
	AccountNotFirst:  "MixMusic uses another Google account of the session than its first, which yt-dlp asks as",
	AccountSaver:     "the quality is data saver's",
	AccountNoTools:   "yt-dlp or a JavaScript runtime is missing",
	accountMarked:    fmt.Sprintf("YouTube refused the audio found as your account less than %d minutes ago", int(refusalMark.Minutes())),
	accountLater:     "Play audio as your account asks only when YouTube asks to sign in",
}

// said tells how a try that took no stream went, for the details: why the
// stream found as the account wasn't taken, or why it didn't ask.
func (t accountTry) said() error {
	if t.skip == "" {
		return trimmed(t.err, "stream: ")
	}
	return errors.New("not asked: " + notAsked[t.skip])
}

// signedInOff are the words of a track YouTube plays only to signed-in
// viewers while Play audio as your account is off, signed in: it plays
// those.
const signedInOff = "YouTube plays this track only to signed-in viewers; Play audio as your account, in Settings › Playback, can play it"

// accountWords follow why a track YouTube plays only to some signed-in
// viewers didn't play, by the way asking as the account went: what to
// change, or that the account was asked too.
var accountWords = map[string]string{
	AccountOff:       "your account wasn't asked, as Play audio as your account is off, in Settings › Playback",
	AccountSignIn:    "sign in to YouTube Music in Settings › Accounts, then turn on Play audio as your account in Settings › Playback",
	AccountSignedOut: "sign in to YouTube Music in Settings › Accounts for your account to be asked",
	AccountEnded:     "sign in to YouTube Music again, in Settings › Accounts, for your account to be asked",
	AccountNotFirst:  "your account is asked only while MixMusic uses the first Google account of your session, in Settings › Accounts",
	AccountSaver:     "data saver never asks as your account: choose Normal or High in Settings › Playback",
	AccountNoTools:   "asking as your account takes yt-dlp and a JavaScript runtime, in Settings › Playback › Tools",
	AccountRefused:   "YouTube didn't give it to your account either",
}

// accountFailure is why a resolve found no stream, err, of the signed-out
// ways, with how it asked as the account: first, and once more after
// those (againAsAccount). Its steps tell both, for the details of the
// track; its words, of a sign-in wall, what to change, or that the
// account was asked too.
type accountFailure struct {
	err          error
	first, again accountTry
	// way is how asking as the account went, one of the Account constants,
	// when err is of a sign-in wall; "" otherwise.
	way string
	// route names the signed-out way whose error err is, when it tells no
	// steps of its own.
	route string
	// offer is set when the account may be asked for the video once, as
	// the user asks (OffersAccount).
	offer bool
}

func (e *accountFailure) Error() string {
	switch {
	case e.way == "":
		return e.err.Error()
	case e.way == AccountOff && Reason(e.err) == ReasonSignedIn:
		return signedInOff
	}
	return e.err.Error() + "; " + accountWords[e.way]
}

// Unwrap gives err, and ErrNeedsAccount when the words tell what to
// change.
func (e *accountFailure) Unwrap() []error {
	if e.way != "" && e.way != AccountRefused {
		return []error{e.err, ErrNeedsAccount}
	}
	return []error{e.err}
}

// Steps tells how asking as the account went first, then the signed-out
// ways, then the run once more as the account, when there was one. While
// the account is asked only once YouTube asks to sign in, how that went
// comes after the signed-out ways alone.
func (e *accountFailure) Steps() iter.Seq2[string, error] {
	return func(yield func(string, error) bool) {
		later := e.first.skip == accountLater
		if !later && !yield("as your account", e.first.said()) {
			return
		}
		var st interface {
			Steps() iter.Seq2[string, error]
		}
		if errors.As(e.err, &st) {
			for what, why := range st.Steps() {
				if !yield(what, why) {
					return
				}
			}
		} else if !yield(e.route, trimmed(trimmed(e.err, "stream: "), "yt-dlp: ")) {
			return
		}
		switch {
		case later && e.again.skip != accountOnce:
			yield("as your account", e.again.said())
		case e.again.skip == "":
			yield("as your account, tried again", e.again.said())
		}
	}
}

// Account tells how asking as the user's account went, one of the Account
// constants, when err, of finding a stream, is of a track YouTube plays
// only to some signed-in viewers, whose reason Reason gives: "" for any
// other error.
func Account(err error) string {
	var f *accountFailure
	if errors.As(err, &f) {
		return f.way
	}
	return ""
}

// OffersAccount reports whether err, of finding a stream, is of a track
// the user's account may be asked for once, as they ask (AsAccountOnce):
// one YouTube asks to sign in to play, while Play audio as your account
// is off, signed in, with what asking as the account takes, and the
// account not refused it a while ago (#644). The toast of the track
// offers Play as your account then.
func OffersAccount(err error) bool {
	var f *accountFailure
	return errors.As(err, &f) && f.offer
}

// asAccountFailure is err, why the signed-out ways found no stream of a
// video, told with how asking as the account went: first, and once more
// (again), or only once YouTube asked to sign in. While the switch is
// off, only a sign-in wall's is, and that of a track the account may be
// asked for once (OffersAccount); while it asks only once YouTube asks
// to sign in, only those.
func (r *Resolver) asAccountFailure(videoID string, quality Quality, err error, first, again accountTry) error {
	wall := signInWall(err)
	off := first.skip == AccountOff
	offer, marked := false, false
	if off && asksToSignIn(err) {
		_, why := r.accountSession(videoID, quality, asking{once: true})
		offer, marked = why == "", why == accountMarked
	}
	switch {
	case off && !wall && !offer, first.skip == accountLater && !asksToSignIn(err):
		return err
	}
	f := &accountFailure{err: err, first: first, again: again, route: "yt-dlp", offer: offer}
	if r.Direct != nil {
		// Without yt-dlp, the player API's plain words.
		f.route = "YouTube's player API"
	}
	if !wall {
		return f
	}
	switch {
	case first.skip == "" || again.skip == "" || first.skip == accountMarked || again.skip == accountMarked || marked:
		f.way = AccountRefused
	case off && r.signedOut():
		f.way = AccountSignIn
	case first.skip == accountLater && again.skip == accountOnce:
		// Time ran out before the account was asked: the wall's words alone.
	case first.skip == accountLater:
		f.way = again.skip
	default:
		f.way = first.skip
	}
	return f
}
