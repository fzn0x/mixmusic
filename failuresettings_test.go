package main

import (
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// TestFailureToastOffersSettings offers Settings › Playback in the toast of
// a track that couldn't play for a reason the playback settings change,
// as one YouTube plays only to signed-in viewers (#577), and details in
// the toast of another.
func TestFailureToastOffersSettings(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 820)
	show(s, tt, "/")
	needs := player.Notice{Message: "Couldn't play Midnight City: YouTube plays this track only to signed-in viewers",
		Error: true, Failure: 1, Settings: true}
	s.notes = append(s.notes, needs)
	tt.Frame()
	if !tt.HasText(needs.Message) || tt.HasText("details") {
		t.Errorf("the toast shows %q", tt.Texts())
	}
	toast := s.failureToastOf(needs)
	if toast.Action != locales.ShellToastSettings() || toast.Type != "error" {
		t.Fatalf("the toast %+v", toast)
	}
	toast.OnAction()
	s.drain()
	tt.Frame()
	if got := s.router.Path(); got != "/settings/playback" {
		t.Errorf("settings opened %q", got)
	}
	if toast := s.failureToastOf(player.Notice{Message: "Couldn't play Broken Song: this track is private", Error: true, Failure: 2}); toast.Action != "details" {
		t.Errorf("the toast of another failure: %+v", toast)
	}
}

// TestFailureToastSaysWhereToReport says under why a track couldn't play
// where its details stay, for a report, whatever the toast offers (#1520),
// and shows it whole in a window as narrow as a phone's too.
func TestFailureToastSaysWhereToReport(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 820)
	show(s, tt, "/")
	const want = "To report it, open Settings › About › Recent playback errors."
	n := player.Notice{Message: "Couldn't play Broken Song: this track is private", Error: true, Failure: 1}
	for _, offer := range []func(*player.Notice){
		func(*player.Notice) {},
		func(n *player.Notice) { n.Settings = true },
		func(n *player.Notice) { n.AsAccount = true },
		func(n *player.Notice) { n.Proxy = true },
	} {
		n := n
		offer(&n)
		if toast := s.failureToastOf(n); toast.Description != want {
			t.Errorf("the toast that offers %q says %q", toast.Action, toast.Description)
		}
	}
	s.notes = append(s.notes, n)
	tt.Frame()
	for _, width := range []int{1280, 360} {
		tt.SetSize(width, 820)
		tt.Frame()
		for _, text := range []string{n.Message, want, "details"} {
			r, ok := tt.Find(text)
			if !ok || r.X < 0 || r.X+r.W > float32(width) || r.Y < 0 || r.Y+r.H > 820 {
				t.Errorf("%d wide, the toast shows %q at %v, %t: %q", width, text, r, ok, tt.Texts())
			}
		}
	}
}

// TestReportLineNamesTheGroup names Recent playback errors in the toast of
// a track that couldn't play as Settings › About does, in every language.
func TestReportLineNamesTheGroup(t *testing.T) {
	for _, tag := range locales.Catalog.Languages() {
		in := locales.In(tag)
		if said, group := in.PlaybackErrorsReport(), in.PlaybackErrorsGroup(); !strings.Contains(said, " › "+group) {
			t.Errorf("%s: %q doesn't name %q", tag, said, group)
		}
	}
}
