package main

import (
	"context"
	"slices"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/remote"
	"github.com/fzn0x/mixmusic/locales"
)

// fakeSignIns stands in for remote control's sign-in from a computer
// (#901): the computer that asks, the answers its user gives, the
// computers paired, and the phone's sign-ins from one.
type fakeSignIns struct {
	mu      sync.Mutex
	ask     *app.RemoteSignInAsk
	answers []bool
	paired  []app.PairedComputer
	asked   []string
	// spotifyAsked are the computers the phone signed in to Spotify from.
	spotifyAsked []string
	result       chan error
}

func (f *fakeSignIns) SignInAsk() (app.RemoteSignInAsk, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ask == nil {
		return app.RemoteSignInAsk{}, false
	}
	return *f.ask, true
}

func (f *fakeSignIns) AnswerSignIn(allow bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ask != nil {
		f.answers = append(f.answers, allow)
		f.ask = nil
	}
}

func (f *fakeSignIns) Paired() []app.PairedComputer { return slices.Clone(f.paired) }

func (f *fakeSignIns) YouTubeSignIn(_ context.Context, id string) (app.AccountsStatus, error) {
	f.mu.Lock()
	f.asked = append(f.asked, id)
	f.mu.Unlock()
	return app.AccountsStatus{}, <-f.result
}

func (f *fakeSignIns) SpotifySignIn(_ context.Context, id string) (app.AccountsStatus, error) {
	f.mu.Lock()
	f.spotifyAsked = append(f.spotifyAsked, id)
	f.mu.Unlock()
	return app.AccountsStatus{}, <-f.result
}

// signInsShell is a shell whose remote control's sign-in is f's.
func signInsShell(t *testing.T, f *fakeSignIns) *shell {
	t.Helper()
	was := signInsOf
	signInsOf = func(*shell) remoteSignIns { return f }
	t.Cleanup(func() { signInsOf = was })
	return newTestShell(t)
}

// TestRemoteSignInDialog asks this computer's user whether the phone that
// asks may have its YouTube Music sign-in (#901): Allow hands it over;
// Don't allow, and Escape, refuse it.
func TestRemoteSignInDialog(t *testing.T) {
	f := &fakeSignIns{}
	s := signInsShell(t, f)
	tt := testerOf(t, s, 1180, 820)
	if tt.HasText(locales.RemoteSignInTitle("Phone")) {
		t.Fatal("the dialog shows with no ask")
	}
	answer := func(how string, do func()) {
		t.Helper()
		f.mu.Lock()
		f.ask = &app.RemoteSignInAsk{Name: "Phone", Account: "Ada"}
		f.mu.Unlock()
		tt.Frame()
		for _, want := range []string{locales.RemoteSignInTitle("Phone"), locales.RemoteSignInAsks("Phone"), locales.AccountSettingsSignedInAs("Ada")} {
			if !tt.HasText(want) {
				t.Fatalf("%s: the dialog doesn't show %q: %q", how, want, tt.Texts())
			}
		}
		do()
		tt.Frame()
		tt.Frame()
		if tt.HasText(locales.RemoteSignInTitle("Phone")) {
			t.Errorf("%s: the dialog stays", how)
		}
	}
	answer("Allow", func() { tt.Click(locales.RemoteSignInAllow()) })
	answer("Don't allow", func() { tt.Click(locales.RemoteSignInDeny()) })
	answer("Escape", func() { tt.Key(0, ui.KeyEscape) })
	if want := []bool{true, false, false}; !slices.Equal(f.answers, want) {
		t.Errorf("answered %v, want %v", f.answers, want)
	}
}

