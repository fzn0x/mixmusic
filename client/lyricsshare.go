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
	// ver counts the lines chosen and let go (the shell's pickVer, given as
	// the choosing starts), which what shows them follows.
	ver *ui.Signal[int]
}

// picking reports whether lines of the lyrics of track are being chosen.
func (p *lyricsPick) picking(track string) bool { return p.on && p.track == track }

// toggle chooses line i, which shows text, or lets it go, and says
// whether the line is chosen now. A card holds only so many lines.
func (p *lyricsPick) toggle(i int, text string) bool {
	if _, ok := p.lines[i]; ok {
		delete(p.lines, i)
		p.changed()
		return false
	}
	if len(p.lines) >= lyricsPickMax {
		return false
	}
	if p.lines == nil {
		p.lines = map[int]string{}
	}
	p.lines[i] = text
	p.changed()
	return true
}

// changed tells what follows the lines chosen that they changed.
func (p *lyricsPick) changed() {
	if p.ver != nil {
		p.ver.Set(p.ver.Peek() + 1)
	}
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
	ver := s.pickVer()
	// The lines are chosen and let go of in handlers, and the lyrics are made
	// again as the choosing starts and stops, which the bar then shows.
	picking := pick.picking(t.ID)
	chosen := func() int { ver.Get(); return len(pick.lines) }
	ui.Row().Key("lyrics-share-"+where).Style(style.Gap(8), style.Align(style.Center), style.Wrap(true), style.Padding(0, 24, 8)).Children(func() {
		// On the now playing page, Find in the lyrics is beside Share lines;
		// the panel has it in its head (lyricsfind.go).
		if where == "page" {
			defer s.lyricsFindButton(where, 18)
		}
		if !picking {
			s.button("lyrics-share-start-"+where, locales.LyricsShareLines(), false).OnClick(func() {
				*pick = lyricsPick{on: true, track: t.ID, ver: ver}
				s.touch()
			})
			return
		}
		hint := locales.LyricsShareHint()
		save, story := locales.LyricsShareSave(), locales.LyricsShareStory()
		if onPhone {
			hint, save, story = tapOrOK(television(), locales.LyricsShareHintTap, locales.LyricsShareHintRemote), locales.LyricsShareSend(), locales.LyricsShareSendStory()
		}
		ui.Text(func() string {
			if n := chosen(); n > 0 {
				return locales.LyricsShareChosen(n)
			}
			return hint
		}).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
		ui.Show(func() bool { return chosen() > 0 }, func() {
			s.button("lyrics-share-save-"+where, save, true).OnClick(func() {
				s.saveLyricsCard(t, ly, sharecard.Square)
			})
			s.button("lyrics-share-story-"+where, story, false).OnClick(func() {
				s.saveLyricsCard(t, ly, sharecard.Story)
			})
			if s.canShareVideo(ly) {
				s.button("lyrics-share-video-"+where, locales.LyricsShareVideo(), false).OnClick(func() {
					s.openShareVideo(t, ly)
				})
			}
		})
		s.button("lyrics-share-cancel-"+where, locales.LyricsShareDone(), false).OnClick(func() {
			*pick = lyricsPick{}
			s.touch()
		})
	})
}

// pickLine makes the element of line i, which shows text, choose the line
// when clicked, and shows it chosen. It takes the focus, so that the keys,
// and a TV's remote, reach it and choose it with Enter or OK.
func (s *shell) pickLine(p ui.Element, i int, text string) {
	k := &s.lk
	pick := &s.lyricPick
	ver := s.pickVer()
	chosen := func() bool {
		ver.Get()
		_, ok := pick.lines[i]
		return ok
	}
	p.Style(style.Cursor(style.CursorPointer), style.When(chosen, style.Background(k.tint(0.2)), style.Radius(k.radiusSm)))
	p.Focusable().Role(ui.RoleToggleButton).Checked(chosen)
	if k.strong {
		p.FocusRingOffset(-k.theme.FocusRingWidth) // the list would cut it at its sides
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
