package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/spotify"
	"github.com/fzn0x/mixmusic/internal/tools"
	"github.com/fzn0x/mixmusic/internal/youtube"
	"github.com/fzn0x/mixmusic/locales"
)

// typeKeys types text into the focused input a letter at a time, a frame
// each, as a user does.
func typeKeys(s *shell, tt *ui.Tester, text string) {
	for _, r := range text {
		tt.Type(string(r))
		drain(s)
		tt.Frame()
	}
}

// boxFocused tells whether the box that searches the settings has the
// keyboard focus, rather than the page around it.
func boxFocused(tt *ui.Tester) bool {
	return tt.Focused("Search the settings") && !tt.Focused("settings")
}

// boxText is the text the box that searches the settings holds.
func boxText(tt *ui.Tester) string {
	a, _ := tt.AccessNamed("Search the settings")
	return a.Value
}

// showsOnly fails unless the window shows every text of want, and none of
// not.
func showsOnly(t *testing.T, tt *ui.Tester, what string, want, not []string) {
	t.Helper()
	for _, w := range want {
		if !tt.HasText(w) {
			t.Errorf("%s doesn't show %q: %q", what, w, tt.Texts())
		}
	}
	for _, n := range not {
		if tt.HasText(n) {
			t.Errorf("%s shows %q", what, n)
		}
	}
}

// TestSettingsFind types in the box of the settings, which shows what
// every section holds of what was typed, and is the location's query;
// Escape clears it, and shows the section again.
func TestSettingsFind(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 2400)
	show(s, tt, "/settings/appearance")
	if boxFocused(tt) {
		t.Error("opening the settings focused the box")
	}
	click(t, s, tt, "Search the settings")
	typeKeys(s, tt, "crossfade")
	tt.Advance(time.Second)
	if got := s.router.Location(); got != "/settings/appearance?q=crossfade" {
		t.Errorf("the location is %q", got)
	}
	if !boxFocused(tt) {
		t.Error("the box lost the focus as the user typed")
	}
	showsOnly(t, tt, "searching crossfade", []string{"sound", "Crossfade"}, []string{"Volume levelling", "Follow the artwork", "Preset"})

	tt.Key(0, ui.KeyEscape)
	drain(s)
	tt.Frame()
	tt.Advance(time.Second)
	if got := s.router.Location(); got != "/settings/appearance" {
		t.Errorf("after Escape the location is %q", got)
	}
	showsOnly(t, tt, "the search cleared", []string{"Follow the artwork"}, []string{"Crossfade"})
	if boxText(tt) != "" {
		t.Errorf("the box holds %q", boxText(tt))
	}
}

