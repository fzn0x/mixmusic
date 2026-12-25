package main

import (
	"context"
	"errors"
	"image"
	"image/color"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/artwork"
	"github.com/fzn0x/mixmusic/internal/coverwash"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
)

// scriptedArt is a source of images whose addresses fail as scripted, in
// order, then load.
type scriptedArt struct {
	mu    sync.Mutex
	fails map[string][]error
	asked map[string]int
}

func (s *scriptedArt) Image(_ context.Context, rawURL string) (image.Image, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.asked == nil {
		s.asked = map[string]int{}
	}
	s.asked[rawURL]++
	if errs := s.fails[rawURL]; len(errs) > 0 {
		s.fails[rawURL] = errs[1:]
		return nil, errs[0]
	}
	return image.NewRGBA(image.Rect(0, 0, 4, 4)), nil
}

func (s *scriptedArt) count(rawURL string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.asked[rawURL]
}

// testArt is artworks of src on a clock the test moves, without jitter.
// Its updates wait in the channel for the test to run them.
type testArt struct {
	*artworks
	updates chan func()
	at      time.Time
}

func newTestArt(src artSource) *testArt {
	t := &testArt{updates: make(chan func(), 16), at: time.Unix(1_800_000_000, 0)}
	t.artworks = newArtworks(func(fn func()) { t.updates <- fn }, src)
	t.now = func() time.Time { return t.at }
	t.jitter = func(d time.Duration) time.Duration { return d }
	return t
}

// settle runs the updates up to a fetch's: that of an image whose time to
// try again came may be before it.
func (t *testArt) settle(tb testing.TB) {
	tb.Helper()
	loading := func() (n int) {
		for _, e := range t.m {
			if e.loading {
				n++
			}
		}
		return n
	}
	for n := loading(); loading() == n; {
		select {
		case fn := <-t.updates:
			fn()
		case <-time.After(5 * time.Second):
			tb.Fatal("no fetch ended")
		}
	}
}

func (t *testArt) entry(rawURL string) *artEntry {
	return t.m[artKey{url: rawURL, px: bucket(64)}]
}

var errOffline = &artwork.Error{Host: "i.ytimg.com", Temporary: true, Err: errors.New("dial tcp: i/o timeout")}

// TestArtworkTriesAgainSooner tries an image that couldn't load again
// after 2 seconds, then doubling up to 2 minutes: not before, and once.
func TestArtworkTriesAgainSooner(t *testing.T) {
	const u = "https://i.ytimg.com/vi/a/hq.jpg"
	var errs []error
	for range 8 {
		errs = append(errs, errOffline)
	}
	src := &scriptedArt{fails: map[string][]error{u: errs}}
	a := newTestArt(src)
	for _, want := range []time.Duration{2, 4, 8, 16, 32, 64, 120, 120} {
		a.get(u, 64)
		a.get(u, 64) // loading: no second fetch
		a.settle(t)
		e := a.entry(u)
		if got := e.retryAt.Sub(a.at); got != want*time.Second {
			t.Fatalf("after %d failures, it waits %v, not %v", e.fails, got, want*time.Second)
		}
		asked := src.count(u)
		a.at = e.retryAt.Add(-time.Millisecond)
		if a.get(u, 64); src.count(u) != asked || e.loading {
			t.Fatalf("it tried again %v early", time.Millisecond)
		}
		a.at = e.retryAt
	}
	a.get(u, 64)
	a.settle(t)
	if a.get(u, 64) == nil {
		t.Error("the image that loaded at last doesn't show")
	}
}

// TestArtworkWaitsOnMissingImages waits half an hour on an address that
// gives no image.
func TestArtworkWaitsOnMissingImages(t *testing.T) {
	const u = "https://i.ytimg.com/vi/gone/hq.jpg"
	a := newTestArt(&scriptedArt{fails: map[string][]error{u: {&artwork.Error{Host: "i.ytimg.com", Status: 404, Err: errors.New("HTTP 404")}}}})
	a.get(u, 64)
	a.settle(t)
	if got := a.entry(u).retryAt.Sub(a.at); got != artMissingRetry {
		t.Errorf("a missing image waits %v", got)
	}
}

