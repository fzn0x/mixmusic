package main

// An episode's transcript, under its details: the captions of its video
// on YouTube, made from speech when it has no other (Catalog.Transcript),
// while YouTube captions is a source of lyrics. Each line shows its time,
// the line said now lit with the accent, and a click on one plays the
// episode from there, as a line of synced lyrics does.

import (
	"context"
	"strconv"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// transcriptOf fetches the transcript of the episode t: nothing shows of
// it until it comes, nor when it has none.
func (s *shell) transcriptOf(t media.Track) lyrics.Lyrics {
	l := fetch(s, "transcript:"+t.ID, func(ctx context.Context) (lyrics.Lyrics, error) { return s.svc.Catalog.Transcript(ctx, t) })
	if !l.done || l.err != nil {
		return lyrics.Lyrics{}
	}
	return l.value
}

// transcriptRows is how many rows of an episode's details its transcript
// tr takes: its title and its lines, none without lines.
func transcriptRows(tr lyrics.Lyrics) int {
	if len(tr.Lines) == 0 {
		return 0
	}
	return 1 + len(tr.Lines)
}

// transcriptRow builds row i of the transcript tr: its title, then its
// lines, the one said now lit; those within limit play the episode from
// their time.
func (s *shell) transcriptRow(i int, tr lyrics.Lyrics, limit time.Duration) {
	k := &s.lk
	if i == 0 {
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		ui.Column().Padding(16, 24, 4).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.EpisodeTranscriptTitle()).Style(style.FontSize(k.bodySize()), style.FontWeight(600))
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.EpisodeTranscriptSource()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
		})
		return
	}
	at := i - 1
	line := tr.Lines[at]
	said := -1
	if tr.Synced {
		pos := s.st.Position + lyricsLead(s.st.Speed)
		for j, l := range tr.Lines {
			if ms(l.TimeMs) > pos {
				break
			}
			said = j
		}
	}
	ink := k.text
	if at == said {
		ink = k.accent
	}
	when := clock(ms(line.TimeMs))
	row := ui.Row().Key("transcript-"+strconv.Itoa(at)).Style(style.Gap(12), style.Padding(2, 24))
	seeks := tr.Synced && ms(line.TimeMs) < limit
	if seeks {
		// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
		row.Label(locales.EpisodePlayFrom(when + ", " + line.Text)).Cursor(style.CursorPointer).Focusable()
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if row.Clicked() && !s.st.Loading {
			s.p.Seek(ms(line.TimeMs))
		}
	}
	row.Children(func() {
		if tr.Synced {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(when).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Width(48), style.NoShrink(true))
		}
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(line.Text).Style(style.FontSize(k.bodySize()), style.TextColor(ink), style.Grow(1), style.MinWidth(0))
	})
}
