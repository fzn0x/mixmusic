package spotify

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// TestClientOff acts signed out while Spotify is off (#951): it asks
// Spotify nothing, and the sign-in it kept works once it's on again.
func TestClientOff(t *testing.T) {
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		w.Write([]byte(`{"id": "me"}`))
	}))
	defer srv.Close()
	c := testClient(t, srv)
	c.SetToken(Token{AccessToken: "ACCESS", RefreshToken: "REFRESH", Scope: "user-library-read"})
	c.SetOff(true)
	if c.SignedIn() || c.Granted("user-library-read") || c.IsWebSession() {
		t.Error("off, the client acts signed in")
	}
	var me struct{ ID string }
	if err := c.get(context.Background(), "/me", nil, &me); !errors.Is(err, ErrNotSignedIn) {
		t.Errorf("off, asking Spotify gives %v", err)
	}
	if _, err := c.AccessToken(context.Background()); !errors.Is(err, ErrNotSignedIn) {
		t.Errorf("off, the access token comes with %v", err)
	}
	if n := asked.Load(); n != 0 {
		t.Errorf("off, Spotify was asked %d times", n)
	}
	c.SetOff(false)
	if !c.SignedIn() || !c.Granted("user-library-read") {
		t.Error("on again, the sign-in is gone")
	}
	if err := c.get(context.Background(), "/me", nil, &me); err != nil || me.ID != "me" {
		t.Errorf("on again, me = %+v, %v", me, err)
	}
}