// TestPhoneYouTubeComputerSignIn signs a phone in to YouTube Music from a
// computer it controls, paired (#901), after the sign-in window (#1398), in
// place of a browser's cookies, which a phone can't read, and a Cookie
// header pasted, which its browser can't copy (#1216). With no computer
// paired, it says to pair one, in Remote control.
func TestPhoneYouTubeComputerSignIn(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	f := &fakeSignIns{result: make(chan error, 1), paired: []app.PairedComputer{
		{ID: "d1", Name: "Desktop", Controlled: true},
		{ID: "p2", Name: "Other phone", ControlsThis: true},
	}}
	s := signInsShell(t, f)
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{}}
	tt := testerOf(t, s, 390, 4000)
	show(s, tt, "/settings/accounts")
	// A primary button, in the sentence's case.
	button := locales.AccountSettingsYouTubeComputerButton("Desktop")
	if !tt.HasText(button) || tt.HasText(locales.AccountSettingsYouTubeComputerButton("Other phone")) {
		t.Fatalf("the phone offers %q", tt.Texts())
	}
	for _, gone := range []string{locales.AccountSettingsYouTubeImportDesc(), locales.AccountSettingsYouTubePasteTitle(),
		locales.AccountSettingsYouTubeHint()} {
		if tt.HasText(gone) {
			t.Errorf("a phone shows %q", gone)
		}
	}
	// The sign-in window comes first, its words of Google's own page with it.
	window, ok := tt.Find(s.lk.words(locales.AccountSettingsYouTubeSignInButton()))
	if !ok || !tt.HasText(locales.AccountSettingsYouTubeSessionDevice(secretWhere())) {
		t.Fatalf("a phone offers no sign-in window: %q", tt.Texts())
	}
	// YouTube Music's button, under its words: Spotify has one too (#1041).
	desc, ok := tt.Find(locales.AccountSettingsYouTubeComputerDesc())
	if !ok {
		t.Fatalf("no words of a computer's YouTube Music sign-in: %q", tt.Texts())
	}
	var at ui.Rect
	for _, a := range tt.AccessAll() {
		if a.Name == button && a.Bounds.Y > desc.Y && (at.H == 0 || a.Bounds.Y < at.Y) {
			at = a.Bounds
		}
	}
	if at.Y < window.Y {
		t.Errorf("the computer's sign-in at y %v comes before the window's at %v", at.Y, window.Y)
	}
	tt.ClickAt(at.X+at.W/2, at.Y+at.H/2)
	waiting := locales.AccountSettingsYouTubeComputerWaiting("Desktop")
	untilShown(t, s, tt, waiting)
	f.result <- nil
	for range 50 {
		s.drain()
		tt.Frame()
		if !tt.HasText(waiting) {
			break
		}
	}
	if !slices.Equal(f.asked, []string{"d1"}) || len(f.spotifyAsked) != 0 || s.signingIn != "" {
		t.Errorf("signed in from %q, still waiting %q", f.asked, s.signingIn)
	}

	// No computer paired.
	f.paired = nil
	tt.Frame()
	if !tt.HasText(locales.AccountSettingsYouTubeComputerNone()) {
		t.Fatalf("no computer paired: %q", tt.Texts())
	}
	click(t, s, tt, locales.RemoteTitle())
	if s.router.Path() != remoteComputersPath {
		t.Errorf("Remote control went to %q", s.router.Path())
	}
}

// TestRemoteSignInDialogSpotify asks this computer's user whether the phone
// that asks may have its Spotify sign-in (#1041), in the words of Spotify.
func TestRemoteSignInDialogSpotify(t *testing.T) {
	f := &fakeSignIns{ask: &app.RemoteSignInAsk{Name: "Phone", Account: "Ada", Service: remote.ServiceSpotify}}
	s := signInsShell(t, f)
	tt := testerOf(t, s, 1180, 820)
	for _, want := range []string{locales.RemoteSignInSpotifyTitle("Phone"), locales.RemoteSignInSpotifyAsks("Phone"), locales.AccountSettingsSignedInAs("Ada")} {
		if !tt.HasText(want) {
			t.Fatalf("the dialog doesn't show %q: %q", want, tt.Texts())
		}
	}
	if tt.HasText(locales.RemoteSignInTitle("Phone")) {
		t.Error("the dialog asks about YouTube Music")
	}
	tt.Click(locales.RemoteSignInAllow())
	if !slices.Equal(f.answers, []bool{true}) {
		t.Errorf("answered %v", f.answers)
	}
}

