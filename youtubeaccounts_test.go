package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/youtube"
)

// twoSessions is the accounts' state with two YouTube Music sessions: Ada's
// in use, and Bob's, which YouTube ended.
func twoSessions() app.AccountsStatus {
	return app.AccountsStatus{YouTube: app.YouTubeAccount{
		SignedIn: true, Account: &youtube.Account{Name: "Ada"},
		Sessions: []app.YouTubeSession{
			{ID: "a", Name: "Ada", Email: "ada@example.com", Current: true},
			{ID: "b", Name: "Bob", Email: "bob@example.com", Ended: true},
		},
	}}
}

// twoSessionsChannels are the accounts and channels of twoSessions.
func twoSessionsChannels() []app.YouTubeChannel {
	return []app.YouTubeChannel{
		{AccountChannel: youtube.AccountChannel{Name: "Ada", Handle: "@ada", Email: "ada@example.com", Current: true}, Session: "a"},
		{AccountChannel: youtube.AccountChannel{Name: "Ada Records", PageID: "111", Email: "ada@example.com"}, Session: "a"},
		{AccountChannel: youtube.AccountChannel{Name: "Ada Archive", Email: "ada@example.com", Unswitchable: true}, Session: "a"},
		{AccountChannel: youtube.AccountChannel{Name: "Bob", Email: "bob@example.com", AuthUser: 0}, Session: "b", Ended: true},
	}
}

// TestYouTubeSessionRows shows a row of each YouTube Music session, the
// ended one saying so, sign out of all after them, and the ways to sign
// in once add account is chosen, until cancel.
func TestYouTubeSessionRows(t *testing.T) {
	s := newTestShell(t)
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: twoSessions()}
	s.loads["channels"] = &loaded[[]app.YouTubeChannel]{done: true, value: twoSessionsChannels()}
	tt := testerOf(t, s, 1280, 2400)
	show(s, tt, "/settings/accounts")
	for _, want := range []string{"Signed in as Ada", "ada@example.com", "Signed in as Bob",
		"YouTube Music no longer accepts this sign-in. Sign out, then sign in again.", "add account", "sign out of all"} {
		if !tt.HasText(want) {
			t.Errorf("Settings › Accounts doesn't show %q", want)
		}
	}
	click(t, s, tt, "Ada (@ada) · ada@example.com")
	if !tt.HasText("Bob · bob@example.com · YouTube ended this session") {
		t.Errorf("the Account and channel list doesn't mark the ended session: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if tt.HasText("Add a Google account") {
		t.Error("the ways to sign in show before add account")
	}
	click(t, s, tt, "add account")
	for _, want := range []string{"Add a Google account", "sign in to youtube music", "Paste a cookie header", "sign in with it"} {
		if !tt.HasText(want) {
			t.Errorf("add account doesn't show %q: %q", want, tt.Texts())
		}
	}
	click(t, s, tt, "cancel")
	if tt.HasText("Add a Google account") || tt.HasText("sign in with it") {
		t.Error("cancel left the ways to sign in")
	}

	// The session in use changed: added, the ways go.
	s.startAdding()
	tt.Frame()
	st := twoSessions()
	st.YouTube.Sessions = append(st.YouTube.Sessions, app.YouTubeSession{ID: "c", Name: "Cy", Current: true})
	st.YouTube.Sessions[0].Current = false
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: st}
	drain(s)
	tt.Frame()
	if tt.HasText("Add a Google account") || s.youtubeAdd.on {
		t.Error("the ways to sign in stay once signed in with another account")
	}
}

// TestYouTubeAccountMenuAsksAsItOpens asks YouTube for the channels as the
// menu opens, not as the window starts, and shows them in the open menu as
// they come.
func TestYouTubeAccountMenuAsksAsItOpens(t *testing.T) {
	s := newTestShell(t)
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: twoSessions()}
	tt := testerOf(t, s, 1280, 1000)
	show(s, tt, "/")
	if _, asked := s.loads["channels"]; asked {
		t.Fatal("the window asked for the channels as it started")
	}
	click(t, s, tt, "Switch YouTube Music account")
	if _, asked := s.loads["channels"]; !asked {
		t.Fatal("the menu didn't ask for the channels as it opened")
	}
	if tt.HasText("Ada Records") {
		t.Fatal("the menu shows channels before they came")
	}
	s.loads["channels"] = &loaded[[]app.YouTubeChannel]{done: true, value: twoSessionsChannels()}
	drain(s)
	tt.Frame()
	if !tt.HasText("Ada Records") || !s.youtubeMenu().Peek() {
		t.Errorf("the open menu doesn't show the channels as they come: %q", tt.Texts())
	}
}

// TestYouTubeAccountMenu opens the menu of the YouTube Music accounts from
// the top bar's picture, and from the palette's command: every account and
// channel, the email of each, those that can't be chosen saying why, and
// add account last, which shows the ways to sign in in Settings › Accounts.
func TestYouTubeAccountMenu(t *testing.T) {
	s := newTestShell(t)
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: twoSessions()}
	s.loads["channels"] = &loaded[[]app.YouTubeChannel]{done: true, value: twoSessionsChannels()}
	tt := testerOf(t, s, 1280, 1000)
	show(s, tt, "/")
	if tt.HasText("Ada Records") {
		t.Fatal("the menu shows before a click")
	}
	click(t, s, tt, "Switch YouTube Music account")
	for _, want := range []string{"Ada", "@ada · ada@example.com", "Ada Records", "Ada Archive", "YouTube doesn't let MixMusic switch to this channel",
		"Bob", "YouTube ended this session", "add account"} {
		if !tt.HasText(want) {
			t.Errorf("the menu doesn't show %q: %q", want, tt.Texts())
		}
	}
	click(t, s, tt, "add account")
	tt.Advance(time.Second)
	tt.Frame()
	if !tt.HasText("Add a Google account") || !s.youtubeAdd.on {
		t.Errorf("add account doesn't show the ways to sign in: %q", tt.Texts())
	}

	// The palette's command opens the same menu.
	show(s, tt, "/")
	for _, cmd := range s.commands() {
		if cmd.id == "accounts.switchYouTube" {
			cmd.run()
		}
	}
	tt.Frame()
	tt.Frame()
	if !tt.HasText("Ada Records") || !s.youtubeMenu().Peek() {
		t.Errorf("the command doesn't open the menu: %q", tt.Texts())
	}

	// Signed out, neither shows.
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true}
	drain(s)
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find("Switch YouTube Music account"); ok || tt.HasText("Ada Records") {
		t.Error("the picture shows signed out")
	}
	for _, cmd := range s.commands() {
		if cmd.id == "accounts.switchYouTube" {
			t.Error("the command is offered signed out")
		}
	}
}
