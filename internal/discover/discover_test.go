package discover

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/mbgate"
	"github.com/fzn0x/mixmusic/internal/musicbrainz"
)

// fake is both services, and a clock that moves only as the client waits.
type fake struct {
	t      *testing.T
	mu     sync.Mutex
	clock  time.Time
	waits  []time.Duration
	hits   []string
	agents map[string]bool
	status map[string]int    // by path prefix
	header map[string]string // headers of a status answer
	cookie bool
	extra  bool
}

const (
	seedA = "11111111-1111-1111-1111-111111111111"
	seedB = "22222222-2222-2222-2222-222222222222"
	simA1 = "aaaaaaaa-0000-0000-0000-00000000000a"
	simA2 = "aaaaaaaa-0000-0000-0000-00000000000b"
	simB1 = "bbbbbbbb-0000-0000-0000-00000000000a"
	rec1  = "10000000-0000-0000-0000-000000000001"
	rec2  = "10000000-0000-0000-0000-000000000002"
	rec3  = "10000000-0000-0000-0000-000000000003"
	rec4  = "10000000-0000-0000-0000-000000000004"
)

func newFake(t *testing.T) (*fake, *Client) {
	f := &fake{t: t, clock: time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC), agents: map[string]bool{},
		status: map[string]int{}, header: map[string]string{}}
	srv := httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(srv.Close)
	c := New("MixMusic/0.5.14 (https://github.com/fzn0x/mixmusic)")
	c.HTTP = srv.Client()
	c.MusicBrainz = srv.URL + "/mb/"
	c.ListenBrainz = srv.URL + "/lb/"
	c.now = func() time.Time { f.mu.Lock(); defer f.mu.Unlock(); return f.clock }
	wait := func(_ context.Context, d time.Duration) error {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.waits = append(f.waits, d)
		f.clock = f.clock.Add(d)
		return nil
	}
	c.mb = &mbgate.Gate{Now: c.now, Wait: wait}
	c.lb = &mbgate.Gate{Now: c.now, Wait: wait}
	return f, c
}

func (f *fake) advance(d time.Duration) { f.mu.Lock(); f.clock = f.clock.Add(d); f.mu.Unlock() }

func (f *fake) count(prefix string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, h := range f.hits {
		if strings.HasPrefix(h, prefix) {
			n++
		}
	}
	return n
}

func (f *fake) countPath(path string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, h := range f.hits {
		if h == path {
			n++
		}
	}
	return n
}

func (f *fake) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.hits = append(f.hits, r.URL.Path)
	f.agents[r.Header.Get("User-Agent")] = true
	if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" || r.Header.Get("Referer") != "" {
		f.cookie = true
	}
	for p, st := range f.status {
		if strings.HasPrefix(r.URL.Path, p) {
			for k, v := range f.header {
				w.Header().Set(k, v)
			}
			f.mu.Unlock()
			w.WriteHeader(st)
			return
		}
	}
	f.mu.Unlock()
	q := r.URL.Query()
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.URL.Path == "/mb/artist":
		name := strings.Trim(strings.TrimPrefix(q.Get("query"), "artist:"), `"`)
		switch name {
		case "Alpha":
			w.Write([]byte(`{"artists":[{"id":"` + seedA + `","name":"Alpha","score":"100"},{"id":"x","name":"Alpha Band","score":100}]}`))
		case "Beta":
			w.Write([]byte(`{"artists":[{"id":"` + seedB + `","name":"beta","score":96}]}`))
		case "Twins":
			w.Write([]byte(`{"artists":[{"id":"t1","name":"Twins","score":100},{"id":"t2","name":"Twins","score":100}]}`))
		case "Weak":
			w.Write([]byte(`{"artists":[{"id":"w","name":"Weak","score":90}]}`))
		default:
			w.Write([]byte(`{"artists":[]}`))
		}
	case strings.HasPrefix(r.URL.Path, "/mb/artist/"):
		w.Write([]byte(`{"genres":[{"name":"post-punk","count":3},{"name":"shoegaze","count":5},{"name":"indie","count":1}]}`))
	case strings.HasPrefix(r.URL.Path, "/lb/lb-radio/artist/"):
		seed := strings.TrimPrefix(r.URL.Path, "/lb/lb-radio/artist/")
		switch seed {
		case seedA:
			w.Write([]byte(`{"` + seedA + `":[{"recording_mbid":"seed-own"}],"` + simA1 + `":[{"recording_mbid":"` + rec1 + `"},{"recording_mbid":"` + rec2 + `"},{"recording_mbid":"extra"}],"` + simA2 + `":[{"recording_mbid":"` + rec3 + `"}]}`))
		case seedB:
			w.Write([]byte(`{"` + seedB + `":[],"` + simB1 + `":[{"recording_mbid":"` + rec4 + `"}]}`))
		default:
			w.Write([]byte(`{}`))
		}
	case r.URL.Path == "/lb/lb-radio/tags":
		w.Write([]byte(`[{"recording_mbid":"` + rec1 + `","percent":100},{"recording_mbid":"` + rec2 + `"}]`))
	case strings.HasPrefix(r.URL.Path, "/mb/recording/"):
		id := strings.TrimPrefix(r.URL.Path, "/mb/recording/")
		w.Write([]byte(`{"title":"Song ` + id[len(id)-1:] + `","length":201000,"artist-credit":[{"name":"Singer","joinphrase":" & ","artist":{"name":"Singer"}},{"name":"","artist":{"name":"Guest"}}]}`))
	default:
		f.t.Errorf("unexpected request %s", r.URL)
		http.NotFound(w, r)
	}
}

