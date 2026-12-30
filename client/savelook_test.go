package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/colorfile"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// tokensOf are the colours of k that a theme sets.
func tokensOf(k *look) map[string]style.Color {
	return map[string]style.Color{
		"bg": k.bg, "surface": k.surface, "surface-2": k.surface2, "surface-3": k.surface3, "border": k.border,
		"text": k.text, "text-muted": k.muted, "accent": k.accent, "accent-text": k.accentText,
		"danger": k.danger, "success": k.success, "youtube": k.youtube, "spotify": k.spotify,
		"tile-1": k.tiles[0], "tile-2": k.tiles[1], "tile-3": k.tiles[2], "tile-4": k.tiles[3], "tile-text": k.tileText,
	}
}

// TestWornThemeLooksTheSame makes a theme of each built-in one, as the
// settings, the cover and a colour file change it: worn on its own, in every
// layout, it has the colours, the faces and the corner of what it was made of.
func TestWornThemeLooksTheSame(t *testing.T) {
	registerFonts()
	s := newTestShell(t)
	for _, c := range []struct {
		name string
		set  func(st *settings.Settings)
		art  string
		file string
	}{
		{name: "as it is", set: func(*settings.Settings) {}},
		{name: "an accent of the user's and faces", set: func(st *settings.Settings) {
			st.Accent, st.TextFont, st.TitleFont = "#8a2be2", "Quicksand", "archivo semicondensed"
		}},
		{name: "the cover's accent", set: func(st *settings.Settings) { st.Accent, st.DynamicAccent = "#8a2be2", true }, art: "#d4a017"},
		{name: "pywal's colours", set: func(st *settings.Settings) { st.ColorSource = settings.ColorsPywal }, file: "pywal-3.8.json"},
		{name: "white words on tiles", set: func(st *settings.Settings) {
			st.ThemeOptions = map[string]map[string]string{"mix": {"white-tiles": "true"}}
		}},
	} {
		for _, builtin := range s.svc.Addons.List().Themes {
			for _, layout := range settings.Layouts {
				s.setPref(func(st *settings.Settings) {
					*st = settings.Default()
					st.FollowSystem, st.Theme, st.Layout, st.DynamicAccent = false, builtin.ID, layout, false
					c.set(st)
				})
				s.artColor, s.colorFile = c.art, app.ColorFileStatus{}
				if c.file != "" {
					s.colorFile.Colors = testColors(t, c.file)
				}
				s.restyle()
				th, _, _ := s.wornTheme()
				th.ID, th.Scheme = "worn", builtin.Scheme
				alone := settings.Default()
				alone.FollowSystem, alone.Theme, alone.Layout, alone.DynamicAccent = false, "worn", layout, false
				k := newLook(alone, []addons.Theme{th}, true, "", colorfile.Colors{})
				// The window's own has the accent as the palette's (tokenAccent).
				seen := newLook(s.set, s.inv.Themes, s.lk.systemDark, s.artColor, s.wornColors())
				got, want := tokensOf(&k), tokensOf(&seen)
				for name := range want {
					if got[name] != want[name] {
						t.Errorf("%s, %s in %s: %s is %v, worn %v", builtin.ID, c.name, layout, name, want[name], got[name])
					}
				}
				if k.body != s.lk.body || k.display != s.lk.display || k.radius != s.lk.radius {
					t.Errorf("%s, %s in %s: text in %q, titles in %q, corner %v; worn, %q, %q and %v", builtin.ID, c.name, layout,
						s.lk.body, s.lk.display, s.lk.radius, k.body, k.display, k.radius)
				}
			}
		}
	}
}

// savedTheme is the theme of name in the user's themes folder.
func savedTheme(t *testing.T, s *shell, name string) addons.Theme {
	t.Helper()
	for _, th := range s.svc.Addons.List().Themes {
		if th.Name == name {
			return th
		}
	}
	t.Fatalf("no theme %q is saved; problems: %+v", name, s.svc.Addons.List().Problems)
	return addons.Theme{}
}

