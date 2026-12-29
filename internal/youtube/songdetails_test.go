package youtube

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

// TestSongCredits reads the label, the release date and who made a song
// from the pages of two songs' videos, recorded from YouTube's website
// signed out.
func TestSongCredits(t *testing.T) {
	for _, c := range []struct {
		fixture, video string
		want           SongCredits
	}{
		{"next-credits", "NY-cJsrW6II", SongCredits{
			Label: "Opium/Interscope", Released: day(2026, 7, 3),
			Producers: []string{"4our3va", "Mental"},
			Writers:   []string{"Kenyatta Frazier Jr.", "Kendale Williams", "Numair Alam"},
			Others: []SongCredit{
				{"Engineer", []string{"Ben Lidsky"}}, {"Mixing Engineer", []string{"Ben Lidsky"}},
				{"Mastering Engineer", []string{"Glenn Schick"}}, {"A&R", []string{"Ela Talu", "Nicole Wyskoarko"}},
				{"A&R Administrator", []string{"Marissa Wickliffe"}},
				{"Additional Engineer", []string{"Luan Ho", "Liam Kachele", "Hayden Grant", "Drew Kelly", "Chanyong “CY” Park"}},
			},
		}},
		{"next-concerts", "lYBUbBu4W08", SongCredits{
			Label: "BMG Rights Management (UK) Limited", Released: day(1987, 11, 12),
			Producers: []string{"Mike Stock", "Matt Aitken", "Pete Waterman"},
			Writers:   []string{"Mike Stock", "Matt Aitken", "Pete Waterman"},
			Others: []SongCredit{
				{"Keyboards", []string{"Mike Stock"}}, {"Guitar", []string{"Matt Aitken"}},
				{"Background Vocals", []string{"Dee Lewis", "Shirley Lewis", "Mae McKenna", "Suzanne Rhatigan"}},
				{"Mixer", []string{"Pete Hammond"}}, {"Sound Engineer", []string{"Mark McGuire"}},
			},
		}},
	} {
		page, err := parseVideoPage(fixture(t, c.fixture), c.video)
		if err != nil || !reflect.DeepEqual(page.Credits, c.want) || !page.Credits.Known() {
			t.Errorf("%s: %+v, %v", c.fixture, page.Credits, err)
		}
	}
}

// TestSongCreditsOfOthers tells no credits of a description someone wrote,
// takes no title or album with a colon for one, and reads a song whose
// label gave little.
func TestSongCreditsOfOthers(t *testing.T) {
	made := func(lines ...string) string {
		return madeDescription + "DistroKid\n\n" + strings.Join(lines, "\n\n") + "\n\n" + madeEnd
	}
	for name, c := range map[string]struct {
		text string
		want SongCredits
	}{
		"a video's own words":   {"Producer: Nobody\n\nReleased on: 2020-01-01", SongCredits{}},
		"words after YouTube's": {made("Song · A", "Album", "℗ A") + "\nProducer: Nobody", SongCredits{}},
		"a title with a colon":  {made("Part: Two · A", "Live: 2020", "℗ 2020 A"), SongCredits{Label: "A"}},
		"no label":              {made("Song · A", "Album", "Released on: 2020-05-06", "Composer: B"), SongCredits{Released: day(2020, 5, 6), Writers: []string{"B"}}},
		"a label of a year":     {made("Song · A", "Album", "℗ 1984"), SongCredits{Label: "1984"}},
		"a day that isn't one":  {made("Song · A", "Album", "Released on: 2020-15-40"), SongCredits{}},
		"Windows' lines":        {strings.ReplaceAll(made("Song · A", "Album", "℗ 2020 A", "Producer: B"), "\n", "\r\n"), SongCredits{Label: "A", Producers: []string{"B"}}},
		"nothing":               {"", SongCredits{}},
	} {
		got := parseSongCredits(c.text)
		if !reflect.DeepEqual(got, c.want) || got.Known() != !reflect.DeepEqual(c.want, SongCredits{}) {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
}

// TestConcerts reads the concerts of a song's artist: the nearest, whose
// town the shelf's title tells, and the others, one with several sellers.
func TestConcerts(t *testing.T) {
	contents := fixture(t, "next-concerts").get("contents", "twoColumnWatchNextResults", "results", "results", "contents").list()
	got := parseConcerts(contents, time.Date(2026, 12, 29, 22, 0, 0, 0, time.Local))
	if len(got) != 4 {
		t.Fatalf("%d concerts: %+v", len(got), got)
	}
	for i, want := range []Concert{
		{Day: day(2027, 4, 6), When: "Apr 6, Tue", Place: "Zermatt, Switzerland", Venue: "Obere Matten"},
		{Day: day(2027, 5, 28), When: "May 28, Fri", Place: "Halifax, United Kingdom", Venue: "The Piece Hall"},
		{Day: day(2027, 5, 29), When: "May 29, Sat", Place: "Chipping Sodbury, Bristol, United Kingdom", Venue: "The Ridings"},
		{Day: day(2027, 5, 30), When: "May 30, Sun", Place: "Warrington, United Kingdom", Venue: "Park Manor Weddings"},
	} {
		c := got[i]
		sellers := []string{}
		for _, k := range c.Tickets {
			sellers = append(sellers, k.Seller)
			if !strings.HasPrefix(k.URL, "https://www.bandsintown.com/") {
				t.Errorf("concert %d: %s sells at %q", i, k.Seller, k.URL)
			}
		}
		if i == 0 && !reflect.DeepEqual(sellers, []string{"Bandsintown"}) ||
			i == 1 && !reflect.DeepEqual(sellers, []string{"Ticketmaster", "Gigantic", "See Tickets", "Eventim"}) {
			t.Errorf("concert %d: sold by %q", i, sellers)
		}
		c.Tickets = nil
		if !reflect.DeepEqual(c, want) {
			t.Errorf("concert %d: %+v, want %+v", i, c, want)
		}
	}
	if page, err := parseVideoPage(fixture(t, "next-credits"), "NY-cJsrW6II"); err != nil || len(page.Concerts) != 0 {
		t.Errorf("an artist with no concerts has %+v, %v", page.Concerts, err)
	}
}

// TestSellerOf names the site where YouTube names no seller.
func TestSellerOf(t *testing.T) {
	for _, c := range [][3]string{
		{"Gigantic", "https://www.bandsintown.com/t/1", "Gigantic"},
		{" ", "https://www.bandsintown.com/t/1", "bandsintown.com"},
		{"", "https://tickets.example/a", "tickets.example"},
	} {
		if got := sellerOf(c[0], c[1]); got != c[2] {
			t.Errorf("%q at %s: %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

// TestConcertDay finds the year of a concert's day, by its weekday.
func TestConcertDay(t *testing.T) {
	now := time.Date(2026, 12, 31, 23, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		date, weekday string
		want          time.Time
	}{
		{"Dec 31", "Thu", day(2026, 12, 31)},
		{"Dec 30", "Wed", day(2026, 12, 30)}, // still that day somewhere
		{"Jan 1", "Fri", day(2027, 1, 1)},
		{"Jan 1", "Sat", day(2028, 1, 1)},
		{"Feb 29", "Tue", day(2028, 2, 29)},
		{"Jan 1", "Mon", time.Time{}}, // of no year near
		{"1 janv.", "ven.", time.Time{}},
		{"", "", time.Time{}},
	} {
		if got := concertDay(c.date, c.weekday, now); !got.Equal(c.want) {
			t.Errorf("%s, a %s: %v, want %v", c.date, c.weekday, got, c.want)
		}
	}
}
