package main

import (
	"testing"

	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// TestPseudoLocaleLibraryOrder shows Library › Mixes sorted, searched and
// with a pin, and Library › YouTube Music with its playlists' search and
// a playlist hidden, in en-XA: only the names of the mixes and the
// playlists are English.
func TestPseudoLocaleLibraryOrder(t *testing.T) {
	usePseudoLocale(t)
	s := libraryShell(t)
	ids := makeMixes(t, s, "Night drive", "Rainy day")
	if err := s.svc.Collection.SetPinned(library.Mark{ID: ids["Rainy day"], Kind: library.MarkPlaylist, Title: "Rainy day"}, true); err != nil {
		t.Fatal(err)
	}
	s.setPref(func(st *settings.Settings) { st.MixesSort, st.MixesDescending = settings.MixesByTitle, true })
	s.save()
	tt := testerOf(t, s, 1280, 1400)
	tt.SetLocale("en-XA")
	show(s, tt, "/library/mixes")
	checkPseudo(t, "Library › Mixes", tt.Texts(), "Night drive", "Rainy day")
	s.order.mixes.Set("snow day")
	tt.Frame()
	checkPseudo(t, "Library › Mixes searched", tt.Texts(), "snow day")

	youtubeLibraryOf(s, ownPlaylist, savedPlaylist)
	if err := s.svc.Collection.SetHidden(playlistMark(savedPlaylist), true); err != nil {
		t.Fatal(err)
	}
	show(s, tt, "/library/youtube")
	checkPseudo(t, "Library › YouTube Music", tt.Texts(), "Late night", "Chill")
	if xa := locales.In("en-XA"); !tt.HasText(xa.LibraryHiddenHint("YouTube Music")) || !tt.HasText(xa.LibraryShowAgain()) {
		t.Errorf("Hidden doesn't show in en-XA: %q", tt.Texts())
	}
}

// TestPseudoLocaleSidebarMixes shows the sidebar's Your mixes with a pin
// of YouTube Music and a mix, then searched without a match, in en-XA.
func TestPseudoLocaleSidebarMixes(t *testing.T) {
	usePseudoLocale(t)
	s, tt, _ := sideShell(t, "Night drive", "Night drive", "Rainy day")
	tt.SetLocale("en-XA")
	tt.Frame()
	checkPseudo(t, "Your mixes", tt.Texts(), "Night drive", "Rainy day", "Road trip")
	s.sideText().Set("snow day")
	redraw(s)
	if !tt.HasText(locales.In("en-XA").RailNothingMatches("snow day")) {
		t.Errorf("the search without a match says nothing: %q", tt.Texts())
	}
	checkPseudo(t, "Your mixes searched", tt.Texts(), "snow day")
}

// TestPseudoLocaleEditTabs shows Edit tabs with a tab hidden, in en-XA.
func TestPseudoLocaleEditTabs(t *testing.T) {
	usePseudoLocale(t)
	s := libraryShell(t)
	s.setPref(func(st *settings.Settings) { st.LibraryTabs = []settings.Arranged{{Key: "history", Hidden: true}} })
	s.save()
	tt := tester(t, s)
	tt.SetLocale("en-XA")
	show(s, tt, "/library")
	checkPseudo(t, "The Library", tt.Texts())
	s.tabsEditing().Set(true)
	tt.Frame()
	if !tt.HasText(locales.In("en-XA").LibraryEditTabsHint()) {
		t.Errorf("Edit tabs doesn't show: %q", tt.Texts())
	}
	checkPseudo(t, "Edit tabs", tt.Texts())
}
