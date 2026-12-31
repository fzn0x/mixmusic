package main

import (
	"context"
	"errors"
	"image"
	"image/color"
	"math"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/coverwash"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// quarters is a cover of four colours, whose movement shows; other is one
// of four others, and the address picks a blue one or a yellow one.
type quarters struct{ other bool }

func (q quarters) Image(_ context.Context, url string) (image.Image, error) {
	img := image.NewRGBA(image.Rect(0, 0, 200, 200))
	all := []color.RGBA{{230, 30, 40, 255}, {20, 90, 240, 255}, {250, 210, 30, 255}, {20, 170, 80, 255}}
	if q.other || url == "https://example.com/other.jpg" {
		all = []color.RGBA{{250, 250, 250, 255}, {240, 240, 200, 255}, {200, 250, 250, 255}, {255, 230, 250, 255}}
	}
	switch url {
	case "https://example.com/blue.jpg":
		all = []color.RGBA{{20, 40, 255, 255}, {60, 20, 240, 255}, {0, 90, 255, 255}, {20, 40, 255, 255}}
	case "https://example.com/yellow.jpg":
		all = []color.RGBA{{255, 230, 0, 255}, {255, 200, 20, 255}, {240, 255, 0, 255}, {255, 230, 0, 255}}
	}
	for y := range 200 {
		for x := range 200 {
			img.SetRGBA(x, y, all[y/100*2+x/100])
		}
	}
	return img, nil
}

// lost gives the images of src, but for the second song's, which fails to
// load.
type lost struct{ src artSource }

func (l lost) Image(ctx context.Context, url string) (image.Image, error) {
	if url == "https://example.com/other.jpg" {
		return nil, errors.New("no such cover")
	}
	return l.src.Image(ctx, url)
}

// gated gives the images of src once its gate is closed.
type gated struct {
	src  artSource
	gate chan struct{}
}

func (g gated) Image(ctx context.Context, url string) (image.Image, error) {
	<-g.gate
	return g.src.Image(ctx, url)
}

// washShell is a test shell playing the first of two songs of covers on
// the moving cover ground, on the now playing page.
func washShell(t *testing.T) (*shell, *ui.Tester) {
	t.Helper()
	s := newTestShell(t)
	s.setPref(func(st *settings.Settings) { st.NowPlayingGround = settings.GroundMoving })
	s.panel.Set("")
	s.art.src = quarters{}
	tracks := slices.Clone(testTracks[:2])
	tracks[0].Artwork = []media.Image{{URL: "https://example.com/first.jpg", Width: 600, Height: 600}}
	tracks[1].Artwork = []media.Image{{URL: "https://example.com/other.jpg", Width: 600, Height: 600}}
	s.p.PlayTracks(tracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
	tt := testerOf(t, s, 1200, 800)
	show(s, tt, "/now-playing")
	coversLoad(t, s, tt)
	tt.Frame()
	return s, tt
}

// edgeOf is the now playing page's edge, down its height, where nothing
// covers the ground.
func edgeOf(tt *ui.Tester) (out []color.NRGBA) {
	img := tt.Image()
	for y := 100; y < 700; y += 40 {
		out = append(out, color.NRGBAModel.Convert(img.At(1197, y)).(color.NRGBA))
	}
	return out
}

// TestMovingGroundMoves has the cover flow behind the now playing page while
// music plays, ease to a stop as it pauses, go on from there, and hold still
// while the computer asks for less motion.
func TestMovingGroundMoves(t *testing.T) {
	s, tt := washShell(t)
	before := edgeOf(tt)
	if before[0] == nrgba(s.lk.bg) {
		t.Fatal("the page is on the theme's ground")
	}
	tt.Advance(10 * time.Second)
	if slices.Equal(edgeOf(tt), before) {
		t.Error("while music plays, the cover stands still")
	}
	s.p.Toggle()
	s.settle(t, func(st player.State) bool { return !st.Playing })
	drain(s)
	tt.Frame()
	tt.Advance(4 * time.Second)
	if s.coverGround.moving.clock.Moving() {
		t.Error("paused for 4 s, the cover still moves")
	}
	paused := edgeOf(tt)
	tt.Advance(10 * time.Second)
	if !slices.Equal(edgeOf(tt), paused) {
		t.Error("paused, the cover goes on")
	}
	s.p.Toggle()
	s.settle(t, func(st player.State) bool { return st.Playing })
	drain(s)
	tt.Frame()
	tt.Advance(10 * time.Second)
	if slices.Equal(edgeOf(tt), paused) {
		t.Error("playing again, the cover stands still")
	}
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	held := edgeOf(tt)
	tt.Advance(10 * time.Second)
	if !slices.Equal(edgeOf(tt), held) {
		t.Error("under less motion, the cover moves")
	}
}

// TestMovingGroundComesPaused shows the cover as it loads while the song is
// paused, with nothing else to paint the page again.
func TestMovingGroundComesPaused(t *testing.T) {
	t.Run("on the page", func(t *testing.T) {
		comesPaused(t, func(s *shell, tt *ui.Tester) { show(s, tt, "/now-playing") })
	})
	t.Run("in the full-screen player", func(t *testing.T) {
		comesPaused(t, func(s *shell, tt *ui.Tester) {
			s.openFullPlayer()
			drain(s)
			tt.Frame()
		})
	})
}

// TestMovingGroundOutlastsItsRest leaves a paused song on the page for longer
// than the cache keeps a cover: back from another page, it comes at once.
func TestMovingGroundOutlastsItsRest(t *testing.T) {
	s, tt := washShell(t)
	s.p.Toggle()
	s.settle(t, func(st player.State) bool { return !st.Playing })
	drain(s)
	tt.Frame()
	at := time.Now().Add(2 * artKeep)
	s.art.now = func() time.Time { return at }
	s.art.rest()
	show(s, tt, "/")
	if s.coverGround.moving.cur != nil {
		t.Fatal("another page keeps the ground's cover")
	}
	runtime.GC()
	gate := make(chan struct{})
	defer close(gate)
	s.art.src = gated{quarters{}, gate}
	show(s, tt, "/now-playing")
	if s.coverGround.moving.cur == nil {
		t.Error("back on the page, the ground's cover loads again")
	}
}

func comesPaused(t *testing.T, open func(s *shell, tt *ui.Tester)) {
	s, tt := washShell(t)
	s.p.Toggle()
	s.settle(t, func(st player.State) bool { return !st.Playing })
	drain(s)
	tt.Frame()
	tt.Advance(4 * time.Second)
	// The system ran short of memory on another page, and the covers load
	// again once the user is back.
	show(s, tt, "/")
	s.art.trim()
	gate := make(chan struct{})
	s.art.src = gated{quarters{}, gate}
	open(s, tt)
	if s.coverGround.moving.cur != nil {
		t.Fatal("the ground shows a cover that hasn't loaded")
	}
	flat := edgeOf(tt)
	close(gate)
	coversLoad(t, s, tt)
	tt.Frame()
	if s.coverGround.moving.cur == nil || slices.Equal(edgeOf(tt), flat) {
		t.Error("the cover loaded, and the page doesn't show it")
	}
}

// TestMovingGroundLosesCovers drops a song's cover where it would be
// another's: as the next song's fails to load, as the theme goes from dark
// to light, whose text doesn't read on it, and as no page shows it.
func TestMovingGroundLosesCovers(t *testing.T) {
	s, tt := washShell(t)
	page, stage := &s.coverGround.moving, &s.stage.ground
	first := page.cur
	if first == nil {
		t.Fatal("the page shows no cover")
	}
	id := "midnight"
	if s.lk.dark {
		id = "daylight"
	}
	wear(s, id, nil)
	drain(s)
	tt.Frame()
	if page.cur == first {
		t.Error("in a light theme, the page keeps the cover of a dark one")
	}
	coversLoad(t, s, tt)
	if tt.Frame(); page.cur == nil || page.mix(tt.Now()) != 1 {
		t.Error("the cover baked for the theme doesn't come at once")
	}
	show(s, tt, "/")
	if page.cur != nil {
		t.Error("on another page, the ground keeps a cover")
	}

	s.art.src = lost{quarters{}}
	show(s, tt, "/now-playing")
	s.toggleStage()
	drain(s)
	tt.Frame()
	until(t, s, tt, "the cover in the full-screen lyrics", func() bool { return stage.cur != nil })
	s.p.Next()
	s.settle(t, func(st player.State) bool { return st.Index == 1 })
	until(t, s, tt, "no cover, as the next song's fails to load", func() bool { return stage.cur == nil })
}

// TestMovingGroundFades fades from a song's cover to the next's, and from
// what shows of the two to a third that comes meanwhile, at once under less
// motion.
func TestMovingGroundFades(t *testing.T) {
	bake := func(q quarters) *bakedCover {
		img, _ := q.Image(t.Context(), "")
		return newBakedCover(coverwash.Bake(img))
	}
	a, b := bake(quarters{}), bake(quarters{other: true})
	now := time.Unix(1000, 0)
	var g movingGround
	if g.show(nil, now, false); g.cur != nil {
		t.Error("a cover that loads shows")
	}
	if g.show(a, now, false); g.mix(now) != 1 {
		t.Error("the first cover fades in")
	}
	g.show(b, now, false)
	half := now.Add(coverwash.FadeTime / 2)
	if g.mix(now) != 0 || g.mix(half) < 0.45 || g.mix(half) > 0.55 || g.mix(now.Add(coverwash.FadeTime)) != 1 {
		t.Errorf("a new cover shows by %v, %v halfway and %v", g.mix(now), g.mix(half), g.mix(now.Add(coverwash.FadeTime)))
	}
	if g.show(nil, half, false); g.cur != b || g.prev != a {
		t.Error("a cover that loads stops the fade")
	}
	// Skipped halfway: the frame goes on from what showed.
	frame := func(at time.Time) *image.RGBA {
		from := g.cur
		if g.prev != nil {
			from = g.prev
		}
		out := image.NewRGBA(image.Rect(0, 0, 16, 9))
		coverwash.View{From: from.img, To: g.cur.img, Mix: g.mix(at), Time: 20}.Frame(out)
		return out
	}
	was := frame(half)
	g.show(a, half, false)
	if g.mix(half) != 0 {
		t.Errorf("a third cover starts at %v", g.mix(half))
	}
	for i, v := range frame(half).Pix {
		if d := int(v) - int(was.Pix[i]); d > 2 || d < -2 {
			t.Fatalf("a third cover jumps by %d levels", d)
		}
	}
	if g.show(b, half, true); g.cur != b || g.mix(half) != 1 {
		t.Error("under less motion, a cover fades in")
	}
	if g.clear(); g.cur != nil || g.prev != nil {
		t.Error("cleared, the ground keeps a cover")
	}
}

// TestMovingGroundPace moves the ground in every frame it asked for, on
// displays of any rate, which show a whole number of their refreshes to a
// frame, or half a refresh less where a frame is painted as it is asked for, as
// on Windows, and in no more than twice as many as another drawing paints the
// window at each refresh.
func TestMovingGroundPace(t *testing.T) {
	for _, hz := range []float64{50, 59.94, 60, 72, 75, 90, 120, 144, 165, 240} {
		for _, fps := range []float32{movingRate, movingRateSlim} {
			refresh := time.Duration(float64(time.Second) / hz)
			steps := func(every time.Duration, fps float32, beat bool) (n int) {
				var g movingGround
				now := time.Unix(1000, 0)
				g.pace(now, fps)
				if beat {
					g.clock.Beat()
				}
				for range int(time.Second / every) {
					now = now.Add(every)
					if g.pace(now, fps); g.step.Equal(now) {
						n++
					}
				}
				return n
			}
			// As MyGo's AnimationFrameRate counts them.
			whole := time.Duration(hz/float64(fps) + 0.05)
			for _, own := range []time.Duration{refresh * whole, refresh*whole - refresh/2} {
				if n := steps(own, fps, false); n != int(time.Second/own) {
					t.Errorf("at %v Hz, the ground moves in %d of the %d frames it asked for in a second", hz, n, time.Second/own)
				}
			}
			if n := steps(refresh, fps, false); n < int(fps)-1 || float32(n) > 2*fps {
				t.Errorf("painted at every refresh of %v Hz, the ground moves %d times a second, not about %v", hz, n, fps)
			}
			fps := map[float32]float32{movingRate: beatRate, movingRateSlim: beatRateSlim}[fps]
			if n := steps(refresh, fps, true); n < min(int(hz), int(fps))-1 || float32(n) > 1.7*fps {
				t.Errorf("painted at every refresh of %v Hz, the ground moves %d times a second in a beat, not about %v", hz, n, fps)
			}
		}
	}
}

// TestMovingGroundRate asks for fewer frames than the display has, and
// fewer on a phone and without a GPU, and for none once still.
func TestMovingGroundRate(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = false
	computer, slow := new(movingGround).fps(true), new(movingGround).fps(false)
	onPhone = true
	if phone := new(movingGround).fps(true); computer != 25 || phone != 20 || slow != 20 {
		t.Errorf("the ground asks for %v frames a second, %v on a phone and %v without a GPU", computer, phone, slow)
	}
	onPhone = false
	s, tt := washShell(t)
	asked := 0
	was := askFrames
	askFrames = func(p *ui.Painter, fps float32) {
		if fps == movingRateSlim {
			asked++
		}
		was(p, fps)
	}
	t.Cleanup(func() { askFrames = was })
	// The seek bar paints the window at every frame of the display, 60 a
	// second here, and the ground works out its own few.
	drawn := map[float64]bool{}
	for end := tt.Now().Add(time.Second); tt.Now().Before(end); tt.Frame() {
		drawn[s.coverGround.moving.drawn.Time] = true
	}
	if n := len(drawn); asked == 0 || n < 13 || n > 21 {
		t.Errorf("in a second, the ground worked out %d frames, and asked for %d", n, asked)
	}
	// Another page has none of it.
	show(s, tt, "/")
	asked = 0
	tt.Advance(time.Second)
	if asked != 0 {
		t.Errorf("on another page, the ground asks for %d frames a second", asked)
	}
}

// TestMovingGroundBeats has the cover swell on the beats of what plays, behind
// the page and the full-screen lyrics, at more frames as it does, once
// the setting is on: and hear none, of a listener that would capture the sound
// for it, while that is off, the music is paused, another page shows or the
// computer asks for less motion.
func TestMovingGroundBeats(t *testing.T) {
	heard := 0
	was, frames := heardBeat, askFrames
	t.Cleanup(func() { heardBeat, askFrames = was, frames })
	// A beat each third of a second or so, at 20 frames a second and more.
	heardBeat = func(_ *shell, b *audio.Beats) bool {
		if b == nil {
			t.Fatal("a ground without its beats asks for one")
		}
		heard++
		return heard%7 == 0
	}
	var fastest float32
	askFrames = func(p *ui.Painter, fps float32) {
		fastest = max(fastest, fps)
		frames(p, fps)
	}
	s, tt := washShell(t)
	// swells is how much larger the cover of g gets over two seconds: 0 of
	// one that isn't drawn.
	swells := func(g *movingGround) (zoom float64) {
		heard, fastest = 0, 0
		last := g.drawn
		for end := tt.Now().Add(2 * time.Second); tt.Now().Before(end); tt.Frame() {
			if g.drawn != last {
				zoom = max(zoom, g.drawn.Zoom)
			}
		}
		return zoom
	}
	page, stage := &s.coverGround.moving, &s.stage.ground
	tt.Advance(3 * time.Second)
	if zoom := swells(page); zoom != 0 || heard != 0 || fastest != movingRateSlim {
		t.Errorf("not following the beat, the cover is %v larger, listened %d times and asks for %v frames a second", zoom, heard, fastest)
	}
	s.setPref(func(st *settings.Settings) { st.GroundBeat = true })
	tt.Frame()
	if zoom := swells(page); zoom < 0.1 || fastest != beatRateSlim {
		t.Errorf("on the beat, the cover is %v larger, and asks for %v frames a second", zoom, fastest)
	}
	// The seek bar paints the window at 60 frames a second.
	if heard > 2*beatRateSlim {
		t.Errorf("in two seconds, the ground listened %d times", heard)
	}
	quiet := func(when string, g *movingGround) {
		t.Helper()
		drain(s)
		tt.Frame()
		tt.Advance(4 * time.Second)
		if zoom := swells(g); zoom != 0 || heard != 0 {
			t.Errorf("%s, the cover is %v larger, and listened %d times", when, zoom, heard)
		}
	}
	s.toggleStage()
	drain(s)
	tt.Frame()
	coversLoad(t, s, tt)
	if zoom := swells(stage); zoom < 0.1 {
		t.Errorf("on the beat, the cover behind the full-screen lyrics is %v larger", zoom)
	}
	s.toggleStage()
	show(s, tt, "/")
	quiet("on another page", page)
	show(s, tt, "/now-playing")
	s.p.Toggle()
	s.settle(t, func(st player.State) bool { return !st.Playing })
	quiet("paused", page)
	s.p.Toggle()
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	quiet("under less motion", page)
}

// TestMovingGroundBeatFrames has the ground move in each frame that a beat asks
// for, on displays of any rate, and no more than it is drawn for by what else
// moves: a frame painted without a step is lost.
func TestMovingGroundBeatFrames(t *testing.T) {
	start := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)
	for _, hz := range []float64{60, 75, 90, 120, 144, 165, 240} {
		for _, gpu := range []bool{true, false} {
			g := &movingGround{}
			g.clock.Step(start, true)
			g.step = start
			at := func(refreshes int) time.Time {
				return start.Add(time.Duration(float64(refreshes) / hz * float64(time.Second)))
			}
			frames, largest := 0, 0.0
			g.clock.Beat()
			for n := 0; g.clock.Rising(); frames++ {
				// As MyGo's AnimationFrameRate picks the next frame.
				n += max(int(hz/float64(g.fps(gpu))+0.05), 1)
				was := g.clock.Zoom()
				if !g.pace(at(n), g.fps(gpu)) {
					t.Fatalf("at %v Hz, with a GPU %v, frame %d of the beat doesn't move", hz, gpu, frames)
				}
				g.clock.Step(g.step, true)
				largest = max(largest, g.clock.Zoom()-was)
			}
			most := 0.03
			if !gpu {
				most = 0.055
			}
			if largest > most {
				t.Errorf("at %v Hz, with a GPU %v, a frame swells the cover by %.3f", hz, gpu, largest)
			}
		}
	}
}

// TestMovingGroundUnderLyrics rests the page's ground while the full-screen
// lyrics cover it, whose own moves, and moves it again as they close.
func TestMovingGroundUnderLyrics(t *testing.T) {
	s, tt := washShell(t)
	tt.Advance(5 * time.Second)
	page, stage := &s.coverGround.moving, &s.stage.ground
	s.toggleStage()
	drain(s)
	tt.Frame()
	coversLoad(t, s, tt)
	tt.Advance(4 * time.Second)
	was, theirs := page.drawn.Time, stage.drawn.Time
	tt.Advance(time.Second)
	if page.drawn.Time != was || stage.drawn.Time == theirs {
		t.Errorf("under the full-screen lyrics, the page's ground moves: %v, theirs: %v", page.drawn.Time != was, stage.drawn.Time != theirs)
	}
	s.toggleStage()
	drain(s)
	tt.Frame()
	tt.Advance(time.Second)
	if !page.clock.Moving() {
		t.Error("the full-screen lyrics closed, the page's ground stands still")
	}
	if stage.cur != nil {
		t.Error("the closed full-screen lyrics keep a cover")
	}
}

// TestMovingGroundShader paints with the shader, as on a GPU, about what the
// processor paints, in one canvas for the page and the player bar.
func TestMovingGroundShader(t *testing.T) {
	was := groundOnGPU
	t.Cleanup(func() { groundOnGPU = was })
	src, _ := quarters{}.Image(t.Context(), "")
	c := newBakedCover(coverwash.Bake(src))
	const w, h = 160, 90
	var hit func(*audio.Beats) bool
	paint := func(gpu bool) (*movingGround, *image.RGBA) {
		groundOnGPU = func(*ui.Painter) bool { return gpu }
		g := &movingGround{}
		tt := ui.NewTester(func() {
			ui.Box().Draw(func(p *ui.Painter, _ ui.Rect) {
				r := ui.Rect{W: w, H: h}
				g.show(c, p.Now(), true)
				// A calmer, greyer look: the shader takes the look's own warp
				// and colours, as the processor does (#1632).
				look := coverwash.Look{Edge: black, Scrim: 0.3, Foot: 0.4, Calm: 0.5, Vivid: -0.6}
				g.paint(p, r, look, hit, hit != nil, hit == nil)
				canvas := g.canvas
				g.paint(p, r, look, hit, hit != nil, hit == nil)
				if g.canvas != canvas {
					t.Error("the same frame made another canvas")
				}
			})
		}, w, h)
		tt.Frame()
		if hit != nil {
			tt.Advance(150 * time.Millisecond)
		}
		return g, tt.Image()
	}
	fast, got := paint(true)
	slow, want := paint(false)
	if fast.canvas == nil || fast.slow != nil || slow.canvas != nil || slow.slow == nil {
		t.Error("a ground keeps what the other way of painting made")
	}
	same := func(when string, got, want *image.RGBA) {
		t.Helper()
		for _, pt := range []image.Point{{5, 5}, {40, 20}, {80, 45}, {120, 60}, {155, 85}} {
			a, b := got.RGBAAt(pt.X, pt.Y), want.RGBAAt(pt.X, pt.Y)
			// The canvas's few pixels, stretched, and the dither.
			if levelsApart(a, b) > 6 {
				t.Errorf("%s, at %v the shader paints %v, and the processor %v", when, pt, a, b)
			}
		}
	}
	same("at rest", got, want)
	// A beat swells the cover alike.
	hit = func(*audio.Beats) bool { return true }
	fast, got = paint(true)
	slow, swelled := paint(false)
	if fast.drawn.Zoom < 0.05 || math.Abs(fast.drawn.Zoom-slow.drawn.Zoom) > 1e-9 {
		t.Fatalf("on a beat, the cover is %v larger on a GPU, and %v without one", fast.drawn.Zoom, slow.drawn.Zoom)
	}
	same("on a beat", got, swelled)
}

// TestMovingGroundReadable keeps the text and the muted text of every
// built-in theme readable at 4.5:1, or as readable as on the theme's own
// ground, on every pixel of a frame, as covers warp and blend: covers of
// strong colours too, whose blends would be darker than both.
func TestMovingGroundReadable(t *testing.T) {
	s := newTestShell(t)
	for _, th := range s.inv.Themes {
		if !th.Builtin {
			continue
		}
		k := contrastLook(s, th.ID, settings.LayoutBlend, "")
		inks := inksOf(&k)
		bake := func(url string) *image.RGBA {
			src, _ := quarters{}.Image(t.Context(), "https://example.com/"+url)
			return readableGround(coverwash.Bake(src), inks)
		}
		worst, at := 100.0, color.NRGBA{}
		frame := image.NewRGBA(image.Rect(0, 0, 40, 24))
		for _, fade := range [][2]*image.RGBA{{bake("first.jpg"), bake("other.jpg")}, {bake("blue.jpg"), bake("yellow.jpg")}} {
			for i := range 6 {
				coverwash.View{From: fade[0], To: fade[1], Mix: float32(i) / 5, Time: 12 + 40*float64(i), Look: coverwash.Look{Edge: inks.bg}}.Frame(frame)
				for p := 0; p < len(frame.Pix); p += 4 {
					g := color.NRGBA{R: frame.Pix[p], G: frame.Pix[p+1], B: frame.Pix[p+2], A: 255}
					for _, ink := range []color.NRGBA{inks.text, inks.muted} {
						least := min(groundRatio, contrast(over(ink, inks.bg), inks.bg))
						if r := contrast(over(ink, g), g) / least; r < worst {
							worst, at = r, g
						}
					}
				}
			}
		}
		if worst < 0.985 {
			t.Errorf("%s: a text reads at %.3f of the contrast it needs on %v", th.ID, worst, at)
		}
	}
}
