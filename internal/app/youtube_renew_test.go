package app

import (
	"context"
	"slices"
	"testing"
)

// jarOf is a cookies.txt of YouTube holding the session of sapisid.
func jarOf(sapisid string) string {
	return ".youtube.com\tTRUE\t/\tTRUE\t0\tSAPISID\t" + sapisid + "\n"
}

// endInUse has YouTube end the session in use, of sapisid, as a request
// finds it: the client rejects it.
func endInUse(t *testing.T, a *App, g *fakeGoogle, sapisid string) {
	t.Helper()
	g.end(sapisid)
	if _, err := a.youtube.Account(context.Background()); err == nil {
		t.Fatal("an ended session read its account")
	}
}

// TestRenewImportedSession reads an imported session again from its
// browser and profile, once YouTube ended it, once and with no click: kept
// as the same account, by its address, at its index in the browser now,
// and the channel it used; or, of another account, not kept, the session
// left ended.
func TestRenewImportedSession(t *testing.T) {
	g := newFakeGoogle()
	g.add("a", ada)
	a, s := googleApp(t, g)
	ctx := context.Background()
	browsers := fakeExport(t, jarOf("a"), false, nil)
	if _, err := s.YouTubeImportCookies(ctx, "firefox", " work "); err != nil {
		t.Fatal(err)
	}
	if err := a.useYouTubeAccount("", 0, ada.channels["Ada Records"]); err != nil {
		t.Fatal(err)
	}
	if st := a.knownAccountsStatus().YouTube; len(st.Sessions) != 1 || st.Sessions[0].Browser != "Firefox" {
		t.Errorf("sessions %+v", st.Sessions)
	}

	// The browser has Ada second now.
	g.add("a2", bob, ada)
	fakeExport(t, jarOf("a2"), false, nil)
	endInUse(t, a, g, "a")
	until(t, "the session read again", func() bool { return signedWith(a) == "a2" })
	if a.youtube.AuthUser() != 1 || a.youtube.Channel() != ada.channels["Ada Records"] || a.youtube.Rejected() {
		t.Errorf("as account %d, channel %q, rejected %v", a.youtube.AuthUser(), a.youtube.Channel(), a.youtube.Rejected())
	}
	kept, err := loadInUse(a.youtubeStore)
	if err != nil || kept.browser != "firefox" || kept.profile != "work" || kept.authUser != 1 || kept.channel != ada.channels["Ada Records"] {
		t.Errorf("kept %+v, %v", kept, err)
	}
	if !slices.Equal(*browsers, []string{"firefox:work::none"}) {
		t.Errorf("the import read %q", *browsers)
	}
	until(t, "the session no longer ended", func() bool { return !a.youtubeEnded(kept.id) })

	// Ended again, the browser holds another account: not kept, once.
	g.add("x", bob)
	again := fakeExport(t, jarOf("x"), false, nil)
	endInUse(t, a, g, "a2")
	until(t, "the browser read again", func() bool { return len(*again) == 1 })
	until(t, "the session ended", func() bool { return a.youtubeEnded(kept.id) })
	a.youtube.Account(ctx)
	if signedWith(a) != "a2" || !a.youtube.Rejected() {
		t.Errorf("signed in with %q, rejected %v", signedWith(a), a.youtube.Rejected())
	}
	a.youtubeSessionEnded(kept.id)
	if len(*again) != 1 {
		t.Errorf("the browser was read %d times", len(*again))
	}
}

// TestRenewAsksFirst asks before it reads a browser made from Chromium
// again on macOS, whose Keychain may ask for the user's password, and
// reads it once the user says yes.
func TestRenewAsksFirst(t *testing.T) {
	saved := renewOS
	renewOS = "darwin"
	t.Cleanup(func() { renewOS = saved })
	g := newFakeGoogle()
	g.add("a", ada)
	a, s := googleApp(t, g)
	ctx := context.Background()
	fakeExport(t, jarOf("a"), false, nil)
	if _, err := s.YouTubeImportCookies(ctx, "chrome", ""); err != nil {
		t.Fatal(err)
	}
	g.add("a2", ada)
	browsers := fakeExport(t, jarOf("a2"), false, nil)
	endInUse(t, a, g, "a")
	until(t, "the session ended", func() bool { return a.youtubeEnded(a.youtubeSessionsNow().current) })
	st := a.knownAccountsStatus().YouTube
	if len(st.Sessions) != 1 || !st.Sessions[0].AsksRenew || !st.Sessions[0].Ended || len(*browsers) != 0 {
		t.Fatalf("sessions %+v, the browser read %d times", st.Sessions, len(*browsers))
	}
	if err := s.YouTubeRenew(ctx, st.Sessions[0].ID); err != nil {
		t.Fatal(err)
	}
	if signedWith(a) != "a2" || a.youtube.Rejected() || len(*browsers) != 1 {
		t.Errorf("signed in with %q, rejected %v, the browser read %d times", signedWith(a), a.youtube.Rejected(), len(*browsers))
	}
	if st := a.knownAccountsStatus().YouTube; st.Sessions[0].AsksRenew || st.Sessions[0].Ended {
		t.Errorf("sessions %+v", st.Sessions)
	}
	for goos, want := range map[string]bool{"darwin": true, "windows": false, "linux": false} {
		if asksRenewal(goos, "edge") != want {
			t.Errorf("%s asks for Edge: %v", goos, !want)
		}
	}
	if asksRenewal("darwin", "firefox") || asksRenewal("darwin", "safari") {
		t.Error("asks for Firefox or Safari")
	}
}
