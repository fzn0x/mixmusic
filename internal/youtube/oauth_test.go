package youtube

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeGoogle is Google's device flow and token endpoint, and YouTube
// Music's, as a test server: the token endpoint answers the device code
// with pending, held times, then the tokens, or with what deny says.
type fakeGoogle struct {
	t   *testing.T
	srv *httptest.Server

	mu       sync.Mutex
	pending  int    // answers of authorization_pending left
	slow     bool   // the first ask is answered slow_down
	deny     string // the error every ask of the device code gets
	refused  string // the error a refresh gets
	expires  int    // expires_in of the access tokens it gives
	refreshs int    // refreshes asked
	asks     int    // asks of the device code
	access   int    // access tokens given
	headers  []http.Header
}

func newFakeGoogle(t *testing.T) *fakeGoogle {
	f := &fakeGoogle{t: t, expires: 3600}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	saved, savedSlow := pollFloor, slowDown
	pollFloor, slowDown = time.Millisecond, time.Millisecond
	t.Cleanup(func() { pollFloor, slowDown = saved, savedSlow })
	return f
}

func (f *fakeGoogle) client() *Client {
	c := New()
	c.BaseURL, c.DeviceCodeURL, c.TokenURL = f.srv.URL, f.srv.URL+"/device/code", f.srv.URL+"/token"
	return c
}

func (f *fakeGoogle) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fail := func(status int, code string) {
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(map[string]string{"error": code, "error_description": "words of " + code})
	}
	switch {
	case r.URL.Path == "/device/code":
		if r.FormValue("client_id") != "id.apps" || r.FormValue("scope") != oauthScope {
			fail(http.StatusUnauthorized, "invalid_client")
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"device_code": "dev-1", "user_code": "ABCD-EFGH",
			"verification_url": "https://www.google.com/device", "expires_in": 1800, "interval": 5})
	case r.URL.Path == "/token" && r.FormValue("grant_type") == "urn:ietf:params:oauth:grant-type:device_code":
		if r.FormValue("device_code") != "dev-1" || r.FormValue("client_id") != "id.apps" || r.FormValue("client_secret") != "shh" {
			fail(http.StatusUnauthorized, "invalid_client")
			return
		}
		f.asks++
		switch {
		case f.deny != "":
			fail(http.StatusForbidden, f.deny)
		case f.slow && f.asks == 1:
			fail(http.StatusForbidden, "slow_down")
		case f.pending > 0:
			f.pending--
			fail(http.StatusPreconditionRequired, "authorization_pending")
		default:
			f.access++
			json.NewEncoder(w).Encode(map[string]any{"access_token": "access-" + string(rune('0'+f.access)),
				"refresh_token": "refresh-1", "expires_in": f.expires, "token_type": "Bearer"})
		}
	case r.URL.Path == "/token" && r.FormValue("grant_type") == "refresh_token":
		f.refreshs++
		if r.FormValue("refresh_token") != "refresh-1" || r.FormValue("client_secret") != "shh" {
			fail(http.StatusBadRequest, "invalid_grant")
			return
		}
		if f.refused != "" {
			fail(http.StatusBadRequest, f.refused)
			return
		}
		f.access++
		json.NewEncoder(w).Encode(map[string]any{"access_token": "access-" + string(rune('0'+f.access)), "expires_in": 3600})
	case strings.HasPrefix(r.URL.Path, "/youtubei/v1/"):
		f.headers = append(f.headers, r.Header.Clone())
		http.SetCookie(w, &http.Cookie{Name: "VISITOR_INFO1_LIVE", Value: "set", Path: "/"})
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			w.Write([]byte(`{}`))
			return
		}
		w.Write([]byte(`{"actions":[{"openPopupAction":{"popup":{"multiPageMenuRenderer":{"header":{"activeAccountHeaderRenderer":{` +
			`"accountName":{"simpleText":"Ana"},"channelHandle":{"simpleText":"@ana"}}}}}}}]}`))
	default:
		f.t.Errorf("unexpected %s %s", r.Method, r.URL)
		http.NotFound(w, r)
	}
}

var codeClient = OAuthClient{ID: "id.apps", Secret: "shh"}

// signIn signs c in by a code of f, as a user allowing it at once.
func (f *fakeGoogle) signIn(t *testing.T, c *Client) []*http.Cookie {
	t.Helper()
	code, err := c.RequestCode(context.Background(), codeClient)
	if err != nil {
		t.Fatal(err)
	}
	code.Interval = 0 // pollFloor's pace
	session, err := c.WaitForSignIn(context.Background(), codeClient, code)
	if err != nil {
		t.Fatal(err)
	}
	return session
}

