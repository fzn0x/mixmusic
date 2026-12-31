package main

// The moving cover ground (#1475): the cover of what plays, blurred to a
// wash of its colours, flowing behind the full-screen lyrics, and
// behind the now playing page where Now playing ground is Moving cover.
// internal/coverwash has the picture and the motion; this file shows them
// in a window. The artwork cache bakes a cover once, as it loads, so that
// nothing is blurred each frame. A frame is a small picture stretched over
// the window: a canvas a quarter of its size that a shader draws, or one
// worked out on the processor where the window draws on no GPU. As a
// picture, it is the same until the ground's next frame, and what moves over
// it, as the seek bar does, has MyGo draw no more than that again.
//
// It moves only while music plays, and holds still while the computer asks
// for less motion or runs on battery with Lighter on battery on (still).
// Where The moving cover follows the beat is on (#1480), it quickens and
// swells a little on the strong beats of what MixMusic hears.

import (
	"image"
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/coverwash"
)

// The frames a second the ground moves at, and the slower ones on phones,
// tablets and TVs, and without a GPU. Each has the whole window drawn again,
// which is what the ground costs. It looks as smooth at these as at the
// display's rate: from one frame to the next, a pixel changes by a level or two
// of 255, and by some 35 at most, under covers of the strongest colours. A beat
// that swells it moves it further, so for as long as one does, a seventh of a
// second, it has more: about beatRate, or beatRateSlim there. A display shows
// a whole number of its refreshes to a frame: of movingRate, one of 60 or 120 a
// second shows 30, and one of 50 or 75 shows 25. Windows shows a few more, as a
// frame there comes half a refresh early.
const (
	movingRate     = 25
	movingRateSlim = 20
	beatRate       = 60
	beatRateSlim   = 30
)

// slowW and slowH are the size, in pixels, of the frames worked out on the
// processor: the ground has no detail that more would show.
const slowW, slowH = 160, 90

// bakedCover is a cover baked for the moving ground: its pixels, and the
// bitmap of them that the shaders read.
type bakedCover struct {
	img *image.RGBA
	bmp *ui.Bitmap
}

func newBakedCover(img *image.RGBA) *bakedCover {
	return &bakedCover{img: img, bmp: ui.NewBitmap(img)}
}

// movingGround is what a moving ground keeps from frame to frame. The zero
// movingGround has no cover to show.
type movingGround struct {
	clock coverwash.Clock
	beats audio.Beats
	// cur is the cover shown, and prev the one it fades in over since at,
	// nil once it has.
	cur, prev *bakedCover
	at        time.Time
	// dark is whether the theme it shows in is dark (in).
	dark bool
	// step is when the frame shown is of (pace).
	step time.Time
	// drawn is the frame that canvas holds, on a GPU, or slow, without one:
	// the parts of a window that show one ground draw it once.
	drawn  coverwash.View
	canvas *ui.Canvas
	slow   *ui.Bitmap
	pixels *image.RGBA
}

// in has the ground show in a theme, dark or light: as it goes from one to
// the other, the cover shown, which the theme's text doesn't read on, goes.
func (g *movingGround) in(dark bool) {
	if g.dark != dark {
		g.clear()
		g.dark = dark
	}
}

// show has c fade in from now over the cover shown, at once while still is
// set. A nil c, a cover that loads, leaves the one shown. One that comes
// while another fades in starts from what shows of the two.
func (g *movingGround) show(c *bakedCover, now time.Time, still bool) {
	if still {
		g.prev = nil
	}
	switch {
	case c == nil, c == g.cur:
		return
	case g.cur == nil, still:
		g.prev = nil
	case g.prev != nil && g.mix(now) < 1:
		g.prev = newBakedCover(coverwash.Blend(g.prev.img, g.cur.img, g.mix(now)))
	default:
		g.prev = g.cur
	}
	g.cur, g.at = c, now
}

// clear has the ground show no cover, as for a song without one.
func (g *movingGround) clear() { g.cur, g.prev = nil, nil }

// mix is how much of the cover shown has faded in at now, from 0 to 1.
func (g *movingGround) mix(now time.Time) float32 {
	if g.prev == nil {
		return 1
	}
	return coverwash.Mix(now.Sub(g.at))
}

// paint paints the ground, which has a cover to show, on r, and asks for
// its next frame while it moves: while moves is set, as it eases to a stop
// after, and as a cover fades in. While still is set, it holds as it is.
// While it moves, it follows the beats that hit tells, unless hit is nil
// (groundBeats).
func (g *movingGround) paint(p *ui.Painter, r ui.Rect, look coverwash.Look, hit func(*audio.Beats) bool, moves, still bool) {
	gpu := groundOnGPU(p)
	if still {
		g.step = p.Now()
		g.clock.Hold(g.step)
	} else if g.pace(p.Now(), g.fps(gpu)) {
		g.clock.Step(g.step, moves)
		if moves && hit != nil && hit(&g.beats) {
			g.clock.Beat()
		}
	}
	v := coverwash.View{From: g.cur.img, To: g.cur.img, Mix: g.mix(g.step), Time: g.clock.Time(), Zoom: g.clock.Zoom(), Look: look}
	if v.Mix >= 1 {
		g.prev = nil
	} else {
		v.From = g.prev.img
	}
	if gpu {
		p.Image(g.onGPU(p, r, v), r, ui.FillBox)
	} else {
		p.Image(g.onCPU(v), r, ui.FillBox)
	}
	if !still && (moves || g.clock.Moving()) || g.prev != nil {
		askFrames(p, g.fps(gpu))
	}
}

