package settings

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
)

func TestDefaultIsClean(t *testing.T) {
	d := Default()
	a, _ := json.Marshal(d)
	b, _ := json.Marshal(d.Clean())
	if string(a) != string(b) {
		t.Errorf("Clean changed the defaults:\n%s\n%s", a, b)
	}
}

func TestCleanClampsAndRepairs(t *testing.T) {
	s := Settings{
		Appearance: Appearance{
			Theme:     "../../etc",
			Accent:    "red; background: url(x)",
			FontScale: 5,
		},
		Playback: Playback{
			SpotifyPlayback: "nonsense",
			Crossfade:       60,
			Volume:          -1,
			Equalizer:       Equalizer{Gains: []float64{99, -99}},
		},
		Tools: Tools{JSRuntime: "python"},
		Addons: Addons{
			EnabledPlugins: []string{"sleep-timer", "sleep-timer", "Bad ID", "../x"},
			RegistryURL:    "http://insecure.example",
		},
	}.Clean()
	if s.Theme != "mix" || s.Accent != "" || s.FontScale != 1 || s.SpotifyPlayback != Default().SpotifyPlayback {
		t.Errorf("appearance and playback not repaired: %+v", s)
	}
	if s.Crossfade != 30 || s.CrossfadeExact != 30 || s.Volume != 0 || len(s.Equalizer.Gains) != len(Bands) {
		t.Errorf("ranges not clamped: %+v", s)
	}
	if s.JSRuntime != "" || len(s.EnabledPlugins) != 1 || s.RegistryURL != DefaultRegistryURL {
		t.Errorf("tools and add-ons not repaired: %+v", s)
	}
	if !Default().YouTubeHistory {
		t.Error("plays do not reach the YouTube history by default")
	}
}

func TestValidID(t *testing.T) {
	for id, want := range map[string]bool{"mix": true, "sleep-timer": true, "a1": true, "": false, "-x": false, "Mix": false, "a/b": false, "a.b": false} {
		if got := ValidID(id); got != want {
			t.Errorf("ValidID(%q) = %v", id, got)
		}
	}
}

func TestActiveTheme(t *testing.T) {
	s := Default()
	if got := s.ActiveTheme(true); got != "mix" {
		t.Errorf("not following the system, dark: %q", got)
	}
	s.Theme = "sakura"
	s.FollowSystem = true
	if got := s.ActiveTheme(true); got != "mix" {
		t.Errorf("dark appearance: %q", got)
	}
	if got := s.ActiveTheme(false); got != "daylight" {
		t.Errorf("light appearance: %q", got)
	}
	s.LightTheme, s.DarkTheme = "Not An ID", ""
	if c := s.Clean(); c.LightTheme != "daylight" || c.DarkTheme != "mix" {
		t.Errorf("cleaned to %q and %q", c.LightTheme, c.DarkTheme)
	}
}

func TestShortcutsClean(t *testing.T) {
	s := Default()
	s.Shortcuts = map[string]string{"player.toggle": "Mod+P", "player.mute": "", "": "K", "x": strings.Repeat("A", 65)}
	c := s.Clean()
	if c.Shortcuts["player.toggle"] != "Mod+P" {
		t.Errorf("chosen keys dropped: %v", c.Shortcuts)
	}
	if v, ok := c.Shortcuts["player.mute"]; !ok || v != "" {
		t.Errorf("a removed shortcut must stay removed: %v", c.Shortcuts)
	}
	if _, ok := c.Shortcuts[""]; ok || len(c.Shortcuts) != 2 {
		t.Errorf("invalid entries kept: %v", c.Shortcuts)
	}
	if (Settings{}).Clean().Shortcuts == nil {
		t.Error("Clean must give an empty map, not nil")
	}
}

// TestGlobalShortcutsClean keeps the global shortcuts chosen, of IDs this
// version doesn't know too, and drops entries without keys or too long.
func TestGlobalShortcutsClean(t *testing.T) {
	if d := Default().GlobalShortcuts; d == nil || len(d) != 0 {
		t.Errorf("a new install has global shortcuts %v", d)
	}
	if (Settings{}).Clean().GlobalShortcuts == nil {
		t.Error("Clean must give an empty map, not nil")
	}
	s := Default()
	s.GlobalShortcuts = map[string]string{"player.toggle": "Mod+Alt+P", "plugin.later": "Mod+Alt+L", "": "Mod+Alt+K",
		"player.mute": "", "player.next": strings.Repeat("A", 65), strings.Repeat("x", 129): "Mod+Alt+X"}
	c := s.Clean()
	if c.GlobalShortcuts["player.toggle"] != "Mod+Alt+P" || c.GlobalShortcuts["plugin.later"] != "Mod+Alt+L" || len(c.GlobalShortcuts) != 2 {
		t.Errorf("cleaned to %v", c.GlobalShortcuts)
	}
	c.GlobalShortcuts["player.toggle"] = "F9"
	if s.GlobalShortcuts["player.toggle"] != "Mod+Alt+P" {
		t.Error("changing the cleaned settings changed the settings")
	}
	// Which of too many stay is up to the map's order: only how many.
	s.GlobalShortcuts = map[string]string{}
	for i := range 40 {
		s.GlobalShortcuts["command."+strings.Repeat("a", i+1)] = "Mod+Alt+P"
	}
	if n := len(s.Clean().GlobalShortcuts); n != 32 {
		t.Errorf("%d of 40 global shortcuts kept, want 32", n)
	}
}