func TestFindArtist(t *testing.T) {
	_, c := newFake(t)
	ctx := context.Background()
	for name, want := range map[string]string{"Alpha": seedA, "Beta": seedB, "Twins": "", "Weak": "", "Nobody": "", "": ""} {
		got, err := c.FindArtist(ctx, name)
		if err != nil || got != want {
			t.Errorf("FindArtist(%q) = %q, %v; want %q", name, got, err, want)
		}
	}
}

func TestPassSendsOnlyWhatItShould(t *testing.T) {
	f, c := newFake(t)
	got, err := c.Find(context.Background(), []string{"Alpha", "Beta", "Third"})
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, r := range got {
		ids = append(ids, r.MBID)
		if r.Title == "" || r.LengthMs != 201000 || !slices.Equal(r.Artists, []string{"Singer", "Guest"}) {
			t.Errorf("recording %+v", r)
		}
	}
	// Alpha gave 2 each of 2 similar artists, Beta one: the extra third
	// recording of an artist is left out, and "Third" is never searched.
	if want := []string{rec1, rec4, rec2, rec3}; !slices.Equal(ids, want) {
		t.Errorf("recordings %v, want %v", ids, want)
	}
	if n := f.countPath("/mb/artist"); n != 2 {
		t.Errorf("%d artist requests, want 2", n)
	}
	if want := map[string]bool{"MixMusic/0.5.14 (https://github.com/fzn0x/mixmusic)": true}; len(f.agents) != 1 || !f.agents["MixMusic/0.5.14 (https://github.com/fzn0x/mixmusic)"] {
		t.Errorf("User-Agents %v, want %v", f.agents, want)
	}
	if f.cookie {
		t.Error("a request carried a cookie, token or referer")
	}
}

func TestPassAsksTagsOnlyWithoutRecordings(t *testing.T) {
	f, c := newFake(t)
	got, err := c.Find(context.Background(), []string{"Beta"})
	if err != nil || len(got) != 1 {
		t.Fatalf("got %v, %v", got, err)
	}
	// Beta's radio held one recording, so tags are not asked.
	if f.count("/lb/lb-radio/tags") != 0 {
		t.Error("tags asked while the artist radio gave recordings")
	}
	f2, c2 := newFake(t)
	got, err = c2.Find(context.Background(), []string{"Nobody"})
	if err != nil || len(got) != 0 || f2.count("/lb/") != 0 {
		t.Errorf("an artist that isn't found: got %v, %v, %d LB requests", got, err, f2.count("/lb/"))
	}
}

