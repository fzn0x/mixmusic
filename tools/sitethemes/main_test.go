package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/addons"
)

// manifest is a theme.json that MixMusic's reader accepts, of the id, with
// more fields after its own.
func manifest(id, more string) string {
	return `{
  "id": "` + id + `",
  "name": "Theme ` + id + `",
  "version": "1.2.3",
  "author": "someone",
  "description": "A theme to test with.",
  "scheme": "dark",
  "colors": {
    "bg": "#101010", "surface": "#181818", "surface-2": "#202020", "surface-3": "#303030",
    "border": "rgba(255, 255, 255, 0.1)", "text": "#ffffff", "text-muted": "#b0b0b0",
    "accent": "#40c0ff", "accent-text": "#000000", "danger": "#ff8080", "success": "#60e080",
    "youtube": "#ff4040", "spotify": "#1ed760",
    "tile-1": "#40c0ff", "tile-2": "#ff80c0", "tile-3": "#80ff80", "tile-4": "#ffd040", "tile-text": "#000000"
  },
  "files": ["theme.json"]` + more + `
}`
}

// tree writes files, by their slash paths under root.
func tree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, data := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// at dates every theme on one day, but those of dated.
func at(dated map[string]time.Time) dated {
	return func(dir string) (time.Time, error) {
		if d, ok := dated[dir]; ok {
			return d, nil
		}
		return time.Date(2026, 10, 18, 12, 0, 0, 0, time.UTC), nil
	}
}

const out = "site/content/themes"

