package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// testStations are stations as Radio Browser lists them, which the tests
// give the Radio page, as its search is the network's.
var testStations = []media.Station{
	{ID: media.StationID("960e57c5-0601-11e8-ae97-52543be04c81"), Name: "Jazz FM", URL: "http://jazz.example/live", Country: "France", Codec: "MP3", Bitrate: 128, Tags: []string{"jazz", "lounge"}},
	{ID: media.StationID("11111111-2222-3333-4444-555555555555"), Name: "Radio Nord", URL: "http://nord.example/live", Country: "Norway", Codec: "AAC+", Bitrate: 64},
}

// radioShell is a window whose Radio page lists testStations as its first
// results, before any search.
func radioShell(t *testing.T) *shell {
	t.Helper()
	s := newTestShell(t)
	s.loads["radio:"] = &loaded[[]media.Station]{done: true, value: testStations}
	return s
}

func TestRadioPageListsStationsAndFacts(t *testing.T) {
	s := radioShell(t)
	tt := testerOf(t, s, 1280, 1400)
	show(s, tt, radioPagePath)
	for _, want := range []string{"Radio", "Popular stations", "Jazz FM", "Radio Nord", "France · MP3 128 kbit/s", "Scrobble radio", "Search stations"} {
		if !showsText(tt.Texts(), want) {
			t.Errorf("the Radio page lacks %q: %q", want, tt.Texts())
		}
	}
	if s.set.ScrobbleRadio {
		t.Error("Scrobble radio is on at first")
	}
}

func TestRadioPageOnAPhone(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s := radioShell(t)
	tt := testerOf(t, s, 390, 1400)
	show(s, tt, radioPagePath)
	if !showsText(tt.Texts(), "Jazz FM") || !showsText(tt.Texts(), "Scrobble radio") {
		t.Errorf("the Radio page on a phone: %q", tt.Texts())
	}
}

func TestSavedStationsShowInLibraryAndTheSidebar(t *testing.T) {
	s := radioShell(t)
	st := testStations[0]
	tt := testerOf(t, s, 1280, 1400)
	show(s, tt, "/library/radio")
	if !showsText(tt.Texts(), locales.RadioNothingSaved()) {
		t.Errorf("Library › Radio with none saved: %q", tt.Texts())
	}
	s.saveStation(st, true)
	if err := s.svc.Collection.SetPinned(library.Mark{ID: st.ID, Kind: library.MarkStation, Title: st.Name}, true); err != nil {
		t.Fatal(err)
	}
	show(s, tt, "/library/radio")
	if !showsText(tt.Texts(), "Jazz FM") {
		t.Errorf("Library › Radio: %q", tt.Texts())
	}
	// The sidebar lists the pin, and it opens the station's page.
	var found bool
	for _, e := range s.sideEntries() {
		if e.key == sidePin+st.ID {
			found = true
			if e.to != stationPath(st.ID) || e.title != "Jazz FM" {
				t.Errorf("pin = %+v", e)
			}
		}
	}
	if !found {
		t.Error("the sidebar lacks the pinned station")
	}
	// Unsaving takes the pin with it.
	s.saveStation(st, false)
	if s.pinned(st.ID) || len(s.svc.Radio.Stations()) != 0 {
		t.Error("an unsaved station stays saved or pinned")
	}
}

func TestStationPage(t *testing.T) {
	s := radioShell(t)
	st := testStations[1]
	s.svc.Radio.Known(st)
	s.saveStation(st, true)
	tt := testerOf(t, s, 1280, 1000)
	show(s, tt, stationPath(st.ID))
	for _, want := range []string{"Radio Nord", "Norway · AAC+ 64 kbit/s", "Remove from Library"} {
		if !showsText(tt.Texts(), want) {
			t.Errorf("the station's page lacks %q: %q", want, tt.Texts())
		}
	}
}

func TestRadioCommands(t *testing.T) {
	s := radioShell(t)
	var ids []string
	for _, c := range s.commands() {
		ids = append(ids, c.id)
	}
	for _, want := range []string{"go.radio", "radio.openAddress"} {
		if !slices.Contains(ids, want) {
			t.Errorf("no command %s", want)
		}
	}
	tt := testerOf(t, s, 1280, 1000)
	show(s, tt, "/")
	s.openAddressPage()
	drain(s)
	if s.router.Path() != radioPagePath {
		t.Errorf("Open a stream address… opened %s", s.router.Path())
	}
}

