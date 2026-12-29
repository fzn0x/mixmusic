package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/youtube"
	"github.com/fzn0x/mixmusic/locales"
)

// creditsTrack is a track whose artist has a page, and creditsPage what its
// video's page tells of it.
var (
	creditsTrack = media.Track{ID: "yt:vid1", Source: media.SourceYouTube, Title: "Paper Boats",
		Artists: []media.Ref{{ID: "yt:UCada", Name: "Ada"}, {Name: "Bo"}}}
	creditsPage = youtube.VideoPage{VideoID: "vid1", Likes: 12,
		Credits: youtube.SongCredits{Label: "Low Water Records", Released: time.Date(2024, 3, 9, 0, 0, 0, 0, time.UTC),
			Producers: []string{"Cy", "Di"}, Writers: []string{"Ed"},
			Others: []youtube.SongCredit{{Role: "Mixing Engineer", Names: []string{"Flo", "Gus"}}, {Role: "Guitar", Names: []string{"Hal"}}}},
		Concerts: concertsOf("Halifax", "Leeds", "Porto", "Lyon", "Turin", "Basel")}
)

// concertsOf are concerts in cities, on days in a row.
func concertsOf(cities ...string) []youtube.Concert {
	out := make([]youtube.Concert, len(cities))
	for i, c := range cities {
		out[i] = youtube.Concert{Day: time.Date(2051, 5, 1+i, 0, 0, 0, 0, time.UTC), Place: c, Venue: "Hall " + count(i+1),
			Tickets: []youtube.Tickets{{Seller: "Seller " + count(i), URL: "https://tickets.example/" + c}, {Seller: "Other " + count(i), URL: "https://other.example/" + c}}}
	}
	return out
}

// creditsShell shows the Track info of creditsTrack, in a window w wide.
func creditsShell(t *testing.T, w int, page youtube.VideoPage) (*shell, *ui.Tester, *fakeComments) {
	t.Helper()
	f := withComments(t, &fakeComments{pages: map[string]youtube.VideoPage{"vid1": page}})
	withTrackInfo(t, app.TrackInfo{Plays: app.PlaysEngine})
	s := newTestShell(t)
	tt := testerOf(t, s, w, 900)
	s.showTrackInfo(creditsTrack)
	until(t, s, tt, "the likes", func() bool { return tt.HasText(numeral(int(page.Likes))) })
	return s, tt, f
}

// TestTrackInfoCredits shows who made a song in its Track info, from the
// page its likes come from, asked for once.
func TestTrackInfoCredits(t *testing.T) {
	_, tt, f := creditsShell(t, 1280, creditsPage)
	if !hasAll(t, tt, "credits", locales.TrackInfoTagArtist(), "Ada", locales.IdentifyReleased(), "Mar 9, 2024", locales.IdentifyLabel(), "Low Water Records",
		locales.TrackInfoProducedBy(), "Cy, Di", locales.TrackInfoWrittenBy(), "Ed", locales.TrackInfoAlsoCredited(), "Mixing Engineer: Flo, Gus\nGuitar: Hal") {
		t.Errorf("the dialog shows %q", tt.Texts())
	}
	if got := f.asks(); !slices.Equal(got, []string{"page:vid1"}) {
		t.Errorf("asked %q, want the page once", got)
	}
	if got := headingsOf(tt, 3); !slices.Contains(got, "credits") || !slices.Contains(got, "upcoming concerts") {
		t.Errorf("the headings are %q", got)
	}
	accessible(t, "Track info with credits", tt)
}

// TestTrackInfoArtistPage closes Track info for the page of the artist.
func TestTrackInfoArtistPage(t *testing.T) {
	s, tt, _ := creditsShell(t, 1280, creditsPage)
	click(t, s, tt, "Ada")
	if got := s.router.Location(); got != artistPath("yt:UCada") || s.trackInfoSubject().Peek() != "" {
		t.Errorf("at %q, with the Track info of %q", got, s.trackInfoSubject().Peek())
	}
}

