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
	// floatingBarGap is the gap between the toolbar's controls, and
	// floatingTools how wide they are with it: seven buttons, the slider with
	// its icon, and the room at both ends.
	floatingBarGap = 2
	floatingTools  = 7*28 + 20 + 80 + 8*floatingBarGap + 2*6
	// floatingExtras is about how wide the quality's badge and the lyrics'
	// credit are after them: with both, the toolbar is in the middle.
	floatingExtras = 190
)

// The strip's inks, whatever the theme, over whatever is under it: white
// words, the line's words to come and the next line fainter, and the
// shadow they cast.
var (
	floatingWhite  = style.RGB(255, 255, 255)
	floatingFaint  = style.RGBA(255, 255, 255, 0.62)
	floatingShadow = style.RGBA(0, 0, 0, 0.85)
	// floatingBarGround is what the toolbar lies on, over the backdrop.
	floatingBarGround = style.RGBA(0, 0, 0, 0.55)
	// floatingBadge are the colours of the quality's badge in the toolbar.
	floatingBadge = badgeInks{ink: floatingWhite, lit: floatingWhite, hover: floatingWhite.Alpha(0.16), press: floatingWhite.Alpha(0.24)}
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
	// quality has the main window show the Audio quality sheet.
	quality func()
	// held is set while the backdrop's slider is dragged, which keeps the
	// toolbar, wherever the pointer goes.
	held *ui.Signal[bool]
	// source is the lyrics the lines show, for the credit in the toolbar:
	// none while they show none. sourceN counts its changes.
	source  lyrics.Lyrics
	sourceN *ui.Signal[int]
}

