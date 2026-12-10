package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/fzn0x/mixmusic/internal/youtube"
)

// fakeAccount is a Google account of a session fakeGoogle answers for,
// with the brand channels it manages, by name and page ID.
type fakeAccount struct {
	name, email string
	channels    map[string]string
}

// fakeGoogle answers as YouTube Music does for sessions of Google, which
// it tells apart by their SAPISID cookies: each reaches its accounts, of
// index 0, 1… A session it doesn't know, or one it ended, is answered as
// signed out.
type fakeGoogle struct {
	mu       sync.Mutex
	sessions map[string][]fakeAccount
	ended    map[string]bool
	// asked counts the requests of each session.
	asked map[string]int
	// asAccount has YouTube Music answer as the account itself, whatever
	// brand channel is asked.
	asAccount bool
}

func newFakeGoogle() *fakeGoogle {
	return &fakeGoogle{sessions: map[string][]fakeAccount{}, ended: map[string]bool{}, asked: map[string]int{}}
}

// add makes a session of SAPISID sapisid, reaching accounts.
func (g *fakeGoogle) add(sapisid string, accounts ...fakeAccount) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.sessions[sapisid] = accounts
	delete(g.ended, sapisid)
}

// end has YouTube end the session of sapisid.
func (g *fakeGoogle) end(sapisid string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.ended[sapisid] = true
}

func (g *fakeGoogle) answer(w http.ResponseWriter, r *http.Request) {
	sapisid := ""
	if c, err := r.Cookie("SAPISID"); err == nil {
		sapisid = c.Value
	}
	g.mu.Lock()
	accounts, ok := g.sessions[sapisid]
	ended := g.ended[sapisid]
	g.asked[sapisid]++
	g.mu.Unlock()
	signedOut := `{"responseContext":{"serviceTrackingParams":[{"params":[{"key":"logged_in","value":"0"}]}]}}`
	if !ok || ended {
		w.Write([]byte(signedOut))
		return
	}
	if strings.HasSuffix(r.URL.Path, "/accounts_list") {
		json.NewEncoder(w).Encode(fakeAccountsList(accounts))
		return
	}
	user, _ := strconv.Atoi(r.Header.Get("X-Goog-AuthUser"))
	if user >= len(accounts) {
		w.Write([]byte(signedOut))
		return
	}
	acct := accounts[user]
	g.mu.Lock()
	asAccount := g.asAccount
	g.mu.Unlock()
	for name, page := range acct.channels {
		if r.Header.Get("X-Goog-PageId") == page && !asAccount {
			answerMenu(w, name, "")
			return
		}
	}
	answerMenu(w, acct.name, "")
}

// fakeAccountsList is the list of the channels of a session reaching
// accounts, as YouTube's website answers it: a section of each account,
// headed by its address, with the account and its brand channels.
func fakeAccountsList(accounts []fakeAccount) any {
	var sections []any
	for i, acct := range accounts {
		link := "/signin?authuser=" + strconv.Itoa(i)
		items := []any{map[string]any{"accountItem": map[string]any{
			"accountName":  map[string]any{"simpleText": acct.name},
			"accountPhoto": map[string]any{"thumbnails": []any{map[string]any{"url": "https://yt3.example/" + acct.email}}},
			"serviceEndpoint": map[string]any{"selectActiveIdentityEndpoint": map[string]any{"supportedTokens": []any{
				map[string]any{"accountSigninToken": map[string]any{"signinUrl": link}}}}},
		}}}
		var names []string
		for name := range acct.channels {
			names = append(names, name)
		}
		slices.Sort(names)
		for _, name := range names {
			items = append(items, map[string]any{"accountItem": map[string]any{
				"accountName": map[string]any{"simpleText": name},
				"serviceEndpoint": map[string]any{"selectActiveIdentityEndpoint": map[string]any{"supportedTokens": []any{
					map[string]any{"pageIdToken": map[string]any{"pageId": acct.channels[name]}},
					map[string]any{"accountSigninToken": map[string]any{"signinUrl": link + "&pageid=" + acct.channels[name]}}}}},
			}})
		}
		sections = append(sections, map[string]any{"accountSectionListRenderer": map[string]any{
			"header":   map[string]any{"googleAccountHeaderRenderer": map[string]any{"email": map[string]any{"simpleText": acct.email}}},
			"contents": []any{map[string]any{"accountItemSectionRenderer": map[string]any{"contents": items}}},
		}})
	}
	return map[string]any{"actions": []any{map[string]any{"getMultiPageMenuAction": map[string]any{"menu": map[string]any{
		"multiPageMenuRenderer": map[string]any{"sections": sections}}}}}}
}

