package main

// Hover reveal for truncated single-line text in the queue (long track titles
// and artist lines).
//
// Controlled by Settings › Appearance › Long titles on hover
// (settings.LongTitles):
//   - "tooltip" (default): attaches MyGo's Tooltip when Element.Truncated
//     reports the text was cut with an ellipsis.
//   - "scroll": on hover, pauses briefly, scrolls the text once across to
//     reveal the clipped tail and back to the start inside a Draw closure
//     (repainting from p.Now() without rebuilding the view), then stops until
//     the pointer leaves and returns. Falls back to "tooltip" while
//     s.still(c) is true (Reduced motion or lighter effects on battery).
//   - "off": leaves truncated text clipped with an ellipsis and does nothing
//     on hover.

import (
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
)

const (
	marqueeStartPause  = 350 * time.Millisecond
	marqueeEndPause    = 900 * time.Millisecond
	marqueeForwardRate = float64(42) // DIPs per second scrolling toward the tail
	marqueeReturnRate  = float64(68) // DIPs per second returning to the start
	marqueeTailPad     = float32(10) // breathing room past the final glyph
)

type marqueeKey struct {
	text   string
	family string
	size   float32
	weight int
	rtl    bool
}

// marqueeLine keeps per-element hover timing and the cached unwrapped text
// layout for an actively hovered queue line.
type marqueeLine struct {
	since time.Time
	key   marqueeKey
	tl    *ui.TextLayout
	width float32
	lineX float32
	rtl   bool
}

func (m *marqueeLine) layout(key marqueeKey) *ui.TextLayout {
	if m.tl != nil && m.key == key {
		return m.tl
	}
	if m.key.text != key.text {
		m.since = time.Time{}
	}
	m.key = key
	look := style.Of(style.Font(key.family), style.FontSize(key.size), style.FontWeight(style.Weight(key.weight)))
	m.tl = ui.ShapeRichTextWith([]ui.Span{{Text: key.text}}, look, ui.TextShape{RTL: key.rtl})
	m.width = m.tl.Width
	m.lineX, m.rtl = 0, false
	if lines := m.tl.Lines; len(lines) > 0 {
		m.width = lines[0].Width
		m.lineX = lines[0].X
		m.rtl = lines[0].RTL
	}
	return m.tl
}

// longTitlesMode returns the configured hover behavior for truncated track
// titles in the queue.
func (s *shell) longTitlesMode() string {
	switch s.set.LongTitles {
	case settings.LongTitlesScroll:
		return settings.LongTitlesScroll
	case settings.LongTitlesOff:
		return settings.LongTitlesOff
	default:
		return settings.LongTitlesTooltip
	}
}

// marqueeOffset computes the horizontal offset (in [0, overflow]) at elapsed
// time for a single hover pass: initial pause at 0, eased glide to overflow,
// end pause at overflow, eased glide back to 0, then rest at 0. It returns
// whether the text is actively gliding (moving -> p.AnimationFrame) or
// waiting for the next phase (wait > 0 -> p.After(wait)). Both are false/0
// once the pass finishes or when overflow <= 0.
func marqueeOffset(overflow float32, elapsed time.Duration) (offset float32, moving bool, wait time.Duration) {
	if overflow <= 0 {
		return 0, false, 0
	}
	if elapsed < 0 {
		elapsed = 0
	}
	fwd := time.Duration(float64(overflow) / marqueeForwardRate * float64(time.Second))
	ret := time.Duration(float64(overflow) / marqueeReturnRate * float64(time.Second))
	endStart := marqueeStartPause + fwd
	retStart := endStart + marqueeEndPause
	done := retStart + ret
	switch {
	case elapsed < marqueeStartPause:
		return 0, false, marqueeStartPause - elapsed
	case elapsed < endStart:
		p := float64(elapsed-marqueeStartPause) / float64(fwd)
		eased := 0.5 - 0.5*math.Cos(math.Pi*p)
		return overflow * float32(eased), true, 0
	case elapsed < retStart:
		return overflow, false, retStart - elapsed
	case elapsed < done:
		p := float64(elapsed-retStart) / float64(ret)
		eased := 0.5 - 0.5*math.Cos(math.Pi*p)
		return overflow * float32(1-eased), true, 0
	default:
		return 0, false, 0
	}
}