// TestTrackInfoConcerts lists the artist's concerts, the first four until
// show all, with links to who sells their tickets.
func TestTrackInfoConcerts(t *testing.T) {
	s, tt, _ := creditsShell(t, 1280, creditsPage)
	if !hasAll(t, tt, "upcoming concerts", "Mon, May 1, 2051", "Halifax · Hall 1", "Lyon · Hall 4", locales.TrackInfoConcertsNote()) || tt.HasText("Turin · Hall 5") {
		t.Fatalf("the dialog shows %q", tt.Texts())
	}
	all := locales.ShelfShowAllLabel("upcoming concerts")
	click(t, s, tt, all)
	until(t, s, tt, "every concert", func() bool { return tt.HasText("Basel · Hall 6") })
	click(t, s, tt, locales.CommentsShowLess())
	until(t, s, tt, "the first concerts", func() bool { return !tt.HasText("Turin · Hall 5") })
	var opened []string
	was := openWebPage
	openWebPage = func(_ *shell, u string) { opened = append(opened, u) }
	t.Cleanup(func() { openWebPage = was })
	click(t, s, tt, locales.TrackInfoTicketsFrom("Other 1"))
	if !slices.Equal(opened, []string{"https://other.example/Leeds"}) {
		t.Errorf("opened %q", opened)
	}
}

// TestTrackInfoConcertsKeepTheFocus has the link that shows all the
// concerts keep the focus as Enter presses it, though it moves.
func TestTrackInfoConcertsKeepTheFocus(t *testing.T) {
	_, tt, _ := creditsShell(t, 1280, creditsPage)
	all, less := locales.ShelfShowAllLabel("upcoming concerts"), locales.CommentsShowLess()
	focusOn(t, tt, all)
	for _, want := range []string{less, all, less} {
		tt.Key(0, ui.KeyEnter)
		settle(tt)
		if got := focusedName(tt); got != want {
			t.Fatalf("Enter leaves the focus on %q, want %q", got, want)
		}
	}
}

// TestTrackInfoFiveConcerts shows five concerts, as the fifth takes the room
// of the link to it.
func TestTrackInfoFiveConcerts(t *testing.T) {
	page := creditsPage
	page.Concerts = page.Concerts[:concertsShown+1]
	_, tt, _ := creditsShell(t, 1280, page)
	if _, ok := tt.AccessNamed(locales.ShelfShowAllLabel("upcoming concerts")); ok || !tt.HasText("Turin · Hall 5") {
		t.Errorf("five concerts show %q", tt.Texts())
	}
}

// TestConcertsToCome leaves out the concerts that were, as the page they
// came with is kept, but not yesterday's, nor one of a day not known.
func TestConcertsToCome(t *testing.T) {
	page := creditsPage
	page.Concerts = concertsOf("Halifax", "Leeds", "Porto", "Lyon")
	page.Concerts[3].Day = time.Time{}
	var got []string
	for _, c := range concertsToCome(page.Concerts, time.Date(2051, 5, 3, 23, 0, 0, 0, time.FixedZone("", -11*3600))) {
		got = append(got, c.Place)
	}
	if !slices.Equal(got, []string{"Leeds", "Porto", "Lyon"}) {
		t.Errorf("on May 3 come %q", got)
	}
	page.Concerts = page.Concerts[:2]
	page.Concerts[0].Day = time.Now().AddDate(0, 0, -5)
	if _, tt, _ := creditsShell(t, 1280, page); tt.HasText("Halifax · Hall 1") || !tt.HasText("Leeds · Hall 2") {
		t.Errorf("a concert five days ago shows: %q", tt.Texts())
	}
	page.Concerts = page.Concerts[:1]
	if _, tt, _ := creditsShell(t, 1280, page); tt.HasText("upcoming concerts") {
		t.Errorf("no concert to come shows %q", tt.Texts())
	}
}

// TestTrackInfoArtistLeavesTheStage shows the artist's page from Track info
// opened over the full-screen lyrics, which close.
func TestTrackInfoArtistLeavesTheStage(t *testing.T) {
	withComments(t, &fakeComments{pages: map[string]youtube.VideoPage{"vid1": creditsPage}})
	withTrackInfo(t, app.TrackInfo{Plays: app.PlaysEngine})
	s, tt := qualityWindow(t, testTracks[0], youTubeOpus, 1280, 1000)
	s.toggleStage()
	drain(s)
	tt.Advance(time.Second)
	if !s.stageOpen().Peek() {
		t.Fatal("no full-screen lyrics")
	}
	s.showTrackInfo(creditsTrack)
	until(t, s, tt, "the artist", func() bool { return tt.HasText("Low Water Records") })
	click(t, s, tt, "Ada")
	tt.Advance(time.Second)
	if s.stageOpen().Peek() || s.router.Location() != artistPath("yt:UCada") {
		t.Errorf("the link leaves the full-screen lyrics open: %v, at %q", s.stageOpen().Peek(), s.router.Location())
	}
}

