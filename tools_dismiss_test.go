package main

import (
	"testing"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/tools"
)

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
	if got := s.svc.Preferences.Get().SkippedYTDLP; got != settings.SkippedYTDLPMissing {
		t.Errorf("SkippedYTDLP = %q, want %q", got, settings.SkippedYTDLPMissing)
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
	if got := again.svc.Preferences.Get().SkippedYTDLP; got != "" {
		t.Errorf("SkippedYTDLP = %q after yt-dlp appeared, want empty", got)
	}
	if !tt2.HasText("Your yt-dlp is out of date") {
		t.Errorf("outdated yt-dlp notice suppressed: %q", tt2.Texts())
	}
}