// TestCodeSignIn signs in by a code as Google's device flow goes: the code
// to show, the asks at Google's pace while the user hasn't allowed it yet,
// slower when Google says so, then the session (#1216).
func TestCodeSignIn(t *testing.T) {
	f := newFakeGoogle(t)
	f.pending, f.slow = 2, true
	c := f.client()
	code, err := c.RequestCode(context.Background(), OAuthClient{ID: " id.apps ", Secret: "shh\n"})
	if err != nil {
		t.Fatal(err)
	}
	if code.UserCode != "ABCD-EFGH" || code.URL != "https://www.google.com/device" || code.Interval != 5*time.Second ||
		time.Until(code.Expires) < 29*time.Minute || code.device != "dev-1" {
		t.Errorf("code = %+v", code)
	}
	code.Interval = 0
	session, err := c.WaitForSignIn(context.Background(), codeClient, code)
	if err != nil {
		t.Fatal(err)
	}
	if f.asks != 4 {
		t.Errorf("asked %d times, want slow_down, two pending and the tokens", f.asks)
	}
	oc, ok := CodeClient(session)
	if !ok || oc != codeClient || !HasSigningCookie(session) || !SameSession(session, CodeSession(codeClient, "refresh-1")) {
		t.Errorf("session = %v", session)
	}
	if SameSession(session, CodeSession(codeClient, "refresh-2")) || SameSession(session, session[1:]) {
		t.Error("another refresh token is the same session")
	}
}

// TestCodeSignInEnds stops waiting for a code the user refused, one that
// ran out, a client Google doesn't know, and a wait the app ended.
func TestCodeSignInEnds(t *testing.T) {
	f := newFakeGoogle(t)
	c := f.client()
	if _, err := c.RequestCode(context.Background(), OAuthClient{ID: "other", Secret: "shh"}); !isOAuth(err, "invalid_client") {
		t.Errorf("an unknown client: %v", err)
	}
	if _, err := c.RequestCode(context.Background(), OAuthClient{ID: "id.apps"}); err == nil {
		t.Error("a code without the client's secret")
	}
	code, err := c.RequestCode(context.Background(), codeClient)
	if err != nil {
		t.Fatal(err)
	}
	code.Interval = 0
	for deny, want := range map[string]error{"access_denied": ErrCodeDenied, "expired_token": ErrCodeExpired} {
		f.mu.Lock()
		f.deny = deny
		f.mu.Unlock()
		if _, err := c.WaitForSignIn(context.Background(), codeClient, code); !errors.Is(err, want) {
			t.Errorf("%s: %v", deny, err)
		}
	}
	f.mu.Lock()
	f.deny = ""
	f.mu.Unlock()
	if _, err := c.WaitForSignIn(context.Background(), OAuthClient{ID: "id.apps", Secret: "wrong"}, code); !isOAuth(err, "invalid_client") {
		t.Errorf("a wrong secret: %v", err)
	}
	gone := code
	gone.Expires = time.Now().Add(-time.Second)
	if _, err := c.WaitForSignIn(context.Background(), codeClient, gone); !errors.Is(err, ErrCodeExpired) {
		t.Errorf("a code past its end: %v", err)
	}
	f.mu.Lock()
	f.pending = 1 << 30
	f.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := c.WaitForSignIn(ctx, codeClient, code); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("an ended wait: %v", err)
	}
}

func isOAuth(err error, code string) bool {
	var oe *OAuthError
	return errors.As(err, &oe) && oe.Code == code
}