// TestArtworkHonoursRetryAfter waits as long as the host asks.
func TestArtworkHonoursRetryAfter(t *testing.T) {
	const u = "https://i.ytimg.com/vi/busy/hq.jpg"
	busy := &artwork.Error{Host: "i.ytimg.com", Status: 503, Temporary: true, RetryAfter: 7 * time.Second, Err: errors.New("HTTP 503")}
	a := newTestArt(&scriptedArt{fails: map[string][]error{u: {busy}}})
	a.get(u, 64)
	a.settle(t)
	if got := a.entry(u).retryAt.Sub(a.at); got != 7*time.Second {
		t.Errorf("it waits %v", got)
	}
}

// TestArtworkHostLoadsAgain has the images of a host that failed as the
// network did try again at once, when another of the host's loads; not
// another host's, nor a missing one.
func TestArtworkHostLoadsAgain(t *testing.T) {
	const (
		one     = "https://i.ytimg.com/vi/1/hq.jpg"
		two     = "https://i.ytimg.com/vi/2/hq.jpg"
		missing = "https://i.ytimg.com/vi/gone/hq.jpg"
		loads   = "https://i.ytimg.com/vi/3/hq.jpg"
		other   = "https://i.scdn.co/image/ab67"
	)
	src := &scriptedArt{fails: map[string][]error{
		one: {errOffline}, two: {errOffline}, other: {errOffline},
		missing: {&artwork.Error{Host: "i.ytimg.com", Status: 404, Err: errors.New("HTTP 404")}},
	}}
	a := newTestArt(src)
	for _, u := range []string{one, two, other, missing} {
		a.get(u, 64)
		a.settle(t)
	}
	a.get(loads, 64)
	a.settle(t)
	for u, want := range map[string]bool{one: true, two: true, other: false, missing: false} {
		a.get(u, 64)
		if got := a.entry(u).loading; got != want {
			t.Errorf("%s tries again %v", u, got)
		}
	}
	a.settle(t)
	a.settle(t)
	if src.count(one) != 2 || src.count(two) != 2 {
		t.Errorf("asked for %d and %d times", src.count(one), src.count(two))
	}
}

// TestArtworkJitter waits between half of a wait and all of it.
func TestArtworkJitter(t *testing.T) {
	a := newArtworks(func(func()) {}, &scriptedArt{})
	for _, d := range []time.Duration{2 * time.Second, 16 * time.Second, artMaxRetry} {
		for range 1000 {
			if got := a.jitter(d); got < d/2 || got > d {
				t.Fatalf("jitter(%v) = %v", d, got)
			}
		}
	}
}

// TestArtColorWait has the accent ask again for the colour of artwork that
// couldn't load as soon as a cover would: a while after, as long as the
// host asks, and half an hour after for an address that gives no image.
func TestArtColorWait(t *testing.T) {
	for _, c := range []struct {
		err  error
		want time.Duration
	}{
		{context.DeadlineExceeded, artColorRetry},
		{errOffline, artColorRetry},
		{&artwork.Error{Host: "i.ytimg.com", Status: 503, Temporary: true, RetryAfter: time.Minute, Err: errors.New("HTTP 503")}, time.Minute},
		{&artwork.Error{Host: "i.ytimg.com", Status: 404, Err: errors.New("HTTP 404")}, artMissingRetry},
	} {
		if got := artColorWait(c.err); got != c.want {
			t.Errorf("after %v, the accent waits %v, not %v", c.err, got, c.want)
		}
	}
}

func TestBucket(t *testing.T) {
	for px, want := range map[int]int{1: 64, 64: 64, 65: 96, 120: 128, 600: 768, 2000: 1024} {
		if got := bucket(px); got != want {
			t.Errorf("bucket(%d) = %d, not %d", px, got, want)
		}
	}
}

func TestScaleDown(t *testing.T) {
	for _, c := range []struct{ w, h, px, ww, wh int }{
		{100, 50, 64, 64, 32},
		{50, 100, 64, 32, 64},
		{40, 30, 64, 40, 30}, // small enough
		{1000, 1, 64, 64, 1},
	} {
		got := scaleDown(image.NewRGBA(image.Rect(0, 0, c.w, c.h)), c.px).Bounds()
		if got.Dx() != c.ww || got.Dy() != c.wh {
			t.Errorf("%dx%d at %d: %dx%d", c.w, c.h, c.px, got.Dx(), got.Dy())
		}
	}
}

// largeArt is a source whose every image takes 4 MB.
type largeArt struct{ scriptedArt }

func (s *largeArt) Image(ctx context.Context, rawURL string) (image.Image, error) {
	if _, err := s.scriptedArt.Image(ctx, rawURL); err != nil {
		return nil, err
	}
	return image.NewRGBA(image.Rect(0, 0, 1024, 1024)), nil
}

