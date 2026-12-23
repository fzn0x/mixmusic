package main

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/fontcover"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// lettersWithout is a Watch of a computer whose fonts lack every script
// but the Thai, counting the questions it was asked.
func lettersWithout(asks *int, mu *sync.Mutex) *fontcover.Watch {
	return fontcover.NewWatchOf(func(s fontcover.Script) (bool, bool) {
		mu.Lock()
		*asks++
		mu.Unlock()
		return s == fontcover.Thai, true
	}, nil)
}

// settleToast calls the toast's frame work until a toast comes, or the
// time is over.
func settleToast(s *shell, want int) {
	for i := 0; i < 300 && len(s.keyedToasts) < want; i++ {
		s.missingFontToast()
		time.Sleep(5 * time.Millisecond)
	}
}

// TestMissingFontToastNamesThePackage tells, once, that Chinese, Japanese
// and Korean letters have no font, with the package of the system, and a
// How to fix action; Thai, which has one, tells nothing, and a script is
// asked about once however many rows show it.
func TestMissingFontToastNamesThePackage(t *testing.T) {
	s := newTestShell(t)
	s.main = true
	osRelease = func() string { return "ID=ubuntu\nID_LIKE=debian\n" }
	t.Cleanup(func() { osRelease = func() string { return "" } })
	var asks int
	var mu sync.Mutex
	s.letters = lettersWithout(&asks, &mu)
	for i := 0; i < 40; i++ {
		s.seeTrack(media.Track{Title: "夜に駆ける", Artists: []media.Ref{{Name: "YOASOBI"}, {Name: "สวัสดี"}}})
	}
	settleToast(s, 1)
	if len(s.keyedToasts) != 1 {
		t.Fatalf("toasts are %+v, not one", s.keyedToasts)
	}
	got := s.keyedToasts[0]
	want := locales.MissingFontPackage(locales.MissingFontCjk(), "fonts-noto-cjk")
	if got.Title != want || !strings.Contains(got.Title, "fonts-noto-cjk") {
		t.Errorf("the toast says %q, not %q", got.Title, want)
	}
	if got.Action != locales.MissingFontHow() || got.OnAction == nil {
		t.Errorf("the toast has the action %q", got.Action)
	}
	time.Sleep(30 * time.Millisecond)
	s.keyedToasts = nil
	s.seeTrack(media.Track{Title: "夜に駆ける"})
	time.Sleep(30 * time.Millisecond)
	s.missingFontToast()
	if len(s.keyedToasts) != 0 {
		t.Errorf("the toast came again: %+v", s.keyedToasts)
	}
	mu.Lock()
	defer mu.Unlock()
	if asks != 3 {
		t.Errorf("fontconfig was asked %d times, not once for each of Han, Kana and Thai", asks)
	}
}

// TestMissingFontToastAsFontconfigAnswers tells of the letters without a
// font as fontconfig's answer comes, off the main thread, with nothing
// else changing in the window: the keepers run only as its state changes.
func TestMissingFontToastAsFontconfigAnswers(t *testing.T) {
	s := newTestShell(t)
	s.main = true
	tt := tester(t, s)
	show(s, tt, "/")
	answer := make(chan struct{})
	s.letters = fontcover.NewWatchOf(func(fontcover.Script) (bool, bool) {
		<-answer
		return false, true
	}, s.lettersAnswered)
	want := missingFontMessage(fontcover.CJK, fontcover.DistroOf(osRelease()))
	s.seeLetters("夜に駆ける")
	drain(s)
	if tt.HasText(want) {
		t.Fatal("a toast before fontconfig answered")
	}
	close(answer)
	for deadline := time.Now().Add(5 * time.Second); !tt.HasText(want); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("no toast once fontconfig answered: %q", tt.Texts())
		}
		drain(s)
	}
}

// TestMissingFontToastWithoutAKnownPackage gives the general advice on a
// system whose packages MixMusic doesn't know.
func TestMissingFontToastWithoutAKnownPackage(t *testing.T) {
	if got, want := missingFontMessage(fontcover.ArabicGroup, fontcover.OtherDistro), locales.MissingFontNotice(locales.MissingFontArabic()); got != want {
		t.Errorf("the message is %q, not %q", got, want)
	}
	if got := missingFontMessage(fontcover.CJK, fontcover.Fedora); !strings.Contains(got, "google-noto-sans-cjk-vf-fonts") {
		t.Errorf("Fedora's message is %q", got)
	}
}

// TestMissingFontToastCanBeTurnedOff leaves the letters alone once the
// setting is off, and where the computer isn't a Linux one.
func TestMissingFontToastCanBeTurnedOff(t *testing.T) {
	s := newTestShell(t)
	s.main = true
	s.setPref(func(st *settings.Settings) { st.FontNotice = false })
	var asks int
	var mu sync.Mutex
	s.letters = lettersWithout(&asks, &mu)
	s.seeLetters("夜に駆ける")
	time.Sleep(30 * time.Millisecond)
	s.missingFontToast()
	if len(s.keyedToasts) != 0 || asks != 0 {
		t.Errorf("with the notice off: toasts %+v, %d questions", s.keyedToasts, asks)
	}
	s.setPref(func(st *settings.Settings) { st.FontNotice = true })
	s.letters = nil
	if !fontcover.Supported() {
		s.seeLetters("夜に駆ける")
		if s.letters != nil {
			t.Error("a computer that can't be asked got a Watch")
		}
	}
}
