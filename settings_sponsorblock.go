package main

import (
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/sponsorblock"
	"github.com/fzn0x/mixmusic/locales"
)

// The group of Settings › Playback that skips the parts of videos
// SponsorBlock marks (#548): the switch, the kinds of parts skipped, the
// highlight, the server, and SponsorBlock's credit.

func init() { addSettings("playback", 75, (*shell).skipPartsSettings) }

// partRows are the rows of Settings › Playback › Skip parts of videos,
// which register from their features' files.
const partRows = "playback › Skip parts of videos"

// skipPartsSettings show the rows of skipping parts of videos.
func (s *shell) skipPartsSettings() {
	s.group(locales.SkipPartsGroup(), func() { s.settingsOf(partRows) })
}

func init() { addSettings(partRows, 10, (*shell).skipPartsRow) }

// skipPartsRow turns the skipping on.
func (s *shell) skipPartsRow() {
	s.row(locales.SkipPartsTitle(), locales.SkipPartsAbout(), func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.SkipParts.On).Label(locales.SkipPartsSwitchLabel()).Changed() {
			s.save()
		}
	}, "sponsorblock sponsor intro outro segments")
}

// partKindAbout tells what each kind of part holds.
func partKindAbout(kind sponsorblock.Kind) string {
	switch kind {
	case sponsorblock.NonMusic:
		return locales.SkipPartsKindNonMusic()
	case sponsorblock.Sponsor:
		return locales.SkipPartsKindSponsor()
	case sponsorblock.SelfPromo:
		return locales.SkipPartsKindSelfPromo()
	case sponsorblock.Interaction:
		return locales.SkipPartsKindInteraction()
	case sponsorblock.Intro:
		return locales.SkipPartsKindIntro()
	case sponsorblock.Outro:
		return locales.SkipPartsKindOutro()
	case sponsorblock.Preview:
		return locales.SkipPartsKindPreview()
	case sponsorblock.Hook:
		return locales.SkipPartsKindHook()
	case sponsorblock.Filler:
		return locales.SkipPartsKindFiller()
	}
	return ""
}

func init() { addSettings(partRows, 20, (*shell).partKindRows) }

// partKindRows tick the kinds of parts skipped, each in a row of its own,
// while parts are skipped.
func (s *shell) partKindRows() {
	if !s.set.SkipParts.On {
		return
	}
	for _, kind := range sponsorblock.Kinds {
		on := s.set.SkipParts.Skips(kind)
		s.row(partKindName(kind), partKindAbout(kind), func() {
			// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep on in a *ui.Signal and pass it
			box := s.pointerKeys(ui.Checkbox(&on, "").Key("skip-part-" + string(kind))).Label(locales.SkipPartsKindSkip(partKindName(kind)))
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if box.Changed() {
				kinds := slices.DeleteFunc(slices.Clone(s.set.SkipParts.Kinds), func(k sponsorblock.Kind) bool { return k == kind })
				if on {
					kinds = append(kinds, kind)
				}
				s.set.SkipParts.Kinds = kinds
				s.save()
			}
		}, "sponsorblock skip part")
	}
}

func init() { addSettings(partRows, 30, (*shell).highlightRow) }

// highlightRow marks the highlight SponsorBlock tells of a video, while
// parts are skipped.
func (s *shell) highlightRow() {
	if !s.set.SkipParts.On {
		return
	}
	s.row(locales.SkipPartsHighlightTitle(), locales.SkipPartsHighlightAbout(), func() {
		on := s.set.SkipParts.Highlight
		// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep on in a *ui.Signal and pass it
		box := s.pointerKeys(ui.Checkbox(&on, "").Key("part-highlight")).Label(locales.SkipPartsHighlightMark())
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if box.Changed() {
			s.set.SkipParts.Highlight = on
			s.save()
		}
	}, "sponsorblock highlight jump")
}

func init() { addSettings(partRows, 40, (*shell).partServerRow) }

// partServerRow names the mirror of SponsorBlock to ask in its place,
// while parts are skipped.
func (s *shell) partServerRow() {
	if !s.set.SkipParts.On {
		return
	}
	s.row(locales.SkipPartsServerTitle(), locales.SkipPartsServerAbout(), func() {
		in, _ := s.settingInput("part-server", s.set.SkipParts.Server, func(address string) {
			server := sponsorblock.Server(address)
			if address != "" && server == "" {
				s.notes = append(s.notes, notice(locales.SkipPartsServerUse(sponsorblock.ServerURL)))
				return
			}
			s.set.SkipParts.Server = server
			s.save()
		})
		in.Placeholder(sponsorblock.ServerURL).Width(260).Label(locales.SkipPartsServerLabel())
	}, "sponsorblock mirror address")
}

func init() { addSettings(partRows, 50, (*shell).partCredit) }

// partCredit credits SponsorBlock's data, as its license asks.
func (s *shell) partCredit() {
	k := &s.lk
	const license, site = "CC BY-NC-SA 4.0", "https://sponsor.ajay.app/"
	s.found("", locales.SkipPartsCredit(license, site), func() {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.RichText(func() {
			inlineMessage(locales.SkipPartsCredit(mark(0, license), mark(1, site)),
				func(text string) { s.linkOf(text, "https://creativecommons.org/licenses/by-nc-sa/4.0/") },
				func(text string) { s.linkOf(text, site) })
		}).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Padding(12, 0), style.MaxWidth(720))
	})
}

// partKindName is the kind's name, as the settings and the seek bar show
// it, in the language shown.
func partKindName(kind sponsorblock.Kind) string {
	switch kind {
	case sponsorblock.NonMusic:
		return locales.SkipPartsNameNonMusic()
	case sponsorblock.Sponsor:
		return locales.SkipPartsNameSponsor()
	case sponsorblock.SelfPromo:
		return locales.SkipPartsNameSelfPromo()
	case sponsorblock.Interaction:
		return locales.SkipPartsNameInteraction()
	case sponsorblock.Intro:
		return locales.SkipPartsNameIntro()
	case sponsorblock.Outro:
		return locales.SkipPartsNameOutro()
	case sponsorblock.Preview:
		return locales.SkipPartsNamePreview()
	case sponsorblock.Hook:
		return locales.SkipPartsNameHook()
	case sponsorblock.Filler:
		return locales.SkipPartsNameFiller()
	case sponsorblock.Highlight:
		return locales.SkipPartsNameHighlight()
	}
	return kind.Name()
}
