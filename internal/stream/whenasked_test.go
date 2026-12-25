package stream

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

// whenAskedResolver is accountResolver asking as the account only once
// YouTube asks to sign in (#644).
func whenAskedResolver(t *testing.T, y *accountYTDLP) *Resolver {
	t.Helper()
	r := accountResolver(t, y)
	r.SetAsAccount(false)
	r.SetAsAccountWhenAsked(true)
	return r
}

// says is a fake yt-dlp's answer of a video it found no stream of, for
// msg, as yt-dlp prints it.
func says(msg string) func(context.Context) ([]byte, error) {
	return func(context.Context) ([]byte, error) {
		return nil, ytdlpFailure("ERROR: [youtube] " + testID + ": " + msg + "\n")
	}
}

// The ways YouTube asks to sign in to play a video, as yt-dlp prints them.
const (
	pleaseSignIn = "Please sign in. This helps protect our community."
	botCheck     = "Sign in to confirm you’re not a bot. Use --cookies-from-browser or --cookies for the authentication."
)

// TestWhenAskedFindsSignedOut finds the stream of a track YouTube plays to
// everyone signed out, as fast as with the choice off: the account isn't
// asked, and ResolveFirst looks for no stream beside the signed-out one.
func TestWhenAskedFindsSignedOut(t *testing.T) {
	signedOut := func(context.Context) ([]byte, error) {
		return codecAnswer("webm", "opus", time.Now().Add(6*time.Hour).Unix()), nil
	}
	y := &accountYTDLP{asAccount: func(context.Context) ([]byte, error) { return premiumAnswer(t), nil }, signedOut: signedOut}
	r := whenAskedResolver(t, y)
	s, startedSignedOut, err := r.ResolveFirst(context.Background(), testID)
	if err != nil || s.AsAccount || startedSignedOut || s.Route != RouteQuick {
		t.Fatalf("%+v, started signed out %v, %v", s, startedSignedOut, err)
	}
	if n := asAccountRuns(y); n != 0 {
		t.Errorf("yt-dlp ran %d times as the account", n)
	}
}

// TestWhenAskedAsksAtTheSignIn asks as the account, once, after the
// signed-out ways, for a video YouTube asks to sign in to play: its
// "Please sign in", its check of age, a channel's members only, YouTube
// Music Premium's members only, and its check of bots. Not for another
// failure, which keeps its words, nor at data saver, which says what to
// change.
func TestWhenAskedAsksAtTheSignIn(t *testing.T) {
	for _, c := range []struct {
		name, msg string
		asked     bool
	}{
		{"please sign in", pleaseSignIn, true},
		{"age", "Sign in to confirm your age. This video may be inappropriate for some users.", true},
		{"members only", "Join this channel to get access to members-only content like this video, and other exclusive perks.", true},
		{"Premium only", "This video is only available to Music Premium members", true},
		{"bot check", botCheck, true},
		{"country", "The uploader has not made this video available in your country", false},
		{"private", "Private video. Sign in if you've been granted access to this video", false},
	} {
		logs := captureLog(t)
		y := &accountYTDLP{asAccount: func(context.Context) ([]byte, error) { return premiumAnswer(t), nil }, signedOut: says(c.msg)}
		r := whenAskedResolver(t, y)
		s, err := r.Resolve(context.Background(), testID)
		if c.asked {
			if err != nil || !s.AsAccount || s.Route != RouteAccount || s.Itag() != 774 {
				t.Errorf("%s: %+v, %v; want the account's stream", c.name, s, err)
			}
			// The quick and the full run signed out, then the account's.
			if runs := y.runs(); len(runs) != 3 || !slices.Contains(runs[2], "--cookies") {
				t.Errorf("%s: yt-dlp ran %d times: %q", c.name, len(runs), runs)
			}
			if !strings.Contains(logs.String(), "found the stream of "+testID+" as your YouTube Music account as YouTube asked to sign in in ") {
				t.Errorf("%s: the log:\n%s", c.name, logs)
			}
			continue
		}
		_, signedOut := says(c.msg)(context.Background())
		if err == nil || err.Error() != signedOut.Error() || Account(err) != "" || OffersAccount(err) {
			t.Errorf("%s: %v, as the account %q; want the signed-out failure %v", c.name, err, Account(err), signedOut)
		}
		if n := asAccountRuns(y); n != 0 {
			t.Errorf("%s: yt-dlp ran %d times as the account", c.name, n)
		}
	}

	y := &accountYTDLP{asAccount: func(context.Context) ([]byte, error) { return premiumAnswer(t), nil }, signedOut: says(pleaseSignIn)}
	r := whenAskedResolver(t, y)
	r.SetQuality(QualitySaver)
	_, err := r.Resolve(context.Background(), testID)
	const why = "YouTube plays this track only to signed-in viewers"
	if err == nil || Account(err) != AccountSaver || err.Error() != why+"; data saver never asks as your account: choose Normal or High in Settings › Playback" ||
		!errors.Is(err, ErrNeedsAccount) || OffersAccount(err) {
		t.Errorf("data saver: %v, as the account %q", err, Account(err))
	}
	if got, want := stepsOf(t, err), [][2]string{{"yt-dlp", why}, {"as your account", "not asked: the quality is data saver's"}}; !slices.Equal(got, want) {
		t.Errorf("data saver: steps %q, want %q", got, want)
	}
	if n := asAccountRuns(y); n != 0 {
		t.Errorf("data saver: yt-dlp ran %d times as the account", n)
	}
}

