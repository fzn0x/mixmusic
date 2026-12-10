package app

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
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
	for name, page := range acct.channels {
		if r.Header.Get("X-Goog-PageId") == page {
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
	if err := a.useYouTubeAccount(0, ada.channels["Ada Records"]); err != nil {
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
