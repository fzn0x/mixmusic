package main

// The floating lyrics (#607): the lyrics sung, in a see-through strip of
// their own above the other windows, over a game, a video or the
// listener's work. It is a window of its own, with a shell of its own, as
// the mini player is: a window's transparency is fixed as it's made.
// internal/app/floatinglyrics.go opens and closes it.
//
// At first only the words show, with a shadow that keeps them readable
// over whatever is under them. Unlocked, the strip drags from anywhere and
// resizes from its edges, and under the pointer its backdrop rises and a
// toolbar shows. Locked, every click goes through it (letClicksThrough),
// and the toolbar hides. It never takes the keyboard (keepKeyboardAway),
// so the app the listener is in keeps it, and the notifications of the
// tracks that start still show.

import (
	"context"
	"errors"
	"math"
	"runtime"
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

const (
	// The strip's window at 100%: the size it first opens at, scaled by
	// the zoom, and the least it takes.
	floatingWidth, floatingHeight       = 880, 144
	floatingMinWidth, floatingMinHeight = 352, 96
	// floatingFoot is how far above the foot of the work area the strip
	// first opens, at 100%.
	floatingFoot = 40
	// floatingCredit is how long from a song's start the credit of its
	// lyrics shows under the lines, as Unison's terms ask that it shows
	// where the lyrics do. The toolbar shows it too.
	floatingCredit = 5 * time.Second
	// floatingHoverBackdrop is the least the backdrop's opacity rises to
	// under the pointer, so that the toolbar reads over anything.
	floatingHoverBackdrop = 0.4
	// floatingRadius rounds the corners of the backdrop.
	floatingRadius = 14
	// floatingBarRoom is the room the toolbar takes at the strip's top
	// while it shows: the lines move down under it, rather than under it.
	floatingBarRoom = 44
)

// The strip's inks, whatever the theme, over whatever is under it: white
// words, the line's words to come and the next line fainter, and the
// shadow they cast.
var (
	floatingWhite  = style.RGB(255, 255, 255)
	floatingFaint  = style.RGBA(255, 255, 255, 0.62)
	floatingShadow = style.RGBA(0, 0, 0, 0.85)
)

// The toolbar's own glyphs, drawn as MixMusic's icons are: a padlock, a
// letter smaller and larger, and a half-filled square for the backdrop.
var (
	floatingLockIcon     = floatingIcon("M6.5 11h11v9.5h-11zM8.5 11V7.5a3.5 3.5 0 0 1 7 0V11")
	floatingSmallerIcon  = floatingIcon("M3.5 18.5 8 6.5l4.5 12M5.2 14h5.6M15 12.5h6")
	floatingLargerIcon   = floatingIcon("M3.5 18.5 8 6.5l4.5 12M5.2 14h5.6M15 12.5h6M18 9.5v6")
	floatingBackdropIcon = floatingIcon("M4.5 4.5h15v15h-15zM4.5 19.5l15-15M9.5 19.5l10-10M14.5 19.5l5-5")
)

// floatingIcon is an icon of the path d, drawn as MixMusic's icons are.
func floatingIcon(d string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="square" stroke-linejoin="miter"><path d="` + d + `"/></svg>`))
}

// floating is the floating lyrics' window: its shell, and what it keeps
// from frame to frame.
type floating struct {
	s *shell
	// theme is the shell's, with a transparent background.
	theme ui.Theme
	// locked is the lock the window was given last, and lock gives it
	// one, after the frame.
	locked bool
	lock   func(locked bool)
	// held is set while the backdrop's slider is dragged, which keeps the
	// toolbar, wherever the pointer goes.
	held bool
	// source is the lyrics the lines show, for the credit in the toolbar:
	// none while they show none.
	source lyrics.Lyrics
}

// OpenFloatingLyrics opens the floating lyrics: centred 40 DIPs above the
// foot of the work area of the main window's display the first time, and
// where the listener left them since, as MyGo keeps them.
func OpenFloatingLyrics(a *app.App) *mygo.Window {
	p := a.GoPlayer()
	if p == nil {
		return nil
	}
	registerFonts()
	f := &floating{s: newShell(a, p)}
	s := f.s
	z := floatingZoom(s.set.Zoom)
	main, ok := s.svc.System.MainWindowBounds()
	display := mygo.Screen.PrimaryDisplay()
	if ok {
		display = mygo.Screen.DisplayMatching(main)
	}
	r := floatingPlace(display.WorkArea, z)
	scale := func(n int) int { return int(math.Round(float64(n) * z)) }
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:     locales.FloatingLyricsTitle(),
		Position:  &mygo.Point{X: r.X, Y: r.Y},
		Width:     r.Width,
		Height:    r.Height,
		MinWidth:  scale(floatingMinWidth),
		MinHeight: scale(floatingMinHeight),
		// Shown once the system's part is set.
		Hidden: true,
		// On macOS a panel shows on every Space and over apps in full
		// screen, and never activates MixMusic. Elsewhere a window on top
		// out of the taskbar is the overlay MyGo makes a surface of the
		// layer shell under Wayland; a panel on Windows would take
		// Windows 11's rounded corners and border.
		Panel:             runtime.GOOS == "darwin",
		Frameless:         true,
		Transparent:       true,
		AlwaysOnTop:       true,
		SkipTaskbar:       true,
		DisableShadow:     true,
		DisableMinimize:   true,
		DisableMaximize:   true,
		DisableFullScreen: true,
		StateKey:          "floating-lyrics",
		Content:           ui.View(f.view),
	})
	s.attach(win)
	// After the frame, as closing a window is (#37).
	f.lock = func(locked bool) { mygo.App.WhenReady(func() { letClicksThrough(win, locked) }) }
	f.locked = s.set.FloatingLyricsLocked
	letClicksThrough(win, f.locked)
	keepKeyboardAway(win)
	s.follow()
	win.ShowInactive()
	return win
}

// floatingZoom is the zoom z of the settings, 1 when there is none.
func floatingZoom(z float64) float64 {
	if z <= 0 {
		return 1
	}
	return z
}

// floatingPlace is where the strip first opens in the work area work, at
// the zoom z: centred, 40 DIPs above its foot, as wide as it fits.
func floatingPlace(work mygo.Rectangle, z float64) mygo.Rectangle {
	scale := func(n int) int { return int(math.Round(float64(n) * z)) }
	w, h := scale(floatingWidth), scale(floatingHeight)
	if work.Width > 0 {
		w = min(w, work.Width)
	}
	return mygo.Rectangle{X: work.X + (work.Width-w)/2, Y: work.Y + work.Height - h - scale(floatingFoot), Width: w, Height: h}
}

// view draws the strip: the backdrop, the lines and, under the pointer
// while unlocked, the toolbar over them.
func (f *floating) view() {
	c := ui.Current()
	s := f.s
	s.st = s.p.State()
	s.zoom = floatingZoom(s.set.Zoom)
	c.SetZoom(float32(s.zoom))
	// The accent follows the artwork as in the main window.
	s.followArtwork()
	f.theme = s.lk.theme
	f.theme.Background = style.Transparent
	c.SetTheme(&f.theme)
	c.Root().Style(style.Background(style.Transparent))
	// Escape does nothing: on macOS it would close the panel.
	// TODO(mygo 1.0): c.Shortcut is gone: use ui.Shortcut(mods, key, func() { … })
	c.Shortcut(0, ui.KeyEscape)
	locked := s.set.FloatingLyricsLocked
	if locked != f.locked && f.lock != nil {
		f.locked = locked
		f.lock(locked)
	}
	root := ui.Box().Key("floating").Style(style.Width(style.Fill), style.Height(style.Fill))
	cur, ok := s.st.Current()
	if !ok {
		// Nothing to play: the app closes the window.
		return
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hover := !locked && (root.Hovered() || f.held)
	backdrop := float32(s.set.FloatingLyricsBackdrop) / 100
	if hover {
		backdrop = max(backdrop, floatingHoverBackdrop)
	}
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	backdrop = root.Animate("backdrop", backdrop, 150*time.Millisecond)
	if backdrop > 0 {
		root.Draw(func(p *ui.Painter, r ui.Rect) { p.Fill(r, style.RGBA(0, 0, 0, backdrop), floatingRadius) })
	}
	if !locked {
		root.DragWindow()
	}
	room := root.Animate("bar-room", b2f(hover)*floatingBarRoom, 150*time.Millisecond)
	root.Children(func() {
		// TODO(mygo 1.0): .PaddingTop(room) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(s.set.FloatingLyricsSize) / 8) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Opacity(float32(s.set.FloatingLyricsOpacity) / 100) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Key("floating-lines").Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(room, 24, 0, 24), style.Justify(style.Center), style.Align(style.Center), style.Gap(float32(s.set.FloatingLyricsSize)/8), style.Opacity(float32(s.set.FloatingLyricsOpacity)/100), style.Overflow(style.Clip)).
			Children(func() { f.lines(cur.Track, !hover) })
		if hover {
			f.toolbar()
		} else {
			f.held = false
		}
	})
}

// size is the size of the line sung, at 100%.
func (f *floating) size() float32 { return float32(f.s.set.FloatingLyricsSize) }

// lit is the colour of the words sung: the accent, white, or the
// listener's.
func (f *floating) lit() style.Color {
	switch v := f.s.set.FloatingLyricsColor; {
	case v == settings.FloatingLyricsWhite:
		return floatingWhite
	case v != "":
		if c, ok := parseColor(v); ok {
			return col(c)
		}
	}
	return f.s.lk.accent
}

// text is a line of the strip, size high in ink, centred, with the shadow
// of the words.
func (f *floating) text(text string, size float32, ink style.Color) ui.Element {
	x, y, blur := floatingShadowOf(size)
	// TODO(mygo 1.0): .TextShadow(x) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, ui.TextShadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	return ui.Text(text).Style(style.FontSize(size), style.FontWeight(600), style.TextColor(ink), ui.TextShadow(x, y, blur, floatingShadow), style.TextAlign(style.Center), style.MaxLines(2), style.MinWidth(0))
}

// floatingShadowOf is the offset and the blur of the shadow of words size
// high: a little below them, and as soft as they are large.
func floatingShadowOf(size float32) (x, y, blur float32) {
	return 0, max(1, size/32), max(2, size/10)
}

// lines shows the line sung, lit word by word where the lyrics have the
// words' times, the next line at half its size while Next line is on, and
// the credit of the lyrics at a song's start, unless the toolbar shows it
// (credit false). Latin letters and the translation follow the lyrics
// panel's switches. An episode shows its chapter; a track without timed
// lyrics, its title and artists, with why.
func (f *floating) lines(t media.Track, credit bool) {
	s := f.s
	f.source = lyrics.Lyrics{}
	if t.IsEpisode() {
		f.chapter(t)
		return
	}
	l := fetch(s, lyricsKey(t), func(ctx context.Context) (lyrics.Lyrics, error) { return s.svc.Catalog.Lyrics(ctx, t) })
	switch {
	case !l.done:
		f.untimed(t, locales.LyricsLooking())
		return
	case l.err != nil:
		f.untimed(t, errorText(l.err))
		return
	case l.value.Instrumental:
		f.untimed(t, locales.LyricsInstrumental())
		return
	case !l.value.Synced || len(l.value.Lines) == 0:
		f.untimed(t, locales.NotchPanelNoTimed())
		return
	}
	ly := l.value
	f.source = ly
	size := f.size()
	// As the full-screen lyrics do, quietly: no switches of their own.
	x := s.lyricsChoicesWith(t, ly, "floating", lyricsChoiceOptions{quiet: true})
	shift := s.lyricsShift(t, ly)
	at := s.sungAt(t, ly)
	text, roman, meaning := "♪", "", ""
	var words, romanWords []lyrics.Word
	if at >= 0 {
		line := ly.Lines[at]
		if text, roman, meaning = x.line(at, line.Text); text == "" {
			text = "♪"
		}
		words, romanWords = x.words(at, line, text, roman)
	}
	f.sung(text, size, words, shift)
	if roman != "" {
		f.sung(roman, size/2, romanWords, shift)
	}
	if meaning != "" {
		f.text(meaning, size/2, floatingFaint)
	}
	if s.set.FloatingLyricsNext && at+1 < len(ly.Lines) {
		next, _, _ := x.line(at+1, ly.Lines[at+1].Text)
		if next == "" {
			next = "♪"
		}
		f.text(next, size/2, floatingFaint)
	}
	if credit && s.st.Position < floatingCredit {
		f.credit(ly).Style(style.MaxLines(1))
	}
}

// sung is a line sung now, size high: its words light up in the strip's
// colour as they're sung, where they have times, and the whole of it
// otherwise. The lit and the unlit cast the words' shadow.
func (f *floating) sung(text string, size float32, words []lyrics.Word, shift time.Duration) {
	if len(words) == 0 {
		f.text(text, size, f.lit())
		return
	}
	k := &f.s.lk
	x, y, blur := floatingShadowOf(size)
	e := ui.Text(text).Style(style.FontSize(size), style.TextAlign(style.Center), style.MinWidth(0))
	// TODO(mygo 1.0): ui.NewTextShadow(x, y, blur, color) is the attribute ui.TextShadow(x, y, blur, color) in 1.0, given to Style
	look := sungLook{shadow: ui.NewTextShadow(x, y, blur, floatingShadow), align: style.Center}
	f.s.sungTextWith(e, text, ui.Font{Family: k.body, Size: size, Weight: 600}, f.lit(), floatingFaint, words, 0, 0,
		sungOptions{shift: shift, look: look})
}

// untimed shows what plays, without lyrics to follow: its title and its
// artists, and note, why.
func (f *floating) untimed(t media.Track, note string) {
	size := f.size()
	f.text(t.Title, size*0.75, floatingWhite)
	if a := names(t.Artists); a != "" {
		f.text(a, size/2, floatingFaint)
	}
	if note != "" {
		f.text(note, size/2, floatingFaint)
	}
}

// chapter shows the chapter of the episode t that plays, and the next, as
// the lyrics show the line sung.
func (f *floating) chapter(t media.Track) {
	s := f.s
	_, l := s.episodeDetailsOf(t)
	switch {
	case !l.done:
		f.untimed(t, locales.MiniPanelDetailsLooking())
		return
	case l.err != nil:
		note := ""
		if !errors.Is(l.err, app.ErrNoEpisodeDetails) {
			note = errorText(l.err)
		}
		f.untimed(t, note)
		return
	}
	chapters, limit := l.value.Chapters, s.seekLimit(t, l.value)
	in := chapterAt(chapters, max(limit, 0), limit) + 1
	if in == 0 {
		f.untimed(t, locales.MiniPanelNoChapters())
		return
	}
	at := max(chapterAt(chapters[:in], s.st.Position+lyricsLead(s.st.Speed), limit), 0)
	f.text(chapters[at].Title, f.size(), f.lit())
	if s.set.FloatingLyricsNext && at+1 < in {
		f.text(chapters[at+1].Title, f.size()/2, floatingFaint)
	}
}

// credit names where the lyrics ly come from, and who gave them to it, as
// the lyrics panel does, small.
func (f *floating) credit(ly lyrics.Lyrics) ui.Element {
	x, y, blur := floatingShadowOf(12)
	// TODO(mygo 1.0): .TextShadow(x) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, ui.TextShadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	return ui.RichText(func() {
		f.s.creditParts(ly)
	}).Style(style.FontSize(12), style.TextColor(floatingFaint), ui.TextShadow(x, y, blur, floatingShadow), style.TextAlign(style.Center), style.MinWidth(0))
}

// toolbar is the strip's controls, at its top, under the pointer while
// it's unlocked: lock it, its text smaller and larger, its backdrop's
// opacity, the transport, and hide it; then the credit of the lyrics.
func (f *floating) toolbar() {
	c := ui.Current()
	s := f.s
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	w, _ := c.Size()
	// TODO(mygo 1.0): .Width(w) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("floating-bar-place").Style(style.Position(style.Absolute), style.Left(0), style.Top(6), style.Width(w), style.Justify(style.Center)).PassThrough(true).Children(func() {
		// TODO(mygo 1.0): .MaxWidth(w - 16) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		bar := ui.Row().Key("floating-bar").Direction(ui.LeftToRight).Style(style.Height(34), style.Padding(0, 6, 0, 6), style.Gap(2), style.Align(style.Center), style.Radius(17), style.Background(style.RGBA(0, 0, 0, 0.55)), style.MaxWidth(w-16), style.MinWidth(0))
		bar.Children(func() {
			// TODO(mygo 1.0): this handler changes s.set.FloatingLyricsLocked, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			f.tool("floating-lock", floatingLockIcon, locales.FloatingLyricsLock(), false).OnClick(func() {
				s.set.FloatingLyricsLocked = true
				s.save()
			})
			size := s.set.FloatingLyricsSize
			f.tool("floating-smaller", floatingSmallerIcon, locales.FloatingLyricsSmaller(), size <= settings.MinFloatingLyricsSize).OnClick(func() {
				f.resize(-settings.FloatingLyricsSizeStep)
			})
			f.tool("floating-larger", floatingLargerIcon, locales.FloatingLyricsLarger(), size >= settings.MaxFloatingLyricsSize).OnClick(func() {
				f.resize(settings.FloatingLyricsSizeStep)
			})
			f.backdropSlider()
			f.tool("floating-previous", icon("previous"), locales.PlayerPrevious(), false).OnClick(func() {
				s.p.Previous()
			})
			name, label := toggleOf(s.st)
			f.tool("floating-toggle", icon(name), label, s.st.Loading).OnClick(func() {
				s.p.Toggle()
			})
			f.tool("floating-next", icon("next"), locales.PlayerNext(), false).OnClick(func() {
				s.p.Next()
			})
			// TODO(mygo 1.0): this handler changes s.set.FloatingLyrics, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			f.tool("floating-hide", icon("close"), locales.FloatingLyricsHide(), false).OnClick(func() {
				// The app closes the window, after the frame.
				s.set.FloatingLyrics = false
				s.save()
			})
			if f.source.Source != "" {
				f.credit(f.source).Style(style.SingleLine(true), style.Shrink(1), style.MaxWidth(240), style.Padding(0, 8, 0, 8))
			}
		})
	})
}

// tool is a button of the toolbar: a white glyph, tinted while hovered or
// pressed, dimmed when disabled.
func (f *floating) tool(key string, glyph *ui.SVG, label string, disabled bool) ui.Element {
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	b := f.s.buttonBase().Style(style.Width(28), style.Height(28), style.Radius(14), style.NoShrink(true), style.Cursor(style.CursorPointer)).Label(label).Disabled(disabled)
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case disabled:
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		b.Style(ui.LiveOpacity(0.4))
	case b.Pressed():
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(style.RGBA(255, 255, 255, 0.28))
	case b.Hovered():
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(style.RGBA(255, 255, 255, 0.16))
	}
	b.Children(func() { ui.Icon(glyph).Style(style.FontSize(16), style.TextColor(floatingWhite)) })
	return b
}

// resize makes the strip's text by larger, or smaller below 0, in its
// range.
func (f *floating) resize(by int) {
	s := f.s
	n := min(max(s.set.FloatingLyricsSize+by, settings.MinFloatingLyricsSize), settings.MaxFloatingLyricsSize)
	if n != s.set.FloatingLyricsSize {
		s.set.FloatingLyricsSize = n
		s.save()
	}
}

// backdropSlider sets the opacity of the backdrop, in its steps, from
// the toolbar: a slider without the marks of its steps, which would hang
// below the toolbar. Dragging it keeps the toolbar.
func (f *floating) backdropSlider() {
	s := f.s
	ui.Box().Style(style.Width(20), style.Height(28), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
		ui.Icon(floatingBackdropIcon).Style(style.FontSize(14), style.TextColor(floatingFaint))
	})
	v := float64(s.set.FloatingLyricsBackdrop)
	// TODO(mygo 1.0): ui.Slider takes a signal in 1.0, not a pointer: keep v in a *ui.Signal and pass it
	slider := ui.Slider(&v, 0, 100).Key("floating-backdrop").Style(style.Width(80), style.NoShrink(true)).Label(locales.FloatingLyricsBackdrop())
	// TODO(mygo 1.0): Dragged is gone: .OnPointer gets the moves of a press on the element (Kind ui.PointerMove, X and Y in its box) wherever the pointer goes; .Draggable(offset, ui.DraggableOptions{…}) moves it with a *ui.Signal[ui.Point]
	_, _, f.held = slider.Dragged()
	step := float64(settings.FloatingLyricsOpacityStep)
	// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
	if n := int(math.Round(v/step) * step); slider.Changed() && n != s.set.FloatingLyricsBackdrop {
		s.set.FloatingLyricsBackdrop = n
		s.save()
	}
}