// TestPhoneSpotifyComputerSignIn signs a phone in to Spotify with the web
// session of a computer it controls, paired (#1041), in place of the
// sign-in window, whose session a phone can't read, a browser's, and an
// sp_dc pasted, which a phone's browser can't copy (#1217).
func TestPhoneSpotifyComputerSignIn(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	f := &fakeSignIns{result: make(chan error, 1), paired: []app.PairedComputer{{ID: "d1", Name: "Desktop", Controlled: true}}}
	s := signInsShell(t, f)
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{}}
	tt := testerOf(t, s, 390, 4000)
	show(s, tt, "/settings/accounts")
	desc, ok := tt.Find(locales.AccountSettingsSpotifyComputerDesc())
	if !ok {
		t.Fatalf("a phone doesn't offer a computer's Spotify sign-in: %q", tt.Texts())
	}
	// Nor the import of a browser's sp_dc (#1210), nor a pasted one (#1217).
	for _, gone := range []string{locales.AccountSettingsSpotifyWebButton(), locales.AccountSettingsSpotifyBrowserTitle(),
		locales.AccountSettingsSpotifyImportDesc(), locales.AccountSettingsSpotifyImportButton(), locales.AccountSettingsSpotifyPasteSPDCTitle()} {
		if tt.HasText(gone) {
			t.Errorf("a phone shows %q", gone)
		}
	}
	// Spotify's button, under its words: YouTube Music has one too.
	var button ui.Rect
	for _, a := range tt.AccessAll() {
		if a.Name == locales.AccountSettingsYouTubeComputerButton("Desktop") && a.Bounds.Y > desc.Y && (button.H == 0 || a.Bounds.Y < button.Y) {
			button = a.Bounds
		}
	}
	if button.H == 0 {
		t.Fatal("no button signs in from Desktop under Spotify's words")
	}
	tt.ClickAt(button.X+button.W/2, button.Y+button.H/2)
	waiting := locales.AccountSettingsYouTubeComputerWaiting("Desktop")
	untilShown(t, s, tt, waiting)
	f.result <- nil
	for range 50 {
		s.drain()
		tt.Frame()
		if !tt.HasText(waiting) {
			break
		}
	}
	if !slices.Equal(f.spotifyAsked, []string{"d1"}) || len(f.asked) != 0 || s.signingIn != "" {
		t.Errorf("signed in to Spotify from %q, YouTube Music from %q, still waiting %q", f.spotifyAsked, f.asked, s.signingIn)
	}
}

// TestSpotifyPhoneWhy tells a phone, above its ways to sign in to Spotify,
// and above the Client ID's fields, why it signs in from a computer or by
// a Client ID of its own (#1212): and a computer is told nothing of it.
func TestSpotifyPhoneWhy(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{true, false} {
		onPhone = phone
		f := &fakeSignIns{result: make(chan error, 1), paired: []app.PairedComputer{{ID: "d1", Name: "Desktop", Controlled: true}}}
		s := signInsShell(t, f)
		s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{}}
		tt := testerOf(t, s, 390, 4000)
		show(s, tt, "/settings/accounts")
		why, shown := tt.Find(locales.AccountSettingsSpotifyPhoneWhy())
		if shown != phone {
			t.Fatalf("phone %v: the hint shows %v: %q", phone, shown, tt.Texts())
		}
		if !phone {
			continue
		}
		if computer, ok := tt.Find(locales.AccountSettingsSpotifyComputerDesc()); !ok || computer.Y < why.Y {
			t.Errorf("the hint at %v isn't above the computer's sign-in at %v (%v)", why.Y, computer.Y, ok)
		}
		// The Client ID's way shows it too, above its fields.
		s.spotifyMethod, s.spotifyMethodPicked = 1, true
		tt.Frame()
		why, shown = tt.Find(locales.AccountSettingsSpotifyPhoneWhy())
		id, ok := tt.Find(locales.AccountsClientID())
		if !shown || !ok || id.Y < why.Y {
			t.Errorf("the hint (%v at %v) isn't above the Client ID (%v at %v)", shown, why.Y, ok, id.Y)
		}
	}
}
