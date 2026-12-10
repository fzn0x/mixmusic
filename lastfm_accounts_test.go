package main

import (
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
)

// TestLastfmAccountTexts say how many scrobbles wait wherever the user
// chooses what becomes of them.
func TestLastfmAccountTexts(t *testing.T) {
	none := app.LastfmAccount{Connected: true, Name: "ann"}
	two := app.LastfmAccount{Connected: true, Name: "ann", Waiting: 2, Other: "bo"}
	one := app.LastfmAccount{Connected: true, Name: "ann", Waiting: 1}
	for _, c := range []struct {
		name, got, want string
	}{
		{"expired, none waiting", lastfmExpiredText(none), "Connect again to go on scrobbling."},
		{"expired, one", lastfmExpiredText(one), "1 scrobble waits to be sent."},
		{"expired, two", lastfmExpiredText(two), "2 scrobbles wait to be sent."},
		{"disconnect, none", lastfmDisconnectText(none), "your scrobbles stay on Last.fm."},
		{"disconnect, two", lastfmDisconnectText(two), "2 scrobbles not sent yet will be dropped."},
		{"other user", lastfmOtherText(two), "2 scrobbles were heard as ann"},
		{"other user's name", lastfmOtherText(two), "bo's profile"},
	} {
		if !strings.Contains(c.got, c.want) {
			t.Errorf("%s: %q lacks %q", c.name, c.got, c.want)
		}
	}
	if got := lastfmDisconnectText(none); strings.Contains(got, "dropped") {
		t.Errorf("disconnect with none waiting: %q", got)
	}
}

// TestLastfmWaitingAndLoves says how many scrobbles wait under Scrobbling
// as, and offers Send likes as loves.
func TestLastfmWaitingAndLoves(t *testing.T) {
	_, texts := showAccounts(t, app.AccountsStatus{Lastfm: app.LastfmAccount{Connected: true, Name: "ann", Waiting: 4}})
	got := texts()
	for _, want := range []string{"Scrobbling as ann", "4 scrobbles wait to be sent, and will go once Last.fm answers.", "Send likes as loves", "A like loves the song on Last.fm"} {
		if !strings.Contains(got, want) {
			t.Errorf("the Last.fm group lacks %q: %q", want, got)
		}
	}
	_, texts = showAccounts(t, app.AccountsStatus{Lastfm: app.LastfmAccount{Connected: true, Name: "ann", Waiting: 4, Expired: true}})
	if got := texts(); strings.Contains(got, "will go once") || !strings.Contains(got, "4 scrobbles wait to be sent.") {
		t.Errorf("expired: %q", got)
	}
}

// TestLastfmNowPlayingRow offers the switch of the now-playing update beside
// Scrobble to Last.fm, on at first (#682).
func TestLastfmNowPlayingRow(t *testing.T) {
	s, texts := showAccounts(t, app.AccountsStatus{Lastfm: app.LastfmAccount{Connected: true, Name: "ann"}})
	got := texts()
	for _, want := range []string{"Scrobble to Last.fm", "Now playing", "Show what plays now on Last.fm"} {
		if !strings.Contains(got, want) {
			t.Errorf("the Last.fm group lacks %q: %q", want, got)
		}
	}
	if !s.set.LastfmNowPlaying {
		t.Fatal("a new install doesn't show what plays now on Last.fm")
	}
}

// TestLastfmFormGuide walks the user through making a Last.fm API account:
// the steps, with the page to open and where the key and secret show.
func TestLastfmFormGuide(t *testing.T) {
	_, texts := showAccounts(t, app.AccountsStatus{})
	got := texts()
	for _, want := range []string{
		"Open last.fm/api/account/create, sign in", "Leave Callback URL empty", "only Last.fm Pro members", "ListenBrainz and Libre.fm scrobble for free",
		"lists them again on last.fm/api/accounts", "fills both boxes", "Approve MixMusic on the page",
		"Open Last.fm's API page", "API key", "Shared secret",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the Last.fm form lacks %q: %q", want, got)
		}
	}
}
