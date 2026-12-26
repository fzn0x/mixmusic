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

// transcriptSaid is the line of the transcript tr said now, -1 before the
// first and for one that isn't synced, which follows the position.
func (s *shell) transcriptSaid(tr lyrics.Lyrics) *ui.Memo[int] {
	return ui.NewMemo(func() int {
		said := -1
		if tr.Synced {
			pos := s.pos.Get() + lyricsLead(s.play.Get().Speed)
			for j, l := range tr.Lines {
				if ms(l.TimeMs) > pos {
					break
				}
				said = j
			}
		}
		return said
	})
}

// transcriptRow builds row i of the transcript tr: its title, then its
// lines, the one said now lit; those within limit play the episode from
// their time.
func (s *shell) transcriptRow(i int, tr lyrics.Lyrics, limit time.Duration, said *ui.Memo[int]) {
	k := &s.lk
	if i == 0 {
		ui.Column().Style(style.Padding(16, 24, 4)).Children(func() {
			ui.Text(locales.EpisodeTranscriptTitle()).Style(style.FontSize(k.bodySize()), style.FontWeight(600))
			ui.Text(locales.EpisodeTranscriptSource()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
		})
		return
	}
	at := i - 1
	line := tr.Lines[at]
	when := clock(ms(line.TimeMs))
	row := ui.Row().Key("transcript-"+strconv.Itoa(at)).Style(style.Gap(12), style.Padding(2, 24))
	seeks := tr.Synced && ms(line.TimeMs) < limit
	if seeks {
		row.Label(locales.EpisodePlayFrom(when + ", " + line.Text)).Style(style.Cursor(style.CursorPointer)).Focusable()
		s.keepsClear(row)
		row.OnClick(func() {
			if !s.st.Loading {
				s.p.Seek(ms(line.TimeMs))
			}
		})
	}
	row.Children(func() {
		if tr.Synced {
			ui.Text(when).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Width(k.wide(48)), style.NoShrink(true))
		}
		ui.Text(line.Text).Style(style.FontSize(k.bodySize()), style.TextColor(func() style.Color {
			if said.Get() == at {
				return k.accent
			}
			return k.text
		}), style.Grow(1), style.MinWidth(0))
	})
}
