package main

// Lyrics timing (#610). Above synced lyrics, in the lyrics panel and on the
// now playing page, beside synced and plain text, the song's own timing
// moves its lyrics earlier or later: Earlier and Later by lyricsStep a
// press, or a second with Shift, and a field that shows it in words, as
// "0.35 s earlier", and takes it typed in milliseconds. It is kept for the
// lyrics of their source alone (internal/app's lyricsoffset.go). Settings ›
// Playback › Lyrics has Lyrics timing, which moves every song's, for an
// output that sounds late. Every view of the line sung now takes the
// lyrics' time from lyricsAt, and the words lit from lyricsShift: the
// lines and their words keep their own times, which key the romanization
// and the translation.

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// lyricsStep is how far Earlier and Later move the lyrics a press, and
// the slider of Settings a step.
const lyricsStep = settings.LyricsOffsetStep * time.Millisecond

// maxTiming is how far a timing moves lyrics at most, either way.
const maxTiming = settings.MaxLyricsOffset * time.Millisecond

// lyricsShift is how far the lyrics ly of the track t show moved from the
// song's time, earlier above 0: the timing the listener gave the track's
// lyrics of their source, and Settings' timing of every song, which, as a
// delay of the output, grows with the speed, as lyricsLead does.
func (s *shell) lyricsShift(t media.Track, ly lyrics.Lyrics) time.Duration {
	speed := s.st.Speed
	if speed <= 0 {
		speed = 1
	}
	every := time.Duration(float64(ms(s.set.LyricsOffset)) * speed)
	return s.svc.Catalog.LyricsOffset(t, ly) + every
}

// sungAt returns the line of ly, the lyrics of the track t, sung now, -1
// before the first: by the song's clock (songNow), lyricsLead ahead, moved
// by lyricsShift. While the song plays, a binding reading it, as the line
// sung that the rows of the lyrics follow, is run again as the next line
// starts (wakeAt), rather than at the player's next report, which a
// Spotify device's sends once a second: the line changed with it, its
// first words sung already (#1034).
func (s *shell) sungAt(t media.Track, ly lyrics.Lyrics) int {
	c := ui.Current()
	clock := s.songNow(c.Now())
	pos := clock.at(c.Now()) + lyricsLead(s.st.Speed) + s.lyricsShift(t, ly)
	lines := ly.Lines
	at := sort.Search(len(lines), func(i int) bool { return ms(lines[i].TimeMs) > pos }) - 1
	if clock.moving && at+1 < len(lines) {
		s.wakeAt(clock.wall(ms(lines[at+1].TimeMs) - pos))
	}
	return at
}

// wakeAt has a binding that reads where the lyrics are run again once d
// has passed (wake), as the next line or a break starts between the
// player's reports. A page's body, as an island that reads the line sung
// to make the lyrics, is left alone: it would be made again at every line.
func (s *shell) wakeAt(d time.Duration) {
	if s.cur == nil {
		s.wake(d)
	}
}

// seekLine plays the song from a line of lyrics moved by shift: from its
// time less shift, never before the track's start, so that it is the line
// sung then.
func (s *shell) seekLine(line lyrics.Line, shift time.Duration) {
	s.p.Seek(max(ms(line.TimeMs)-shift, 0))
}

