package main

import (
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/qualityart"
	"github.com/fzn0x/mixmusic/locales"
)

// The badges of the quality of what plays (#1605, #1731), as the full-screen
// player, a computer's, shows them: an icon and a word in a thin outline,
// "Lossless" beside the FLAC project's name, or Opus's own symbol and "Opus". The
// numbers are in the card under the pointer, and in what a screen reader reads.
// On the now playing page, on a phone's sheet, in the player bar, in the
// full-screen lyrics and in the floating lyrics' toolbar they are a button
// (badgeButton), which opens the Audio quality sheet (qualitysheet.go). The marks
// of Dolby, of Hi-Res Audio and of music services take a licence, and are in none.

// badgeIcons are the badges' icons (internal/qualityart), and the cast button's.
var badgeIcons = map[string]*ui.SVG{
	"opus":     ui.MustParseSVG(qualityart.Opus.SVG()),
	"flac":     ui.MustParseSVG(qualityart.FLAC.SVG()),
	"wave":     ui.MustParseSVG(qualityart.Wave.SVG()),
	"bars":     ui.MustParseSVG(qualityart.Bars.SVG()),
	"surround": ui.MustParseSVG(qualityart.Surround.SVG()),
	"cast":     icon("cast"),
}

// qualityMark is one badge: its icon and its word, or one of them.
type qualityMark struct{ icon, word string }

// qualityMarks are the badges of q: none while nothing is known of it.
func qualityMarks(q app.AudioQuality) []qualityMark {
	codec := q.Codec
	if codec == "PCM" && q.Container != "" {
		// A WAV or an AIFF file, by the name listeners know.
		codec = q.Container
	}
	var marks []qualityMark
	switch {
	case q.Short() == "":
		return nil
	case q.Device != "":
		return []qualityMark{{"cast", q.Short()}}
	case q.Channels == 6 && codec != "":
		marks = []qualityMark{{"surround", "5.1"}}
	case q.Lossless():
		marks = []qualityMark{{"wave", q.Short()}}
	case codec == "Opus":
		return []qualityMark{{"opus", codec}}
	case codec != "":
		return []qualityMark{{"bars", codec}}
	case q.Tier != "":
		return []qualityMark{{"bars", q.Short()}}
	default:
		return []qualityMark{{"", q.Short()}}
	}
	switch codec {
	case "":
	case "FLAC":
		// The icon is the name.
		marks = append(marks, qualityMark{"flac", ""})
	default:
		marks = append(marks, qualityMark{"", codec})
	}
	return marks
}

// qualityBadges are the badges of the track playing, in ink, at the side of the
// column they are in. They change with what plays, and make nothing while its
// quality isn't known, as while a track loads: over controls, which would move
// as they come, they need a qualitySlot. The pointer on them, or a tap on a
// phone, brings up a card with the numbers (qualityCard). A TV's remote reaches
// neither: Track info has them there.
func (s *shell) qualityBadges(key string, ink func() style.Color, side style.Alignment) {
	ui.DynamicOn(s.qualityPlaying, func(q app.AudioQuality) {
		marks := qualityMarks(q)
		if len(marks) == 0 {
			return
		}
		over, open := ui.NewSignal(false), ui.NewSignal(false)
		// One picture to a screen reader, which reads all of the card.
		row := ui.Row().Key(key).Role(ui.RoleImage).Label(qualityRead(q)).OnHover(over.Set).Style(style.Gap(6), style.NoShrink(true), style.Align(style.Center), style.AlignSelf(side))
		row.Children(func() { s.qualityOutlines(marks, ink) })
		place, card := qualityCardPlace, func(panel ui.Element) { s.qualityCard(wordRole(panel, ui.RolePopup), q) }
		if onPhone {
			// No pointer rests there: a tap brings up the card, and one beside
			// it takes it away, and does no more, as on a line of the lyrics,
			// which would play from there.
			place.SwallowOutside = true
			row.Style(style.HitSlop(12, 8)).OnClick(func() { open.Set(!open.Peek()) })
			ui.PopoverBase(row, open, card, place)
			return
		}
		ui.Show(over.Get, func() { ui.AttachTo(row, place, card) })
	})
}