func TestTagsFallbackQuery(t *testing.T) {
	var query string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/mb/artist":
			w.Write([]byte(`{"artists":[{"id":"` + seedA + `","name":"Alpha","score":100}]}`))
		case strings.HasPrefix(r.URL.Path, "/mb/artist/"):
			w.Write([]byte(`{"genres":[{"name":"post-punk","count":3},{"name":"shoegaze","count":5},{"name":"indie","count":1}]}`))
		case strings.HasPrefix(r.URL.Path, "/lb/lb-radio/artist/"):
			w.Write([]byte(`{"` + seedA + `":[]}`))
		case r.URL.Path == "/lb/lb-radio/tags":
			query = r.URL.RawQuery
			w.Write([]byte(`[{"recording_mbid":"` + rec1 + `"}]`))
		default:
			w.Write([]byte(`{"title":"Song","length":1000,"artist-credit":[{"name":"X","artist":{"name":"X"}}]}`))
		}
	}))
	defer srv.Close()
	c := New("MixMusic/0 (https://example.test)")
	c.HTTP, c.MusicBrainz, c.ListenBrainz = srv.Client(), srv.URL+"/mb/", srv.URL+"/lb/"
	c.mb = &mbgate.Gate{Wait: func(context.Context, time.Duration) error { return nil }}
	c.lb = &mbgate.Gate{Wait: func(context.Context, time.Duration) error { return nil }}
	got, err := c.Find(context.Background(), []string{"Alpha"})
	if err != nil || len(got) != 1 {
		t.Fatalf("got %v, %v", got, err)
	}
	for _, want := range []string{"tag=shoegaze", "tag=post-punk", "operator=OR", "count=4"} {
		if !strings.Contains(query, want) {
			t.Errorf("tags query %q lacks %q", query, want)
		}
	}
	if strings.Contains(query, "indie") {
		t.Errorf("tags query %q holds a third genre", query)
	}
}

func TestOneRequestASecondToEachService(t *testing.T) {
	if mbgate.Every != time.Second {
		t.Fatalf("every = %v, MusicBrainz asks for one request a second", mbgate.Every)
	}
	f, c := newFake(t)
	if _, err := c.Find(context.Background(), []string{"Alpha", "Beta"}); err != nil {
		t.Fatal(err)
	}
	// Every request waited its turn: the gaps between a service's
	// requests, which the fake clock only moves by waiting, are a second
	// at least. MusicBrainz was asked 2 searches and 4 lookups: 6 requests
	// need 5 waits of a second.
	var total time.Duration
	for _, w := range f.waits {
		total += w
	}
	if total < 5*time.Second {
		t.Errorf("the pass waited %v for its %d MusicBrainz requests, want 5s at least", total, f.count("/mb/"))
	}
	// A request that comes after a quiet while doesn't wait.
	f.advance(time.Hour)
	f.mu.Lock()
	f.waits = nil
	f.mu.Unlock()
	if _, err := c.FindArtist(context.Background(), "Nobody"); err != nil {
		t.Fatal(err)
	}
	if len(f.waits) != 1 || f.waits[0] != 0 {
		t.Errorf("waits after a quiet hour %v, want one of 0", f.waits)
	}
}

func TestAnswersAreKept(t *testing.T) {
	f, c := newFake(t)
	ctx := context.Background()
	for range 3 {
		if _, err := c.Find(ctx, []string{"Alpha"}); err != nil {
			t.Fatal(err)
		}
	}
	n := len(f.hits)
	if n != 1+1+3 { // the search, the radio, 3 recordings
		t.Errorf("%d requests for 3 passes, want 5 of the first alone", n)
	}
	f.advance(25 * time.Hour)
	if _, err := c.Find(ctx, []string{"Alpha"}); err != nil {
		t.Fatal(err)
	}
	if len(f.hits) != 2*n {
		t.Errorf("%d requests after a day, want %d", len(f.hits), 2*n)
	}
}