// hoverScrollText renders single-line text without a Clip wrapper when idle,
// revealing truncated queue text on hover according to settings.LongTitles.
// In "tooltip" mode (and in "scroll" mode while s.still() is true), it sets
// MyGo's Tooltip while the text is truncated. In "scroll" mode, hovering
// (hovered, a function of the signals the row's hover sets, nil for never)
// paints the text inside a Draw closure that shifts it across once using
// p.Now() and asks for no more frames once it returns to the start.
func (s *shell) hoverScrollText(key, text string, size float32, weight int, color style.Color, hovered func() bool) {
	ui.DynamicOn(func() string {
		s.prefs.Get()
		if mode := s.longTitlesMode(); mode != settings.LongTitlesScroll || !s.still() {
			return mode
		}
		return settings.LongTitlesTooltip
	}, func(mode string) { s.hoverTextAs(mode, key, text, size, weight, color, hovered) })
}

// hoverTextAs is hoverScrollText in mode, one of the settings' LongTitles.
func (s *shell) hoverTextAs(mode, key, text string, size float32, weight int, color style.Color, hovered func() bool) {
	c := ui.Current()
	t := ui.Text(text).Key("mq-"+key).Style(style.FontSize(size), style.SingleLine(true), style.MinWidth(0))
	if weight > 0 {
		t.Style(style.FontWeight(style.Weight(weight)))
	}
	// Whether the pointer can hover, read once: the window is made again
	// as a mouse comes or goes on a tablet.
	if text == "" || onPhone || ui.Untrack(c.Preferences).NoHover || hovered == nil && mode == settings.LongTitlesScroll {
		t.Style(style.TextColor(color))
		return
	}
	if mode != settings.LongTitlesScroll {
		t.Style(style.TextColor(color))
		if mode == settings.LongTitlesTooltip {
			cut := t.Truncated()
			t.Tooltip(func() string {
				if cut.Get() {
					return text
				}
				return ""
			})
		}
		return
	}
	st := &marqueeLine{}
	// The text is painted by the draw below while it is hovered.
	t.Style(style.TextColor(func() style.Color {
		if hovered() {
			return color.Alpha(0)
		}
		return color
	}))
	single := text
	if i := strings.IndexAny(single, "\r\n"); i >= 0 {
		single = single[:i]
	}
	dir := lineWay()
	mkey := marqueeKey{text: single, family: s.lk.body, size: size, weight: weight, rtl: dir == ui.RightToLeft}
	ui.Effect(func() {
		hovered()
		t.Repaint()
	})
	t.Draw(func(p *ui.Painter, r ui.Rect) {
		if !hovered() {
			st.since = time.Time{}
			st.tl = nil
			return
		}
		tl := st.layout(mkey)
		rtl := mkey.rtl || st.rtl
		if r.W <= 0 || st.width <= r.W+0.5 {
			st.since = time.Time{}
			x := r.X - st.lineX
			if rtl {
				x = r.X + r.W - st.width - st.lineX
			}
			p.Text(tl, x, r.Y, color)
			return
		}
		now := p.Now()
		if st.since.IsZero() {
			st.since = now
		}
		overflow := st.width - r.W + marqueeTailPad
		offset, moving, wait := marqueeOffset(overflow, now.Sub(st.since))
		if moving {
			p.AnimationFrame()
		} else if wait > 0 {
			p.RepaintAfter(wait)
		}
		x := r.X - st.lineX - offset
		if rtl {
			x = r.X + r.W - st.width - st.lineX + offset
		}
		// Clip horizontally to the slot while keeping vertical headroom for
		// tall diacritics (as in Thai or Vietnamese) and descenders.
		reach := size
		p.Clip(ui.Rect{X: r.X, Y: r.Y - reach, W: r.W, H: r.H + 2*reach}, 0, func() {
			p.Text(tl, x, r.Y, color)
		})
	})
}