// qualityOutlines are the outlines of marks, in ink, each with its icon and word,
// which ends in "…" where there is no room for it, as for a device's long name.
func (s *shell) qualityOutlines(marks []qualityMark, ink func() style.Color) {
	size := s.lk.captionSize()
	for _, m := range marks {
		ui.Row().Style(style.Gap(4), style.MinWidth(0), style.Height(size+8), style.Padding(0, 7), style.Radius(6), style.Align(style.Center),
			style.BorderWidth(s.lk.line), style.BorderColor(func() style.Color { return ink().Alpha(s.lk.quiet(0.32)) })).Children(func() {
			if m.icon != "" {
				high := size + 1
				switch m.icon {
				case "opus":
					high = size + 5 // wider than it is high
				case "flac":
					high = 2 * size
				}
				ui.Icon(badgeIcons[m.icon]).Style(style.FontSize(high), style.NoShrink(true), style.TextColor(ink))
			}
			if m.word == "" {
				return
			}
			ui.Text(m.word).Style(style.FontSize(size-0.5), style.FontWeight(600), style.TextColor(ink), style.SingleLine(true))
		})
	}
}

// qualityCardPlace is where the card comes up.
var qualityCardPlace = ui.Placement{Side: ui.SideTop, Align: style.Center, Offset: 8}

// badgeInks are the colours of a badge that is a button: its own, and lit, its own
// under the pointer, over hover, and as it is pressed, over press.
type badgeInks struct{ ink, lit, hover, press style.Color }

// themeBadge is the badge's in the theme's colours.
func (s *shell) themeBadge() badgeInks {
	k := &s.lk
	return badgeInks{ink: k.muted, lit: k.muted, hover: k.hover, press: k.press}
}

// badgeButton is marks, badges of the quality q of the track playing, as a
// button, qualityButtonHigh high, in the colours in. A screen reader reads it all,
// and hears nothing as the song changes. It is no wider than what it is in. over
// tells of the pointer on it.
func (s *shell) badgeButton(key string, q app.AudioQuality, marks []qualityMark, in badgeInks) (b ui.Element, over *ui.Signal[bool]) {
	over = ui.NewSignal(false)
	held := ui.NewSignal(false)
	b = s.buttonBase().Key(key).Label(locales.QualityBadgeLabel(qualityNamed(q))).OnHover(over.Set).OnPress(held.Set).Style(style.Height(qualityButtonHigh), style.Padding(0, qualityButtonPad), style.Gap(6),
		style.MinWidth(0), style.Shrink(1), style.Align(style.Center), style.Radius(s.lk.round(qualityButtonHigh)), style.Cursor(style.CursorPointer),
		s.hover(style.Background(in.hover)), style.Pressed(style.Background(in.press)), style.HitSlop(6, 0))
	b.Children(func() {
		s.qualityOutlines(marks, func() style.Color {
			if held.Get() || over.Get() && !onPhone {
				return in.lit
			}
			return in.ink
		})
	})
	return b, over
}

// qualityButton is badgeButton, which opens the Audio quality sheet. The pointer
// on it brings up the card of the numbers, as on the badges.
func (s *shell) qualityButton(key string, q app.AudioQuality, marks []qualityMark, in badgeInks) ui.Element {
	b, over := s.badgeButton(key, q, marks, in)
	b.OnClick(func() {
		// The card would stay over the sheet.
		over.Set(false)
		s.qualityFrom = badgeFrom{key: key, now: b}
		s.qualityOpen().Set(true)
	})
	if s.qualityFrom.key == key {
		// Made again while the sheet it opened shows.
		s.qualityFrom.now, s.qualityFrom.again = b, true
	}
	if !onPhone {
		ui.Show(over.Get, func() { ui.AttachTo(b, qualityCardPlace, func(panel ui.Element) { s.qualityCard(panel, q) }) })
	}
	return b
}

// badgeFrom is the badge that opened the Audio quality sheet: its key, "" for none,
// its button now, and whether that was made again since, as for another song.
type badgeFrom struct {
	key   string
	now   ui.Element
	again bool
}

