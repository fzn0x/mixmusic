package main

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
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

// accessRule is one thing screen readers need of what a window shows.
type accessRule struct {
	name string
	// waits is the issue that makes it true of the whole app, and turns the
	// rule on by leaving waits empty: until then only its own test asks it.
	waits string
	// page has the rule asked of whole pages alone, not of a dialog or a
	// small window.
	page bool
	// broken tells what breaks the rule among what a window shows.
	broken func(shown []ui.AccessInfo) []string
}

// each is a rule's broken that asks of one element at a time.
func each(ask func(a ui.AccessInfo) string) func([]ui.AccessInfo) []string {
	return func(shown []ui.AccessInfo) (out []string) {
		for _, a := range shown {
			if why := ask(a); why != "" {
				out = append(out, why)
			}
		}
		return out
	}
}

// accessRules are the rules of every window. An issue that makes one true
// empties its waits, and every page, dialog and window is held to it.
var accessRules = []accessRule{
	{name: "each role has its word on Windows", broken: each(func(a ui.AccessInfo) string {
		if want := roleWord(a.Role); wordsRoles && a.RoleDescription != want && (want != "" || englishRole(a)) {
			return fmt.Sprintf("%q, of role %d, is called %q, not %q", a.Name, a.Role, a.RoleDescription, want)
		}
		return ""
	})},
	{name: "each control has a name", broken: each(func(a ui.AccessInfo) string {
		if a.Name == "" && (controlRoles[a.Role] || a.Focusable || a.Focused) {
			return fmt.Sprintf("a control of role %d at %v has no name", a.Role, a.UnclippedBounds)
		}
		return ""
	})},
	{name: "each toggle says on or off", broken: func(shown []ui.AccessInfo) (out []string) {
		for _, a := range shown {
			if a.Role == ui.RoleButton && slices.Contains(toggleNames(), a.Name) {
				out = append(out, fmt.Sprintf("the toggle %q is a plain button", a.Name))
			}
		}
		return out
	}},
	{name: "the song that plays is the main heading, alone", page: true, broken: func(shown []ui.AccessInfo) []string {
		// The page is read as the first of testTracks plays. A phone's player
		// bar has no heading (barHeads).
		main := headingsIn(shown, headSong)
		if onPhone && len(main) == 0 || len(main) == 1 && strings.EqualFold(main[0], testTracks[0].Title) {
			return nil
		}
		return []string{fmt.Sprintf("the main headings are %q, not %q alone", main, testTracks[0].Title)}
	}},
	{name: "no level of the headings is skipped", broken: func(shown []ui.AccessInfo) (out []string) {
		// The page comes before the player bar, whose heading is over its.
		last := headSong
		for _, a := range shown {
			if a.Role != ui.RoleHeading {
				continue
			}
			if a.Level > last+1 {
				out = append(out, fmt.Sprintf("the heading %q is of level %d, after one of level %d", a.Name, a.Level, last))
			}
			last = a.Level
		}
		return out
	}},
	{name: "each slider has a value in words", broken: each(func(a ui.AccessInfo) string {
		if a.Role == ui.RoleSlider && a.Value == "" {
			return fmt.Sprintf("the slider %q reads as the number %v", a.Name, a.Now)
		}
		return ""
	})},
	{name: "each list has a name", broken: each(func(a ui.AccessInfo) string {
		if a.Role == ui.RoleList && a.Name == "" {
			return fmt.Sprintf("a list at %v has no name", a.UnclippedBounds)
		}
		return ""
	})},
}

// toggleNames are the names of the buttons that turn something on and off,
// which only their colour told.
func toggleNames() []string {
	names := []string{locales.PlayerShuffle(), locales.PlayerRepeatOff(), locales.PlayerRepeatAll(), locales.PlayerRepeatOne(),
		locales.PlayerQueue(), locales.PanelUpNext(), locales.EpisodeLyrics(), locales.EpisodeDetails(), locales.CommentsTitle(),
		locales.TrackInfoSurround(), locales.PlayerLike(), locales.PlayerDislike()}
	// A row's like and dislike are named with its song.
	for _, t := range testTracks {
		names = append(names, locales.TracksLike(t.Title), locales.TracksDislike(t.Title))
	}
	return names
}

// laidOut is what screen readers read of the window's elements, those a
// scroll leaves out of sight too, but for those with no size.
func laidOut(tt *ui.Tester) []ui.AccessInfo {
	return slices.DeleteFunc(tt.AccessAll(), func(a ui.AccessInfo) bool { return a.UnclippedBounds.W <= 0 })
}

// accessBroken tells which of the rules in force what tt holds breaks: a
// whole page of the app, or a part of it.
func accessBroken(tt *ui.Tester, page bool) (out []string) {
	shown := laidOut(tt)
	for _, r := range accessRules {
		if r.waits == "" && (page || !r.page) {
			out = append(out, r.broken(shown)...)
		}
	}
	return out
}

