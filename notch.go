package main

import (
	"context"
	"errors"
	"math"
	"slices"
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
	// openS, bigS and heldS follow open, big and the drag of the progress
	// bar, which the parts of the panel follow (openSig, bigSig, heldSig).
	openS, bigS, heldS *ui.Signal[bool]
	// seeking is set while the user drags the progress bar.
	seeking bool
	// focusing are the controls of the panel, whose keyboard focus, shown,
	// keeps the panel open (keyHeld).
	focusing []ui.Element
	// artOf is the track whose artwork artURL is.
	artOf, artURL string
}

// openSig is whether the panel is open, or opening.
func (n *notch) openSig() *ui.Signal[bool] {
	if n.openS == nil {
		n.openS = ui.NewSignal(n.open)
	}
	return n.openS
}

// bigSig is whether the window has the open size.
func (n *notch) bigSig() *ui.Signal[bool] {
	if n.bigS == nil {
		n.bigS = ui.NewSignal(n.big)
	}
	return n.bigS
}

// heldSig is whether the progress bar is dragged.
func (n *notch) heldSig() *ui.Signal[bool] {
	if n.heldS == nil {
		n.heldS = ui.NewSignal(false)
	}
	return n.heldS
}

// keyed has a control of the panel keep it open while the keyboard's focus
// shows on it.
func (n *notch) keyed(e ui.Element) {
	n.focusing = slices.DeleteFunc(n.focusing, func(x ui.Element) bool { return !x.Valid() })
	n.focusing = append(n.focusing, e)
}

// keyHeld tells whether the keyboard's focus shows on a control of the
// panel.
func (n *notch) keyHeld() bool {
	for _, e := range n.focusing {
		if e.Valid() && e.FocusVisible() {
			return true
		}
	}
	return false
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
	// The window takes the open size as the panel starts to grow in it.
	n.place(n.housing.open())
	n.openSig().Set(true)
	n.bigSig().Set(true)
	n.host.keyboard(true)
}

// close closes the panel, which shrinks back into the housing, and gives
// the keyboard back.
func (n *notch) close() {
	if !n.open {
		return
	}
	n.open = false
	n.openSig().Set(false)
	n.host.keyboard(false)
}

// openMixMusic shows MixMusic's main window, at the page of path unless
// it's "", and closes the panel.
func (n *notch) openMixMusic(path string) {
	n.s.svc.System.OpenMainWindow(path)
	n.close()
}

// view builds the player around the notch: the black around the housing,
// and the panel growing from it. It runs once; the parts follow the player
// and the panel's state. The window keeps the open size while the panel
// moves, and only the black drawn in it grows or shrinks; once it shrank
// back, the window takes the compact size again.
func (n *notch) view() {
	c := ui.Current()
	s := n.s
	s.setCtx(c)
	ui.OnCleanup(func() { s.setCtx(nil) })
	s.followSay()
	// Whatever the theme, the covers aren't tinted, and the look's theme
	// doesn't take the window's.
	s.mountWith(func(*look) *ui.Theme { return notchTheme })
	s.art.phosphor = false
	hasTrack := ui.NewMemo(func() bool { _, ok := s.play.Get().Current(); return ok })
	// Nothing to play: the app closes the window.
	ui.Watch(hasTrack.Get, func(ok, _ bool) {
		if !ok {
			n.close()
		}
	})
	ui.Show(hasTrack.Get, n.player)
}

