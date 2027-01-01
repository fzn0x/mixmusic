package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// themePage is a theme's page in small: its name kept in English within
// sentences, its links to the site's pages, and its language menu (#1637).
const themePage = `<!doctype html>
<html lang="en" data-base="http://127.0.0.1:4173/">
<head>
<title translate="no">Dracula, a MixMusic theme</title>
<meta name="description" content="The classic Dracula palette." translate="no" />
<meta property="og:locale" content="en_US" />
<link rel="canonical" href="https://example.test/themes/dracula/" />
</head>
<body>
<nav><a href="http://127.0.0.1:4173/">MixMusic</a> <a href="http://127.0.0.1:4173/#download">Download</a> <a href="http://127.0.0.1:4173/docs/">Docs</a> <a href="http://127.0.0.1:4173/themes/">All themes</a> <a href="http://127.0.0.1:4173/themes.css">Style</a></nav>
<p class="theme-card-by">by <span translate="no" lang="en">Dracula Theme</span></p>
<p class="based">Made of <span translate="no" lang="en">Dracula</span> by <span translate="no" lang="en">Zeno Rocha</span></p>
<p class="ratio"><span translate="no">3.10:1</span>, under 4.5:1</p>
<p class="ratio"><span translate="no">7.20:1</span>, under 4.5:1</p>
<ul translate="no" data-languages></ul>
</body>
</html>`

// TestThemePageKeepsNames gives a sentence with a theme's name one key, whose
// translation may move the name, which stays as it is.
func TestThemePageKeepsNames(t *testing.T) {
	doc, err := parse([]byte(themePage))
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, u := range extract(doc) {
		keys = append(keys, u.Text)
	}
	by := `by <span translate="no" lang="en">{kept_a}</span>`
	made := `Made of <span translate="no" lang="en">{kept_a}</span> by <span translate="no" lang="en">{kept_b}</span>`
	ratio := `<span translate="no">{kept_a}</span>, under 4.5:1`
	for _, want := range []string{by, made, ratio} {
		if !slices.Contains(keys, want) {
			t.Errorf("no key %q in %q", want, keys)
		}
	}
	for _, k := range keys {
		if strings.Contains(k, "Dracula") || strings.Contains(k, "3.10") {
			t.Errorf("a key holds what is kept: %q", k)
		}
	}
	// The second name first, as a translation may put it.
	hi := languages[slices.IndexFunc(languages, func(l language) bool { return l.Dir == "hi" })]
	table := map[string]string{
		by:    `<span translate="no" lang="en">{kept_a}</span> द्वारा`,
		made:  `<span translate="no" lang="en">{kept_b}</span> का <span translate="no" lang="en">{kept_a}</span>`,
		ratio: `<span translate="no">{kept_a}</span>, 4.5:1 से कम`,
	}
	out, missing, err := page([]byte(themePage), hi, table, "https://example.test", "themes/dracula/")
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, want := range []string{
		`<p class="theme-card-by"><span translate="no" lang="en">Dracula Theme</span> द्वारा</p>`,
		`<p class="based"><span translate="no" lang="en">Zeno Rocha</span> का <span translate="no" lang="en">Dracula</span></p>`,
		`<span translate="no">3.10:1</span>, 4.5:1 से कम`,
		`<span translate="no">7.20:1</span>, 4.5:1 से कम`,
		`<title translate="no">Dracula, a MixMusic theme</title>`,
		`content="The classic Dracula palette."`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("the page lacks %s", want)
		}
	}
	if slices.ContainsFunc(missing, func(m string) bool { return strings.Contains(m, "Dracula") }) {
		t.Errorf("a kept title or description counts as missing: %q", missing)
	}
}

