package main

// Smooth hover-scrolling marquee for truncated single-line text (e.g. long
// track titles and artist lines in the queue panel and compact shelf rows).
// When not hovered, when text already fits, or when reduced motion is enabled,
// text renders as a normal SingleLine with ellipsis and schedules zero frames.

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	marqueeStartPause  = 350 * time.Millisecond
	marqueeEndPause    = 900 * time.Millisecond
	marqueeResetPause  = 600 * time.Millisecond
	marqueeForwardRate = float64(42) // DIPs per second scrolling toward the tail
	marqueeReturnRate  = float64(68) // DIPs per second returning to the start
	marqueeTailPad     = float32(10) // breathing room past the final glyph
)

// marqueeState tracks when each currently hovered overflowing text began its
// hover so the scroll pauses briefly, glides smoothly, and resets on leave.
type marqueeState struct {
	since map[string]time.Time
	seen  map[string]time.Time
}

func (m *marqueeState) clear(key string) {
	delete(m.since, key)
	delete(m.seen, key)
}

func (m *marqueeState) start(key string, now time.Time) time.Time {
	if m.since == nil {
		m.since = map[string]time.Time{}
		m.seen = map[string]time.Time{}
	}
	// Evict keys for rows that disappeared while hovered (e.g. removed from queue).
	for k, at := range m.seen {
		if k != key && now.Sub(at) > 5*time.Second {
			delete(m.since, k)
			delete(m.seen, k)
		}
	}
	m.seen[key] = now
	if t, ok := m.since[key]; ok {
		return t
	}
	m.since[key] = now
	return now
}

// marqueeOffset computes the horizontal offset (in [0, overflow]) at elapsed
// time, returning whether the text is actively gliding (true -> AnimationFrame)
// or pausing (false -> After(wait)).
func marqueeOffset(overflow float32, elapsed time.Duration) (offset float32, moving bool, wait time.Duration) {
	if overflow <= 0 || elapsed <= 0 {
		return 0, false, marqueeStartPause
	}
	fwd := time.Duration(float64(overflow) / marqueeForwardRate * float64(time.Second))
	ret := time.Duration(float64(overflow) / marqueeReturnRate * float64(time.Second))
	cycle := marqueeStartPause + fwd + marqueeEndPause + ret + marqueeResetPause
	if cycle <= 0 {
		return 0, false, 0
	}
	t := elapsed % cycle
	switch {
	case t < marqueeStartPause:
		return 0, false, marqueeStartPause - t
	case t < marqueeStartPause+fwd:
		p := float64(t-marqueeStartPause) / float64(max(fwd, time.Nanosecond))
		// Smoothstep easing at start/end of the glide feels gentler than hard linear starts.
		eased := 0.5 - 0.5*math.Cos(math.Pi*p)
		return overflow * float32(eased), true, 0
	case t < marqueeStartPause+fwd+marqueeEndPause:
		return overflow, false, marqueeStartPause + fwd + marqueeEndPause - t
	case t < marqueeStartPause+fwd+marqueeEndPause+ret:
		p := float64(t-marqueeStartPause-fwd-marqueeEndPause) / float64(max(ret, time.Nanosecond))
		eased := 0.5 - 0.5*math.Cos(math.Pi*p)
		return overflow * float32(1-eased), true, 0
	default:
		return 0, false, cycle - t
	}
}

// hoverScrollText renders single-line text clipped to the available width of
// its parent flex Row (Grow(1), MinWidth(0)). While hovered, if the measured
// natural width exceeds the slot width and motion is allowed, it smoothly
// scrolls to reveal the clipped tail and returns on leave.
func (s *shell) hoverScrollText(c *ui.Context, key, text string, size float32, weight int, color ui.Color, hovered bool) {
	slot := ui.Box(c.Key("mq-" + key)).Shrink(1).MinWidth(0).Clip()
	if !hovered || text == "" || c.Preferences().ReduceMotion {
		s.marquee.clear(key)
		slot.Children(func() {
			t := ui.Text(c, text).FontSize(size).TextColor(color).SingleLine().MinWidth(0)
			if weight > 0 {
				t.FontWeight(weight)
			}
		})
		return
	}
	boxW := slot.LayoutBounds().W
	if boxW <= 0 {
		boxW = slot.Bounds().W
	}
	textW, _ := c.MeasureText(0, ui.Span{Text: text, Size: size, Weight: weight})
	overflow := textW - boxW + marqueeTailPad
	if boxW <= 0 || textW <= boxW+1 {
		s.marquee.clear(key)
		slot.Children(func() {
			t := ui.Text(c, text).FontSize(size).TextColor(color).SingleLine().MinWidth(0)
			if weight > 0 {
				t.FontWeight(weight)
			}
		})
		return
	}
	since := s.marquee.start(key, c.Now())
	offset, moving, wait := marqueeOffset(overflow, c.Now().Sub(since))
	if moving {
		c.AnimationFrame()
	} else if wait > 0 {
		c.After(wait)
	}
	dx := -offset
	if c.Direction() == ui.RightToLeft {
		dx = offset
	}
	slot.Children(func() {
		t := ui.Text(c, text).FontSize(size).TextColor(color).NoWrap().Width(textW + 4).Shrink(0)
		if weight > 0 {
			t.FontWeight(weight)
		}
		if dx != 0 {
			t.Translate(dx, 0)
		}
	})
}
