package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/ownbg"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// The Background picture group of Settings › Appearance (#667): the
// picture of the user's own behind the app (ownground.go).

func init() { addSettings("appearance", 32, (*shell).backgroundSettings) }

// backgroundWords are what a search for the picture also finds.
var backgroundWords = []string{"background", "picture", "photo", "wallpaper", "image", "gif"}

// backgroundSettings is the group, after the theme's options.
func (s *shell) backgroundSettings() {
	s.group(locales.BackgroundTitle(), func() {
		s.pictureRow()
		if s.set.Background.File == "" {
			return
		}
		b := &s.set.Background
		s.row(locales.BackgroundShow(), locales.BackgroundShowDescription(), func() {
			// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.switchOf(&b.On).Label(locales.BackgroundShow()).Changed() {
				s.save()
			}
		}, backgroundWords...)
		if !b.On {
			return
		}
		s.levelRow("background-blur", locales.BackgroundBlur(), "", &b.Blur, 0, settings.BackgroundBlurMax, "%d px")
		s.levelRow("background-contrast", locales.BackgroundContrast(), "", &b.Contrast, settings.BackgroundLevelMin, settings.BackgroundLevelMax, "%d%%")
		s.levelRow("background-brightness", locales.BackgroundBrightness(), "", &b.Brightness, settings.BackgroundLevelMin, settings.BackgroundLevelMax, "%d%%")
		s.fitRow()
		note := locales.BackgroundDimDescription()
		if held := int(s.pictureDim(s.own.main.built) + 0.5); s.own.main.built != nil && held > b.Dim {
			note += " " + locales.BackgroundDimHeld(held)
		}
		s.levelRow("background-dim", locales.BackgroundDim(), note, &b.Dim, 0, settings.BackgroundDimMax, "%d%%")
		s.levelRow("background-panels", locales.BackgroundPanels(), locales.BackgroundPanelsDescription(), &b.Panels, settings.BackgroundPanelsMin, settings.BackgroundPanelsMax, "%d%%")
		s.row(locales.BackgroundMiniPlayer(), "", func() {
			// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.switchOf(&b.MiniPlayer).Label(locales.BackgroundMiniPlayer()).Changed() {
				s.save()
			}
		}, backgroundWords...)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if s.set.NowPlayingGround != settings.GroundTheme {
			s.show(func() {
				s.settingRow(func(text ui.Element) {
					text.Children(func() {
						// TODO(mygo 1.0): .FontSize(s.lk.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(s.lk.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(locales.BackgroundNowPlaying()).Style(style.FontSize(s.lk.smallSize()), style.TextColor(s.lk.muted))
					})
				}, func() {})
			})
		}
	})
}

// levelRow is a slider row of a whole number in lo to hi, shown by format.
func (s *shell) levelRow(key, title, description string, value *int, lo, hi int, format string) {
	s.row(title, description, func() {
		v := float64(*value)
		// TODO(mygo 1.0): ui.StepSlider takes a signal in 1.0, not a pointer: keep v in a *ui.Signal and pass it
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if ui.StepSlider(&v, float64(lo), float64(hi), 1).Key(key).Style(style.Width(200)).Label(title).Changed() {
			*value = int(v + 0.5)
			s.save()
		}
		// TODO(mygo 1.0): .FontSize(s.lk.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(s.lk.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Textf(format, *value).Style(style.FontSize(s.lk.smallSize()), style.TextColor(s.lk.muted))
	}, backgroundWords...)
}

// fitRow chooses to fill the window or to show the whole picture.
func (s *shell) fitRow() {
	b := &s.set.Background
	s.row(locales.BackgroundFit(), locales.BackgroundFitDescription(), func() {
		whole := 0
		if b.Fit == settings.BackgroundWhole {
			whole = 1
		}
		if s.segmented("background-fit", locales.BackgroundFit(), &whole, locales.BackgroundFitFill(), locales.BackgroundFitWhole()) {
			b.Fit = settings.BackgroundFill
			if whole == 1 {
				b.Fit = settings.BackgroundWhole
			}
			s.save()
		}
	}, backgroundWords...)
}

// thumbW and thumbH are the box of the picture's thumbnail.
const thumbW, thumbH = 192, 108

