package stream

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/tools"
)

// visionOSTube is a YouTube that refuses the audio of the streams the
// visionOS client is given, while refuses says so, and serves the full
// run's: yt-dlp's quick run, which asks as that client, finds the first
// kind, its full run the other. It counts the runs of each.
type visionOSTube struct {
	refuses atomic.Bool
	data    []byte
	srv     *httptest.Server

	mu   sync.Mutex
	runs []Route
}

func newVisionOSTube(t *testing.T) *visionOSTube {
	t.Helper()
	v := &visionOSTube{data: bytes.Repeat([]byte("audio"), 200)}
	v.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("client") == "visionos" && v.refuses.Load() {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(v.data))
	}))
	t.Cleanup(v.srv.Close)
	return v
}

// resolver is a resolver whose yt-dlp runs find v's streams, by its
// quick run's arguments or its full run's.
func (v *visionOSTube) resolver() *Resolver {
	r := NewResolver(nil, "")
	r.Run = func(_ context.Context, args ...string) ([]byte, error) {
		client, route := "default", RouteFull
		if slices.Contains(args, quickArgs) {
			client, route = "visionos", RouteQuick
		}
		v.mu.Lock()
		v.runs = append(v.runs, route)
		v.mu.Unlock()
		return fmt.Appendf(nil, `{"url": "%s/a?client=%s&expire=%d", "ext": "webm", "acodec": "opus", "filesize": %d}`,
			v.srv.URL, client, time.Now().Add(6*time.Hour).Unix(), len(v.data)), nil
	}
	return r
}

// took returns the runs since the last it returned.
func (v *visionOSTube) took() []Route {
	v.mu.Lock()
	defer v.mu.Unlock()
	runs := v.runs
	v.runs = nil
	return runs
}

// play asks p for the audio of videoID, as the engine does.
func play(t *testing.T, p http.Handler, videoID string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest("GET", "/yt/"+videoID, nil)
	req.Header.Set("Range", "bytes=0-99")
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)
	return rec
}

// TestRefusedVisionOSFoundByTheFullRun plays a video whose stream the
// quick run found, which YouTube refuses: found again the same way, as a
// new URL often plays, then, refused again, by the full run, which YouTube
// serves, as the player asks again (#1520). Once two videos' were refused,
// another's is found by the full run first, and a video refused the full
// run's stream is found by the quick run first again.
func TestRefusedVisionOSFoundByTheFullRun(t *testing.T) {
	v := newVisionOSTube(t)
	p := NewProxy(v.resolver())
	if rec := play(t, p, testID); rec.Code != http.StatusPartialContent {
		t.Fatalf("served: %d", rec.Code)
	}
	if got := v.took(); !slices.Equal(got, []Route{RouteQuick}) {
		t.Fatalf("runs %q, want the quick run alone", got)
	}
	v.refuses.Store(true)
	p.Resolver.Forget(testID) // as the URL expired
	if rec := play(t, p, testID); rec.Code == http.StatusPartialContent {
		t.Fatal("a refused stream served")
	}
	if got := v.took(); !slices.Equal(got, []Route{RouteQuick, RouteQuick}) {
		t.Errorf("runs %q, want the quick run, refused, then a new URL of it", got)
	}
	if rec := play(t, p, testID); rec.Code != http.StatusPartialContent || !bytes.Equal(rec.Body.Bytes(), v.data[:100]) {
		t.Fatalf("asked again: %d %q", rec.Code, rec.Body.String())
	}
	if got := v.took(); !slices.Equal(got, []Route{RouteFull}) {
		t.Errorf("runs %q, want the full run first", got)
	}
	// A second video refused once: the visionOS ways are passed for every
	// video, its new URL coming of the full run at once.
	if rec := play(t, p, songID); rec.Code != http.StatusPartialContent {
		t.Fatalf("a second video: %d", rec.Code)
	}
	if got := v.took(); !slices.Equal(got, []Route{RouteQuick, RouteFull}) {
		t.Errorf("runs %q, want the quick run, refused, then the full run", got)
	}
	const third = "dQw4w9WgXcQ"
	if rec := play(t, p, third); rec.Code != http.StatusPartialContent {
		t.Errorf("a third video: %d", rec.Code)
	}
	if got := v.took(); !slices.Equal(got, []Route{RouteFull}) {
		t.Errorf("runs %q, want the full run first", got)
	}
	// The full run's stream refused, its video is found the visionOS ways
	// first again.
	p.Resolver.Refused(third, RouteFull)
	if p.Resolver.passesVisionOS(third) {
		t.Error("a video refused the full run's stream passes the visionOS ways")
	}
}

