package main

// Who made a song, and where its artist plays, in Track info (#1815): a
// link to each artist's page, which tells of them, and what the page of its
// video on YouTube's website tells beside its likes (trackinfolikes.go): the
// release date, the label, who produced and wrote it, the others the label
// credits, and the artist's concerts to come, with who sells their tickets.
// They show once they are known: a track without a video, or whose video
// tells none, has only its artists.

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/youtube"
	"github.com/fzn0x/mixmusic/locales"
)

// concertsShown is how many concerts Track info shows before show all.
const concertsShown = 4

// songDetails are the sections Credits and Upcoming concerts of Track info
// of t.
func (s *shell) songDetails(t media.Track) {
	var page youtube.VideoPage
	if video := s.svc.Catalog.CommentsVideo(t); video != "" {
		l := fetch(s, videoPageKey(video), func(ctx context.Context) (youtube.VideoPage, error) { return videoPageOf(s, ctx, video) })
		if l.done && l.err == nil {
			page = l.value
		}
	}
	artists := slices.DeleteFunc(slices.Clone(t.Artists), func(a media.Ref) bool { return a.ID == "" || a.Name == "" })
	if len(artists) > 0 || page.Credits.Known() {
		s.trackInfoHeading(locales.TrackInfoCredits())
		if len(artists) > 0 {
			s.infoRowOf(locales.TrackInfoTagArtist(), func() { s.artistPages(artists) })
		}
		if rows := creditRows(page.Credits); len(rows) > 0 {
			s.infoRows(rows)
		}
	}
	s.concertRows(page.Concerts)
}

// trackInfoHeading is the title of a section of Track info.
func (s *shell) trackInfoHeading(title string) {
	k := &s.lk
	heading(ui.Text(k.sentence(title)).Style(style.FontSize(k.smallSize()), style.FontWeight(style.Weight(k.leadWeight())), style.Margin(8, 0, 0)), 3)
}

// infoRowOf is a row of infoRows whose value is what fill makes.
func (s *shell) infoRowOf(label string, fill func()) {
	k := &s.lk
	ui.Row().Style(style.Gap(16), style.Align(style.Start), s.stacked(2)).Children(func() {
		ui.Text(label).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Width(k.wide(112)), style.NoShrink(true))
		ui.Column().Style(style.Gap(4), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(fill)
	})
}

// artistPages links to the pages of artists, which Track info makes way for.
func (s *shell) artistPages(artists []media.Ref) {
	ui.Row().Style(style.Wrap(true), style.GapX(12), style.GapY(4)).Children(func() {
		for i, a := range artists {
			s.linkOf(a.Name, "").Key("track-info-artist-" + count(i)).Style(style.FontSize(s.lk.smallSize())).OnClick(func() {
				s.trackInfoSubject().Set("")
				// They close as another page shows, but the artist's may be there,
				// under them; the full-screen lyrics stay over any page.
				s.phone.sheetSig().Set(false)
				s.closeFullPlayer()
				s.stageOpen().Set(false)
				s.navigate(artistPath(a.ID))
			})
		}
	})
}

// creditRows are the rows of what a label tells of a song. The roles of the
// others are the label's words.
func creditRows(c youtube.SongCredits) []infoRow {
	var rows []infoRow
	add := func(label, value string) {
		if value != "" {
			rows = append(rows, infoRow{label, value, false})
		}
	}
	if !c.Released.IsZero() {
		add(locales.IdentifyReleased(), dateIn(c.Released, "yMMMd"))
	}
	add(locales.IdentifyLabel(), c.Label)
	add(locales.TrackInfoProducedBy(), strings.Join(c.Producers, ", "))
	add(locales.TrackInfoWrittenBy(), strings.Join(c.Writers, ", "))
	others := make([]string, len(c.Others))
	for i, o := range c.Others {
		others[i] = o.Role + ": " + strings.Join(o.Names, ", ")
	}
	add(locales.TrackInfoAlsoCredited(), strings.Join(others, "\n"))
	return rows
}

// concertRows are the section of the artist's concerts to come: the day,
// the place, and a link to each page that sells tickets.
func (s *shell) concertRows(concerts []youtube.Concert) {
	concerts = concertsToCome(concerts, time.Now())
	if len(concerts) == 0 {
		return
	}
	k := &s.lk
	title := locales.TrackInfoConcerts()
	s.trackInfoHeading(title)
	all := s.trackInfo.allConcerts
	shown := concerts
	// One more shows in the room of its link.
	if !all && len(concerts) > concertsShown+1 {
		shown = concerts[:concertsShown]
	}
	for i, c := range shown {
		s.infoRowOf(concertDay(c, time.Now()), func() {
			where := []string{}
			for _, w := range []string{c.Place, c.Venue} {
				if w != "" {
					where = append(where, w)
				}
			}
			ui.Text(strings.Join(where, " · ")).Style(style.FontSize(k.smallSize())).Selectable()
			ui.Row().Style(style.Wrap(true), style.GapX(12), style.GapY(4)).Children(func() {
				for j, from := range c.Tickets {
					s.linkOf(from.Seller, "").Key("track-info-tickets-" + count(i) + "-" + count(j)).Tooltip(from.URL).
						Label(locales.TrackInfoTicketsFrom(from.Seller)).Style(style.FontSize(k.smallSize())).
						OnClick(func() { openWebPage(s, from.URL) })
				}
			})
		})
	}
	if len(concerts) > concertsShown+1 {
		label, name := locales.ShelfShowAll(), locales.ShelfShowAllLabel(k.sentence(title))
		if all {
			label, name = locales.CommentsShowLess(), locales.CommentsShowLess()
		}
		const key = "track-info-concerts-all"
		// The rows above it come and go, so it takes the focus along.
		link := s.focusTo(key, s.link(key, label, nil).Label(name))
		link.OnClick(func() {
			s.trackInfo.allConcerts = !all
			s.passFocus(link, s.pagePath, key)
			s.touch()
		})
	}
	ui.Text(locales.TrackInfoConcertsNote()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
}

// concertsToCome are the concerts but those that were before the day before
// now, as it is still that day somewhere: the page they came with is kept
// while MixMusic runs.
func concertsToCome(concerts []youtube.Concert, now time.Time) []youtube.Concert {
	from := time.Date(now.Year(), now.Month(), now.Day()-1, 0, 0, 0, 0, time.UTC)
	return slices.DeleteFunc(slices.Clone(concerts), func(c youtube.Concert) bool { return !c.Day.IsZero() && c.Day.Before(from) })
}

// concertDay writes the day of a concert, with its year when it isn't
// now's, or as YouTube words it where that names none.
func concertDay(c youtube.Concert, now time.Time) string {
	switch {
	case c.Day.IsZero():
		return c.When
	case c.Day.Year() == now.Year():
		return dateIn(c.Day, "MMMEd")
	}
	return dateIn(c.Day, "yMMMEd")
}
