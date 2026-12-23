package main

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/tools"
)

// waitToolCondition drains queued UI updates and draws frames until ok
// holds, without sleeping on fixed delays.
func waitToolCondition(t *testing.T, s *shell, tt *ui.Tester, ok func() bool, what string) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; {
		drain(s)
		tt.Frame()
		if ok() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s; texts: %q", what, tt.Texts())
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// toolsLoaded reports whether the shell's tools load finished with found
// matching yt-dlp's presence.
func toolsLoaded(s *shell, found bool) bool {
	st, ok := s.loads["tools"].(*loaded[tools.Status])
	return ok && st.done && st.value.YTDLP.Found == found
}

// TestYTDLPMissingNotNow lets a user who does not need yt-dlp dismiss the
// missing yt-dlp notice on Home, remembers it across restarts, and still
// shows the notice for an outdated yt-dlp release if one is found later.
func TestYTDLPMissingNotNow(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	s.loads["tools"] = &loaded[tools.Status]{done: true, value: tools.Status{}}
	show(s, tt, "/")
	if !tt.HasText("Some tracks need yt-dlp") {
		t.Fatalf("no missing yt-dlp notice: %q", tt.Texts())
	}
	click(t, s, tt, "not now")
	got := s.svc.Preferences.Get().Home
	if !got.SkippedYTDLPMissing {
		t.Error("SkippedYTDLPMissing = false, want true")
	}
	if got.SkippedYTDLP != "" {
		t.Errorf("SkippedYTDLP = %q, want empty", got.SkippedYTDLP)
	}
	if tt.HasText("Some tracks need yt-dlp") {
		t.Error("the missing yt-dlp notice stays after dismissal")
	}

	// Dismissing stays in effect on the next start.
	again := newShell(s.a, s.p)
	again.loads["tools"] = &loaded[tools.Status]{done: true, value: tools.Status{}}
	tt2 := tester(t, again)
	show(again, tt2, "/")
	if tt2.HasText("Some tracks need yt-dlp") {
		t.Error("the missing yt-dlp notice returned on restart")
	}

	// Installing an outdated system yt-dlp later still prompts for that release.
	again.loads["tools"] = &loaded[tools.Status]{done: true, value: tools.Status{
		YTDLP: tools.Tool{Found: true, Version: "2025.01.01", Latest: "2026.10.01"},
	}}
	tt2.Frame()
	if again.svc.Preferences.Get().Home.SkippedYTDLPMissing {
		t.Error("SkippedYTDLPMissing = true after yt-dlp appeared, want false")
	}
	if !tt2.HasText("Your yt-dlp is out of date") {
		t.Errorf("outdated yt-dlp notice suppressed: %q", tt2.Texts())
	}
}

// TestYTDLPMissingKeepsSkippedRelease keeps a previously skipped yt-dlp
// release tag untouched when dismissing the missing notice and when the
// dismissal later clears.
func TestYTDLPMissingKeepsSkippedRelease(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	outdated := tools.Status{YTDLP: tools.Tool{Found: true, Version: "2025.01.01", Latest: "2026.10.01"}}
	s.loads["tools"] = &loaded[tools.Status]{done: true, value: outdated}
	show(s, tt, "/")
	if !tt.HasText("Your yt-dlp is out of date") {
		t.Fatalf("no outdated yt-dlp notice: %q", tt.Texts())
	}
	click(t, s, tt, "not now")
	if got := s.svc.Preferences.Get().Home; got.SkippedYTDLP != "2026.10.01" || got.SkippedYTDLPMissing {
		t.Fatalf("after skipping release: %+v", got)
	}

	// Uninstall yt-dlp and dismiss the missing notice.
	s.loads["tools"] = &loaded[tools.Status]{done: true, value: tools.Status{}}
	tt.Frame()
	if !tt.HasText("Some tracks need yt-dlp") {
		t.Fatalf("no missing yt-dlp notice: %q", tt.Texts())
	}
	click(t, s, tt, "not now")
	if got := s.svc.Preferences.Get().Home; got.SkippedYTDLP != "2026.10.01" || !got.SkippedYTDLPMissing {
		t.Fatalf("after dismissing missing notice: %+v", got)
	}

	// Reinstalling the same outdated version clears the missing dismissal
	// without bringing back the skipped release's notice.
	s.loads["tools"] = &loaded[tools.Status]{done: true, value: outdated}
	tt.Frame()
	if got := s.svc.Preferences.Get().Home; got.SkippedYTDLP != "2026.10.01" || got.SkippedYTDLPMissing {
		t.Fatalf("after yt-dlp returned: %+v", got)
	}
	if tt.HasText("Your yt-dlp is out of date") {
		t.Error("outdated yt-dlp notice returned for already skipped release")
	}
}

// TestYTDLPMissingReturnsWhenRemoved shows the missing yt-dlp notice
// again if yt-dlp is found after dismissal and later goes missing again.
func TestYTDLPMissingReturnsWhenRemoved(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	s.loads["tools"] = &loaded[tools.Status]{done: true, value: tools.Status{}}
	show(s, tt, "/")
	click(t, s, tt, "not now")
	if !s.svc.Preferences.Get().Home.SkippedYTDLPMissing {
		t.Fatal("SkippedYTDLPMissing not set after dismissal")
	}

	// Once yt-dlp is found, the dismissal clears.
	s.loads["tools"] = &loaded[tools.Status]{done: true, value: tools.Status{
		YTDLP: tools.Tool{Found: true, Managed: true, Version: "2026.10.22"},
	}}
	tt.Frame()
	if s.svc.Preferences.Get().Home.SkippedYTDLPMissing {
		t.Fatal("SkippedYTDLPMissing stayed true after yt-dlp was found")
	}

	// Removing yt-dlp again brings the notice back, including after restart.
	s.loads["tools"] = &loaded[tools.Status]{done: true, value: tools.Status{}}
	tt.Frame()
	if !tt.HasText("Some tracks need yt-dlp") {
		t.Errorf("missing yt-dlp notice did not return after removal: %q", tt.Texts())
	}
	again := newShell(s.a, s.p)
	again.loads["tools"] = &loaded[tools.Status]{done: true, value: tools.Status{}}
	tt2 := tester(t, again)
	show(again, tt2, "/")
	if !tt2.HasText("Some tracks need yt-dlp") {
		t.Errorf("missing yt-dlp notice did not return on restart after removal: %q", tt2.Texts())
	}
}

// TestYTDLPMissingClearsOnInstall covers clearing the missing notice via
// the install button on Home and clearing the saved dismissal via the
// install button in Settings without losing a skipped release tag.
func TestYTDLPMissingClearsOnInstall(t *testing.T) {
	installed := tools.Status{YTDLP: tools.Tool{Found: true, Managed: true, Version: "2026.10.22"}}
	var (
		mu         sync.Mutex
		current    tools.Status
		installErr error
		calls      int
	)
	installCalls := func() int {
		mu.Lock()
		defer mu.Unlock()
		return calls
	}
	setStatus := func(st tools.Status) {
		mu.Lock()
		current = st
		mu.Unlock()
	}
	oldTools, oldInstall := toolsOf, installYTDLP
	toolsOf = func(*shell, context.Context) tools.Status {
		mu.Lock()
		defer mu.Unlock()
		return current
	}
	installYTDLP = func(*shell, context.Context, func(done, total int64)) (tools.Status, error) {
		mu.Lock()
		calls++
		err := installErr
		if err == nil {
			current = installed
		}
		st := current
		mu.Unlock()
		if err != nil {
			return tools.Status{}, err
		}
		return st, nil
	}
	t.Cleanup(func() {
		toolsOf = oldTools
		installYTDLP = oldInstall
	})

	// Installing directly from Home's notice clears it.
	s := newTestShell(t)
	tt := tester(t, s)
	s.loads["tools"] = &loaded[tools.Status]{done: true, value: tools.Status{}}
	show(s, tt, "/")
	if !tt.HasText("Some tracks need yt-dlp") {
		t.Fatalf("no missing yt-dlp notice on Home: %q", tt.Texts())
	}
	click(t, s, tt, "install yt-dlp")
	waitToolCondition(t, s, tt, func() bool {
		return !s.installNow().Peek().on && toolsLoaded(s, true)
	}, "Home yt-dlp install to finish")
	if tt.HasText("Some tracks need yt-dlp") {
		t.Error("missing yt-dlp notice stayed after installing from Home")
	}

	// Remove yt-dlp again, dismiss with Not now while keeping a skipped
	// release, verify a failed install keeps the dismissal, then install
	// from Settings › Playback.
	s.setPref(func(st *settings.Settings) { st.Home.SkippedYTDLP = "2026.10.01" })
	s.save()
	setStatus(tools.Status{})
	s.forget("tools")
	waitToolCondition(t, s, tt, func() bool { return toolsLoaded(s, false) }, "missing tools reload")
	if !tt.HasText("Some tracks need yt-dlp") {
		t.Fatalf("missing yt-dlp notice did not return: %q", tt.Texts())
	}
	click(t, s, tt, "not now")

	show(s, tt, "/settings/playback")
	mu.Lock()
	installErr = errors.New("offline")
	mu.Unlock()
	click(t, s, tt, "install yt-dlp")
	waitToolCondition(t, s, tt, func() bool {
		return installCalls() == 2 && !s.installNow().Peek().on && toolsLoaded(s, false)
	}, "failed yt-dlp install to finish")
	if got := s.svc.Preferences.Get().Home; !got.SkippedYTDLPMissing || got.SkippedYTDLP != "2026.10.01" {
		t.Fatalf("after failed install: %+v", got)
	}

	mu.Lock()
	installErr = nil
	mu.Unlock()
	click(t, s, tt, "install yt-dlp")
	waitToolCondition(t, s, tt, func() bool {
		return !s.installNow().Peek().on && toolsLoaded(s, true)
	}, "Settings yt-dlp install to finish")
	if got := s.svc.Preferences.Get().Home; got.SkippedYTDLPMissing || got.SkippedYTDLP != "2026.10.01" {
		t.Fatalf("after Settings install: %+v", got)
	}
	show(s, tt, "/")
	if tt.HasText("Some tracks need yt-dlp") {
		t.Error("missing yt-dlp notice shown after installing from Settings")
	}

	// Removing yt-dlp afterward shows the missing notice again.
	setStatus(tools.Status{})
	s.forget("tools")
	waitToolCondition(t, s, tt, func() bool { return toolsLoaded(s, false) }, "tools reload after removal")
	if !tt.HasText("Some tracks need yt-dlp") {
		t.Errorf("missing yt-dlp notice did not return after uninstall: %q", tt.Texts())
	}
}
