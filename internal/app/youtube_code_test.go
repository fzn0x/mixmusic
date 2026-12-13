package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/youtube"
	"github.com/fzn0x/mixmusic/locales"
)

// codeGoogle is g, with Google's device flow and token endpoint besides:
// the code it gives is allowed at once, as Ana, whose requests carry the
// access token.
func codeGoogle(g *fakeGoogle) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/device/code":
			if r.FormValue("client_id") != "id.apps" {
				w.WriteHeader(http.StatusUnauthorized)
				json.NewEncoder(w).Encode(map[string]string{"error": "invalid_client"})
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"device_code": "dev", "user_code": "WXYZ-1234",
				"verification_url": "https://www.google.com/device", "expires_in": 1800, "interval": 1})
		case r.URL.Path == "/token":
			if r.FormValue("client_secret") != "shh" {
				w.WriteHeader(http.StatusUnauthorized)
				json.NewEncoder(w).Encode(map[string]string{"error": "invalid_client"})
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"access_token": "acc", "refresh_token": "ref", "expires_in": 3600})
		case r.Header.Get("Authorization") == "Bearer acc":
			if r.Header.Get("Cookie") != "" {
				http.Error(w, "a cookie went with the token", http.StatusBadRequest)
				return
			}
			answerMenu(w, "Ana", "@ana")
		default:
			g.answer(w, r)
		}
	}
}

// TestYouTubeCodeSignIn signs in by a code (#1216): the session joins those
// kept, beside one of a browser's, and the next code asks with its client.
func TestYouTubeCodeSignIn(t *testing.T) {
	g := newFakeGoogle()
	g.add("bob-sid", bob)
	a, _ := cookieApp(t, codeGoogle(g))
	a.youtube.DeviceCodeURL, a.youtube.TokenURL = a.youtube.BaseURL+"/device/code", a.youtube.BaseURL+"/token"
	s := &Accounts{a}
	ctx := context.Background()
	signInAs(t, s, "bob-sid")
	if id, secret := s.YouTubeCodeClient(); id != "" || secret != "" {
		t.Errorf("a browser's session has a client: %q %q", id, secret)
	}

	code, err := s.YouTubeCode(ctx, "id.apps", "shh")
	if err != nil {
		t.Fatal(err)
	}
	if code.Code != "WXYZ-1234" || code.URL != "https://www.google.com/device" || code.Expires.IsZero() {
		t.Errorf("code = %+v", code)
	}
	if _, err := s.YouTubeCodeSignIn(ctx, code); err != nil {
		t.Fatal(err)
	}
	if !a.youtube.CodeSigned() {
		t.Fatal("not signed in by the code")
	}
	acct := a.youtubeAccount(ctx)
	if !acct.SignedIn || acct.Account == nil || acct.Account.Name != "Ana" || len(acct.Sessions) != 2 {
		t.Errorf("account = %+v", acct)
	}
	if id, secret := s.YouTubeCodeClient(); id != "id.apps" || secret != "shh" {
		t.Errorf("the next code asks with %q %q", id, secret)
	}
	// Kept on disk as the others, encrypted, and the one in use.
	if ids := keptIDs(t, a); len(ids) != 2 || ids[0] != "bob-sid" || ids[1] != "*" {
		t.Errorf("kept %q", ids)
	}
	a.youtubeStore.cached = nil
	kept, err := a.youtubeStore.Load()
	if err != nil {
		t.Fatal(err)
	}
	if oc, ok := youtube.CodeClient(kept.list[1].cookies); !ok || oc.ID != "id.apps" || kept.list[1].name != "Ana" {
		t.Errorf("kept %+v", kept.list[1])
	}

	// The same account's code again takes the place of its session.
	code, err = s.YouTubeCode(ctx, "id.apps", "shh")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.YouTubeCodeSignIn(ctx, code); err != nil {
		t.Fatal(err)
	}
	if ids := keptIDs(t, a); len(ids) != 2 {
		t.Errorf("kept %q", ids)
	}
}

// TestYouTubeCodeErrors words what ends a sign-in by a code.
func TestYouTubeCodeErrors(t *testing.T) {
	g := newFakeGoogle()
	a, _ := cookieApp(t, codeGoogle(g))
	a.youtube.DeviceCodeURL, a.youtube.TokenURL = a.youtube.BaseURL+"/device/code", a.youtube.BaseURL+"/token"
	s := &Accounts{a}
	if _, err := s.YouTubeCode(context.Background(), "other", "shh"); ErrorWords(err) != locales.AccountSettingsYouTubeCodeBadClient() {
		t.Errorf("an unknown client: %v", err)
	}
	if _, err := s.YouTubeCodeSignIn(context.Background(), YouTubeCode{}); err == nil {
		t.Error("waited for no code")
	}
	for err, want := range map[error]string{
		youtube.ErrCodeDenied:  locales.AccountSettingsYouTubeCodeDenied(),
		youtube.ErrCodeExpired: locales.AccountSettingsYouTubeCodeExpired(),
		&youtube.OAuthError{Status: 401, Code: "unauthorized_client"}: locales.AccountSettingsYouTubeCodeBadClient(),
	} {
		if got := ErrorWords(codeError(err)); got != want {
			t.Errorf("%v: %q", err, got)
		}
	}
	other := codeError(errors.New("no network"))
	if got := ErrorWords(other); !strings.Contains(got, "no network") {
		t.Errorf("another error: %q", got)
	}
	if !errors.Is(codeError(context.Canceled), context.Canceled) {
		t.Error("a cancelled wait is worded")
	}
}