const (
	// qualityButtonPad is the room of qualityButton at each side of its badges.
	qualityButtonPad = 6
	// qualityButtonHigh is how high it is.
	qualityButtonHigh = 32
)

// qualitySlotTall is what qualityButtonSlot adds to what it is under, with the
// gap before it.
const qualitySlotTall = 36

// qualityButtonSlot is qualityButton in a row of its own, whose badges start where
// the lines over them do. It is as high while the quality isn't known, and there
// is no button, so that nothing under it moves as one comes.
func (s *shell) qualityButtonSlot(key string) ui.Element {
	slot := ui.Row().Style(style.Height(qualitySlotTall-4), style.NoShrink(true), style.MarginStart(-qualityButtonPad))
	slot.Children(func() {
		ui.DynamicOn(s.qualityPlaying, func(q app.AudioQuality) {
			if marks := qualityMarks(q); len(marks) > 0 {
				s.qualityButton(key, q, marks, s.themeBadge())
			}
		})
	})
	return slot
}

// barBadge is the room of the quality's badge in a bar: the player bar, or the
// floating lyrics' toolbar.
type barBadge struct {
	// gap is the bar's, between its parts.
	gap float32
	// wide is what the badge needs, with the gap after it, as measured, and
	// shown whether it has that: where the bar has it to spare. It keeps the
	// room of the last song's badge until the next one's quality is known, so
	// that the buttons beside it don't move as each song starts.
	wide  *ui.Signal[float32]
	shown *ui.Memo[bool]
}

// newBarBadge is the room of the badge in a player bar that has spare over what
// its other parts keep, as a binding follows it.
func (s *shell) newBarBadge(spare func() float32) *barBadge {
	return s.badgeRoom(4, func() bool {
		layout := s.prefs.Get().PlayerBar
		// Off until the user shows it.
		i := shelfAt(layout, barQuality)
		return i >= 0 && !layout[i].Hidden
	}, spare)
}

// badgeRoom is the room of the badge in a bar with gap between its parts, which
// has spare over what the others keep. The bar shows the badge while on says so.
func (s *shell) badgeRoom(gap float32, on func() bool, spare func() float32) *barBadge {
	b := &barBadge{gap: gap, wide: ui.NewSignal(float32(0))}
	b.shown = ui.NewMemo(func() bool {
		if !on() {
			return false
		}
		_, plays := s.play.Get().Current()
		return plays && b.wide.Get() > 0 && spare() >= b.wide.Get()
	})
	return b
}

// takes is what the badge takes of what the bar has to spare.
func (b *barBadge) takes() float32 {
	if !b.shown.Get() {
		return 0
	}
	return b.wide.Get()
}

// barQualityButton is qualityButton in the player bar.
func (s *shell) barQualityButton(bar *barBadge) {
	s.barBadgeButton(bar, func(q app.AudioQuality, marks []qualityMark) {
		s.qualityButton("bar-quality", q, marks, s.themeBadge())
	})
}

// barBadgeButton has button make the badge's button in a bar, of the first badge
// alone, where the bar has room for it: as wide as its words, it would push the
// buttons after it out of a narrow bar.
func (s *shell) barBadgeButton(bar *barBadge, button func(q app.AudioQuality, marks []qualityMark)) {
	// Without the button, no gap before it.
	slot := ui.Row().Key("quality-slot").Style(style.NoShrink(true), style.Justify(style.End), style.MarginEnd(func() float32 {
		if bar.shown.Get() {
			return 0
		}
		return -bar.gap
	}), style.MinWidth(func() float32 { return max(bar.takes()-bar.gap, 0) }))
	slot.Children(func() {
		ui.DynamicOn(s.qualityPlaying, func(q app.AudioQuality) {
			marks := qualityMarks(q)
			if len(marks) == 0 {
				return
			}
			marks = marks[:1]
			// The same badge, never seen, tells its width: in a room of its own,
			// as the slot's, which is none until the badge shows, would squeeze it.
			var size ui.Reader[ui.Size]
			ui.Row().Style(style.Position(style.Absolute), style.Width(400), style.Opacity(0)).PassThrough(true).AccessHidden(true).Children(func() {
				probe := ui.Row().Style(style.NoShrink(true))
				probe.Children(func() { s.qualityOutlines(marks, func() style.Color { return s.lk.muted }) })
				size = probe.Size()
			})
			ui.Watch(func() float32 { return size.Get().Width }, func(w, _ float32) {
				if w > 0 {
					bar.wide.Set(w + 2*qualityButtonPad + bar.gap)
				}
			})
			ui.Show(bar.shown, func() { button(q, marks) })
		})
	})
}

