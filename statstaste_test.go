package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/taste"
	"github.com/fzn0x/mixmusic/locales"
)

// tasteShell is a test shell on statsNow whose history is plays, the
// latest first.
func tasteShell(t *testing.T, plays []library.Play) *shell {
	t.Helper()
	was := recapClock
	recapClock = func() time.Time { return statsNow }
	t.Cleanup(func() { recapClock = was })
	return newTestShellOf(t, func(o *app.Options) {
		data, err := json.Marshal(library.Data{History: plays})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(o.DataDir, "library.json"), data, 0o644); err != nil {
			t.Fatal(err)
		}
	})
}

// tasteTrack is a made-up track credited to artists, each with an ID.
func tasteTrack(id string, artists ...string) media.Track {
	t := media.Track{ID: "yt:" + id, Source: media.SourceYouTube, Title: "Song " + id, DurationMs: 4 * 60000}
	for _, a := range artists {
		t.Artists = append(t.Artists, media.Ref{ID: "UC" + a, Name: a})
	}
	return t
}

// tastePlays are the plays of the taste map's tests, the latest first:
// Alpha and Beta credited on one track, played three times; Gamma and
// then Delta in one sitting; and the untagged file of an unknown artist,
// played most.
func tastePlays() []library.Play {
	at := func(d, h, m int) time.Time { return time.Date(2026, 3, d, h, m, 0, 0, time.Local) }
	ab, g, d := tasteTrack("ab", "Alpha", "Beta"), tasteTrack("g", "Gamma"), tasteTrack("d", "Delta")
	file := media.Track{ID: "file:1", Source: media.SourceFile, Title: "Memo", Artists: []media.Ref{{Name: "Unknown artist"}}, DurationMs: 60000}
	return []library.Play{
		{Track: d, PlayedAt: at(17, 12, 5)},
		{Track: g, PlayedAt: at(17, 12, 0)},
		{Track: ab, PlayedAt: at(17, 10, 0)},
		{Track: file, PlayedAt: at(16, 20, 0)},
		{Track: file, PlayedAt: at(16, 19, 0)},
		{Track: file, PlayedAt: at(16, 18, 0)},
		{Track: file, PlayedAt: at(16, 17, 0)},
		{Track: g, PlayedAt: at(16, 12, 0)},
		{Track: ab, PlayedAt: at(16, 10, 0)},
		{Track: ab, PlayedAt: at(15, 10, 0)},
	}
}

// showTaste shows the stats of all time, which the plays of tastePlays
// fill whatever day it is.
func showTaste(s *shell, tt *ui.Tester) {
	s.statsPicked().Set(2)
	show(s, tt, "/stats")
}

// tasteMap waits for the map of the stats the shell shows, and returns it.
func tasteMap(t *testing.T, s *shell, tt *ui.Tester) *taste.Map {
	t.Helper()
	until(t, s, tt, "the taste map", func() bool { return s.taste.m != nil })
	tt.Advance(2 * time.Second)
	return s.taste.m
}

// TestTasteMap draws the artists played as stars, none for an untagged
// file, joins those credited together or played in one sitting, names the
// constellations, and keeps its lists apart from the top artists'.
func TestTasteMap(t *testing.T) {
	s := tasteShell(t, tastePlays())
	tt := testerOf(t, s, 1280, 2800)
	showTaste(s, tt)
	m := tasteMap(t, s, tt)
	if !tt.HasText(locales.StatsTasteTitle()) {
		t.Fatalf("no taste map section: %q", tt.Texts())
	}
	if len(m.Stars) != 4 {
		t.Fatalf("stars = %+v, want Alpha, Beta, Gamma and Delta", m.Stars)
	}
	if _, ok := tt.Find(locales.StatsTasteLabel(4)); !ok {
		t.Errorf("the map isn't named %q: %q", locales.StatsTasteLabel(4), tt.Texts())
	}
	for _, want := range []string{locales.StatsTasteGroup("Alpha"), locales.StatsTasteGroup("Gamma"), locales.StatsTasteConstellations()} {
		if !tt.HasText(want) {
			t.Errorf("no %q: %q", want, tt.Texts())
		}
	}
	if len(m.Groups) != 2 || len(m.Groups[0].Members) != 2 || len(m.Links) != 2 {
		t.Errorf("groups %+v, links %+v", m.Groups, m.Links)
	}
	click(t, s, tt, "show as a list")
	tt.Advance(time.Second)
	for _, want := range []string{locales.StatsArtistPlays("Alpha", 3), locales.StatsArtistPlays("Delta", 1)} {
		if !tt.HasText(want) {
			t.Errorf("the list lacks %q: %q", want, tt.Texts())
		}
	}
	for _, st := range m.Stars {
		if st.Artist.Name == "Unknown artist" {
			t.Errorf("the untagged file's artist is a star: %+v", st)
		}
	}
}

