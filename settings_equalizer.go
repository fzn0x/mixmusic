package main

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// eqPresets are the equalizer's built-in presets, by id, each written for
// its bands: the names they show are eqPresetLabel's.
var eqPresets = []struct {
	id    string
	gains [10]float64
}{
	{"flat", [10]float64{}},
	{"bass", [10]float64{6, 5, 4, 2, 0, 0, 0, 0, 0, 0}},
	{"bass-cut", [10]float64{-6, -5, -4, -2, -1, 0, 0, 0, 0, 0}},
	{"treble", [10]float64{0, 0, 0, 0, 0, 1, 2, 4, 5, 6}},
	{"treble-cut", [10]float64{0, 0, 0, 0, 0, -1, -2, -4, -5, -6}},
	{"vocal", [10]float64{-2, -1, 0, 2, 4, 4, 3, 1, 0, -1}},
	{"spoken", [10]float64{-6, -4, -1, 1, 3, 4, 4, 2, 0, -3}},
	{"acoustic", [10]float64{3, 2, 1, 1, 2, 1, 2, 2, 2, 1}},
	{"classical", [10]float64{3, 2, 1, 0, 0, 0, -1, -1, 1, 3}},
	{"dance", [10]float64{6, 5, 2, 0, -1, -2, -1, 1, 3, 4}},
	{"electronic", [10]float64{5, 4, 1, 0, -1, 1, 0, 1, 4, 5}},
	{"hip-hop", [10]float64{6, 5, 2, 3, -1, -1, 1, -1, 2, 3}},
	{"jazz", [10]float64{3, 2, 1, 2, -1, -1, 0, 1, 2, 3}},
	{"metal", [10]float64{4, 3, 1, -1, -2, 0, 2, 4, 4, 3}},
	{"piano", [10]float64{1, 1, 0, 2, 3, 1, 3, 4, 2, 2}},
	{"pop", [10]float64{-1, 0, 2, 3, 3, 1, 0, 0, 1, 1}},
	{"rnb", [10]float64{4, 6, 4, 1, -2, -1, 2, 2, 3, 3}},
	{"rock", [10]float64{4, 3, 2, 0, -1, 0, 2, 3, 4, 4}},
	{"live", [10]float64{-2, 0, 2, 3, 3, 3, 2, 1, 1, 1}},
	{"late-night", [10]float64{4, 3, 1, 0, 0, 0, 0, 1, 2, 3}},
	{"lofi", [10]float64{-3, 0, 3, 4, 2, 0, -2, -4, -6, -8}},
	{"small-speakers", [10]float64{-8, -4, 3, 3, 1, 0, 0, 1, 2, 2}},
	{"warm", [10]float64{3, 3, 2, 1, 0, 0, -1, -1, -2, -3}},
}

// eqPresetLabel names the preset of id, in the language shown.
func eqPresetLabel(id string) string {
	switch id {
	case "bass":
		return locales.EqualizerPresetBass()
	case "bass-cut":
		return locales.EqualizerPresetBassCut()
	case "treble":
		return locales.EqualizerPresetTreble()
	case "treble-cut":
		return locales.EqualizerPresetTrebleCut()
	case "vocal":
		return locales.EqualizerPresetVocal()
	case "spoken":
		return locales.EqualizerPresetSpoken()
	case "acoustic":
		return locales.EqualizerPresetAcoustic()
	case "classical":
		return locales.EqualizerPresetClassical()
	case "dance":
		return locales.EqualizerPresetDance()
	case "electronic":
		return locales.EqualizerPresetElectronic()
	case "hip-hop":
		return locales.EqualizerPresetHipHop()
	case "jazz":
		return locales.EqualizerPresetJazz()
	case "metal":
		return locales.EqualizerPresetMetal()
	case "piano":
		return locales.EqualizerPresetPiano()
	case "pop":
		return locales.EqualizerPresetPop()
	case "rnb":
		return locales.EqualizerPresetRnB()
	case "rock":
		return locales.EqualizerPresetRock()
	case "live":
		return locales.EqualizerPresetLive()
	case "late-night":
		return locales.EqualizerPresetLateNight()
	case "lofi":
		return locales.EqualizerPresetLoFi()
	case "small-speakers":
		return locales.EqualizerPresetSmallSpeakers()
	case "warm":
		return locales.EqualizerPresetWarm()
	}
	return locales.EqualizerPresetFlat()
}