// TestWhenAskedRefusedWaits remembers, for 10 minutes, a video YouTube
// refused the account too, after it asked to sign in: its next plays
// don't ask as the account, and say that YouTube didn't give it to the
// account either. The mark goes after 10 minutes, as the session changes,
// and as MixMusic signs in again (ForgetRefusals), and another video is
// asked for meanwhile.
func TestWhenAskedRefusedWaits(t *testing.T) {
	const words = "YouTube plays this track only to signed-in viewers; YouTube didn't give it to your account either"
	refused := says(pleaseSignIn)
	y := &accountYTDLP{asAccount: refused, signedOut: refused}
	r := whenAskedResolver(t, y)
	played := func(name string, asked int) {
		t.Helper()
		_, err := r.Resolve(context.Background(), testID)
		if err == nil || err.Error() != words || Account(err) != AccountRefused || errors.Is(err, ErrNeedsAccount) || OffersAccount(err) {
			t.Errorf("%s: %v, as the account %q", name, err, Account(err))
		}
		if n := asAccountRuns(y); n != asked {
			t.Errorf("%s: yt-dlp ran %d times as the account, want %d", name, n, asked)
		}
	}
	played("1st play", 1)
	_, err := r.Resolve(context.Background(), testID)
	want := [][2]string{{"yt-dlp", "YouTube plays this track only to signed-in viewers"},
		{"as your account", "not asked: YouTube refused the audio found as your account less than 10 minutes ago"}}
	if got := stepsOf(t, err); !slices.Equal(got, want) {
		t.Errorf("2nd play: steps %q, want %q", got, want)
	}
	played("3rd play", 1)

	backdate(t, r, testID, refusalMark)
	played("10 minutes on", 2)
	r.ForgetRefusals()
	played("signed in again", 3)
	session := testSession()
	session[0].Value = "another-login"
	r.Session = func() []*http.Cookie { return session }
	played("another session", 4)
	played("another session, again", 4)
}

