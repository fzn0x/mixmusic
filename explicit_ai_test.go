package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// A song YouTube labels as made with AI, which the test's label file holds,
// and one it doesn't.
var (
	madeByMachine = media.Track{ID: "yt:aiLabeled01", Source: media.SourceYouTube, Title: "Synthetic Dawn", Artists: gullArtists, DurationMs: 200000}
	madeByHand    = media.Track{ID: "yt:handMade001", Source: media.SourceYouTube, Title: "Hand Made Dawn", Artists: gullArtists, DurationMs: 200000}
)

// labelsKnown has the app start knowing that YouTube labels the videos ids
// as made with AI, as its file of labels says.
func labelsKnown(ids ...string) func(o *app.Options) {
	return func(o *app.Options) {
		found := map[string]int64{}
		for _, id := range ids {
			found[id] = time.Now().Add(-time.Hour).Unix()
		}
		data := "{"
		sep := ""
		for id, at := range found {
			data += fmt.Sprintf("%s%q: %d", sep, id, at)
			sep = ","
		}
		if err := os.WriteFile(filepath.Join(o.CacheDir, "ai-labels.json"), []byte(data+"}"), 0o644); err != nil {
			panic(err)
		}
	}
}

// TestHideMadeWithAI leaves the songs whose AI label is known out of a
// search while Skip songs made with AI is on, and shows them again once
// it's off; a song whose label isn't known shows either way.
func TestHideMadeWithAI(t *testing.T) {
	s := newTestShellOf(t, labelsKnown("aiLabeled01"))
	s.loads["search:dawn"] = &loaded[app.SearchResponse]{done: true, value: app.SearchResponse{YouTube: media.SearchResults{
		Tracks: []media.Track{madeByMachine, madeByHand}}}}
	tt := testerOf(t, s, 1280, 1600)
	show(s, tt, searchPath("dawn"))
	for _, title := range []string{"Synthetic Dawn", "Hand Made Dawn"} {
		if !showsExactly(tt, title) {
			t.Fatalf("setting off, the search lacks %q: %q", title, tt.Texts())
		}
	}
	s.setPref(func(st *settings.Settings) { st.SkipAI = true })
	s.save()
	show(s, tt, searchPath("dawn"))
	if showsExactly(tt, "Synthetic Dawn") || !showsExactly(tt, "Hand Made Dawn") {
		t.Errorf("setting on, the search shows the labeled song or lacks the other: %q", tt.Texts())
	}
	r := s.shownResults(mergeResults(s.loads["search:dawn"].(*loaded[app.SearchResponse]).value, 0))
	if len(r.Tracks) != 1 {
		t.Errorf("the pivots count %d songs", len(r.Tracks))
	}
	s.setPref(func(st *settings.Settings) { st.SkipAI = false })
	s.save()
	show(s, tt, searchPath("dawn"))
	if !showsExactly(tt, "Synthetic Dawn") {
		t.Errorf("setting off again, the search lacks it: %q", tt.Texts())
	}
}

// TestMadeWithAIOwnLists keeps the labeled songs in the user's own
// playlists, with a note, and leaves them out of the lists of others; a
// song picked still isn't kept from playing.
func TestMadeWithAIOwnLists(t *testing.T) {
	s := newTestShellOf(t, labelsKnown("aiLabeled01"))
	s.setPref(func(st *settings.Settings) { st.SkipAI = true })
	s.save()
	tracks := []media.Track{madeByMachine, madeByHand}
	theirs := media.Playlist{ID: "yt:PLtheirs", Source: media.SourceYouTube}
	own := media.Playlist{ID: "yt:PLown", Source: media.SourceYouTube, Editable: true}
	if got := s.shownPlaylist("theirs", theirs, tracks); len(got) != 1 || got[0].ID != madeByHand.ID {
		t.Errorf("another's playlist shows %v", got)
	}
	if got := s.shownPlaylist("own", own, tracks); len(got) != 2 {
		t.Errorf("the user's playlist shows %v", got)
	}
	if !s.hides(madeByMachine) || s.hides(madeByHand) {
		t.Error("the row of a labeled song isn't dimmed, or the other is")
	}
	if got := s.hiddenNote(madeByMachine); got != locales.AiHiddenNote() {
		t.Errorf("the note is %q", got)
	}
	if s.neverPlays(madeByMachine) {
		t.Error("a song picked is kept from playing")
	}
}

// TestMadeWithAILearnedLater leaves a row where it is when its label is
// learned while the page is open, and drops it once the page loads again.
func TestMadeWithAILearnedLater(t *testing.T) {
	s := newTestShellOf(t, labelsKnown("aiLabeled01"))
	s.setPref(func(st *settings.Settings) { st.SkipAI = true })
	s.save()
	s.hides(madeByHand)
	// The page loaded two hours ago, before the label was found.
	s.ai.asOf, s.ai.of = time.Now().Add(-2*time.Hour), media.Filter{}
	if s.hides(madeByMachine) {
		t.Error("a label learned while the page is open moves its rows")
	}
	s.ai.reload()
	if !s.hides(madeByMachine) {
		t.Error("a label learned isn't counted once the page loads again")
	}
}

// TestMadeWithAIBesideBlockedArtists counts a label learned while the page
// is open once it loads again, with an artist blocked too: the blocked
// artists' filter is under the AI one, whose reason tells no labels apart
// by its name and key, so it would keep the labels of the page before.
func TestMadeWithAIBesideBlockedArtists(t *testing.T) {
	s := newTestShellOf(t, labelsKnown("aiLabeled01"))
	s.setPref(func(st *settings.Settings) { st.SkipAI = true })
	s.save()
	other := media.Artist{ID: "yt:blockedOne", Source: media.SourceYouTube, Name: "Blocked One"}
	if _, err := s.svc.Collection.SetArtistBlocked(other, true); err != nil {
		t.Fatal(err)
	}
	theirs := media.Track{ID: "yt:blockedSong", Source: media.SourceYouTube, Title: "Not Here",
		Artists: []media.Ref{{ID: other.ID, Name: other.Name}}, DurationMs: 200000}
	if !s.hides(theirs) || s.hides(madeByHand) {
		t.Fatalf("the blocked artist's song hides %v, the hand-made one %v", s.hides(theirs), s.hides(madeByHand))
	}
	s.ai.asOf, s.ai.of = time.Now().Add(-2*time.Hour), media.Filter{}
	if s.hides(madeByMachine) {
		t.Error("a label learned while the page is open moves its rows")
	}
	s.ai.reload()
	if !s.hides(madeByMachine) || !s.hides(theirs) {
		t.Errorf("once the page loads again, the labeled song hides %v, the blocked artist's %v", s.hides(madeByMachine), s.hides(theirs))
	}
}