// TestTasteMapTip tells an artist's plays, minutes and links as the
// pointer comes on its star, and opens its page on a click.
func TestTasteMapTip(t *testing.T) {
	s := tasteShell(t, tastePlays())
	tt := testerOf(t, s, 1280, 2800)
	showTaste(s, tt)
	m := tasteMap(t, s, tt)
	plot, ok := tt.Find(locales.StatsTasteLabel(4))
	if !ok {
		t.Fatalf("no map: %q", tt.Texts())
	}
	star := m.Stars[0]
	x, y := plot.X+star.X/taste.FieldW*plot.W, plot.Y+star.Y/taste.FieldH*plot.H
	tt.MoveTo(pt(x, y))
	tt.Frame()
	line, linked := tasteTip(m, 0)
	if star.Artist.Name != "Alpha" && star.Artist.Name != "Beta" {
		t.Fatalf("the most played star is %q", star.Artist.Name)
	}
	if !tt.HasText(line) || !tt.HasText(linked) || linked == "" {
		t.Fatalf("the pointer on %s doesn't tell %q and %q: %q", star.Artist.Name, line, linked, tt.Texts())
	}
	tt.MoveTo(pt(plot.X+1, plot.Y+1))
	tt.MoveTo(pt(plot.X+2, plot.Y+2))
	tt.Frame()
	if tt.HasText(line) {
		t.Error("the tip stays as the pointer leaves the star")
	}
	tt.ClickAt(pt(x, y))
	drain(s)
	tt.Frame()
	if got := s.router.Path(); got != artistPath(star.Artist.ID) {
		t.Errorf("a click opened %q, want the artist's page", got)
	}
}

// TestTasteMapKeys goes by the arrow keys to the nearest star each way,
// tells it, and clears the focus on Escape.
func TestTasteMapKeys(t *testing.T) {
	s := tasteShell(t, tastePlays())
	tt := testerOf(t, s, 1280, 2800)
	showTaste(s, tt)
	m := tasteMap(t, s, tt)
	plot, _ := tt.Find(locales.StatsTasteLabel(4))
	tt.ClickAt(pt(plot.X+2, plot.Y+2))
	drain(s)
	tt.Frame()
	if s.taste.focus.Peek() != 1 {
		t.Fatalf("the focus is on star %d, want the most played", s.taste.focus.Peek()-1)
	}
	for _, dir := range []struct {
		key    ui.Key
		dx, dy float32
	}{{ui.KeyRight, 1, 0}, {ui.KeyLeft, -1, 0}, {ui.KeyDown, 0, 1}, {ui.KeyUp, 0, -1}} {
		from := s.taste.focus.Peek() - 1
		want := m.Near(from, dir.dx, dir.dy)
		tt.Key(0, dir.key)
		if want < 0 {
			want = from
		}
		if got := s.taste.focus.Peek() - 1; got != want {
			t.Errorf("%v from star %d went to %d, want %d", dir.key, from, got, want)
		}
		line, _ := tasteTip(m, want)
		if !tt.HasText(line) {
			t.Errorf("no tip %q after %v: %q", line, dir.key, tt.Texts())
		}
	}
	if len(tt.Announcements()) == 0 {
		t.Error("the keys told nothing")
	}
	tt.Key(0, ui.KeyEscape)
	if s.taste.focus.Peek() != 0 {
		t.Errorf("Escape left the focus on star %d", s.taste.focus.Peek()-1)
	}
}