// TestWhenAskedRefusedURLAsksAgain asks as the account again for a video
// whose stream found as it YouTube refused, as after a move to another
// network: the account was given the video, so no mark keeps it from
// asking for a stream that plays.
func TestWhenAskedRefusedURLAsksAgain(t *testing.T) {
	y := &accountYTDLP{asAccount: func(context.Context) ([]byte, error) { return premiumAnswer(t), nil }, signedOut: says(pleaseSignIn)}
	r := whenAskedResolver(t, y)
	for i := range 2 {
		if s, err := r.Resolve(context.Background(), testID); err != nil || !s.AsAccount {
			t.Fatalf("play %d: %+v, %v", i+1, s, err)
		}
		r.Forget(testID) // as after YouTube refused its URL
	}
	if n := asAccountRuns(y); n != 2 {
		t.Errorf("yt-dlp ran %d times as the account, want 2", n)
	}
}

// TestWhenAskedTurnedOff finds again, signed out, the streams found as the
// account once the choice is off, and forgets the marks of its refusals.
func TestWhenAskedTurnedOff(t *testing.T) {
	answer := func(context.Context) ([]byte, error) { return premiumAnswer(t), nil }
	y := &accountYTDLP{asAccount: answer, signedOut: says(pleaseSignIn)}
	r := whenAskedResolver(t, y)
	if s, err := r.Resolve(context.Background(), testID); err != nil || !s.AsAccount {
		t.Fatalf("%+v, %v", s, err)
	}
	r.mu.Lock()
	r.mark(songID)
	r.mu.Unlock()
	r.SetAsAccountWhenAsked(false)
	if r.Fresh(testID) {
		t.Error("the stream found as the account stays")
	}
	r.mu.Lock()
	marks := len(r.refusedAsAccount)
	r.mu.Unlock()
	if marks != 0 {
		t.Errorf("%d marks stay", marks)
	}
	if _, err := r.Resolve(context.Background(), testID); err == nil || Account(err) != AccountOff {
		t.Errorf("off: %v, as the account %q", err, Account(err))
	}
}

// TestAsAccountOnce plays, as the account, a track YouTube asks to sign in
// to play while the choice is off, once the user asks from its toast: its
// failure offers it, and the next play asks as the account first, at
// once, without the signed-out ways. It asks so once: the play after the
// stream it found went asks signed out, and offers it again.
func TestAsAccountOnce(t *testing.T) {
	y := &accountYTDLP{asAccount: func(context.Context) ([]byte, error) { return premiumAnswer(t), nil }, signedOut: says(pleaseSignIn)}
	r := accountResolver(t, y)
	r.SetAsAccount(false)
	_, err := r.Resolve(context.Background(), testID)
	if err == nil || err.Error() != signedInOff || Account(err) != AccountOff || !OffersAccount(err) {
		t.Fatalf("%v, as the account %q, offers %v", err, Account(err), OffersAccount(err))
	}
	before := len(y.runs())
	r.AsAccountOnce(testID)
	s, startedSignedOut, err := r.ResolveFirst(context.Background(), testID)
	if err != nil || !s.AsAccount || startedSignedOut || s.Route != RouteAccount {
		t.Fatalf("asked once: %+v, started signed out %v, %v", s, startedSignedOut, err)
	}
	// The run as the account, and the signed-out ways beside it, which
	// started at once.
	if n := asAccountRuns(y); n != 1 {
		t.Errorf("yt-dlp ran %d times as the account, want 1", n)
	}
	if s, err := r.Resolve(context.Background(), testID); err != nil || !s.AsAccount {
		t.Errorf("the next play, while the stream lasts: %+v, %v", s, err)
	}
	r.Forget(testID)
	_, err = r.Resolve(context.Background(), testID)
	if err == nil || !OffersAccount(err) || asAccountRuns(y) != 1 {
		t.Errorf("once the stream went: %v, offers %v, %d runs as the account", err, OffersAccount(err), asAccountRuns(y))
	}
	if n := len(y.runs()) - before; n < 3 {
		t.Errorf("yt-dlp ran %d times since the toast's play", n)
	}
}

