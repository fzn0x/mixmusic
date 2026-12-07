package main

// Smooth hover-scrolling marquee and floating full-text tooltip for truncated
// single-line text (e.g. long track titles and artist lines in the queue panel
// and compact shelf rows).
//
// Controlled by Settings › Appearance › Long titles on hover (settings.LongTitles):
//   - "scroll" (default): pauses briefly with an ellipsis, then smoothly glides
//     the text with soft edge fades to reveal the clipped tail and returns.
//     Honored even when Windows desktop window animations (ReduceMotion) are off
//     so users can still read compressed track names on hover.
//   - "tooltip": shows a crisp bordered floating tooltip card over the row with
//     the full wrapped title and subtitle.
//   - "off": leaves truncated text clipped with an ellipsis and zero extra frames.

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
)

const (
	marqueeStartPause  = 350 * time.Millisecond
	marqueeEndPause    = 900 * time.Millisecond
	marqueeResetPause  = 600 * time.Millisecond
	marqueeForwardRate = float64(42) // DIPs per second scrolling toward the tail
	marqueeReturnRate  = float64(68) // DIPs per second returning to the start
	marqueeTailPad     = float32(10) // breathing room past the final glyph
	marqueeFadeWidth   = float32(12) // soft edge fade width while actively scrolled
	marqueeShrinkSlack = float32(56) // re-check margin when hover reveals an action button (e.g. remove ×)
)

// marqueeState tracks per-item hover timing so truncated text pauses briefly,
// glides smoothly, re-checks post-layout width on hover-enter, arms dynamic
// tooltips on frame 1, and resets cleanly on leave.
type marqueeState struct {
	since     map[string]time.Time
	seen      map[string]time.Time
	rechecked map[string]bool
	tipArmed  map[string]bool
}

func (m *marqueeState) clear(key string) {
	delete(m.since, key)
	delete(m.seen, key)
	delete(m.rechecked, key)
}

func (m *marqueeState) clearTip(key string) {
	delete(m.tipArmed, key)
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
			delete(m.rechecked, k)
		}
	}
	m.seen[key] = now
	if t, ok := m.since[key]; ok {
		return t
	}
	m.since[key] = now
	return now
}

func (m *marqueeState) needsRecheck(key string) bool {
	if m.rechecked[key] {
		return false
	}
	if m.rechecked == nil {
		m.rechecked = map[string]bool{}
	}
	if len(m.rechecked) > 64 {
		clear(m.rechecked)
	}
	m.rechecked[key] = true
	return true
}

func (m *marqueeState) armTip(key string) bool {
	if m.tipArmed[key] {
		return false
	}
	if m.tipArmed == nil {
		m.tipArmed = map[string]bool{}
	}
	if len(m.tipArmed) > 64 {
		clear(m.tipArmed)
	}
	m.tipArmed[key] = true
	return true
}