// player builds the black and the panel in it, while something plays.
func (n *notch) player() {
	c := ui.Current()
	s := n.s
	// Whether the system asks for less motion, as it does now: it may change
	// while the panel shows.
	reduce := func() bool { return c.Preferences().ReduceMotion }
	size := c.Size()
	root := ui.Box().Key("notch").Style(style.Width(style.Fill), style.Height(style.Fill))
	open, big := n.openSig(), n.bigSig()
	h := n.housing
	hh := float32(h.H)
	cw := float32(h.compact().Width)
	o := h.open()
	ow, oh := float32(o.Width), float32(o.Height)
	cr := h.compactRadius()

	grow := ui.NewAnimated(b2f(open.Peek()), notchShrink)
	ink := ui.NewAnimatedColor(pick(open.Peek(), notchWhite, notchClear), notchFade)
	// Under Reduce Motion the panel fades in place, at its open size.
	fill := ui.NewAnimatedColor(pick(open.Peek(), notchBlack, style.Transparent), notchFade)
	ui.Watch(open.Get, func(on, _ bool) {
		grow.Animate(b2f(on), pick(on, notchGrow, notchShrink))
		ink.Animate(pick(on, notchWhite, notchClear), pick(on, notchFadeIn, notchFade))
		fill.Animate(pick(on, notchBlack, style.Transparent), pick(on, notchFadeIn, notchFade))
	})
	alpha := func() float32 { return float32(ink.Get().A) / 255 }
	// The panel's size, and its corners'.
	panel := func() (pw, ph, pr float32) {
		g := grow.Get()
		pw, ph, pr = lerp(cw, ow, g), lerp(hh, oh, g), lerp(h.compactRadius(), h.openRadius(), g)
		if reduce() {
			pw, ph, pr = ow, oh, h.openRadius()
		}
		return pw, ph, pr
	}
	// The black, under everything the view builds: under Reduce Motion,
	// the compact black and the panel fading in over it.
	ui.Effect(func() {
		grow.Get()
		fill.Get()
		reduce()
		root.Repaint()
	})
	root.Draw(func(p *ui.Painter, r ui.Rect) {
		cx := r.W / 2
		g := grow.Peek()
		pw, ph, pr := lerp(cw, ow, g), lerp(hh, oh, g), lerp(h.compactRadius(), h.openRadius(), g)
		fillNow := notchBlack
		if p.Preferences().ReduceMotion {
			pw, ph, pr = ow, oh, h.openRadius()
			fillNow = fill.Peek()
			p.Clip(ui.Rect{X: r.X + cx - cw/2, Y: r.Y - 2*cr, W: cw, H: hh + 2*cr}, cr, func() {
				p.Fill(ui.Rect{X: r.X + cx - cw/2, Y: r.Y, W: cw, H: hh}, notchBlack, 0)
			})
		}
		if fillNow.A > 0 {
			// Square at the top, against the screen's edge: the rounded
			// rectangle starts two radii above the window, so its top
			// corners miss it. A radius above, as before, macOS drew their
			// curve a few pixels into the window, softening the black.
			p.Clip(ui.Rect{X: r.X + cx - pw/2, Y: r.Y - 2*pr, W: pw, H: ph + 2*pr}, pr, func() {
				p.Fill(ui.Rect{X: r.X + cx - pw/2, Y: r.Y, W: pw, H: ph}, fillNow, 0)
			})
		}
	})
	n.closing(root)
	// Once the panel shrank back, and wasn't opened since, the window takes
	// the compact size again.
	ui.Watch(func() bool {
		return big.Get() && !open.Get() && grow.Settled() && ink.Settled() && fill.Settled()
	}, func(back, _ bool) {
		if back {
			n.big = false
			big.Set(false)
			n.place(h.compact())
		}
	})
	root.Children(func() {
		// The top row first, as Tab goes, then the panel's body below it,
		// cut to the black as it grows.
		n.topRow(size, alpha)
		ui.Show(func() bool { return big.Get() && (open.Get() || alpha() > 0) }, func() {
			ui.Box().Key("notch-panel").Style(style.Position(style.Absolute), style.Overflow(style.Clip),
				style.Dynamic(func() style.Attr {
					pw, ph, pr := panel()
					return style.Of(style.Left(size.Get().Width/2-pw/2), style.Top(hh), style.Width(pw), style.Height(max(ph-hh, 0)), style.Radius(0, 0, pr, pr))
				})).
				Children(func() {
					body := ui.Row().Key("notch-body").Style(style.Position(style.Absolute), style.Top(0), style.Width(ow), style.Height(notchBody), style.Padding(6, 18, 16, 18), style.Gap(16),
						style.Left(func() float32 { pw, _, _ := panel(); return (pw - ow) / 2 }), style.Opacity(alpha)).Disabled(func() bool { return !open.Get() })
					body.Children(func() {
						ui.DynamicOn(s.curEntry.Get, func(entryNow) {
							if cur, ok := s.st.Current(); ok {
								n.body(cur.Track)
							}
						})
					})
				})
		})
	})
}