// TestCodeSessionSigns signs a code's session's requests with its access
// token alone: no cookie, no SAPISIDHASH, no account's index, and keeps
// none of the cookies YouTube sets in answer.
func TestCodeSessionSigns(t *testing.T) {
	f := newFakeGoogle(t)
	c := f.client()
	session := f.signIn(t, c)
	reported := false
	c.OnCookies = func([]*http.Cookie) { reported = true }
	c.SetCookies(session)
	if !c.SignedIn() || !c.CodeSigned() {
		t.Fatal("not signed in by the code")
	}
	a, err := c.Account(context.Background())
	if err != nil || a.Name != "Ana" {
		t.Fatalf("account = %+v, %v", a, err)
	}
	h := f.headers[len(f.headers)-1]
	if h.Get("Authorization") != "Bearer access-1" || h.Get("X-Goog-Request-Time") == "" {
		t.Errorf("Authorization = %q, X-Goog-Request-Time = %q", h.Get("Authorization"), h.Get("X-Goog-Request-Time"))
	}
	for _, k := range []string{"Cookie", "X-Goog-AuthUser", "X-Goog-PageId"} {
		if h.Get(k) != "" {
			t.Errorf("sent %s: %q", k, h.Get(k))
		}
	}
	if reported || len(c.Cookies()) != 3 {
		t.Errorf("kept YouTube's cookies: %v", c.Cookies())
	}
	if f.refreshs != 0 {
		t.Errorf("renewed a fresh token %d times", f.refreshs)
	}
	// The channels are the account the user allowed, alone.
	chs, err := c.Channels(context.Background())
	if err != nil || len(chs) != 1 || chs[0].Name != "Ana" || chs[0].Handle != "@ana" || !chs[0].Current || chs[0].PageID != "" {
		t.Errorf("channels = %+v, %v", chs, err)
	}
	if a, err := c.UseFirstAccount(context.Background()); err != nil || a.Name != "Ana" || c.AuthUser() != 0 {
		t.Errorf("first account = %+v, %v", a, err)
	}
	// Signed out, nothing carries the token.
	c.SetCookies(nil)
	if _, err := c.call(context.Background(), "browse", nil, nil); err != nil {
		t.Fatal(err)
	}
	if h := f.headers[len(f.headers)-1]; h.Get("Authorization") != "" {
		t.Errorf("signed out, sent %q", h.Get("Authorization"))
	}
}

// TestCodeSessionRenews renews the access token as it ends, once for the
// requests that find it ended at once, and a session kept starts without
// one.
func TestCodeSessionRenews(t *testing.T) {
	f := newFakeGoogle(t)
	f.expires = 30 // inside renewBefore: ended for the requests
	c := f.client()
	c.SetCookies(f.signIn(t, c))
	var wg sync.WaitGroup
	var failed atomic.Int32
	for range 5 {
		wg.Go(func() {
			if _, err := c.Account(context.Background()); err != nil {
				failed.Add(1)
			}
		})
	}
	wg.Wait()
	if failed.Load() != 0 || f.refreshs != 1 {
		t.Errorf("%d failed, %d renewals", failed.Load(), f.refreshs)
	}
	if h := f.headers[len(f.headers)-1]; h.Get("Authorization") != "Bearer access-2" {
		t.Errorf("Authorization = %q", h.Get("Authorization"))
	}
	// The session as the app keeps it: a client of its own renews first.
	fresh := f.client()
	fresh.SetCookies(CodeSession(codeClient, "refresh-1"))
	if _, err := fresh.Account(context.Background()); err != nil {
		t.Fatal(err)
	}
	if f.refreshs != 2 || f.headers[len(f.headers)-1].Get("Authorization") != "Bearer access-3" {
		t.Errorf("%d renewals, Authorization = %q", f.refreshs, f.headers[len(f.headers)-1].Get("Authorization"))
	}
}

// TestCodeSessionTakenBack ends a code's session whose refresh token Google
// refuses, as once the user took the client's access back: YouTube Music
// is asked as a visitor, and the app is told once.
func TestCodeSessionTakenBack(t *testing.T) {
	f := newFakeGoogle(t)
	f.refused = "invalid_grant"
	c := f.client()
	var told atomic.Int32
	c.OnRejected = func() { told.Add(1) }
	c.SetCookies(CodeSession(codeClient, "refresh-1"))
	if _, err := c.Account(context.Background()); !errors.Is(err, ErrSessionRejected) && !errors.Is(err, ErrSignedOut) {
		t.Errorf("account of a session taken back: %v", err)
	}
	if !c.Rejected() {
		t.Error("the session goes on")
	}
	if h := f.headers[len(f.headers)-1]; h.Get("Authorization") != "" {
		t.Errorf("sent %q", h.Get("Authorization"))
	}
	if _, err := c.Account(context.Background()); !errors.Is(err, ErrSessionRejected) {
		t.Errorf("again: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for told.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if n := told.Load(); n != 1 {
		t.Errorf("told %d times", n)
	}
	// A failure of Google's that ends nothing fails the request alone.
	f.mu.Lock()
	f.refused = ""
	f.mu.Unlock()
	down := f.client()
	down.TokenURL = "http://127.0.0.1:1/token"
	down.SetCookies(CodeSession(codeClient, "refresh-1"))
	if _, err := down.call(context.Background(), "browse", nil, nil); err == nil || down.Rejected() {
		t.Errorf("Google unreached: %v, rejected %v", err, down.Rejected())
	}
}
