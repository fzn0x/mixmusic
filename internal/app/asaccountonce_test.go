package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// accountOnceApp is an app whose resolver's yt-dlp finds no stream signed
// out, and finds one as the user's account, whose runs it counts.
func accountOnceApp(t *testing.T) (*App, *atomic.Int32) {
	t.Helper()
	a := newQuietApp(t, nil)
	a.resolver.Direct = nil
	// Without tools the resolver asks as the account, as it does in its tests.
	a.resolver.Tools = nil
	a.resolver.Session = func() []*http.Cookie {
		return []*http.Cookie{{Name: "LOGIN_INFO", Value: "made-up-login"}, {Name: "SAPISID", Value: "made-up-sapisid"}}
	}
	var asAccount atomic.Int32
	a.resolver.Run = func(ctx context.Context, args ...string) ([]byte, error) {
		if !slices.Contains(args, "--cookies") {
			return nil, errors.New("YouTube plays this track only to signed-in viewers")
		}
		asAccount.Add(1)
		return fmt.Appendf(nil, `{"url": "https://example.com/account?expire=%d", "ext": "webm", "acodec": "opus", "abr": 256, "duration": 200}`,
			time.Now().Add(6*time.Hour).Unix()), nil
	}
	return a, &asAccount
}

// TestPlayAsAccountOnce plays a track as the user's account once they ask,
// from the toast of a track YouTube asks to sign in to play, while Play
// audio as your account is off (#644): a YouTube Music track, and the
// recording found of a Spotify track. Its next play asks as the account
// first; the plays of other tracks ask signed out, as before.
func TestPlayAsAccountOnce(t *testing.T) {
	a, asAccount := accountOnceApp(t)
	matched := ytTrack("bbbbbbbbbbb")
	matched.Title = "Matched"
	if err := a.matcher.Known.Set(map[string]media.Track{"spotify:1": matched}); err != nil {
		t.Fatal(err)
	}
	p := &Player{a}
	ctx := player.PlayingNow(context.Background())
	for _, tr := range []media.Track{ytTrack("aaaaaaaaaaa"), {ID: "spotify:1", Source: media.SourceSpotify, Title: "Matched"}} {
		if _, err := p.PrepareStream(ctx, tr); err == nil || asAccount.Load() != 0 {
			t.Fatalf("%s played, %d runs as the account", tr.ID, asAccount.Load())
		}
		p.AsAccountOnce(tr)
		src, err := p.PrepareStream(ctx, tr)
		if err != nil || asAccount.Load() != 1 {
			t.Fatalf("%s, asked once: %+v, %v; %d runs as the account", tr.ID, src, err, asAccount.Load())
		}
		yt, _ := a.matcher.Matched(tr)
		if s, ok := a.resolver.Known(strings.TrimPrefix(yt.ID, "yt:")); !ok || !s.AsAccount {
			t.Errorf("%s: the resolver knows %+v", tr.ID, s)
		}
		asAccount.Store(0)
	}
	if _, err := p.PrepareStream(ctx, ytTrack("ccccccccccc")); err == nil || asAccount.Load() != 0 {
		t.Errorf("another track played, %d runs as the account", asAccount.Load())
	}
	// A track of the music on this computer has no recording to ask for.
	p.AsAccountOnce(media.Track{ID: "file:song.mp3", Source: media.SourceFile})
}

// TestAudioAsAccountWhenAskedApplies tells the resolver to ask as the
// account only once YouTube asks to sign in as the settings choose it,
// which finds again the streams found as the account; not on a phone,
// which runs no yt-dlp.
func TestAudioAsAccountWhenAskedApplies(t *testing.T) {
	a, _ := accountOnceApp(t)
	p := &Player{a}
	tr := ytTrack("aaaaaaaaaaa")
	p.AsAccountOnce(tr)
	if _, err := p.PrepareStream(context.Background(), tr); err != nil {
		t.Fatal(err)
	}
	if err := a.settings.Update(func(s *settings.Settings) error {
		s.AudioAsAccountWhenAsked = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	a.apply(a.settings.Get())
	if _, kept := a.resolver.Known("aaaaaaaaaaa"); kept != onPhone {
		t.Errorf("the stream found as the account kept %v as the choice changed", kept)
	}
}