// closing closes the open panel on Escape, and once the pointer stayed
// away from it for two seconds while no drag or keyboard focus holds it.
func (n *notch) closing(root ui.Element) {
	c := ui.Current()
	open, held := n.openSig(), n.heldSig()
	over := ui.NewSignal(false)
	root.OnHover(over.Set)
	ui.Show(open.Get, func() {
		ui.Shortcut(0, ui.KeyEscape, n.close)
	})
	var cancel func()
	var arm func()
	arm = func() {
		cancel = c.After(notchAway, func() {
			cancel = nil
			switch {
			case !n.open:
			case over.Peek() || held.Peek() || n.keyHeld():
				// Held by the keyboard's focus, which tells nothing as it moves.
				arm()
			default:
				n.close()
			}
		})
	}
	ui.Watch(func() bool { return open.Get() && !over.Get() && !held.Get() }, func(away, _ bool) {
		if cancel != nil {
			cancel()
			cancel = nil
		}
		if away {
			arm()
		}
	})
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
}

// topRow draws what sits beside the housing: on the left the small cover,
// or the arrow that closes the panel in its place, with the button that
// opens MixMusic left of it; on the right the bars that move with the
// music, or a spinner while the track loads. Nothing is drawn under the
// camera. Clicking either side opens the panel, or closes it. Right to
// left, as the panel's body below, the sides swap.
func (n *notch) topRow(size ui.Reader[ui.Size], alpha func() float32) {
	s := n.s
	h := n.housing
	open := n.openSig()
	hw, hh := float32(h.W), float32(h.H)
	wing, art := float32(h.wing()), float32(h.art())
	top := (hh - art) / 2
	cx := func() float32 { return size.Get().Width / 2 }
	ui.Show(func() bool { return alpha() > 0 }, func() {
		opener := n.s.buttonBase().Key("notch-main").Style(style.Position(style.Absolute), style.InsetStart(func() float32 { return cx() - hw/2 - wing - notchOpenRoom + 6 }), style.Top((hh-28)/2), style.Width(28), style.Height(28), style.Radius(14), style.Cursor(style.CursorPointer), style.Opacity(alpha)).
			Label(locales.NotchPanelOpenMixMusic()).Disabled(func() bool { return !open.Get() })
		n.buttonLook(opener, false)
		opener.Children(func() { ui.Icon(icon("mini")).Style(style.FontSize(15), style.TextColor(notchWhite)) })
		opener.OnClick(func() {
			n.openMixMusic("")
		})
	})
	left := n.s.buttonBase().Key("notch-left").Style(style.Position(style.Absolute), style.InsetStart(func() float32 { return cx() - hw/2 - wing }), style.Top(0), style.Width(wing), style.Height(hh), style.Cursor(style.CursorPointer)).
		Label(func() string {
			if open.Get() {
				return locales.NotchPanelClosePlayer()
			}
			return locales.NotchPanelOpenPlayer()
		})
	n.keyed(left)
	left.Children(func() {
		ui.Show(func() bool { return alpha() < 1 }, func() {
			n.cover("notch-small", art).Style(style.Position(style.Absolute), style.InsetStart(notchInset), style.Top(top), style.Radius(art/5), style.Opacity(func() float32 { return 1 - alpha() }))
		})
		ui.Show(func() bool { return alpha() > 0 }, func() {
			ui.Box().Style(style.Position(style.Absolute), style.InsetStart(notchInset), style.Top(top), style.Width(art), style.Height(art), style.Align(style.Center), style.Justify(style.Center), style.Opacity(alpha)).Children(func() {
				ui.Icon(notchCollapse).Style(style.FontSize(art*0.8), style.TextColor(notchWhite))
			})
		})
	})
	left.OnClick(func() {
		n.toggle()
	})
	// The right side opens and closes the panel too, for the pointer: the
	// left is the keyboard's.
	right := ui.Box().Key("notch-right").Style(style.Position(style.Absolute), style.InsetStart(func() float32 { return cx() + hw/2 }), style.Top(0), style.Width(wing), style.Height(hh), style.Cursor(style.CursorPointer))
	right.Children(func() {
		boxStyle := style.Of(style.Position(style.Absolute), style.InsetStart(wing-notchInset-art), style.Top(top), style.Width(art), style.Height(art), style.Align(style.Center), style.Justify(style.Center))
		ui.Show(func() bool { st := s.play.Get(); return st.Loading || st.Waiting && st.WillPlay }, func() {
			ui.Box().Style(boxStyle).Children(func() {
				ui.Spinner().Style(style.FontSize(art*0.7), style.TextColor(notchWhite)).Label(locales.PlayerLoading())
			})
		}, func() {
			box := ui.Box().Style(boxStyle).Label(func() string {
				return pick(s.play.Get().Playing, locales.NotchPanelPlaying(), locales.NotchPanelPaused())
			})
			ui.Effect(func() {
				s.play.Get()
				s.still()
				box.Repaint()
			})
			box.Draw(func(p *ui.Painter, r ui.Rect) {
				playing := s.play.Peek().Playing
				drawBars(p, r, playing, playing && !s.still())
			})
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
	skips := ui.NewMemo(s.skipsNow)
	ui.Column().Style(style.Width(232), style.NoShrink(true), style.Gap(8)).Children(func() {
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			cover := n.s.buttonBase().Key("notch-cover").Style(style.Width(64), style.Height(64), style.Radius(10), style.Overflow(style.Clip), style.NoShrink(true), style.Cursor(style.CursorPointer)).Label(locales.NotchPanelShowPlays())
			n.keyed(cover)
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
		loading := func() bool { return s.play.Get().Loading }
		ui.Row().Direction(ui.LeftToRight).Style(style.Gap(func() float32 { return pick(skips.Get(), float32(8), float32(14)) }), style.Justify(style.Center), style.Align(style.Center)).Children(func() {
			n.transport("notch-previous", is("previous"), is(locales.PlayerPrevious()), false, never).OnClick(func() {
				s.p.Previous()
			})
			ui.Show(skips.Get, func() {
				n.transport("notch-skip-back", func() string { return s.skipIcon(false) }, func() string { return s.skipLabel(false) }, false, loading).OnClick(func() {
					s.skip(false)
				})
			})
			toggle := n.transport("notch-toggle",
				func() string { name, _ := toggleOf(s.play.Get()); return name },
				func() string { _, label := toggleOf(s.play.Get()); return label }, true, loading)
			toggle.OnClick(func() {
				s.p.Toggle()
			})
			ui.Show(skips.Get, func() {
				n.transport("notch-skip-forward", func() string { return s.skipIcon(true) }, func() string { return s.skipLabel(true) }, false, loading).OnClick(func() {
					s.skip(true)
				})
			})
			n.transport("notch-next", is("next"), is(locales.PlayerNext()), false, never).OnClick(func() {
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
	bitmap := func() *ui.Bitmap {
		cur, ok := s.play.Get().Current()
		if !ok {
			return nil
		}
		if cur.Track.ID != n.artOf {
			// Asked for once a track, not each frame: artworkURL sorts.
			n.artOf, n.artURL = cur.Track.ID, artworkURL(cur.Track.Artwork, notchArtPixels)
		}
		return s.art.getLarge(n.artURL, notchArtPixels)
	}
	box := ui.Box().Key(key).Style(style.Width(side), style.Height(side), style.NoShrink(true), style.Overflow(style.Clip),
		style.Background(func() style.Color {
			if bitmap() == nil {
				return style.RGB(40, 40, 40)
			}
			return style.Transparent
		}))
	return box.Children(func() {
		ui.Image(func() ui.ImageSource {
			if b := bitmap(); b != nil {
				return b
			}
			return nil
		}).Fit(ui.Cover).Style(style.Width(side), style.Height(side))
	})
}

// transport is a button of the panel's transport: the main one a white
// circle, the others a glyph.
func (n *notch) transport(key string, name, label func() string, main bool, disabled func() bool) ui.Element {
	size, ink := float32(32), notchWhite
	if main {
		size, ink = 38, notchBlack
	}
	b := n.s.buttonBase().Key(key).Style(style.Width(size), style.Height(size), style.Radius(size/2), style.Cursor(style.CursorPointer)).Label(label).Disabled(disabled)
	n.buttonLook(b, main)
	glyph := float32(18)
	if strings.HasPrefix(ui.Untrack(name), "skip") {
		// A skip's seconds, inside its circle, take a larger glyph.
		glyph = 22
	}
	b.Children(func() {
		ui.Icon(func() *ui.SVG { return icon(name()) }).Style(style.FontSize(glyph), style.TextColor(ink))
	})
	return b
}

// buttonLook styles a button of the panel: a white circle when main, a
// tint while hovered or pressed otherwise, dimmed when disabled. A focus
// that came from the keyboard keeps the panel open.
func (n *notch) buttonLook(b ui.Element, main bool) {
	if main {
		b.Style(style.Background(notchWhite))
	} else {
		b.Style(style.Hover(style.Background(style.RGBA(255, 255, 255, 0.12))), style.Pressed(style.Background(style.RGBA(255, 255, 255, 0.24))))
	}
	b.Style(style.Disabled(style.Opacity(0.225)))
	n.keyed(b)
}

// progress is the thin bar of how far the track played, between the time
// played and its length: dragging it, or its arrow keys, seek, once the
// drag ends. Dragging it keeps the panel open.
func (n *notch) progress(t media.Track) {
	s := n.s
	at := s.seekSig()
	dur := ui.NewMemo(func() time.Duration {
		if d := s.play.Get().Duration; d > 0 {
			return d
		}
		return ms(t.DurationMs)
	})
	live := ui.NewMemo(func() bool { return s.play.Get().Live })
	held, hover, thumbKeys := n.heldSig(), ui.NewSignal(false), ui.NewSignal(false)
	ui.Watch(s.pos.Get, func(v, _ time.Duration) {
		if !n.seeking {
			at.Set(v.Seconds())
		}
	})
	ui.Row().Direction(ui.LeftToRight).Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		caption := func(text func() string) {
			ui.Text(text).Style(style.FontSize(11), style.TextColor(notchMuted), style.FontFeatures("tnum"), style.Width(34), style.TextAlign(style.Center), style.NoShrink(true))
		}
		caption(func() string {
			if live.Get() {
				return locales.PlayerLive()
			}
			return clock(time.Duration(at.Get() * float64(time.Second)))
		})
		most := func() float64 { return max(dur.Get().Seconds(), 1) }
		seek := s.tellsPlace(ui.SliderBase(at, 0, most).Key("notch-seek").Style(style.Grow(1), style.MinWidth(0), style.Height(14), style.Padding(0, 4, 0, 4)).
			Label(locales.PlayerSeek()), at, most, func(at float64) string {
			if live.Get() {
				return locales.PlayerLive()
			}
			return seekWords(at, dur.Get())
		})
		off := offAsItLoads(seek, func() bool { return s.play.Get().Loading })
		seek.Disabled(func() bool { return live.Get() || off() })
		n.keyed(seek)
		// let seeks where the bar was let go or stepped, but not a track that
		// loads, which stays where it is.
		let := func() {
			if s.st.Loading {
				at.Set(s.pos.Peek().Seconds())
				return
			}
			s.p.Seek(time.Duration(at.Peek() * float64(time.Second)))
		}
		seek.OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button == 0 {
					held.Set(true)
					n.seeking = true
				}
			case ui.PointerRelease, ui.PointerCancel:
				if !held.Peek() {
					return
				}
				held.Set(false)
				n.seeking = false
				let()
			}
		})
		// The keys step it, with no press on it.
		seek.OnChange(func() {
			if !held.Peek() {
				let()
			}
		})
		seek.OnFocus(func(bool) { thumbKeys.Set(seek.FocusVisible()) })
		// The bar fills from the left, as the marks go.
		s.markTip(seek, dur.Get, 4, false, hover.Set)
		ui.Effect(func() {
			at.Get()
			dur.Get()
			live.Get()
			held.Get()
			hover.Get()
			thumbKeys.Get()
			s.loopTicks().Get()
			s.play.Get()
			seek.Repaint()
		})
		seek.Draw(func(p *ui.Painter, r ui.Rect) {
			d := dur.Peek()
			done := float32(0)
			if !live.Peek() {
				done = float32(min(max(at.Peek()/max(d.Seconds(), 1), 0), 1))
			}
			thumb := held.Peek() || thumbKeys.Peek() || hover.Peek()
			x, y, w := r.X+4, r.Y+r.H/2, r.W-8
			p.Fill(ui.Rect{X: x, Y: y - 1.5, W: w, H: 3}, style.RGBA(255, 255, 255, 0.25), 1.5)
			p.Fill(ui.Rect{X: x, Y: y - 1.5, W: w * done, H: 3}, notchWhite, 1.5)
			if !live.Peek() {
				s.paintMarks(p, ui.Rect{X: x, Y: y - 1.5, W: w, H: 3}, d, false)
			}
			if thumb {
				p.Fill(ui.Rect{X: x + w*done - 4.5, Y: y - 4.5, W: 9, H: 9}, notchWhite, 4.5)
			}
		})
		caption(func() string {
			if live.Get() {
				return ""
			}
			return clockLength(dur.Get())
		})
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
	// Made again as the lyrics load.
	s.island(func() {
		note := func(text string) {
			ui.Text(text).Style(style.FontSize(12), style.TextColor(notchMuted), style.MaxLines(3))
		}
		l := fetch(s, lyricsKey(t), func(ctx context.Context) (lyrics.Lyrics, error) { return s.svc.Catalog.Lyrics(ctx, t) })
		switch {
		case !l.done:
			note(locales.NotchPanelLyricsLooking())
			return
		case l.err != nil:
			note(errorText(l.err))
			// A track without lyrics stays so; a failure may pass.
			if !errors.Is(l.err, lyrics.ErrNotFound) {
				again := n.s.buttonBase().Key("notch-lyrics-retry").Style(style.Padding(4, 10), style.Radius(12), style.BorderWidth(1), style.BorderColor(notchMuted), style.AlignSelf(style.Start), style.Cursor(style.CursorPointer)).Label(locales.WidgetsTryAgain())
				n.buttonLook(again, false)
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
		at := ui.NewMemo(func() int {
			s.pos.Get()
			return s.sungAt(t, l.value)
		})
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
		underLine := func(at int) string {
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
		ui.DynamicOn(at.Get, func(at int) {
			if at > 0 {
				ui.Text(line(at-1)).Style(style.FontSize(12), style.TextColor(notchMuted), style.SingleLine(true), style.MinWidth(0))
			}
			ui.Text(line(at)).Style(style.FontSize(15), style.FontWeight(600), style.TextColor(notchWhite), style.MaxLines(2), style.MinWidth(0))
			if under := underLine(at); under != "" {
				ui.Text(under).Style(style.FontSize(12), style.TextColor(notchMuted), style.SingleLine(true), style.MinWidth(0))
			}
			if at+1 < len(lines) {
				ui.Text(line(at+1)).Style(style.FontSize(12), style.TextColor(notchMuted), style.SingleLine(true), style.MinWidth(0))
			}
		})
		// Where the lyrics come from, and who gave them to it, as the lyrics
		// panel says: some licences ask for it wherever the lyrics show.
		if src := l.value; src.Source != "" {
			ui.RichText(func() {
				s.creditParts(src)
			}).Style(style.FontSize(11), style.TextColor(notchMuted), style.MaxLines(1), style.MinWidth(0), style.Padding(4, 0, 0))
		}
	})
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

// b2i is 1 for true, 0 for false: the index of a segmented choice of two.
func b2i(v bool) int {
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
