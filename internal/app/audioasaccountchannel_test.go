package app

import (
	"context"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

// TestAudioAsAccountDataSyncID tells yt-dlp the data sync ID of the brand
// channel chosen, as the account list names it, asking the list once for
// it, and "" for the account itself, without asking.
func TestAudioAsAccountDataSyncID(t *testing.T) {
	var lists atomic.Int32
	list := func(syncID string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if !strings.HasSuffix(r.URL.Path, "/accounts_list") {
				answerMenu(w, "Ada", "@ada")
				return
			}
			lists.Add(1)
			token := `{"pageIdToken":{"pageId":"` + recordsPage + `"}}`
			if syncID != "" {
				token += `,{"datasyncIdToken":{"datasyncIdToken":"` + syncID + `"}}`
			}
			w.Write([]byte(`{"actions":[{"getMultiPageMenuAction":{"menu":{"multiPageMenuRenderer":{"sections":[
				{"accountSectionListRenderer":{"contents":[{"accountItemSectionRenderer":{"contents":[
					{"accountItem":{"accountName":{"simpleText":"Ada"},
						"serviceEndpoint":{"selectActiveIdentityEndpoint":{"supportedTokens":[{"datasyncIdToken":{"datasyncIdToken":"100000000000000000001||"}}]}}}},
					{"accountItem":{"accountName":{"simpleText":"Ada Records"},
						"serviceEndpoint":{"selectActiveIdentityEndpoint":{"supportedTokens":[` + token + `]}}}}
				]}}]}}
			]}}}}]}`))
		}
	}
	ctx := context.Background()
	for name, tc := range map[string]struct {
		syncID, want string
		fails        bool
	}{
		"a channel":              {recordsPage + "||100000000000000000001", recordsPage + "||100000000000000000001", false},
		"no data sync ID":        {"", "", true},
		"another channel's":      {"222222222222222222222||100000000000000000001", "", true},
		"the account's, no pair": {"100000000000000000001||", "", true},
	} {
		a, _ := cookieApp(t, list(tc.syncID))
		if _, err := (&Accounts{a}).YouTubePasteCookies(ctx, "SAPISID=pasted"); err != nil {
			t.Fatal(err)
		}
		// Signing in read the list once, for the session's accounts.
		lists.Store(0)
		if id, err := a.audioAsAccountDataSyncID(ctx); id != "" || err != nil || lists.Load() != 0 {
			t.Errorf("%s, the account itself: %q, %v after %d lists", name, id, err, lists.Load())
		}
		a.youtube.SetAccount(0, recordsPage)
		for range 2 {
			id, err := a.audioAsAccountDataSyncID(ctx)
			if id != tc.want || (err != nil) != tc.fails {
				t.Errorf("%s: %q, %v, want %q, failing %v", name, id, err, tc.want, tc.fails)
			}
		}
		if want := map[bool]int32{false: 1, true: 2}[tc.fails]; lists.Load() != want {
			t.Errorf("%s: the list was asked %d times, want %d", name, lists.Load(), want)
		}
	}
}

// TestAudioAsAccountDataSyncIDWithoutTheList has no data sync ID when the
// account list can't be read: the stream is found signed out.
func TestAudioAsAccountDataSyncIDWithoutTheList(t *testing.T) {
	a, _ := cookieApp(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/accounts_list") {
			http.Error(w, "no", http.StatusInternalServerError)
			return
		}
		answerMenu(w, "Ada", "@ada")
	})
	if _, err := (&Accounts{a}).YouTubePasteCookies(context.Background(), "SAPISID=pasted"); err != nil {
		t.Fatal(err)
	}
	a.youtube.SetAccount(0, recordsPage)
	if id, err := a.audioAsAccountDataSyncID(context.Background()); id != "" || err == nil {
		t.Errorf("%q, %v", id, err)
	}
}

// TestYouTubeAccountTellsTheGoogleAccount tells which Google account of
// the session MixMusic uses, for Settings › Playback to say that
// Play audio as your account asks as the first only, and wires the
// resolver to the data sync ID.
func TestYouTubeAccountTellsTheGoogleAccount(t *testing.T) {
	a, _ := cookieApp(t, premiumMenu(true))
	if a.resolver.DataSyncID == nil {
		t.Fatal("the resolver isn't told the channel")
	}
	if _, err := (&Accounts{a}).YouTubePasteCookies(context.Background(), "SAPISID=pasted"); err != nil {
		t.Fatal(err)
	}
	if got := a.youtubeAccount(context.Background()).AuthUser; got != 0 {
		t.Errorf("first account: %d", got)
	}
	a.youtube.SetAuthUser(1)
	if got := a.youtubeAccount(context.Background()).AuthUser; got != 1 {
		t.Errorf("second account: %d", got)
	}
}
