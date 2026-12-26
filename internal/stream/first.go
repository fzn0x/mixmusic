package stream

import (
	"context"
	"log"
	"time"
)

// A track that starts at once, as the account (#955): yt-dlp takes several
// seconds to find a stream as the user's account, as it asks YouTube's
// clients and solves their challenge with the JavaScript runtime, where
// the signed-out ways take a fraction of a second. A track the user plays
// starts with whichever finds a stream first. When the signed-out ways
// do, the track plays their stream to its end, from SignedOutPath: the
// account's, found on meanwhile, is the stream of the video's next play,
// as of the tracks after it, which the player finds ahead.

// SignedOutSuffix ends the path the proxy serves at, after Path, the stream
// found signed out that a track started with while the account's was
// found (ResolveFirst).
const SignedOutSuffix = "/signed-out"

// SignedOutPath returns the path the proxy serves the stream found signed
// out of a video at, that a track started with (ResolveFirst).
func SignedOutPath(videoID string) string { return Path(videoID) + SignedOutSuffix }

// ResolveFirst returns the stream of a video a track starts with at once:
// what Resolve returns, unless it would ask as the user's account, which
// a stream it holds doesn't. Then the signed-out ways look for one beside
// it, and the first stream found is the track's: signedOut tells that
// the signed-out ways found it, whose stream ResolveSignedOut returns from
// then on, for the proxy to serve the play from (SignedOutPath).
func (r *Resolver) ResolveFirst(ctx context.Context, videoID string) (s Stream, signedOut bool, err error) {
	if !ValidKey(videoID) {
		return Stream{}, false, ErrBadVideoID
	}
	r.mu.Lock()
	quality := r.quality
	r.mu.Unlock()
	if r.Fresh(videoID) || !r.asksAsAccount(videoID, quality) {
		s, err := r.Resolve(ctx, videoID)
		return s, false, err
	}
	start := time.Now()
	r.mu.Lock()
	account := r.begin(r.calls, videoID, r.resolve)
	if r.startedSignedOut == nil {
		r.startedSignedOut = map[string]*resolution{}
	}
	plain := r.begin(r.startedSignedOut, videoID, r.signedOutFirst)
	r.mu.Unlock()
	for {
		var accountDone, plainDone <-chan struct{}
		if account != nil {
			accountDone = account.done
		}
		if plain != nil {
			plainDone = plain.done
		}
		select {
		case <-accountDone:
			// Its failure is the answer: resolve looked the signed-out ways
			// too, as without the account's.
			s, err := r.result(account)
			if err == nil && s.Route == RouteQuick && s.Surround == nil {
				r.lookBehind(videoID) // as Resolve does
			}
			return s, false, err
		case <-plainDone:
			s, err := r.result(plain)
			if err == nil {
				log.Printf("mixmusic: %s starts with its stream found signed out, in %s: the one as your YouTube Music account is for its next play",
					videoID, time.Since(start).Round(10*time.Millisecond))
				return s, true, nil
			}
			plain = nil // the account's way is the answer
		case <-ctx.Done():
			return Stream{}, false, ctx.Err()
		}
	}
}

// ResolveSignedOut returns the stream found signed out of a video that a
// track started with (ResolveFirst), for the proxy to serve the rest of
// the play from: found signed out again once it is about to expire, or
// after ForgetSignedOut.
func (r *Resolver) ResolveSignedOut(ctx context.Context, videoID string) (Stream, error) {
	if !ValidKey(videoID) {
		return Stream{}, ErrBadVideoID
	}
	r.mu.Lock()
	if r.startedSignedOut == nil {
		r.startedSignedOut = map[string]*resolution{}
	}
	res := r.begin(r.startedSignedOut, videoID, r.signedOutFirst)
	r.mu.Unlock()
	return r.wait(ctx, res)
}

// ForgetSignedOut drops the stream found signed out of a video that a track
// started with, after YouTube refused its URL, as Forget does the others,
// by every key it was kept by: the account's stays.
func (r *Resolver) ForgetSignedOut(videoID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if res := r.startedSignedOut[videoID]; res != nil {
		select {
		case <-res.done:
			forgetRes(r.startedSignedOut, res)
		default:
		}
	}
}

// KnownSignedOut is Known of the stream found signed out that a track
// started with (ResolveFirst).
func (r *Resolver) KnownSignedOut(videoID string) (Stream, bool) {
	r.mu.Lock()
	res := r.startedSignedOut[videoID]
	r.mu.Unlock()
	return r.knownOf(res)
}

// signedOutFirst finds the stream of a video the signed-out ways find, for
// a track to start with: in stereo, as its 5.1 audio, which the account's
// stream may hold, is for the video's next play.
func (r *Resolver) signedOutFirst(ctx context.Context, videoID string, quality Quality) (Stream, error) {
	s, err := r.signedOutWays(ctx, videoID, quality)
	if err != nil {
		return Stream{}, err
	}
	s.Surround, s.later = nil, nil
	return quality.found(s), nil
}

// asksAsAccount reports whether Resolve would ask for the stream of a video
// as the user's account first (accountSession): for every track, or for
// the video once (AsAccountOnce).
func (r *Resolver) asksAsAccount(videoID string, quality Quality) bool {
	id, _ := SplitKey(videoID)
	r.mu.Lock()
	once := r.onceAsAccount[id]
	r.mu.Unlock()
	cookies, _ := r.accountSession(videoID, quality, asking{once: once})
	return cookies != nil
}