// TestSettingsFindMatches searches the settings for words that are in a
// group's title, a section's name, a row's title, description or words, a
// theme's name and nowhere.
func TestSettingsFindMatches(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 6000)
	// The palette's keys, as the user would type them.
	palette := "ctrl+k"
	if runtime.GOOS == "darwin" {
		palette = "cmd+k"
	}
	for _, c := range []struct {
		q         string
		want, not []string
	}{
		{"equalizer", []string{"Equalizer", "Preset", "pre dB", "Spotify notes"}, []string{"Crossfade"}},
		{"bass", []string{"Preset"}, []string{"Crossfade", "pre dB"}},
		{"preamp", []string{"Equalizer", "pre dB"}, []string{"Preset", "Crossfade"}},
		{palette, []string{"Command palette"}, []string{"Like what plays"}},
		{"normalize", []string{"Even loudness", "Volume levelling"}, []string{"Crossfade"}},
		// Other apps' names for turning Even loudness off (#1811).
		{"disable loudness normalization", []string{"Even loudness"}, []string{"Volume levelling", "Crossfade"}},
		{"louder", []string{"Even loudness"}, []string{"Crossfade"}},
		{"drc", []string{"Even loudness"}, []string{"Crossfade"}},
		{"surround", []string{"Play 5.1 surround when a track has it"}, []string{"Volume levelling", "Crossfade"}},
		{"5.1", []string{"Play 5.1 surround when a track has it"}, []string{"Volume levelling", "Crossfade"}},
		{"speakers", []string{"Play 5.1 surround when a track has it"}, []string{"Volume levelling"}},
		{"startup", []string{"Start at login"}, []string{"Close to the tray"}},
		{"version", []string{"Version", "This is the newest version"}, []string{"Crossfade"}},
		{"desktop", []string{"Close to the tray", "Reset settings", "Start at login"}, []string{"Crossfade"}},
		{"TRAY", []string{"Close to the tray"}, []string{"Media keys", "Crossfade"}},
		{"aurora", []string{"Aurora", "Theme: Aurora"}, []string{"Mochi", "Crossfade"}},
		{"lévelling", []string{"Volume levelling"}, []string{"Crossfade"}},
		{"follow each other", []string{"Crossfade"}, []string{"Volume levelling"}},
		{"settings.json", []string{"Settings file"}, []string{"Crossfade", "Close to the tray"}},
		{"config", []string{"Settings file"}, []string{"Crossfade"}},
		{"music video", []string{"Show the video of music videos", "Show or hide the video of music videos"}, []string{"Crossfade", "Autoplay"}},
		{"3 mb a minute", []string{"Show the video of music videos"}, []string{"Crossfade"}},
		{"translate", []string{"lyrics", "Translate lyrics to"}, []string{"Crossfade", "Preset"}},
		{"unison", []string{"Translate lyrics to"}, []string{"Crossfade"}},
		{"wallpaper", []string{"Colours from a file"}, []string{"Follow the artwork", "Crossfade"}},
		{"pywal", []string{"Colours from a file"}, []string{"Follow the artwork", "Crossfade"}},
		{"zzzz", []string{"No setting matches “zzzz”."}, []string{"Crossfade", "Close to the tray"}},
	} {
		show(s, tt, settingsPath("", c.q))
		showsOnly(t, tt, "searching "+c.q, c.want, c.not)
		show(s, tt, "/")
	}
}

// TestSettingsFindLocation opens the settings searched: the search is
// part of their location, which Back and Forward bring back, while the
// settings opened as usual show unsearched.
func TestSettingsFindLocation(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 2400)
	show(s, tt, settingsPath("playback", "tray"))
	if boxText(tt) != "tray" || !tt.HasText("Close to the tray") || tt.HasText("Crossfade") {
		t.Fatalf("the box holds %q; the page shows %q", boxText(tt), tt.Texts())
	}
	show(s, tt, "/explore")
	click(t, s, tt, "Back")
	tt.Advance(time.Second)
	if got := s.router.Location(); got != "/settings/playback?q=tray" || boxText(tt) != "tray" {
		t.Errorf("Back went to %q, the box holding %q", got, boxText(tt))
	}
	click(t, s, tt, "settings")
	tt.Advance(time.Second)
	if got := s.router.Location(); got != "/settings" || boxText(tt) != "" {
		t.Errorf("the rail's settings went to %q, the box holding %q", got, boxText(tt))
	}
	if !tt.HasText("Follow the artwork") || tt.HasText("Close to the tray") {
		t.Errorf("the settings opened show %q", tt.Texts())
	}
}

// TestSettingsFindPivot leaves the search for the section chosen.
func TestSettingsFindPivot(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 2400)
	show(s, tt, settingsPath("appearance", "crossfade"))
	click(t, s, tt, "desktop")
	tt.Advance(time.Second)
	if got := s.router.Location(); got != "/settings/desktop" {
		t.Errorf("the pivot went to %q", got)
	}
	showsOnly(t, tt, "the pivot", []string{"Close to the tray"}, []string{"Crossfade"})
	if boxText(tt) != "" {
		t.Errorf("the box still holds %q", boxText(tt))
	}
}

// TestSettingsFindKeyboard changes a setting the search found with the
// keyboard: Tab goes from the box into what it found.
func TestSettingsFindKeyboard(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 2400)
	show(s, tt, "/settings")
	click(t, s, tt, "Search the settings")
	typeKeys(s, tt, "levelling")
	before := s.svc.Preferences.Get().Normalize
	focused := func() bool { return tt.Focused("Volume levelling") && !tt.Focused("settings") }
	for range 3 {
		if focused() {
			break
		}
		tt.Key(0, ui.KeyTab)
		tt.Frame()
	}
	if !focused() {
		t.Fatal("Tab doesn't go from the box to the switch found")
	}
	tt.Key(0, ui.KeySpace)
	drain(s)
	tt.Frame()
	if s.svc.Preferences.Get().Normalize == before {
		t.Error("Space on the switch the search found changed nothing")
	}
	if s.p.State().Playing {
		t.Error("Space played")
	}
}

