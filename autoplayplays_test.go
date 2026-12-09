package main

import (
	"fmt"
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// TestAutoplayPlaysRow shows Autoplay plays under Autoplay in Settings ›
// Playback › Sound, Balanced at first, and keeps the choice made (#593).
func TestAutoplayPlaysRow(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 4000)
	show(s, tt, "/settings/playback")
	var above float32
	for _, text := range []string{"Autoplay", "Autoplay plays", "familiar", "balanced", "discover", "Bring back hidden songs"} {
		r, ok := tt.Find(text)
		if !ok || r.H <= 0 || r.Y < above {
			t.Fatalf("Settings › Playback shows %q out of place, at %v: %q", text, r, tt.Texts())
		}
		above = r.Y
	}
	if got := s.svc.Preferences.Get().AutoplayPlays; got != settings.AutoplayBalanced {
		t.Fatalf("Autoplay plays is %q at first", got)
	}
	click(t, s, tt, "discover")
	until(t, s, tt, "Discover chosen", func() bool { return s.svc.Preferences.Get().AutoplayPlays == settings.AutoplayDiscover })
	click(t, s, tt, "familiar")
	until(t, s, tt, "Familiar chosen", func() bool { return s.svc.Preferences.Get().AutoplayPlays == settings.AutoplayFamiliar })
	show(s, tt, settingsPath("", "discover"))
	showsOnly(t, tt, "searching discover", []string{"Autoplay plays"}, []string{"Even loudness", "Crossfade"})
}

// TestBringBackHiddenSongs brings back the songs hidden from suggestions
// with its button, which waits while none is hidden.
func TestBringBackHiddenSongs(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 4000)
	show(s, tt, "/settings/playback")
	if !tt.HasText(locales.AutoplayHiddenDesc(0)) {
		t.Fatalf("no hint of hiding: %q", tt.Texts())
	}
	song := media.Track{ID: "yt:hide0000001", Source: media.SourceYouTube, Title: "Hide me", Artists: []media.Ref{{Name: "Band"}}}
	s.svc.Collection.HideSuggestion(song)
	tt.Frame()
	if !s.svc.Collection.SuggestionHidden(song) || !tt.HasText(locales.AutoplayHiddenDesc(1)) {
		t.Fatalf("a hidden song isn't told: %q", tt.Texts())
	}
	click(t, s, tt, locales.AutoplayHiddenBring())
	if s.svc.Collection.HiddenSuggestions() != 0 || s.svc.Collection.SuggestionHidden(song) {
		t.Error("the song stays hidden")
	}
}

// TestPickedForYouReasons says why each song of Picked for you is there,
// in one line under its artists.
func TestPickedForYouReasons(t *testing.T) {
	s := newTestShell(t)
	song := func(n int) media.Track {
		return media.Track{ID: fmt.Sprintf("yt:pick%07d", n), Source: media.SourceYouTube, Title: fmt.Sprintf("Pick %d", n), Artists: []media.Ref{{Name: "Band"}}}
	}
	picks := []app.Pick{
		{Track: song(1), Reason: app.PickLike},
		{Track: song(2), Reason: app.PickFollow},
		{Track: song(3), Reason: app.PickHistory},
		{Track: song(4), Reason: app.PickSong, Of: "Instant Crush"},
		{Track: song(5), Reason: app.PickArtist, Of: "Band"},
		{Track: song(6), Reason: app.PickNew},
	}
	s.svc.Collection.HideSuggestion(song(6))
	items := s.pickedItems(picks)
	want := []string{"One of your likes", "By an artist you follow", "Back from your history", "Like Instant Crush", "Because you play Band"}
	if len(items) != len(want) {
		t.Fatalf("%d songs, the hidden one among them", len(items))
	}
	for i, it := range items {
		if it.Note != want[i] || it.Track == nil || it.Track.ID != song(i+1).ID {
			t.Errorf("song %d: %q, want %q", i, it.Note, want[i])
		}
	}
	if got := pickReason(app.Pick{Reason: app.PickNew}); got != "New artist for you" {
		t.Errorf("a new artist: %q", got)
	}
}
