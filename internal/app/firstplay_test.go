package app

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/player"
)

// TestTrackStartsSignedOutWhileTheAccountsIsFound starts a track found as
// the account with the stream found signed out, from a path of its own,
// in stereo, while yt-dlp finds the account's (#955), as Track info tells.
// A track found ahead waits for the account's, and so does the next play
// of the track, which takes it.
func TestTrackStartsSignedOutWhileTheAccountsIsFound(t *testing.T) {
	a := newQuietApp(t, nil)
	a.resolver.Direct = nil
	// Without tools the resolver asks as the account, as it does in its tests.
	a.resolver.Tools = nil
	a.resolver.Session = func() []*http.Cookie {
		return []*http.Cookie{{Name: "LOGIN_INFO", Value: "made-up-login"}, {Name: "SAPISID", Value: "made-up-sapisid"}}
	}
	a.resolver.SetAsAccount(true)
	ch := make(chan struct{})
	var once sync.Once
	release := func() { once.Do(func() { close(ch) }) }
	t.Cleanup(release)
	a.resolver.Run = func(ctx context.Context, args ...string) ([]byte, error) {
		route, abr := "signed-out", 130
		if slices.Contains(args, "--cookies") {
			select {
			case <-ch:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			route, abr = "account", 256
		}
		return fmt.Appendf(nil, `{"url": "https://example.com/%s?expire=%d", "ext": "webm", "acodec": "opus", "abr": %d, "duration": 200}`,
			route, time.Now().Add(6*time.Hour).Unix(), abr), nil
	}
	p := &Player{a}
	ctx := context.Background()
	tr := ytTrack("ddddddddddd")

	src, err := p.PrepareStream(player.PlayingNow(ctx), tr)
	if err != nil || src.URL != signedOutURL("ddddddddddd") || src.SurroundURL != "" {
		t.Fatalf("played now: %+v, %v", src, err)
	}
	now := playerSource(src)
	if st := infoOf(t, a, tr, &now).Stream; st == nil || st.AsAccount || st.Bitrate != 130 {
		t.Errorf("Track info of the play: %+v", st)
	}

	release()
	ahead, err := p.PrepareStream(ctx, tr)
	if err != nil || ahead.URL != streamURL("ddddddddddd") {
		t.Errorf("found ahead: %+v, %v", ahead, err)
	}
	if s, ok := a.resolver.Known("ddddddddddd"); !ok || !s.AsAccount {
		t.Errorf("the account's: %+v, %v", s, ok)
	}
	next, err := p.PrepareStream(player.PlayingNow(ctx), tr)
	if err != nil || next.URL != streamURL("ddddddddddd") {
		t.Errorf("played again: %+v, %v", next, err)
	}
	// The play that started signed out still tells of its own stream.
	if st := infoOf(t, a, tr, &now).Stream; st == nil || st.AsAccount {
		t.Errorf("Track info of the play, after the account's came: %+v", st)
	}
}