// read is the page of the theme id written under root.
func readPage(t *testing.T, root, id string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(out), id, "index.md"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestPages writes a page of each theme, built in or the community's, with
// what its card and page show: the link that opens it, its files, its
// licence, what it's based on, its colours and the contrast of its pairs.
func TestPages(t *testing.T) {
	root := t.TempDir()
	tree(t, root, map[string]string{
		"builtin/themes/plain/theme.json": manifest("plain", `,
  "fonts": {"body": "'Roboto Flex', sans-serif"},
  "radius": "12px"`),
		"community/themes/given/theme.json": manifest("given", `,
  "tags": ["neon", "cool"],
  "lyrics": {"weight": 500},
  "license": "MIT OR GPL-3.0-only",
  "homepage": "https://example.com/given",
  "basedOn": {"name": "A \"palette\"", "author": "Its author", "url": "https://example.com/p", "license": "MIT"}`),
		"community/README.md": "not a theme",
	})
	added := time.Date(2026, 12, 20, 10, 0, 0, 0, time.FixedZone("", 7*3600))
	n, err := run(root, out, at(map[string]time.Time{"community/themes/given": added}))
	if err != nil || n != 2 {
		t.Fatalf("run: %d themes, %v; want 2", n, err)
	}

	plain := readPage(t, root, "plain")
	for _, want := range []string{
		"+++\n" + marker + "\n",
		`title = "Theme plain"`,
		`description = "A theme to test with."`,
		"date = 2026-10-18T12:00:00Z\n",
		`template = "themes/page.html"`,
		`builtin = true`,
		`tags = []`,
		// A built-in theme is the repository's, under its licence.
		`license = "` + addons.License + `"`,
		`open = "mixmusic://settings/appearance"`,
		`own_lyrics = false`,
		`files = "https://github.com/fzn0x/mixmusic/tree/main/builtin/themes/plain"`,
		// A display face left out is the body's, and the faces and corners
		// go with the colours.
		`--f-body: 'Roboto Flex', sans-serif; --f-display: 'Roboto Flex', sans-serif; --radius: 12px"`,
		`--c-bg: #101010; --c-surface: #181818;`,
	} {
		if !strings.Contains(plain, want) {
			t.Errorf("plain's page has no %q:\n%s", want, plain)
		}
	}
	if strings.Contains(plain, "based_on") {
		t.Errorf("plain's page tells what it's based on, which it doesn't say:\n%s", plain)
	}

	given := readPage(t, root, "given")
	for _, want := range []string{
		"date = 2026-12-20T10:00:00+07:00\n",
		`tags_line = "neon cool"`,
		`added = "2026-12-20T10:00:00+07:00"`,
		`added_day = "2026-12-20"`,
		`added_text = "December 20, 2026"`,
		`builtin = false`,
		`tags = ["neon", "cool"]`,
		`license = "MIT OR GPL-3.0-only"`,
		`homepage = "https://example.com/given"`,
		`open = "mixmusic://marketplace/themes?theme=given"`,
		`own_lyrics = true`,
		`--l-weight: 500;`,
		`files = "https://github.com/fzn0x/mixmusic/tree/main/community/themes/given"`,
		"[extra.based_on]\nname = \"A \\\"palette\\\"\"\nauthor = \"Its author\"\nurl = \"https://example.com/p\"\nlicense = \"MIT\"\n",
		// A theme that names no face takes MixMusic's, nor corners, 8 px.
		`--f-body: Selawik, sans-serif; --f-display: Selawik, sans-serif; --radius: 8px"`,
		"[[extra.pairs]]\nink = \"text\"\nground = \"bg\"\nink_value = \"#ffffff\"\nground_value = \"#101010\"\nratio = \"19.02\"\nreads = true\n",
	} {
		if !strings.Contains(given, want) {
			t.Errorf("given's page has no %q:\n%s", want, given)
		}
	}
	data, err := os.ReadFile(filepath.Join(root, "site", "data", "themes.json"))
	if err != nil {
		t.Fatal(err)
	}
	var start struct{ Themes []startTheme }
	if err := json.Unmarshal(data, &start); err != nil || len(start.Themes) != 2 {
		t.Fatalf("themes.json: %v, %s", err, data)
	}
	if p := start.Themes[0]; p.ID != "given" || p.Builtin || p.Colors["bg"] != "#101010" || start.Themes[1].Fonts.Body != "'Roboto Flex', sans-serif" || start.Themes[1].Radius != "12px" {
		t.Errorf("the themes to start from, by name: %+v", start.Themes)
	}
	if got := strings.Count(given, "[[extra.colors]]"); got != len(addons.ColorKeys) {
		t.Errorf("%d colours, want %d", got, len(addons.ColorKeys))
	}
	if got := strings.Count(given, "[[extra.pairs]]"); got != 14 {
		t.Errorf("%d pairs, want 14", got)
	}
}

// TestFontsQuotedAgain sets each family of a font list in quotes of its own,
// and a generic one bare, so that a quote left open in theme.json, which
// MixMusic's reader accepts, can't swallow the declarations after it.
func TestFontsQuotedAgain(t *testing.T) {
	for in, want := range map[string]string{
		"'Foo Sans, sans-serif":                      "'Foo Sans', sans-serif",
		`"Segoe UI Variable", 'Segoe UI', System-UI`: "'Segoe UI Variable', 'Segoe UI', system-ui",
		"Georgia": "'Georgia'",
		"' , '":   face,
	} {
		if got := fontList(in); got != want {
			t.Errorf("fontList(%q) = %q, want %q", in, got, want)
		}
	}
	got := look(addons.Theme{Colors: map[string]string{}, Fonts: addons.Fonts{Body: "'Foo Sans, sans-serif", Display: "Bar"}, Radius: "4px"})
	if !strings.HasSuffix(got, "; --f-body: 'Foo Sans', sans-serif; --f-display: 'Bar'; --radius: 4px") {
		t.Errorf("look ends %q", got[strings.Index(got, "--f-body"):])
	}
}

// TestSwatches shows a see-through colour as it is over the theme's ground,
// as its contrast is measured, and an ink over the ground it is read on.
func TestSwatches(t *testing.T) {
	th := addons.Theme{Colors: map[string]string{"bg": "#000000", "surface-2": "rgba(255, 255, 255, 0.5)", "text": "#ffffff", "text-muted": "rgba(255, 255, 255, 0.5)"}}
	// The page's pairs show their colours so too.
	var full addons.Theme
	if err := json.Unmarshal([]byte(manifest("glass", "")), &full); err != nil {
		t.Fatal(err)
	}
	full.Colors["text-muted"] = "rgba(255, 255, 255, 0.5)"
	full.Colors["surface-2"] = "rgba(255, 255, 255, 0.5)"
	if pg := page(theme{Theme: full}); !strings.Contains(pg, "ink = \"text-muted\"\nground = \"surface-2\"\nink_value = \"#c4c4c4\"\nground_value = \"#888888\"\n") {
		t.Errorf("the pair of text-muted on surface-2 doesn't show its colours as they show:\n%s", pg)
	}
	for _, c := range []struct {
		key  string
		on   []string
		want string
	}{
		{"bg", nil, "#000000"},
		{"text", nil, "#ffffff"},
		{"surface-2", nil, "#808080"},
		{"text-muted", []string{"surface-2"}, "#c0c0c0"},
	} {
		if got := swatch(th, c.key, c.on...); got != c.want {
			t.Errorf("swatch(%s on %v) = %s, want %s", c.key, c.on, got, c.want)
		}
	}
}

// TestRefuses fails the build on a theme MixMusic's reader refuses, or whose
// facts or folder are wrong, and names it.
func TestRefuses(t *testing.T) {
	for _, c := range []struct {
		name, id, folder, more, says string
	}{
		{"the corners", "bad", "bad", `, "radius": "12px; color: red"`, "radius must be a length"},
		{"a colour", "bad", "bad", `, "colors": {"bg": "red; x: y"}`, "colors.bg must be a color"},
		{"a fact", "bad", "bad", `, "tags": ["loud"]`, `tag "loud" is unknown`},
		{"the lyrics", "bad", "bad", `, "lyrics": {"weight": 50}`, "lyrics.weight"},
		{"the folder", "bad", "other", ``, "the folder must be named after the id, bad"},
	} {
		root := t.TempDir()
		tree(t, root, map[string]string{"community/themes/" + c.folder + "/theme.json": manifest(c.id, c.more)})
		_, err := run(root, out, at(nil))
		if err == nil || !strings.Contains(err.Error(), c.says) || !strings.Contains(err.Error(), "community/themes/"+c.folder) {
			t.Errorf("%s: %v, want an error of community/themes/%s that says %q", c.name, err, c.folder, c.says)
		}
	}
}

// TestCleans deletes the page of a theme that went, and keeps the section's
// own files and a page this command didn't make.
func TestCleans(t *testing.T) {
	root := t.TempDir()
	tree(t, root, map[string]string{
		"community/themes/kept/theme.json": manifest("kept", ""),
		out + "/_index.md":                 "+++\ntitle = \"Themes\"\n+++\n",
		out + "/gone/index.md":             "+++\n" + marker + "\ntitle = \"Gone\"\n+++\n",
		out + "/own/index.md":              "+++\ntitle = \"Somebody's own\"\n+++\n",
	})
	if _, err := run(root, out, at(nil)); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{"_index.md": true, "own/index.md": true, "kept/index.md": true, "gone": false} {
		_, err := os.Stat(filepath.Join(root, filepath.FromSlash(out), filepath.FromSlash(name)))
		if (err == nil) != want {
			t.Errorf("%s there: %v, want %v", name, err == nil, want)
		}
	}
}

// TestLyrics draws a theme's lyrics as MixMusic does: Spotlight's where the
// part sets nothing, its numbers kept in their bounds, a colour sung too dark
// for white, the shade as dark as the words sung need, and the other lines
// and the words to come in the colour unsung, or the one sung, each as faint
// and as blurred as its distance from the line sung makes it.
func TestLyrics(t *testing.T) {
	for _, c := range []struct {
		name, part string
		want       []string
	}{
		{"none", "", []string{"--l-font: Selawik, sans-serif", "--l-weight: 700", "--l-size: 3.2", "--l-leading: 1.1", "--l-waiting: 0.95",
			"--l-sung: #ffffff", "--l-rest: #ffffff", "--l-glow: 0", "--l-cover: 16", "--l-shade: 0.64",
			// Spotlight's words to come; the lines by ripple's depths, of
			// Spotlight's fade 0.58 and blur 10.
			"--l-later: 0.5", "--l-o-p1: 0.51", "--l-b-p1: 0", "--l-o-m1: 0.418", "--l-b-m1: 1.9", "--l-o-p2: 0.418", "--l-o-m2: 0.302", "--l-b-m2: 4.2"}},
		{"its own", `{"font": "Georgia, serif", "weight": 400, "size": 2, "lineHeight": 1.4, "sung": "#ffd0e8", "unsung": "#ffe0f0", "fade": 0.4, "blur": 0, "glow": 6, "cover": 0, "shade": 0.8}`,
			[]string{"--l-font: 'Georgia', serif", "--l-weight: 400", "--l-size: 2", "--l-leading: 1.4", "--l-sung: #ffd0e8", "--l-rest: #ffe0f0", "--l-glow: 6", "--l-cover: 0", "--l-shade: 0.8",
				// As faint as the next line, of the fade 0.4.
				"--l-later: 0.352", "--l-o-p1: 0.352", "--l-b-m2: 0"}},
		// A duet's colour needs a darker shade than white does.
		{"a singer's colour", `{"singers": {"first": "#ff8ac0"}}`, []string{"--l-sung: #ffffff"}},
		{"too dark to sing in", `{"sung": "#202020"}`, []string{"--l-sung: #ffffff", "--l-rest: #ffffff", "--l-shade: 0.64"}},
		{"sung, and the rest in it", `{"sung": "#ffd0e8"}`, []string{"--l-sung: #ffd0e8", "--l-rest: #ffd0e8"}},
		// A light pink sung reads on a white cover only under a darker shade.
		{"a shade too light for the colour sung", `{"sung": "#ff8ac0", "shade": 0.64}`, []string{"--l-sung: #ff8ac0"}},
	} {
		th := addons.Theme{}
		if c.part != "" {
			l, err := addons.ParseLyrics([]byte(`{"lyrics": ` + c.part + `}`))
			if err != nil {
				t.Fatalf("%s: %v", c.name, err)
			}
			th.Lyrics = l
		}
		got := lyrics(th)
		for _, w := range c.want {
			if !strings.Contains(got+";", w+";") {
				t.Errorf("%s: %q has no %q", c.name, got, w)
			}
		}
		if c.name == "a shade too light for the colour sung" || c.name == "a singer's colour" {
			g, _ := strconv.ParseFloat(regexp.MustCompile(`--l-shade: ([\d.]+)`).FindStringSubmatch(got)[1], 64)
			if g <= 0.64 {
				t.Errorf("%s: shade %v, want darker than the 0.64 asked, for #ff8ac0 to read", c.name, g)
			}
		}
	}
}

// TestSpotlightIsTheApps keeps spotlight, the first style of the lyrics, the
// same as MixMusic's own, which the client's source holds.
func TestSpotlightIsTheApps(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "client", "lyricsstyles.go"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`id: +settings\.LyricStyleSpotlight,\s+family: face, weight: (\d+), size: ([\d.]+), leading: ([\d.]+), room: [\d.]+,\s+dim: ([\d.]+), later: ([\d.]+), blur: ([\d.]+), cover: ([\d.]+), scrim: ([\d.]+),`).FindStringSubmatch(string(src))
	if m == nil {
		t.Fatal("no Spotlight in client/lyricsstyles.go as this test reads it: change the test with it")
	}
	n := func(i int) float64 { v, _ := strconv.ParseFloat(m[i], 64); return v }
	got := []float64{float64(spotlight.weight), spotlight.size, spotlight.leading, spotlight.dim, spotlight.later, spotlight.blur, spotlight.cover, spotlight.shade}
	want := []float64{n(1), n(2), n(3), n(4), n(5), n(6), n(7), n(8)}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("Spotlight here: %v; the app's: %v", got, want)
			break
		}
	}
}

