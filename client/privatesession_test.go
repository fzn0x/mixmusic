package main

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// TestPrivateSessionSettings shows the private session's group first in
// Settings › Accounts, signed out too, off and covering the plays and the
// searches at first, which a search for "incognito" finds (#662).
func TestPrivateSessionSettings(t *testing.T) {
	s := newTestShell(t)
	s.main = true
	tt := testerOf(t, s, 1280, 2400)
	show(s, tt, "/settings/accounts")
	var above float32
	for _, text := range []string{locales.PrivateSessionAbout(), locales.PrivateSessionKeep(), locales.PrivateSessionPlays(),
		locales.PrivateSessionSearches(), locales.PrivateSessionStillSaved(), locales.ServicesSpotifyDesc()} {
		r, ok := tt.Find(text)
		if !ok || r.Y <= above {
			t.Fatalf("Settings › Accounts shows %q out of place: %q", text, tt.Texts())
		}
		above = r.Y
	}
	if p := s.svc.Preferences.Get().Private; p.On || p.Keep || !p.Plays || !p.Searches {
		t.Errorf("the session is %+v at first", p)
	}
	for _, q := range []string{"private session", "incognito", "scrobble"} {
		show(s, tt, settingsPath("", q))
		if !tt.HasText(locales.PrivateSessionAbout()) {
			t.Errorf("searching %q doesn't find the session: %q", q, tt.Texts())
		}
	}
}

// TestPrivateSessionCommand starts the session from the palette and ends
// it, with a toast each time; the player bar's mark shows meanwhile, and
// opens Settings › Accounts. A session started elsewhere, as from the
// tray, tells its toast too.
func TestPrivateSessionCommand(t *testing.T) {
	s := newTestShell(t)
	s.main = true
	tt := testerOf(t, s, 1280, 820)
	show(s, tt, "/")
	if tt.HasText(locales.PrivateSessionMark()) || tt.HasText(locales.PrivateSessionStarted()) {
		t.Fatalf("before the session, the mark or a toast shows: %q", tt.Texts())
	}
	runCommand(t, s, tt, "privacy.privateSession")
	if !s.svc.Preferences.Get().Private.On {
		t.Fatal("the command didn't start the session")
	}
	if !tt.HasText(locales.PrivateSessionStarted()) {
		t.Errorf("no toast of the start: %q", tt.Texts())
	}
	click(t, s, tt, locales.PrivateSessionMark())
	tt.Advance(1e9)
	if got := s.router.Path(); got != settingsPath("accounts", "") {
		t.Errorf("the mark opened %s", got)
	}
	runCommand(t, s, tt, "privacy.privateSession")
	if s.svc.Preferences.Get().Private.On {
		t.Error("the command didn't end the session")
	}
	if !tt.HasText(locales.PrivateSessionEnded()) {
		t.Errorf("no toast of the end: %q", tt.Texts())
	}
	// From the tray, which the app turns on, as the windows hear.
	tt.Advance(10 * time.Second)
	if err := s.a.SetPrivateSession(true); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	tt.Frame()
	if !tt.HasText(locales.PrivateSessionStarted()) {
		t.Errorf("a session started from the tray tells no toast: %q", tt.Texts())
	}
}

// TestPrivateSessionHome leaves Jump back in off Home while the session
// keeps the plays: Home starts as if nothing played.
func TestPrivateSessionHome(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 820)
	played := media.Track{ID: "yt:moss", Source: media.SourceYouTube, Title: "Moss", Artists: []media.Ref{{Name: "Fern"}}, DurationMs: 180000}
	if err := s.svc.Collection.RecordPlay(played); err != nil {
		t.Fatal(err)
	}
	// Home is made again as what plays changes, which the plays kept tell.
	s.touch()
	show(s, tt, "/")
	again, recent := locales.HomePlayAgain("Moss"), "Play "+locales.HomeShelfRecent()
	if !tt.HasText(again) || !tt.HasText(recent) {
		t.Fatalf("Home doesn't offer the song played: %q", tt.Texts())
	}
	runCommand(t, s, tt, "privacy.privateSession")
	if tt.HasText(again) || tt.HasText(recent) || !tt.HasText(locales.HomeSearchMusic()) {
		t.Errorf("during the session, Home offers the song played: %q", tt.Texts())
	}
	runCommand(t, s, tt, "privacy.privateSession")
	if !tt.HasText(again) || !tt.HasText(recent) {
		t.Errorf("after the session, Home doesn't offer the song played: %q", tt.Texts())
	}
}

// TestRemoveFromHistory takes one play out of Library › History, from its
// menu, and out of the stats, the other play of the song staying.
func TestRemoveFromHistory(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 1200)
	moss := media.Track{ID: "yt:moss", Source: media.SourceYouTube, Title: "Moss", Artists: []media.Ref{{Name: "Fern"}}, DurationMs: 180000}
	fern := media.Track{ID: "yt:fern", Source: media.SourceYouTube, Title: "Fern Hollow", Artists: []media.Ref{{Name: "Fern"}}, DurationMs: 180000}
	for _, tr := range []media.Track{moss, fern} {
		if err := s.svc.Collection.RecordPlay(tr); err != nil {
			t.Fatal(err)
		}
	}
	show(s, tt, "/library/history")
	if err := tt.RightClick("Moss"); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	if err := tt.ChooseMenuItem(locales.LibraryRemoveFromHistory()); err != nil {
		t.Fatalf("%v: the menu holds %q", err, tt.Menu())
	}
	// The play leaves the history, then the play log, whose file is written
	// anew beside the main thread after the stats count one play less: the
	// test waits for the file, or its folder could go as it's written.
	plays := filepath.Join(s.svc.System.Info().DataDir, "plays.jsonl")
	eventually(t, s, "the play gone", func() bool {
		drain(s)
		n, err := library.CountPlays(plays)
		return len(s.svc.Collection.History(0)) == 1 && err == nil && n == 1
	})
	if h := s.svc.Collection.History(0); h[0].Track.ID != fern.ID {
		t.Errorf("the history holds %+v", h)
	}
	if st := s.svc.Collection.Stats(0); st.Plays != 1 {
		t.Errorf("the stats count %d plays, want 1", st.Plays)
	}
}
