package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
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
	s.setPref(func(st *settings.Settings) { st.Identify.Source = settings.IdentifyMicrophone })
	s.identifyOpen().Set(true)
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

// TestIdentifyPhoneSheet: on a phone the sheet hears the phone's
// microphone alone (#1305): it says so and warns of a Bluetooth headset,
// has no picker of the source, and its Settings group, with the key's
// form, shows. A computer keeps the picker.
func TestIdentifyPhoneSheet(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s := newTestShell(t)
	tt := tester(t, s)
	if err := s.a.SetIdentifyKey(app.IdentifyKey{Service: app.IdentifyAudD, Token: "token-1234"}); err != nil {
		t.Fatal(err)
	}
	// The sheet open without a take, which would open the microphone.
	s.identifyOpen().Set(true)
	tt.Frame()
	got := strings.Join(tt.Texts(), " ")
	for _, want := range []string{"Hears the room through this device's microphone",
		"the take ends if you leave the app", "A Bluetooth headset may switch to its call mode"} {
		if !strings.Contains(got, want) {
			t.Errorf("the sheet lacks %q: %q", want, got)
		}
	}
	for _, not := range []string{"This computer's sound", "What MixMusic plays", "A file"} {
		if tt.HasText(not) {
			t.Errorf("the sheet offers %q on a phone", not)
		}
	}
	if s.a.IdentifyState().Running {
		t.Error("a take started")
	}
	s.identifyOpen().Set(false)
	// The search box has its button, which opens the sheet.
	tt.Frame()
	if !tt.HasText(locales.CmdIdentify()) {
		t.Errorf("the search box has no Identify a song button: %q", tt.Texts())
	}
	s2 := newTestShell(t)
	tt2 := testerOf(t, s2, 1280, 6000)
	show(s2, tt2, "/settings/playback")
	if !tt2.HasText("Keep a history") {
		t.Errorf("a phone's Settings lack Identify a song: %q", tt2.Texts())
	}
}