// longTitlesMode returns the active hover behavior for truncated track titles.
func (s *shell) longTitlesMode() string {
	switch s.set.LongTitles {
	case settings.LongTitlesTooltip:
		return settings.LongTitlesTooltip
	case settings.LongTitlesOff:
		return settings.LongTitlesOff
	default:
		return settings.LongTitlesScroll
	}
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

// hoverScrollText renders single-line text clipped inside its parent flex Row
// and reports whether text overflows its laid-out slot while hovered.
// In "scroll" mode, hovering keeps the clean ellipsis during the initial pause
// and then glides smoothly with soft edge fades; in "tooltip" mode, callers
// display truncatedTooltip on the hovered row; in "off" mode, text stays static.
func (s *shell) hoverScrollText(c *ui.Context, key, text string, size float32, weight int, color ui.Color, hovered bool) bool {
	slot := ui.Box(c.Key("mq-" + key)).Shrink(1).MinWidth(0).Clip()
	ellipsis := func() {
		slot.Children(func() {
			t := ui.Text(c, text).FontSize(size).TextColor(color).SingleLine().MinWidth(0)
			if weight > 0 {
				t.FontWeight(weight)
			}
		})
	}
	mode := s.longTitlesMode()
	if !hovered || text == "" || mode == settings.LongTitlesOff {
		s.marquee.clear(key)
		ellipsis()
		return false
	}
	boxW := slot.LayoutBounds().W
	if boxW <= 0 {
		boxW = slot.Bounds().W
	}
	textW, _ := c.MeasureText(0, ui.Span{Text: text, Size: size, Weight: weight})
	if boxW <= 0 || textW <= boxW+1 {
		delete(s.marquee.since, key)
		delete(s.marquee.seen, key)
		// On hover-enter, revealing an inline button (like Queue's remove ×)
		// shrinks the slot after this frame lays out. Re-measure once so titles
		// that only truncate while hovered still scroll or show a tooltip.
		if (boxW <= 0 || textW > boxW-marqueeShrinkSlack) && s.marquee.needsRecheck(key) {
			c.AnimationFrame()
		}
		ellipsis()
		return false
	}
	if mode == settings.LongTitlesTooltip {
		delete(s.marquee.since, key)
		delete(s.marquee.seen, key)
		ellipsis()
		return true
	}
	overflow := textW - boxW + marqueeTailPad
	since := s.marquee.start(key, c.Now())
	offset, moving, wait := marqueeOffset(overflow, c.Now().Sub(since))
	if moving {
		c.AnimationFrame()
	} else if wait > 0 {
		c.After(wait)
	}
	if offset <= 0.01 {
		ellipsis()
		return true
	}
	rtl := c.Direction() == ui.RightToLeft
	dx := -offset
	if rtl {
		dx = offset
	}
	if f := min(marqueeFadeWidth/boxW, 0.14); f > 0.01 {
		opaque := ui.RGB(0, 0, 0)
		fadeStart := offset > 0.5
		fadeEnd := offset < overflow-marqueeTailPad*0.5
		fadeLeft, fadeRight := fadeStart, fadeEnd
		if rtl {
			fadeLeft, fadeRight = fadeEnd, fadeStart
		}
		var stops []ui.GradientStop
		if fadeLeft {
			stops = append(stops, ui.GradientStop{Color: ui.Transparent, At: 0}, ui.GradientStop{Color: opaque, At: f})
		} else {
			stops = append(stops, ui.GradientStop{Color: opaque, At: 0})
		}
		if fadeRight {
			stops = append(stops, ui.GradientStop{Color: opaque, At: 1 - f}, ui.GradientStop{Color: ui.Transparent, At: 1})
		} else {
			stops = append(stops, ui.GradientStop{Color: opaque, At: 1})
		}
		slot.MaskLinearGradient(ui.LinearGradient{Angle: 90, Stops: stops})
	}
	slot.Children(func() {
		t := ui.Text(c, text).FontSize(size).TextColor(color).NoWrap().Width(textW + 4).Shrink(0)
		if weight > 0 {
			t.FontWeight(weight)
		}
		t.Translate(dx, 0)
	})
	return true
}

// truncatedTooltip attaches a floating bordered tooltip card showing the full
// wrapped title (and optional muted subtitle) when hovering a truncated track
// row in LongTitlesTooltip mode.
func (s *shell) truncatedTooltip(c *ui.Context, key string, anchor ui.Element, title, subtitle string, active bool) {
	if !active || s.longTitlesMode() != settings.LongTitlesTooltip || title == "" {
		s.marquee.clearTip(key)
		return
	}
	// MyGo promotes e.tip -> st.tip when finalizing the frame; schedule one
	// immediate follow-up frame on hover-enter so showTooltip arms its delay
	// timer even if the pointer stops moving immediately.
	if s.marquee.armTip(key) {
		c.AnimationFrame()
	}
	k := &s.lk
	ui.TooltipBase(c, anchor, func(tip ui.Element) {
		tip.MaxWidth(360).Padding(8, 12).Radius(k.radiusSm).
			Background(k.raised).Border(1, k.border).
			Shadow(0, 6, 20, -4, ui.RGBA(0, 0, 0, 0.45))
		tip.AttachTo(anchor, ui.AnchorTop, ui.AnchorBottom).Margin(0, 0, 6, 0)
		tip.Children(func() {
			ui.Column(c).Gap(2).Children(func() {
				ui.Text(c, title).FontSize(k.smallSize()).FontWeight(500).TextColor(k.text).LineHeight(1.35)
				if subtitle != "" {
					ui.Text(c, subtitle).FontSize(k.captionSize()).TextColor(k.muted).LineHeight(1.3)
				}
			})
		})
	})
}