// pictureRow shows the picture, as a thumbnail that sets the focal point
// where it is clicked, with the buttons to choose, change and remove it.
func (s *shell) pictureRow() {
	c := ui.Current()
	k := &s.lk
	g := &s.own
	b := &s.set.Background
	has := b.File != ""
	title := locales.BackgroundPicture()
	if !s.findable(title, locales.BackgroundDescription(), backgroundWords...) {
		return
	}
	s.show(func() {
		s.settingRow(func(text ui.Element) {
			text.Children(func() {
				// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(title).Style(style.FontSize(k.bodySize()))
				// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				switch {
				case g.preparing:
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(locales.BackgroundPreparing()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
				case g.gone != "":
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(k.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(g.gone).Style(style.FontSize(k.smallSize()), style.TextColor(k.danger))
				case !has:
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(locales.BackgroundDescription()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
				case b.Fit == settings.BackgroundFill:
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(locales.BackgroundFocalHint()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if has && c.Preferences().ReduceMotion && g.src.copy != nil && g.src.copy.Info().Animated() {
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(locales.BackgroundStill()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if has && g.gone != "" {
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(locales.BackgroundDescription()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
				}
			})
		}, func() {
			ui.Row().Style(style.Gap(12)).Children(func() {
				if has {
					s.thumbnail()
				}
				ui.Column().Style(style.Gap(8)).Children(func() {
					label := locales.BackgroundChoose()
					if has {
						label = locales.BackgroundChange()
					}
					// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
					if s.button("background-choose", label, !has).Clicked() && !g.preparing {
						s.chooseBackground()
					}
					// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
					if has && s.button("background-remove", locales.BackgroundRemove(), false).Clicked() {
						s.removeBackground()
					}
				})
			})
		})
	})
}

// thumbnail shows the whole picture, small; a click on it sets the focal
// point a fill keeps in view.
func (s *shell) thumbnail() {
	k := &s.lk
	g := &s.own
	b := &s.set.Background
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if g.src.copy == nil {
		// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(k.surface2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Key("background-thumb").Style(style.Width(thumbW), style.Height(thumbH), style.Radius(k.radiusSm), style.Background(k.surface2), style.NoShrink(true))
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if g.src.thumb == nil {
		r, err := g.src.copy.Render(ownbg.Params{Width: 2 * thumbW, Height: 2 * thumbH, Fit: true, Contrast: 100, Brightness: 100, First: true})
		if err == nil {
			g.src.thumb = ui.NewBitmap(r.Frames[0])
		}
	}
	// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(k.surface2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	box := ui.Box().Key("background-thumb").Style(style.Width(thumbW), style.Height(thumbH), style.Radius(k.radiusSm), style.Background(k.surface2), style.NoShrink(true), style.Overflow(style.Clip), style.Cursor(style.CursorPointer)).Label(locales.BackgroundThumbnail())
	if g.src.thumb == nil {
		return
	}
	bw, bh := g.src.thumb.Size()
	scale := min(float32(thumbW)/float32(bw), float32(thumbH)/float32(bh))
	pw, ph := float32(bw)*scale, float32(bh)*scale
	px, py := (thumbW-pw)/2, (thumbH-ph)/2
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if box.Clicked() && b.Fit == settings.BackgroundFill {
		// TODO(mygo 1.0): PointerPosition is gone: .OnPointerMove(func(x, y float32) { … }), or X and Y of .OnPointer's ui.PointerEvent
		if x, y, ok := box.PointerPosition(); ok {
			b.FocalX = float64(min(max((x-px)/pw, 0), 1))
			b.FocalY = float64(min(max((y-py)/ph, 0), 1))
			s.save()
		}
	}
	fit, fx, fy := b.Fit, float32(b.FocalX), float32(b.FocalY)
	accent := k.accent
	thumb := g.src.thumb
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		p.ImageRegion(thumb, ui.Rect{W: float32(bw), H: float32(bh)}, ui.Rect{X: r.X + px, Y: r.Y + py, W: pw, H: ph}, ui.ImageOptions{})
		if fit == settings.BackgroundFill {
			cx, cy := r.X+px+fx*pw, r.Y+py+fy*ph
			p.Fill(ui.Rect{X: cx - 5, Y: cy - 5, W: 10, H: 10}, style.RGB(255, 255, 255), 5)
			p.Fill(ui.Rect{X: cx - 3, Y: cy - 3, W: 6, H: 6}, accent, 3)
		}
	})
}