// TestSaveLook saves the look worn from Settings › Appearance: the dialog asks
// for a name no theme has, and light or dark, and the theme is worn in place
// of the settings it holds, looking the same.
func TestSaveLook(t *testing.T) {
	registerFonts()
	s := newTestShell(t)
	st := s.svc.Preferences.Get()
	st.Theme, st.Accent, st.DynamicAccent, st.TextFont, st.TitleFont, st.LyricsFont = "aurora", "#d4a017", true, "Quicksand", "No Such Face 7", "Quicksand"
	if _, err := s.svc.Preferences.Set(st); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	tt := testerOf(t, s, 1280, 3000)
	show(s, tt, "/settings/appearance")
	before := newLook(s.set, s.inv.Themes, true, s.artColor, s.wornColors())

	// The row has the button's name too.
	reveal(tt, locales.AppearanceSaveLook())
	pressNamed(t, s, tt, 0, locales.AppearanceSaveLook())
	save := func() ui.AccessInfo {
		t.Helper()
		a, ok := tt.AccessByRole(ui.RoleButton, locales.LibrarySave())
		if !ok {
			t.Fatalf("no Save in the dialog: %q", tt.Texts())
		}
		return a
	}
	if !save().Disabled {
		t.Error("a theme without a name can be saved")
	}
	if on, ok := tt.AccessByRole(ui.RoleRadio, locales.AppearanceSaveLookDark()); !ok || !on.Checked {
		t.Errorf("a dark look isn't dark at first: %+v", on)
	}
	tt.Type(" sakura")
	drain(s)
	tt.Frame()
	if !save().Disabled || !tt.HasText(locales.AppearanceSaveLookTaken()) {
		t.Errorf("a built-in theme's name can be taken: %q", tt.Texts())
	}
	pressKey(s, tt, 0, ui.KeyEnter)
	if n := len(s.svc.Addons.List().Themes); n != len(s.inv.Themes) || !s.savingLook.Peek() {
		t.Error("Enter saves a theme of a name taken")
	}
	tt.Type(" nights ")
	drain(s)
	tt.Frame()
	pressKey(s, tt, 0, ui.KeyEnter)
	settle(tt)
	if s.savingLook.Peek() {
		t.Error("the dialog stays once the theme is saved")
	}

	th := savedTheme(t, s, "sakura nights")
	if th.ID != "my-sakura-nights" || th.Scheme != "dark" || th.Builtin {
		t.Errorf("saved %+v", th)
	}
	now := s.svc.Preferences.Get()
	if now.Theme != th.ID || now.Accent != "" || !now.DynamicAccent || now.TextFont != "" {
		t.Errorf("worn as %q, with the accent %q, following the artwork: %v, and the text in %q", now.Theme, now.Accent, now.DynamicAccent, now.TextFont)
	}
	// The theme doesn't hold these: a face the computer lacks, and the lyrics'.
	if now.TitleFont != "No Such Face 7" || now.LyricsFont != "Quicksand" {
		t.Errorf("the titles' face went to %q, the lyrics' to %q", now.TitleFont, now.LyricsFont)
	}
	s.refresh()
	after := newLook(s.set, s.inv.Themes, true, s.artColor, s.wornColors())
	for name, c := range tokensOf(&before) {
		if got := tokensOf(&after)[name]; got != c {
			t.Errorf("%s went from %v to %v", name, c, got)
		}
	}
	if after.body != before.body || after.display != before.display {
		t.Errorf("the faces went from %q and %q to %q and %q", before.body, before.display, after.body, after.display)
	}
	var said *actionToast
	for _, a := range slices.Concat(actionsSeen[s], s.actionToasts) {
		if a.message == locales.AppearanceSaveLookSaved("sakura nights") {
			said = &a
		}
	}
	if said == nil || said.action != locales.AppearanceOpenThemesFolder() {
		t.Errorf("the window tells %+v", said)
	}
	show(s, tt, "/settings/appearance")
	if !tt.HasText(locales.AppearanceThemeSaved()) || tt.HasText(locales.AppearanceThemeBy(addons.SavedAuthor)) {
		t.Errorf("the theme's card doesn't tell it's saved: %q", tt.Texts())
	}
}