var (
	ada = fakeAccount{name: "Ada", email: "ada@example.com", channels: map[string]string{"Ada Records": "111111111111111111111"}}
	bob = fakeAccount{name: "Bob", email: "bob@example.com"}
	cy  = fakeAccount{name: "Cy", email: "cy@example.com"}
)

// googleApp is an app whose YouTube Music is g.
func googleApp(t *testing.T, g *fakeGoogle) (*App, *Accounts) {
	t.Helper()
	a, _ := cookieApp(t, g.answer)
	return a, &Accounts{a}
}

// signInAs signs a in with the session of sapisid, pasted.
func signInAs(t *testing.T, s *Accounts, sapisid string) {
	t.Helper()
	if _, err := s.YouTubePasteCookies(context.Background(), "SAPISID="+sapisid); err != nil {
		t.Fatalf("signing in with %s: %v", sapisid, err)
	}
}

// keptIDs are the sessions a keeps on disk, by the SAPISID of each, the
// one in use marked with a star.
func keptIDs(t *testing.T, a *App) []string {
	t.Helper()
	a.youtubeStore.cached = nil
	kept, err := a.youtubeStore.Load()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, s := range kept.list {
		id := ""
		for _, c := range s.cookies {
			if c.Name == "SAPISID" {
				id = c.Value
			}
		}
		if s.id == kept.current {
			id += "*"
		}
		out = append(out, id)
	}
	return out
}

// signedWith is the SAPISID the client signs in with.
func signedWith(a *App) string {
	for _, c := range a.youtube.Cookies() {
		if c.Name == "SAPISID" {
			return c.Value
		}
	}
	return ""
}

// TestAddAccount keeps each new session beside the others, as the one
// used, in the place of a session that uses one of the accounts it
// reaches; a session YouTube Music refuses changes nothing.
func TestAddAccount(t *testing.T) {
	g := newFakeGoogle()
	g.add("a", ada)
	g.add("b", bob, cy)
	a, s := googleApp(t, g)
	signInAs(t, s, "a")
	signInAs(t, s, "b")
	if got := keptIDs(t, a); !slices.Equal(got, []string{"a", "b*"}) {
		t.Errorf("kept %q", got)
	}
	if signedWith(a) != "b" || a.youtube.AuthUser() != 0 {
		t.Errorf("signed in with %q as account %d", signedWith(a), a.youtube.AuthUser())
	}
	if session, _ := a.youtubeSessionsNow().inUse(); session.name != "Bob" || session.email != "bob@example.com" {
		t.Errorf("the session in use is named %q, %q", session.name, session.email)
	}

	// Refused, a session changes nothing.
	if _, err := s.YouTubePasteCookies(context.Background(), "SAPISID=stale"); err == nil {
		t.Fatal("a session YouTube Music refuses signed in")
	}
	if got := keptIDs(t, a); !slices.Equal(got, []string{"a", "b*"}) || signedWith(a) != "b" || a.youtube.Rejected() {
		t.Errorf("after a refusal: kept %q, signed in with %q, rejected %v", got, signedWith(a), a.youtube.Rejected())
	}

	// Ada signed in again, in a session that reaches Cy too: it takes the
	// place of the session that used Ada, and of the one that used Bob
	// alone, which it doesn't reach, none.
	g.add("a2", cy, ada)
	signInAs(t, s, "a2")
	if got := keptIDs(t, a); !slices.Equal(got, []string{"b", "a2*"}) {
		t.Errorf("kept %q", got)
	}
}

// TestAddAccountGoesOn goes on as the account and channel the session in
// use used, once a session of that account takes its place: by its
// address, at its index in the new session.
func TestAddAccountGoesOn(t *testing.T) {
	g := newFakeGoogle()
	g.add("a", ada)
	a, s := googleApp(t, g)
	signInAs(t, s, "a")
	ctx := context.Background()
	if err := a.useYouTubeAccount("", 0, ada.channels["Ada Records"]); err != nil {
		t.Fatal(err)
	}
	g.add("a2", bob, ada)
	signInAs(t, s, "a2")
	if signedWith(a) != "a2" || a.youtube.AuthUser() != 1 || a.youtube.Channel() != ada.channels["Ada Records"] {
		t.Errorf("signed in with %q as account %d, channel %q", signedWith(a), a.youtube.AuthUser(), a.youtube.Channel())
	}
	if st := a.accountsStatus(ctx); st.YouTube.Account == nil || st.YouTube.Account.Name != "Ada Records" {
		t.Errorf("using %+v", st.YouTube.Account)
	}
}

