// Command sitethemes makes the website's pages of the themes (#1625): one
// for each theme MixMusic ships with, builtin/themes, and each of the
// community's, community/themes, at /themes/<id>/, which the Themes page,
// /themes/, lists. Each becomes site/content/themes/<id>/index.md, whose
// front matter holds what its card and its page draw and tell. Nothing
// else of the theme reaches the site: only what MixMusic's own theme reader,
// internal/addons, accepted, and a theme it refuses fails the build.
//
// A theme's date is that of the commit that added its theme.json, from git:
// the Themes page sorts by it, newest first. A shallow clone has no such
// dates, so it fails. The workflows that build the site check out one
// commit, and read the dates from a clone of main's history without its
// files' contents, which -history names. A theme not committed there yet is
// dated now.
//
// It writes site/data/themes.json too: each theme's look, which the page that
// makes a theme in the browser starts from (#1634).
//
// The pages are not committed: build the site after running this.
//
//	go run ./tools/sitethemes && zola --root site build
//	go run ./tools/sitethemes -history <a git directory>
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/internal/colors"
	"github.com/fzn0x/mixmusic/internal/ripple"
)

// marker is the line under the front matter's first that tells a page this
// command made from one it didn't, which it leaves.
const marker = "# Made by go run ./tools/sitethemes from a theme's theme.json: don't edit."

// repo is where the pages link a theme's files.
const repo = "https://github.com/fzn0x/mixmusic/tree/main/"

// face is the face MixMusic sets its words in where a theme names none:
// Selawik, which the site has too.
const face = "Selawik, sans-serif"

func main() {
	root := flag.String("root", ".", "the repository's root")
	out := flag.String("out", filepath.Join("site", "content", "themes"), "the section the pages are written in")
	history := flag.String("history", "", "the git directory of the repository's history, the dates are read from: the root's when not given")
	flag.Parse()
	n, err := run(*root, *out, gitDates(*root, *history))
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("sitethemes: %d themes in %s\n", n, *out)
}

// dated tells when the theme in dir, relative to the repository's root, was
// added: the zero time for one not committed yet.
type dated func(dir string) (time.Time, error)

// theme is a theme as its page shows it.
type theme struct {
	addons.Theme
	addons.Facts
	// dir is the theme's folder, relative to the repository's root, as a
	// slash path.
	dir   string
	added time.Time
}

// run writes a page of each theme of root into out, and deletes those of
// themes that went.
func run(root, out string, added dated) (int, error) {
	var themes []theme
	var errs []error
	for _, src := range []struct {
		dir     string
		builtin bool
	}{{"builtin/themes", true}, {"community/themes", false}} {
		found, err := read(root, src.dir, src.builtin)
		themes = append(themes, found...)
		errs = append(errs, err)
	}
	if err := errors.Join(errs...); err != nil {
		return 0, err
	}
	for i := range themes {
		at, err := added(themes[i].dir)
		if err != nil {
			return 0, fmt.Errorf("%s: %w", themes[i].dir, err)
		}
		if at.IsZero() {
			at = time.Now()
		}
		themes[i].added = at
	}
	if err := clean(filepath.Join(root, out)); err != nil {
		return 0, err
	}
	for _, t := range themes {
		dir := filepath.Join(root, out, t.ID)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return 0, err
		}
		if err := os.WriteFile(filepath.Join(dir, "index.md"), []byte(page(t)), 0o644); err != nil {
			return 0, err
		}
	}
	return len(themes), writeData(filepath.Join(root, "site", "data", "themes.json"), themes)
}

// startTheme is a theme as the page that makes one in the browser starts
// from it (#1634): what MixMusic's reader accepted of its look.
type startTheme struct {
	ID      string            `json:"id"`
	Name    string            `json:"name"`
	Author  string            `json:"author"`
	Scheme  string            `json:"scheme"`
	Builtin bool              `json:"builtin"`
	Colors  map[string]string `json:"colors"`
	Fonts   addons.Fonts      `json:"fonts"`
	Radius  string            `json:"radius"`
}

