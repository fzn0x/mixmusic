package main

import (
	"context"
	"errors"
	"image"
	"math"
	"math/rand/v2"
	"net/url"
	"time"
	"weak"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/image/draw"

	"github.com/fzn0x/mixmusic/internal/artwork"
	"github.com/fzn0x/mixmusic/internal/coverwash"
)

const (
	// artBudget and artMaxBudget are the least and the most of the pixels of
	// artwork the cache keeps, in bytes (budgetFor).
	artBudget    = 16 << 20
	artMaxBudget = 48 << 20
	// artKeep is how long the cache keeps an image after what showed it
	// goes, for the way back to it not to blink (#1552).
	artKeep = time.Minute
	// artFirstRetry is how long an image that couldn't load waits at
	// first, doubling with each failure up to artMaxRetry; an address that
	// gives no image waits artMissingRetry.
	artFirstRetry   = 2 * time.Second
	artMaxRetry     = 2 * time.Minute
	artMissingRetry = 30 * time.Minute
)

// artKey names an image of artwork at a size, tinted as Terminal's
// phosphor when phosphor is set, and blurred to a wash of its colours when
// blur is.
type artKey struct {
	url      string
	px       int
	phosphor bool
	blur     bool
	// large asks for the largest still the host keeps of the image, for a
	// cover shown on its own rather than in a list.
	large bool
	// ground, when set, moves each pixel of a blurred image toward the
	// theme's ground until its inks read on it, for the now playing
	// ground (nowground.go).
	ground groundInks
	// baked bakes the image for the moving cover ground (movingground.go).
	baked bool
}

type artEntry struct {
	// ver counts the entry's changes: what shows the image follows it.
	ver *ui.Signal[int]
	// bmp is the image while the cache keeps it.
	bmp *ui.Bitmap
	// baked is the image of a key of baked, whose bitmap is bmp.
	baked *bakedCover
	size  int
	// shown and shownBaked are the image once the cache let go of it: it
	// lasts for as long as something shows it.
	shown      weak.Pointer[ui.Bitmap]
	shownBaked weak.Pointer[bakedCover]
	// used orders the entries by their last use, which was at usedAt.
	used   uint64
	usedAt time.Time
	// waking is set while a timer waits to try the image again.
	waking bool
	// host is the address's host.
	host    string
	loading bool
	// fails counts the failures in a row, and retryAt is when the image
	// tries again; temporary is set when the last failure may pass, as
	// the network's does.
	fails     int
	retryAt   time.Time
	temporary bool
}

// artSource downloads the images, and keeps them: the app's
// artwork.Store, which both windows share.
type artSource interface {
	Image(ctx context.Context, rawURL string) (image.Image, error)
}

// largeSource is an artSource that can answer with the largest still a
// host keeps of an image, which the app's store does.
type largeSource interface {
	LargeImage(ctx context.Context, rawURL string) (image.Image, error)
}

// artworks fetches the artwork the interface shows, scaled down to the
// sizes it shows it at, and keeps the most recently shown. An image that
// couldn't load tries again after a few seconds, then less often, and at
// once when another of its host loads (#73). Its maps belong to the main
// thread; images download and scale beside it.
type artworks struct {
	// update runs a function on the main thread, then redraws.
	update func(func())
	src    artSource
	m      map[artKey]*artEntry
	bytes  int
	// budget bounds bytes.
	budget int
	clock  uint64
	// phosphor tints the artwork as the theme asks.
	phosphor bool
	// failing are the hosts whose images failed, until one loads.
	failing map[string]bool
	// resting is set while rest waits to run.
	resting bool
	// now is time.Now, after runs fn once d passed, and jitter picks a wait
	// from half of d to d: tests replace them.
	now    func() time.Time
	after  func(d time.Duration, fn func())
	jitter func(d time.Duration) time.Duration
}

func newArtworks(update func(func()), src artSource) *artworks {
	return &artworks{
		update:  update,
		src:     src,
		m:       map[artKey]*artEntry{},
		budget:  artBudget,
		failing: map[string]bool{},
		now:     time.Now,
		after:   func(d time.Duration, fn func()) { time.AfterFunc(d, fn) },
		jitter:  func(d time.Duration) time.Duration { return d/2 + rand.N(d/2+1) },
	}
}