func TestDefaultSpotifyPlayback(t *testing.T) {
	for goos, want := range map[string]SpotifyPlayback{
		"windows": SpotifyPlaybackHere,
		"darwin":  SpotifyPlaybackHere,
		"linux":   SpotifyPlaybackConnect,
	} {
		if got := defaultSpotifyPlayback(goos); got != want {
			t.Errorf("defaultSpotifyPlayback(%q) = %q, want %q", goos, got, want)
		}
	}
	if c := (Settings{Playback: Playback{SpotifyPlayback: SpotifyPlaybackHere}}).Clean(); c.SpotifyPlayback != SpotifyPlaybackHere {
		t.Errorf("Clean dropped playback here: %q", c.SpotifyPlayback)
	}
}

// TestCleanCopies changes what Clean returned: the settings it cleaned
// stay as they were.
func TestCleanCopies(t *testing.T) {
	s := Default()
	s.ThemeOptions = map[string]map[string]string{"mix": {"texture": "dots"}}
	s.Shortcuts = map[string]string{"player.toggle": "Space"}
	s.EnabledPlugins = []string{"spectrum"}
	c := s.Clean()
	c.Equalizer.Gains[0] = 6
	c.ThemeOptions["mix"]["texture"] = "none"
	c.Shortcuts["player.toggle"] = "K"
	c.EnabledPlugins[0] = "other"
	if s.Equalizer.Gains[0] != 0 || s.ThemeOptions["mix"]["texture"] != "dots" || s.Shortcuts["player.toggle"] != "Space" || s.EnabledPlugins[0] != "spectrum" {
		t.Errorf("changing the cleaned settings changed the settings: %v %v %v %v", s.Equalizer.Gains, s.ThemeOptions, s.Shortcuts, s.EnabledPlugins)
	}
}

// TestRegistryURL moves settings off the web interface's registry, which
// earlier versions kept as theirs.
func TestRegistryURL(t *testing.T) {
	if got := (Settings{Addons: Addons{RegistryURL: WebRegistryURL}}).Clean().RegistryURL; got != DefaultRegistryURL {
		t.Errorf("the web interface's registry became %q", got)
	}
	const own = "https://example.com/my-registry.json"
	if got := (Settings{Addons: Addons{RegistryURL: own}}).Clean().RegistryURL; got != own {
		t.Errorf("a registry of the user's became %q", got)
	}
}

// TestDiscordPresence shows what plays on Discord in new installs and in
// the settings of earlier versions, where it was off until the user set it
// up, unless they set it up and turned it off.
func TestDiscordPresence(t *testing.T) {
	builtWith(t, builtApp)
	if d := Default(); !d.DiscordPresence || d.DiscordApp() != builtApp {
		t.Errorf("a new install shows on Discord %v, as %q", d.DiscordPresence, d.DiscordApp())
	}
	const own = "123456789012345678"
	for _, c := range []struct {
		file string
		want bool
	}{
		{`{}`, true},
		{`{"discordPresence":false}`, true},
		{`{"discordPresence":false,"discordAppId":"  "}`, true},
		{`{"discordPresence":true,"discordAppId":"` + own + `"}`, true},
		{`{"discordPresence":false,"discordAppId":"` + own + `"}`, false},
		{`{"showOnDiscord":false}`, false},
		{`{"showOnDiscord":true,"discordPresence":false,"discordAppId":"` + own + `"}`, true},
	} {
		s := Default()
		if err := json.Unmarshal([]byte(c.file), &s); err != nil {
			t.Fatal(err)
		}
		if s.DiscordPresence != c.want {
			t.Errorf("%s shows on Discord %v, not %v", c.file, s.DiscordPresence, c.want)
		}
	}
	if got := (Settings{Desktop: Desktop{DiscordAppID: own}}).DiscordApp(); got != own {
		t.Errorf("the user's application became %q", got)
	}
}