// accessible fails for each thing the window, or the dialog or panel over
// it, breaks of accessRules. where names it in the failure.
func accessible(t *testing.T, where string, tt *ui.Tester) {
	t.Helper()
	for _, why := range accessBroken(tt, false) {
		t.Errorf("%s: %s", where, why)
	}
}

// accessiblePage is accessible of the page of the app at path, whose own rules
// it is held to as well.
func accessiblePage(t *testing.T, where, path string, tt *ui.Tester) {
	t.Helper()
	// The song names Now playing. No panel is open beside the page, whose own
	// title would pass for the page's.
	level := headTitle
	if path == "/now-playing" {
		level = headSong
	}
	if got := headingsOf(tt, level); len(got) != 1 {
		t.Errorf("%s: the headings that name the page are %q", where, got)
	}
	for _, why := range accessBroken(tt, true) {
		t.Errorf("%s: %s", where, why)
	}
}

// TestAccessRules shows each rule a window that breaks it and one that
// keeps it, those that wait for their issue too.
func TestAccessRules(t *testing.T) {
	slider := func() ui.Element { return ui.Slider(ui.NewSignal(0.5), 0, 1).Label("Volume") }
	was := wordsRoles
	wordsRoles = true
	defer func() { wordsRoles = was }()
	for name, v := range map[string]struct{ bad, good func() }{
		"each role has its word on Windows": {
			func() { ui.Text("Library").Role(ui.RoleHeading) },
			func() { withRole(ui.Text("Library"), ui.RoleHeading) },
		},
		"each control has a name": {
			func() { ui.ButtonBase().Style(style.Width(20), style.Height(20)) },
			func() { ui.ButtonBase().Style(style.Width(20), style.Height(20)).Label("Play") },
		},
		"each toggle says on or off": {
			func() { ui.ButtonBase().Style(style.Width(20), style.Height(20)).Label(locales.PlayerShuffle()) },
			func() {
				ui.ButtonBase().Style(style.Width(20), style.Height(20)).Label(locales.PlayerShuffle()).Role(ui.RoleToggleButton).Checked(false)
			},
		},
		"the song that plays is the main heading, alone": {
			func() {
				heading(ui.Text("Library"), headSong)
				heading(ui.Text(testTracks[0].Title), headSong)
			},
			func() {
				heading(ui.Text("Library"), headTitle)
				heading(ui.Text(testTracks[0].Title), headSong)
			},
		},
		"no level of the headings is skipped": {
			func() {
				heading(ui.Text("Library"), headTitle)
				heading(ui.Text("Hidden"), headPart)
			},
			func() {
				heading(ui.Text("Library"), headTitle)
				heading(ui.Text("Albums"), headSection)
				heading(ui.Text("Hidden"), headPart)
				heading(ui.Text("Up next"), headTitle)
				heading(ui.Text(testTracks[0].Title), headSong)
			},
		},
		"each slider has a value in words": {
			func() { slider() },
			func() { slider().Value("50%") },
		},
		"each list has a name": {
			func() { ui.Box().Style(style.Width(20), style.Height(20)).Role(ui.RoleList) },
			func() { ui.Box().Style(style.Width(20), style.Height(20)).Role(ui.RoleList).Label("Tracks") },
		},
	} {
		i := slices.IndexFunc(accessRules, func(r accessRule) bool { return r.name == name })
		if i < 0 {
			t.Errorf("no rule %q", name)
			continue
		}
		if got := accessRules[i].broken(laidOut(newTester(t, nil, v.bad, 200, 200))); len(got) != 1 {
			t.Errorf("%s: the window that breaks it once has %q", name, got)
		}
		if got := accessRules[i].broken(laidOut(newTester(t, nil, v.good, 200, 200))); len(got) != 0 {
			t.Errorf("%s: the window that keeps it has %q", name, got)
		}
	}
}

// TestDialogsAreRead opens a dialog with a button that has no name, which
// fails the test that opens a dialog so (readDialog): the check of every
// other dialog is only as good as this.
func TestDialogsAreRead(t *testing.T) {
	s := newTestShell(t)
	open := ui.NewSignal(false)
	tt := newTester(t, s, func() {
		s.dialog(open, dialogOptions{key: "nameless", title: "Tags"}, func() {
			ui.ButtonBase().Style(style.Width(20), style.Height(20))
		}, nil)
	}, 800, 600)
	open.Set(true)
	tt.Frame()
	tt.Frame()
	got := dialogsBroken[s]
	delete(dialogsBroken, s)
	if len(got) != 1 || !strings.Contains(got[0], "the dialog nameless: a control of role") {
		t.Errorf("a dialog with a nameless button is found to have %q", got)
	}
}