// TestTasteConstellations lights a group as the pointer comes on its row,
// focuses it on a click, and clears it on a second click or on empty
// space.
func TestTasteConstellations(t *testing.T) {
	s := tasteShell(t, tastePlays())
	tt := testerOf(t, s, 1280, 2800)
	showTaste(s, tt)
	tasteMap(t, s, tt)
	row, ok := tt.Find(locales.StatsTasteGroup("Gamma"))
	if !ok {
		t.Fatalf("no row for Gamma's group: %q", tt.Texts())
	}
	tt.MoveTo(pt(row.X+row.W/2, row.Y+row.H/2))
	tt.Frame()
	if s.taste.hover.Peek() != 2 {
		t.Errorf("the pointer on the second row lights group %d, want 2", s.taste.hover)
	}
	before := toggledOn(tt)
	click(t, s, tt, locales.StatsTasteGroup("Gamma"))
	if s.taste.group.Peek() != 2 {
		t.Fatalf("a click focuses group %d, want 2", s.taste.group)
	}
	if got := toggledOn(tt) - before; got != 1 {
		t.Errorf("%d groups read as on, want the one clicked", got)
	}
	click(t, s, tt, locales.StatsTasteGroup("Gamma"))
	if s.taste.group.Peek() != 0 {
		t.Errorf("a second click leaves group %d focused", s.taste.group)
	}
	if got := toggledOn(tt) - before; got != 0 {
		t.Errorf("%d groups read as on after a second click", got)
	}
	click(t, s, tt, locales.StatsTasteGroup("Alpha"))
	plot, _ := tt.Find(locales.StatsTasteLabel(4))
	tt.ClickAt(pt(plot.X+2, plot.Y+2))
	drain(s)
	tt.Frame()
	if s.taste.group.Peek() != 0 {
		t.Errorf("a click on empty space leaves group %d focused", s.taste.group)
	}
}

// TestTasteMapFewArtists asks for a few more plays under three artists.
func TestTasteMapFewArtists(t *testing.T) {
	plays := tastePlays()
	s := tasteShell(t, []library.Play{plays[0], plays[1], plays[4]})
	tt := testerOf(t, s, 1280, 2800)
	showTaste(s, tt)
	tasteMap(t, s, tt)
	if !tt.HasText(locales.StatsTasteFew()) {
		t.Errorf("no ask for more plays: %q", tt.Texts())
	}
	if _, ok := tt.Find(locales.StatsTasteLabel(2)); ok {
		t.Error("a map of two artists is drawn")
	}
}

// TestTasteMapStill shows the map at once while the system asks for less
// motion, and reveals it over a second or so otherwise, which asks for
// frames while it goes.
func TestTasteMapStill(t *testing.T) {
	for _, still := range []bool{true, false} {
		s := tasteShell(t, tastePlays())
		tt := testerOf(t, s, 1280, 2800)
		tt.SetPreferences(ui.Preferences{ReduceMotion: still})
		showTaste(s, tt)
		until(t, s, tt, "the taste map", func() bool { return s.taste.m != nil })
		if got := !s.taste.since.IsZero(); got == still {
			t.Errorf("still %v: the reveal started is %v", still, got)
		}
		if !still && !tt.FrameRequested() {
			t.Error("the reveal asks for no frames")
		}
		tt.Advance(2 * time.Second)
		if !still && tt.FrameRequested() {
			t.Error("the reveal goes on past two seconds")
		}
	}
}

// TestTasteMapOfYear shows the map of Your year after its lists.
func TestTasteMapOfYear(t *testing.T) {
	var plays []library.Play
	for _, p := range tastePlays() {
		p.PlayedAt = p.PlayedAt.AddDate(-1, 0, 0)
		plays = append(plays, p)
	}
	s := tasteShell(t, plays)
	tt := testerOf(t, s, 1280, 3200)
	show(s, tt, "/stats")
	s.statsPicked().Set(len(statsRanges))
	tt.Frame()
	tasteMap(t, s, tt)
	if _, ok := tt.Find(locales.StatsTasteLabel(4)); !ok {
		t.Fatalf("no map in Your year: %q", tt.Texts())
	}
	texts := strings.ToLower(strings.Join(tt.Texts(), "|"))
	lists, taste := strings.Index(texts, strings.ToLower(locales.RecapTopAlbums())), strings.Index(texts, strings.ToLower(locales.StatsTasteTitle()))
	if lists < 0 || taste < lists {
		t.Errorf("the map doesn't come after the top lists: %q", texts)
	}
}

// TestTasteMapBuildsOnce builds the map of a span once, however many
// frames draw it, and again when the plays change.
func TestTasteMapBuildsOnce(t *testing.T) {
	s := tasteShell(t, tastePlays())
	tt := testerOf(t, s, 1280, 2800)
	showTaste(s, tt)
	first := tasteMap(t, s, tt)
	for range 5 {
		tt.Frame()
	}
	if s.taste.m != first {
		t.Error("a later frame built the map again")
	}
	if err := s.svc.Collection.RecordPlay(tasteTrack("e", "Epsilon")); err != nil {
		t.Fatal(err)
	}
	until(t, s, tt, "the map of the new plays", func() bool { return s.taste.m != nil && s.taste.m != first })
	if got := fmt.Sprint(len(s.taste.m.Stars)); got == "4" && len(s.taste.m.Stars) != 5 {
		t.Errorf("the map has %s stars after a new artist's play", got)
	}
}