// builtApp stands for the Discord application a release's build links in,
// which the source never holds.
const builtApp = "111122223333444455"

// builtWith has the test run as a build that linked in the Discord
// application id, "" for none, as -X sets DefaultDiscordAppID.
func builtWith(t *testing.T, id string) {
	t.Helper()
	was := DefaultDiscordAppID
	DefaultDiscordAppID = id
	t.Cleanup(func() { DefaultDiscordAppID = was })
}

// TestOwnDiscordApp shows what plays as MixMusic's own Discord application
// only in a build that linked one in: a build without it, or with a value
// that is no ID, shows nothing until the user pastes the ID of their own,
// which wins over the build's (#1151).
func TestOwnDiscordApp(t *testing.T) {
	const own = "123456789012345678"
	for _, c := range []struct{ built, user, want string }{
		{"", "", ""},
		{"", own, own},
		{builtApp, "", builtApp},
		{builtApp, own, own},
		{"MixMusic", "", ""},
		{builtApp + "\n", "", ""},
		{"12345", "", ""},
	} {
		builtWith(t, c.built)
		if got := OwnDiscordApp(); c.user == "" && got != c.want {
			t.Errorf("built with %q, MixMusic's own application is %q, not %q", c.built, got, c.want)
		}
		if got := (Desktop{DiscordAppID: c.user}).DiscordApp(); got != c.want {
			t.Errorf("built with %q and the user's %q, Discord shows %q, not %q", c.built, c.user, got, c.want)
		}
		s := Default()
		if err := json.Unmarshal([]byte(`{"discordAppId":"`+c.user+`"}`), &s); err != nil {
			t.Fatal(err)
		}
		if got := s.Clean().DiscordApp(); got != c.want {
			t.Errorf("built with %q, settings with the user's %q show %q, not %q", c.built, c.user, got, c.want)
		}
	}
}

// TestShowInTitle names what plays in the window's title in new installs
// and in the settings of earlier versions, which don't have the key.
func TestShowInTitle(t *testing.T) {
	for file, want := range map[string]bool{`{}`: true, `{"theme":"mix"}`: true, `{"showInTitle":false}`: false, `{"showInTitle":true}`: true} {
		s := Default()
		if err := json.Unmarshal([]byte(file), &s); err != nil {
			t.Fatal(err)
		}
		if s.Clean().ShowInTitle != want {
			t.Errorf("%s shows what plays in the title %v, not %v", file, s.ShowInTitle, want)
		}
	}
}

// TestCleanPanel shows the queue for settings from before the panel, and
// keeps the user's choice.
func TestCleanPanel(t *testing.T) {
	for in, want := range map[string]string{"": "queue", "bogus": "queue", "queue": "queue", "lyrics": "lyrics", "none": "none"} {
		if got := (Settings{Appearance: Appearance{Panel: in}}).Clean().Panel; got != want {
			t.Errorf("Clean of the panel %q gives %q, not %q", in, got, want)
		}
	}
}

// TestLoudness has Even loudness on in new installs, and in the settings of
// earlier versions, which don't have it, until the user turns it off.
func TestLoudness(t *testing.T) {
	for file, want := range map[string]bool{
		`{}`:                                  true,
		`{"normalize":true}`:                  true,
		`{"loudness":false}`:                  false,
		`{"loudness":false,"normalize":true}`: false,
	} {
		s := Default()
		if err := json.Unmarshal([]byte(file), &s); err != nil {
			t.Fatal(err)
		}
		if s = s.Clean(); s.Loudness != want {
			t.Errorf("%s: Even loudness %v, not %v", file, s.Loudness, want)
		}
	}
}

// TestSurround has 5.1 surround off in new installs, and in the settings
// of earlier versions, which don't have it, until the user turns it on.
func TestSurround(t *testing.T) {
	for file, want := range map[string]bool{`{}`: false, `{"surround":false}`: false, `{"surround":true}`: true} {
		s := Default()
		if err := json.Unmarshal([]byte(file), &s); err != nil {
			t.Fatal(err)
		}
		if s = s.Clean(); s.Surround != want {
			t.Errorf("%s: 5.1 surround %v, not %v", file, s.Surround, want)
		}
	}
}

// TestZoom keeps a zoom of the steps, takes the nearest step for another
// in range, and 100% for one outside them, as settings from before it.
func TestZoom(t *testing.T) {
	for _, c := range []struct{ in, want float64 }{
		{1.25, 1.25}, {2, 2}, {0.8, 0.8}, {1.3, 1.25}, {1.2, 1.25}, {0.85, 0.8},
		{0, 1}, {0.5, 1}, {3, 1}, {math.NaN(), 1},
	} {
		s := Default()
		s.Zoom = c.in
		if got := s.Clean().Zoom; got != c.want {
			t.Errorf("a zoom of %v reads as %v, want %v", c.in, got, c.want)
		}
	}
}

