package stream

import (
	"bytes"
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// slowAccount is a fake yt-dlp whose run as the account answers as
// Premium's once release is called, and whose run signed out answers as
// signedOut does. The test's end releases it.
func slowAccount(t *testing.T, signedOut func(ctx context.Context) ([]byte, error)) (*accountYTDLP, func()) {
	ch := make(chan struct{})
	var once sync.Once
	release := func() { once.Do(func() { close(ch) }) }
	t.Cleanup(release)
	y := &accountYTDLP{
		asAccount: func(ctx context.Context) ([]byte, error) {
			select {
			case <-ch:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			return premiumAnswer(t), nil
		},
		signedOut: signedOut,
	}
	return y, release
}

// TestResolveFirstStartsSignedOut starts a track with the stream the
// signed-out ways find, while yt-dlp finds the account's: the log tells.
// The proxy's play of it keeps that stream (ResolveSignedOut) after the
// account's came, which Resolve gives, as the video's next play does.
func TestResolveFirstStartsSignedOut(t *testing.T) {
	logs := captureLog(t)
	var runs atomic.Int32
	found := fakeYTDLP("https://example.com/audio", &runs)
	y, release := slowAccount(t, func(ctx context.Context) ([]byte, error) { return found(ctx, "--") })
	r := accountResolver(t, y)
	r.Direct = refusedDirect(t)
	ctx := context.Background()

	s, signedOut, err := r.ResolveFirst(ctx, songID)
	if err != nil || !signedOut || s.AsAccount || s.Surround != nil || !strings.HasPrefix(s.URL, "https://example.com/audio") {
		t.Fatalf("first: %+v, signed out %v, %v", s, signedOut, err)
	}
	if !strings.Contains(logs.String(), "mixmusic: "+songID+" starts with its stream found signed out") {
		t.Errorf("log: %s", logs.String())
	}
	if k, ok := r.KnownSignedOut(songID); !ok || k.URL != s.URL {
		t.Errorf("known signed out: %+v, %v", k, ok)
	}

	release()
	account, err := r.Resolve(ctx, songID)
	if err != nil || !account.AsAccount || account.Itag() != 774 {
		t.Fatalf("the account's: %+v, %v", account, err)
	}
	again, err := r.ResolveSignedOut(ctx, songID)
	if err != nil || again.URL != s.URL || again.AsAccount {
		t.Errorf("the play's, after the account's came: %+v, %v", again, err)
	}

	ran := len(y.runs())
	next, signedOut, err := r.ResolveFirst(ctx, songID)
	if err != nil || signedOut || !next.AsAccount || len(y.runs()) != ran {
		t.Errorf("the next play: %+v, signed out %v, %v; %d runs, %d before", next, signedOut, err, len(y.runs()), ran)
	}
}

// TestResolveFirstTakesTheAccountsWhenFirst gives the account's stream when
// yt-dlp finds it before the signed-out ways find theirs.
func TestResolveFirstTakesTheAccountsWhenFirst(t *testing.T) {
	stuck := make(chan struct{})
	t.Cleanup(func() { close(stuck) })
	y := &accountYTDLP{
		asAccount: func(context.Context) ([]byte, error) { return premiumAnswer(t), nil },
		signedOut: func(ctx context.Context) ([]byte, error) {
			select {
			case <-stuck:
			case <-ctx.Done():
			}
			return nil, errors.New("too late")
		},
	}
	r := accountResolver(t, y)
	r.Direct = refusedDirect(t)
	s, signedOut, err := r.ResolveFirst(context.Background(), songID)
	if err != nil || signedOut || !s.AsAccount {
		t.Errorf("%+v, signed out %v, %v", s, signedOut, err)
	}
}

// TestResolveFirstWaitsForTheAccountsAfterAFailure gives the account's
// stream when the signed-out ways found none.
func TestResolveFirstWaitsForTheAccountsAfterAFailure(t *testing.T) {
	failed := make(chan struct{}, 4)
	y, release := slowAccount(t, func(context.Context) ([]byte, error) {
		failed <- struct{}{}
		return nil, failure{"only YouTube Music Premium members can play this track", ErrUnavailable}
	})
	r := accountResolver(t, y)
	r.Direct = refusedDirect(t)
	type result struct {
		s         Stream
		signedOut bool
		err       error
	}
	done := make(chan result, 1)
	go func() {
		s, signedOut, err := r.ResolveFirst(context.Background(), songID)
		done <- result{s, signedOut, err}
	}()
	// The signed-out ways failed first: it waits for the account's.
	<-failed
	time.Sleep(100 * time.Millisecond)
	select {
	case got := <-done:
		t.Fatalf("returned before the account's came: %+v", got)
	default:
	}
	release()
	got := <-done
	if got.err != nil || got.signedOut || !got.s.AsAccount {
		t.Errorf("%+v, signed out %v, %v", got.s, got.signedOut, got.err)
	}
}

// TestResolveFirstWithoutTheAccount is Resolve while streams aren't found
// as the account: nothing else runs, and nothing starts signed out.
func TestResolveFirstWithoutTheAccount(t *testing.T) {
	logs := captureLog(t)
	var runs atomic.Int32
	found := fakeYTDLP("https://example.com/audio", &runs)
	y := &accountYTDLP{
		asAccount: func(context.Context) ([]byte, error) { return premiumAnswer(t), nil },
		signedOut: func(ctx context.Context) ([]byte, error) { return found(ctx, "--") },
	}
	r := accountResolver(t, y)
	r.Direct = refusedDirect(t)
	r.SetAsAccount(false)
	s, signedOut, err := r.ResolveFirst(context.Background(), songID)
	if err != nil || signedOut || s.AsAccount {
		t.Errorf("%+v, signed out %v, %v", s, signedOut, err)
	}
	if n := len(y.runs()); n != 1 {
		t.Errorf("yt-dlp ran %d times", n)
	}
	if _, ok := r.KnownSignedOut(songID); ok || strings.Contains(logs.String(), "starts with its stream found signed out") {
		t.Errorf("started signed out: %s", logs.String())
	}
}

// TestProxyServesTheSignedOutStart serves the stream a track started with
// signed out at SignedOutPath, from YouTube, and caches none of it: the
// video's next play takes the account's.
func TestProxyServesTheSignedOutStart(t *testing.T) {
	var minGen atomic.Int32
	srv, data := upstream(t, 1000, &minGen)
	var runs atomic.Int32
	found := fakeYTDLP(srv.URL+"/a", &runs)
	y, _ := slowAccount(t, func(ctx context.Context) ([]byte, error) { return found(ctx, "--") })
	r := accountResolver(t, y)
	r.Direct = refusedDirect(t)
	p := NewProxy(r)
	p.Cache = NewCache(t.TempDir(), 1<<20)
	if _, signedOut, err := r.ResolveFirst(context.Background(), songID); err != nil || !signedOut {
		t.Fatalf("signed out %v, %v", signedOut, err)
	}
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest("GET", SignedOutPath(songID), nil))
	if rec.Code != 200 || !bytes.Equal(rec.Body.Bytes(), data) {
		t.Errorf("%d, %d bytes", rec.Code, rec.Body.Len())
	}
	if p.Cache.Has(songID) {
		t.Error("the cache keeps the stream found signed out")
	}
	for _, bad := range []string{SignedOutPath(songID) + SurroundSuffix, Path(songID) + SurroundSuffix + SignedOutSuffix} {
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, httptest.NewRequest("GET", bad, nil))
		if rec.Code != 404 {
			t.Errorf("%s: %d", bad, rec.Code)
		}
	}
}
