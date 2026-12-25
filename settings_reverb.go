package main

import (
	"math"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// The reverb and the echo, in Settings › Playback beside the equalizer
// (#546): each a switch, its rooms or presets, and its sliders.

func init() { addSettings("playback", 51, (*shell).reverbSettings) }

// roomChoices are the reverb's rooms, in the order of settings.Rooms, each
// with how it sounds.
func roomChoices() []choice {
	return []choice{
		{locales.ReverbRoomSmall(), locales.ReverbRoomSmallDesc(), false},
		{locales.ReverbRoomHall(), locales.ReverbRoomHallDesc(), false},
		{locales.ReverbRoomPlate(), locales.ReverbRoomPlateDesc(), false},
		{locales.ReverbRoomLarge(), locales.ReverbRoomLargeDesc(), false},
	}
}

// reverbSettings play the music in a room: the switch, the rooms, of which
// choosing one turns the reverb on, and the mix.
func (s *shell) reverbSettings() {
	r := &s.set.Equalizer.Reverb
	s.group(locales.ReverbTitle(), func() {
		s.row(locales.ReverbTitle(), locales.ReverbDesc(), func() {
			s.toggle(func(st *settings.Settings) *bool { return &st.Equalizer.Reverb.On }, locales.ReverbTitle()).Key("reverb-on")
		}, "room hall ambience")
		room := ui.NewSignal(slices.Index(settings.Rooms, r.Room))
		s.choices("reverb-room", locales.ReverbRoom(), room, roomChoices(), func() {
			r.Room, r.On = settings.Rooms[room.Peek()], true
			s.save()
			s.touch()
		})
		s.row(locales.ReverbMix(), locales.ReverbMixAt(r.Mix), func() {
			v := ui.NewSignal(float64(r.Mix))
			s.stepSlider(v, 0, settings.MaxMix, 1).Key("reverb-mix").Style(style.Width(200)).Label(locales.ReverbMixLabel()).
				Value(func() string { return percentOf(v.Get() / 100) }).OnPress(s.slideHold()).OnChange(func() {
				r.Mix = int(math.Round(v.Peek()))
				s.saveSoon("reverb-mix")
			})
		}, "wet dry")
		s.effectsWait()
	})
}

// effectsWait tells, under the reverb's and the echo's rows, that they
// wait while Sound effects is off.
func (s *shell) effectsWait() {
	if !s.set.Equalizer.Effects {
		s.hint(locales.ReverbEffectsOff())
	}
}

func init() { addSettings("playback", 52, (*shell).echoSettings) }

// echoPresetText is what the echo's preset of id sounds like, or, for
// none of them, that its settings are the user's own.
func echoPresetText(id string) string {
	i := slices.IndexFunc(settings.EchoPresets, func(p settings.EchoPreset) bool { return p.ID == id })
	if i < 0 {
		return locales.EchoCustom()
	}
	p := settings.EchoPresets[i]
	switch p.ID {
	case "quarter":
		return locales.EchoQuarterDesc(p.Time)
	case "tail":
		return locales.EchoTailDesc(p.Time)
	}
	return locales.EchoSlapbackDesc(p.Time)
}

// echoSettings repeat the music: the switch, the presets, of which
// choosing one turns the echo on, and the time, feedback and mix, which
// make it Custom as they move.
func (s *shell) echoSettings() {
	x := &s.set.Equalizer.Echo
	s.group(locales.EchoTitle(), func() {
		s.row(locales.EchoTitle(), locales.EchoDesc(), func() {
			s.toggle(func(st *settings.Settings) *bool { return &st.Equalizer.Echo.On }, locales.EchoTitle()).Key("echo-on")
		}, "delay repeat")
		s.row(locales.EchoPreset(), echoPresetText(x.Preset), func() {
			chosen := ui.NewSignal(slices.IndexFunc(settings.EchoPresets, func(p settings.EchoPreset) bool { return p.ID == x.Preset }))
			s.segmented("echo-preset", locales.EchoPreset(), chosen, func() {
				x.Apply(settings.EchoPresets[chosen.Peek()])
				x.On = true
				s.save()
				s.touch()
			}, locales.EchoSlapback(), locales.EchoQuarter(), locales.EchoTail())
		}, locales.EchoSlapback(), locales.EchoQuarter(), locales.EchoTail())
		percent := func(v float64) string { return percentOf(v / 100) }
		slider := func(key, label string, v *int, lo, hi, step int, words func(v float64) string) {
			f := ui.NewSignal(float64(*v))
			s.stepSlider(f, float64(lo), float64(hi), float64(step)).Key(key).Style(style.Width(200)).Label(label).
				Value(func() string { return words(f.Get()) }).OnPress(s.slideHold()).OnChange(func() {
				*v, x.Preset = int(math.Round(f.Peek())), settings.EchoCustom
				s.saveSoon("echo")
			})

		}
		s.row(locales.EchoTime(), locales.EchoTimeAt(x.Time), func() {
			slider("echo-time", locales.EchoTime(), &x.Time, settings.MinEchoTime, settings.MaxEchoTime, settings.EchoTimeStep,
				func(v float64) string { return locales.EchoTimeAt(int(math.Round(v))) })
		}, "delay")
		feedback := locales.EchoFeedbackOff()
		if x.Feedback > 0 {
			feedback = locales.EchoFeedbackAt(x.Feedback)
		}
		s.row(locales.EchoFeedback(), feedback, func() {
			slider("echo-feedback", locales.EchoFeedback(), &x.Feedback, 0, settings.MaxEchoFeedback, 1, percent)
		}, "repeats")
		s.row(locales.ReverbMix(), locales.EchoMixAt(x.Mix), func() {
			slider("echo-mix", locales.EchoMixLabel(), &x.Mix, 0, settings.MaxMix, 1, percent)
		}, "wet dry")
		s.effectsWait()
	})
}