// TestRefusalsPassAWhile has one refusal of a video's visionOS stream
// leave the order as it is, as a new URL often plays, two pass those ways
// for that video, and refusals of two videos for every video, for
// refusalPass.
func TestRefusalsPassAWhile(t *testing.T) {
	r := NewResolver(nil, "")
	r.Refused(testID, RouteAccount) // the account's have their own marks
	r.Refused(testID+".en", RoutePlayerAPI)
	if r.passesVisionOS(testID) {
		t.Error("one refusal passes the visionOS ways")
	}
	r.Refused(testID, RouteQuick)
	if !r.passesVisionOS(testID) || r.passesVisionOS(songID) {
		t.Errorf("two refusals: passes %v, another video %v; want true, false", r.passesVisionOS(testID), r.passesVisionOS(songID))
	}
	r.Refused(songID, RouteQuick)
	if !r.passesVisionOS("dQw4w9WgXcQ") {
		t.Error("two videos refused: a third doesn't pass the visionOS ways")
	}
	r.mu.Lock()
	for id, w := range r.refusedWays {
		w.at = time.Now().Add(-refusalPass)
		r.refusedWays[id] = w
	}
	r.mu.Unlock()
	if r.passesVisionOS(testID) || r.passesVisionOS("dQw4w9WgXcQ") {
		t.Error("refusals older than refusalPass still pass")
	}
	r.mu.Lock()
	kept := len(r.refusedWays)
	r.mu.Unlock()
	if kept != 0 {
		t.Errorf("%d refusals kept past refusalPass", kept)
	}
	// A refusal past refusalPass counts anew.
	r.Refused(testID, RouteQuick)
	if r.passesVisionOS(testID) {
		t.Error("a refusal after a while counts with the old")
	}
}

// TestRefusalWords says a refusal of YouTube's audio for a while, and
// asks to update yt-dlp only while it is outdated (#1520): the log and
// the windows' reason tell which.
func TestRefusalWords(t *testing.T) {
	refused := urlRefused(http.StatusForbidden)
	if Reason(refused) != ReasonRefused || Reason(oldYTDLP{refused}) != ReasonRefusedOld {
		t.Errorf("reasons %q and %q", Reason(refused), Reason(oldYTDLP{refused}))
	}
	if got := plainFailure(refused); strings.Contains(got, "yt-dlp") || !strings.Contains(got, "try again in a while") {
		t.Errorf("with the newest yt-dlp: %q", got)
	}
	if got := plainFailure(oldYTDLP{refused}); !strings.Contains(got, "updating yt-dlp") {
		t.Errorf("with an older yt-dlp: %q", got)
	}
	if got := refused.Error(); !strings.Contains(got, "HTTP 403") {
		t.Errorf("the log says %q", got)
	}
	// Without a yt-dlp to ask, the refusal stays as it is.
	if err := NewProxy(NewResolver(nil, "")).asOld(refused); err != error(refused) {
		t.Errorf("asOld = %v", err)
	}
}

// passing is a resolver whose visionOS ways are passed for testID, as
// YouTube refused two streams they found of it, and whose yt-dlp runs
// answer as full and quick say, keeping the order they ran in.
func passing(t *testing.T, full, quick func(ctx context.Context) ([]byte, error)) (*Resolver, func() []Route) {
	t.Helper()
	r := NewResolver(nil, "")
	var mu sync.Mutex
	var runs []Route
	r.Run = func(ctx context.Context, args ...string) ([]byte, error) {
		route, answer := RouteFull, full
		if slices.Contains(args, quickArgs) {
			route, answer = RouteQuick, quick
		}
		mu.Lock()
		runs = append(runs, route)
		mu.Unlock()
		return answer(ctx)
	}
	r.Refused(testID, RouteQuick)
	r.Refused(testID, RoutePlayerAPI)
	return r, func() []Route {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(runs)
	}
}

