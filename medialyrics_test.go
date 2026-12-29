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

// TestPhoneMediaLyricsRows shows the line sung in the notification in
// Settings › Playback › Lyrics on a phone, on at first (#1814), and leaves a
// computer's setting alone, which a computer keeps in Desktop.
func TestPhoneMediaLyricsRows(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	title := locales.LyricsInNotificationTitle()
	onPhone = false
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 4000)
	show(s, tt, "/settings/playback")
	if tt.HasText(title) {
		t.Fatal("a computer shows the notification's row")
	}
	onPhone = true
	s = newTestShell(t)
	tt = testerOf(t, s, 390, 16000)
	show(s, tt, "/settings/playback")
	if !tt.HasText(title) || !tt.HasText("In place of") {
		t.Fatalf("at first: %q", tt.Texts())
	}
	if got := s.svc.Preferences.Get(); !got.NotificationLyrics || got.MediaLyricsIn != "artist" {
		t.Fatalf("at first: on %v, in place of %q", got.NotificationLyrics, got.MediaLyricsIn)
	}
	clickSwitch(t, s, tt, title)
	if got := s.svc.Preferences.Get(); got.NotificationLyrics || got.MediaLyrics {
		t.Errorf("off: %v, and a computer's %v", got.NotificationLyrics, got.MediaLyrics)
	}
	if tt.HasText("In place of") {
		t.Errorf("a choice while off: %q", tt.Texts())
	}
	clickSwitch(t, s, tt, title)
	if got := s.svc.Preferences.Get(); !got.NotificationLyrics || got.MediaLyrics {
		t.Errorf("on again: %v, and a computer's %v", got.NotificationLyrics, got.MediaLyrics)
	}
}

// TestAndroidMediaLyricsRows: Android's notification has a place of its own
// for the line, so the switch comes without a choice, and says so.
func TestAndroidMediaLyricsRows(t *testing.T) {
	for goos, apart := range map[string]bool{"android": true, "ios": false} {
		asDevice(t, goos, 390, 800)
		s := newTestShell(t)
		tt := testerOf(t, s, 390, 16000)
		show(s, tt, "/settings/playback")
		if !tt.HasText(locales.LyricsInNotificationTitle()) || !s.svc.Preferences.Get().NotificationLyrics {
			t.Fatalf("%s: no switch, or off at first", goos)
		}
		if tt.HasText("In place of") == apart {
			t.Errorf("%s: a choice of its place: %v", goos, !apart)
		}
		if tt.HasText(locales.LyricsInNotificationAboutAndroid()) != apart || tt.HasText(locales.LyricsInNotificationAbout()) == apart {
			t.Errorf("%s: the wrong words under the switch", goos)
		}
	}
}