// get returns the image at rawURL, scaled to about px pixels across, or nil
// while it loads, or when it can't, or when px is 0, as before the window
// knows its pixels. Read in a binding, it follows the image as it loads,
// and tries again, after a while, one that couldn't.
func (a *artworks) get(rawURL string, px int) *ui.Bitmap {
	if px <= 0 {
		return nil
	}
	return a.lookup(artKey{url: rawURL, px: bucket(px), phosphor: a.phosphor})
}

// held returns what get or, for large, getLarge would, if the cache holds
// it: it loads nothing, and a binding that reads it doesn't follow it.
func (a *artworks) held(rawURL string, px int, large bool) *ui.Bitmap {
	if px <= 0 {
		return nil
	}
	k := artKey{url: rawURL, px: bucket(px), phosphor: a.phosphor, large: large}
	e := a.m[k]
	if e == nil {
		return nil
	}
	a.use(k, e)
	return e.bmp
}

// farAway is a margin past any page's length, for InView: every element
// that a frame laid out is in view by it.
const farAway = 1 << 24

// whileInView gives a binding get's picture while e shows, for pictures to
// load only as they scroll into view, and nil elsewhere, for the cache to
// let go of them. Only a frame tells whether e shows, so in the first one,
// it gives what held does, the picture if the cache has it: a cover made
// again, as with the window, doesn't blink (#1552).
//
// first is false for what no frame lays out soon, in a page that doesn't
// show: it would keep the picture all the while.
func whileInView(e ui.Element, first bool, held, get func() *ui.Bitmap) func() *ui.Bitmap {
	shows := e.InView(ui.InViewOptions{})
	return func() *ui.Bitmap {
		if shows.Get() {
			first = false
			return get()
		}
		if !first {
			return nil
		}
		b := held()
		if b != nil && e.InView(ui.InViewOptions{Margin: style.Pad(farAway)}).Get() {
			// A frame laid e out, out of view.
			first = false
			return nil
		}
		return b
	}
}

// getLarge is get for a cover shown on its own, as the now playing page
// shows one: at the largest still the host keeps of it, where it keeps
// more than one. Lists, tiles and the sidebar ask get, so scrolling asks
// no still of its own.
func (a *artworks) getLarge(rawURL string, px int) *ui.Bitmap {
	if px <= 0 {
		return nil
	}
	return a.lookup(artKey{url: rawURL, px: bucket(px), phosphor: a.phosphor, large: true})
}

// blurredOn is get's image blurred once as it loads, by artBlur of its
// pixels, for a ground that stretches it over a window: the GPU then only
// stretches it, as blurring it each frame at the window's pixels costs
// (#764). Each pixel is moved toward the ground of g until g's inks read on
// it (readableGround).
func (a *artworks) blurredOn(rawURL string, px int, g groundInks) *ui.Bitmap {
	return a.lookup(artKey{url: rawURL, px: bucket(px), phosphor: a.phosphor, blur: true, ground: g})
}

// baked is get's image baked for the moving cover ground, once as it
// loads, and, unless g is zero, moved until g's inks read on it, as
// blurredOn's is. It is nil until then: none tells that no image is on its
// way, as there is no address or it failed to load, if only for now.
func (a *artworks) baked(rawURL string, g groundInks) (c *bakedCover, none bool) {
	e := a.entry(artKey{url: rawURL, px: coverwash.Size, phosphor: a.phosphor, baked: true, ground: g})
	if e == nil {
		return nil, true
	}
	return e.baked, e.baked == nil && e.fails > 0
}

func (a *artworks) lookup(k artKey) *ui.Bitmap {
	e := a.entry(k)
	if e == nil {
		return nil
	}
	return e.bmp
}

// entry is what the cache keeps for k, which loads if it hasn't, or nil for
// no address. What asks shows the image, and holds it: as the binding or the
// effect that asked runs again or goes, the cache keeps it for artKeep more.
func (a *artworks) entry(k artKey) *artEntry {
	if k.url == "" {
		return nil
	}
	e, ok := a.m[k]
	if !ok {
		e = &artEntry{ver: ui.NewSignal(0)}
		if u, err := url.Parse(k.url); err == nil {
			e.host = u.Hostname()
		}
		a.m[k] = e
	}
	e.ver.Get()
	a.use(k, e)
	switch now := a.now(); {
	case e.bmp != nil:
		ui.OnCleanup(func() {
			if a.m[k] == e {
				a.use(k, e)
			}
		})
	case e.loading:
	case now.Before(e.retryAt):
		if !e.waking {
			e.waking = true
			time.AfterFunc(e.retryAt.Sub(now), func() {
				a.update(func() {
					e.waking = false
					e.changed()
				})
			})
		}
	default:
		e.loading = true
		go a.fetch(k, e)
	}
	return e
}