// accessPaths are the app's pages, each of the settings' sections too, those
// a phone hides as well.
func accessPaths() []string {
	paths := []string{"/", "/search", "/explore", "/library", "/library/liked", "/library/mixes",
		"/library/artists", "/library/downloads", "/library/podcasts", "/library/youtube", "/library/spotify",
		"/library/computer", "/library/disliked", "/library/tags", "/album/al-x", "/artist/ar-x",
		"/playlist/pl-road", "/stats", "/now-playing", morePath, "/nowhere"}
	for _, tab := range settingsTabs {
		paths = append(paths, "/settings/"+tab)
	}
	return paths
}

// accessShell is a shell that plays the first of three liked tracks, with
// an album and an artist to show.
func accessShell(t *testing.T) *shell {
	t.Helper()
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
	// The lyrics' page and panel with all they show of a song: its lines, the
	// way they came, their timing.
	s.loads["lyrics:"+testTracks[0].ID] = &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{Synced: true, Source: "Unison", Language: "en", Lines: stageSong}}
	s.p.PlayTracks(testTracks[:3], 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	return s
}

// TestComputerControlsHaveNames reads a computer's window as Narrator, NVDA,
// VoiceOver and Orca get it, in each layout: every page, with each of the
// side panels beside it (#1596).
func TestComputerControlsHaveNames(t *testing.T) {
	for _, layout := range settings.Layouts {
		s := accessShell(t)
		st := s.svc.Preferences.Get()
		st.FollowSystem, st.Theme, st.Layout = false, "mix", layout
		if _, err := s.svc.Preferences.Set(st); err != nil {
			t.Fatal(err)
		}
		s.refresh()
		tt := testerOf(t, s, 1280, 900)
		if got := s.prefs.Peek().Layout; got != layout {
			t.Fatalf("the window has the layout %s, not %s", got, layout)
		}
		s.panel.Set("")
		for _, p := range accessPaths() {
			show(s, tt, p)
			settle(tt)
			accessiblePage(t, fmt.Sprintf("%s, %s", layout, p), p, tt)
		}
		show(s, tt, "/library/liked")
		for _, panel := range []string{panelQueue, panelLyrics, panelComments} {
			s.showPanel(panel)
			drain(s)
			settle(tt)
			if !s.panelOpen(panel) {
				t.Fatalf("%s: the panel %s didn't open", layout, panel)
			}
			if panel == panelLyrics && !tt.HasText(stageSong[0].Text) {
				t.Fatalf("%s: the lyrics panel shows no lyrics: %q", layout, tt.Texts())
			}
			accessible(t, fmt.Sprintf("%s, the panel %s", layout, panel), tt)
		}
	}
}

// TestOtherWindowControlsHaveNames reads the mini player, with each of its
// panels, the floating lyrics and the full-screen lyrics (#1596). The
// full-screen player's own test reads it, and each dialog, the palette
// among them, is read where a test opens it (readDialog).
func TestOtherWindowControlsHaveNames(t *testing.T) {
	_, stage := stageOn(t, stageSong, 15200*time.Millisecond, false)
	accessible(t, "the full-screen lyrics", stage)
	s := miniShell(t, nil)
	tt, f := miniAt(t, s, 100, 100, 420, 132)
	accessible(t, "the mini player", tt)
	for _, panel := range []struct{ key, button string }{
		{settings.MiniQueue, locales.PlayerQueue()}, {settings.MiniLyrics, s.lyricsTitle()}, {settings.MiniOutput, locales.OutputDevice()},
	} {
		click(t, s, tt, panel.button)
		f.settle(t, s)
		if s.mini.panel != panel.key {
			t.Fatalf("the mini player's panel %s didn't open", panel.key)
		}
		accessible(t, "the mini player's panel "+panel.key, tt)
	}
	x := newFloatingTest(t, lyrics.Lyrics{Synced: true, Source: "Unison", Language: "en", Lines: stageSong})
	x.hover(true)
	accessible(t, "the floating lyrics", x.tt)
}

// TestPhoneControlsHaveNames reads the pages of a phone and of a tablet,
// and the now playing sheet's, as VoiceOver and TalkBack get them (#915):
// every control, and every element that takes the focus, has a name, the
// pages' own too, which screen readers read as the page shows.
func TestPhoneControlsHaveNames(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	for _, w := range []int{390, 820} {
		s := accessShell(t)
		tt := testerOf(t, s, w, 900)
		for _, p := range accessPaths() {
			show(s, tt, p)
			settle(tt)
			accessiblePage(t, fmt.Sprintf("%d wide, %s", w, p), p, tt)
		}
	}
	s, tt := sheetShell(t)
	accessible(t, "the now playing sheet", tt)
	for _, page := range []int{sheetLyrics, sheetQueue} {
		s.phone.pages.Set(page)
		redraw(s)
		settle(tt)
		accessible(t, fmt.Sprintf("the sheet's page %d", page), tt)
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