// stream is a yt-dlp answer of a stream at u.
func stream(u string) func(context.Context) ([]byte, error) {
	return func(context.Context) ([]byte, error) {
		return fmt.Appendf(nil, `{"url": "%s?expire=%d", "ext": "webm", "acodec": "opus", "filesize": 1000}`, u, time.Now().Add(6*time.Hour).Unix()), nil
	}
}

// TestFullRunFirstFindsNoneThenVisionOS has the visionOS ways look once
// the full run that looked first found no stream, without running the
// full run again.
func TestFullRunFirstFindsNoneThenVisionOS(t *testing.T) {
	r, runs := passing(t, func(context.Context) ([]byte, error) { return nil, errors.New("ERROR: no formats") }, stream("https://example.com/quick"))
	s, err := r.Resolve(context.Background(), testID)
	if err != nil || s.Route != RouteQuick {
		t.Fatalf("Resolve = %+v, %v", s, err)
	}
	if got := runs(); !slices.Equal(got, []Route{RouteFull, RouteQuick}) {
		t.Errorf("runs %q, want the full run, then the quick run alone", got)
	}
}

// TestFullRunFirstTakesItsTime bounds the full run that looks first, as
// a network where yt-dlp stalls would leave the visionOS ways no time:
// they look once it ran fullFirstTimeout.
func TestFullRunFirstTakesItsTime(t *testing.T) {
	was := fullFirstTimeout
	fullFirstTimeout = 50 * time.Millisecond
	t.Cleanup(func() { fullFirstTimeout = was })
	r, runs := passing(t, func(ctx context.Context) ([]byte, error) { <-ctx.Done(); return nil, ctx.Err() }, stream("https://example.com/quick"))
	start := time.Now()
	s, err := r.Resolve(context.Background(), testID)
	if err != nil || s.Route != RouteQuick || time.Since(start) > 5*time.Second {
		t.Fatalf("Resolve = %+v, %v, in %s", s, err, time.Since(start))
	}
	if got := runs(); !slices.Equal(got, []Route{RouteFull, RouteQuick}) {
		t.Errorf("runs %q", got)
	}
}

// TestPassedVisionOSAsksNoPlayerAPI has a video whose visionOS streams
// YouTube refused twice found by the full run alone: the player API, which
// asks as that app too, isn't asked first.
func TestPassedVisionOSAsksNoPlayerAPI(t *testing.T) {
	f := newFakeTube(t)
	r, runs := passing(t, stream("https://example.com/full"), stream("https://example.com/quick"))
	r.Direct = f.direct()
	s, err := r.Resolve(context.Background(), testID)
	if err != nil || s.Route != RouteFull {
		t.Fatalf("Resolve = %+v, %v", s, err)
	}
	if n := len(f.players()); n != 0 {
		t.Errorf("the player API was asked %d times", n)
	}
	if got := runs(); !slices.Equal(got, []Route{RouteFull}) {
		t.Errorf("runs %q, want the full run alone", got)
	}
}

// TestPassNeedsAJavaScriptRuntime keeps the visionOS ways first where
// yt-dlp has no JavaScript runtime: its full run then asks as the visionOS
// app too, and would find a stream of the kind YouTube refused.
func TestPassNeedsAJavaScriptRuntime(t *testing.T) {
	dir := t.TempDir()
	ytdlp := filepath.Join(dir, "yt-dlp")
	if err := os.WriteFile(ytdlp, []byte("yt-dlp"), 0o755); err != nil {
		t.Fatal(err)
	}
	m := tools.New(t.TempDir())
	m.Configure(ytdlp, "none") // a runtime of a name yt-dlp knows none of
	r, runs := passing(t, stream("https://example.com/full"), stream("https://example.com/quick"))
	r.Tools = m
	s, err := r.Resolve(context.Background(), testID)
	if err != nil || s.Route != RouteQuick {
		t.Fatalf("Resolve = %+v, %v", s, err)
	}
	if got := runs(); !slices.Equal(got, []Route{RouteQuick}) {
		t.Errorf("runs %q, want the quick run first", got)
	}
}