// writeData writes site/data/themes.json, every theme to start from, by
// name, for the page that makes a theme in the browser: its template reads
// it with load_data.
func writeData(path string, themes []theme) error {
	start := make([]startTheme, 0, len(themes))
	for _, t := range themes {
		start = append(start, startTheme{ID: t.ID, Name: t.Name, Author: t.Author, Scheme: t.Scheme, Builtin: t.Builtin, Colors: t.Colors, Fonts: t.Fonts, Radius: t.Radius})
	}
	slices.SortFunc(start, func(a, b startTheme) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	data, err := json.MarshalIndent(map[string]any{"themes": start}, "", " ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

// read reads the themes of the folder dir of root, each as MixMusic's theme
// reader does, its facts and its lyrics part too, and tells of each it
// refuses. The id of each is that of its folder.
func read(root, dir string, builtin bool) ([]theme, error) {
	entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(dir)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var themes []theme
	var errs []error
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		at := path.Join(dir, e.Name())
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(at), "theme.json"))
		if err != nil {
			errs = append(errs, err)
			continue
		}
		t, err := addons.ParseTheme(data)
		facts, ferr := addons.ParseFacts(data)
		_, lerr := addons.ParseLyrics(data)
		switch err := errors.Join(err, ferr, lerr); {
		case err != nil:
			errs = append(errs, fmt.Errorf("%s: %w", at, err))
			continue
		case t.ID != e.Name():
			errs = append(errs, fmt.Errorf("%s: the folder must be named after the id, %s", at, t.ID))
			continue
		}
		t.Builtin = builtin
		themes = append(themes, theme{Theme: t, Facts: facts, dir: at})
	}
	return themes, errors.Join(errs...)
}

// gitDates dates each theme by the commit that added its theme.json, in the
// repository at root, or in the git directory history when it's given, which
// must hold the history.
func gitDates(root, history string) dated {
	repo := []string{"-C", root}
	if history != "" {
		repo = []string{"--git-dir", history}
	}
	git := func(args ...string) *exec.Cmd { return exec.Command("git", append(slices.Clone(repo), args...)...) }
	shallow := ""
	return func(dir string) (time.Time, error) {
		if shallow == "" {
			out, err := git("rev-parse", "--is-shallow-repository").Output()
			if err != nil {
				return time.Time{}, fmt.Errorf("git: %w", err)
			}
			shallow = strings.TrimSpace(string(out))
		}
		if shallow != "false" {
			return time.Time{}, errors.New("the clone is shallow, without the dates the themes were added: fetch its history, or name a clone that has it with -history")
		}
		// Without rename detection, which would read the files' contents, which
		// the workflows don't fetch.
		out, err := git("log", "--no-renames", "--diff-filter=A", "--format=%cI", "HEAD", "--", dir+"/theme.json").Output()
		if err != nil {
			return time.Time{}, fmt.Errorf("git log: %w", err)
		}
		lines := strings.Fields(string(out))
		if len(lines) == 0 {
			return time.Time{}, nil
		}
		return time.Parse(time.RFC3339, lines[len(lines)-1])
	}
}

// page is the page of t: its front matter, which the templates draw it from.
func page(t theme) string {
	var b strings.Builder
	line := func(key string, value string) { fmt.Fprintf(&b, "%s = %s\n", key, value) }
	b.WriteString("+++\n" + marker + "\n")
	line("title", tomlString(t.Name))
	line("description", tomlString(t.Description))
	line("date", t.added.Format(time.RFC3339))
	line("template", tomlString("themes/page.html"))
	b.WriteString("\n[extra]\n")
	line("id", tomlString(t.ID))
	line("author", tomlString(t.Author))
	line("version", tomlString(t.Version))
	line("scheme", tomlString(t.Scheme))
	line("builtin", strconv.FormatBool(t.Builtin))
	line("tags", tomlStrings(t.Tags))
	// What the templates show as it is: Zola's templates have few filters.
	line("tags_line", tomlString(strings.Join(t.Tags, " ")))
	line("added", tomlString(t.added.Format(time.RFC3339)))
	line("added_day", tomlString(t.added.Format(time.DateOnly)))
	line("added_text", tomlString(t.added.Format("January 2, 2006")))
	license := t.License
	if t.Builtin {
		// The repository's, as every file of it.
		license = addons.License
	}
	line("license", tomlString(license))
	line("homepage", tomlString(t.Homepage))
	line("look", tomlString(look(t.Theme)))
	line("lyrics", tomlString(lyrics(t.Theme)))
	// Whether the lyrics are the theme's own style, or MixMusic's Spotlight.
	line("own_lyrics", strconv.FormatBool(t.Lyrics != nil))
	line("open", tomlString(openLink(t.Theme)))
	line("files", tomlString(repo+t.dir))
	if o := t.BasedOn; o != nil {
		b.WriteString("\n[extra.based_on]\n")
		line("name", tomlString(o.Name))
		line("author", tomlString(o.Author))
		line("url", tomlString(o.URL))
		line("license", tomlString(o.License))
	}
	for _, key := range addons.ColorKeys {
		b.WriteString("\n[[extra.colors]]\n")
		line("name", tomlString(key))
		line("value", tomlString(t.Colors[key]))
		line("swatch", tomlString(swatch(t.Theme, key)))
	}
	for _, p := range t.Pairs() {
		b.WriteString("\n[[extra.pairs]]\n")
		line("ink", tomlString(p.Ink))
		line("ground", tomlString(p.Ground))
		line("ink_value", tomlString(swatch(t.Theme, p.Ink, p.Ground)))
		line("ground_value", tomlString(swatch(t.Theme, p.Ground)))
		line("ratio", tomlString(strconv.FormatFloat(p.Ratio, 'f', 2, 64)))
		line("reads", strconv.FormatBool(p.Reads()))
	}
	b.WriteString("+++\n")
	return b.String()
}