// TestArtworkBudget keeps no more images than the budget, and gives those
// that show past it, held by their elements, without loading them again.
func TestArtworkBudget(t *testing.T) {
	src := &largeArt{}
	a := newTestArt(src)
	urls := []string{"a", "b", "c", "d", "e", "f", "g"}
	shown := map[string]*ui.Bitmap{}
	for _, u := range urls {
		a.get(u, 1024)
		a.settle(t)
		shown[u] = a.get(u, 1024)
	}
	for range 2 {
		for _, u := range urls {
			if b := a.get(u, 1024); b == nil || b != shown[u] {
				t.Errorf("%s shows, and isn't the image the cache gives", u)
			}
			if a.bytes > a.budget {
				t.Errorf("the images keep %d bytes, past the budget", a.bytes)
			}
		}
	}
	runtime.KeepAlive(shown)
	for _, u := range urls {
		if n := src.count(u); n != 1 {
			t.Errorf("%s loaded %d times, want once", u, n)
		}
	}
}

// TestBudgetFor keeps three times the window's pixels, within reason.
func TestBudgetFor(t *testing.T) {
	for _, c := range []struct {
		w, h float32
		want int
	}{{390, 844, artBudget}, {1920, 1080, 3 * 4 * 1920 * 1080}, {3840, 2160, artMaxBudget}} {
		if got := budgetFor(c.w, c.h); got != c.want {
			t.Errorf("%v by %v pixels: %d bytes, want %d", c.w, c.h, got, c.want)
		}
	}
}

// TestArtworkRests keeps an image for artKeep after its last use, then
// leaves it to what shows it, and forgets it once nothing does.
func TestArtworkRests(t *testing.T) {
	src := &scriptedArt{}
	a := newTestArt(src)
	var rests []func()
	a.after = func(d time.Duration, fn func()) {
		if d != artKeep {
			t.Errorf("the cache rests after %v, not %v", d, artKeep)
		}
		rests = append(rests, fn)
	}
	// rest runs the one that waits, d on.
	rest := func(d time.Duration) {
		t.Helper()
		if len(rests) != 1 {
			t.Fatalf("%d rests wait, want 1", len(rests))
		}
		a.at = a.at.Add(d)
		fn := rests[0]
		rests = nil
		go fn()
		(<-a.updates)()
	}
	const cover = "https://i.ytimg.com/vi/a/hq.jpg"
	a.get(cover, 64)
	a.settle(t)
	if rest(artKeep - time.Second); a.bytes == 0 {
		t.Fatal("the cache let go of an image used less than artKeep ago")
	}
	shown := a.get(cover, 64)
	if rest(artKeep); a.bytes != 0 || a.entry(cover).bmp != nil {
		t.Errorf("artKeep on, the images keep %d bytes, want none", a.bytes)
	}
	if len(rests) != 0 {
		t.Error("the cache rests again with nothing to let go of")
	}
	runtime.GC()
	if a.get(cover, 64) != shown {
		t.Error("the image that shows isn't the cache's")
	}
	if a.bytes == 0 {
		t.Error("the cache didn't take back the image that shows")
	}
	runtime.KeepAlive(shown)
	shown = nil
	rest(artKeep)
	runtime.GC()
	a.restLater()
	if rest(artKeep); a.entry(cover) != nil {
		t.Error("the cache keeps the entry of an image that went")
	}
	a.get(cover, 64)
	if a.settle(t); a.get(cover, 64) == nil || src.count(cover) != 2 {
		t.Errorf("the image that went loaded %d times, want 2", src.count(cover))
	}
}

// TestArtworkRestsBaked is TestArtworkRests for the moving ground's cover,
// whose pixels stay beside its bitmap's.
func TestArtworkRestsBaked(t *testing.T) {
	a := newTestArt(&scriptedArt{})
	a.after = func(time.Duration, func()) {}
	const cover = "https://i.ytimg.com/vi/a/hq.jpg"
	a.baked(cover, groundInks{})
	a.settle(t)
	shown, _ := a.baked(cover, groundInks{})
	if shown == nil {
		t.Fatal("the cover never baked")
	}
	a.at = a.at.Add(artKeep)
	if a.rest(); a.bytes != 0 {
		t.Errorf("artKeep on, the images keep %d bytes, want none", a.bytes)
	}
	runtime.GC()
	if c, none := a.baked(cover, groundInks{}); c != shown || none {
		t.Error("the cover that shows isn't the cache's")
	}
	runtime.KeepAlive(shown)
	// Its bitmap alone, as a frame may still hold it, isn't the cover.
	shown = nil
	bmp := a.m[artKey{url: cover, px: coverwash.Size, baked: true}].bmp
	a.at = a.at.Add(artKeep)
	a.rest()
	runtime.GC()
	if c, _ := a.baked(cover, groundInks{}); c != nil {
		t.Error("the cache gives a cover that went")
	}
	runtime.KeepAlive(bmp)
	a.settle(t)
	if c, _ := a.baked(cover, groundInks{}); c == nil {
		t.Error("the cover that went didn't load again")
	}
}

