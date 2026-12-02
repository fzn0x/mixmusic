package youtube

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestClientOff asks as a visitor while YouTube Music is off (#951): it
// signs nothing and keeps nothing YouTube sets, and the session it kept
// signs again once it's on.
func TestClientOff(t *testing.T) {
	var got http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
		http.SetCookie(w, &http.Cookie{Name: "SIDCC", Value: "fresh", Path: "/"})
		w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	c := New()
	c.BaseURL = srv.URL
	c.SetCookies(session)
	reported := 0
	c.OnCookies = func([]*http.Cookie) { reported++ }
	c.SetOff(true)
	if c.SignedIn() || c.Premium() {
		t.Error("off, the client acts signed in")
	}
	if _, err := c.call(context.Background(), "browse", nil, nil); err != nil {
		t.Fatal(err)
	}
	if got.Get("Cookie") != "" || got.Get("Authorization") != "" || got.Get("X-Goog-AuthUser") != "" {
		t.Errorf("off, sent %q, %q, %q", got.Get("Cookie"), got.Get("Authorization"), got.Get("X-Goog-AuthUser"))
	}
	if reported != 0 || len(c.Cookies()) != len(session) {
		t.Errorf("off, the session changed: %d reports, %v", reported, c.Cookies())
	}
	c.SetOff(false)
	if !c.SignedIn() {
		t.Fatal("on again, the session is gone")
	}
	if _, err := c.call(context.Background(), "browse", nil, nil); err != nil {
		t.Fatal(err)
	}
	if got.Get("Cookie") == "" || got.Get("Authorization") == "" {
		t.Errorf("on again, sent %q and %q", got.Get("Cookie"), got.Get("Authorization"))
	}
}
