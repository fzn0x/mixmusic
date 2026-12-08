package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/builtin"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// privateApp is an App of its own folder, which a test of the private
// session drives: YouTube Music off, so that a search asks nothing.
func privateApp(t *testing.T, dir string) *App {
	t.Helper()
	a, err := New(Options{DataDir: filepath.Join(dir, "data"), CacheDir: filepath.Join(dir, "cache"),
		Builtin: builtin.FS, Version: "test", ProblemWait: -1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	if _, err := (&Preferences{a}).Update(func(s *settings.Settings) { s.YouTubeMusicOn = false }); err != nil {
		t.Fatal(err)
	}
	return a
}

// privateSong is a song of YouTube Music, three minutes long.
var privateSong = media.Track{ID: "yt:moss", Source: media.SourceYouTube, Title: "Moss", DurationMs: 180000,
	Artists: []media.Ref{{Name: "Fern"}}}

// TestPrivatePlays keeps a play that counts during a private session out
// of the history, the play log and Home, and the time it sounded off the
// play of the track that counted before (#662).
func TestPrivatePlays(t *testing.T) {
	a := privateApp(t, t.TempDir())
	svc := playerServices{a}
	col := &Collection{a}
	svc.RecordPlayHeard(privateSong, 31*time.Second)
	svc.Heard(privateSong, time.Minute)
	if err := a.SetPrivateSession(true); err != nil {
		t.Fatal(err)
	}
	if !a.PlaysPrivate() {
		t.Fatal("the session doesn't keep the plays")
	}
	svc.RecordPlayHeard(privateSong, 31*time.Second)
	// The private play ends after three minutes: the one before keeps its
	// minute.
	svc.Heard(privateSong, 3*time.Minute)
	if h := col.History(0); len(h) != 1 {
		t.Errorf("the history holds %d plays, want the one before the session", len(h))
	}
	if st := col.Stats(0); st.Plays != 1 || st.Minutes != 1 {
		t.Errorf("the stats count %d plays of %d minutes, want 1 of 1", st.Plays, st.Minutes)
	}
	for _, sh := range (&Catalog{a}).LocalShelves() {
		if sh.Key == "recent" {
			t.Error("Home shows Recently played during the session")
		}
	}
	// The session ends: the next play counts, and its time.
	if err := a.SetPrivateSession(false); err != nil {
		t.Fatal(err)
	}
	svc.RecordPlayHeard(privateSong, 31*time.Second)
	svc.Heard(privateSong, 2*time.Minute)
	if st := col.Stats(0); st.Plays != 2 || st.Minutes != 3 {
		t.Errorf("after the session, the stats count %d plays of %d minutes, want 2 of 3", st.Plays, st.Minutes)
	}
	recent := false
	for _, sh := range (&Catalog{a}).LocalShelves() {
		recent = recent || sh.Key == "recent"
	}
	if !recent {
		t.Error("Home's Recently played stays hidden after the session")
	}
}

// TestPrivatePlaysAlone keeps the searches while a private session covers
// the plays alone, and the plays while it covers the searches alone.
func TestPrivatePlaysAlone(t *testing.T) {
	a := privateApp(t, t.TempDir())
	if _, err := (&Preferences{a}).Update(func(s *settings.Settings) {
		s.Private.On, s.Private.Searches = true, false
	}); err != nil {
		t.Fatal(err)
	}
	if !a.PlaysPrivate() || a.searchesPrivate() {
		t.Fatalf("a session of the plays alone: plays %v, searches %v", a.PlaysPrivate(), a.searchesPrivate())
	}
	if _, err := (&Catalog{a}).Search(context.Background(), "moss"); err != nil {
		t.Fatal(err)
	}
	if got := (&Collection{a}).Searches(); len(got) != 1 {
		t.Errorf("recent searches = %q, want the search", got)
	}
	if _, err := (&Preferences{a}).Update(func(s *settings.Settings) {
		s.Private.Plays, s.Private.Searches = false, true
	}); err != nil {
		t.Fatal(err)
	}
	(&Collection{a}).RecordPlay(privateSong)
	if h := (&Collection{a}).History(0); len(h) != 1 {
		t.Errorf("a session of the searches alone kept the play from the history: %d plays", len(h))
	}
}

// TestPrivateSearches keeps a search during a private session out of the
// recent searches, which hide, in the search box too, until it ends.
func TestPrivateSearches(t *testing.T) {
	a := privateApp(t, t.TempDir())
	cat, col := &Catalog{a}, &Collection{a}
	ctx := context.Background()
	if _, err := cat.Search(ctx, "fern"); err != nil {
		t.Fatal(err)
	}
	if err := a.SetPrivateSession(true); err != nil {
		t.Fatal(err)
	}
	if _, err := cat.Search(ctx, "moss"); err != nil {
		t.Fatal(err)
	}
	if got := col.Searches(); len(got) != 0 {
		t.Errorf("during the session, the recent searches show %q", got)
	}
	if s, err := cat.Suggestions(ctx, ""); err != nil || len(s.Searches) != 0 {
		t.Errorf("during the session, the search box suggests %q, %v", s.Searches, err)
	}
	if err := a.SetPrivateSession(false); err != nil {
		t.Fatal(err)
	}
	if got := col.Searches(); len(got) != 1 || got[0] != "fern" {
		t.Errorf("after the session, the recent searches are %q, want the one before", got)
	}
}

// TestPrivateEndsAtStart ends a private session left on as MixMusic
// starts again, unless it is kept on after a restart.
func TestPrivateEndsAtStart(t *testing.T) {
	for _, keep := range []bool{false, true} {
		dir := t.TempDir()
		data := filepath.Join(dir, "data")
		if err := os.MkdirAll(data, 0o755); err != nil {
			t.Fatal(err)
		}
		file := `{"private": {"on": true, "keep": false, "plays": true, "searches": true}}`
		if keep {
			file = `{"private": {"on": true, "keep": true, "plays": true, "searches": true}}`
		}
		if err := os.WriteFile(filepath.Join(data, "settings.json"), []byte(file), 0o600); err != nil {
			t.Fatal(err)
		}
		a := privateApp(t, dir)
		if on := a.privateSession().On; on != keep {
			t.Errorf("kept on after a restart %v: the session is on %v", keep, on)
		}
	}
}

// TestPrivateTrayItem checks the tray's check of the session as it is,
// and starts it and ends it as MyGo checks it.
func TestPrivateTrayItem(t *testing.T) {
	a := privateApp(t, t.TempDir())
	item := a.privateTrayItem()
	if item.Type != mygo.MenuItemCheckbox || item.Checked {
		t.Fatalf("the tray's item is %+v", item)
	}
	item.Checked = true // as MyGo checks it before Click
	item.Click(item, nil)
	if !a.privateSession().On {
		t.Error("the tray's check didn't start the session")
	}
	if !a.privateTrayItem().Checked {
		t.Error("the tray's item isn't checked during the session")
	}
	item.Checked = false
	item.Click(item, nil)
	if a.privateSession().On {
		t.Error("the tray's check didn't end the session")
	}
}

// TestPrivateNow clears Discord's status while a session keeps the plays.
func TestPrivateNow(t *testing.T) {
	np := NowPlaying{Track: &privateSong, Playing: true}
	s := settings.Default()
	if got := privateNow(s, np); got.Track == nil {
		t.Error("without a session, Discord hears of nothing")
	}
	s.Private.On = true
	if got := privateNow(s, np); got.Track != nil || got.Playing {
		t.Errorf("during the session, Discord hears of %+v", got)
	}
	s.Private.Plays = false
	if got := privateNow(s, np); got.Track == nil {
		t.Error("a session of the searches alone clears Discord")
	}
}

// TestPrivateOutlastsReset keeps a private session on as the settings are
// reset: it ends as it was told to, not with the other settings.
func TestPrivateOutlastsReset(t *testing.T) {
	a := privateApp(t, t.TempDir())
	if _, err := (&Preferences{a}).Update(func(s *settings.Settings) {
		s.Private.On, s.Private.Keep, s.Private.Searches = true, true, false
	}); err != nil {
		t.Fatal(err)
	}
	s, err := (&Preferences{a}).Reset()
	if err != nil {
		t.Fatal(err)
	}
	if want := (settings.Private{On: true, Plays: true, Searches: true}); s.Private != want {
		t.Errorf("after a reset, the session is %+v, want %+v", s.Private, want)
	}
}
