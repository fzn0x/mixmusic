package app

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/stream"
)

// TestTrackStartsSignedOutWhileTheAccountsIsFound starts a track found as
// the account with the stream found signed out, from a path of its own,
// in stereo, while yt-dlp finds the account's (#955), as Track info tells.
// A track found ahead waits for the account's, and so does the next play
// of the track, which takes it.
func TestTrackStartsSignedOutWhileTheAccountsIsFound(t *testing.T) {
	// The streams, which a range of bytes of each answers.
	audio := bytes.Repeat([]byte("signed-out audio "), 4096)
	cdn := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "audio.webm", time.Time{}, bytes.NewReader(audio))
	}))
	t.Cleanup(cdn.Close)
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
		return fmt.Appendf(nil, `{"url": "%s/%s?expire=%d", "ext": "webm", "acodec": "opus", "abr": %d, "duration": 200}`,
			cdn.URL, route, time.Now().Add(6*time.Hour).Unix(), abr), nil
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
	// The engine opens it, as it plays it: it failed, "not the audio of a
	// video" (#1127).
	r, err := a.openNative(ctx, src.URL, func() bool { return false })
	if err != nil {
		t.Fatalf("the engine opens the stream found signed out: %v", err)
	}
	head := make([]byte, 16)
	_, err = io.ReadFull(r, head)
	r.Close()
	if err != nil || string(head) != "signed-out audio" {
		t.Errorf("the engine read %q: %v", head, err)
	}

	release()
	ahead, err := p.PrepareStream(ctx, tr)
	if err != nil || ahead.URL != streamIn("ddddddddddd", stream.QualityBest, "audio/webm") {
		t.Errorf("found ahead: %+v, %v", ahead, err)
	}
	if s, ok := a.resolver.Known("ddddddddddd"); !ok || !s.AsAccount {
		t.Errorf("the account's: %+v, %v", s, ok)
	}
	next, err := p.PrepareStream(player.PlayingNow(ctx), tr)
	if err != nil || next.URL != streamIn("ddddddddddd", stream.QualityBest, "audio/webm") {
		t.Errorf("played again: %+v, %v", next, err)
	}
	// The play that started signed out still tells of its own stream.
	if st := infoOf(t, a, tr, &now).Stream; st == nil || st.AsAccount {
		t.Errorf("Track info of the play, after the account's came: %+v", st)
	}
}
