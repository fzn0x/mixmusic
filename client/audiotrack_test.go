package main

import (
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// testDubs are the audio tracks of a video of TestAudioTrackButton.
var testDubs = []player.AudioTrack{
	{ID: "en-US", Kind: player.TrackOriginal, Name: "English (US) original"},
	{ID: "es-US", Kind: player.TrackAutoDubbed, Name: "Spanish (US)"},
	{ID: "pt", Kind: player.TrackDubbed, Name: "Portuguese"},
	{ID: "pt-BR", Kind: player.TrackDubbed, Name: "Portuguese (BR)"},
	{ID: "iw", Kind: player.TrackDubbed, Name: "Hebrew"},
	{ID: "en-US-desc", Kind: player.TrackDescription, Name: "English (US) descriptive"},
}

// TestAudioTrackButton shows the Audio track button by the player only
// while the video that plays has several audio tracks, whose menu names
// them in the language shown, the one that plays checked, and plays the
// one chosen; the track's own menu has them too.
func TestAudioTrackButton(t *testing.T) {
	dubbedTracks.Store(testTracks[2].ID, testDubs)
	t.Cleanup(func() { dubbedTracks.Delete(testTracks[2].ID) })
	s := newTestShell(t)
	tt := tester(t, s)
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool {
		return st.Playing && st.Source != nil && st.Source.Track.ID == testTracks[0].ID
	})
	tt.Frame()
	if _, ok := tt.Find("Audio track"); ok {
		t.Fatal("the Audio track button shows for a video of one track")
	}
	s.p.PlayAt(2)
	s.settle(t, func(st player.State) bool { return st.Playing && audioTracksOf(st) != nil })
	tt.Frame()
	if err := tt.Click("Audio track"); err != nil {
		t.Fatalf("%v: shown %q", err, tt.Texts())
	}
	want := []string{"English (Original)", "Spanish (Auto-dubbed)", "Portuguese pt (Dubbed)", "Portuguese pt-BR (Dubbed)",
		"Hebrew (Dubbed)", "English (Audio description)"}
	if got := tt.Menu(); !slices.Equal(got, want) {
		t.Fatalf("menu %q, want %q", got, want)
	}
	if err := tt.ChooseMenuItem("Spanish (Auto-dubbed)"); err != nil {
		t.Fatal(err)
	}
	s.settle(t, func(st player.State) bool { return st.Source != nil && st.Source.AudioTrack == "es-US" })

	// The menu of the track that plays, of an album's page, where its title
	// isn't the player bar's.
	listed := testTracks[2]
	listed.Title = "Strobe, as listed"
	s.loads["album:al-x"] = &loaded[media.Album]{done: true, value: media.Album{ID: "al-x", Title: "Dubs", Source: media.SourceYouTube,
		Tracks: []media.Track{testTracks[1], listed}}}
	show(s, tt, "/album/al-x")
	if err := tt.RightClick(listed.Title); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Audio track", "English (Original)"); err != nil {
		t.Fatalf("%v: the menu holds %q", err, tt.Menu())
	}
	s.settle(t, func(st player.State) bool { return st.Source != nil && st.Source.AudioTrack == "en-US" })
	// Another track's has none.
	if err := tt.RightClick(testTracks[1].Title); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(tt.Menu(), "Audio track") {
		t.Errorf("the menu of a track that doesn't play holds %q", tt.Menu())
	}
}

// TestAudioLanguages offers Original first, then the languages of a code
// of two letters, and Chinese in its traditional script.
func TestAudioLanguages(t *testing.T) {
	codes, labels := audioLanguages()
	if codes[0] != "" || labels[0] != "Original" || len(codes) != len(labels) {
		t.Fatalf("%q, %q", codes[:2], labels[:2])
	}
	for _, c := range codes[1:] {
		if len(c) != 2 && c != "zh-Hant" {
			t.Errorf("%q has no code of two letters", c)
		}
	}
	for _, want := range []string{"es", "he", "zh", "zh-Hant", "tl"} {
		if !slices.Contains(codes, want) {
			t.Errorf("no %q", want)
		}
	}
}

// TestTrackInfoAudioTrack names the audio track that plays in Track info.
func TestTrackInfoAudioTrack(t *testing.T) {
	info := app.TrackInfo{Plays: app.PlaysEngine, AudioTrack: &testDubs[1]}
	rows := trackFacts(testTracks[2], info)
	if !slices.Contains(rows, infoRow{"Audio track", "Spanish (Auto-dubbed)", false}) {
		t.Errorf("rows %+v", rows)
	}
	if rows := trackFacts(testTracks[2], app.TrackInfo{Plays: app.PlaysEngine}); slices.ContainsFunc(rows, func(r infoRow) bool { return r.label == "Audio track" }) {
		t.Errorf("an Audio track row of a video of one: %+v", rows)
	}
}

// TestAudioLanguageSetting chooses Basque in Settings › Playback, where
// Audio language tells what it does, Original at first.
func TestAudioLanguageSetting(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 3200)
	show(s, tt, "/settings/playback")
	if !tt.HasText("Audio language") || !tt.HasText(locales.AudioLanguageDescription()) {
		t.Fatalf("no Audio language row: %q", tt.Texts())
	}
	click(t, s, tt, "Original")
	click(t, s, tt, "Basque")
	until(t, s, tt, "Basque saved", func() bool { return s.svc.Preferences.Get().AudioLanguage == "eu" })
}
