package main

// An episode's details, where a song shows its lyrics: the side panel, the
// now playing page and the notch player show the show, views, day and
// length of the episode that plays, and its description, whose times play
// it from there and whose links open in the browser.

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// lyricsTitle names what shows where the lyrics do: an episode's details,
// or the lyrics of a song.
func (s *shell) lyricsTitle() string {
	if cur, ok := s.play.Get().Current(); ok && cur.Track.IsEpisode() {
		return locales.EpisodeDetails()
	}
	return locales.EpisodeLyrics()
}

// lyricsIcon is the icon of the button that shows the lyrics, or an
// episode's details.
func (s *shell) lyricsIcon() string {
	if cur, ok := s.play.Get().Current(); ok && cur.Track.IsEpisode() {
		return "details"
	}
	return "lyrics"
}

// episodeDetailsOf fetches the details of the episode t: Catalog keeps
// them, so a refresh doesn't ask its service again.
func (s *shell) episodeDetailsOf(t media.Track) (string, *loaded[media.EpisodeDetails]) {
	key := "episode-details:" + t.ID
	return key, fetch(s, key, func(ctx context.Context) (media.EpisodeDetails, error) { return s.svc.Catalog.EpisodeDetails(ctx, t) })
}

// openWebPage opens a link of a description in the browser; tests replace
// it.
var openWebPage = func(s *shell, u string) { s.openExternal(u) }

// episodeDetails shows the details of the episode t, which plays: what it
// is of, then its description, line by line, the line of the chapter that
// plays lit with the accent. Only the lines near the view are built. large
// sets them on the now playing page; while they load, or when they fail,
// it says so as the lyrics do.
func (s *shell) episodeDetails(t media.Track, large bool) {
	k := &s.lk
	where := pick(large, "page", "panel")
	key, l := s.episodeDetailsOf(t)
	if !l.done || l.err != nil {
		s.episodeFacts(t, media.EpisodeDetails{})
		if !l.done {
			s.emptyIn(locales.EpisodeLooking())
			return
		}
		s.emptyIn(errorText(l.err))
		// An episode without details stays so; a failure may pass.
		if !errors.Is(l.err, app.ErrNoEpisodeDetails) {
			ui.Row().Style(style.Padding(0, 24, 8)).Children(func() {
				s.button("details-retry-"+where, locales.EpisodeTryAgain(), false).OnClick(func() {
					s.forget(key)
				})
			})
		}
		return
	}
	d := l.value
	limit := s.seekLimit(t, d)
	// The chapter that plays, which follows the position.
	playing := ui.NewMemo(func() int {
		if at := chapterAt(d.Chapters, s.pos.Get()+lyricsLead(s.play.Get().Speed), limit); at >= 0 {
			return d.Chapters[at].Line
		}
		return -1
	})
	lines := d.Description
	// The transcript, from the episode's captions, follows the description.
	tr, desc := s.transcriptOf(t), max(len(lines), 1)
	said := s.transcriptSaid(tr)
	rows := make([]int, 1+desc+transcriptRows(tr))
	for i := range rows {
		rows[i] = i
	}
	box := ui.Column().Key("details-"+where+"-"+t.ID).Style(style.Grow(1), style.MinHeight(0))
	box.Children(func() {
		list := ui.List(rows, func(i int) int { return i }, func(i int, _ ui.ListRow) {
			switch {
			case i > desc:
				s.transcriptRow(i-1-desc, tr, limit, said)
			case i == 0:
				s.episodeFacts(t, d)
			case len(lines) == 0:
				s.emptyIn(locales.EpisodeNoDescription())
			case blankLine(lines[i-1]):
				ui.Box().Style(style.Height(8))
			default:
				ink := func() style.Color {
					if playing.Get() == i-1 {
						return k.accent
					}
					return k.text
				}
				s.descriptionLine(lines[i-1], ink, limit)
			}
		})
		list.Key("details-list-"+where).Label(locales.EpisodeDetails()).
			Style(style.Grow(1), style.MinHeight(0))
		s.innerScroller(box, list.Element)
		s.readsIn(list.Element)
	})
}

// episodeFacts says what show the episode t is of, and its views, day and
// length: those of its details d, or its own while d tells none. The
// show's name opens its page.
func (s *shell) episodeFacts(t media.Track, d media.EpisodeDetails) {
	k := &s.lk
	show, day, length, plays := d.Show, d.Released, d.DurationMs, d.Plays
	if e := t.Episode; e != nil {
		if show.Name == "" {
			show = e.Show
		}
		if day == "" {
			day = e.Released
		}
	}
	if length <= 0 {
		length = t.DurationMs
	}
	if plays <= 0 {
		plays = t.Plays
	}
	var facts []string
	if v := playsLabel(media.Track{Video: true, Plays: plays}); v != "" {
		facts = append(facts, v)
	}
	if v := releasedLabel(day, time.Now()); v != "" {
		facts = append(facts, v)
	}
	if length > 0 {
		facts = append(facts, longDuration(ms(length)))
	}
	s.linkedText(func() {
		sep := ""
		if show.Name != "" {
			if show.ID == "" {
				ui.Text(show.Name)
			} else {
				s.linkOf(show.Name, "").OnClick(func() {
					s.navigate(podcastPath(show.ID))
				})
			}
			sep = " · "
		}
		for _, f := range facts {
			ui.Text(sep + f)
			sep = " · "
		}
	}).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Padding(4, 24, 12))
}