// pace brings step to now, fps times a second at most, and tells whether it
// did: what else moves in the window, as the seek bar does, paints it as
// often as the display shows, and the ground keeps its frame between its own.
func (g *movingGround) pace(now time.Time, fps float32) bool {
	// Half: a display has a whole number of its refreshes to a frame, and
	// MyGo asks for one half a refresh early, which Windows shows at once: of
	// 25 a second, one of 60 has them every 25 ms, and one of 72 every 21. A
	// beat's frames need a little more, or a display of 120 a second, which
	// shows one at every other refresh, would have one at each.
	share := 0.5
	if g.clock.Rising() {
		share = 0.55
	}
	least := time.Duration(share / float64(fps) * float64(time.Second))
	since := now.Sub(g.step)
	if since >= 0 && since < least {
		return false
	}
	g.step = now
	return true
}

// fps is how many frames a second the ground has now: more while a beat
// swells it.
func (g *movingGround) fps(gpu bool) float32 {
	switch slim := onPhone || !gpu; {
	case g.clock.Rising() && slim:
		return beatRateSlim
	case g.clock.Rising():
		return beatRate
	case slim:
		return movingRateSlim
	}
	return movingRate
}

// groundBeats is what tells a moving ground the beats of what plays, nil
// where it doesn't follow them.
func (s *shell) groundBeats() func(*audio.Beats) bool {
	if !s.set.GroundBeat {
		return nil
	}
	return func(b *audio.Beats) bool { return heardBeat(s, b) }
}

// heardBeat has b follow what MixMusic hears, and tells whether a beat hit
// since b last did: never where it hears nothing, as of a Spotify device
// elsewhere. It is a variable for tests, which play no sound.
var heardBeat = func(s *shell, b *audio.Beats) bool { return s.svc.Player.Beat(b) }

// groundOnGPU tells whether p draws on a GPU, which the shader needs to be
// fast. It is a variable for tests, whose windows draw on none.
var groundOnGPU = (*ui.Painter).Accelerated

// onCPU is v, worked out on the processor.
func (g *movingGround) onCPU(v coverwash.View) *ui.Bitmap {
	g.canvas = nil // of a GPU that went away
	if g.pixels == nil {
		g.pixels = image.NewRGBA(image.Rect(0, 0, slowW, slowH))
	}
	if g.slow == nil || g.drawn != v {
		v.Frame(g.pixels)
		if g.slow == nil {
			g.slow = ui.NewBitmap(g.pixels)
		} else {
			g.slow.Update(g.pixels)
		}
		g.drawn = v
	}
	return g.slow
}

// onGPU is v, for r, drawn by the shader.
func (g *movingGround) onGPU(p *ui.Painter, r ui.Rect, v coverwash.View) *ui.Bitmap {
	g.slow, g.pixels = nil, nil // from before there was a GPU
	w, h := movingCanvas(r.W*p.Scale()), movingCanvas(r.H*p.Scale())
	if g.canvas != nil {
		if cw, ch := g.canvas.Size(); cw != w || ch != h {
			g.canvas = nil
		}
	}
	if g.canvas == nil || g.drawn != v {
		if g.canvas == nil {
			g.canvas = ui.NewCanvas(w, h)
		}
		from := g.cur.bmp
		if g.prev != nil {
			from = g.prev.bmp
		}
		fx, e := movingShader(), v.Look.Edge
		fx.values.Float(fx.time, float32(v.Time)).Float(fx.mix, v.Mix).Float(fx.zoom, float32(v.Zoom)).Float(fx.scrim, v.Look.Scrim).Float(fx.foot, v.Look.Foot).
			Vec3(fx.edge, float32(e.R)/255, float32(e.G)/255, float32(e.B)/255).
			Float(fx.grain, float32(math.Mod(math.Floor(v.Time*60), 1024))).
			Float(fx.strength, v.Look.Strength()).Float(fx.saturation, v.Look.Saturation())
		g.canvas.Draw(p, func(cp *ui.Painter) {
			fx.wash.Draw(cp, ui.Rect{W: float32(w), H: float32(h)}, shader.Options{Values: fx.values, Images: [4]*ui.Bitmap{from, g.cur.bmp}})
		})
		g.drawn = v
	}
	return g.canvas.Bitmap()
}

// movingCanvas is how many pixels the canvas has along a side of the ground
// of px pixels: a quarter, in steps, so that a window resized makes few.
func movingCanvas(px float32) int {
	const step = 32
	return max(int(math.Ceil(float64(px)/4/step)), 1) * step
}

// movingFx is the ground's shader, and its variables.
type movingFx struct {
	wash                                      *shader.Shader
	values                                    *shader.Values
	time, mix, zoom, scrim, foot, edge, grain shader.Uniform
	strength, saturation                      shader.Uniform
}

// movingShader compiles the ground's shader the first time one shows.
var movingShader = sync.OnceValue(func() *movingFx {
	wash := shader.MustCompile(coverwash.Shader)
	fx := &movingFx{
		wash: wash, values: wash.NewValues(),
		time: wash.Uniform("Time"), mix: wash.Uniform("Mix"), zoom: wash.Uniform("Zoom"), scrim: wash.Uniform("Scrim"), foot: wash.Uniform("Foot"),
		edge: wash.Uniform("Edge"), grain: wash.Uniform("Grain"), strength: wash.Uniform("Strength"), saturation: wash.Uniform("Saturation"),
	}
	fx.values.Float(wash.Uniform("Vignette"), coverwash.Vignette).Float(wash.Uniform("Dither"), coverwash.Dither)
	return fx
})
