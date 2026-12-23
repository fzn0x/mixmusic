package main

// Library › Identified (#637): the songs song recognition named, the
// latest first, grouped by Today, Yesterday, This week, This month and
// Earlier, with what each take heard and when. A search looks through
// every field; each row plays and likes its song's closest track, opens
// its card, and deletes it; Clear identified songs forgets them all,
// once asked. The tab shows once a song is kept.

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// identifiedHistory is the tab's content.
func (s *shell) identifiedHistory() {
	k := &s.lk
	v := &s.identify
	all := s.a.Identified()
	if len(all) == 0 {
		return // the tab goes as its last song does
	}
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Row().Style(style.Gap(8), style.Wrap(true), style.Align(style.Center)).Margin(0, 0, 16).Children(func() {
		s.button("identified-new", locales.CmdIdentify(), true).OnClick(func() {
			s.openIdentify()
		})
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep v.query in a *ui.Signal and pass it
		keyboard(ui.TextInput(&v.query).Key("identified-search"), fieldFind).Placeholder(locales.IdentifiedSearch()).
			Label(locales.IdentifiedSearch()).Style(style.Width(260))
		// TODO(mygo 1.0): this handler changes v.clearing, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.button("identified-clear", locales.IdentifiedClear(), false).OnClick(func() {
			v.clearing = true
		})
	})
	if s.confirm("identified-clear", &v.clearing, locales.IdentifiedClear(), locales.IdentifiedClearQuestion(), locales.LibraryClear()) {
		if err := s.a.ClearIdentified(); err != nil {
			s.notes = append(s.notes, noticeOf(err))
		}
	}
	shown := searchIdentified(all, v.query)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(shown) == 0 {
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.IdentifiedNoMatch(strings.TrimSpace(v.query))).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted))
		return
	}
	now := time.Now()
	last := ""
	for _, e := range shown {
		if g := identifiedGroup(e.At, now); g != last {
			last = g
			s.sectionTitle(g)
		}
		s.identifiedRow(e)
	}
}

// searchIdentified returns the songs of all that hold every word of query,
// in any field, as the language folds case.
func searchIdentified(all []app.Identified, query string) []app.Identified {
	words := strings.Fields(strings.ToLower(query))
	if len(words) == 0 {
		return all
	}
	var out []app.Identified
	for _, e := range all {
		g := e.Song
		hay := strings.ToLower(strings.Join([]string{g.Title, g.Artist, g.Album, g.Genre, g.Released, g.Label, g.ISRC,
			g.Service, e.File, identifiedFrom(e)}, "\n"))
		if every(words, func(w string) bool { return strings.Contains(hay, w) }) {
			out = append(out, e)
		}
	}
	return out
}

// every reports whether ok holds of each of words.
func every(words []string, ok func(string) bool) bool {
	for _, w := range words {
		if !ok(w) {
			return false
		}
	}
	return true
}

// identifiedGroup names the group of a song named at, seen at now: Today,
// Yesterday, This week, from its Monday, This month, else Earlier.
func identifiedGroup(at, now time.Time) string {
	day := func(t time.Time) time.Time {
		y, m, d := t.Date()
		return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
	}
	at, today := day(at.In(now.Location())), day(now)
	monday := today.AddDate(0, 0, -((int(today.Weekday()) + 6) % 7))
	switch {
	case !at.Before(today):
		return locales.IdentifiedToday()
	case !at.Before(today.AddDate(0, 0, -1)):
		return locales.IdentifiedYesterday()
	case !at.Before(monday):
		return locales.StatsThisWeek()
	case at.Year() == today.Year() && at.Month() == today.Month():
		return locales.StatsThisMonth()
	}
	return locales.IdentifiedEarlier()
}

// identifiedRow is a song of the tab: its cover, title, artist, what the
// take heard and when; Play and Like; and a menu that deletes it. A click
// opens its card.
func (s *shell) identifiedRow(e app.Identified) {
	k := &s.lk
	song := e.Song
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	row := s.buttonBase().Style(style.Direction(style.Horizontal), style.Gap(12), style.Align(style.Center), style.Padding(6, 8), style.Radius(k.radiusSm), style.Cursor(style.CursorPointer)).Label(song.Title)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if row.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(k.hover)
	}
	row.OnClick(func() {
		s.showCard(e)
	})
	row.Children(func() {
		var art []media.Image
		if song.Cover != "" {
			art = []media.Image{{URL: song.Cover, Width: 600, Height: 600}}
		}
		s.cover("identified-art-"+e.ID, art, 40, false)
		ui.Column().Style(style.Gap(2), style.Grow(1), style.MinWidth(0)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(song.Title).Style(style.FontSize(k.bodySize()), style.FontWeight(style.Weight(k.leadWeight())), style.SingleLine(true))
			line := identifiedFrom(e)
			if song.Artist != "" {
				line = song.Artist + " · " + line
			}
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(line).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
		})
		s.iconButton("identified-play-"+e.ID, "play", locales.PlayerPlay(), false, 18).OnClick(func() {
			s.onIdentifiedTrack(e, func(t media.Track) { s.p.PlayTracks([]media.Track{t}, 0) })
		})
		s.iconButton("identified-like-"+e.ID, "heart", locales.PlayerLike(), false, 18).OnClick(func() {
			s.onIdentifiedTrack(e, func(t media.Track) {
				if !s.a.IsLiked(t.ID) {
					s.setLiked(t, true)
				}
				s.notes = append(s.notes, notice(locales.IdentifiedLiked(t.Title)))
			})
		})
		s.rowMenu(s.iconButton("identified-menu-"+e.ID, "more", locales.CompactHeadMore(song.Title), false, 18), "identified-menu-"+e.ID, func(m *ui.Menu) {
			// TODO(mygo 1.0): this handler changes s.notes, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			m.Item(locales.LibraryDeleteItem()).OnClick(func() {
				if err := s.a.DeleteIdentified(e.ID); err != nil {
					s.notes = append(s.notes, noticeOf(err))
				}
			})
		})
	})
}

// onIdentifiedTrack finds the track of e, beside the main thread, and
// does do with it; a song no service has is searched for instead.
func (s *shell) onIdentifiedTrack(e app.Identified, do func(t media.Track)) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		t, err := s.a.IdentifiedTrack(ctx, e.Song)
		s.update(func() {
			switch {
			case errors.Is(err, app.ErrNoIdentifiedTrack):
				s.open(searchPath(strings.TrimSpace(e.Song.Title + " " + e.Song.Artist)))
			case err != nil:
				s.notes = append(s.notes, noticeOf(err))
			default:
				do(t)
			}
		})
	}()
}