func init() { addSettings("playback", 50, (*shell).equalizerSettings) }

// equalizerSettings shape the sound of what MixMusic plays itself: Sound
// effects, which turns the equalizer and the effects after it on and off
// at once, the equalizer's switch, its presets, its simple mode, Auto
// headroom, and its sliders.
func (s *shell) equalizerSettings() {
	k := &s.lk
	eq := &s.set.Equalizer
	s.group(locales.EqualizerTitle(), func() {
		s.row(locales.EqualizerEffects(), locales.EqualizerEffectsDesc(), func() {
			// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.switchOf(&eq.Effects).Label(locales.EqualizerEffects()).Changed() {
				s.save()
			}
		}, "bypass")
		s.row(locales.EqualizerTitle(), locales.EqualizerDesc(), func() {
			// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.switchOf(&eq.Enabled).Label(locales.EqualizerTitle()).Changed() {
				s.save()
			}
		})
		s.eqPresetRow()
		s.row(locales.EqualizerSimple(), locales.EqualizerSimpleDesc(), func() {
			// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.switchOf(&eq.Simple).Label(locales.EqualizerSimple()).Changed() {
				// The three show what the bands are, which stay until
				// one of them moves.
				eq.Bass, eq.Mid, eq.Treble = settings.ToneOf(eq.Gains)
				s.save()
			}
		})
		s.row(locales.EqualizerAutoHeadroom(), locales.EqualizerAutoHeadroomDesc(), func() {
			auto := eq.AutoHeadroom
			// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.switchOf(&eq.AutoHeadroom).Label(locales.EqualizerAutoHeadroom()).Changed() {
				if auto {
					// The preamp stays where Auto headroom had it.
					eq.Preamp = app.Headroom(eq.Gains)
				}
				s.save()
			}
		}, "clipping")
		s.found(locales.EqualizerBands(), locales.EqualizerBandsDesc(), func() { s.eqSliders() })
		s.headphonesRow()
		// Spotify's audio plays in Spotify's own player, which no app may
		// change: only the system's equalizer reaches it.
		note := func(link string) string {
			return deviceWords(func() string { return locales.EqualizerSpotifyNote(link) }, func() string { return locales.EqualizerSpotifyNoteDevice(link) })
		}
		s.found("", note(locales.EqualizerSpotifyNotes()), func() {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.RichText(func() {
				inlineMessage(note(mark(0, locales.EqualizerSpotifyNotes())), func(text string) {
					s.linkOf(text, spotifyEqualizer)
				})
			}).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Padding(12, 0), style.MaxWidth(720))
		})
	})
}

// eqSliders are the preamp's slider and the ten bands', or, in simple mode,
// Bass, Mid and Treble's. While Auto headroom is on, the preamp shows its
// cut, and moving it turns Auto headroom off. As narrow as a phone, the
// preamp and the ten bands, 428 DIPs side by side, share the row's width,
// as far as they'd take beside each other, rather than run past the
// screen's edge (#1117).
func (s *shell) eqSliders() {
	c := ui.Current()
	k := &s.lk
	eq := &s.set.Equalizer
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	w, _ := c.Size()
	share := w < phoneWidth && !eq.Simple
	// The bands go from the low notes up, left to right, in every
	// language.
	bands := ui.Row().Direction(ui.LeftToRight).Style(style.Gap(12), style.Padding(16, 0))
	if share {
		// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
		bands.Gap(0)
	}
	bands.Children(func() {
		band := func(key, label string, v *float64, lo, hi float64, moved func()) {
			col := ui.Column().Style(style.Gap(6), style.Align(style.Center))
			if share {
				// A slider and the gap beside it, at most.
				// TODO(mygo 1.0): .MaxWidth is an attribute now: put s.MaxWidth(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Basis is an attribute now: put s.Basis(…) in the element's Style, given a signal or a function of the state
				col.Basis(0).Grow(1).MinWidth(0).MaxWidth(40)
			}
			col.Children(func() {
				// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(eqGainLabel(*v)).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"))
				sl := s.bandSlider(key, locales.EqualizerBandDB(label), v, lo, hi)
				if share {
					// TODO(mygo 1.0): .MaxWidthPercent is an attribute now: put s.MaxWidth(…) in the element's Style, given a signal or a function of the state
					sl.MaxWidthPercent(100)
				}
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				if sl.Changed() {
					moved()
					s.save()
				}
				// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(label).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted))
			})
		}
		preamp := eq.Preamp
		if eq.AutoHeadroom {
			preamp = app.Headroom(eq.Gains)
		}
		band("eq-preamp", locales.EqualizerPreamp(), &preamp, settings.MinPreamp, settings.MaxPreamp, func() {
			eq.Preamp, eq.AutoHeadroom = preamp, false
		})
		if eq.Simple {
			tone := func() {
				eq.Gains = settings.ToneGains(eq.Bass, eq.Mid, eq.Treble)
				eq.Preset = "custom"
			}
			band("eq-bass", locales.EqualizerBass(), &eq.Bass, -settings.MaxGain, settings.MaxGain, tone)
			band("eq-mid", locales.EqualizerMid(), &eq.Mid, -settings.MaxGain, settings.MaxGain, tone)
			band("eq-treble", locales.EqualizerTreble(), &eq.Treble, -settings.MaxGain, settings.MaxGain, tone)
			return
		}
		for i := range eq.Gains {
			hz := settings.Bands[i]
			label := fmt.Sprint(hz)
			if hz >= 1000 {
				label = fmt.Sprintf("%dk", hz/1000)
			}
			band("eq-"+count(i), label, &eq.Gains[i], -settings.MaxGain, settings.MaxGain, func() { eq.Preset = "custom" })
		}
	})
}