// TestSkipDisliked passes over disliked songs in new installs, and in the
// settings of earlier versions, which don't have it, until the user turns
// it off.
func TestSkipDisliked(t *testing.T) {
	for file, want := range map[string]bool{`{}`: true, `{"autoplay":false}`: true, `{"skipDisliked":false}`: false, `{"skipDisliked":true}`: true} {
		s := Default()
		if err := json.Unmarshal([]byte(file), &s); err != nil {
			t.Fatal(err)
		}
		if s.Clean().SkipDisliked != want {
			t.Errorf("%s skips disliked songs %v, not %v", file, s.SkipDisliked, want)
		}
	}
}

// TestCleanLayout gives settings from before the layout setting, and
// those of a layout no more, Blend's.
func TestCleanLayout(t *testing.T) {
	for in, want := range map[Layout]Layout{"": LayoutBlend, "bogus": LayoutBlend, LayoutBlend: LayoutBlend,
		LayoutExpressive: LayoutExpressive, LayoutCrate: LayoutCrate, LayoutTiles: LayoutTiles} {
		if got := (Settings{Appearance: Appearance{Layout: in}}).Clean().Layout; got != want {
			t.Errorf("Clean of layout %q = %q, want %q", in, got, want)
		}
	}
}

// TestColorSource starts with the theme's colours, drops a source it
// doesn't know and a path too long to be one, and keeps a pasted path
// without its spaces and quotes.
func TestColorSource(t *testing.T) {
	if d := Default(); d.ColorSource != ColorsTheme || d.ColorFile != "" {
		t.Errorf("a new install reads a colour file: %q %q", d.ColorSource, d.ColorFile)
	}
	for _, source := range []ColorSource{ColorsTheme, ColorsPywal, ColorsMatugen, ColorsFile} {
		if got := (Settings{Appearance: Appearance{ColorSource: source}}).Clean().ColorSource; got != source {
			t.Errorf("Clean made %q %q", source, got)
		}
	}
	if got := (Settings{Appearance: Appearance{ColorSource: "wallust"}}).Clean().ColorSource; got != ColorsTheme {
		t.Errorf("an unknown source stayed: %q", got)
	}
	for in, want := range map[string]string{
		"  ~/.cache/wal/colors.json ":    "~/.cache/wal/colors.json",
		`"C:\Users\me\colors.json"`:      `C:\Users\me\colors.json`,
		` " /home/me/my colours.json " `: "/home/me/my colours.json",
		`"`:                              `"`,
		"/" + strings.Repeat("a", 5000):  "",
		"/" + strings.Repeat("a", 4095):  "/" + strings.Repeat("a", 4095),
		`/home/me/"quoted" name.json`:    `/home/me/"quoted" name.json`,
		"":                               "",
	} {
		if got := (Settings{Appearance: Appearance{ColorFile: in}}).Clean().ColorFile; got != want {
			t.Errorf("Clean made the colour file %q %q, want %q", in, got, want)
		}
	}
}

func TestPluginPortsClean(t *testing.T) {
	s := Default()
	s.PluginPorts = map[string]map[int]bool{"lights": {6742: true, 0: true, 70000: false}, "Bad ID": {80: true}}
	got := s.Clean().PluginPorts
	if len(got) != 1 || len(got["lights"]) != 1 || !got["lights"][6742] {
		t.Errorf("PluginPorts = %v, want only lights on 6742", got)
	}
}

// TestFormerYouTubeChannel reads the channel settings.json kept before
// #684, which its session keeps now: a page ID alone.
func TestFormerYouTubeChannel(t *testing.T) {
	for _, c := range []struct {
		file, page string
		had        bool
	}{
		{`{"youtubeChannel": " 112233445566778899 ", "crossfade": 7}`, "112233445566778899", true},
		{`{"youtubeChannel": ""}`, "", true},
		{`{"youtubeChannel": "1234; x"}`, "", true},
		{`{"crossfade": 7}`, "", false},
		{`{"youtubeChannel": 5}`, "", false},
		{"\ufeff{\"youtubeChannel\": \"42\"}", "42", true},
	} {
		if page, had := FormerYouTubeChannel([]byte(c.file)); page != c.page || had != c.had {
			t.Errorf("%s: %q, %v, want %q, %v", c.file, page, had, c.page, c.had)
		}
	}
	if _, err := Decode([]byte(`{"youtubeChannel": "42"}`)); err != nil {
		t.Errorf("a file of before #684 doesn't read: %v", err)
	}
}
