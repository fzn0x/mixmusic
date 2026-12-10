package app

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/affinity"
	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/store"
)

// withTaste gives the app of c a taste profile that counted n plays of
// songs by one artist, long ago, seeded as the app seeds it.
func withTaste(t *testing.T, c *Catalog, n int) {
	t.Helper()
	p := affinity.Empty(filepath.Join(t.TempDir(), affinity.Name))
	p.Seed(func(yield func(affinity.Play) bool) {
		for i := 0; i < n; i++ {
			s := media.Track{ID: fmt.Sprintf("yt:seed%05d", i), Source: media.SourceYouTube, Title: fmt.Sprintf("Seed %d", i),
				Artists: []media.Ref{{Name: "Seed Artist"}}, DurationMs: 200000}
			if !yield(affinity.Play{At: time.Now().Add(-48 * time.Hour).Add(time.Duration(i) * time.Hour), Track: s, Heard: 200 * time.Second}) {
				return
			}
		}
	})
	c.a.taste = p
	c.a.related = newMemo[[]media.Shelf](10)
}

// TestAutoRadioWaitsForTheProfile keeps autoplay's radio as YouTube Music
// makes it, under 20 plays.
func TestAutoRadioWaitsForTheProfile(t *testing.T) {
	m := newFakeMusic(t)
	c := m.catalog(t)
	withTaste(t, c, affinity.MinPlays-1)
	got, err := c.autoRadio(t.Context(), instantCrushSong, nil)
	_, radios := m.asked()
	if err != nil || !slices.Equal(trackIDs(got), songRadio) || !slices.Equal(radios, []string{"khnokW3Mw24"}) {
		t.Errorf("got %v, %v after asking %v", trackIDs(got), err, radios)
	}
}

