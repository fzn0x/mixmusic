package main

import (
	"slices"

	"github.com/fzn0x/mixmusic/internal/volume"
	"github.com/fzn0x/mixmusic/locales"

	"github.com/egoist/mygo/ui"
)

func init() { addSettings("playback", 55, (*shell).volumeSettings) }

// volumeSettings choose the volume's curve, in Settings › Playback ›
// Volume (#383).
func (s *shell) volumeSettings() {
	s.group(locales.VolumeCurveGroup(), func() {
		s.row(locales.VolumeCurveTitle(), volumeCurveDescription(), func() {
			curve := ui.NewSignal(max(slices.Index(volume.Curves, s.set.VolumeCurve), 0))
			s.segmented("volume-curve", locales.VolumeCurveTitle(), curve, func() {
				s.set.VolumeCurve = volume.Curves[curve.Peek()]
				s.save()
			}, locales.VolumeCurveNatural(), locales.VolumeCurveLinear())

		}, "loudness", "decibel", "slider")
	})
}

// volumeCurveDescription tells what the curves do.
func volumeCurveDescription() string { return locales.VolumeCurveDescription() }