// qualityNamed names the quality q in full, with the word its badge shows first,
// and all that its card tells: "Lossless, FLAC, 24-bit, 96 kHz, About 2841 kbit/s,
// on average".
func qualityNamed(q app.AudioQuality) string {
	named := q.Long()
	if !q.Lossless() {
		return named
	}
	if q.Tier == "" && q.Device == "" {
		named = locales.QualityLossless() + ", " + named
	}
	if bitrate, rest := qualityNumbers(q); rest != "" {
		// Long has none for a lossless file.
		named += ", " + bitrate
	}
	return named
}

// qualityRead is what a screen reader reads of the quality q: all of the card.
func qualityRead(q app.AudioQuality) string {
	all, rest := qualityNumbers(q)
	if rest != "" {
		all += ", " + rest
	}
	return all
}

// qualitySlot is qualityBadges in a row of its own, as high while there are none.
func (s *shell) qualitySlot(key string, ink style.Color) {
	ui.Column().Style(style.MinHeight(s.lk.captionSize()+8), style.NoShrink(true), style.AlignSelf(style.Center)).Children(func() {
		s.qualityBadges(key, func() style.Color { return ink }, style.Center)
	})
}

// qualityCard fills panel with the numbers of q: its bitrate, the largest, and
// under it what else is known, or, without a bitrate, all that is.
func (s *shell) qualityCard(panel ui.Element, q app.AudioQuality) {
	k := &s.lk
	head, rest := qualityNumbers(q)
	s.menuFace(panel)
	// The badges' label says it all to a screen reader.
	panel.PassThrough(true).AccessHidden(true).Style(style.Padding(10, 14), style.Gap(2), style.Align(style.Center), style.MaxWidth(320),
		style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: -8, Color: style.RGBA(0, 0, 0, 0.45)}))
	panel.Children(func() {
		ui.Text(head).Style(style.FontSize(k.bodySize()), style.FontWeight(700), style.TextColor(k.text), style.FontFeatures("tnum"), style.TextAlign(style.Center))
		if rest != "" {
			ui.Text(rest).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.FontFeatures("tnum"), style.TextAlign(style.Center))
		}
	})
}

// qualityNumbers are the card's two lines of q: "151 kbit/s" over "Opus, 48 kHz,
// stereo". A lossless file's bitrate is its average, and the most a music server
// was asked for is none.
func qualityNumbers(q app.AudioQuality) (head, rest string) {
	if q.Bitrate <= 0 || q.AtMost || q.Device != "" {
		return q.Long(), ""
	}
	head = locales.TrackInfoBitrateValue(int(math.Round(q.Bitrate)))
	if q.Average {
		head = locales.TrackInfoBitrateAverage(int(math.Round(q.Bitrate)))
	}
	q.Bitrate = 0
	return head, q.Long()
}

// followQuality tells the views, until the call it returns, as the quality of
// what plays changes.
func (s *shell) followQuality() func() {
	return s.svc.Player.WatchQuality(func() { s.update(func() { s.qualityVer.Set(s.qualityVer.Peek() + 1) }) })
}

// nowQuality is what the player knows of the sound, and of which track. It is a
// variable for tests, which play none.
var nowQuality = func(s *shell) (app.AudioQuality, string) { return s.svc.Player.NowQuality() }

// qualityPlaying is the quality of the entry of the queue that plays, for a
// view to follow: the zero AudioQuality while it isn't known, or is still the
// one of the track before.
func (s *shell) qualityPlaying() app.AudioQuality {
	s.qualityVer.Get()
	q, of := nowQuality(s)
	if cur, ok := s.play.Get().Current(); !ok || cur.Track.ID != of {
		return app.AudioQuality{}
	}
	return q
}
