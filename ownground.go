package main

// The picture of the user's own behind the app (#667): a PNG, JPEG, WebP or
// GIF that replaces the theme's ground while it is on, in every theme, in
// the main window and, unless the setting says otherwise, in the mini
// player. The now playing page shows its own ground instead, when the
// settings give it one (nowground.go); Terminal's scanlines draw over it.
//
// The copy MixMusic keeps (internal/ownbg) is decoded once. For each size
// of the window and each blur, contrast, brightness, fit and focal point,
// it is drawn once, into frames no larger than the window, and often a
// good deal smaller, as a blurred picture needs no more pixels than its
// blur leaves it; the GPU stretches them. A GIF's frames are drawn that way
// beside the main thread, its first frame at once, and paint in the
// ground's own painter, each as it comes due by the painter's time, as the
// GIF covers of #569 do (frameclock.go): no page is built again for a
// frame, a window that is hidden or minimized paints nothing and so
// stands still, and under reduced motion the first frame holds. The dim is
// laid over the frames as the paint goes, so a slider moves it at once, and
// never goes below what keeps muted text readable over the picture's
// brightest part, or its darkest in a light theme (docs/themes.md).
//
// Panels over the picture (panelFill) are as translucent as Panels says: the
// sidebar, the side panel, the player bar, the search box and the dialogs.

