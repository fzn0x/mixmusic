package main

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/addons"
)

// TestThemeContrast reads the community's themes, and refuses one of them
// once its muted text no longer reads, telling which it is.
func TestThemeOfASavedLook(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "community", "themes", "paper-mint", "theme.json"))
	if err != nil {
		t.Fatal(err)
	}
	const id = "my-mint"
	dir := filepath.Join(t.TempDir(), "themes", id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "theme.json"), bytes.Replace(data, []byte(`"paper-mint"`), []byte(`"`+id+`"`), 1), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := collect(filepath.Dir(filepath.Dir(dir)), addons.KindTheme, nil, 0); err == nil || !strings.Contains(err.Error(), "starts with my-") {
		t.Errorf("the id of a look somebody saved: %v", err)
	}
}

func TestThemeContrast(t *testing.T) {
	community := filepath.Join("..", "..", "community")
	themes, err := collect(community, addons.KindTheme, nil, 0)
	if err != nil || len(themes) == 0 {
		t.Fatalf("%d themes: %v", len(themes), err)
	}
	const id = "paper-mint"
	data, err := os.ReadFile(filepath.Join(community, "themes", id, "theme.json"))
	if err != nil {
		t.Fatal(err)
	}
	pale := bytes.Replace(data, []byte("#55665e"), []byte("#95a69e"), 1)
	if bytes.Equal(pale, data) {
		t.Fatal("paper-mint's muted text isn't #55665e any more: change the test's")
	}
	dir := filepath.Join(t.TempDir(), "themes", id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "theme.json"), pale, 0o644); err != nil {
		t.Fatal(err)
	}
	_, err = collect(filepath.Dir(filepath.Dir(dir)), addons.KindTheme, nil, 0)
	if err == nil || !strings.Contains(err.Error(), "themes/"+id+": text-muted #95a69e on bg") {
		t.Errorf("a theme whose muted text doesn't read: %v", err)
	}
}

