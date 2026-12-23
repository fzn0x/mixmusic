package main

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// The panel's motion: it grows from the housing, and shrinks back, its
// contents fading in once it grows.
var (
	notchGrow   = ui.Animation{Duration: 240 * time.Millisecond, Ease: ui.EaseOut}
	notchShrink = ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseInOut}
	notchFadeIn = ui.Animation{Duration: 160 * time.Millisecond, Delay: 60 * time.Millisecond}
	notchFade   = ui.Animation{Duration: 100 * time.Millisecond}
)

// The colours of the player around the notch: black with white text,
// whatever the theme, as it extends the camera housing.
var (
	notchBlack = style.RGB(0, 0, 0)
	notchWhite = style.RGB(255, 255, 255)
	notchMuted = style.RGBA(255, 255, 255, 0.6)
	// notchClear is the white of the contents faded out: its hue stays
	// as AnimateColor fades it in.
	notchClear = style.RGBA(255, 255, 255, 0)
	notchTheme = func() *ui.Theme {
		t := *ui.DarkTheme()
		t.Background = style.Transparent
		t.Text, t.TextMuted = notchWhite, notchMuted
		t.Accent, t.AccentHover, t.AccentPressed, t.AccentText = notchWhite, notchWhite, notchMuted, notchBlack
		// White while another app has the keyboard, as it mostly does.
		t.InactiveAccent = notchWhite
		t.Focus = notchWhite
		t.Font, t.FontSize = "", 13
		return &t
	}()
	// notchCollapse is the arrow that closes the panel, in the small
	// cover's place.
	notchCollapse = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="square" stroke-linejoin="miter"><path d="M5.5 14.5 12 8l6.5 6.5"/></svg>`))
)

// notchHost is what the system does for the window around the notch
// beside MyGo: AppKit's part on macOS (notch_darwin.go).
type notchHost interface {
	// keyboard gives the window the keyboard, as the panel opens, or gives
	// it back to the app the user was in, as it closes. It returns at once.
	keyboard(take bool)
	// close undoes what the host set up, as the window closes.
	close()
}

// notch is the player around the notch (#46): a window of its own, with a
// shell of its own, as the mini player has. Compact, it widens the camera
// housing with the cover and bars that move with the music; open, a panel
// grows down from it with the player and the lyrics.
type notch struct {
	s       *shell
	housing housing
	host    notchHost
	// place moves and sizes the window, after the frame.
	place func(mygo.Rectangle)
	// open is set while the panel is open, or opening; big while the
	// window has the open size, from the panel's opening until it shrank
	// back.
	open, big bool
	// away closes the open panel once the pointer stayed away.
	away countdown
	// keyFocus is set when a control of the panel showed the keyboard's
	// focus in the frame before, which keeps the panel open.
	keyFocus bool
	// seeking and seekTo are the progress bar while the user drags it.
	seeking bool
	seekTo  float64
	// artOf is the track whose artwork artURL is.
	artOf, artURL string
}

// notchArtPixels is the size the covers load at: the large cover's, at
// twice its points, as the screens with a notch have.
const notchArtPixels = 128

// OpenNotch opens the player around the notch of a MacBook's screen, or
// returns nil where no screen has a camera housing: other Macs, external
// displays, a closed lid, Windows and Linux.
func OpenNotch(a *app.App) *mygo.Window {
	h, ok := findHousing()
	if !ok || a.GoPlayer() == nil {
		return nil
	}
	registerFonts()
	n := &notch{s: newShell(a, a.GoPlayer()), housing: h}
	r := h.compact()
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:  locales.NotchPanelWindowTitle(),
		X:      r.X,
		Y:      r.Y,
		Width:  r.Width,
		Height: r.Height,
		// Shown once AppKit has it over the menu bar.
		Hidden:        true,
		Panel:         true,
		Frameless:     true,
		Transparent:   true,
		DisableResize: true,
		DisableMove:   true,
		DisableShadow: true,
		Content:       ui.View(n.view),
	})
	n.s.attach(win)
	n.host = newNotchHost(win)
	// After the frame, as closing a window is (#37), and in the order
	// asked: a panel opened as it shrinks back gets the open size last.
	n.place = func(r mygo.Rectangle) { mygo.App.WhenReady(func() { win.SetBounds(r) }) }
	win.SetBounds(r)
	win.SetVisibleOnAllWorkspaces(true)
	n.s.follow(n.host.close)
	win.ShowInactive()
	return win
}

// toggle opens the panel, or closes it.
func (n *notch) toggle() {
	if n.open {
		n.close()
		return
	}
	n.open, n.big = true, true
	n.away.hold()
	n.place(n.housing.open())
	n.host.keyboard(true)
}

// close closes the panel, which shrinks back into the housing, and gives
// the keyboard back.
func (n *notch) close() {
	if !n.open {
		return
	}
	n.open = false
	n.away.hold()
	n.host.keyboard(false)
}

// openMixMusic shows MixMusic's main window, at the page of path unless
// it's "", and closes the panel.
func (n *notch) openMixMusic(path string) {
	n.s.svc.System.OpenMainWindow(path)
	n.close()
}

// view draws the player around the notch: the black around the housing,
// and the panel growing from it. The window keeps the open size while the
// panel moves, and only the black drawn in it grows or shrinks; once it
// shrank back, the window takes the compact size again.
func (n *notch) view() {
	c := ui.Current()
	s := n.s
	s.st = s.p.State()
	s.notes = s.notes[:0]
	// Whatever the theme, the covers aren't tinted.
	s.art.phosphor = false
	c.SetTheme(notchTheme)
	cur, ok := s.st.Current()
	reduce := c.Preferences().ReduceMotion
	root := ui.Box().Key("notch").Style(style.Width(style.Fill), style.Height(style.Fill))
	if !ok {
		// Nothing to play: the app closes the window.
		n.close()
		return
	}
	n.closing(root)
	open := n.open
	h := n.housing
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	w, _ := c.Size()
	cx, hh := w/2, float32(h.H)
	cw := float32(h.compact().Width)
	o := h.open()
	ow, oh := float32(o.Width), float32(o.Height)

	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	grow := root.AnimateTo("grow", b2f(open), pick(open, notchGrow, notchShrink))
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	ink := root.AnimateColor("ink", pick(open, notchWhite, notchClear), pick(open, notchFadeIn, notchFade))
	// Under Reduce Motion the panel fades in place, at its open size.
	fill := notchBlack
	if reduce {
		fill = root.AnimateColor("fill", pick(open, notchBlack, style.Transparent), pick(open, notchFadeIn, notchFade))
	}
	alpha := float32(ink.A) / 255
	pw, ph := lerp(cw, ow, grow), lerp(hh, oh, grow)
	pr := lerp(h.compactRadius(), h.openRadius(), grow)
	if reduce {
		pw, ph, pr = ow, oh, h.openRadius()
	}
	// The black, under everything the view builds: under Reduce Motion,
	// the compact black and the panel fading in over it.
	cr := h.compactRadius()
	root.Draw(func(p *ui.Painter, r ui.Rect) {
		if reduce {
			p.Clip(ui.Rect{X: r.X + cx - cw/2, Y: r.Y - 2*cr, W: cw, H: hh + 2*cr}, cr, func() {
				p.Fill(ui.Rect{X: r.X + cx - cw/2, Y: r.Y, W: cw, H: hh}, notchBlack, 0)
			})
		}
		if fill.A > 0 {
			// Square at the top, against the screen's edge: the rounded
			// rectangle starts two radii above the window, so its top
			// corners miss it. A radius above, as before, macOS drew their
			// curve a few pixels into the window, softening the black.
			p.Clip(ui.Rect{X: r.X + cx - pw/2, Y: r.Y - 2*pr, W: pw, H: ph + 2*pr}, pr, func() {
				p.Fill(ui.Rect{X: r.X + cx - pw/2, Y: r.Y, W: pw, H: ph}, fill, 0)
			})
		}
	})
	n.keyFocus = false
	root.Children(func() {
		// The top row first, as Tab goes, then the panel's body below it,
		// cut to the black as it grows.
		n.topRow(cx, alpha)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if n.big && (open || alpha > 0) {
			// TODO(mygo 1.0): .Left(cx - pw/2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Top(hh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Size(pw) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(pr) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Key("notch-panel").Style(style.Position(style.Absolute), style.Left(cx-pw/2), style.Top(hh), style.Width(pw), style.Height(max(ph-hh, 0)), style.Overflow(style.Clip), style.Radius(0, 0, pr, pr)).
				Children(func() {
					// TODO(mygo 1.0): .Left((pw - ow) / 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Size(ow) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Opacity(alpha) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					body := ui.Row().Key("notch-body").Style(style.Position(style.Absolute), style.Left((pw-ow)/2), style.Top(0), style.Width(ow), style.Height(notchBody), style.Padding(6, 18, 16, 18), style.Gap(16), style.Opacity(alpha)).Disabled(!open)
					body.Children(func() { n.body(cur.Track) })
				})
		}
	})
	// TODO(mygo 1.0): animations keyed on an element are gone: Jump, Velocity and Settled are methods of the *ui.Animated made once (see docs/ui/migration.md#animation)
	switch {
	case n.open != open:
		// A control opened or closed the panel as the frame was built:
		// the next frame moves it.
		// TODO(mygo 1.0): c.AnimationFrame is gone: an animated value (ui.NewAnimated, ui.Spring) or ui.OnFrame asks for frames while it moves; in a Draw, p.RepaintNext()
		c.AnimationFrame()
	case n.big && !open && root.Settled("grow") && root.Settled("ink") && root.Settled("fill"):
		// The panel shrank back, and wasn't opened since.
		n.big = false
		n.place(h.compact())
	}
}

// closing closes the open panel on Escape, and once the pointer stayed
// away from it for two seconds while no drag or keyboard focus holds it.
func (n *notch) closing(root ui.Element) {
	c := ui.Current()
	if !n.open {
		return
	}
	// TODO(mygo 1.0):  (left as it is: the if has an init, an else, or leaves the function)
	// TODO(mygo 1.0): c.Shortcut(mods, key) is gone: use ui.Shortcut(mods, key, func() { … })
	// TODO(mygo 1.0): c.Shortcut is gone: use ui.Shortcut(mods, key, func() { … })
	if c.Shortcut(0, ui.KeyEscape) {
		n.close()
		return
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if root.Hovered() || n.seeking || n.keyFocus {
		n.away.hold()
		return
	}
	if out, left := n.away.run(c.Now()); out {
		n.close()
	} else {
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(left)
	}
}

// topRow draws what sits beside the housing: on the left the small cover,
// or the arrow that closes the panel in its place, with the button that
// opens MixMusic left of it; on the right the bars that move with the
// music, or a spinner while the track loads. Nothing is drawn under the
// camera. Clicking either side opens the panel, or closes it. Right to
// left, as the panel's body below, the sides swap.
func (n *notch) topRow(cx, alpha float32) {
	s := n.s
	h := n.housing
	hw, hh := float32(h.W), float32(h.H)
	wing, art := float32(h.wing()), float32(h.art())
	top := (hh - art) / 2
	if alpha > 0 {
		// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): .Start(cx - hw/2 - wing - notchOpenRoom + 6) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.InsetStart(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Top((hh - 28) / 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		open := n.s.buttonBase().Style(style.Position(style.Absolute), style.InsetStart(cx-hw/2-wing-notchOpenRoom+6), style.Top((hh-28)/2), style.Width(28), style.Height(28), style.Radius(14), style.Cursor(style.CursorPointer), style.Opacity(alpha)).Label(locales.NotchPanelOpenMixMusic()).Disabled(!n.open)
		n.buttonLook(open, false, false)
		open.Children(func() { ui.Icon(icon("mini")).Style(style.FontSize(15), style.TextColor(notchWhite)) })
		open.OnClick(func() {
			n.openMixMusic("")
		})
	}
	label := locales.NotchPanelOpenPlayer()
	if n.open {
		label = locales.NotchPanelClosePlayer()
	}
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	// TODO(mygo 1.0): .Start(cx - hw/2 - wing) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.InsetStart(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Size(wing) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	left := n.s.buttonBase().Style(style.Position(style.Absolute), style.InsetStart(cx-hw/2-wing), style.Top(0), style.Width(wing), style.Height(hh), style.Cursor(style.CursorPointer)).Label(label)
	if left.FocusVisible() {
		n.keyFocus = true
	}
	left.Children(func() {
		if alpha < 1 {
			// TODO(mygo 1.0): .Top(top) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(art / 5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			n.cover("notch-small", art).Style(style.Position(style.Absolute), style.InsetStart(notchInset), style.Top(top), style.Radius(art/5), style.Opacity(1-alpha))
		}
		if alpha > 0 {
			// TODO(mygo 1.0): .Top(top) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Size(art) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Position(style.Absolute), style.InsetStart(notchInset), style.Top(top), style.Width(art), style.Height(art), style.Align(style.Center), style.Justify(style.Center), style.Opacity(alpha)).Children(func() {
				// TODO(mygo 1.0): .FontSize(art * 0.8) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(notchCollapse).Style(style.FontSize(art*0.8), style.TextColor(notchWhite))
			})
		}
	})
	left.OnClick(func() {
		n.toggle()
	})
	// The right side opens and closes the panel too, for the pointer: the
	// left is the keyboard's.
	// TODO(mygo 1.0): .Start(cx + hw/2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.InsetStart(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Size(wing) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	right := ui.Box().Key("notch-right").Style(style.Position(style.Absolute), style.InsetStart(cx+hw/2), style.Top(0), style.Width(wing), style.Height(hh), style.Cursor(style.CursorPointer))
	right.Children(func() {
		// TODO(mygo 1.0): .Start(wing - notchInset - art) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.InsetStart(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Top(top) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Size(art) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		box := ui.Box().Style(style.Position(style.Absolute), style.InsetStart(wing-notchInset-art), style.Top(top), style.Width(art), style.Height(art), style.Align(style.Center), style.Justify(style.Center))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if s.st.Loading || s.st.Waiting && s.st.WillPlay {
			box.Children(func() {
				// TODO(mygo 1.0): .FontSize(art * 0.7) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Spinner().Style(style.FontSize(art*0.7), style.TextColor(notchWhite)).Label(locales.PlayerLoading())
			})
			return
		}
		playing := s.st.Playing
		moving := playing && !s.still()
		box.Label(pick(playing, locales.NotchPanelPlaying(), locales.NotchPanelPaused())).Draw(func(p *ui.Painter, r ui.Rect) {
			drawBars(p, r, playing, moving)
		})
	})
	right.OnClick(func() {
		n.toggle()
	})
}

// barsStill are the heights of the bars while the music plays under
// Reduce Motion, where they don't move.
var barsStill = [...]float32{0.45, 0.8, 0.6, 0.9, 0.5}

// drawBars draws five bars in r that move with the music while it plays,
// from p.Now() alone, and rest while it doesn't.
func drawBars(p *ui.Painter, r ui.Rect, playing, moving bool) {
	const bars = 5
	gap := r.W / 12
	bw := (r.W - (bars-1)*gap) / bars
	t := float64(p.Now().UnixNano()%int64(time.Hour)) / float64(time.Second)
	for i := range bars {
		f := float32(0.18)
		switch {
		case moving:
			// Each bar at a pace of its own, so that they never move as one.
			v := 0.5 + 0.5*math.Sin(2*math.Pi*(t*(1.1+0.37*float64(i)))+float64(i)*1.7)
			f = 0.25 + 0.75*float32(v)
		case playing:
			f = barsStill[i]
		}
		bh := max(r.H*f, bw)
		p.Fill(ui.Rect{X: r.X + float32(i)*(bw+gap), Y: r.Y + (r.H-bh)/2, W: bw, H: bh}, notchWhite, bw/2)
	}
	if moving {
		p.AnimationFrameRate(30)
	}
}

// body is the open panel below the housing: the cover, what plays, the
// progress and the transport on the left, and the lyrics on the right.
func (n *notch) body(t media.Track) {
	s := n.s
	ui.Column().Style(style.Width(232), style.NoShrink(true), style.Gap(8)).Children(func() {
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
			cover := n.s.buttonBase().Style(style.Width(64), style.Height(64), style.Radius(10), style.Overflow(style.Clip), style.NoShrink(true), style.Cursor(style.CursorPointer)).Label(locales.NotchPanelShowPlays())
			if cover.FocusVisible() {
				n.keyFocus = true
			}
			cover.Children(func() { n.cover("notch-large", 64) })
			cover.OnClick(func() {
				n.openMixMusic("/now-playing")
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Text(t.Title).Style(style.FontSize(14), style.FontWeight(600), style.TextColor(notchWhite), style.SingleLine(true), style.MinWidth(0))
				ui.Text(names(t.Artists)).Style(style.FontSize(12), style.TextColor(notchMuted), style.SingleLine(true), style.MinWidth(0))
			})
		})
		n.progress(t)
		// An episode's skip buttons sit inside previous and next (skip.go),
		// closer, in the panel's 232 points.
		skips := s.skipsShow()
		gap := float32(14)
		if skips {
			gap = 8
		}
		ui.Row().Direction(ui.LeftToRight).Style(style.Gap(gap), style.Justify(style.Center), style.Align(style.Center)).Children(func() {
			n.transport("notch-previous", "previous", locales.PlayerPrevious(), false, false).OnClick(func() {
				s.p.Previous()
			})
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if skips && n.transport("notch-skip-back", s.skipIcon(false), s.skipLabel(false), false, s.st.Loading).Clicked() {
				s.skip(false)
			}
			name, label := toggleOf(s.st)
			toggle := n.transport("notch-toggle", name, label, true, s.st.Loading)
			toggle.OnClick(func() {
				s.p.Toggle()
			})
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if skips && n.transport("notch-skip-forward", s.skipIcon(true), s.skipLabel(true), false, s.st.Loading).Clicked() {
				s.skip(true)
			}
			n.transport("notch-next", "next", locales.PlayerNext(), false, false).OnClick(func() {
				s.p.Next()
			})
		})
	})
	ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Justify(style.Center), style.Gap(4)).Children(func() { n.lyrics(t) })
}

// cover is the artwork of what plays, side points wide, or a grey square
// while it loads.
func (n *notch) cover(key string, side float32) ui.Element {
	s := n.s
	if cur, ok := s.st.Current(); ok && cur.Track.ID != n.artOf {
		// Asked for once a track, not each frame: artworkURL sorts.
		n.artOf, n.artURL = cur.Track.ID, artworkURL(cur.Track.Artwork, notchArtPixels)
	}
	b := s.art.getLarge(n.artURL, notchArtPixels)
	box := ui.Box().Key(key).Style(style.Width(side), style.Height(side), style.NoShrink(true), style.Overflow(style.Clip))
	if b == nil {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		return box.Background(style.RGB(40, 40, 40))
	}
	return box.Children(func() { ui.Image(b).Fit(ui.Cover).Style(style.Width(side), style.Height(side)) })
}

// transport is a button of the panel's transport: the main one a white
// circle, the others a glyph.
func (n *notch) transport(key, name, label string, main, disabled bool) ui.Element {
	size, ink := float32(32), notchWhite
	if main {
		size, ink = 38, notchBlack
	}
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	b := n.s.buttonBase().Style(style.Width(size), style.Height(size), style.Radius(size/2), style.Cursor(style.CursorPointer)).Label(label).Disabled(disabled)
	n.buttonLook(b, main, disabled)
	glyph := float32(18)
	if strings.HasPrefix(name, "skip") {
		// A skip's seconds, inside its circle, take a larger glyph.
		glyph = 22
	}
	b.Children(func() { ui.Icon(icon(name)).Style(style.FontSize(glyph), style.TextColor(ink)) })
	return b
}

// buttonLook styles a button of the panel: a white circle when main, a
// tint while hovered or pressed otherwise, dimmed when disabled. A focus
// that came from the keyboard keeps the panel open.
func (n *notch) buttonLook(b ui.Element, main, disabled bool) {
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case main:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(notchWhite)
	case b.Pressed():
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(style.RGBA(255, 255, 255, 0.24))
	case b.Hovered():
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(style.RGBA(255, 255, 255, 0.12))
	}
	if disabled {
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		b.Style(ui.LiveOpacity(0.45))
	}
	if b.FocusVisible() {
		n.keyFocus = true
	}
}

// progress is the thin bar of how far the track played, between the time
// played and its length: dragging it, or its arrow keys, seek, once the
// drag ends. Dragging it keeps the panel open.
func (n *notch) progress(t media.Track) {
	s := n.s
	dur := s.st.Duration
	if dur <= 0 {
		dur = ms(t.DurationMs)
	}
	if !n.seeking {
		n.seekTo = s.st.Position.Seconds()
	}
	ui.Row().Direction(ui.LeftToRight).Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		caption := func(text string) {
			ui.Text(text).Style(style.FontSize(11), style.TextColor(notchMuted), style.FontFeatures("tnum"), style.Width(34), style.TextAlign(style.Center), style.NoShrink(true))
		}
		if s.st.Live {
			caption(locales.PlayerLive())
		} else {
			caption(clock(time.Duration(n.seekTo * float64(time.Second))))
		}
		// TODO(mygo 1.0): ui.SliderBase takes a signal in 1.0, not a pointer: keep n.seekTo in a *ui.Signal and pass it
		seek := ui.SliderBase(&n.seekTo, 0, max(dur.Seconds(), 1)).Key("notch-seek").Style(style.Grow(1), style.MinWidth(0), style.Height(14), style.Padding(0, 4, 0, 4)).Label(locales.PlayerSeek()).Disabled(s.st.Live || s.st.Loading)
		// TODO(mygo 1.0): Dragged is gone: .OnPointer gets the moves of a press on the element (Kind ui.PointerMove, X and Y in its box) wherever the pointer goes; .Draggable(offset, ui.DraggableOptions{…}) moves it with a *ui.Signal[ui.Point]
		_, _, held := seek.Dragged()
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if !held && (n.seeking || seek.Changed()) {
			s.p.Seek(time.Duration(n.seekTo * float64(time.Second)))
		}
		n.seeking = held
		keys := seek.FocusVisible()
		if keys {
			n.keyFocus = true
		}
		done := float32(0)
		if d := max(dur.Seconds(), 1); !s.st.Live {
			done = float32(min(max(n.seekTo/d, 0), 1))
		}
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		thumb := held || keys || seek.Hovered()
		// The bar fills from the left, as the marks go.
		s.markTip(seek, dur, 4, false)
		seek.Draw(func(p *ui.Painter, r ui.Rect) {
			x, y, w := r.X+4, r.Y+r.H/2, r.W-8
			p.Fill(ui.Rect{X: x, Y: y - 1.5, W: w, H: 3}, style.RGBA(255, 255, 255, 0.25), 1.5)
			p.Fill(ui.Rect{X: x, Y: y - 1.5, W: w * done, H: 3}, notchWhite, 1.5)
			if !s.st.Live {
				s.paintMarks(p, ui.Rect{X: x, Y: y - 1.5, W: w, H: 3}, dur, false)
			}
			if thumb {
				p.Fill(ui.Rect{X: x + w*done - 4.5, Y: y - 4.5, W: 9, H: 9}, notchWhite, 4.5)
			}
		})
		if s.st.Live {
			caption("")
		} else {
			caption(clockLength(dur))
		}
	})
}

// lyrics shows the line of the track's timed lyrics sung now, with the
// lines before and after it, following the music; plain lyrics or none
// say why, and a lookup that failed can be tried again. They come from
// Catalog.Lyrics, which keeps them: opening the panel doesn't ask again.
func (n *notch) lyrics(t media.Track) {
	if t.IsEpisode() {
		// An episode has its chapters in their place (episodedetails.go).
		n.chapters(t)
		return
	}
	s := n.s
	note := func(text string) {
		ui.Text(text).Style(style.FontSize(12), style.TextColor(notchMuted), style.MaxLines(3))
	}
	l := fetch(s, lyricsKey(t), func(ctx context.Context) (lyrics.Lyrics, error) { return s.svc.Catalog.Lyrics(ctx, t) })
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case !l.done:
		note(locales.NotchPanelLyricsLooking())
		return
	case l.err != nil:
		note(errorText(l.err))
		// A track without lyrics stays so; a failure may pass.
		if !errors.Is(l.err, lyrics.ErrNotFound) {
			// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
			again := n.s.buttonBase().Style(style.Padding(4, 10), style.Radius(12), style.BorderWidth(1), style.BorderColor(notchMuted), style.AlignSelf(style.Start), style.Cursor(style.CursorPointer)).Label(locales.WidgetsTryAgain())
			n.buttonLook(again, false, false)
			again.Children(func() { ui.Text(locales.WidgetsTryAgain()).Style(style.FontSize(12), style.TextColor(notchWhite)) })
			again.OnClick(func() {
				s.forget(lyricsKey(t))
			})
		}
		return
	case l.value.Instrumental:
		note(locales.NotchPanelInstrumental())
		return
	case !l.value.Synced || len(l.value.Lines) == 0:
		note(locales.NotchPanelNoTimed())
		return
	}
	lines := l.value.Lines
	at := s.sungAt(t, l.value)
	// In Latin letters, as the user shows the lyrics of their language
	// (lyricsromanize.go), or an embedded translation alongside them.
	latin, how := s.latinLines(t, l.value)
	hasTrans, _ := embeddedParts(l.value, s.translateTarget())
	showTrans := hasTrans && !s.lyricsView.embeddedOff[t.ID]
	tMode := s.set.LyricsTranslateMode
	line := func(i int) string {
		orig := notchLine(lines, latin, how, i)
		if showTrans && i >= 0 && i < len(l.value.Translation.Lines) {
			if trText := l.value.Translation.Lines[i].Text; trText != "" && (tMode == settings.TranslateAbove || tMode == settings.TranslateOnly) {
				return trText
			}
		}
		return orig
	}
	underLine := func() string {
		if showTrans && at >= 0 && at < len(l.value.Translation.Lines) {
			if trText := l.value.Translation.Lines[at].Text; trText != "" {
				switch tMode {
				case settings.TranslateAbove:
					return notchLine(lines, latin, how, at)
				case settings.TranslateOnly:
					return ""
				default:
					return trText
				}
			}
		}
		return notchUnder(latin, how, at)
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if at > 0 {
		ui.Text(line(at-1)).Style(style.FontSize(12), style.TextColor(notchMuted), style.SingleLine(true), style.MinWidth(0))
	}
	ui.Text(line(at)).Style(style.FontSize(15), style.FontWeight(600), style.TextColor(notchWhite), style.MaxLines(2), style.MinWidth(0))
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if under := underLine(); under != "" {
		ui.Text(under).Style(style.FontSize(12), style.TextColor(notchMuted), style.SingleLine(true), style.MinWidth(0))
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if at+1 < len(lines) {
		ui.Text(line(at+1)).Style(style.FontSize(12), style.TextColor(notchMuted), style.SingleLine(true), style.MinWidth(0))
	}
	// Where the lyrics come from, and who gave them to it, as the lyrics
	// panel says: some licences ask for it wherever the lyrics show.
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if src := l.value; src.Source != "" {
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		ui.RichText(func() {
			s.creditParts(src)
		}).Style(style.FontSize(11), style.TextColor(notchMuted), style.MaxLines(1), style.MinWidth(0)).Padding(4, 0, 0)
	}
}

// lerp is the value t of the way from a to b.
func lerp(a, b, t float32) float32 { return a + (b-a)*t }

// b2f is 1 for true, 0 for false.
func b2f(v bool) float32 {
	if v {
		return 1
	}
	return 0
}

// pick is a when v, else b.
func pick[T any](v bool, a, b T) T {
	if v {
		return a
	}
	return b
}