// spotifyEqualizer is Spotify's page on its equalizer, which says that its
// audio settings can't change while Spotify Connect plays on another device.
const spotifyEqualizer = "https://support.spotify.com/us/article/equalizer/"

// eqGainLabel is the number above a band: its gain in dB with a sign, whole
// as +2 and with one decimal for a half step, as +1.5.
func eqGainLabel(v float64) string {
	if v == 0 {
		return "+0"
	}
	if v == math.Trunc(v) {
		return fmt.Sprintf("%+.0f", v)
	}
	return fmt.Sprintf("%+.1f", v)
}

// bandSlider is the slider of an equalizer's band, which goes up from lo at
// its foot to hi at its head, by half a decibel. SliderBase draws nothing
// of itself: it is drawn as the theme draws its sliders across, standing
// up, a track of the border's colour, the accent filling it from 0 dB to
// the value, either way, and the theme's white knob.
func (s *shell) bandSlider(key, label string, v *float64, lo, hi float64) ui.Element {
	t := &s.lk.theme
	kw, kh := t.Space(5), t.Space(4)
	// Half the knob's height pads it, to keep the knob on the track.
	// TODO(mygo 1.0): .PaddingY(kh / 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	sl := ui.SliderBase(v, lo, hi, ui.SliderOptions{Step: 0.5, Orientation: ui.Vertical}).Key(key).Style(style.Height(140), style.Width(28), style.Padding(kh/2, 0, kh/2, 0)).Label(label)
	focused := sl.FocusVisible()
	sl.Draw(func(p *ui.Painter, r ui.Rect) {
		at := func(x float64) float32 {
			f := float32(max(0, min(1, (x-lo)/(hi-lo))))
			return r.Y + kh/2 + (r.H-kh)*(1-f)
		}
		w, cx := t.Space(1.5), r.X+r.W/2
		y, zero := at(*v), at(0)
		p.Fill(ui.Rect{X: cx - w/2, Y: r.Y, W: w, H: r.H}, t.Border, w/2)
		p.Fill(ui.Rect{X: cx - w/2, Y: min(y, zero), W: w, H: max(y, zero) - min(y, zero)}, t.Accent, w/2)
		knob, rad := ui.Rect{X: cx - kw/2, Y: y - kh/2, W: kw, H: kh}, kh/2
		face := style.RGB(255, 255, 255)
		if t.Dark {
			face = style.RGB(224, 225, 225)
		}
		// A tight shadow edges the knob, a soft one lifts it, as the
		// theme's do.
		p.Shadow(knob, rad, 0, 0.5, 1, 0, style.RGBA(0, 0, 0, 0.08))
		p.Shadow(knob, rad, 0, 1.5, 7, 0, style.RGBA(0, 0, 0, 0.1))
		p.Fill(knob, face, rad)
		if focused {
			// TODO(mygo 1.0): p.FocusRing takes one radius in 1.0, not four: p.FocusRing(r, radius) (was [4]float32{rad, rad, rad, rad})
			p.FocusRing(knob, [4]float32{rad, rad, rad, rad})
		}
	})
	return sl
}