func TestOpenStreamAddressRefusesWhatIsNoAddress(t *testing.T) {
	s := radioShell(t)
	before := len(s.notes)
	s.openStreamAddress("not an address")
	if len(s.notes) != before+1 || !strings.Contains(s.notes[len(s.notes)-1].Message, "http") {
		t.Errorf("notes = %+v", s.notes)
	}
}

// TestPseudoLocaleRadio shows the Radio page, a station's page and
// Library › Radio in en-XA: every text of them is the catalogs'.
func TestPseudoLocaleRadio(t *testing.T) {
	usePseudoLocale(t)
	for _, path := range []string{radioPagePath, stationPath(testStations[0].ID), "/library/radio"} {
		s := radioShell(t)
		s.svc.Radio.Known(testStations[0])
		s.saveStation(testStations[0], path != "/library/radio")
		tt := testerOf(t, s, 1280, 1400)
		tt.SetLocale("en-XA")
		show(s, tt, path)
		checkPseudo(t, "radio "+path, tt.Texts(), "Jazz FM", "Radio Nord", "France", "Norway", "MP3", "AAC+", "kbit/s", "jazz", "lounge")
	}
}

// TestRadioIsOnThePhonesMorePage has the More page of a phone, a tablet
// and a TV list Radio, which opens its page: the command palette is not
// the only way there, and Library › Radio shows only once a station is
// saved (#924).
func TestRadioIsOnThePhonesMorePage(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s := radioShell(t)
	tt := testerOf(t, s, 390, 844)
	show(s, tt, morePath)
	if !showsText(tt.Texts(), locales.RadioTitle()) {
		t.Fatalf("the More page lacks Radio: %q", tt.Texts())
	}
	if err := tt.Click(s.lk.words(locales.RadioTitle())); err != nil {
		t.Fatal(err)
	}
	drain(s)
	if s.router.Path() != radioPagePath {
		t.Fatalf("Radio opened %s", s.router.Path())
	}
	settle(tt)
	if !showsText(tt.Texts(), "Scrobble radio") {
		t.Errorf("the switch of Scrobble radio is not on the page: %q", tt.Texts())
	}
}

// TestAStationNotSavedOpensItsPage has the page of a station the user
// found and didn't save show it, with Save to Library, from the Radio
// page's tile and after Remove from Library.
func TestAStationNotSavedOpensItsPage(t *testing.T) {
	s := radioShell(t)
	st := testStations[1]
	tt := testerOf(t, s, 1280, 1000)
	show(s, tt, radioPagePath)
	if err := tt.Click(st.Name); err != nil {
		t.Fatal(err)
	}
	drain(s)
	if s.router.Path() != stationPath(st.ID) {
		t.Fatalf("the tile opened %s", s.router.Path())
	}
	settle(tt)
	for _, want := range []string{"Radio Nord", "Save to Library"} {
		if !showsText(tt.Texts(), want) {
			t.Errorf("the page of a station not saved lacks %q: %q", want, tt.Texts())
		}
	}
	s.saveStation(st, true)
	s.saveStation(st, false)
	show(s, tt, stationPath(st.ID))
	if !showsText(tt.Texts(), "Save to Library") {
		t.Errorf("after Remove from Library: %q", tt.Texts())
	}
}

// TestAStationHasNoLikeButtons has the player bar offer a song its Like
// and Dislike buttons and a station neither (#924).
func TestAStationHasNoLikeButtons(t *testing.T) {
	s := radioShell(t)
	tt := testerOf(t, s, 1280, 800)
	play := func(tr media.Track) {
		s.p.PlayTracks([]media.Track{tr}, 0)
		s.settle(t, func(st player.State) bool {
			cur, ok := st.Current()
			return ok && cur.Track.ID == tr.ID && st.Playing && !st.Loading
		})
		s.setPlay(s.p.State())
		show(s, tt, "/")
		settle(tt)
	}
	play(testTracks[0])
	if _, ok := tt.AccessByRole(ui.RoleToggleButton, locales.PlayerLike()); !ok {
		t.Fatalf("a song has no Like button: %q", tt.Texts())
	}
	play(testStations[0].Track())
	if _, ok := tt.AccessByRole(ui.RoleToggleButton, locales.PlayerLike()); ok {
		t.Error("a station has a Like button")
	}
	if _, ok := tt.AccessByRole(ui.RoleToggleButton, locales.PlayerDislike()); ok {
		t.Error("a station has a Dislike button")
	}
}