// TestSaveLookOver wears a theme saved in place of what made its colours: a
// colour file, of one mode, which showed them in the computer's light mode and
// dark mode alike, and the cover playing.
func TestSaveLookOver(t *testing.T) {
	s := newTestShell(t)
	wasDark := isDark
	isDark = func() bool { return false }
	t.Cleanup(func() { isDark = wasDark })
	good := filepath.Join(t.TempDir(), "colors.json")
	data, err := os.ReadFile(filepath.Join("..", "internal", "colorfile", "testdata", "pywal-3.8.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(good, data, 0o644); err != nil {
		t.Fatal(err)
	}
	st := s.svc.Preferences.Get()
	st.FollowSystem, st.LightTheme, st.DarkTheme, st.DynamicAccent, st.TextFont = true, "daylight", "mix", true, "No Such Face 7"
	st.ColorSource, st.ColorFile = settings.ColorsFile, good
	if _, err := s.svc.Preferences.Set(st); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	s.artColor = "#d4a017"
	s.restyle()
	if !s.oneMode || !s.lk.dark {
		t.Fatalf("the file's dark colours don't show: %+v", s.colorFile)
	}
	s.saveLook("Wallpaper", false)
	th := savedTheme(t, s, "Wallpaper")
	if th.Colors["bg"] != "#0d1117" || th.Colors["accent"] != "#d4a017" {
		t.Errorf("saved %v", th.Colors)
	}
	now := s.svc.Preferences.Get()
	if now.LightTheme != th.ID || now.DarkTheme != th.ID || now.TextFont != "No Such Face 7" {
		t.Errorf("a light computer wears %q, a dark one %q, the text in %q", now.LightTheme, now.DarkTheme, now.TextFont)
	}
	if now.ColorSource != settings.ColorsTheme || now.ColorFile != good || now.DynamicAccent {
		t.Errorf("the colours still come from %q, or the accent from the cover: %v", now.ColorSource, now.DynamicAccent)
	}
	for _, dark := range []bool{false, true} {
		isDark = func() bool { return dark }
		s.refresh()
		if got := hexColor(s.lk.bg); got != "#0d1117" || s.oneMode {
			t.Errorf("on a computer that is dark, %v, the ground went to %s", dark, got)
		}
	}
}

// TestSaveLookDialog starts on the scheme of the look, and tells of the other
// mode of the computer while MixMusic follows it.
func TestSaveLookDialog(t *testing.T) {
	was := isDark
	isDark = func() bool { return false }
	t.Cleanup(func() { isDark = was })
	for _, follows := range []bool{false, true} {
		s := newTestShell(t)
		st := s.svc.Preferences.Get()
		st.Theme, st.FollowSystem = "daylight", follows
		if _, err := s.svc.Preferences.Set(st); err != nil {
			t.Fatal(err)
		}
		s.refresh()
		tt := testerOf(t, s, 1100, 760)
		s.savingLook.Set(true)
		settle(tt)
		if on, ok := tt.AccessByRole(ui.RoleRadio, locales.AppearanceSaveLookLight()); !ok || !on.Checked {
			t.Errorf("a light look isn't light at first: %+v", on)
		}
		if tells := tt.HasText(locales.AppearanceSaveLookMode()); tells != follows {
			t.Errorf("following the computer: %v, the dialog tells of its modes: %v", follows, tells)
		}
		tt.Type("Evening")
		drain(s)
		tt.Frame()
		pressKey(s, tt, 0, ui.KeyEnter)
		settle(tt)
		th, now := savedTheme(t, s, "Evening"), s.svc.Preferences.Get()
		if want := map[bool][3]string{false: {th.ID, "daylight", "mix"}, true: {"daylight", th.ID, "mix"}}[follows]; [3]string{now.Theme, now.LightTheme, now.DarkTheme} != want || th.Scheme != "light" {
			t.Errorf("a %s theme is worn as %q, and with the system as %q and %q", th.Scheme, now.Theme, now.LightTheme, now.DarkTheme)
		}
	}
}

// TestSaveLookCorrected changes the colours whose words don't read, and says
// so: a theme of the user's own may have such.
func TestSaveLookCorrected(t *testing.T) {
	s := newTestShell(t)
	s.setPref(func(st *settings.Settings) {
		st.ThemeOptions = map[string]map[string]string{"mix": {"white-tiles": "true"}}
	})
	s.restyle()
	s.saveLook("White words", false)
	th := savedTheme(t, s, "White words")
	if err := th.CheckContrast(); err != nil {
		t.Error(err)
	}
	if th.Colors["tile-text"] != "#ffffff" || th.Colors["tile-1"] == "#00bde3" {
		t.Errorf("saved %v", th.Colors)
	}
	if n := len(s.actionToasts); n != 1 || s.actionToasts[0].message != locales.AppearanceSaveLookCorrected("White words") {
		t.Errorf("the window tells %+v", s.actionToasts)
	}
	// A name that wouldn't load is told, and nothing worn.
	s.actionToasts = nil
	s.saveLook("", false)
	if len(s.actionToasts) > 0 || len(s.notes) != 1 || !s.notes[0].Error || s.svc.Preferences.Get().Theme != th.ID {
		t.Errorf("a theme that can't be saved: %+v, %+v", s.actionToasts, s.notes)
	}
}

// TestPhoneSaveLook hands a phone's theme to the share sheet, and leaves the
// user's faces as they are, over the theme's, which a phone doesn't show.
func TestPhoneSaveLook(t *testing.T) {
	registerFonts()
	asDevice(t, "android", 400, 800)
	got := sheets(t)
	s := newTestShell(t)
	s.setPref(func(st *settings.Settings) {
		st.Theme, st.TextFont, st.TitleFont = "terminal", "Quicksand", "Roboto Flex"
	})
	s.restyle()
	s.saveLook("Pocket", true)
	th := savedTheme(t, s, "Pocket")
	if th.Scheme != "light" || th.Fonts.Body != "'Quicksand', Selawik, system-ui, sans-serif" || th.Fonts.Display != "'Roboto Flex', Selawik, system-ui, sans-serif" {
		t.Errorf("saved %+v, %s", th.Fonts, th.Scheme)
	}
	if now := s.svc.Preferences.Get(); now.TextFont != "Quicksand" || now.TitleFont != "Roboto Flex" || now.Theme != th.ID {
		t.Errorf("the faces went to %q and %q, in %q", now.TextFont, now.TitleFont, now.Theme)
	}
	if len(s.actionToasts) != 1 || s.actionToasts[0].action != locales.ShareMenu() {
		t.Fatalf("the window tells %+v", s.actionToasts)
	}
	s.actionToasts[0].run()
	o := sheet(t, got)
	if len(o.Files) != 1 || filepath.Base(o.Files[0]) != "theme.json" {
		t.Fatalf("shared %+v", o)
	}
	if data, err := os.ReadFile(o.Files[0]); err != nil {
		t.Error(err)
	} else if read, err := addons.ParseTheme(data); err != nil || read.Name != "Pocket" {
		t.Errorf("the file shared is %s: %v", data, err)
	}
}

// TestFacesOf writes a family first in the theme's list, unless a theme.json
// can't name it.
func TestFacesOf(t *testing.T) {
	long := strings.Repeat("Segoe UI, ", 19) + "serif"
	for _, c := range []struct {
		family, stack, list string
		holds               bool
	}{
		{"", "Georgia, serif", "Georgia, serif", false},
		{"Yu Gothic UI", "Georgia, serif", "'Yu Gothic UI', Georgia, serif", true},
		{"游ゴシック", "Georgia, serif", "Georgia, serif", false},
		{"O'Hara", "Georgia, serif", "Georgia, serif", false},
		{"Georgia", long, "'Georgia', system-ui, sans-serif", true},
	} {
		if list, holds := facesOf(c.family, c.stack); list != c.list || holds != c.holds {
			t.Errorf("%q over %q gives %q, %v", c.family, c.stack, list, holds)
		}
	}
}

// TestDeleteSavedLook shows and deletes a theme saved from the menu of its
// card, once the question is answered, and the defaults are worn wherever it
// was. No other theme's card has the menu.
func TestDeleteSavedLook(t *testing.T) {
	registerFonts()
	s := newTestShell(t)
	s.saveLook("Mistake", false)
	th := savedTheme(t, s, "Mistake")
	st := s.svc.Preferences.Get()
	st.LightTheme, st.DarkTheme = th.ID, "aurora"
	if _, err := s.svc.Preferences.Set(st); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	tt := testerOf(t, s, 1280, 3000)
	show(s, tt, "/settings/appearance")

	path := ""
	was := showInFolder
	showInFolder = func(p string) { path = p }
	t.Cleanup(func() { showInFolder = was })
	choose := func(item string) {
		t.Helper()
		reveal(tt, "Mistake")
		if err := tt.RightClick("Mistake"); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem(item); err != nil {
			t.Fatalf("%v: the menu holds %q", err, tt.Menu())
		}
		drain(s)
		tt.Frame()
	}
	choose(showInFolderLabel())
	if _, err := os.Stat(path); err != nil || filepath.Base(path) != "theme.json" {
		t.Errorf("shown %s: %v", path, err)
	}

	choose(locales.LibraryDeleteItem())
	if !tt.HasText(locales.LibraryTagsDeleteTitle("Mistake")) || !tt.HasText(locales.AppearanceSaveLookDelete()) {
		t.Fatalf("no question before the theme goes: %q", tt.Texts())
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("gone before the answer: %v", err)
	}
	pressNamed(t, s, tt, 0, locales.LibraryDeleteItem())
	settle(tt)
	if _, err := os.Stat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Errorf("the theme's folder stays: %v", err)
	}
	if now := s.svc.Preferences.Get(); now.Theme != "mix" || now.LightTheme != "daylight" || now.DarkTheme != "aurora" {
		t.Errorf("worn now %q, and with the system %q and %q", now.Theme, now.LightTheme, now.DarkTheme)
	}
	s.refresh()
	show(s, tt, "/settings/appearance")
	if s.themeNamed("Mistake") || slices.Contains(tt.Texts(), "Mistake") {
		t.Errorf("the theme's card stays: %q", tt.Texts())
	}
	name := savedName(s, "mix")
	reveal(tt, name)
	if err := tt.RightClick(name); err == nil && slices.Contains(tt.Menu(), locales.LibraryDeleteItem()) {
		t.Error("a built-in theme can be deleted")
	}
}