// songTiming is the timing of the synced lyrics ly of the track playing,
// above them, while they show synced: Earlier, the timing, Later, and
// reset while it isn't 0. The arrows and the words between them say what
// it is, with no label, so that it goes on one line with the other
// choices on the now playing page, which leaves the lyrics their room.
func (s *shell) songTiming(ly lyrics.Lyrics, where string) {
	cur, ok := s.st.Current()
	if !ok || !ly.Synced || s.set.LyricsPlain {
		return
	}
	t := cur.Track
	d := s.svc.Catalog.LyricsOffset(t, ly)
	now := func() time.Duration { return s.svc.Catalog.LyricsOffset(t, ly) }
	set := func(v time.Duration) {
		s.svc.Catalog.SetLyricsOffset(t, ly, v)
		s.touch()
	}
	// Reset goes under the rest where there's no room beside it.
	ui.Row().Style(style.GapX(4), style.GapY(8), style.Wrap(true), style.Align(style.Center), style.MinWidth(0)).Children(func() {
		s.timingStep("lyrics-earlier-"+where, "back", locales.LyricsTimingEarlier(), s.hintFor(locales.LyricsTimingEarlierTip, locales.LyricsTimingEarlierTipTouch, locales.LyricsTimingEarlierTipRemote), d, 1, set)
		s.timingField("lyrics-timing-"+where, locales.LyricsTimingField(), now, set).Style(s.lk.wideField(100), style.FontSize(s.lk.smallSize()))
		s.timingStep("lyrics-later-"+where, "forward", locales.LyricsTimingLater(), s.hintFor(locales.LyricsTimingLaterTip, locales.LyricsTimingLaterTipTouch, locales.LyricsTimingLaterTipRemote), d, -1, set)
		if d != 0 {
			s.link("lyrics-timing-reset-"+where, locales.LyricsTimingReset(), func() { set(0) })
		}
	})
}

// timingStep is a button that moves the timing d of lyrics by lyricsStep,
// or a second with Shift, earlier (dir 1) or later (-1), as far as
// maxTiming, and set takes: its icon, its name, and its tip, which names
// Shift where the window shows keys.
func (s *shell) timingStep(key, icon, name, tip string, d time.Duration, dir int, set func(time.Duration)) {
	end := time.Duration(dir) * maxTiming
	b := s.untippedIconButton(key, icon, name, false, 18).Tooltip(tip).Disabled(d == end)
	if d == end {
		b.Style(style.Opacity(0.4))
	}
	b.OnClick(func() {
		step := lyricsStep
		if ui.Current().Modifiers()&ui.Shift != 0 {
			step = time.Second
		}
		if dir > 0 {
			set(min(d+step, end))
		} else {
			set(max(d-step, end))
		}
	})
}

// timingField is the timing of lyrics, which d tells, as a text input named
// label, as wide as its caller sets: in words while it hasn't the focus, as
// "0.35 s earlier", and in milliseconds while it has, earlier above 0 and
// later below. What is typed, set takes as Enter is pressed or the focus
// leaves, within maxTiming either way, as it is: nothing rounds it to a
// step.
func (s *shell) timingField(key, label string, d func() time.Duration, set func(time.Duration)) ui.Element {
	k := &s.lk
	words := func(d time.Duration) string { return k.sentence(timingWords(d)) }
	millis := func(d time.Duration) string { return strconv.Itoa(int(d / time.Millisecond)) }
	f := s.drafts[key]
	switch {
	case f == nil:
		f = &draft{text: ui.NewSignal(words(d()))}
		s.drafts[key] = f
	case !f.focused && f.text.Peek() != words(d()):
		// The timing changed meanwhile: a signal of its own, as the view may
		// not write one.
		f.text = ui.NewSignal(words(d()))
	}
	text := f.text
	// What is typed is taken, and shows again in milliseconds while the
	// input has the focus, and in words once it left.
	done := func() {
		v := d()
		if typed, ok := parseTiming(text.Peek()); ok {
			if typed != v {
				set(typed)
			}
			v = typed
		}
		if f.focused {
			text.Set(millis(v))
		} else {
			text.Set(words(v))
		}
	}
	in := ui.TextInput(text)
	in.OnSubmit(done)
	return s.field(in.Element).Key(key).Label(label).Tooltip(locales.LyricsTimingFieldTip()).OnFocus(func(on bool) {
		if on {
			// The focus came: the timing shows in milliseconds, to type.
			f.focused = true
			text.Set(millis(d()))
			return
		}
		f.focused = false
		done()
	})
}