// TestGitDates dates a theme by the commit that added it, a theme not
// committed by nothing, and refuses a shallow clone, which hasn't the dates.
func TestGitDates(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	repo := t.TempDir()
	git := func(dir string, env []string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), append(env, "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	dates := func(when string) []string {
		return []string{"GIT_AUTHOR_DATE=" + when, "GIT_COMMITTER_DATE=" + when, "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com"}
	}
	git(repo, nil, "init", "-q", "-b", "main")
	tree(t, repo, map[string]string{"community/themes/old/theme.json": manifest("old", "")})
	git(repo, nil, "add", ".")
	git(repo, dates("2026-10-19T00:22:47+07:00"), "commit", "-q", "-m", "old")
	// A change of the theme later doesn't make it newer.
	tree(t, repo, map[string]string{"community/themes/old/theme.json": manifest("old", `, "tags": ["calm"]`)})
	git(repo, nil, "add", ".")
	git(repo, dates("2026-12-01T10:00:00+07:00"), "commit", "-q", "-m", "change")

	added := gitDates(repo, "")
	got, err := added("community/themes/old")
	if want := time.Date(2026, 10, 19, 0, 22, 47, 0, time.FixedZone("", 7*3600)); err != nil || !got.Equal(want) {
		t.Errorf("old: %v, %v; want %v", got, err, want)
	}
	if got, err := added("community/themes/new"); err != nil || !got.IsZero() {
		t.Errorf("a theme not committed: %v, %v; want no date", got, err)
	}

	// The workflows' clone of the history: bare, without the files' contents.
	history := filepath.Join(t.TempDir(), "history")
	git(repo, nil, "clone", "-q", "--bare", "--filter=blob:none", "file://"+filepath.ToSlash(repo), history)
	if got, err := gitDates(t.TempDir(), history)("community/themes/old"); err != nil || !got.Equal(time.Date(2026, 10, 19, 0, 22, 47, 0, time.FixedZone("", 7*3600))) {
		t.Errorf("old, from the history's clone: %v, %v", got, err)
	}

	shallow := filepath.Join(t.TempDir(), "shallow")
	git(repo, nil, "clone", "-q", "--depth", "1", "file://"+filepath.ToSlash(repo), shallow)
	if _, err := gitDates(shallow, "")("community/themes/old"); err == nil || !strings.Contains(err.Error(), "shallow") {
		t.Errorf("a shallow clone: %v, want it refused", err)
	}
}

// TestDataEscapes writes a theme's name and author into themes.json with Go's
// escapes of <, > and &: the Make a theme page prints the file as it is, in a
// script, which no theme's name can end then (#1936).
func TestDataEscapes(t *testing.T) {
	var th theme
	th.ID, th.Name, th.Author = "evil", "a</script><img src=x onerror=alert(1)>", "<!-- <script> & more"
	path := filepath.Join(t.TempDir(), "themes.json")
	if err := writeData(path, []theme{th}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.ContainsAny(string(data), "<>&") {
		t.Errorf("themes.json holds < > or & as they are: %s", data)
	}
	var back struct {
		Themes []struct{ Name, Author string }
	}
	if err := json.Unmarshal(data, &back); err != nil || len(back.Themes) != 1 || back.Themes[0].Name != th.Name || back.Themes[0].Author != th.Author {
		t.Errorf("read back %+v, %v", back, err)
	}
}