// changed tells what shows e's image that it changed.
func (e *artEntry) changed() { e.ver.Set(e.ver.Peek() + 1) }

// bucket rounds a size up to one of the few sizes images are kept at.
func bucket(px int) int {
	for _, b := range []int{64, 96, 128, 192, 256, 384, 512, 768} {
		if px <= b {
			return b
		}
	}
	return 1024
}

func (a *artworks) fetch(k artKey, e *artEntry) {
	img, err := a.load(k)
	if err != nil {
		a.update(func() {
			e.loading = false
			e.fails++
			e.retryAt = a.now().Add(a.retryIn(e.fails, err))
			var ae *artwork.Error
			e.temporary = !errors.As(err, &ae) || ae.Temporary
			a.failing[e.host] = true
			e.changed()
		})
		return
	}
	bmp := ui.NewBitmap(img)
	w, h := bmp.Size()
	size := w * h * 4
	var baked *bakedCover
	if px, ok := img.(*image.RGBA); ok && k.baked {
		// Its pixels stay beside the bitmap's.
		baked, size = &bakedCover{img: px, bmp: bmp}, 2*size
	}
	a.update(func() {
		e.loading = false
		if a.m[k] != e {
			return // dropped meanwhile
		}
		e.bmp, e.baked, e.size, e.fails, e.retryAt = bmp, baked, size, 0, time.Time{}
		a.bytes += e.size
		a.use(k, e)
		e.changed()
		if a.failing[e.host] {
			// The host answers again: the images that failed as the
			// network did try again at once.
			delete(a.failing, e.host)
			for _, o := range a.m {
				if o.host == e.host && o.bmp == nil && !o.loading && o.fails > 0 && o.temporary {
					o.retryAt = time.Time{}
					o.changed()
				}
			}
		}
	})
}

// retryIn is how long an image waits to load again after fails failures in
// a row, the last err: 1 to 2 seconds at first, doubling up to a minute or
// two, at least what the host asked for, and half an hour for an address
// that gives no image.
func (a *artworks) retryIn(fails int, err error) time.Duration {
	var ae *artwork.Error
	if errors.As(err, &ae) && !ae.Temporary {
		return artMissingRetry
	}
	d := artMaxRetry
	if fails < 8 {
		d = min(artFirstRetry<<(fails-1), artMaxRetry)
	}
	d = a.jitter(d)
	if ae != nil {
		d = max(d, ae.RetryAfter)
	}
	return d
}

// artColorWait is how long the accent waits to ask again for the colour
// of artwork whose image couldn't load with err: artColorRetry, at least
// what the host asked for, and half an hour, as a cover, for an address
// that gives no image.
func artColorWait(err error) time.Duration {
	var ae *artwork.Error
	switch {
	case !errors.As(err, &ae):
		return artColorRetry
	case !ae.Temporary:
		return artMissingRetry
	}
	return max(artColorRetry, ae.RetryAfter)
}

// load gets an image and scales it down to k's size.
func (a *artworks) load(k artKey) (image.Image, error) {
	var (
		src image.Image
		err error
	)
	if k.large {
		if l, ok := a.src.(largeSource); ok {
			src, err = l.LargeImage(context.Background(), k.url)
		} else {
			src, err = a.src.Image(context.Background(), k.url)
		}
	} else {
		src, err = a.src.Image(context.Background(), k.url)
	}
	if err != nil {
		return nil, err
	}
	img := scaleDown(src, k.px)
	if k.phosphor {
		img = phosphorize(img)
	}
	if k.blur {
		img = blur(img, artBlur)
	}
	if k.baked {
		img = coverwash.Bake(img)
	}
	if k.ground != (groundInks{}) {
		img = readableGround(img, k.ground)
	}
	return img, nil
}

// artBlur is the sigma, in pixels of a 96 px cover, that blurred covers are
// blurred by: about 60 points, on a window of 1100 by 680.
const artBlur = 5