// TestSettingsFindEverything searches for what nearly every setting holds:
// every section builds at once, without two of their elements sharing a
// key, and a plugin installed is found.
func TestSettingsFindEverything(t *testing.T) {
	s := newTestShell(t)
	dir := filepath.Join(s.svc.System.Info().DataDir, "addons", "plugins", "hello")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{
		"plugin.json": `{"id": "hello", "name": "Hello", "version": "1.0.0", "author": "A", "description": "Says hello", "main": "index.js"}`,
		"index.js":    "export default () => {}",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s.svc.Addons.Reload()
	s.refresh()
	tt := testerOf(t, s, 1280, 12000)
	for _, q := range []string{"e", "a", "s", "says hello"} {
		show(s, tt, settingsPath("playback", q))
		if !tt.HasText("Hello 1.0.0") {
			t.Errorf("searching %q doesn't find the plugin: %q", q, tt.Texts())
		}
	}
}

// paneTexts are the texts the settings at path show but those the home
// page shows too: the rail's, the top bar's, the queue's and the player
// bar's.
func paneTexts(t *testing.T, s *shell, path string) []string {
	t.Helper()
	tt := testerOf(t, s, 1280, 9000)
	show(s, tt, "/")
	base := tt.Texts()
	show(s, tt, path)
	var out []string
	for _, x := range tt.Texts() {
		if i := slices.Index(base, x); i >= 0 {
			base = slices.Delete(base, i, i+1)
			continue
		}
		out = append(out, x)
	}
	return out
}

// TestSettingsFindNothingElse searches the settings for what nothing holds,
// in every state of the accounts, the tools and the add-ons that shows
// something more: nothing shows but the empty line, as every block of the
// sections goes through the search. A block that doesn't shows here.
func TestSettingsFindNothingElse(t *testing.T) {
	for _, c := range []struct {
		name string
		set  func(s *shell)
	}{
		{"signed out", func(s *shell) {}},
		{"refused", func(s *shell) {
			s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{
				Spotify: app.SpotifyAccount{SignedIn: true, Error: "refused"},
				YouTube: app.YouTubeAccount{SignedIn: true, Error: "expired"},
				Lastfm:  app.LastfmAccount{Connected: true, Expired: true, Name: "someone"},
			}}
		}},
		{"signed in", func(s *shell) {
			s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{
				Spotify: app.SpotifyAccount{SignedIn: true},
				YouTube: app.YouTubeAccount{SignedIn: true},
				Lastfm:  app.LastfmAccount{Connected: true, Name: "someone"},
			}}
			s.loads["channels"] = &loaded[[]app.YouTubeChannel]{done: true, value: channelsOf([]youtube.AccountChannel{
				{Name: "Me", Current: true}, {Name: "My band", PageID: "b"},
			})}
			s.setPref(func(st *settings.Settings) { st.SpotifyPlayback = settings.SpotifyPlaybackHere })
		}},
		{"on spotify connect", func(s *shell) {
			s.setPref(func(st *settings.Settings) {
				st.SpotifyPlayback, st.FollowSystem, st.DiscordPresence = settings.SpotifyPlaybackConnect, true, true
			})
			s.loads["devices"] = &loaded[[]spotify.Device]{done: true}
			s.licenseOpen = 0
		}},
		{"the TV build with a new version out", func(s *shell) {
			was := onTVBuild
			t.Cleanup(func() { onTVBuild = was })
			onTVBuild = func() bool { return true }
			s.loads["release"] = &loaded[app.Release]{done: true, value: app.Release{Version: "9.9.9", Newer: true,
				Download: "https://github.com/fzn0x/mixmusic/releases/download/v9.9.9/mixmusic-9.9.9-android-tv-arm64-v8a.apk", File: "mixmusic-9.9.9-android-tv-arm64-v8a.apk"}}
		}},
		{"looking for the tools", func(s *shell) { s.loads["tools"] = &loaded[tools.Status]{} }},
		{"colours from matugen", func(s *shell) { s.setPref(func(st *settings.Settings) { st.ColorSource = settings.ColorsMatugen }) }},
		{"colours from a file of one's own", func(s *shell) {
			s.setPref(func(st *settings.Settings) {
				st.ColorSource, st.ColorFile = settings.ColorsFile, filepath.Join(t.TempDir(), "colors.json")
			})
		}},
		{"add-ons that didn't load", func(s *shell) {
			for _, kind := range []string{"themes", "plugins"} {
				if err := os.MkdirAll(filepath.Join(s.svc.System.Info().DataDir, "addons", kind, "broken"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			s.svc.Addons.Reload()
			s.refresh()
			if len(s.inv.Problems) != 2 {
				t.Fatalf("the add-ons' problems are %+v", s.inv.Problems)
			}
		}},
	} {
		s := newTestShell(t)
		c.set(s)
		for _, x := range paneTexts(t, s, settingsPath("", "zzzz")) {
			switch {
			// The page's title, which the router announces, shows too.
			case x == "settings", x == "Settings", x == "Search the settings", x == "zzzz", x == "No setting matches “zzzz”.",
				slices.Contains(settingsTabs, x):
			default:
				t.Errorf("%s, a search that found nothing shows %q", c.name, x)
			}
		}
	}
}

// TestSettingsGroupsTold has assistive technology read each group of the
// settings as a group of its name, with its rows in it, in its section and
// searched for, on a computer: in one list, a search's hundreds of
// elements held the window up at each letter on Linux (#1726). A search
// tells no group it found nothing in, and phones, tablets and TVs, whose
// screen readers stop at each named group, tell none at all.
func TestSettingsGroupsTold(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{false, true} {
		onPhone = phone
		s := newTestShell(t)
		tt := testerOf(t, s, 1280, 2400)
		for _, at := range []struct {
			path     string
			has, not []string
		}{
			{"/settings/playback", []string{locales.PlaybackSound(), locales.VideosGroup()}, nil},
			{"/settings/playback?q=crossfade", []string{locales.PlaybackSound()}, []string{locales.VideosGroup()}},
		} {
			show(s, tt, at.path)
			for _, name := range at.has {
				name = s.lk.words(name)
				if _, ok := tt.AccessByRole(ui.RoleHeading, name); !ok {
					t.Errorf("phone %v, %s doesn't show the title %q", phone, at.path, name)
				}
				if _, ok := tt.AccessByRole(ui.RoleGroup, name); ok == phone {
					t.Errorf("phone %v, %s: the group %q is told: %v", phone, at.path, name, ok)
				}
			}
			if !phone {
				g, _ := tt.AccessByRole(ui.RoleGroup, s.lk.words(locales.PlaybackSound()))
				row, ok := tt.AccessByRole(ui.RoleSlider, locales.CrossfadeTitle())
				in, box := row.UnclippedBounds, g.UnclippedBounds
				if !ok || in.Y < box.Y || in.Y+in.H > box.Y+box.H || in.X < box.X || in.X+in.W > box.X+box.W {
					t.Errorf("%s: the crossfade, at %v, isn't in its group, at %v", at.path, in, box)
				}
			}
			for _, name := range at.not {
				if _, ok := tt.AccessByRole(ui.RoleGroup, s.lk.words(name)); ok {
					t.Errorf("phone %v, %s tells the group %q, which it found nothing in", phone, at.path, name)
				}
			}
		}
	}
}

// TestSettingsFindColorFile searches for the colour file's row, which
// shows while the colours come from a file, by its title, its links and
// the file it reads.
func TestSettingsFindColorFile(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 6000)
	show(s, tt, settingsPath("", "template"))
	showsOnly(t, tt, "searching template with no colour file", nil, []string{"Colour file", "copy the template"})
	s.setPref(func(st *settings.Settings) { st.ColorSource = settings.ColorsMatugen })
	s.save()
	s.refresh()
	for _, q := range []string{"colour file", "color file", "template", "matugen"} {
		show(s, tt, settingsPath("", q))
		showsOnly(t, tt, "searching "+q, []string{"Colour file", "how to set it up", "copy the template"}, []string{"Text size", "Crossfade"})
	}
	s.setPref(func(st *settings.Settings) {
		st.ColorSource, st.ColorFile = settings.ColorsFile, filepath.Join(t.TempDir(), "mine.json")
	})
	s.save()
	s.refresh()
	for _, q := range []string{"mine.json", "choose"} {
		show(s, tt, settingsPath("", q))
		showsOnly(t, tt, "searching "+q, []string{"Colour file", "Choose a colour file"}, []string{"copy the template", "Crossfade"})
	}
}

// TestSettingsFindForms searches for a sign-in's button, which shows with
// the fields it needs.
func TestSettingsFindForms(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 6000)
	show(s, tt, settingsPath("", "sign in"))
	showsOnly(t, tt, "searching sign in", []string{"Client ID", "sign in to spotify", "sign in to youtube music"}, nil)
	show(s, tt, settingsPath("", "connect"))
	showsOnly(t, tt, "searching connect", []string{"API key", "Shared secret", "connect to last.fm"}, nil)

	// Signed in, the rows of the accounts are found by their buttons.
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{
		Spotify: app.SpotifyAccount{SignedIn: true}, YouTube: app.YouTubeAccount{SignedIn: true},
		Lastfm: app.LastfmAccount{Connected: true, Name: "someone"},
	}}
	s.loads["channels"] = &loaded[[]app.YouTubeChannel]{done: true}
	show(s, tt, settingsPath("", "sign out"))
	showsOnly(t, tt, "signed in, searching sign out", []string{"Search, your library and playback of Spotify.", "Your home feed, your library, and likes that reach YouTube Music.", "disconnect"}, []string{"Client ID"})
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true}

	// The button reads the Client ID's draft, which its row made.
	s.drafts["client-id"] = &draft{text: ui.NewSignal("0123456789abcdef0123456789abcdef")}
	show(s, tt, settingsPath("", "redirect uri"))
	if !tt.HasText("Client ID") || !tt.HasText("sign in to spotify") {
		t.Errorf("searching redirect uri shows %q", tt.Texts())
	}
}