// swatch is the colour key of t as MixMusic shows it, and as its contrast is
// measured: over the colours on, from the nearest, then over bg, opaque, as
// the window's ground is. A see-through colour shows as it is on the theme's
// ground, not on the site's.
func swatch(t addons.Theme, key string, on ...string) string {
	bg, _ := colors.Parse(t.Colors["bg"])
	bg.A = 255
	under := bg
	for i := len(on) - 1; i >= 0; i-- {
		if c, ok := colors.Parse(t.Colors[on[i]]); ok {
			under = colors.Over(c, under)
		}
	}
	c, ok := colors.Parse(t.Colors[key])
	if !ok {
		return t.Colors[key]
	}
	return addons.Hex(colors.Over(c, under))
}

// fontList is a font-family list as the drawings set it: each family of
// stack, which addons accepted, quoted again, so that a quote left open can't
// run into the declarations after it. A generic family stays bare.
func fontList(stack string) string {
	var out []string
	for _, name := range strings.Split(stack, ",") {
		name = strings.TrimSpace(strings.NewReplacer(`"`, "", "'", "").Replace(name))
		switch {
		case name == "":
		case slices.Contains(generic, strings.ToLower(name)):
			out = append(out, strings.ToLower(name))
		default:
			out = append(out, "'"+name+"'")
		}
	}
	if len(out) == 0 {
		return face
	}
	return strings.Join(out, ", ")
}

// generic are CSS's generic font families, which a list names bare.
var generic = []string{"serif", "sans-serif", "monospace", "cursive", "fantasy", "system-ui", "ui-serif", "ui-sans-serif", "ui-monospace", "ui-rounded", "math", "emoji", "fangsong"}

// look is the style a drawing of t takes: CSS custom properties of its
// colours, as --c-<name>, its faces and its corners. Each value is one
// addons accepted, which can't end the declaration it is in.
func look(t addons.Theme) string {
	var decls []string
	for _, key := range addons.ColorKeys {
		decls = append(decls, "--c-"+key+": "+t.Colors[key])
	}
	body, display := face, ""
	if t.Fonts.Body != "" {
		body = fontList(t.Fonts.Body)
	}
	display = body
	if t.Fonts.Display != "" {
		display = fontList(t.Fonts.Display)
	}
	radius := t.Radius
	if radius == "" {
		radius = "8px"
	}
	decls = append(decls, "--f-body: "+body, "--f-display: "+display, "--radius: "+radius)
	return strings.Join(decls, "; ")
}

// spotlight is the first of MixMusic's styles of the full-screen lyrics,
// which a theme's lyrics part changes (client/lyricsstyles.go): a test keeps
// the two the same.
var spotlight = struct {
	weight                                        int
	size, leading, dim, later, blur, cover, shade float64
}{weight: 700, size: 3.2, leading: 1.1, dim: 0.58, later: 0.5, blur: 10, cover: 16, shade: 0.64}

// lines are the lines the drawing of the lyrics shows around the one sung, by
// their distance from it, and the names of their classes (macros/themes.html).
var lines = []struct {
	dist int
	name string
}{{-2, "m2"}, {-1, "m1"}, {1, "p1"}, {2, "p2"}}

