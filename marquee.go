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

type marqueeLocalKey struct{}

type marqueeKey struct {
	text string
	font ui.Font
	dir  ui.Direction
	lang string
}

// TODO(mygo 1.0): a *ui.TextLayout is made by ui.ShapeText(s, style, width) (p.ShapeText in a Draw) and painted with p.Text(l, x, y, color); its Width, Height and Lines are fields, Caret and CaretAt return (x, y, h), IndexAt and PositionAt take (x, y), and its offsets count runes, not UTF-16 units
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

// TODO(mygo 1.0): a *ui.TextLayout is made by ui.ShapeText(s, style, width) (p.ShapeText in a Draw) and painted with p.Text(l, x, y, color); its Width, Height and Lines are fields, Caret and CaretAt return (x, y, h), IndexAt and PositionAt take (x, y), and its offsets count runes, not UTF-16 units
func (m *marqueeLine) layout(key marqueeKey) *ui.TextLayout {
	if m.tl != nil && m.key == key {
		return m.tl
	}
	if m.key.text != key.text {
		m.since = time.Time{}
	}
	m.key = key
	// TODO(mygo 1.0): ui.ShapeRichTextWith takes style attributes in place of a ui.Font in 1.0: s.Of(s.Font(family), s.FontSize(size), s.FontWeight(weight), s.Italic(…), s.FontFeatures(…), s.LineHeight(…))
	m.tl = ui.ShapeRichTextWith([]ui.Span{{Text: key.text}}, key.font, ui.TextShape{Direction: key.dir})
	m.width, _ = m.tl.Size()
	m.lineX, m.rtl = 0, false
	if lines := m.tl.Lines(); len(lines) > 0 {
		m.width = lines[0].Rect.W
		m.lineX = lines[0].Rect.X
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
// In "tooltip" mode (and in "scroll" mode while s.still(c) is true), it sets
// MyGo's Tooltip when the previous frame truncated the text. In "scroll" mode,
// hovering paints the text inside a Draw closure that shifts it across once
// using p.Now() and asks for no more frames once it returns to the start.
func (s *shell) hoverScrollText(key, text string, size float32, weight int, color style.Color, hovered bool) {
	c := ui.Current()
	t := ui.Text(text).Key("mq-"+key).Style(style.FontSize(size), style.TextColor(color), style.SingleLine(true), style.MinWidth(0))
	if weight > 0 {
		// TODO(mygo 1.0): .FontWeight is an attribute now: put s.FontWeight(…) in the element's Style, given a signal or a function of the state
		t.FontWeight(weight)
	}
	if text == "" || onPhone || c.Preferences().NoHover {
		return
	}
	mode := s.longTitlesMode()
	if mode == settings.LongTitlesScroll && s.still() {
		mode = settings.LongTitlesTooltip
	}
	// TODO(mygo 1.0): ui.Local is gone: make the state in the component with ui.NewSignal, and clean up with ui.OnCleanup
	st := ui.Local(t, marqueeLocalKey{}, func() marqueeLine { return marqueeLine{} })
	if mode != settings.LongTitlesScroll {
		st.since = time.Time{}
		st.tl = nil
		// TODO(mygo 1.0): .Truncated() returns a ui.Reader[bool] in 1.0: read it with Get in a binding
		if mode == settings.LongTitlesTooltip && t.Truncated() {
			t.Tooltip(text)
		}
		return
	}
	if !hovered {
		st.since = time.Time{}
		st.tl = nil
		return
	}
	single := text
	if i := strings.IndexAny(single, "\r\n"); i >= 0 {
		single = single[:i]
	}
	font := ui.Font{Family: s.lk.body, Size: size, Weight: weight}
	dir := c.Direction()
	mkey := marqueeKey{text: single, font: font, dir: dir, lang: c.Locale()}
	// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Font is an attribute now: put s.Font(…) in the element's Style, given a signal or a function of the state
	t.Font(font.Family).TextColor(color.Alpha(0)).Draw(func(p *ui.Painter, r ui.Rect) {
		tl := st.layout(mkey)
		rtl := dir == ui.RightToLeft || st.rtl
		if r.W <= 0 || st.width <= r.W+0.5 {
			st.since = time.Time{}
			x := r.X - st.lineX
			if rtl {
				x = r.X + r.W - st.width - st.lineX
			}
			p.TextLayout(tl, x, r.Y, color)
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
			p.TextLayout(tl, x, r.Y, color)
		})
	})
}