func TestEmptyAnswersAndFailuresAreKeptShorter(t *testing.T) {
	f, c := newFake(t)
	ctx := context.Background()
	for range 2 {
		c.FindArtist(ctx, "Nobody")
	}
	if n := f.countPath("/mb/artist"); n != 1 {
		t.Fatalf("%d searches for an empty answer asked twice, want 1", n)
	}
	f.advance(9 * time.Minute)
	c.FindArtist(ctx, "Nobody")
	if n := f.countPath("/mb/artist"); n != 1 {
		t.Errorf("%d searches after 9 minutes, want the answer still kept", n)
	}
	f.advance(2 * time.Minute)
	c.FindArtist(ctx, "Nobody")
	if n := f.countPath("/mb/artist"); n != 2 {
		t.Errorf("%d searches after 11 minutes, want an empty answer asked again", n)
	}

	f.status["/mb/recording/"] = http.StatusInternalServerError
	for range 2 {
		if _, _, err := c.Recording(ctx, rec1); err == nil {
			t.Fatal("a failure was not returned")
		}
	}
	if n := f.count("/mb/recording/"); n != 1 {
		t.Fatalf("%d requests for a failure asked twice, want 1", n)
	}
	f.advance(61 * time.Second)
	c.Recording(ctx, rec1)
	if n := f.count("/mb/recording/"); n != 2 {
		t.Errorf("%d requests a minute after a failure, want it asked again", n)
	}
}

func TestBacksOffOn429And503(t *testing.T) {
	for _, st := range []int{http.StatusTooManyRequests, http.StatusServiceUnavailable} {
		f, c := newFake(t)
		ctx := context.Background()
		f.status["/mb/"] = st
		f.header["Retry-After"] = "120"
		if _, err := c.FindArtist(ctx, "Alpha"); !errors.Is(err, ErrBusy) {
			t.Fatalf("HTTP %d: err = %v, want ErrBusy", st, err)
		}
		// Nothing is asked of MusicBrainz for the 2 minutes it named, and
		// ListenBrainz, a service of its own, is not held back by it.
		delete(f.status, "/mb/")
		f.advance(time.Minute)
		if _, err := c.FindArtist(ctx, "Alpha"); !errors.Is(err, ErrBusy) {
			t.Errorf("HTTP %d: asked again within the wait: %v", st, err)
		}
		if n := f.count("/mb/"); n != 1 {
			t.Errorf("HTTP %d: %d requests during the wait, want 1", st, n)
		}
		if _, err := c.SimilarRecordings(ctx, seedA); err != nil {
			t.Errorf("HTTP %d: ListenBrainz held back by MusicBrainz: %v", st, err)
		}
		f.advance(61 * time.Second)
		if id, err := c.FindArtist(ctx, "Alpha"); err != nil || id != seedA {
			t.Errorf("HTTP %d: after the wait: %q, %v", st, id, err)
		}
	}
}

func TestBackoffDoubles(t *testing.T) {
	f, c := newFake(t)
	ctx := context.Background()
	f.status["/lb/"] = http.StatusTooManyRequests
	c.SimilarRecordings(ctx, seedA)
	f.advance(61 * time.Second) // the first wait is a minute
	c.SimilarRecordings(ctx, seedB)
	f.advance(61 * time.Second) // the second is two
	if _, err := c.SimilarRecordings(ctx, simA1); !errors.Is(err, ErrBusy) {
		t.Errorf("err = %v, want the doubled wait still on", err)
	}
	if n := f.count("/lb/"); n != 2 {
		t.Errorf("%d requests, want 2", n)
	}
}

func TestPassStopsWhenBusy(t *testing.T) {
	f, c := newFake(t)
	f.status["/lb/"] = http.StatusTooManyRequests
	if _, err := c.Find(context.Background(), []string{"Alpha", "Beta"}); !errors.Is(err, ErrBusy) {
		t.Fatalf("err = %v, want ErrBusy", err)
	}
	if n := f.count("/lb/"); n != 1 {
		t.Errorf("%d ListenBrainz requests, want the pass to stop at the first", n)
	}
}

func TestAWebPageIsNotAnAnswer(t *testing.T) {
	_, c := newFake(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte("<html>Verifying your browser</html>"))
	}))
	defer srv.Close()
	c.HTTP, c.ListenBrainz = srv.Client(), srv.URL+"/lb/"
	if _, err := c.SimilarRecordings(context.Background(), seedA); !errors.Is(err, ErrBadAnswer) {
		t.Errorf("err = %v, want ErrBadAnswer", err)
	}
}