// parseTiming reads a timing typed in milliseconds, as "350", "-1200" or
// "+80 ms": ok false for text that isn't one. One past maxTiming either
// way stops there.
func parseTiming(text string) (time.Duration, bool) {
	text = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(text), "ms"))
	text = strings.ReplaceAll(strings.ReplaceAll(text, "−", "-"), ",", ".")
	v, err := strconv.ParseFloat(text, 64)
	if err != nil || v != v {
		return 0, false
	}
	n := settings.CleanLyricsOffset(int(math.Round(max(min(v, 1e9), -1e9))))
	return ms(n), true
}

// timingWords says how far a timing moves lyrics: "0.35 s earlier", "1 s
// later", or "as timed" for none.
func timingWords(d time.Duration) string {
	if d == 0 {
		return locales.LyricsTimingNone()
	}
	n := float64(d.Abs()) / float64(time.Second)
	sec := i18n.FormatNumber(i18n.Locale(), n, i18n.NumberOptions{MaxFractionDigits: 3})
	if d > 0 {
		return locales.LyricsTimingEarlierBy(sec)
	}
	return locales.LyricsTimingLaterBy(sec)
}

func init() { addSettings(lyricsRows, 27, (*shell).lyricsTimingRow) }

// lyricsTimingRow moves the synced lyrics of every song earlier or later:
// a slider of lyricsStep steps, settings.LyricsOffsetSlider either way,
// earlier at its start and later at its end, as time goes, and the timing
// as a field, which takes one typed as far as maxTiming. The slider keeps
// a timing past its ends where it is, and reset shows while it isn't 0.
// As narrow as a phone, the slider gives up width to the field beside it,
// rather than the two run past the screen's edge (#1117).
func (s *shell) lyricsTimingRow() {
	size := ui.Current().Size()
	s.row(locales.LyricsTimingTitle(), locales.LyricsTimingDescription(), func() {
		k := &s.lk
		d := func() time.Duration { return ms(s.set.LyricsOffset) }
		set := func(v time.Duration) {
			s.set.LyricsOffset = int(v / time.Millisecond)
			s.save()
			s.touch()
		}
		edge := float64(settings.LyricsOffsetSlider)
		x := ui.NewSignal(min(max(-float64(s.set.LyricsOffset), -edge), edge))
		// Reset shows while the timing isn't 0, as the slider moves too.
		reset := func() {
			ui.Show(func() bool {
				x.Get()
				return d() != 0
			}, func() {
				s.link("lyrics-offset-reset", locales.LyricsTimingReset(), func() { set(0) })
			})
		}
		// The slider stays where it is as reset comes: reset goes before it
		// where the row's controls end at the row's end, and after the
		// field, under it where there's no room beside, where they start at
		// the row's start, as on a phone (settingRow).
		ui.DynamicOn(func() bool { return size.Get().Width < phoneWidth }, func(narrow bool) {
			ui.Row().Style(style.GapX(16), style.GapY(8), style.Wrap(true), style.Align(style.Center), style.MinWidth(0)).Children(func() {
				if !narrow {
					reset()
				}
				ui.Row().Style(style.Gap(16), style.Align(style.Center), style.MinWidth(0)).Children(func() {
					// The slider saves as it rests, and shows the field the timing
					// it moves to, without making the row again under the hand. It
					// reads the timing, which may lie past its ends, where it stays.
					s.stepSlider(x, -edge, edge, settings.LyricsOffsetStep).Key("lyrics-offset").Style(style.Width(200), style.MinWidth(100)).
						Label(locales.LyricsTimingEvery()).Value(func() string { x.Get(); return timingWords(d()) }).
						OnPress(s.slideHold()).OnChange(func() {
						v := ms(-int(x.Peek()))
						s.set.LyricsOffset = int(v / time.Millisecond)
						s.saveSoon("lyrics-offset")
						if f := s.drafts["lyrics-offset-ms"]; f != nil && !f.focused {
							f.text.Set(k.sentence(timingWords(v)))
						}
					})
					s.timingField("lyrics-offset-ms", locales.LyricsTimingEveryField(), d, set).Style(s.lk.wideField(132), style.NoShrink(true))
				})
				if narrow {
					reset()
				}
			})
		})
	}, "offset", "sync", "delay", "latency", "bluetooth", "headphones", "earlier", "later")
}
