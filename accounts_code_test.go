package main

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
)

// fakeCodes stands in for the app's sign-in by a code (#1216): the client
// it was asked with, the code it gives, and the end of the wait for it,
// which the test sends.
type fakeCodes struct {
	mu        sync.Mutex
	id        string
	secret    string
	asked     [][2]string
	waited    []string
	result    chan error
	cancelled chan struct{}
}

func (f *fakeCodes) YouTubeCode(_ context.Context, id, secret string) (app.YouTubeCode, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, [2]string{id, secret})
	return app.YouTubeCode{Code: "ABCD-EFGH", URL: "https://www.google.com/device", Expires: time.Now().Add(30 * time.Minute)}, nil
}

func (f *fakeCodes) YouTubeCodeSignIn(ctx context.Context, code app.YouTubeCode) (app.AccountsStatus, error) {
	f.mu.Lock()
	f.waited = append(f.waited, code.Code)
	f.mu.Unlock()
	select {
	case err := <-f.result:
		return app.AccountsStatus{}, err
	case <-ctx.Done():
		f.cancelled <- struct{}{}
		return app.AccountsStatus{}, ctx.Err()
	}
}

func (f *fakeCodes) YouTubeCodeClient() (id, secret string) { return f.id, f.secret }

// codesShell is a phone's shell whose sign-in by a code is f's, and whose
// links open nothing but are kept in opened.
func codesShell(t *testing.T, f *fakeCodes, opened *[]string) *shell {
	t.Helper()
	wasPhone, wasCodes, wasOpen, wasCopy := onPhone, codeSignInsOf, openWebPage, copyText
	onPhone = true
	codeSignInsOf = func(*shell) codeSignIns { return f }
	openWebPage = func(_ *shell, u string) { *opened = append(*opened, u) }
	t.Cleanup(func() { onPhone, codeSignInsOf, openWebPage, copyText = wasPhone, wasCodes, wasOpen, wasCopy })
	s := signInsShell(t, &fakeSignIns{result: make(chan error, 1)})
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{}}
	return s
}

// TestPhoneYouTubeCodeSignIn signs a phone in to YouTube Music by a code
// (#1216): the client of the last code's session filled in, the code
// Google gave and where to type it, copied as its page opens, until the
// user allows it. A phone offers no Cookie header to paste.
func TestPhoneYouTubeCodeSignIn(t *testing.T) {
	f := &fakeCodes{id: "id.apps", secret: "shh", result: make(chan error, 1), cancelled: make(chan struct{}, 1)}
	var opened []string
	s := codesShell(t, f, &opened)
	var copied string
	copyText = func(text string) { copied = text }
	tt := testerOf(t, s, 390, 4000)
	show(s, tt, "/settings/accounts")
	for _, want := range []string{locales.AccountSettingsYouTubeCodeTitle(), locales.AccountSettingsYouTubeCodeDesc(),
		locales.AccountSettingsYouTubeCodeHint(), locales.AccountSettingsYouTubeComputerDesc()} {
		if !tt.HasText(want) {
			t.Fatalf("a phone doesn't show %q: %q", want, tt.Texts())
		}
	}
	for _, gone := range []string{locales.AccountSettingsYouTubePasteTitle(), locales.AccountSettingsYouTubeImportDesc()} {
		if tt.HasText(gone) {
			t.Errorf("a phone shows %q", gone)
		}
	}
	click(t, s, tt, s.lk.words(locales.AccountSettingsYouTubeCodeGet()))
	untilShown(t, s, tt, "ABCD-EFGH")
	if len(f.asked) != 1 || f.asked[0] != [2]string{"id.apps", "shh"} {
		t.Errorf("asked with %q", f.asked)
	}
	if !tt.HasText(locales.AccountSettingsYouTubeCodeShown("https://www.google.com/device")) || !tt.HasText(locales.AccountSettingsYouTubeCodeWaiting()) {
		t.Errorf("no words of where to type it: %q", tt.Texts())
	}
	click(t, s, tt, s.lk.words(locales.AccountSettingsYouTubeCodeOpen()))
	if copied != "ABCD-EFGH" || len(opened) != 1 || opened[0] != "https://www.google.com/device" {
		t.Errorf("copied %q, opened %q", copied, opened)
	}
	f.result <- nil
	for range 50 {
		s.drain()
		tt.Frame()
		if s.signingIn == "" {
			break
		}
	}
	if s.signingIn != "" || s.youtubeCode.code.Code != "" || !s.youtubePick {
		t.Errorf("still waiting %q for %q, picks %v", s.signingIn, s.youtubeCode.code.Code, s.youtubePick)
	}
}

// TestPhoneYouTubeCodeEnds says why a code's sign-in failed, and stops
// waiting, saying nothing, once the user cancels.
func TestPhoneYouTubeCodeEnds(t *testing.T) {
	f := &fakeCodes{id: "id.apps", secret: "shh", result: make(chan error, 1), cancelled: make(chan struct{}, 1)}
	var opened []string
	s := codesShell(t, f, &opened)
	tt := testerOf(t, s, 390, 4000)
	show(s, tt, "/settings/accounts")

	click(t, s, tt, s.lk.words(locales.AccountSettingsYouTubeCodeGet()))
	untilShown(t, s, tt, "ABCD-EFGH")
	f.result <- errors.New("the code ran out")
	untilShown(t, s, tt, locales.AccountSettingsYouTubeDidntSignIn())
	if tt.HasText("ABCD-EFGH") || s.signingIn != "" {
		t.Errorf("the code stays: %q", tt.Texts())
	}

	click(t, s, tt, s.lk.words(locales.AccountSettingsYouTubeCodeGet()))
	untilShown(t, s, tt, "ABCD-EFGH")
	if tt.HasText(locales.AccountSettingsYouTubeDidntSignIn()) {
		t.Error("a new code still says why the last failed")
	}
	click(t, s, tt, s.lk.words(locales.LibraryCancel()))
	select {
	case <-f.cancelled:
	case <-time.After(5 * time.Second):
		t.Fatal("the wait goes on")
	}
	for range 10 {
		s.drain()
		tt.Frame()
	}
	if tt.HasText("ABCD-EFGH") || tt.HasText(locales.AccountSettingsYouTubeDidntSignIn()) || s.signingIn != "" {
		t.Errorf("cancelled: %q, waiting %q", tt.Texts(), s.signingIn)
	}
	if !tt.HasText(s.lk.words(locales.AccountSettingsYouTubeCodeGet())) {
		t.Error("no code to get again")
	}
}
