package main

// The spectrogram of Track info (#1199): of the file a track plays from,
// on this computer or phone, or its download, the spectrogram of its
// audio, with its scales, and what it finds the audio really holds, in a
// line under it: all of its band, or a sharp edge well below half its
// sample rate, with near silence above, as a file made from a lossy one,
// or upsampled, holds, or a gentle roll-off, as an old analogue
// recording's; and of a 24-bit file, whether its lowest bits are ever
// used. internal/spectrum reads the whole file, beside the main thread,
// once the dialog shows it, and what it found is kept for the file until
// the file changes.

import (
	"context"
	"errors"
	"math"
	"os"
	"strconv"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/spectrum"
	"github.com/fzn0x/mixmusic/locales"
)

const (
	// spectrumWidth and spectrumHeight are the spectrogram's size in
	// pixels at most: about as wide as the dialog shows it on a screen of
	// twice the pixels, and a row of four of the transforms' bins.
	spectrumWidth, spectrumHeight = 720, 256
	// spectrumShown is how tall it shows, in DIPs.
	spectrumShown = 144
	// spectraKept is how many files' spectrograms are kept.
	spectraKept = 6
)

// spectrumOf reads the whole audio of the file at path, and tells what it
// holds, as far as done tells; tests replace it.
var spectrumOf = func(ctx context.Context, path string, done func(float64)) (spectrum.Result, error) {
	f, err := os.Open(path)
	if err != nil {
		return spectrum.Result{}, err
	}
	defer f.Close()
	return spectrum.Analyse(ctx, f, spectrum.Options{Width: spectrumWidth, Height: spectrumHeight, Progress: done})
}

// fileStamp tells a file's version: its size and the time it last changed.
type fileStamp struct {
	size int64
	mod  time.Time
}

// stampOf is the version of the file at path; tests replace it.
var stampOf = func(path string) (fileStamp, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return fileStamp{}, err
	}
	return fileStamp{fi.Size(), fi.ModTime()}, nil
}

// spectrumFile is what Track info found of a file's audio, or finds: the
// main thread's.
type spectrumFile struct {
	// stamp is the version of the file result and err are of; checked is
	// set once the file was looked at since the dialog showed it, which
	// looks again each time it shows.
	stamp   fileStamp
	checked bool
	result  *spectrum.Result
	err     error
	bmp     *ui.Bitmap
	// run counts the readings started, of which cancel stops the one
	// under way, nil when none is; done is how far it got.
	run    int
	cancel context.CancelFunc
	done   float64
	// shown is when the dialog showed it last, in the shows of all.
	shown int
}

// spectra are the files Track info showed the spectrograms of, the latest
// spectraKept, by path: the main thread's.
var spectra = struct {
	files map[string]*spectrumFile
	shows int
	// open is set while the dialog shows one.
	open bool
	// scale is the bitmap of the colours' scale.
	scale *ui.Bitmap
}{files: map[string]*spectrumFile{}}

// spectrumFor is the spectrogram of the file at path, which it reads,
// beside the main thread, unless it read it before and the file didn't
// change since; it stops reading the others.
func (s *shell) spectrumFor(path string) *spectrumFile {
	spectra.open = true
	spectra.shows++
	e := spectra.files[path]
	if e == nil {
		e = &spectrumFile{shown: spectra.shows}
		spectra.files[path] = e
		forgetSpectra()
	}
	e.shown = spectra.shows
	if e.checked {
		return e
	}
	e.checked = true
	for p, o := range spectra.files {
		if p != path && o.cancel != nil {
			o.stop()
		}
	}
	e.run++
	run, had, was := e.run, e.result != nil || e.err != nil, e.stamp
	ctx, cancel := context.WithCancel(context.Background())
	e.cancel = cancel
	// current runs fn on the main thread while the reading is the one
	// under way.
	current := func(fn func()) {
		s.update(func() {
			if e.run == run {
				fn()
			}
		})
	}
	// What reads the file, as the tests have it when it starts.
	read, stampNow := spectrumOf, stampOf
	go func() {
		defer cancel()
		stamp, err := stampNow(path)
		if err == nil && had && stamp == was {
			current(func() { e.cancel = nil })
			return
		}
		current(func() { e.result, e.err, e.bmp, e.done = nil, nil, nil, 0 })
		r, err := read(ctx, path, func(done float64) { current(func() { e.done = done }) })
		if ctx.Err() != nil {
			return
		}
		current(func() {
			e.result, e.err, e.stamp, e.cancel = &r, err, stamp, nil
			if err != nil {
				e.result = nil
			}
		})
	}()
	return e
}

// stop stops the reading under way, which the next show starts again.
func (e *spectrumFile) stop() {
	if e.cancel != nil {
		e.cancel()
		e.cancel = nil
		e.run++
		e.done = 0
	}
	e.checked = false
}

// stopSpectra stops reading files, once the dialog closed: each looks at
// its file again when it shows next.
func stopSpectra() {
	if !spectra.open {
		return
	}
	spectra.open = false
	for _, e := range spectra.files {
		e.stop()
	}
}

// forgetSpectra forgets the files shown least lately, past spectraKept,
// but those under way.
func forgetSpectra() {
	for len(spectra.files) > spectraKept {
		oldest, at := "", math.MaxInt
		for p, e := range spectra.files {
			if e.cancel == nil && e.shown < at {
				oldest, at = p, e.shown
			}
		}
		if oldest == "" {
			return
		}
		delete(spectra.files, oldest)
	}
}