// TestSettingsFindSpellings finds the settings spelled either way, at every
// letter typed.
func TestSettingsFindSpellings(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 6000)
	for _, c := range []struct{ word, finds string }{
		{"colour", "Accent colour"}, {"color", "Accent colour"},
		{"equaliser", "Shape the sound of YouTube Music with ten bands and a preamp."},
		{"equalizer", "Shape the sound of YouTube Music with ten bands and a preamp."},
		{"leveling", "Volume levelling"}, {"levelling", "Volume levelling"},
		{"licence", "libopus, which decodes Opus audio"},
		{"normalise", "Volume levelling"},
	} {
		for n := 4; n <= len(c.word); n++ {
			q := c.word[:n]
			show(s, tt, settingsPath("", q))
			if !tt.HasText(c.finds) {
				t.Errorf("%q doesn't find %q: %q", q, c.finds, tt.Texts())
			}
		}
	}
}

func TestSearchFold(t *testing.T) {
	for in, want := range map[string]string{
		"Accent colour":    "accent colour accent color",
		"Équalizer":        "equalizer equaliser",
		"Volume levelling": "volume levelling volume leveling",
		"Crossfade":        "crossfade",
	} {
		if got := searchFold(in); got != want {
			t.Errorf("searchFold(%q) = %q, not %q", in, got, want)
		}
	}
}

