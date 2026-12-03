package main

import (
	"context"
	"slices"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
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
	result  chan error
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
// computer it controls, paired (#901), in place of the sign-in window and
// a browser's cookies, which a phone can't read; a Cookie header pasted
// stays. With no computer paired, it says to pair one, in Remote control.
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
	for _, gone := range []string{s.lk.words(locales.AccountSettingsYouTubeSignInButton()), locales.AccountSettingsYouTubeImportDesc()} {
		if tt.HasText(gone) {
			t.Errorf("a phone shows %q", gone)
		}
	}
	if !tt.HasText(locales.AccountSettingsYouTubePasteTitle()) {
		t.Error("a phone doesn't take a pasted Cookie header")
	}
	click(t, s, tt, button)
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
	if !slices.Equal(f.asked, []string{"d1"}) || s.signingIn != "" {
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