import (
	"image/color"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/ownbg"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// ownStep is how many DIPs the sizes of the window round up to, so that
// dragging its edge doesn't draw the picture again at every pixel.
const ownStep = 64

// ownKey is what a drawing of the picture depends on.
type ownKey struct {
	file                       string
	w, h                       int
	blur, contrast, brightness int
	fit                        bool
	// fx and fy are the focal point, in hundredths.
	fx, fy int
}

// ownKeyOf is the key of the picture of b in a window of w by h DIPs.
func ownKeyOf(b settings.Background, w, h int) ownKey {
	round := func(v, most int) int { return min((max(v, 1)+ownStep-1)/ownStep*ownStep, most) }
	return ownKey{b.File, round(w, ownbg.ScreenW), round(h, ownbg.ScreenH), b.Blur, b.Contrast, b.Brightness,
		b.Fit == settings.BackgroundWhole, int(b.FocalX*100 + 0.5), int(b.FocalY*100 + 0.5)}
}

func (k ownKey) params(first bool) ownbg.Params {
	return ownbg.Params{Width: k.w, Height: k.h, Blur: k.blur, Contrast: k.contrast, Brightness: k.brightness,
		Fit: k.fit, FocalX: float64(k.fx) / 100, FocalY: float64(k.fy) / 100, First: first}
}

// ownBuilt is the picture drawn for a key: its frames, the bitmap that
// shows the one due, and the clock that says which.
type ownBuilt struct {
	key ownKey
	r   *ownbg.Rendered
	bmp *ui.Bitmap
	// cur is the frame the bitmap shows.
	cur   int
	clock frameClock
	// full is set once every frame is drawn: a GIF's first comes first.
	full bool
}

func newOwnBuilt(key ownKey, r *ownbg.Rendered, full bool) *ownBuilt {
	b := &ownBuilt{key: key, r: r, bmp: ui.NewBitmap(r.Frames[0]), full: full}
	b.clock.end = r.Delays[0]
	return b
}

// show paints b over r: the part of it around the focal point it was drawn
// for, filling r, or all of it in the middle of r. alpha is how far it has
// faded in.
func (b *ownBuilt) show(p *ui.Painter, r ui.Rect, alpha float32) {
	w, h := b.bmp.Size()
	bw, bh := float32(w), float32(h)
	if bw <= 0 || bh <= 0 {
		return
	}
	src, dst := coverCrop(b.bmp, r), r
	if b.key.fit {
		src = ui.Rect{W: bw, H: bh}
		scale := min(r.W/bw, r.H/bh)
		dst = ui.Rect{X: r.X + (r.W-bw*scale)/2, Y: r.Y + (r.H-bh*scale)/2, W: bw * scale, H: bh * scale}
	}
	var tint style.Color
	if alpha < 1 {
		tint = col(color.NRGBA{R: 255, G: 255, B: 255, A: uint8(255 * alpha)})
	}
	p.ImageRegion(b.bmp, src, dst, ui.ImageOptions{Tint: tint})
}

// advance shows the frame of b that is due at the painter's time: the first
// only, while the computer asks for less motion.
func (b *ownBuilt) advance(p *ui.Painter, still bool) {
	n := len(b.r.Frames)
	if n < 2 {
		return
	}
	set := func(i int) {
		b.cur = i
		b.bmp.Update(b.r.Frames[i])
	}
	if still {
		if b.cur != 0 {
			set(0)
			b.clock = frameClock{end: b.r.Delays[0]}
		}
		return
	}
	b.clock.run(p, true, func() (time.Duration, bool) {
		set((b.cur + 1) % n)
		return b.r.Delays[b.cur], true
	})
}

// ownView is the picture as one window shows it: the main window's, and
// the mini player's, which are of different sizes.
type ownView struct {
	built, prev *ownBuilt
	fadeAt      time.Time
	// busy is set while the frames of a GIF are drawn beside the main
	// thread.
	busy bool
}

// ownSource is the copy of the picture, opened, and a thumbnail of it.
type ownSource struct {
	file    string
	copy    *ownbg.Copy
	opening bool
	// bad is set for a copy that doesn't open or draw, which is forgotten.
	bad   bool
	thumb *ui.Bitmap
}

// ownGround is what the shell keeps of the picture behind the app.
type ownGround struct {
	src        ownSource
	main, mini ownView
	// gone says why the picture was forgotten, until another is chosen.
	gone string
	// chosen is the copy just made of a file the user chose, which fades in.
	chosen string
	// preparing is set while a chosen file is read and its copy kept.
	preparing bool
}

// drop lets go of the picture, as it is turned off or removed.
func (g *ownGround) drop() {
	if g.src.copy != nil {
		g.src.copy.Release()
	}
	*g = ownGround{gone: g.gone, preparing: g.preparing, chosen: g.chosen}
}

// ownCopy returns the copy named file once it is open: nil while it opens,
// and for one that is missing or unreadable, which is forgotten.
func (s *shell) ownCopy(file string) *ownbg.Copy {
	g := &s.own
	if g.src.file == file {
		return g.src.copy
	}
	if g.src.copy != nil {
		g.src.copy.Release()
	}
	g.src = ownSource{file: file}
	// What the views show stays, to fade out as the new picture fades in.
	g.main, g.mini = ownView{built: g.main.built}, ownView{built: g.mini.built}
	path := s.svc.System.BackgroundFile(file)
	if _, err := os.Stat(path); path == "" || err != nil {
		s.forgetBackground(file, locales.BackgroundMissing())
		return nil
	}
	if strings.EqualFold(filepath.Ext(path), ".gif") {
		// Reading a GIF's blocks takes a while: beside the main thread.
		g.src.opening = true
		go func() {
			cp, err := ownbg.Open(path)
			s.update(func() {
				if g.src.file != file {
					return
				}
				g.src.opening = false
				if err != nil {
					log.Printf("mixmusic: the picture behind the app: %v", err)
					s.forgetBackground(file, locales.BackgroundUnreadable())
					return
				}
				g.src.copy = cp
				s.ownChanged()
			})
		}()
		return nil
	}
	cp, err := ownbg.Open(path)
	if err != nil {
		log.Printf("mixmusic: the picture behind the app: %v", err)
		s.forgetBackground(file, locales.BackgroundUnreadable())
		return nil
	}
	g.src.copy = cp
	return cp
}

// forgetBackground forgets the picture file, which is missing or won't
// read, and says why in its group.
func (s *shell) forgetBackground(file, why string) {
	g := &s.own
	g.src.bad = true
	s.update(func() {
		if s.set.Background.File != file {
			return
		}
		g.gone = why
		s.touch()
		s.set.Background.File = ""
		s.save()
	})
}

// ownPaint paints the picture on the window's box, or is nil while it
// doesn't show there.
func (s *shell) ownPaint(mini bool) func(p *ui.Painter, r ui.Rect) {
	c := ui.Current()
	b := s.set.Background
	g := &s.own
	if !b.Shows() {
		if g.src.file != "" {
			g.drop()
		}
		return nil
	}
	if mini && !b.MiniPlayer {
		g.mini = ownView{}
		return nil
	}
	cp := s.ownCopy(b.File)
	v := &g.main
	if mini {
		v = &g.mini
	}
	sz := c.Size().Peek()
	w, h := sz.Width, sz.Height
	still := c.Preferences().ReduceMotion
	if cp != nil {
		v.ensure(s, ownKeyOf(b, int(w), int(h)), still)
	}
	cur := v.built
	if cur == nil {
		return nil
	}
	k := &s.lk
	dim := float64(s.pictureDim(cur)) / 100
	bg := col(inksOf(k).bg)
	prev, at := v.prev, v.fadeAt
	return func(p *ui.Painter, r ui.Rect) {
		shown := float32(1)
		if prev != nil || !at.IsZero() {
			shown = ui.EaseOut(min(max(float32(p.Now().Sub(at))/float32(tintFade), 0), 1))
		}
		if shown < 1 {
			if prev != nil {
				prev.show(p, r, 1)
			}
			p.AnimationFrame()
		}
		cur.advance(p, still)
		cur.show(p, r, shown)
		if dim > 0 {
			p.Fill(r, withAlpha(bg, dim), 0)
		}
	}
}

// pictureDim is the dim the picture gets, in per cent: what the setting
// says, or the least that keeps the muted text readable over the
// picture's brightest part, or its darkest in a light theme.
func (s *shell) pictureDim(b *ownBuilt) float64 {
	user := float64(s.set.Background.Dim) / 100
	if b == nil {
		return user * 100
	}
	k := &s.lk
	ink := b.r.Bright
	if !k.dark {
		ink = b.r.Dark
	}
	g := inksOf(k)
	if g.readOn(mix(ink, g.bg, user)) {
		return user * 100
	}
	lo, hi := user, 1.0
	for range 10 {
		mid := (lo + hi) / 2
		if g.readOn(mix(ink, g.bg, mid)) {
			hi = mid
		} else {
			lo = mid
		}
	}
	return hi * 100
}

// ensure has v draw the picture for key: a still at once, a GIF's first
// frame at once, when there is none yet or it is another picture, and the
// rest of its frames beside the main thread, where the one shown stays
// until they come.
func (v *ownView) ensure(s *shell, key ownKey, still bool) {
	cp := s.own.src.copy
	animated := cp.Info().Animated()
	if v.built != nil && v.built.key == key && (v.built.full || !animated) || v.busy {
		return
	}
	if !animated || v.built == nil || v.built.key.file != key.file {
		r, err := cp.Render(key.params(animated))
		if err != nil {
			log.Printf("mixmusic: drawing the picture behind the app: %v", err)
			s.forgetBackground(key.file, locales.BackgroundUnreadable())
			return
		}
		v.install(s, newOwnBuilt(key, r, !animated), still)
		if !animated {
			return
		}
	}
	v.busy = true
	go func() {
		r, err := everyFrame(cp, key)
		s.update(func() {
			if s.own.src.copy != cp {
				return
			}
			v.busy = false
			if err != nil {
				log.Printf("mixmusic: drawing the frames of the picture behind the app: %v", err)
				return
			}
			if v.built != nil && v.built.key.file == key.file {
				// The same picture, with all its frames: it goes on from
				// the frame it showed.
				b := newOwnBuilt(key, r, true)
				if v.built.cur < len(r.Frames) {
					b.cur = v.built.cur
					b.bmp.Update(r.Frames[b.cur])
					b.clock.end = r.Delays[b.cur]
				}
				v.built = b
				s.ownChanged()
			}
		})
	}()
}

// everyFrame draws every frame of a GIF, for key; tests hold it back.
var everyFrame = func(cp *ownbg.Copy, key ownKey) (*ownbg.Rendered, error) { return cp.Render(key.params(false)) }

// install shows b, fading in over the picture before it, or over the
// theme's ground when it is a picture the user just chose; at once while
// the computer asks for less motion, and for the picture at start.
func (v *ownView) install(s *shell, b *ownBuilt, still bool) {
	c := ui.Current()
	g := &s.own
	fade := !still && (v.built != nil && v.built.key.file != b.key.file || g.chosen == b.key.file)
	if fade {
		v.prev, v.fadeAt = v.built, c.Now()
	} else {
		v.prev, v.fadeAt = nil, time.Time{}
	}
	if v.built == nil || v.built.key.file != b.key.file || v.built.r.Bright != b.r.Bright || v.built.r.Dark != b.r.Dark {
		// This runs as the window paints, which changes no signal.
		s.update(s.ownChanged)
	}
	v.built = b
}

// ownChanged tells what shows the picture behind the app, or through what
// covers it, that it came, came whole, or was drawn brighter or darker,
// which Settings' note under Dim tells of. While a slider is held, the rows
// stay, which made again would take it from under the hand (saveSlid): they
// are made as it lets go (slideHold).
func (s *shell) ownChanged() {
	s.ownVer.Set(s.ownVer.Peek() + 1)
	if s.slideHolds > 0 {
		s.slideTouch = true
		return
	}
	s.touch()
}

// panelFill is fill, the fill of a panel over the ground, as translucent
// as Panels says while the picture shows behind it, so that the picture
// shows through; fill as it is otherwise. A binding that calls it follows
// the picture and the settings.
func (s *shell) panelFill(fill style.Color) style.Color {
	s.prefs.Get()
	s.ownVer.Get()
	b := s.set.Background
	if !b.Shows() || s.own.main.built == nil {
		return fill
	}
	return withAlpha(col(over(nrgba(fill), nrgba(s.lk.bg))), float64(b.Panels)/100)
}

// chooseBackground asks the user for a picture, beside the main thread,
// and keeps a copy of the one they choose. A file that is refused leaves the
// picture there is, and says why.
func (s *shell) chooseBackground() {
	win := s.win
	g := &s.own
	go func() {
		paths, err := openFileDialog(mygo.OpenDialogOptions{Parent: win, Title: locales.BackgroundChooseTitle(),
			Filters: []mygo.FileFilter{{Name: locales.BackgroundFilterPictures(), Extensions: []string{"png", "jpg", "jpeg", "webp", "gif"}},
				{Name: locales.ColorFileFilterAll(), Extensions: []string{"*"}}}})
		if err != nil || len(paths) == 0 {
			if err != nil {
				s.update(func() { s.tell(noticeOf(err)) })
			}
			return
		}
		s.update(func() { g.preparing = true; s.touch() })
		name, _, err := s.svc.System.ChooseBackground(paths[0])
		s.update(func() {
			g.preparing = false
			s.touch()
			if err != nil {
				s.tell(player.Notice{Message: locales.BackgroundFailed(filepath.Base(paths[0]), errorText(err)), Error: true})
				return
			}
			s.useBackground(name)
		})
	}()
}

// useBackground makes the copy name the picture behind the app: on, with
// its focal point in the middle, and the sliders as they were.
func (s *shell) useBackground(name string) {
	b := &s.set.Background
	b.File, b.On, b.FocalX, b.FocalY = name, true, 0.5, 0.5
	s.own.gone, s.own.chosen = "", name
	s.touch()
	s.save()
	s.svc.System.KeepBackground(name)
}

// removeBackground removes the picture and its copy.
func (s *shell) removeBackground() {
	s.set.Background.File = ""
	s.own.drop()
	s.own.gone, s.own.chosen = "", ""
	s.touch()
	s.save()
	s.svc.System.KeepBackground("")
}