// TestSettingsFindShowIn opens a found group's section, which Back leaves
// for the search again. The link names the group to screen readers.
func TestSettingsFindShowIn(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 2400)
	show(s, tt, settingsPath("appearance", "crossfade"))
	click(t, s, tt, "Show sound in playback")
	tt.Advance(time.Second)
	if got := s.router.Location(); got != "/settings/playback" {
		t.Errorf("show in went to %q", got)
	}
	showsOnly(t, tt, "the section shown", []string{"Volume levelling", "Crossfade"}, []string{"Show sound in playback"})
	click(t, s, tt, "Back")
	tt.Advance(time.Second)
	if got := s.router.Location(); got != "/settings/appearance?q=crossfade" || boxText(tt) != "crossfade" {
		t.Errorf("Back went to %q, the box holding %q", got, boxText(tt))
	}
	showsOnly(t, tt, "Back", []string{"Crossfade"}, []string{"Volume levelling"})
}

// TestSettingsFindLinkKeyboard hides a phone's soft keyboard as a link of
// what the search of the settings found opens a section, which it covered
// half of (#1652): a group's link, a link in a group's words, and a group's
// on a page Back returned to, after another page of the settings.
func TestSettingsFindLinkKeyboard(t *testing.T) {
	const w, h = 400, 2400
	for _, c := range []struct {
		name, find, link, opens string
		back                    bool
	}{
		{"a group", "crossfade", "Show sound in playback", "/settings/playback", false},
		{"words", "spotify tracks", "accounts", "/settings/accounts", false},
		{"after Back", "crossfade", "Show sound in playback", "/settings/playback", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			asDevice(t, "android", w, h)
			s := newTestShell(t)
			tt := testerOf(t, s, w, h)
			show(s, tt, "/settings/appearance")
			if c.back {
				show(s, tt, "/library")
				show(s, tt, "/settings/playback")
				for range 2 {
					s.router.Back()
					drain(s)
					settle(tt)
				}
			}
			click(t, s, tt, "Search the settings")
			typeKeys(s, tt, c.find)
			if active, _ := tt.TextInputActive(); !active {
				t.Fatal("the box doesn't take text")
			}
			link, ok := tt.AccessByRole(ui.RoleLink, c.link)
			if !ok {
				t.Fatalf("no link %q: %q", c.link, tt.Texts())
			}
			at := pt(link.Bounds.X+link.Bounds.W/2, link.Bounds.Y+link.Bounds.H/2)
			tt.FingerDown(at)
			tt.FingerUp(at)
			drain(s)
			settle(tt)
			if got := s.router.Location(); got != c.opens {
				t.Errorf("the link went to %q", got)
			}
			if active, _ := tt.TextInputActive(); active {
				t.Error("the keyboard still takes text")
			}
		})
	}
}