// TestLyricsOfAStationAreKeptBySong has the window keep the lyrics of each
// song a station says is on air apart (#924).
func TestLyricsOfAStationAreKeptBySong(t *testing.T) {
	st := testStations[0]
	a, b := st.OnAir("Miles Davis - So What"), st.OnAir("John Coltrane - Naima")
	if lyricsKey(a) == lyricsKey(b) || lyricsKey(a) == lyricsKey(st.Track()) {
		t.Errorf("keys %q %q %q", lyricsKey(a), lyricsKey(b), lyricsKey(st.Track()))
	}
	if got := lyricsKey(testTracks[0]); got != "lyrics:"+testTracks[0].ID {
		t.Errorf("a song's key is %q", got)
	}
}

// TestDislikingWhatPlaysLeavesAStation has the commands that like and
// dislike what plays do nothing while a station does: it stays current,
// with no toast, as the settings skip disliked songs (#924).
func TestDislikingWhatPlaysLeavesAStation(t *testing.T) {
	s := radioShell(t)
	station := testStations[0].Track()
	s.p.PlayTracks([]media.Track{station}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
	s.setPlay(s.p.State())
	toasts := len(s.actionToasts)
	for _, id := range []string{"player.dislike", "player.like"} {
		for _, cmd := range s.commands() {
			if cmd.id == id {
				cmd.run()
			}
		}
	}
	drain(s)
	time.Sleep(50 * time.Millisecond)
	cur, ok := s.p.State().Current()
	if !ok || cur.Track.ID != station.ID || !s.p.State().Playing {
		t.Errorf("the station stopped: %+v", s.p.State())
	}
	if len(s.actionToasts) != toasts || s.a.IsDisliked(station.ID) || s.a.IsLiked(station.ID) {
		t.Errorf("a toast or a rating: %d toasts", len(s.actionToasts)-toasts)
	}
}

// TestTranslationsOfAStationAreKeptBySong has the translation, romaji and
// romanization of the lyrics of a station's songs kept apart, so that a
// song's does not show for the next when both have as many lines (#924).
func TestTranslationsOfAStationAreKeptBySong(t *testing.T) {
	st := testStations[0]
	a, b := st.OnAir("Miles Davis - So What"), st.OnAir("John Coltrane - Naima")
	for name, key := range map[string]func(media.Track) string{
		"translation": func(t media.Track) string { return translationKey(t, "fr") },
		"romaji":      romajiKey,
		"romanized":   func(t media.Track) string { return romanizedKey(t, "ru") },
	} {
		if key(a) == key(b) {
			t.Errorf("the %s of two songs of one station share %q", name, key(a))
		}
	}
	if translationKey(testTracks[0], "fr") != "lyrics-translation:"+testTracks[0].ID+":fr" {
		t.Error("a song's translation key changed")
	}
}

// TestRadioIsReachedOnEachDevice tells where Radio lives: a computer's rail
// keeps its entries and has Radio in Library › Mixes, a tablet's or a TV's
// rail lists it, and so does a phone's More page (#924).
func TestRadioIsReachedOnEachDevice(t *testing.T) {
	ids := func(s *shell) (out []string) {
		for _, n := range s.navShown() {
			out = append(out, n.id)
		}
		return out
	}
	s := radioShell(t)
	if slices.Contains(ids(s), "radio") {
		t.Errorf("a computer's rail has Radio: %v", ids(s))
	}
	tt := testerOf(t, s, 1280, 1000)
	show(s, tt, "/library/mixes")
	if err := tt.Click(s.lk.words(locales.RadioTitle())); err != nil {
		t.Fatalf("no Radio tile among the mixes: %v", err)
	}
	drain(s)
	if s.router.Path() != radioPagePath {
		t.Errorf("the tile opened %s", s.router.Path())
	}

	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	tv := radioShell(t)
	if !slices.Contains(ids(tv), "radio") {
		t.Errorf("a tablet's or a TV's rail lacks Radio: %v", ids(tv))
	}
	found := false
	for _, n := range tv.morePages() {
		found = found || n.id == "radio"
	}
	if !found {
		t.Error("the More page lacks Radio")
	}
}
