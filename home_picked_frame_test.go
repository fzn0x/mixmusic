package main

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/i18n"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// TestPickedItemsOnce makes Picked for you's songs once for each answer,
// not on each frame Home draws, and again at once as a song is hidden or
// shown again, or the language changes, whose words the lines of why each
// song is there are in (#1383).
func TestPickedItemsOnce(t *testing.T) {
	s := newTestShell(t)
	first := media.Track{ID: "yt:pick0000001", Source: media.SourceYouTube, Title: "Picked Song", Artists: []media.Ref{{Name: "Band"}}}
	second := media.Track{ID: "yt:pick0000002", Source: media.SourceYouTube, Title: "Other Pick", Artists: []media.Ref{{Name: "Crew"}}}
	picks := []app.Pick{{Track: first, Reason: app.PickLike}, {Track: second, Reason: app.PickHistory}}
	s.loads[homePicked] = &loaded[[]app.Pick]{done: true, value: picks}
	s.loads["releases"] = &loaded[[]media.Release]{done: true}
	tt := homeWindow(t, s, nil)
	if !tt.HasText("Picked Song") || !tt.HasText("Other Pick") {
		t.Fatal("Picked for you doesn't show its songs")
	}
	made := s.home.picked.items
	for range 3 {
		tt.Frame()
	}
	if !sameItems(s.home.picked.items, made) {
		t.Error("Picked for you's songs were made again as Home drew")
	}

	s.svc.Collection.HideSuggestion(first)
	tt.Frame()
	if tt.HasText("Picked Song") || !tt.HasText("Other Pick") {
		t.Error("a song hidden from suggestions stays on Picked for you")
	}
	s.svc.Collection.ShowSuggestion(first)
	tt.Frame()
	if !tt.HasText("Picked Song") {
		t.Error("a song shown again doesn't come back to Picked for you")
	}

	// The language changes in place: the lines of why each song is there
	// are made again in it.
	was := i18n.Locale()
	i18n.SetLocaleFunc(func() string { return i18n.PseudoAccents })
	t.Cleanup(func() { i18n.SetLocaleFunc(func() string { return was }) })
	tt.Frame()
	if !tt.HasText(locales.In(i18n.PseudoAccents).PickedReasonLike()) {
		t.Error("Picked for you's lines stay in the language before")
	}
	i18n.SetLocaleFunc(func() string { return was })

	// Another answer, of the same songs, is made again, so what it tells
	// of them now, as a title, shows.
	made = s.home.picked.items
	again := slices.Clone(picks)
	again[0].Track.Title = "Picked Again"
	s.loads[homePicked] = &loaded[[]app.Pick]{done: true, value: again}
	tt.Frame()
	if sameItems(s.home.picked.items, made) || !tt.HasText("Picked Again") || tt.HasText("Picked Song") {
		t.Error("Picked for you keeps the songs of the answer before")
	}
}

// sameItems reports whether a and b are the same items, not only equal.
func sameItems(a, b []media.Item) bool {
	return len(a) == len(b) && len(a) > 0 && &a[0] == &b[0]
}