// lyrics is the style of the drawing of t's full-screen lyrics: Spotlight's,
// with what its lyrics part sets, each kept in its bounds, as MixMusic does
// (client/lyricsthemes.go). A colour sung that doesn't read on a dark cover
// is left out, for white, and the shade darkens as far as the words sung
// need to read on a white one. The other lines take the colour unsung, or the
// one sung, as faint and as blurred as their distance makes them
// (internal/ripple), and so do the words to come: as Spotlight has them, or,
// in a theme's own style, as faint as the next line.
func lyrics(t addons.Theme) string {
	l := addons.Lyrics{}
	if t.Lyrics != nil {
		l = *t.Lyrics
	}
	font, weight := face, spotlight.weight
	size, leading := spotlight.size, spotlight.leading
	dim, blur, glow, cover := spotlight.dim, spotlight.blur, 0.0, spotlight.cover
	if l.Font != "" {
		font = fontList(l.Font)
	}
	if l.Weight != 0 {
		weight = int(addons.LyricsWeight.Clamp(float64(l.Weight)))
	}
	if l.Size != 0 {
		size = addons.LyricsSize.Clamp(l.Size)
	}
	if l.LineHeight != 0 {
		leading = addons.LyricsLineHeight.Clamp(l.LineHeight)
	}
	for _, n := range []struct {
		v   *float64
		b   addons.Bound
		dst *float64
	}{{l.Fade, addons.LyricsFade, &dim}, {l.Blur, addons.LyricsBlur, &blur}, {l.Glow, addons.LyricsGlow, &glow}, {l.Cover, addons.LyricsCover, &cover}} {
		if n.v != nil {
			*n.dst = n.b.Clamp(*n.v)
		}
	}
	inks := slices.Clone(addons.StageInks)
	sung := "#ffffff"
	if c, ok := colors.Parse(l.Sung); l.Sung != "" && ok && addons.Reads(c, addons.LyricsShade.Max) {
		sung = l.Sung
		inks = append(inks, c)
	}
	// A duet's singers' colours, which the drawing doesn't show, need the
	// shade too, as in the app.
	if sg := l.Singers; sg != nil {
		for _, s := range []string{sg.First, sg.Second, sg.Together} {
			if c, ok := colors.Parse(s); s != "" && ok && addons.Reads(c, addons.LyricsShade.Max) {
				inks = append(inks, c)
			}
		}
	}
	rest := sung
	if _, ok := colors.Parse(l.Unsung); l.Unsung != "" && ok {
		rest = l.Unsung
	}
	want := spotlight.shade
	if l.Shade != nil {
		want = *l.Shade
	}
	shade, _ := addons.Shade(want, inks...)
	num := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	// To three places: what a screen tells apart.
	round := func(v float64) string { return num(float64(int(v*1000+0.5)) / 1000) }
	decls := []string{
		"--l-font: " + font,
		"--l-weight: " + strconv.Itoa(weight),
		"--l-size: " + num(size),
		"--l-leading: " + num(leading),
		"--l-waiting: " + num(ripple.Waiting),
		"--l-sung: " + sung,
		"--l-rest: " + rest,
		"--l-glow: " + num(glow),
		"--l-cover: " + num(cover),
		"--l-shade: " + round(shade),
	}
	later := spotlight.later
	if t.Lyrics != nil {
		next, _ := ripple.Depth(1)
		later = dim * float64(next)
	}
	decls = append(decls, "--l-later: "+round(later))
	for _, ln := range lines {
		o, b := ripple.Depth(ln.dist)
		decls = append(decls, "--l-o-"+ln.name+": "+round(dim*float64(o)), "--l-b-"+ln.name+": "+round(blur*float64(b)))
	}
	return strings.Join(decls, "; ")
}

// openLink is the link that opens t in MixMusic: the marketplace at a
// community theme's card, or Settings › Appearance, where the themes
// MixMusic ships with are.
func openLink(t addons.Theme) string {
	if t.Builtin {
		return "mixmusic://settings/appearance"
	}
	return "mixmusic://marketplace/themes?theme=" + t.ID
}

// tomlString quotes a string as TOML's basic strings are.
func tomlString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\u%04X`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// tomlStrings is a TOML array of strings.
func tomlStrings(ss []string) string {
	quoted := make([]string, len(ss))
	for i, s := range ss {
		quoted[i] = tomlString(s)
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}

// clean deletes the pages made before, so that a theme deleted or renamed
// leaves no page behind, and keeps everything else of the section.
func clean(out string) error {
	entries, err := os.ReadDir(out)
	if errors.Is(err, fs.ErrNotExist) {
		return os.MkdirAll(out, 0o755)
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(out, e.Name())
		data, err := os.ReadFile(filepath.Join(dir, "index.md"))
		if err != nil {
			continue
		}
		_, rest, _ := strings.Cut(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
		if strings.HasPrefix(rest, marker) {
			if err := os.RemoveAll(dir); err != nil {
				return err
			}
		}
	}
	return nil
}