// descriptionLine is a line of a description: its links to web pages open
// them in the browser, and its times within limit play the episode from
// there, once it plays; the rest is plain text.
func (s *shell) descriptionLine(line []media.TextRun, ink func() style.Color, limit time.Duration) {
	k := &s.lk
	s.linkedText(func() {
		for _, r := range line {
			switch {
			case strings.HasPrefix(r.Link, "https://") || strings.HasPrefix(r.Link, "http://"):
				s.linkOf(r.Text, "").Tooltip(r.Link).OnClick(func() {
					if u := media.WebLink(r.Link); u != "" {
						openWebPage(s, u)
					}
				})
			case r.Seek && ms(r.AtMs) < limit:
				// An episode that loads isn't moved, as the lyrics don't move a
				// song that loads.
				s.linkOf(r.Text, "").Label(locales.EpisodePlayFrom(r.Text)).OnClick(func() {
					if !s.st.Loading {
						s.p.Seek(ms(r.AtMs))
					}
				})
			default:
				ui.Text(r.Text)
			}
		}
	}).Style(style.FontSize(k.bodySize()), style.TextColor(ink), style.Padding(2, 24))
}

// blankLine reports whether a line of a description holds only spaces.
func blankLine(line []media.TextRun) bool {
	for _, r := range line {
		if strings.TrimSpace(r.Text) != "" {
			return false
		}
	}
	return true
}

// seekLimit is how far into the episode t, which plays, the times of its
// details d may seek: its length, as the player knows it, or as its
// service tells. Where none is known, and in a live stream, they don't.
func (s *shell) seekLimit(t media.Track, d media.EpisodeDetails) time.Duration {
	switch {
	case s.st.Live:
		return 0
	case s.st.Duration > 0:
		return s.st.Duration
	case t.DurationMs > 0:
		return ms(t.DurationMs)
	}
	return ms(d.DurationMs)
}

// chapterAt returns the index of the chapter of chapters, sorted by time,
// that plays at pos, or -1 before the first: those past limit don't count.
func chapterAt(chapters []media.Chapter, pos, limit time.Duration) int {
	n := sort.Search(len(chapters), func(i int) bool {
		at := ms(chapters[i].AtMs)
		return at > pos || at >= limit
	})
	return n - 1
}

// chapters shows in the notch the chapter of the episode t that plays now,
// with those before and after it, as it shows the line of a song sung now.
// Details that load, or fail, say so as lyrics do.
func (n *notch) chapters(t media.Track) {
	s := n.s
	note := func(text string) {
		ui.Text(text).Style(style.FontSize(12), style.TextColor(notchMuted), style.MaxLines(3))
	}
	// The details load, or fail, as the lyrics do; the chapter shown follows
	// the position.
	ui.Dynamic(func() {
		key, l := s.episodeDetailsOf(t)
		switch {
		case !l.done:
			note(locales.EpisodeLooking())
			return
		case l.err != nil:
			note(errorText(l.err))
			if !errors.Is(l.err, app.ErrNoEpisodeDetails) {
				again := s.buttonBase().Key("notch-details-retry").Style(style.Padding(4, 10), style.Radius(12), style.BorderWidth(1), style.BorderColor(notchMuted), style.AlignSelf(style.Start), style.Cursor(style.CursorPointer)).Label(locales.EpisodeTryAgain())
				n.buttonLook(again, false)
				again.Children(func() { ui.Text(locales.EpisodeTryAgain()).Style(style.FontSize(12), style.TextColor(notchWhite)) })
				again.OnClick(func() {
					s.forget(key)
				})
			}
			return
		}
		chapters, limit := l.value.Chapters, s.seekLimit(t, l.value)
		in := chapterAt(chapters, max(limit, 0), limit) + 1
		if in == 0 {
			note(locales.EpisodeNoChapters())
			return
		}
		ui.DynamicOn(func() int {
			return max(chapterAt(chapters[:in], s.pos.Get()+lyricsLead(s.play.Get().Speed), limit), 0)
		}, func(at int) {
			if at > 0 {
				ui.Text(chapters[at-1].Title).Style(style.FontSize(12), style.TextColor(notchMuted), style.SingleLine(true), style.MinWidth(0))
			}
			ui.Text(chapters[at].Title).Style(style.FontSize(15), style.FontWeight(600), style.TextColor(notchWhite), style.MaxLines(2), style.MinWidth(0))
			if at+1 < in {
				ui.Text(chapters[at+1].Title).Style(style.FontSize(12), style.TextColor(notchMuted), style.SingleLine(true), style.MinWidth(0))
			}
		})
	})
}
