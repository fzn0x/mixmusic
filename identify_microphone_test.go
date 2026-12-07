package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// TestIdentifyMicrophoneSource: the sheet's picker has Microphone after
// This computer's sound, and while it's chosen, says what it hears and
// warns of a Bluetooth headset's call mode; a song it named says so.
func TestIdentifyMicrophoneSource(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	if err := s.a.SetIdentifyKey(app.IdentifyKey{Service: app.IdentifyAudD, Token: "token-1234"}); err != nil {
		t.Fatal(err)
	}
	// The sheet open without a take, which would open the microphone.
	s.set.Identify.Source = settings.IdentifyMicrophone
	s.identify.open = true
	tt.Frame()
	got := strings.Join(tt.Texts(), " ")
	for _, want := range []string{"Hears the room through this computer's microphone",
		"A Bluetooth headset may switch to its call mode"} {
		if !strings.Contains(got, want) {
			t.Errorf("the sheet lacks %q: %q", want, got)
		}
	}
	// The picker shows the microphone, and lists it after this computer's
	// sound.
	if !tt.HasText("Microphone") {
		t.Errorf("the picker doesn't show the microphone: %q", got)
	}
	if err := tt.Click("Microphone"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	// The open list, after its trigger.
	texts := tt.Texts()
	order := []string{"This computer's sound", "Microphone", "What MixMusic plays", "A file"}
	at := slices.Index(texts, order[0])
	for _, want := range order[1:] {
		next := slices.Index(texts[max(at, 0):], want)
		if at < 0 || next < 0 {
			t.Fatalf("the list lacks %q, or has it out of order: %q", want, texts)
		}
		at += next
	}
	tt.Key(0, ui.KeyEscape)
	if s.a.IdentifyState().Running {
		t.Error("a take started")
	}
	if from := identifiedFrom(app.Identified{Source: settings.IdentifyMicrophone, At: time.Now()}); !strings.HasPrefix(from, "Microphone · ") {
		t.Errorf("a song the microphone heard is from %q", from)
	}
}
