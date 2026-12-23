package main

import (
	"image"
	"slices"
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/sharecard"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// Share lines, above the lyrics, lets the user choose lines of them, by
// clicking each, and save them as an image card: the lines large, and the
// song's cover, title and artist at its foot, with where the lyrics come
// from, which their licences ask for, and MixMusic's mark and name at the
// bottom right. While lines are being chosen, a
// click on a line chooses it rather than plays the song from there.

// lyricsPickMax is how many lines a card holds: the card shrinks its text
// to fit, and past this the words would be too small to read.
const lyricsPickMax = 12

// lyricsPick is the lines being chosen: of which track, by their index,
// and the words each shows.
type lyricsPick struct {
	on    bool
	track string
	lines map[int]string
}

// picking reports whether lines of the lyrics of track are being chosen.
func (p *lyricsPick) picking(track string) bool { return p.on && p.track == track }

// toggle chooses line i, which shows text, or lets it go, and says
// whether the line is chosen now. A card holds only so many lines.
func (p *lyricsPick) toggle(i int, text string) bool {
	if _, ok := p.lines[i]; ok {
		delete(p.lines, i)
		return false
	}
	if len(p.lines) >= lyricsPickMax {
		return false
	}
	if p.lines == nil {
		p.lines = map[int]string{}
	}
	p.lines[i] = text
	return true
}

// chosen are the words of the lines chosen, in the order of the lyrics.
func (p *lyricsPick) chosen() []string {
	keys := make([]int, 0, len(p.lines))
	for i := range p.lines {
		keys = append(keys, i)
	}
	slices.Sort(keys)
	out := make([]string, len(keys))
	for n, i := range keys {
		out[n] = p.lines[i]
	}
	return out
}

// lyricsShareBar is the row above the lyrics of t that starts choosing
// lines, and, while lines are chosen, saves them or stops.
func (s *shell) lyricsShareBar(t media.Track, ly lyrics.Lyrics, where string) {
	k := &s.lk
	pick := &s.lyricPick
	if pick.on && pick.track != t.ID {
		*pick = lyricsPick{}
	}
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	ui.Row().Key("lyrics-share-"+where).Style(style.Gap(8), style.Align(style.Center), style.Wrap(true)).Padding(0, 24, 8).Children(func() {
		// On the now playing page, Find in the lyrics is beside Share lines;
		// the panel has it in its head (lyricsfind.go).
		if where == "page" {
			defer s.lyricsFindButton(where, 18)
		}
		if !pick.picking(t.ID) {
			s.button("lyrics-share-start-"+where, locales.LyricsShareLines(), false).OnClick(func() {
				*pick = lyricsPick{on: true, track: t.ID}
			})
			return
		}
		n := len(pick.lines)
		hint := locales.LyricsShareHint()
		save, story := locales.LyricsShareSave(), locales.LyricsShareStory()
		if onPhone {
			hint, save, story = tapOrOK(television(), locales.LyricsShareHintTap, locales.LyricsShareHintRemote), locales.LyricsShareSend(), locales.LyricsShareSendStory()
		}
		if n > 0 {
			hint = locales.LyricsShareChosen(n)
		}
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(hint).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
		if n > 0 {
			s.button("lyrics-share-save-"+where, save, true).OnClick(func() {
				s.saveLyricsCard(t, ly, sharecard.Square)
			})
			s.button("lyrics-share-story-"+where, story, false).OnClick(func() {
				s.saveLyricsCard(t, ly, sharecard.Story)
			})
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if s.canShareVideo(ly) && s.button("lyrics-share-video-"+where, locales.LyricsShareVideo(), false).Clicked() {
				s.openShareVideo(t, ly)
			}
		}
		// TODO(mygo 1.0): this handler changes *pick, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.button("lyrics-share-cancel-"+where, locales.LyricsShareDone(), false).OnClick(func() {
			*pick = lyricsPick{}
		})
	})
}

// pickLine makes the element of line i, which shows text, choose the line
// when clicked, and shows it chosen. It takes the focus, so that the keys,
// and a TV's remote, reach it and choose it with Enter or OK.
func (s *shell) pickLine(p ui.Element, i int, text string) {
	k := &s.lk
	pick := &s.lyricPick
	_, chosen := pick.lines[i]
	// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
	p.Cursor(style.CursorPointer).Focusable().Role(ui.RoleToggleButton).Checked(chosen)
	if chosen {
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		p.Background(k.accent.Alpha(0.2)).Radius(k.radiusSm)
	}
	p.OnClick(func() {
		pick.toggle(i, text)
	})
}

// saveLyricsCard saves the lines chosen of the lyrics ly of t as a card.
func (s *shell) saveLyricsCard(t media.Track, ly lyrics.Lyrics, size sharecard.Size) {
	lines := s.lyricPick.chosen()
	colors := s.lk.cardColors()
	artist := names(t.Artists)
	credit := lyricsCredit(ly)
	mark := s.set.LyricsCardMark
	s.keepCard(t.Title, t.Artwork, size, func(cover image.Image, size sharecard.Size) sharecard.Card {
		c := sharecard.Card{Size: size, Colors: colors, Cover: cover, CoverAt: sharecard.CoverFoot}
		for n, text := range lines {
			gap := 30.0
			if n == 0 {
				gap = 0
			}
			c.Lines = append(c.Lines, sharecard.Line{Text: text, Size: 76, Weight: 700, MaxLines: 4, Gap: gap})
		}
		c.Foot = []sharecard.Line{{Text: t.Title, Size: 44, Weight: 700, MaxLines: 2}}
		if artist != "" {
			c.Foot = append(c.Foot, sharecard.Line{Text: artist, Size: 34, Weight: 400, Ink: colors.Muted})
		}
		if credit != "" {
			c.Foot = append(c.Foot, sharecard.Line{Text: credit, Size: 26, Weight: 400, Ink: colors.Muted, MaxLines: 2})
		}
		c.Mark = cardMark(mark)
		return c
	})
}

// cardLogo is MixMusic's mark in its pink, as the sidebar shows it beside
// the name, drawn once for the cards that carry it.
var cardLogo = sync.OnceValue(func() image.Image { return brandMark.Image(256, 256, nil) })