// sourceVer counts the changes of source, which the toolbar follows.
func (f *floating) sourceVer() *ui.Signal[int] {
	if f.sourceN == nil {
		f.sourceN = ui.NewSignal(0)
	}
	return f.sourceN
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
	f.quality = func() { s.svc.System.OpenMainWindow(app.AudioQualityPath) }
	f.locked = s.set.FloatingLyricsLocked
	letClicksThrough(win, f.locked)
	keepKeyboardAway(win)
	s.follow(s.followQuality())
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

// view builds the strip: the backdrop, the lines and, under the pointer
// while unlocked, the toolbar over them. It runs once; the lines follow
// the player, and the strip is made again as it is locked or unlocked.
func (f *floating) view() {
	c := ui.Current()
	s := f.s
	s.setCtx(c)
	ui.OnCleanup(func() { s.setCtx(nil) })
	// The theme is the shell's, with no background.
	s.mountWith(func(k *look) *ui.Theme {
		f.theme = k.theme
		f.theme.Background = style.Transparent
		return &f.theme
	})
	f.held = ui.NewSignal(false)
	c.Root().Style(style.Background(style.Transparent))
	// Escape does nothing: on macOS it would close the panel.
	ui.Shortcut(0, ui.KeyEscape, func() {})
	// The zoom, the accent as the artwork gives it as in the main window,
	// and the lock, as the settings change.
	s.keepUp(f.keep)
	s.toastSoon()
	locked := ui.NewMemo(func() bool { return s.prefs.Get().FloatingLyricsLocked })
	_, hasTrack := s.st.Current()
	// With nothing to play the app closes the window.
	ui.Show(func() bool { _, ok := s.play.Get().Current(); return ok || hasTrack }, func() {
		ui.DynamicOn(locked.Get, f.strip)
	})
}

// keep is what the strip did in every frame before MyGo 1.0: the zoom, the
// accent that follows the artwork, and the lock the window was given last.
func (f *floating) keep() {
	s := f.s
	c := ui.Current()
	s.zoom = floatingZoom(s.set.Zoom)
	c.SetZoom(float32(s.zoom))
	s.followArtwork()
	if locked := s.set.FloatingLyricsLocked; locked != f.locked && f.lock != nil {
		f.locked = locked
		f.lock(locked)
	}
}

// strip is the strip, locked or not.
func (f *floating) strip(locked bool) {
	s := f.s
	root := ui.Box().Key("floating").Style(style.Width(style.Fill), style.Height(style.Fill))
	over := ui.NewSignal(false)
	hover := ui.NewMemo(func() bool { return !locked && (over.Get() || f.held.Get()) })
	if !locked {
		root.OnHover(over.Set)
	}
	// The toolbar's slider lets go as the toolbar goes.
	ui.Watch(hover.Get, func(on, _ bool) {
		if !on {
			f.held.Set(false)
		}
	})
	backdrop := ui.AnimateTo(func() float32 {
		b := float32(s.prefs.Get().FloatingLyricsBackdrop) / 100
		if hover.Get() {
			b = max(b, floatingHoverBackdrop)
		}
		return b
	}, ui.Animation{Duration: 150 * time.Millisecond})
	ui.Effect(func() {
		backdrop.Get()
		root.Repaint()
	})
	root.Draw(func(p *ui.Painter, r ui.Rect) {
		if b := backdrop.Peek(); b > 0 {
			p.Fill(r, style.RGBA(0, 0, 0, b), floatingRadius)
		}
	})
	if !locked {
		root.DragWindow()
	}
	room := ui.AnimateTo(func() float32 { return b2f(hover.Get()) * floatingBarRoom }, ui.Animation{Duration: 150 * time.Millisecond})
	root.Children(func() {
		ui.Column().Key("floating-lines").Style(style.Width(style.Fill), style.Height(style.Fill), style.Justify(style.Center), style.Align(style.Center), style.Overflow(style.Clip),
			style.Dynamic(func() style.Attr {
				set := s.prefs.Get()
				return style.Of(style.Padding(room.Get(), 24, 0, 24), style.Gap(float32(set.FloatingLyricsSize)/8), style.Opacity(float32(set.FloatingLyricsOpacity)/100))
			})).
			Children(func() {
				// The song that plays: the lines are made again as it changes.
				ui.DynamicOn(s.curEntry.Get, func(entryNow) {
					cur, ok := s.st.Current()
					if !ok {
						return
					}
					s.island(func() {
						s.prefs.Get()
						f.lines(cur.Track, func() bool { return !hover.Get() })
					})
				})
			})
		ui.Show(hover.Get, f.toolbar)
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
	return ui.Text(text).Style(style.FontSize(size), style.FontWeight(600), style.TextColor(ink), ui.TextShadow(x, y, blur, floatingShadow), style.TextAlign(style.Center), style.MaxLines(2), style.MinWidth(0))
}

// line is text for a line of the lyrics, in their face.
func (f *floating) line(text string, size float32, ink style.Color) ui.Element {
	return f.text(text, size, ink).Style(style.Font(f.s.lk.lyricsFace()))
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
func (f *floating) lines(t media.Track, credit func() bool) {
	s := f.s
	f.source = lyrics.Lyrics{}
	// The toolbar's credit follows what the lines found, once they are made.
	defer ui.Current().Post(func() { f.sourceVer().Set(f.sourceVer().Peek() + 1) })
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
	at := ui.NewMemo(func() int {
		s.pos.Get()
		return s.sungAt(t, ly)
	})
	ui.DynamicOn(at.Get, func(at int) {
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
			f.line(meaning, size/2, floatingFaint)
		}
		if s.set.FloatingLyricsNext && at+1 < len(ly.Lines) {
			next, _, _ := x.line(at+1, ly.Lines[at+1].Text)
			if next == "" {
				next = "♪"
			}
			f.line(next, size/2, floatingFaint)
		}
	})
	ui.Show(func() bool { return credit() && s.pos.Get() < floatingCredit }, func() {
		f.credit(ly).Style(style.MaxLines(1))
	})
}

// sung is a line sung now, size high: its words light up in the strip's
// colour as they're sung, where they have times, and the whole of it
// otherwise. The lit and the unlit cast the words' shadow.
func (f *floating) sung(text string, size float32, words []lyrics.Word, shift time.Duration) {
	if len(words) == 0 {
		f.line(text, size, f.lit())
		return
	}
	k := &f.s.lk
	x, y, blur := floatingShadowOf(size)
	e := ui.Text(text).Style(style.FontSize(size), style.TextAlign(style.Center), style.MinWidth(0))
	look := sungLook{shadow: ui.TextShadow(x, y, blur, floatingShadow), align: style.Center}
	f.s.sungTextWith(e, text, ui.Font{Family: k.lyricsFace(), Size: size, Weight: 600}, f.lit(), floatingFaint, words, 0, 0,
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
	at := ui.NewMemo(func() int {
		return max(chapterAt(chapters[:in], s.pos.Get()+lyricsLead(s.play.Get().Speed), limit), 0)
	})
	ui.DynamicOn(at.Get, func(at int) {
		f.text(chapters[at].Title, f.size(), f.lit())
		if s.set.FloatingLyricsNext && at+1 < in {
			f.text(chapters[at+1].Title, f.size()/2, floatingFaint)
		}
	})
}

// credit names where the lyrics ly come from, and who gave them to it, as
// the lyrics panel does, small.
func (f *floating) credit(ly lyrics.Lyrics) ui.Element {
	x, y, blur := floatingShadowOf(12)
	return ui.RichText(func() {
		f.s.creditParts(ly)
	}).Style(style.FontSize(12), style.TextColor(floatingFaint), ui.TextShadow(x, y, blur, floatingShadow), style.TextAlign(style.Center), style.MinWidth(0))
}

// toolbar is the strip's controls, at its top, under the pointer while
// it's unlocked: lock it, its text smaller and larger, its backdrop's
// opacity, the transport, and hide it; then the badge of the quality of what
// plays, where the strip has room for it beside the credit of the lyrics, and
// that. The controls stay where they are as those change with the song: a
// second click on Next is not on the button after it.
func (f *floating) toolbar() {
	c := ui.Current()
	s := f.s
	size := c.Size()
	left := func() float32 { return max((size.Get().Width-floatingTools-floatingExtras)/2, 8) }
	room := func() float32 { return size.Get().Width - 8 - left() }
	ui.Row().Key("floating-bar-place").Style(style.Position(style.Absolute), style.Left(left), style.Top(6)).PassThrough(true).Children(func() {
		bar := ui.Row().Key("floating-bar").Direction(ui.LeftToRight).Style(style.Height(34), style.Padding(0, 6, 0, 6), style.Gap(floatingBarGap), style.Align(style.Center), style.Radius(17), style.Background(floatingBarGround), style.MaxWidth(room), style.MinWidth(0))
		bar.Children(func() {
			f.tool("floating-lock", constantIcon(floatingLockIcon), is(locales.FloatingLyricsLock()), never).OnClick(func() {
				s.set.FloatingLyricsLocked = true
				s.save()
			})
			f.tool("floating-smaller", constantIcon(floatingSmallerIcon), is(locales.FloatingLyricsSmaller()), func() bool {
				return s.prefs.Get().FloatingLyricsSize <= settings.MinFloatingLyricsSize
			}).OnClick(func() {
				f.resize(-settings.FloatingLyricsSizeStep)
			})
			f.tool("floating-larger", constantIcon(floatingLargerIcon), is(locales.FloatingLyricsLarger()), func() bool {
				return s.prefs.Get().FloatingLyricsSize >= settings.MaxFloatingLyricsSize
			}).OnClick(func() {
				f.resize(settings.FloatingLyricsSizeStep)
			})
			f.backdropSlider()
			f.tool("floating-previous", func() *ui.SVG { return icon("previous") }, is(locales.PlayerPrevious()), never).OnClick(func() {
				s.p.Previous()
			})
			f.tool("floating-toggle",
				func() *ui.SVG { name, _ := toggleOf(s.play.Get()); return icon(name) },
				func() string { _, label := toggleOf(s.play.Get()); return label },
				func() bool { return s.play.Get().Loading }).OnClick(func() {
				s.p.Toggle()
			})
			f.tool("floating-next", func() *ui.SVG { return icon("next") }, is(locales.PlayerNext()), never).OnClick(func() {
				s.p.Next()
			})
			f.tool("floating-hide", func() *ui.SVG { return icon("close") }, is(locales.FloatingLyricsHide()), never).OnClick(func() {
				// The app closes the window, after the frame.
				s.set.FloatingLyrics = false
				s.save()
			})
			// How wide the credit is, whole: it comes before the badge, as the
			// lyrics' licence asks for it.
			credit := ui.NewSignal(float32(0))
			credited := func() bool { f.sourceVer().Get(); return f.source.Source != "" }
			badge := s.badgeRoom(floatingBarGap, s.lyricsBadge, func() float32 {
				spare := room() - floatingTools
				if credited() {
					spare -= credit.Get() + floatingBarGap
				}
				return spare
			})
			ui.Show(s.lyricsBadge, func() {
				s.barBadgeButton(badge, func(q app.AudioQuality, marks []qualityMark) {
					b, _ := s.badgeButton("floating-quality", q, marks, floatingBadge)
					b.Style(style.Height(28), style.Radius(14)).OnClick(f.quality)
				})
			})
			// Of the song that plays, which another one's may follow at once.
			ui.DynamicOn(f.sourceVer().Get, func(int) {
				if f.source.Source == "" {
					return
				}
				line := func() ui.Element {
					return f.credit(f.source).Style(style.SingleLine(true), style.Shrink(1), style.MaxWidth(240), style.Padding(0, 8, 0, 8))
				}
				// The same line, never seen, tells its width.
				var whole ui.Reader[ui.Size]
				ui.Row().Style(style.Position(style.Absolute), style.Width(400), style.Opacity(0)).IgnoreInput(true).AccessHidden(true).Children(func() {
					probe := ui.Row().Style(style.NoShrink(true))
					probe.Children(func() { line() })
					whole = probe.Size()
				})
				ui.Watch(func() float32 { return whole.Get().Width }, func(w, _ float32) { credit.Set(w) })
				line()
			})
		})
	})
}

// constantIcon is an icon that never changes, as a button asks for it.
func constantIcon(svg *ui.SVG) func() *ui.SVG { return func() *ui.SVG { return svg } }

// tool is a button of the toolbar: a white glyph, tinted while hovered or
// pressed, dimmed when disabled.
func (f *floating) tool(key string, glyph func() *ui.SVG, label func() string, disabled func() bool) ui.Element {
	b := f.s.buttonBase().Key(key).Style(style.Width(28), style.Height(28), style.Radius(14), style.NoShrink(true), style.Cursor(style.CursorPointer),
		style.Hover(style.Background(style.RGBA(255, 255, 255, 0.16))), style.Pressed(style.Background(style.RGBA(255, 255, 255, 0.28))),
		style.Disabled(style.Opacity(0.2), style.Background(style.Transparent))).Label(label).Disabled(disabled)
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
	v := ui.NewSignal(float64(s.set.FloatingLyricsBackdrop))
	slider := ui.Slider(v, 0, 100).Key("floating-backdrop").Style(style.Width(80), style.NoShrink(true)).Label(locales.FloatingLyricsBackdrop()).
		Value(func() string { return percentOf(v.Get() / 100) })
	slider.OnPress(f.held.Set)
	staysAsTaken(slider, v, slide{hi: 100, pad: sliderPad}, lineWay() == ui.RightToLeft)
	step := float64(settings.FloatingLyricsOpacityStep)
	slider.OnChange(func() {
		if n := int(math.Round(v.Peek()/step) * step); n != s.set.FloatingLyricsBackdrop {
			s.set.FloatingLyricsBackdrop = n
			s.save()
		}
	})
}