// rowNames names the rows of the Account and channel list, as "Ada Records
// (a)" for the channel of the session a, "*" after the one used, "!"
// after those of an ended session.
func rowNames(t *testing.T, a *App, list []YouTubeChannel) []string {
	t.Helper()
	kept := a.youtubeSessionsNow()
	var out []string
	for _, ch := range list {
		i := kept.index(ch.Session)
		if i < 0 {
			t.Fatalf("a row of no session kept: %+v", ch)
		}
		id := ""
		for _, c := range kept.list[i].cookies {
			if c.Name == "SAPISID" {
				id = c.Value
			}
		}
		name := ch.Name + " (" + id + ")"
		if ch.Current {
			name += "*"
		}
		if ch.Ended {
			name += "!"
		}
		out = append(out, name)
	}
	return out
}

// TestSwitchSessions lists the accounts and channels of every session,
// grouped by address, and switches to one of another session at once, with
// the way back a brand channel's switch has; a session YouTube ends is
// marked on its row, and the others go on.
func TestSwitchSessions(t *testing.T) {
	g := newFakeGoogle()
	g.add("a", ada)
	g.add("b", bob, cy)
	a, s := googleApp(t, g)
	ctx := context.Background()
	signInAs(t, s, "a")
	signInAs(t, s, "b")
	list, err := s.YouTubeChannels(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := rowNames(t, a, list); !slices.Equal(got, []string{"Ada (a)", "Ada Records (a)", "Bob (b)*", "Cy (b)"}) {
		t.Errorf("rows %q", got)
	}

	if _, err := s.SetYouTubeChannel(ctx, channelNamed(t, list, "Ada Records")); err != nil {
		t.Fatal(err)
	}
	if signedWith(a) != "a" || a.youtube.AuthUser() != 0 || a.youtube.Channel() != ada.channels["Ada Records"] {
		t.Errorf("signed in with %q as account %d, channel %q", signedWith(a), a.youtube.AuthUser(), a.youtube.Channel())
	}
	if got := keptIDs(t, a); !slices.Equal(got, []string{"a*", "b"}) || keptChannel(t, a) != ada.channels["Ada Records"] {
		t.Errorf("kept %q, channel %q", got, keptChannel(t, a))
	}
	if st := a.accountsStatus(ctx); st.YouTube.Account == nil || st.YouTube.Account.Name != "Ada Records" {
		t.Errorf("using %+v", st.YouTube.Account)
	}

	// Back to Bob, then to Ada Records again, which YouTube Music answers
	// as Ada now: Bob it is.
	list, _ = s.YouTubeChannels(ctx)
	if _, err := s.SetYouTubeChannel(ctx, channelNamed(t, list, "Bob")); err != nil {
		t.Fatal(err)
	}
	g.mu.Lock()
	g.asAccount = true
	g.mu.Unlock()
	list, _ = s.YouTubeChannels(ctx)
	if _, err := s.SetYouTubeChannel(ctx, channelNamed(t, list, "Ada Records")); err == nil || !strings.Contains(err.Error(), "goes on as before") {
		t.Errorf("a channel YouTube Music answers as its account gave %v", err)
	}
	if signedWith(a) != "b" || a.youtube.AuthUser() != 0 || a.youtube.Channel() != "" {
		t.Errorf("back with %q as account %d, channel %q", signedWith(a), a.youtube.AuthUser(), a.youtube.Channel())
	}
	g.mu.Lock()
	g.asAccount = false
	g.mu.Unlock()

	// YouTube ends the session a: its row is marked, the one it used, and
	// can't be chosen; the session in use goes on.
	if _, err := s.SetYouTubeChannel(ctx, channelNamed(t, list, "Ada Records")); err != nil {
		t.Fatal(err)
	}
	list, _ = s.YouTubeChannels(ctx)
	if _, err := s.SetYouTubeChannel(ctx, channelNamed(t, list, "Bob")); err != nil {
		t.Fatal(err)
	}
	g.end("a")
	list, err = s.YouTubeChannels(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := rowNames(t, a, list); !slices.Equal(got, []string{"Ada Records (a)!", "Bob (b)*", "Cy (b)"}) {
		t.Errorf("rows %q", got)
	}
	if _, err := s.SetYouTubeChannel(ctx, channelNamed(t, list, "Ada Records")); !errors.Is(err, youtube.ErrSessionRejected) {
		t.Errorf("chose an ended session's channel: %v", err)
	}
	if signedWith(a) != "b" || a.youtube.Rejected() {
		t.Errorf("signed in with %q, rejected %v", signedWith(a), a.youtube.Rejected())
	}
}

// TestSessionInUseEnds marks the session in use once YouTube ends it, on
// its row, while the others stay listed, to switch to.
func TestSessionInUseEnds(t *testing.T) {
	g := newFakeGoogle()
	g.add("a", ada)
	g.add("b", bob)
	a, s := googleApp(t, g)
	ctx := context.Background()
	signInAs(t, s, "a")
	signInAs(t, s, "b")
	g.end("b")
	if _, err := a.youtube.Account(ctx); err == nil {
		t.Fatal("an ended session read its account")
	}
	until(t, "the session marked ended", func() bool { return a.youtubeEnded(a.youtubeSessionsNow().current) })
	list, err := s.YouTubeChannels(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := rowNames(t, a, list); !slices.Equal(got, []string{"Ada (a)", "Ada Records (a)", "Bob (b)!"}) {
		t.Errorf("rows %q", got)
	}
	if _, err := s.SetYouTubeChannel(ctx, channelNamed(t, list, "Ada")); err != nil {
		t.Fatal(err)
	}
	if signedWith(a) != "a" || a.youtube.Rejected() {
		t.Errorf("signed in with %q, rejected %v", signedWith(a), a.youtube.Rejected())
	}
}

// TestSessionsReachOneAccount lists an account two sessions reach once,
// of the session in use.
func TestSessionsReachOneAccount(t *testing.T) {
	g := newFakeGoogle()
	g.add("b", bob, cy)
	g.add("d", fakeAccount{name: "Dan", email: "dan@example.com"}, cy)
	a, s := googleApp(t, g)
	ctx := context.Background()
	signInAs(t, s, "b")
	signInAs(t, s, "d")
	list, err := s.YouTubeChannels(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := rowNames(t, a, list); !slices.Equal(got, []string{"Bob (b)", "Cy (d)", "Dan (d)*"}) {
		t.Errorf("rows %q", got)
	}
}

// TestSignOutOfOneSession forgets the session signed out of alone: the
// session in use goes to the first of those left, as the account and
// channel it used; the last one signs out of YouTube Music.
func TestSignOutOfOneSession(t *testing.T) {
	g := newFakeGoogle()
	g.add("a", ada)
	g.add("b", bob)
	g.add("c", cy)
	a, s := googleApp(t, g)
	ctx := context.Background()
	signInAs(t, s, "a")
	if err := a.useYouTubeAccount("", 0, ada.channels["Ada Records"]); err != nil {
		t.Fatal(err)
	}
	a.accountsStatus(ctx) // reads the profile, as a switch does
	signInAs(t, s, "b")
	signInAs(t, s, "c")
	st := a.knownAccountsStatus().YouTube
	if len(st.Sessions) != 3 || st.Sessions[0].Name != "Ada Records" || st.Sessions[0].Email != "ada@example.com" || !st.Sessions[2].Current {
		t.Fatalf("sessions %+v", st.Sessions)
	}

	// Not the one in use: it alone goes.
	if err := s.YouTubeSessionLogout(ctx, st.Sessions[1].ID); err != nil {
		t.Fatal(err)
	}
	if got := keptIDs(t, a); !slices.Equal(got, []string{"a", "c*"}) || signedWith(a) != "c" {
		t.Errorf("kept %q, signed in with %q", got, signedWith(a))
	}
	// The one in use: the first left is used, as Ada Records.
	if err := s.YouTubeSessionLogout(ctx, st.Sessions[2].ID); err != nil {
		t.Fatal(err)
	}
	if got := keptIDs(t, a); !slices.Equal(got, []string{"a*"}) || signedWith(a) != "a" || a.youtube.Channel() != ada.channels["Ada Records"] {
		t.Errorf("kept %q, signed in with %q as %q", got, signedWith(a), a.youtube.Channel())
	}
	if st := a.accountsStatus(ctx); st.YouTube.Account == nil || st.YouTube.Account.Name != "Ada Records" {
		t.Errorf("using %+v", st.YouTube.Account)
	}
	// The last: signed out, as Sign out of all does.
	forgot := false
	saved := forgetWindowSession
	forgetWindowSession = func() error { forgot = true; return nil }
	t.Cleanup(func() { forgetWindowSession = saved })
	if err := s.YouTubeSessionLogout(ctx, st.Sessions[0].ID); err != nil || !forgot {
		t.Fatal(err)
	}
	if a.youtube.SignedIn() || len(a.youtubeSessionsNow().list) != 0 {
		t.Error("still signed in after the last session went")
	}
	if _, err := a.youtubeStore.Load(); err == nil {
		t.Error("a session stays on disk")
	}
}
