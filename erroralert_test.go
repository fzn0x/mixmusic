package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// TestErrorsReadOutOnPhones fails to identify a file: a phone's screen reader
// is told why once, though the sheet's body is made again while the problem
// shows, and once more as the sheet opens on it again. A computer's reads the
// alert itself, and is told nothing more (#1664).
func TestErrorsReadOutOnPhones(t *testing.T) {
	for _, device := range []string{"", "ios", "android"} {
		t.Run(device, func(t *testing.T) {
			if device != "" {
				asDevice(t, device, 412, 915)
			}
			s := newTestShell(t)
			s.followAll(t)
			tt := testerOf(t, s, 412, 915)
			tt.UseScreenReader()
			if err := s.a.SetIdentifyKey(app.IdentifyKey{Service: app.IdentifyAudD, Token: "token-1234"}); err != nil {
				t.Fatal(err)
			}
			s.identifyOpen().Set(true)
			settle(tt)
			if err := s.a.IdentifyStart(settings.IdentifyFile, filepath.Join(t.TempDir(), "gone.wav")); err != nil {
				t.Fatal(err)
			}
			for deadline := time.Now().Add(10 * time.Second); s.a.IdentifyState().Running; time.Sleep(5 * time.Millisecond) {
				if time.Now().After(deadline) {
					t.Fatal("the take never ended")
				}
			}
			take := s.a.IdentifyState()
			problem := app.IdentifyErrorText(take.Err, take.Source)
			told := func(when string, want int) {
				t.Helper()
				for range 3 {
					s.identifyChanged()
					settle(tt)
				}
				if device == "" {
					want = 0
				}
				got := tt.Announcements()
				if n := len(got) - len(slices.DeleteFunc(slices.Clone(got), func(say string) bool { return say == problem })); n != want {
					t.Errorf("%s, %q is announced %d times, not %d: %q", when, problem, n, want, got)
				}
			}
			if !strings.Contains(strings.Join(tt.Texts(), " "), problem) {
				drain(s)
				settle(tt)
			}
			told("as it shows", 1)
			if !slices.Contains(tt.Alerts(), problem) {
				t.Errorf("%q is no alert", problem)
			}
			s.identifyOpen().Set(false)
			settle(tt)
			told("with the sheet closed", 0)
			s.identifyOpen().Set(true)
			settle(tt)
			told("as the sheet shows it again", 1)
		})
	}
}