// TestSettingsFindReveal shows a found group in its section, scrolled to
// it, from the search in another section and in its own.
func TestSettingsFindReveal(t *testing.T) {
	for _, from := range []string{"appearance", "playback"} {
		s := newTestShell(t)
		tt := testerOf(t, s, 1280, 820)
		show(s, tt, settingsPath(from, "tracks kept"))
		click(t, s, tt, "Show offline cache in playback")
		tt.Advance(time.Second)
		drain(s)
		tt.Frame()
		if got := s.router.Location(); got != "/settings/playback" {
			t.Errorf("from %s, show in went to %q", from, got)
		}
		if r, ok := tt.Find("offline cache"); !ok || r.Y < 0 || r.Y > 820 {
			t.Errorf("from %s, the group isn't in view: %v %v", from, r, ok)
		}
		if s.find.reveal != "" {
			t.Errorf("from %s, the group to show stays %q", from, s.find.reveal)
		}
		settled(t, tt)
	}
}

// TestSettingsFindTells tells screen readers how many settings the search
// found, once, after the typing pauses.
func TestSettingsFindTells(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 2400)
	show(s, tt, "/settings")
	click(t, s, tt, "Search the settings")
	tt.Announcements()
	for _, c := range []struct {
		typed string
		heard []string
	}{
		// Close to the tray, and the floating lyrics, which show in the tray
		// too.
		{"tray", []string{"2 matches"}},
		{" zz", []string{"No setting matches tray zz"}},
	} {
		typeKeys(s, tt, c.typed)
		if got := tt.Announcements(); len(got) != 0 {
			t.Errorf("typing %q, screen readers heard %q at once", c.typed, got)
		}
		tt.Advance(2 * time.Second)
		if got := tt.Announcements(); !slices.Equal(got, c.heard) {
			t.Errorf("typing %q, screen readers heard %q", c.typed, got)
		}
		tt.Advance(2 * time.Second)
		if again := tt.Announcements(); len(again) != 0 {
			t.Errorf("typing %q, screen readers heard %q again", c.typed, again)
		}
		settled(t, tt)
	}
}