// TestThemesTellOfThemselves has the registry, as the tool writes it, tell
// what each theme does of itself, its scheme too, and refuses a theme that
// tells a thing wrong. The registry main has may not list a theme yet: the
// Registry workflow writes it once the theme is merged.
func TestThemesTellOfThemselves(t *testing.T) {
	community := filepath.Join("..", "..", "community")
	themes, err := collect(community, addons.KindTheme, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.MarshalIndent(addons.Registry{Version: 2, BaseURL: baseURL, Themes: themes}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	var reg addons.Registry
	if err := json.Unmarshal(data, &reg); err != nil {
		t.Fatal(err)
	}
	for _, e := range themes {
		listed, _ := reg.Find(addons.KindTheme, e.ID)
		if !reflect.DeepEqual(listed.Facts, e.Facts) || listed.Scheme != e.Scheme {
			t.Errorf("%s: the registry tells %q, %+v, and the theme %q, %+v", e.ID, listed.Scheme, listed.Facts, e.Scheme, e.Facts)
		}
	}

	const id = "paper-mint"
	theme, err := os.ReadFile(filepath.Join(community, "themes", id, "theme.json"))
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "themes", id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ from, to, says string }{
		{`"calm"`, `"serene"`, `tag "serene" is unknown`},
		{`"tags":`, `"tag":`, `unknown field "tag"`},
		{`"license":`, `"licence":`, `unknown field "licence"`},
	} {
		wrong := bytes.Replace(theme, []byte(c.from), []byte(c.to), 1)
		if bytes.Equal(wrong, theme) {
			t.Fatalf("paper-mint has no %s any more: change the test's", c.from)
		}
		if err := os.WriteFile(filepath.Join(dir, "theme.json"), wrong, 0o644); err != nil {
			t.Fatal(err)
		}
		_, err = collect(filepath.Dir(filepath.Dir(dir)), addons.KindTheme, nil, 0)
		if err == nil || !strings.Contains(err.Error(), "themes/"+id+": ") || !strings.Contains(err.Error(), c.says) {
			t.Errorf("a theme with %s: %v", c.to, err)
		}
	}
}

// TestThemeLyrics lists a theme whose lyrics part reads, and refuses one whose
// words sung don't on a white cover, or that has a field the part doesn't know.
func TestThemeLyrics(t *testing.T) {
	community := filepath.Join("..", "..", "community")
	const id = "paper-mint"
	theme, err := os.ReadFile(filepath.Join(community, "themes", id, "theme.json"))
	if err != nil {
		t.Fatal(err)
	}
	at := bytes.LastIndexByte(theme, '}')
	if at < 0 {
		t.Fatal("paper-mint's theme.json isn't an object")
	}
	dir := filepath.Join(t.TempDir(), "themes", id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ part, says string }{
		{`{"sung": "#ffd400", "shade": 0.8, "glow": 12}`, ""},
		{`{"sung": "#ffd400", "shade": 0.62}`, "lyrics.shade is 0.62"},
		{`{"shade": 0.6}`, "lyrics.shade must be from 0.62"},
		{`{"sung": "#203040"}`, "lyrics.sung, #203040, is too dark"},
		{`{"size": 9}`, "lyrics.size must be from"},
		{`{"colour": "#ffffff"}`, `unknown field "colour"`},
	} {
		with := append(bytes.TrimRight(slices.Clone(theme[:at]), " \r\n\t"), []byte(`, "lyrics": `+c.part+"}\n")...)
		if err := os.WriteFile(filepath.Join(dir, "theme.json"), with, 0o644); err != nil {
			t.Fatal(err)
		}
		_, err = collect(filepath.Dir(filepath.Dir(dir)), addons.KindTheme, nil, 0)
		if c.says == "" && err != nil || c.says != "" && (err == nil || !strings.Contains(err.Error(), c.says)) {
			t.Errorf("a theme whose lyrics are %s: %v, want %q", c.part, err, c.says)
		}
	}
}

// TestOlderVersionsInstallThem holds the community's themes to what MixMusic
// 0.5.0 to 0.5.16 install. They pass over a field they don't know at the top
// level of theme.json, but refuse a theme with another color than these 18, a
// color written another way, or an option of another type: a new field goes at
// the top level, never inside "colors". The rules here are those versions', of
// colors, typefaces, the radius, the files and the types of options, written
// out: don't change them with today's.
func TestOlderVersionsInstallThem(t *testing.T) {
	keys := []string{"accent", "accent-text", "bg", "border", "danger", "spotify", "success", "surface", "surface-2", "surface-3",
		"text", "text-muted", "tile-1", "tile-2", "tile-3", "tile-4", "tile-text", "youtube"}
	color := regexp.MustCompile(`^(#[0-9a-fA-F]{3,8}|(?:rgb|rgba|hsl|hsla|oklch|oklab)\([0-9a-zA-Z.,%/ +-]{1,60}\)|transparent)$`)
	font := regexp.MustCompile(`^[A-Za-z0-9 ,"'_-]{0,200}$`)
	radius := regexp.MustCompile(`^(?:\d{1,3}(?:\.\d+)?(?:px|rem|em))?$`)
	name := regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9._-]*(?:/[A-Za-z0-9_-][A-Za-z0-9._-]*)*$`)
	files, err := filepath.Glob(filepath.Join("..", "..", "community", "themes", "*", "theme.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("%d themes: %v", len(files), err)
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var theme struct {
			ID, Name, Version, Author, Description, Scheme, Radius, Preview string

			Colors  map[string]string
			Fonts   struct{ Body, Display string }
			Options []struct{ Type string }
			Files   []string
		}
		if err := json.Unmarshal(data, &theme); err != nil {
			t.Errorf("%s: %v", file, err)
			continue
		}
		if got := slices.Sorted(maps.Keys(theme.Colors)); !slices.Equal(got, keys) {
			t.Errorf("%s: older versions install a theme of the colors %q alone, not %q", theme.ID, keys, got)
		}
		for key, c := range theme.Colors {
			if !color.MatchString(c) {
				t.Errorf("%s: older versions don't read colors.%s, %q", theme.ID, key, c)
			}
		}
		if !font.MatchString(theme.Fonts.Body) || !font.MatchString(theme.Fonts.Display) || !radius.MatchString(theme.Radius) {
			t.Errorf("%s: older versions don't read its fonts, %q, or its radius, %q", theme.ID, theme.Fonts, theme.Radius)
		}
		for _, f := range theme.Files {
			if !name.MatchString(f) {
				t.Errorf("%s: older versions don't install a file named %q", theme.ID, f)
			}
		}
		for _, o := range theme.Options {
			if !slices.Contains([]string{"toggle", "select", "color", "range"}, o.Type) {
				t.Errorf("%s: older versions don't know an option of type %q", theme.ID, o.Type)
			}
		}
	}
}

// TestDate keeps the day each add-on reached the registry, as the registry
// written before says it, and dates one it lacks, or whose day doesn't read,
// today.
func TestDate(t *testing.T) {
	before := []byte(`{"themes": [{"id": "old", "added": "2026-10-19"}, {"id": "bad", "added": "yesterday"}], "plugins": [{"id": "kept", "added": "2026-12-10"}]}`)
	reg := addons.Registry{
		Themes:  []addons.Entry{{ID: "old"}, {ID: "bad"}, {ID: "new"}},
		Plugins: []addons.Entry{{ID: "kept"}, {ID: "old"}},
	}
	if err := date(&reg, before, "2026-12-31"); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, e := range reg.Themes {
		got["theme "+e.ID] = e.Added
	}
	for _, e := range reg.Plugins {
		got["plugin "+e.ID] = e.Added
	}
	want := map[string]string{"theme old": "2026-10-19", "theme bad": "2026-12-31", "theme new": "2026-12-31", "plugin kept": "2026-12-10", "plugin old": "2026-12-31"}
	if !maps.Equal(got, want) {
		t.Errorf("dates %v, want %v", got, want)
	}
}

// TestChecked passes a registry that lists the add-ons as they are, checked
// out with Windows' line ends too, and one that lists them otherwise, as a
// pull request leaves it that adds a theme from the website, but not with
// -exact, for one that writes it; a registry that is missing fails.
func TestChecked(t *testing.T) {
	data := []byte("{\n  \"version\": 2\n}\n")
	for _, c := range []struct {
		current     []byte
		exact       bool
		fails, same bool
	}{
		{current: data, same: true},
		{current: data, exact: true, same: true},
		{current: []byte("{\r\n  \"version\": 2\r\n}\r\n"), exact: true, same: true},
		{current: []byte("{\n  \"version\": 1\n}\n")},
		{current: []byte("{\n  \"version\": 1\n}\n"), exact: true, fails: true},
		{current: nil, fails: true},
	} {
		said, err := checked(c.current, data, c.exact)
		switch {
		case (err != nil) != c.fails:
			t.Errorf("%q, exact %v: %q, %v", c.current, c.exact, said, err)
		case err == nil && strings.HasPrefix(said, "as registry-2.json lists them") != c.same:
			t.Errorf("%q, exact %v: says %q", c.current, c.exact, said)
		}
	}
}

// TestDateRefusesUnread fails on a registry it can't read, as a merge leaves
// one, rather than date every add-on today; a registry not written yet dates
// them all today.
func TestDateRefusesUnread(t *testing.T) {
	reg := addons.Registry{Themes: []addons.Entry{{ID: "old"}}}
	conflict := []byte("{\"themes\": [\n<<<<<<< HEAD\n{\"id\": \"old\", \"added\": \"2026-10-19\"}\n=======\n>>>>>>> other\n]}")
	if err := date(&reg, conflict, "2026-12-31"); err == nil {
		t.Errorf("a registry with a conflict's marks dated %q", reg.Themes[0].Added)
	}
	if err := date(&reg, nil, "2026-12-31"); err != nil || reg.Themes[0].Added != "2026-12-31" {
		t.Errorf("no registry yet: %q, %v", reg.Themes[0].Added, err)
	}
}

// TestBuildRefusesABrokenTheme fails the registry's build on a theme that
// doesn't hold, whose error a registry read after it once hid: the theme was
// left out, and the check passed.
func TestBuildRefusesABrokenTheme(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "community", "themes", "paper-mint", "theme.json"))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	web, _ := json.Marshal(addons.Registry{BaseURL: webBaseURL})
	for name, content := range map[string][]byte{
		"community/registry.json":                web,
		"community/themes/paper-mint/theme.json": data,
		"builtin/themes/mix/theme.json":          []byte("{}"),
	} {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// As it is, with no registry written yet: dated today.
	reg, _, err := build(root, "2027-01-01")
	if err != nil || len(reg.Themes) != 1 || reg.Themes[0].Added != "2027-01-01" {
		t.Fatalf("paper-mint: %+v, %v", reg.Themes, err)
	}
	// Written, as the registry is: its day is kept the next day.
	written, _ := json.Marshal(reg)
	if err := os.WriteFile(filepath.Join(root, "community", "registry-2.json"), written, 0o644); err != nil {
		t.Fatal(err)
	}
	if reg, _, err := build(root, "2027-01-02"); err != nil || reg.Themes[0].Added != "2027-01-01" {
		t.Fatalf("the next day: %+v, %v", reg.Themes, err)
	}
	pale := bytes.Replace(data, []byte("#55665e"), []byte("#95a69e"), 1)
	if err := os.WriteFile(filepath.Join(root, "community", "themes", "paper-mint", "theme.json"), pale, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := build(root, "2027-01-01"); err == nil || !strings.Contains(err.Error(), "paper-mint") {
		t.Errorf("a muted text too pale passed: %v", err)
	}
}
