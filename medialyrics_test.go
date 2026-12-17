package main

import (
	"testing"

	"github.com/fzn0x/mixmusic/locales"
)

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

// TestPhoneMediaLyricsRows shows the line sung on the lock screen in
// Settings › Playback › Lyrics on a phone, off at first, worded for the
// lock screen, where a computer keeps it in Desktop and shows none there.
func TestPhoneMediaLyricsRows(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	title := locales.LyricsOnLockScreenTitle()
	onPhone = false
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 4000)
	show(s, tt, "/settings/playback")
	if tt.HasText(title) {
		t.Fatal("a computer shows the lock screen's row")
	}
	onPhone = true
	s = newTestShell(t)
	tt = testerOf(t, s, 390, 16000)
	show(s, tt, "/settings/playback")
	if !tt.HasText(title) || tt.HasText("In place of") {
		t.Fatalf("at first: %q", tt.Texts())
	}
	clickSwitch(t, s, tt, title)
	if got := s.svc.Preferences.Get(); !got.MediaLyrics || got.MediaLyricsIn != "artist" {
		t.Fatalf("on: %v in place of %q", got.MediaLyrics, got.MediaLyricsIn)
	}
	if !tt.HasText("In place of") {
		t.Fatalf("no choice once on: %q", tt.Texts())
	}
	clickSwitch(t, s, tt, title)
	if got := s.svc.Preferences.Get(); got.MediaLyrics {
		t.Error("still on")
	}
}