// TestSettingsFindAsksNothing searches the settings for what neither the
// newest version nor the account's channels hold: the search asks GitHub
// and YouTube for neither.
func TestSettingsFindAsksNothing(t *testing.T) {
	s := newTestShell(t)
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{YouTube: app.YouTubeAccount{SignedIn: true}}}
	tt := testerOf(t, s, 1280, 6000)
	s.forget("release")
	show(s, tt, settingsPath("", "tray"))
	if !tt.HasText("Close to the tray") {
		t.Fatalf("the search shows %q", tt.Texts())
	}
	for _, key := range []string{"release", "channels"} {
		if _, asked := s.loads[key]; asked {
			t.Errorf("the search asked for the %s", key)
		}
	}
}

// runCommand runs the command id, as its shortcut does.
func runCommand(t *testing.T, s *shell, tt *ui.Tester, id string) {
	t.Helper()
	for _, cmd := range s.commands() {
		if cmd.id == id {
			cmd.run()
			drain(s)
			tt.Frame()
			tt.Advance(time.Second)
			return
		}
	}
	t.Fatalf("no command %s", id)
}

// TestPaletteSearchesSettings searches the settings from the command
// palette, whose last entry does: with no command found, it is the second.
// The box has the focus then, which Tab leaves for what it found.
func TestPaletteSearchesSettings(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 2400)
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	tt.Type("crossfade")
	tt.Frame()
	if !tt.HasText("Search the settings for “crossfade”") {
		t.Fatalf("the palette shows %q", tt.Texts())
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	drain(s)
	tt.Frame()
	tt.Advance(time.Second)
	if got := s.router.Location(); got != "/settings?q=crossfade" {
		t.Errorf("the palette went to %q", got)
	}
	if !tt.HasText("Crossfade") || boxText(tt) != "crossfade" {
		t.Errorf("the settings show %q, the box %q", tt.Texts(), boxText(tt))
	}
	if !boxFocused(tt) {
		t.Error("the box hasn't the focus")
	}

	// A command found comes before the search of the settings.
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	tt.Type("lyrics")
	tt.Frame()
	texts := tt.Texts()
	if a, b := slices.Index(texts, "Show or hide the lyrics"), slices.Index(texts, "Search the settings for “lyrics”"); a < 0 || b < a {
		t.Errorf("the palette shows %q", texts)
	}
}

// TestSettingsSearchCommand focuses the box from anywhere: from another
// page, the settings open unsearched; on the settings, the search stays.
func TestSettingsSearchCommand(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 2400)
	show(s, tt, settingsPath("", "tray"))
	show(s, tt, "/explore")
	runCommand(t, s, tt, "go.settingsSearch")
	if got := s.router.Location(); got != "/settings" || boxText(tt) != "" {
		t.Errorf("the command went to %q, the box holding %q", got, boxText(tt))
	}
	if !boxFocused(tt) {
		t.Fatal("the box hasn't the focus")
	}
	// Space types in the box, rather than playing.
	typeKeys(s, tt, "media keys")
	if got := s.router.Location(); got != "/settings?q=media+keys" {
		t.Errorf("typing went to %q", got)
	}
	if s.p.State().Playing {
		t.Error("Space played")
	}

	show(s, tt, settingsPath("desktop", "tray"))
	runCommand(t, s, tt, "go.settingsSearch")
	if got := s.router.Location(); got != "/settings/desktop?q=tray" || boxText(tt) != "tray" || !boxFocused(tt) {
		t.Errorf("on the settings, the command went to %q, the box holding %q, focused %v", got, boxText(tt), boxFocused(tt))
	}
}