// TestTVDeleteSavedLook deletes a theme saved with a TV's remote, by the button
// of its card, and shares its file: a remote opens no other menu of the card.
func TestTVDeleteSavedLook(t *testing.T) {
	registerFonts()
	asTV(t)
	got := sheets(t)
	s := newTestShell(t)
	s.saveLook("Mistake", false)
	th := savedTheme(t, s, "Mistake")
	s.refresh()
	tt := testerOf(t, s, 960, 540)
	show(s, tt, "/settings/appearance")
	press := func(name string, by ui.Key) {
		t.Helper()
		for range 200 {
			if focusedNow(tt).Name == name {
				pressKey(s, tt, 0, ui.KeyEnter)
				settle(tt)
				return
			}
			tt.Key(0, by)
			tt.Frame()
		}
		t.Fatalf("the focus doesn't reach %q", name)
	}
	more := locales.TracksMoreFor("Mistake")
	press(more, ui.KeyTab)
	press(locales.ShareMenu(), ui.KeyDown)
	if o := sheet(t, got); len(o.Files) != 1 || filepath.Base(filepath.Dir(o.Files[0])) != th.ID {
		t.Errorf("shared %+v", o)
	}
	press(more, ui.KeyTab)
	press(locales.LibraryDeleteItem(), ui.KeyDown)
	press(locales.LibraryDeleteItem(), ui.KeyTab) // the question's
	if s.refresh(); s.themeNamed("Mistake") || s.svc.Preferences.Get().Theme != "mix" {
		t.Errorf("the theme stays, or is worn: %q", s.svc.Preferences.Get().Theme)
	}
}

// savedName is the name of the theme id.
func savedName(s *shell, id string) string {
	i := slices.IndexFunc(s.inv.Themes, func(t addons.Theme) bool { return t.ID == id })
	return s.inv.Themes[i].Name
}