func TestAnswerLimit(t *testing.T) {
	old := maxAnswer
	maxAnswer = 100
	defer func() { maxAnswer = old }()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"title":"` + strings.Repeat("a", 500) + `"}`))
	}))
	defer srv.Close()
	_, c := newFake(t)
	c.HTTP, c.MusicBrainz = srv.Client(), srv.URL+"/mb/"
	if _, _, err := c.Recording(context.Background(), rec1); !errors.Is(err, ErrBadAnswer) {
		t.Errorf("err = %v, want ErrBadAnswer for an answer over the limit", err)
	}
}

func TestRequestTimeout(t *testing.T) {
	old := timeout
	timeout = 50 * time.Millisecond
	defer func() { timeout = old }()
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-release }))
	defer srv.Close()
	defer close(release)
	_, c := newFake(t)
	c.HTTP, c.MusicBrainz = srv.Client(), srv.URL+"/mb/"
	start := time.Now()
	if _, err := c.FindArtist(context.Background(), "Alpha"); err == nil {
		t.Error("a request that never answers returned no error")
	}
	if time.Since(start) > 2*time.Second {
		t.Errorf("a request took %v, want it cut at the timeout", time.Since(start))
	}
}

func TestLimitsAreTheDecidedOnes(t *testing.T) {
	if timeout != 8*time.Second || passTimeout != 18*time.Second || maxAnswer != 1<<20 {
		t.Errorf("timeout %v, pass %v, answer %d", timeout, passTimeout, maxAnswer)
	}
	if foundFor != 24*time.Hour || emptyFor != 10*time.Minute || failedFor != time.Minute {
		t.Errorf("kept %v, %v, %v", foundFor, emptyFor, failedFor)
	}
	if minScore != 95 || maxArtists != 2 || similarArtists != 2 || perArtist != 2 || maxGenres != 2 {
		t.Error("the choices of the issue changed")
	}
}

// TestSharedWithGenres has this client and the stats' genre client
// (internal/musicbrainz), which share the gate of musicbrainz.org, make
// together no more than one request a second, and a 503 to one hold back
// the other.
func TestSharedWithGenres(t *testing.T) {
	f, c := newFake(t)
	if New("x").mb != mbgate.MusicBrainz {
		t.Fatal("a new client doesn't use the gate shared for musicbrainz.org")
	}
	var seen []time.Time
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		seen = append(seen, f.clock)
		busy := r.URL.Path == "/mb2/artist/busy"
		f.mu.Unlock()
		if busy {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte(`{"artists":[],"genres":[]}`))
	}))
	defer srv.Close()
	gate := c.mb // the fake's own, with its clock; both clients take it
	mb := &musicbrainz.Client{HTTP: srv.Client(), BaseURL: srv.URL + "/mb2/", UserAgent: c.UserAgent, Gate: gate}
	c.HTTP, c.MusicBrainz = srv.Client(), srv.URL+"/mb2/"
	ctx := context.Background()
	for i := range 4 {
		if _, err := c.FindArtist(ctx, "Nobody "+strconv.Itoa(i)); err != nil {
			t.Fatal(err)
		}
		if _, err := mb.ArtistGenres(ctx, "mbid"+strconv.Itoa(i)); err != nil {
			t.Fatal(err)
		}
	}
	if len(seen) != 8 {
		t.Fatalf("%d requests, want 8", len(seen))
	}
	for i := 1; i < len(seen); i++ {
		if d := seen[i].Sub(seen[i-1]); d < time.Second {
			t.Errorf("requests %d and %d came %v apart across both clients", i-1, i, d)
		}
	}
	// One 503 holds back both.
	if _, err := mb.ArtistGenres(ctx, "busy"); !errors.Is(err, musicbrainz.ErrBusy) {
		t.Fatalf("err = %v", err)
	}
	n := len(seen)
	if _, err := c.FindArtist(ctx, "Someone"); !errors.Is(err, ErrBusy) {
		t.Errorf("after the other client's 503: %v, want ErrBusy", err)
	}
	if len(seen) != n {
		t.Error("a request went out while the shared gate held back")
	}
}