// TestPaletteFocusesSettingsSearch has the box take the focus as the palette,
// which gives it back to what had it, runs either search of the settings: from
// any page, whether the settings showed before or not, and on the settings,
// from a computer and a phone. The settings opened later don't take it.
func TestPaletteFocusesSettingsSearch(t *testing.T) {
	const back = "back"
	for _, c := range []struct {
		pages      []string
		here, find string // where each search leads, typed "tray" after the first
	}{
		{[]string{"/explore"}, "/settings?q=tray", "/settings?q=crossfade"},
		{[]string{"/settings", "/explore"}, "/settings?q=tray", "/settings?q=crossfade"},
		{[]string{"/settings/playback?q=fade", "/explore", "/library"}, "/settings?q=tray", "/settings?q=crossfade"},
		{[]string{"/explore", "/settings"}, "/settings?q=tray", "/settings?q=crossfade"},
		{[]string{"/settings/playback"}, "/settings/playback?q=tray", "/settings?q=crossfade"},
		{[]string{"/settings", "/explore", "/settings/playback", back, back}, "/settings?q=tray", "/settings?q=crossfade"},
		{[]string{"/settings/playback?from=link"}, "/settings/playback?q=tray", "/settings?q=crossfade"},
	} {
		for _, phone := range []bool{false, true} {
			for _, typed := range []string{"search the settings", "crossfade"} {
				t.Run(fmt.Sprint(c.pages, phone, typed), func(t *testing.T) {
					w, h := 1280, 900
					if phone {
						w, h = 412, 915
						asDevice(t, "android", w, h)
					}
					s := newTestShell(t)
					tt := testerOf(t, s, w, h)
					for _, page := range c.pages {
						if page == back {
							s.router.Back()
							drain(s)
							tt.Frame()
							tt.Advance(time.Second)
							continue
						}
						show(s, tt, page)
					}
					tt.Key(ui.Cmd, ui.KeyK)
					tt.Frame()
					tt.Type(typed)
					tt.Frame()
					tt.Key(0, ui.KeyDown) // past the search for music
					tt.Frame()
					tt.Key(0, ui.KeyEnter)
					drain(s)
					tt.Frame()
					tt.Advance(time.Second)
					if !boxFocused(tt) {
						t.Fatalf("at %q, the box hasn't the focus", s.router.Location())
					}
					want := c.find
					if typed != "crossfade" {
						want = c.here
						typeKeys(s, tt, "tray")
					}
					if got := s.router.Location(); got != want {
						t.Errorf("the search is at %q, not %q", got, want)
					}
					show(s, tt, "/explore")
					show(s, tt, "/settings")
					if boxFocused(tt) {
						t.Error("the settings opened later take the focus")
					}
				})
			}
		}
	}
}

// TestSettingsSearchSliding runs the command as one page of the settings
// slides in over another: the box shown takes the focus, not the one
// leaving.
func TestSettingsSearchSliding(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 2400)
	show(s, tt, "/settings")
	s.navigate("/settings/playback")
	drain(s)
	tt.Frame()
	runCommand(t, s, tt, "go.settingsSearch")
	if !boxFocused(tt) {
		t.Fatal("the box shown hasn't the focus")
	}
	typeKeys(s, tt, "tray")
	if got := s.router.Location(); got != "/settings/playback?q=tray" {
		t.Errorf("typing went to %q", got)
	}
}

// TestSettingsFindSlides opens a section from the search of every section,
// whose page slides in over the search's: both build at once a while,
// each with its own search, and the one leaving neither takes the box's
// text nor tells screen readers anything.
func TestSettingsFindSlides(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 2400)
	show(s, tt, settingsPath("", "desktop"))
	tt.Announcements()
	click(t, s, tt, "Show on the desktop in desktop")
	for range 5 {
		tt.Advance(16 * time.Millisecond)
		if boxText(tt) != "" {
			t.Fatalf("as the section slides in, the box holds %q", boxText(tt))
		}
	}
	tt.Advance(time.Second)
	if got := s.router.Location(); got != "/settings/desktop" {
		t.Errorf("show in went to %q", got)
	}
	showsOnly(t, tt, "the section", []string{"Close to the tray", "Search the settings"}, []string{"Show on the desktop in desktop"})
	for _, a := range tt.Announcements() {
		if strings.Contains(a, "match") {
			t.Errorf("screen readers heard %q", a)
		}
	}
}
