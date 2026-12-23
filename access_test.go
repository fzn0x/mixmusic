package main

import (
	"context"
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// controlRoles are the roles of what the user acts on, which screen
// readers read by name.
var controlRoles = map[ui.AccessRole]bool{
	ui.RoleButton: true, ui.RoleLink: true, ui.RoleCheckBox: true, ui.RoleRadio: true, ui.RoleSwitch: true,
	ui.RoleSlider: true, ui.RoleTextField: true, ui.RolePopUpButton: true, ui.RoleTab: true,
	ui.RoleMenuButton: true, ui.RoleToggleButton: true, ui.RoleComboBox: true, ui.RoleDisclosure: true,
	ui.RoleStepper: true, ui.RoleMenuItem: true, ui.RoleMenuItemCheckBox: true, ui.RoleMenuItemRadio: true,
	ui.RoleOption: true, ui.RoleColorWell: true, ui.RoleSplitter: true, ui.RoleTreeItem: true,
}

// unnamed fails for each control, and each element that takes the focus,
// that shows in the window with no name for screen readers to read.
func unnamed(t *testing.T, where string, tt *ui.Tester) {
	t.Helper()
	for _, a := range tt.AccessAll() {
		if a.Name == "" && !a.Offscreen && a.Bounds.W > 0 && (controlRoles[a.Role] || a.Focusable) {
			t.Errorf("%s: a control of role %d at %v has no name", where, a.Role, a.Bounds)
		}
	}
}

// TestPhoneControlsHaveNames reads the pages of a phone and of a tablet,
// and the now playing sheet's, as VoiceOver and TalkBack get them (#915):
// every control, and every element that takes the focus, has a name, the
// pages' own too, which screen readers read as the page shows.
func TestPhoneControlsHaveNames(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	for _, w := range []int{390, 820} {
		s := newTestShell(t)
		album := media.Album{ID: "al-x", Title: "Paper Lanterns", Source: media.SourceYouTube, Tracks: testTracks[:3]}
		s.loads["album:al-x"] = &loaded[media.Album]{done: true, value: album}
		s.loads["artist:ar-x"] = &loaded[media.Artist]{done: true, value: media.Artist{ID: "ar-x", Name: "Bonobo",
			TopTracks: testTracks[:3], Albums: []media.Album{{ID: "al-1", Title: "Migration"}},
			Related: []media.Ref{{ID: "ar-y", Name: "Tycho"}}}}
		for _, tr := range testTracks[:3] {
			if err := s.svc.Collection.SetLiked(context.Background(), tr, true); err != nil {
				t.Fatal(err)
			}
		}
		s.p.PlayTracks(testTracks[:3], 0)
		s.settle(t, func(st player.State) bool { return st.Playing })
		tt := testerOf(t, s, w, 4000)
		paths := []string{"/", "/search", "/explore", "/library", "/library/liked", "/library/mixes",
			"/library/artists", "/library/downloads", "/library/podcasts", "/library/youtube", "/library/spotify",
			"/library/computer", "/library/disliked", "/library/tags", "/album/al-x", "/artist/ar-x",
			"/playlist/pl-road", "/stats", "/now-playing", morePath, "/nowhere"}
		// Each of the settings' sections, those a phone hides too.
		for _, tab := range settingsTabs {
			paths = append(paths, "/settings/"+tab)
		}
		for _, p := range paths {
			show(s, tt, p)
			settle(tt)
			unnamed(t, fmt.Sprintf("%d wide, %s", w, p), tt)
		}
	}
	s, tt := sheetShell(t)
	unnamed(t, "the now playing sheet", tt)
	for _, page := range []int{sheetLyrics, sheetQueue} {
		s.phone.pages.Page = page
		tt.Frame()
		settle(tt)
		unnamed(t, fmt.Sprintf("the sheet's page %d", page), tt)
	}
}

// TestPageNamedByWhatItShows names an album's page, which the router
// gives screen readers, by the album's title, and by its kind while it
// loads (#915).
func TestPageNamedByWhatItShows(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s := newTestShell(t)
	s.loads["album:al-x"] = &loaded[media.Album]{done: true, value: media.Album{ID: "al-x", Title: "Paper Lanterns",
		Source: media.SourceYouTube, Tracks: testTracks[:1]}}
	s.loads["album:al-wait"] = &loaded[media.Album]{}
	tt := testerOf(t, s, 390, 844)
	for path, want := range map[string]string{"/album/al-x": "Paper Lanterns", "/album/al-wait": locales.CollectionKindAlbum()} {
		show(s, tt, path)
		settle(tt)
		if _, ok := tt.AccessByRole(ui.RoleGroup, want); !ok {
			t.Errorf("%s: no page named %q", path, want)
		}
	}
}