// TestAsAccountOnceRefused remembers, for 10 minutes, a track the account
// was refused as the user asked from its toast: its next failure offers
// it no more, and says that YouTube didn't give it to the account either.
func TestAsAccountOnceRefused(t *testing.T) {
	refused := says(pleaseSignIn)
	y := &accountYTDLP{asAccount: refused, signedOut: refused}
	r := accountResolver(t, y)
	r.SetAsAccount(false)
	r.AsAccountOnce(testID)
	const words = "YouTube plays this track only to signed-in viewers; YouTube didn't give it to your account either"
	for i, asked := range []int{1, 1} {
		_, err := r.Resolve(context.Background(), testID)
		if err == nil || err.Error() != words || Account(err) != AccountRefused || OffersAccount(err) {
			t.Errorf("play %d: %v, as the account %q, offers %v", i+1, err, Account(err), OffersAccount(err))
		}
		if n := asAccountRuns(y); n != asked {
			t.Errorf("play %d: yt-dlp ran %d times as the account, want %d", i+1, n, asked)
		}
	}
	backdate(t, r, testID, refusalMark)
	if _, err := r.Resolve(context.Background(), testID); !OffersAccount(err) {
		t.Errorf("10 minutes on: %v, offers no play as the account", err)
	}
}

// TestOffersAccount offers to play as the account, once, a track YouTube
// asks to sign in to play, its check of bots too, while the choice is off
// and asking as the account would ask: not signed out, at data saver,
// without a JavaScript runtime, while MixMusic uses another Google account
// than the session's first, for another failure, nor while the account is
// asked by itself.
func TestOffersAccount(t *testing.T) {
	off := func(r *Resolver) { r.SetAsAccount(false) }
	for _, c := range []struct {
		name, msg string
		set       func(r *Resolver)
		offers    bool
	}{
		{"please sign in", pleaseSignIn, off, true},
		{"bot check", botCheck, off, true},
		{"members only", "Join this channel to get access to members-only content like this video, and other exclusive perks.", off, true},
		{"country", "The uploader has not made this video available in your country", off, false},
		{"signed out", pleaseSignIn, func(r *Resolver) {
			off(r)
			r.Session = func() []*http.Cookie { return nil }
		}, false},
		{"another Google account", pleaseSignIn, func(r *Resolver) {
			off(r)
			r.Session = func() []*http.Cookie { return nil }
			r.NoSession = func() string { return AccountNotFirst }
		}, false},
		{"data saver", pleaseSignIn, func(r *Resolver) {
			off(r)
			r.SetQuality(QualitySaver)
		}, false},
		{"no runtime", pleaseSignIn, func(r *Resolver) {
			off(r)
			r.Tools.Configure(yes(t), "none-such")
		}, false},
		{"every track", pleaseSignIn, nil, false},
		{"when asked", pleaseSignIn, func(r *Resolver) {
			off(r)
			r.SetAsAccountWhenAsked(true)
		}, false},
	} {
		refused := says(c.msg)
		y := &accountYTDLP{asAccount: refused, signedOut: refused}
		r := accountResolver(t, y)
		if c.set != nil {
			c.set(r)
		}
		_, err := r.Resolve(context.Background(), testID)
		if err == nil || OffersAccount(err) != c.offers {
			t.Errorf("%s: %v, offers %v, want %v", c.name, err, OffersAccount(err), c.offers)
		}
	}

	// The check of bots keeps its words, and its kind.
	y := &accountYTDLP{asAccount: says(botCheck), signedOut: says(botCheck)}
	r := accountResolver(t, y)
	r.SetAsAccount(false)
	_, err := r.Resolve(context.Background(), testID)
	if err == nil || err.Error() != "YouTube asks to confirm this is not a bot; try again in a while" || !errors.Is(err, ErrThrottled) ||
		Account(err) != "" || errors.Is(err, ErrNeedsAccount) {
		t.Errorf("bot check: %v, as the account %q", err, Account(err))
	}
}
