package stream

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

// TestNormalPassesOverPremium picks, of what YouTube lists for a Premium
// account, what everyone gets, in Normal: the same as High of a video
// without Premium's formats, in the audio track asked for too, and never
// Premium's Opus of format 774 or AAC-LC of format 141 (#1604).
func TestNormalPassesOverPremium(t *testing.T) {
	opus := []ytdlpFormat{{"249", "opus", 55, 2}, {"250", "opus", 72, 2}, {"251", "opus", 138, 2}, {"251-drc", "opus", 140, 2}}
	aac := []ytdlpFormat{{"139", "mp4a.40.5", 49, 2}, {"140", "mp4a.40.2", 129, 2}}
	premium := []ytdlpFormat{{"774", "opus", 262, 2}, {"141", "mp4a.40.2", 256, 2}}
	for _, c := range []struct {
		name         string
		formats      []ytdlpFormat
		normal, best string
	}{
		{"everyone's", slices.Concat(aac, opus), "251", "251"},
		{"Premium's too", slices.Concat(aac, opus, premium), "251", "774"},
		{"AAC alone, Premium's too", slices.Concat(aac, premium[1:]), "140", "141"},
		{"live", []ytdlpFormat{{"233", "", 0, 0}, {"234", "", 0, 0}}, "234", "234"},
	} {
		if got := selectFormat(t, formats[QualityNormal], c.formats); got != c.normal {
			t.Errorf("%s: Normal is %s, want %s", c.name, got, c.normal)
		}
		if got := selectFormat(t, formats[QualityBest], c.formats); got != c.best {
			t.Errorf("%s: High is %s, want %s", c.name, got, c.best)
		}
	}
	tracks := []ytFormat{
		{FormatID: "251-0", ACodec: "opus", ABR: 130, AudioChannels: 2, Language: "es", LanguagePreference: -1},
		{FormatID: "774-0", ACodec: "opus", ABR: 256, AudioChannels: 2, Language: "es", LanguagePreference: -1},
		{FormatID: "251-1", ACodec: "opus", ABR: 130, AudioChannels: 2, Language: "en", LanguagePreference: 10},
		{FormatID: "774-1", ACodec: "opus", ABR: 256, AudioChannels: 2, Language: "en", LanguagePreference: 10},
	}
	for want, id := range map[string]string{"": "251-1", "es": "251-0"} {
		if got := selectYTDLP(t, formatsFor(QualityNormal, FormatAuto, want), tracks); got != id {
			t.Errorf("track %q: Normal is %s, want %s", want, got, id)
		}
	}
}

// TestNormalAsksAsAccountAtTheSignIn asks signed out in Normal, though
// Play audio as your account is on Every track, as Normal gains nothing
// from the account: only once YouTube asks to sign in to play the video
// does it ask as the account, for a stream that isn't Premium's, and a
// video YouTube refused the account too isn't asked for again at once.
// Back in High, the account is asked first again.
func TestNormalAsksAsAccountAtTheSignIn(t *testing.T) {
	free := func(context.Context) ([]byte, error) {
		return codecAnswer("webm", "opus", time.Now().Add(6*time.Hour).Unix()), nil
	}
	y := &accountYTDLP{asAccount: func(context.Context) ([]byte, error) { return premiumAnswer(t), nil }, signedOut: free}
	r := accountResolver(t, y)
	r.SetQuality(QualityNormal)
	s, startedSignedOut, err := r.ResolveFirst(context.Background(), testID)
	if err != nil || s.AsAccount || startedSignedOut {
		t.Fatalf("%+v, started signed out %v, %v", s, startedSignedOut, err)
	}
	if n := asAccountRuns(y); n != 0 {
		t.Errorf("yt-dlp ran %d times as the account for a track everyone can play", n)
	}

	r.SetQuality(QualityBest)
	if s, err = r.Resolve(context.Background(), testID); err != nil || !s.AsAccount || asAccountRuns(y) != 1 {
		t.Errorf("in High: %+v, %v, %d runs as the account", s, err, asAccountRuns(y))
	}

	y.signedOut = says(pleaseSignIn)
	r.SetQuality(QualityNormal)
	if s, err = r.Resolve(context.Background(), testID); err != nil || !s.AsAccount || asAccountRuns(y) != 2 {
		t.Fatalf("as YouTube asks to sign in: %+v, %v, %d runs as the account", s, err, asAccountRuns(y))
	}
	args := y.runs()[len(y.runs())-1]
	if i := slices.Index(args, "-f"); i < 0 || args[i+1] != formats[QualityNormal] {
		t.Errorf("the run as the account asks for %q", args)
	}

	// YouTube refuses the stream: Every track's mark, which finds a video
	// signed out for a while, isn't left, as nothing but the account finds it.
	r.Forget(testID)
	if s, err = r.Resolve(context.Background(), testID); err != nil || !s.AsAccount || asAccountRuns(y) != 3 {
		t.Errorf("after a refused stream: %+v, %v, %d runs as the account", s, err, asAccountRuns(y))
	}

	r.Forget(testID)
	y.asAccount = says(pleaseSignIn)
	for range 2 {
		if _, err = r.Resolve(context.Background(), testID); Account(err) != AccountRefused || errors.Is(err, ErrNeedsAccount) {
			t.Errorf("refused the account too: %v, as the account %q", err, Account(err))
		}
	}
	if n := asAccountRuns(y); n != 4 {
		t.Errorf("yt-dlp ran %d times as the account, want 4: once for a video it was refused", n)
	}
}