// blur blurs img as a Gaussian of sigma pixels, its edges extended so that
// its rim doesn't fade to transparent.
func blur(img image.Image, sigma float64) *image.RGBA {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(out, out.Bounds(), img, b.Min, draw.Src)
	r := int(math.Ceil(3 * sigma))
	k := make([]float64, 2*r+1)
	var sum float64
	for i := range k {
		x := float64(i - r)
		k[i] = math.Exp(-x * x / (2 * sigma * sigma))
		sum += k[i]
	}
	for i := range k {
		k[i] /= sum
	}
	// Across, into rows, then down, back into out; the pixels stay
	// premultiplied, as a blur must take them.
	rows := make([]float64, w*h*4)
	for y := range h {
		for x := range w {
			for ch := range 4 {
				var v float64
				for i, kv := range k {
					v += kv * float64(out.Pix[y*out.Stride+min(max(x+i-r, 0), w-1)*4+ch])
				}
				rows[(y*w+x)*4+ch] = v
			}
		}
	}
	for y := range h {
		for x := range w {
			for ch := range 4 {
				var v float64
				for i, kv := range k {
					v += kv * rows[(min(max(y+i-r, 0), h-1)*w+x)*4+ch]
				}
				out.Pix[y*out.Stride+x*4+ch] = uint8(math.Round(v))
			}
		}
	}
	return out
}

// scaleDown scales img so that its longer side is at most px.
func scaleDown(img image.Image, px int) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= px && h <= px {
		return img
	}
	if w >= h {
		w, h = px, max(1, h*px/w)
	} else {
		w, h = max(1, w*px/h), px
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	artwork.Scale(dst, img, b)
	return dst
}

// use notes that k's image shows, or did until now, and keeps it for
// artKeep, taking it back from what shows it if the cache let go of it.
func (a *artworks) use(k artKey, e *artEntry) {
	a.clock++
	e.used, e.usedAt = a.clock, a.now()
	if e.bmp == nil {
		bmp, baked := e.shown.Value(), e.shownBaked.Value()
		if bmp == nil || k.baked && baked == nil {
			return // it never loaded, or it went
		}
		e.bmp, e.baked = bmp, baked
		a.bytes += e.size
	}
	a.evict()
	a.restLater()
}

// letGo leaves e's image to what shows it: where nothing does, its memory
// is free.
func (a *artworks) letGo(e *artEntry) {
	e.shown, e.shownBaked = weak.Make(e.bmp), weak.Make(e.baked)
	e.bmp, e.baked = nil, nil
	a.bytes -= e.size
}

// restLater has rest run after artKeep, once.
func (a *artworks) restLater() {
	if a.resting {
		return
	}
	a.resting = true
	a.after(artKeep, func() { a.update(a.rest) })
}

// rest lets go of the images that nothing used for artKeep, and forgets
// those that went since, for a window left on a page to keep no more than
// it shows.
func (a *artworks) rest() {
	a.resting = false
	now := a.now()
	for k, e := range a.m {
		switch {
		case e.loading || e.fails > 0 || now.Sub(e.usedAt) < artKeep:
		case e.bmp != nil:
			a.letGo(e)
		case e.shown.Value() == nil:
			delete(a.m, k)
		}
	}
	if a.bytes > 0 {
		a.restLater()
	}
}

// trim drops every image the cache keeps, as the system runs short of
// memory (#907): what shows stays, held by its element, and loads again
// from the store on the disk once it shows anew.
func (a *artworks) trim() {
	for k, e := range a.m {
		if e.bmp != nil {
			a.bytes -= e.size
			delete(a.m, k)
		}
	}
}

// evict lets go of the images used least recently, past the budget.
func (a *artworks) evict() {
	for a.bytes > a.budget {
		var oldest *artEntry
		for _, e := range a.m {
			if e.bmp != nil && (oldest == nil || e.used < oldest.used) {
				oldest = e
			}
		}
		if oldest == nil {
			return
		}
		a.letGo(oldest)
	}
}

// budgetFor is the budget for a window of w by h pixels: three times its
// own. Covers load at up to about twice the pixels they show at (bucket), so
// that is what the page that shows and the one before it take, for the way
// back to it.
func budgetFor(w, h float32) int {
	return min(max(3*4*int(w)*int(h), artBudget), artMaxBudget)
}
