package main

import "testing"

// TestMediaLyricsRows shows Show lyrics in media controls in Settings ›
// Desktop, off at first with no choice beside it; turning it on shows In
// place of, whose Title keeps the line in the title's place.
func TestMediaLyricsRows(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 2400)
	show(s, tt, "/settings/desktop")
	if !tt.HasText("Show lyrics in media controls") || tt.HasText("In place of") {
		t.Fatalf("at first: %q", tt.Texts())
	}
	if got := s.svc.Preferences.Get(); got.MediaLyrics {
		t.Fatal("on at first")
	}
	clickSwitch(t, s, tt, "Show lyrics in media controls")
	if got := s.svc.Preferences.Get(); !got.MediaLyrics || got.MediaLyricsIn != "artist" {
		t.Fatalf("on: %v in place of %q", got.MediaLyrics, got.MediaLyricsIn)
	}
	if !tt.HasText("In place of") {
		t.Fatalf("no choice once on: %q", tt.Texts())
	}
	click(t, s, tt, "title")
	if got := s.svc.Preferences.Get(); got.MediaLyricsIn != "title" {
		t.Errorf("in place of %q", got.MediaLyricsIn)
	}
	clickSwitch(t, s, tt, "Show lyrics in media controls")
	if got := s.svc.Preferences.Get(); got.MediaLyrics {
		t.Error("still on")
	}
}