// trackSpectrum shows, under the facts of Track info, the spectrogram of
// the file a track plays from, and what it finds of its audio.
func (s *shell) trackSpectrum(info app.TrackInfo) {
	f := info.File
	if f == nil || f.Problem != "" {
		return
	}
	k := &s.lk
	e := s.spectrumFor(f.Path)
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Column().Key("track-spectrum").Style(style.Gap(8)).Margin(8, 0, 0).Children(func() {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(k.sentence(locales.TrackInfoSpectrogram())).Style(style.FontSize(k.smallSize()), style.FontWeight(style.Weight(k.leadWeight())))
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case e.err != nil:
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(spectrumError(e.err)).Style(style.FontSize(k.smallSize()), style.TextColor(k.danger))
		case e.result == nil:
			ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(locales.TrackInfoSpectrogramReading()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Shrink(1), style.MinWidth(0))
				if e.done > 0 {
					ui.ProgressBar(e.done).Style(style.Width(120), style.NoShrink(true)).Label(locales.TrackInfoSpectrogramReading())
				}
			})
		default:
			s.spectrogram(e)
			for _, l := range spectrumLines(*e.result) {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				t := ui.Text(l.text).Style(style.FontSize(k.smallSize())).Selectable()
				if l.warn {
					// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
					t.TextColor(k.danger)
				}
			}
		}
	})
}

// spectrogram shows the spectrogram of e: frequency up, from 0 to half
// the rate, labelled beside it, time across, from the start to the
// length, under it, and the scale of its colours' levels, in dB, at its
// side.
func (s *shell) spectrogram(e *spectrumFile) {
	k := &s.lk
	r := e.result
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if e.bmp == nil && r.Image != nil {
		// The bitmap keeps a copy of the pixels of its own.
		e.bmp, r.Image = ui.NewBitmap(r.Image), nil
	}
	if e.bmp == nil {
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if spectra.scale == nil {
		spectra.scale = ui.NewBitmap(spectrum.Scale(spectrumHeight))
	}
	label := func(text string) ui.Element {
		// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		return ui.Text(text).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"))
	}
	// The labels' columns, as wide on either side as their widest.
	const freqWidth, levelWidth, gap = 56, 48, 6
	top := r.Rate / 2
	ui.Column().Style(style.Gap(4)).Children(func() {
		ui.Row().Style(style.Gap(gap), style.Height(spectrumShown)).Children(func() {
			ui.Column().Style(style.Width(freqWidth), style.Height(spectrumShown), style.NoShrink(true), style.Justify(style.SpaceBetween), style.Align(style.End)).Children(func() {
				label(kilohertz(top))
				label(kilohertz(int(math.Round(float64(top)/2/100)) * 100))
				label("0")
			})
			ui.Image(e.bmp).Fit(ui.FillBox).Style(style.Height(spectrumShown), style.Grow(1), style.MinWidth(0)).
				Label(locales.TrackInfoSpectrogramLabel(kilohertz(top)))
			ui.Image(spectra.scale).Fit(ui.FillBox).Style(style.Width(8), style.Height(spectrumShown), style.NoShrink(true))
			ui.Column().Style(style.Width(levelWidth), style.Height(spectrumShown), style.NoShrink(true), style.Justify(style.SpaceBetween)).Children(func() {
				for _, db := range []int{int(spectrum.Ceiling), int(spectrum.Ceiling+spectrum.Floor) / 2, int(spectrum.Floor)} {
					label(locales.EqualizerBandDB(minusSign(db)))
				}
			})
		})
		ui.Row().Style(style.Justify(style.SpaceBetween), style.Padding(0, levelWidth+8+2*gap, 0, freqWidth+gap)).Children(func() {
			label(clock(0))
			label(clockLength(r.Length))
		})
	})
}

// minusSign writes a whole number with a minus sign, not a hyphen.
func minusSign(n int) string {
	if n < 0 {
		return "−" + strconv.Itoa(-n)
	}
	return strconv.Itoa(n)
}

// spectrumLine is a line that tells what a spectrogram finds; a warning
// tells a lossless file isn't what its format says.
type spectrumLine struct {
	text string
	warn bool
}

// spectrumLines tell what the spectrogram of r finds: where its audio
// stops, and, of a file of more bits than its audio uses, that. A lossy
// file's own cut-off is no warning: it's expected.
func spectrumLines(r spectrum.Result) []spectrumLine {
	f := r.Finding
	at := locales.FormatKilohertz(strconv.FormatFloat(math.Round(f.Edge/100)/10, 'f', 1, 64))
	var l spectrumLine
	switch f.Kind {
	case spectrum.FullBand:
		l = spectrumLine{locales.TrackInfoSpectrumFullBand(), false}
	case spectrum.Lossy:
		switch {
		case !r.Lossless():
			l = spectrumLine{locales.TrackInfoSpectrumCutoff(at), false}
		case f.Bitrate > 0:
			l = spectrumLine{locales.TrackInfoSpectrumFromLossy(at, f.Bitrate), true}
		default:
			l = spectrumLine{locales.TrackInfoSpectrumFromLossyLow(at), true}
		}
	case spectrum.Upsampled:
		l = spectrumLine{locales.TrackInfoSpectrumUpsampled(at), r.Lossless()}
	case spectrum.BandLimited:
		l = spectrumLine{locales.TrackInfoSpectrumBandLimited(at), false}
	default:
		l = spectrumLine{locales.TrackInfoSpectrumUnsure(), false}
	}
	lines := []spectrumLine{l}
	if d := r.Format.BitDepth; r.Bits > 0 && r.Bits < d {
		lines = append(lines, spectrumLine{locales.TrackInfoSpectrumBits(d, d-r.Bits, r.Bits), true})
	}
	return lines
}

// spectrumError tells why the file couldn't be read: one MixMusic can't
// play, or can't read.
func spectrumError(err error) string {
	if errors.Is(err, audio.ErrCantPlay) {
		return locales.TrackInfoCantPlay()
	}
	return locales.TrackInfoCantRead()
}
