package main

import (
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// pickedHome is a shell whose library has Recently played and Your mixes,
// and whose Picked for you came with a song, before Home shows.
func pickedHome(t *testing.T) *shell {
	t.Helper()
	s := newTestShell(t)
	col := s.svc.Collection
	if _, err := col.CreatePlaylist("Night drive", "", testTracks[2:4]); err != nil {
		t.Fatal(err)
	}
	if err := col.RecordPlay(testTracks[0]); err != nil {
		t.Fatal(err)
	}
	pick := media.Track{ID: "yt:pick0000001", Source: media.SourceYouTube, Title: "Picked Song", Artists: []media.Ref{{Name: "Band"}}}
	s.loads[homePicked] = &loaded[[]app.Pick]{done: true, value: []app.Pick{{Track: pick, Reason: app.PickLike}}}
	s.loads["releases"] = &loaded[[]media.Release]{done: true}
	return s
}

// TestHomePicksAfterYourShelves keeps Picked for you after Recently played
// and Your mixes when an arrangement made before it showed places neither,
// as one that only hid a YouTube Music shelf: Home's own order puts it
// after them, and the arrangement stays as it was (#1382).
func TestHomePicksAfterYourShelves(t *testing.T) {
	s := pickedHome(t)
	hidden := settings.HomeShelf{Key: string(media.SourceYouTube) + ":title:Shelf 1", Title: "Shelf 1", Hidden: true}
	arrangeHome(s, hidden)
	tt := homeWindow(t, s, shelves(2, 2))
	tt.Frame()
	titles := []string{"Recently played", "Your mixes", "Picked for you", "Shelf 0"}
	if got := homeShelfOrder(tt, titles...); !slices.Equal(got, titles) {
		t.Errorf("Home shows %q, want %q", got, titles)
	}
	if kept := keysOf(homeKept(t, s)); !slices.Equal(kept, []string{"-" + hidden.Key}) {
		t.Errorf("the arrangement became %q", kept)
	}
}

// TestHomePicksAfterRecentUnplaced keeps Picked for you after Recently
// played when an arrangement places Your mixes but not Recently played, as
// one saved in a private session, which shows no Recently played: Home's
// own order puts it after both, and the arrangement stays (#1382).
func TestHomePicksAfterRecentUnplaced(t *testing.T) {
	s := pickedHome(t)
	yt := string(media.SourceYouTube) + ":title:Shelf 0"
	arrangeHome(s, settings.HomeShelf{Key: homeMixes, Title: "Your mixes"}, settings.HomeShelf{Key: yt, Title: "Shelf 0"})
	tt := homeWindow(t, s, shelves(2, 2))
	tt.Frame()
	titles := []string{"Your mixes", "Shelf 0", "Recently played", "Picked for you"}
	if got := homeShelfOrder(tt, titles...); !slices.Equal(got, titles) {
		t.Errorf("Home shows %q, want %q", got, titles)
	}
	if kept := keysOf(homeKept(t, s)); !slices.Equal(kept, []string{homeMixes, yt}) {
		t.Errorf("the arrangement became %q", kept)
	}
}

// TestWithPicked places Picked for you after Recently played and Your
// mixes where an arrangement places them, and not where it places it
// already or places neither (#1382).
func TestWithPicked(t *testing.T) {
	yt := string(media.SourceYouTube) + ":title:Shelf 0"
	both := []string{homeRecent, homeMixes}
	for _, c := range []struct {
		layout, own, want []string
	}{
		{[]string{homeMixes, yt, homeRecent}, both, []string{homeMixes, yt, homeRecent, homePicked}},
		{[]string{homeRecent, yt}, []string{homeRecent}, []string{homeRecent, homePicked, yt}},
		{[]string{homeMixes, yt}, []string{homeMixes}, []string{homeMixes, homePicked, yt}},
		// Saved in a private session, which shows no Recently played.
		{[]string{homeMixes, yt}, both, nil},
		{[]string{homeRecent, yt}, both, nil},
		{[]string{yt}, both, nil},
		{nil, both, nil},
		{[]string{yt, homePicked, homeRecent}, both, nil},
	} {
		var layout []settings.HomeShelf
		for _, key := range c.layout {
			layout = append(layout, settings.HomeShelf{Key: key})
		}
		was := slices.Clone(layout)
		got, ok := withPicked(layout, "Picked for you", c.own)
		if ok != (c.want != nil) || ok && !slices.Equal(keysOf(got), c.want) {
			t.Errorf("withPicked(%q, %q) = %q, %v; want %q", c.layout, c.own, keysOf(got), ok, c.want)
		}
		if !slices.Equal(layout, was) {
			t.Errorf("withPicked(%q) changed its layout", c.layout)
		}
	}
}

// TestHomeAsksNoHiddenPicked doesn't ask for Picked for you while the user
// hides it, nor has a refresh wait for it (#1382).
func TestHomeAsksNoHiddenPicked(t *testing.T) {
	s := newTestShell(t)
	s.loads["releases"] = &loaded[[]media.Release]{done: true}
	arrangeHome(s, settings.HomeShelf{Key: homePicked, Title: "Picked for you", Hidden: true})
	tt := homeWindow(t, s, nil)
	tt.Frame()
	if _, asked := s.loads[homePicked]; asked {
		t.Error("Picked for you, hidden, was asked for")
	}
	if s.shownKeys()[homePicked] {
		t.Error("a refresh of Home asks for Picked for you, hidden")
	}

	arrangeHome(s, withHidden(s.set.HomeShelves, homePicked, false)...)
	tt.Frame()
	if _, asked := s.loads[homePicked]; !asked {
		t.Error("Picked for you, shown again, isn't asked for")
	}
}

// TestHomeHidesPickedInPrivate hides Picked for you during a private
// session that covers the plays, as Recently played: its lines tell what
// the user plays (#1382).
func TestHomeHidesPickedInPrivate(t *testing.T) {
	s := pickedHome(t)
	tt := homeWindow(t, s, nil)
	if !tt.HasText("Picked Song") {
		t.Fatal("Picked for you doesn't show")
	}
	s.setPref(func(st *settings.Settings) { st.Private = settings.Private{On: true, Plays: true} })
	tt.Frame()
	if tt.HasText("Picked Song") || tt.HasText("Picked for you") {
		t.Error("Picked for you shows in a private session")
	}
	s.setPref(func(st *settings.Settings) { st.Private = settings.Private{On: true, Searches: true} })
	tt.Frame()
	if !tt.HasText("Picked Song") {
		t.Error("Picked for you hides in a private session that doesn't keep the plays")
	}
	s.setPref(func(st *settings.Settings) { st.Private = settings.Private{Plays: true} })
	tt.Frame()
	if !tt.HasText("Picked Song") {
		t.Error("Picked for you doesn't show once the private session ended")
	}
}
