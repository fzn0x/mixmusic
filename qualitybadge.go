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
// lyrics and the full-screen player show them: an icon and a word in a thin
// outline, "Lossless" beside the FLAC project's name, or Opus's own symbol and
// "Opus". The numbers are in the card under the pointer, or a tap, and in what a
// screen reader reads. The marks of Dolby, of Hi-Res Audio and of music services
// take a licence, and are in none.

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
func (s *shell) qualityBadges(key string, ink style.Color, side style.Alignment) {
	ui.DynamicOn(s.qualityPlaying, func(q app.AudioQuality) {
		marks := qualityMarks(q)
		if len(marks) == 0 {
			return
		}
		size := s.lk.captionSize()
		over, open := ui.NewSignal(false), ui.NewSignal(false)
		// One picture to a screen reader, which reads all of the card.
		all, rest := qualityNumbers(q)
		if rest != "" {
			all += ", " + rest
		}
		row := ui.Row().Key(key).Role(ui.RoleImage).Label(all).OnHover(over.Set).Style(style.Gap(6), style.NoShrink(true), style.Align(style.Center), style.AlignSelf(side))
		row.Children(func() {
			for _, m := range marks {
				ui.Row().Style(style.Gap(4), style.Height(size+8), style.Padding(0, 7), style.Radius(6), style.Align(style.Center),
					style.BorderWidth(1), style.BorderColor(ink.Alpha(0.32))).Children(func() {
					if m.icon != "" {
						high := size + 1
						switch m.icon {
						case "opus":
							high = size + 5 // wider than it is high
						case "flac":
							high = 2 * size
						}
						ui.Icon(badgeIcons[m.icon]).Style(style.FontSize(high), style.TextColor(ink))
					}
					if m.word == "" {
						return
					}
					ui.Text(m.word).Style(style.FontSize(size-0.5), style.FontWeight(600), style.TextColor(ink), style.SingleLine(true))
				})
			}
		})
		place, card := ui.Placement{Side: ui.SideTop, Align: style.Center, Offset: 8}, func(panel ui.Element) { s.qualityCard(panel, q) }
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

// qualitySlot is qualityBadges in a row of its own, as high while there are none.
func (s *shell) qualitySlot(key string, ink style.Color) {
	ui.Column().Style(style.MinHeight(s.lk.captionSize()+8), style.NoShrink(true), style.AlignSelf(style.Center)).Children(func() {
		s.qualityBadges(key, ink, style.Center)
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
