package main

import (
	"fmt"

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
func (s *shell) backgroundSettings(c *ui.Context) {
	s.group(c, locales.BackgroundTitle(), func() {
		s.pictureRow(c)
		if s.set.Background.File == "" {
			return
		}
		b := &s.set.Background
		s.row(c, locales.BackgroundShow(), locales.BackgroundShowDescription(), func() {
			if s.switchOf(c.Key("background-on"), &b.On).Label(locales.BackgroundShow()).Changed() {
				s.save()
			}
		}, backgroundWords...)
		if !b.On {
			return
		}
		s.levelRow(c, "background-blur", locales.BackgroundBlur(), "", &b.Blur, 0, settings.BackgroundBlurMax, "%d px")
		s.levelRow(c, "background-contrast", locales.BackgroundContrast(), "", &b.Contrast, settings.BackgroundLevelMin, settings.BackgroundLevelMax, "%d%%")
		s.levelRow(c, "background-brightness", locales.BackgroundBrightness(), "", &b.Brightness, settings.BackgroundLevelMin, settings.BackgroundLevelMax, "%d%%")
		s.fitRow(c)
		note := locales.BackgroundDimDescription()
		if held := int(s.pictureDim(s.own.main.built) + 0.5); s.own.main.built != nil && held > b.Dim {
			note += " " + locales.BackgroundDimHeld(held)
		}
		s.levelRow(c, "background-dim", locales.BackgroundDim(), note, &b.Dim, 0, settings.BackgroundDimMax, "%d%%")
		s.levelRow(c, "background-panels", locales.BackgroundPanels(), locales.BackgroundPanelsDescription(), &b.Panels, settings.BackgroundPanelsMin, settings.BackgroundPanelsMax, "%d%%")
		s.row(c, locales.BackgroundMiniPlayer(), "", func() {
			if s.switchOf(c.Key("background-mini"), &b.MiniPlayer).Label(locales.BackgroundMiniPlayer()).Changed() {
				s.save()
			}
		}, backgroundWords...)
		if s.set.NowPlayingGround != settings.GroundTheme {
			s.show(c, func() {
				s.settingRow(c, func(text ui.Element) {
					text.Children(func() { ui.Text(c, locales.BackgroundNowPlaying()).FontSize(s.lk.smallSize()).TextColor(s.lk.muted) })
				}, func() {})
			})
		}
	})
}

// levelRow is a slider row of a whole number in lo to hi, shown by format.
func (s *shell) levelRow(c *ui.Context, key, title, description string, value *int, lo, hi int, format string) {
	s.row(c, title, description, func() {
		v := float64(*value)
		if ui.StepSlider(c.Key(key), &v, float64(lo), float64(hi), 1).Width(200).Label(title).Changed() {
			*value = int(v + 0.5)
			s.save()
		}
		ui.Text(c, fmt.Sprintf(format, *value)).FontSize(s.lk.smallSize()).TextColor(s.lk.muted)
	}, backgroundWords...)
}

// fitRow chooses to fill the window or to show the whole picture.
func (s *shell) fitRow(c *ui.Context) {
	b := &s.set.Background
	s.row(c, locales.BackgroundFit(), locales.BackgroundFitDescription(), func() {
		whole := 0
		if b.Fit == settings.BackgroundWhole {
			whole = 1
		}
		if s.segmented(c, "background-fit", locales.BackgroundFit(), &whole, locales.BackgroundFitFill(), locales.BackgroundFitWhole()) {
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
func (s *shell) pictureRow(c *ui.Context) {
	k := &s.lk
	g := &s.own
	b := &s.set.Background
	has := b.File != ""
	title := locales.BackgroundPicture()
	if !s.findable(title, locales.BackgroundDescription(), backgroundWords...) {
		return
	}
	s.show(c, func() {
		s.settingRow(c, func(text ui.Element) {
			text.Children(func() {
				ui.Text(c, title).FontSize(k.bodySize())
				switch {
				case g.preparing:
					ui.Text(c, locales.BackgroundPreparing()).FontSize(k.smallSize()).TextColor(k.muted)
				case g.gone != "":
					ui.Text(c, g.gone).FontSize(k.smallSize()).TextColor(k.danger)
				case !has:
					ui.Text(c, locales.BackgroundDescription()).FontSize(k.smallSize()).TextColor(k.muted)
				case b.Fit == settings.BackgroundFill:
					ui.Text(c, locales.BackgroundFocalHint()).FontSize(k.smallSize()).TextColor(k.muted)
				}
				if has && c.Preferences().ReduceMotion && g.src.copy != nil && g.src.copy.Info().Animated() {
					ui.Text(c, locales.BackgroundStill()).FontSize(k.smallSize()).TextColor(k.muted)
				}
				if has && g.gone != "" {
					ui.Text(c, locales.BackgroundDescription()).FontSize(k.smallSize()).TextColor(k.muted)
				}
			})
		}, func() {
			ui.Row(c).Gap(12).Children(func() {
				if has {
					s.thumbnail(c)
				}
				ui.Column(c).Gap(8).Children(func() {
					label := locales.BackgroundChoose()
					if has {
						label = locales.BackgroundChange()
					}
					if s.button(c, "background-choose", label, !has).Clicked() && !g.preparing {
						s.chooseBackground()
					}
					if has && s.button(c, "background-remove", locales.BackgroundRemove(), false).Clicked() {
						s.removeBackground()
					}
				})
			})
		})
	})
}

// thumbnail shows the whole picture, small; a click on it sets the focal
// point a fill keeps in view.
func (s *shell) thumbnail(c *ui.Context) {
	k := &s.lk
	g := &s.own
	b := &s.set.Background
	if g.src.copy == nil {
		ui.Box(c.Key("background-thumb")).Size(thumbW, thumbH).Radius(k.radiusSm).Background(k.surface2).Shrink(0)
		return
	}
	if g.src.thumb == nil {
		r, err := g.src.copy.Render(ownbg.Params{Width: 2 * thumbW, Height: 2 * thumbH, Fit: true, Contrast: 100, Brightness: 100, First: true})
		if err == nil {
			g.src.thumb = ui.NewBitmap(r.Frames[0])
		}
	}
	box := ui.Box(c.Key("background-thumb")).Size(thumbW, thumbH).Radius(k.radiusSm).Background(k.surface2).Shrink(0).Clip().
		Label(locales.BackgroundThumbnail()).Cursor(ui.CursorPointer)
	if g.src.thumb == nil {
		return
	}
	bw, bh := g.src.thumb.Size()
	scale := min(float32(thumbW)/float32(bw), float32(thumbH)/float32(bh))
	pw, ph := float32(bw)*scale, float32(bh)*scale
	px, py := (thumbW-pw)/2, (thumbH-ph)/2
	if box.Clicked() && b.Fit == settings.BackgroundFill {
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
			p.Fill(ui.Rect{X: cx - 5, Y: cy - 5, W: 10, H: 10}, ui.Color{R: 255, G: 255, B: 255, A: 255}, 5)
			p.Fill(ui.Rect{X: cx - 3, Y: cy - 3, W: 6, H: 6}, accent, 3)
		}
	})
}