// TestBlurKeepsItsEdges finds a blurred cover of one colour unchanged to its
// rim, and a black and white one's edge softened from one to the other.
func TestBlurKeepsItsEdges(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for i := range src.Pix {
		src.Pix[i] = 200
	}
	got := blur(src, artBlur)
	for i, v := range got.Pix {
		if v != 200 {
			t.Fatalf("a cover of one colour blurred has %d at %d, not 200", v, i)
		}
	}
	for y := range 32 {
		for x := range 16 {
			src.SetRGBA(x, y, color.RGBA{A: 255})
		}
	}
	got = blur(src, artBlur)
	row := func(x int) uint8 { return got.RGBAAt(x, 16).R }
	if row(0) > 10 || row(31) < 190 || row(15) < 60 || row(15) > 140 {
		t.Errorf("the edge blurred reads %d, %d, %d across, not dark, mid, light", row(0), row(15), row(31))
	}
	for x := 1; x < 32; x++ {
		if row(x) < row(x-1) {
			t.Fatalf("the edge blurred darkens at %d", x)
		}
	}
}

// TestArtworkWaitsForTheWindowsPixels keeps the first frame, which doesn't
// know the display's scale yet, from loading a cover at a guessed size that
// the next frame, at the real one, loads again (#764).
func TestArtworkWaitsForTheWindowsPixels(t *testing.T) {
	s := newTestShell(t)
	s.art.src = &scriptedArt{}
	track := testTracks[0]
	track.Artwork = []media.Image{{URL: "https://example.com/cover.jpg", Width: 600, Height: 600}}
	s.p.PlayTracks([]media.Track{track}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
	tt := newTester(t, s, s.view, 1280, 820)
	// The view is made and nothing painted yet. Home's tile prints its cover
	// at a size of its own, whatever the window's pixels.
	for k := range s.art.m {
		if k.px != bucket(600) {
			t.Errorf("%s loads at %d px before the window's pixels are known", k.url, k.px)
		}
	}
	asked := len(s.art.m)
	tt.Frame()
	drain(s)
	tt.Frame()
	if len(s.art.m) == asked {
		t.Fatal("no cover asked for once the window's pixels are known")
	}
}

// stillArt is a source that answers the stills of a video at a size, and
// counts what it is asked for the large one.
type stillArt struct {
	mu     sync.Mutex
	large  int
	listed int
}

func (s *stillArt) Image(_ context.Context, _ string) (image.Image, error) {
	s.mu.Lock()
	s.large += 0
	s.listed++
	s.mu.Unlock()
	return image.NewRGBA(image.Rect(0, 0, 480, 360)), nil
}

func (s *stillArt) LargeImage(_ context.Context, _ string) (image.Image, error) {
	s.mu.Lock()
	s.large++
	s.mu.Unlock()
	return image.NewRGBA(image.Rect(0, 0, 1280, 720)), nil
}

// TestArtworkAsksTheLargeStillOnItsOwn shows a cover shown on its own
// asking the largest still of a video, and a cover in a list asking the
// one the answer listed, so scrolling asks YouTube for nothing more.
func TestArtworkAsksTheLargeStillOnItsOwn(t *testing.T) {
	src := &stillArt{}
	a := newTestArt(src)
	a.get("https://i.ytimg.com/vi/a/hqdefault.jpg", 40)
	a.getLarge("https://i.ytimg.com/vi/a/hqdefault.jpg", 512)
	deadline := time.After(5 * time.Second)
	for range 2 {
		select {
		case fn := <-a.updates:
			fn()
		case <-deadline:
			t.Fatal("no fetch ended")
		}
	}
	src.mu.Lock()
	defer src.mu.Unlock()
	if src.large != 1 || src.listed != 1 {
		t.Errorf("the large still was asked %d times and the listed one %d, want 1 each", src.large, src.listed)
	}
}