// TestAutoRadioRanks asks the radios of two seeds, the track that ended and
// one of the profile, and picks from both what the filters let through:
// not what the user disliked, whether the settings skip those or not.
func TestAutoRadioRanks(t *testing.T) {
	m := newFakeMusic(t)
	c := m.catalog(t)
	withTaste(t, c, 30)
	s := settings.Default()
	s.SkipDisliked = false
	c.a.settings.Set(s)
	if _, err := c.a.library.SetDisliked(media.Track{ID: songRadio[1], Source: media.SourceYouTube, Title: "x"}, true); err != nil {
		t.Fatal(err)
	}
	got, err := c.autoRadio(t.Context(), instantCrushSong, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, radios := m.asked()
	if len(radios) != 2 || radios[0] != "khnokW3Mw24" && radios[1] != "khnokW3Mw24" {
		t.Errorf("asked the radios of %v, not of a seed of the profile and the track that ended", radios)
	}
	if len(got) == 0 {
		t.Fatal("nothing picked")
	}
	for _, id := range trackIDs(got) {
		if id == songRadio[1] {
			t.Errorf("picked the disliked %s", id)
		}
	}
}

// TestAutoRadioHidden never picks a song hidden from suggestions.
func TestAutoRadioHidden(t *testing.T) {
	m := newFakeMusic(t)
	c := m.catalog(t)
	withTaste(t, c, 30)
	all, err := c.autoRadio(t.Context(), instantCrushSong, nil)
	if err != nil || len(all) < 2 {
		t.Fatalf("%v, %v", trackIDs(all), err)
	}
	c.a.taste.Hide(all[0])
	got, _ := c.autoRadio(t.Context(), instantCrushSong, nil)
	for _, g := range got {
		if media.SongKey(g) == media.SongKey(all[0]) {
			t.Errorf("picked the hidden %s", g.ID)
		}
	}
}

// TestOwnSongsAfterALocalTrack carries on from the user's own songs, the
// liked ones too, never the track that played or one the queue holds.
func TestOwnSongsAfterALocalTrack(t *testing.T) {
	m := newFakeMusic(t)
	c := m.catalog(t)
	withTaste(t, c, 0)
	local := media.Track{ID: "file:aaa", Source: media.SourceFile, Title: "Memo", Artists: []media.Ref{{Name: "Me"}}}
	liked := media.Track{ID: "yt:liked000001", Source: media.SourceYouTube, Title: "Liked", Artists: []media.Ref{{Name: "Fan"}}}
	queued := media.Track{ID: "yt:liked000002", Source: media.SourceYouTube, Title: "Queued", Artists: []media.Ref{{Name: "Fan2"}}}
	for _, tr := range []media.Track{local, liked, queued} {
		if err := c.a.library.SetLiked(tr, true); err != nil {
			t.Fatal(err)
		}
	}
	got := c.ownSongs(local, []media.Track{queued})
	if !slices.Equal(trackIDs(got), []string{"yt:liked000001"}) {
		t.Errorf("got %v", trackIDs(got))
	}
}

// TestPrivateSessionTeachesNothing leaves the profile as it was while a
// private session is on, whatever it covers.
func TestPrivateSessionTeachesNothing(t *testing.T) {
	m := newFakeMusic(t)
	c := m.catalog(t)
	withTaste(t, c, 25)
	s := settings.Default()
	s.Private.On, s.Private.Plays = true, false
	c.a.settings.Set(s)
	before := c.a.taste.Version()
	svc := playerServices{c.a}
	svc.TasteFinished(instantCrushSong)
	svc.TasteSkipped(instantCrushSong)
	c.a.teach(func(p *affinity.Profile) { p.Counted(instantCrushSong); p.Liked(instantCrushSong, true) })
	if c.a.taste.Version() != before {
		t.Error("a private session taught the profile")
	}
	s.Private.On = false
	c.a.settings.Set(s)
	svc.TasteFinished(instantCrushSong)
	if c.a.taste.Version() == before {
		t.Error("the profile learns nothing once the session ended")
	}
}

// TestTasteLearnsFromWhatCounts counts a play that counted, a like and a
// full listen, unless a private session is on, and forgets it all with
// Clear history.
func TestTasteLearnsFromWhatCounts(t *testing.T) {
	a := newQuietApp(t, nil)
	c := &Collection{a}
	song := func(n int) media.Track {
		return media.Track{ID: fmt.Sprintf("yt:learn%06d", n), Source: media.SourceYouTube, Title: fmt.Sprintf("Learn %d", n),
			Artists: []media.Ref{{Name: "Learner"}}, DurationMs: 200000}
	}
	if err := c.RecordPlayHeard(song(1), time.Minute); err != nil {
		t.Fatal(err)
	}
	if a.taste.Plays() != 1 {
		t.Fatalf("%d plays after a play", a.taste.Plays())
	}
	if err := c.SetLiked(t.Context(), song(2), true); err != nil {
		t.Fatal(err)
	}
	if got := a.taste.Score(song(2)); got != affinity.LikeSong {
		t.Errorf("a liked song scores %v", got)
	}
	playerServices{a}.TasteFinished(song(1))
	if got := a.taste.Score(song(1)); got < affinity.PlayScore+affinity.FullScore-0.01 {
		t.Errorf("a song heard in full scores %v", got)
	}
	// A private session that keeps no plays still teaches nothing.
	st := a.settings.Get()
	st.Private.On, st.Private.Plays = true, false
	if err := a.settings.Set(st); err != nil {
		t.Fatal(err)
	}
	if err := c.RecordPlayHeard(song(3), time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := c.SetLiked(t.Context(), song(4), true); err != nil {
		t.Fatal(err)
	}
	if a.taste.Plays() != 1 || a.taste.Score(song(4)) != 0 {
		t.Errorf("a private session taught it: %d plays", a.taste.Plays())
	}
	st.Private.On = false
	if err := a.settings.Set(st); err != nil {
		t.Fatal(err)
	}
	if err := c.ClearHistory(); err != nil {
		t.Fatal(err)
	}
	if songs, artists, _ := a.taste.Sizes(); a.taste.Plays() != 0 || songs != 0 || artists != 0 {
		t.Errorf("after Clear history: %d plays, %d songs, %d artists", a.taste.Plays(), songs, artists)
	}
}

// TestTasteIsSeededOnce seeds the profile from the play log as the app
// opens it, and not again.
func TestTasteIsSeededOnce(t *testing.T) {
	a := newQuietApp(t, nil)
	for i := 0; i < 5; i++ {
		tr := media.Track{ID: fmt.Sprintf("yt:seeded%05d", i), Source: media.SourceYouTube, Title: fmt.Sprintf("Seeded %d", i),
			Artists: []media.Ref{{Name: "Old"}}, DurationMs: 200000}
		if err := a.library.RecordPlayHeard(tr, 190*time.Second); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Remove(filepath.Join(a.opts.DataDir, affinity.Name)); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	a.openTaste()
	if a.taste.Plays() != 5 || !a.taste.Seeded() {
		t.Fatalf("%d plays after seeding", a.taste.Plays())
	}
	if err := a.taste.Flush(); err != nil {
		t.Fatal(err)
	}
	a.openTaste()
	if a.taste.Plays() != 5 {
		t.Errorf("%d plays after a second open", a.taste.Plays())
	}
}

// TestPickedForYou builds the shelf from the radios of songs of the
// profile, tells why each song is there, keeps it for an hour, drops what
// the user hides at once, and builds it again once a like changes.
func TestPickedForYou(t *testing.T) {
	m := newFakeMusic(t)
	c := m.catalog(t)
	col := &Collection{c.a}
	withTaste(t, c, affinity.MinPlays-1)
	if picks, err := col.Picked(t.Context()); err != nil || picks != nil {
		t.Fatalf("under 20 plays: %v, %v", picks, err)
	}
	withTaste(t, c, 30)
	if err := c.a.library.SetLiked(media.Track{ID: songRadio[0], Source: media.SourceYouTube, Title: "Liked one"}, true); err != nil {
		t.Fatal(err)
	}
	picks, err := col.Picked(t.Context())
	if err != nil || len(picks) == 0 {
		t.Fatalf("%v, %v", picks, err)
	}
	reasons := map[string]PickReason{}
	for _, p := range picks {
		reasons[p.Track.ID] = p.Reason
		if p.Reason < PickLike || p.Reason > PickNew {
			t.Errorf("%s has reason %d", p.Track.ID, p.Reason)
		}
	}
	if len(picks) > ShelfSongs {
		t.Errorf("%d songs", len(picks))
	}
	if r, ok := reasons[songRadio[0]]; ok && r != PickLike {
		t.Errorf("a liked song's reason is %d", r)
	}
	_, asked := m.asked()
	again, _ := col.Picked(t.Context())
	if _, after := m.asked(); len(after) != len(asked) || len(again) != len(picks) {
		t.Errorf("a second ask built the shelf again: %d radios, then %d", len(asked), len(after))
	}
	col.HideSuggestion(picks[0].Track)
	for _, p := range mustPicked(t, col) {
		if media.SongKey(p.Track) == media.SongKey(picks[0].Track) {
			t.Errorf("the hidden %s is still on the shelf", p.Track.ID)
		}
	}
	// A like changes what it is made of.
	if err := c.a.library.SetLiked(media.Track{ID: "yt:another0001", Source: media.SourceYouTube, Title: "Another"}, true); err != nil {
		t.Fatal(err)
	}
	mustPicked(t, col)
	if _, after := m.asked(); len(after) <= len(asked) {
		t.Errorf("a like didn't build the shelf again")
	}
}

func mustPicked(t *testing.T, col *Collection) []Pick {
	t.Helper()
	picks, err := col.Picked(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return picks
}

// TestHideSuggestions hides a song with Undo, and brings every hidden song
// back.
func TestHideSuggestions(t *testing.T) {
	c := newFakeMusic(t).catalog(t)
	col := &Collection{c.a}
	withTaste(t, c, 0)
	if !col.HideSuggestion(instantCrushSong) || col.HideSuggestion(instantCrushSong) {
		t.Error("hiding a song twice")
	}
	if col.HiddenSuggestions() != 1 {
		t.Errorf("%d hidden", col.HiddenSuggestions())
	}
	col.ShowSuggestion(instantCrushSong)
	if col.HiddenSuggestions() != 0 {
		t.Error("Undo left it hidden")
	}
	col.HideSuggestion(instantCrushSong)
	col.HideSuggestion(instantCrushVideo)
	if n := col.BringBackHidden(); n != 1 && n != 2 || col.HiddenSuggestions() != 0 {
		t.Errorf("brought back %d, %d still hidden", n, col.HiddenSuggestions())
	}
}

// TestNotPlayedLately lists the songs played often before the last 30
// days and rarely since, the most played first, and leaves out the songs
// the user hides and dislikes.
func TestNotPlayedLately(t *testing.T) {
	dir := t.TempDir()
	day := func(n int) string {
		return time.Now().Add(-time.Duration(n) * 24 * time.Hour).UTC().Format("2006-01-02T15:04:05Z")
	}
	var log string
	play := func(id, title string, days ...int) {
		for _, d := range days {
			log += fmt.Sprintf(`{"at":%q,"id":"yt:%s","title":%q,"artists":[{"name":"Band"}]}`+"\n", day(d), id, title)
		}
	}
	play("old", "Old Favourite", 300, 250, 200, 100, 60, 50)              // 6 before, none lately
	play("fading", "Fading", 300, 250, 200, 150, 100, 90, 80, 70, 60, 40) // 10 before, none lately
	play("still", "Still Played", 300, 200, 100, 10, 5, 2)                // 3 before, 3 lately
	play("once", "Once", 300)                                             // too few before
	play("hid", "Hidden", 300, 250, 200)
	if err := os.WriteFile(filepath.Join(dir, "plays.jsonl"), []byte(log), 0o644); err != nil {
		t.Fatal(err)
	}
	lib, err := library.Open(filepath.Join(dir, "library.json"))
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(dir, "settings.json"), settings.Default())
	if err != nil {
		t.Fatal(err)
	}
	a := &App{library: lib, settings: st, taste: affinity.Empty(filepath.Join(dir, affinity.Name))}
	col := &Collection{a}
	a.taste.Hide(media.Track{ID: "yt:hid", Title: "Hidden", Artists: []media.Ref{{Name: "Band"}}})
	got := col.NotPlayedLately()
	var titles []string
	for _, tr := range got {
		titles = append(titles, tr.Title)
	}
	if !slices.Equal(titles, []string{"Fading", "Old Favourite"}) {
		t.Errorf("got %q", titles)
	}
}