// TestThemePageOfALanguage puts a theme's page at /<language>/themes/<id>/,
// with its alternates, its language menu, and its links to the landing page
// and the Themes pages in its language: the docs and the files stay.
func TestThemePageOfALanguage(t *testing.T) {
	id := languages[slices.IndexFunc(languages, func(l language) bool { return l.Dir == "id" })]
	out, _, err := page([]byte(themePage), id, nil, "https://example.test", "themes/dracula/")
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, want := range []string{
		`<html lang="id" data-root="../../../">`,
		`<link rel="canonical" href="https://example.test/id/themes/dracula/"/>`,
		`<link rel="alternate" hreflang="hi" href="https://example.test/hi/themes/dracula/"/>`,
		`<link rel="alternate" hreflang="x-default" href="https://example.test/themes/dracula/"/>`,
		`<a href="http://127.0.0.1:4173/id/">MixMusic</a>`,
		`<a href="http://127.0.0.1:4173/id/#download">`,
		`<a href="http://127.0.0.1:4173/docs/">Docs</a>`,
		`<a href="http://127.0.0.1:4173/id/themes/">`,
		`<a href="http://127.0.0.1:4173/themes.css">`,
		`<a href="../../../themes/dracula/" hreflang="en" lang="en">English</a>`,
		`<a href="../../../id/themes/dracula/" hreflang="id" lang="id" aria-current="page">`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("the page lacks %s", want)
		}
	}
	// The English page links each language's at its path.
	en := languages[0]
	out, _, err = page([]byte(themePage), en, nil, "https://example.test", "themes/dracula/")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`<a href="./" hreflang="en" lang="en" aria-current="page">`, `<a href="../../hi/themes/dracula/" hreflang="hi"`, `<a href="http://127.0.0.1:4173/themes/">`} {
		if !strings.Contains(string(out), want) {
			t.Errorf("the English page lacks %s", want)
		}
	}
}

// TestThemesPaths finds the Themes pages Zola built, and the sitemap lists
// each in every language, with its alternates.
func TestThemesPaths(t *testing.T) {
	public := t.TempDir()
	for _, dir := range []string{"themes", "themes/dracula", "themes/mix", "themes/no-page"} {
		if err := os.MkdirAll(filepath.Join(public, dir), 0o755); err != nil {
			t.Fatal(err)
		}
		if dir != "themes/no-page" {
			if err := os.WriteFile(filepath.Join(public, dir, "index.html"), []byte("<html></html>"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	paths, err := translatedPaths(public)
	if err != nil || !slices.Equal(paths, []string{"", "themes/", "themes/dracula/", "themes/mix/"}) {
		t.Fatalf("the paths are %q, %v", paths, err)
	}
	if paths, _ := translatedPaths(t.TempDir()); !slices.Equal(paths, []string{""}) {
		t.Errorf("a site without themes has %q", paths)
	}
	src := `<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9"><url><loc>https://example.test/themes/dracula/</loc></url></urlset>`
	out, err := sitemap([]byte(src), "https://example.test", []string{"", "themes/dracula/"})
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, want := range []string{
		"<loc>https://example.test/ru/themes/dracula/</loc>",
		`<xhtml:link rel="alternate" hreflang="ru" href="https://example.test/ru/themes/dracula/" />`,
		`<xhtml:link rel="alternate" hreflang="x-default" href="https://example.test/themes/dracula/" />`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("the sitemap lacks %s", want)
		}
	}
	if n := strings.Count(s, "<url>"); n != 2*len(languages) {
		t.Errorf("%d pages, want %d", n, 2*len(languages))
	}
}

// TestKeptLostShowsEnglish shows the English of a piece whose translation lost
// a kept element's placeholder, or moved it out of its element, and counts it
// as missing, as the name it stands for would be lost.
func TestKeptLostShowsEnglish(t *testing.T) {
	hi := languages[slices.IndexFunc(languages, func(l language) bool { return l.Dir == "hi" })]
	by := `by <span translate="no" lang="en">{kept_a}</span>`
	for _, tr := range []string{
		`<span translate="no" lang="en"></span>{kept_a} द्वारा`,
		`<span lang="en">{kept_a}</span> द्वारा`,
		`<span translate="no" lang="en">{kept_a} जी</span> द्वारा`,
		`द्वारा`,
	} {
		out, missing, err := page([]byte(themePage), hi, map[string]string{by: tr}, "https://example.test", "themes/dracula/")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(out), `<p class="theme-card-by">by <span translate="no" lang="en">Dracula Theme</span></p>`) || strings.Contains(string(out), "{kept_") {
			t.Errorf("%q: the piece isn't the English", tr)
		}
		if !slices.Contains(missing, by) {
			t.Errorf("%q: not counted as missing", tr)
		}
	}
}

// TestRelativeAddressesOfAThemePage has a theme page's relative addresses, in
// a language's copy, reach what the English page's do.
func TestRelativeAddressesOfAThemePage(t *testing.T) {
	src := strings.Replace(themePage, `<ul translate="no" data-languages></ul>`, `<img src="cover.png" alt="" /><a href="../mix/">Mix</a>`, 1)
	id := languages[slices.IndexFunc(languages, func(l language) bool { return l.Dir == "id" })]
	out, _, err := page([]byte(src), id, nil, "https://example.test", "themes/dracula/")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`src="../../../themes/dracula/cover.png"`, `href="../../../themes/dracula/../mix/"`} {
		if !strings.Contains(string(out), want) {
			t.Errorf("the page lacks %s", want)
		}
	}
}