// TestTrackInfoArtistLeavesTheNowSheet does over a phone's now playing
// sheet, with the artist's page under it already.
func TestTrackInfoArtistLeavesTheNowSheet(t *testing.T) {
	withComments(t, &fakeComments{pages: map[string]youtube.VideoPage{"vid1": creditsPage}})
	withTrackInfo(t, app.TrackInfo{Plays: app.PlaysEngine})
	s, tt := sheetShell(t)
	s.phone.sheetSig().Set(false)
	s.navigate(artistPath("yt:UCada"))
	settle(tt)
	s.openNowSheet()
	settle(tt)
	s.showTrackInfo(creditsTrack)
	until(t, s, tt, "the artist", func() bool { return tt.HasText("Low Water Records") })
	click(t, s, tt, "Ada")
	settle(tt)
	if s.phone.sheetSig().Peek() || s.router.Location() != artistPath("yt:UCada") {
		t.Errorf("the link leaves the now playing sheet open: %v, at %q", s.phone.sheetSig().Peek(), s.router.Location())
	}
}

// TestTrackInfoWithoutCredits leaves the sections out where nothing is
// told: a video of no credits or concerts keeps its artist's link, a file
// of an artist with no page has none, and a page that fails takes nothing
// else along.
func TestTrackInfoWithoutCredits(t *testing.T) {
	s, tt, f := creditsShell(t, 1280, youtube.VideoPage{VideoID: "vid1", Likes: 12})
	if !hasAll(t, tt, "credits", "Ada") || tt.HasText(locales.IdentifyLabel()) || tt.HasText("upcoming concerts") {
		t.Errorf("a video that tells none shows %q", tt.Texts())
	}
	click(t, s, tt, "close")
	s.showTrackInfo(media.Track{ID: "file:a", Source: media.SourceFile, Title: "Slow Tide", Artists: []media.Ref{{Name: "The Shore"}}})
	until(t, s, tt, "a file's", func() bool { return tt.HasText("Slow Tide") && tt.HasText(locales.TrackInfoLoudness()) })
	if tt.HasText("credits") {
		t.Errorf("a file shows %q", tt.Texts())
	}
	click(t, s, tt, "close")
	f.mu.Lock()
	f.fail["page:vid2"] = youtube.ErrNotFound
	f.mu.Unlock()
	gone := creditsTrack
	gone.ID = "yt:vid2"
	s.showTrackInfo(gone)
	until(t, s, tt, "the failure", func() bool { return tt.HasText(errorText(youtube.ErrNotFound)) })
	if tt.HasText("upcoming concerts") {
		t.Errorf("a page that failed shows %q", tt.Texts())
	}
}

// TestConcertDayInWords writes a concert's day with its year when it isn't
// now's, and YouTube's words where they name none.
func TestConcertDayInWords(t *testing.T) {
	now := time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC)
	for want, c := range map[string]youtube.Concert{
		"Thu, Dec 31":      {Day: time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC), When: "Dec 31, Thu"},
		"Tue, Apr 6, 2027": {Day: time.Date(2027, 4, 6, 0, 0, 0, 0, time.UTC), When: "Apr 6, Tue"},
		"6 avr., mar.":     {When: "6 avr., mar."},
	} {
		if got := concertDay(c, now); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

// TestTrackInfoCreditsFit keeps the credits and the concerts inside a
// phone 320 wide, also at the largest text.
func TestTrackInfoCreditsFit(t *testing.T) {
	onPhoneFor(t)
	for _, scale := range []float64{1, 2} {
		page := creditsPage
		page.Concerts = slices.Clone(page.Concerts)
		page.Concerts[0].Place = strings.Repeat("Chipping Sodbury, ", 4) + "United Kingdom"
		s, tt, _ := creditsShell(t, 320, page)
		atTextSize(t, s, scale)
		redraw(s)
		settle(tt)
		// Unclipped, as the dialog cuts off what is too wide, and what is
		// scrolled out of its view.
		links := 0
		for _, a := range tt.AccessAll() {
			b := a.UnclippedBounds
			if a.Role == ui.RoleLink {
				links++
			}
			if a.Name != "" && (b.X < 0 || b.X+b.W > 320.5) {
				t.Errorf("at %vx, %q runs from %v to %v", scale, a.Name, b.X, b.X+b.W)
			}
		}
		if links < 1+2*concertsShown {
			t.Errorf("at %vx, only %d links show", scale, links)
		}
		accessible(t, "Track info on a phone", tt)
	}
}

func onPhoneFor(t *testing.T) {
	was := onPhone
	onPhone = true
	t.Cleanup(func() { onPhone = was })
}
