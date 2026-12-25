package main

import (
	"bytes"
	"encoding/json"
	"html"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var root = filepath.Join("..", "..")

// linkPattern finds the links of an app for Obtainium, with its page before
// them or not, up to the quote, the bracket or the space that ends them.
var linkPattern = regexp.MustCompile(`(https://apps\.obtainium\.imranr\.dev/redirect\?r=)?obtainium://[^"'()<>\s]*`)

// TestLinks keeps the badge of each README, the docs and the website, and
// the links of the docs and of /beta without Obtainium's page, as the
// command prints them.
func TestLinks(t *testing.T) {
	badge, err := badgeLink(release)
	if err != nil {
		t.Fatal(err)
	}
	link, err := appLink(release)
	if err != nil {
		t.Fatal(err)
	}
	nightlyBadge, err := badgeLink(nightly)
	if err != nil {
		t.Fatal(err)
	}
	nightlyLink, err := appLink(nightly)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{
		"README.md":                 {badge},
		"docs/getting-started.md":   {badge, link},
		"site/templates/index.html": {badge},
		"site/templates/beta.html":  {nightlyBadge, nightlyLink},
	}
	translated, err := filepath.Glob(filepath.Join(root, "README.*.md"))
	if err != nil || len(translated) == 0 {
		t.Fatalf("no translated README: %v", err)
	}
	for _, f := range translated {
		want[filepath.Base(f)] = []string{badge}
	}
	for f, links := range want {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(f)))
		if err != nil {
			t.Error(err)
			continue
		}
		var got []string
		for _, l := range linkPattern.FindAllString(string(data), -1) {
			got = append(got, html.UnescapeString(l))
		}
		if strings.Join(got, "\n") != strings.Join(links, "\n") {
			t.Errorf("%s has the links\n%s\nnot\n%s\nPut there what go run ./tools/obtainium prints.", f, strings.Join(got, "\n"), strings.Join(links, "\n"))
		}
		// The words beside the badge tell what to type.
		if !strings.HasPrefix(f, "site/") && !strings.Contains(string(data), "  "+phoneAPKs) {
			t.Errorf("%s doesn't give the filter to type, %s", f, phoneAPKs)
		}
	}
}

// TestAppLink reads the link back as Obtainium does: its page decodes the
// query, and the app the path, once more each.
func TestAppLink(t *testing.T) {
	t.Run("releases", func(t *testing.T) {
		checkAppLink(t, release, map[string]any{
			"includePrereleases":  false,
			"apkFilterRegEx":      phoneAPKs,
			"autoApkFilterByArch": true,
		})
	})
	t.Run("nightly", func(t *testing.T) {
		checkAppLink(t, nightly, map[string]any{
			"includePrereleases":           true,
			"apkFilterRegEx":               "^mixmusic-nightly" + phoneAPKs,
			"autoApkFilterByArch":          true,
			"filterReleaseTitlesByRegEx":   "^Nightly",
			"versionSource":                "releaseTitle",
			"releaseTitleAsVersion":        true,
			"versionDetection":             false,
			"refreshBeforeDownload":        true,
			"updateHealthFilteredReleases": "off",
			"updateHealthStaleRelease":     "off",
		})
	})
}

// checkAppLink reads the badge's link of the settings s back, which sets
// those of want and no other.
func checkAppLink(t *testing.T, s any, want map[string]any) {
	t.Helper()
	badge, err := badgeLink(s)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(badge)
	if err != nil {
		t.Fatal(err)
	}
	data, ok := strings.CutPrefix(u.Query().Get("r"), "obtainium://app/")
	if !ok {
		t.Fatalf("the badge opens %q", u.Query().Get("r"))
	}
	// A % or a + left would change as it's decoded again.
	if strings.ContainsAny(data, "%+") {
		t.Errorf("%q doesn't stay the same, decoded twice", data)
	}
	var a map[string]string
	if err := json.Unmarshal([]byte(data), &a); err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string]string{"id": "app.mixmusic", "url": "https://github.com/fzn0x/mixmusic", "author": "fzn0x", "name": "MixMusic"} {
		if a[k] != want {
			t.Errorf("%s is %q, not %q", k, a[k], want)
		}
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(a["additionalSettings"]), &got); err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(got, want) {
		t.Errorf("the settings are %v, not %v", got, want)
	}
	// The identifier is the one Android knows MixMusic by.
	config, err := os.ReadFile(filepath.Join(root, "mygo.config.ts"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(config, []byte(`identifier: "`+a["id"]+`"`)) {
		t.Errorf("mygo.config.ts has no identifier %q", a["id"])
	}
}

// TestPhoneAPKs offers the APK of each chip a release has for phones and
// tablets, and no other file of it.
func TestPhoneAPKs(t *testing.T) {
	re := regexp.MustCompile(phoneAPKs)
	for name, want := range map[string]bool{
		"mixmusic-0.5.14-android-arm64-v8a.apk":      true,
		"mixmusic-0.5.14-android-armeabi-v7a.apk":    true,
		"mixmusic-0.5.14-android-x86_64.apk":         true,
		"mixmusic-0.5.14-android.apk":                false,
		"mixmusic-0.5.14-android-tv.apk":             false,
		"mixmusic-0.5.14-android-tv-arm64-v8a.apk":   false,
		"mixmusic-0.5.14-android-tv-armeabi-v7a.apk": false,
		"mixmusic-0.5.14-android-tv-x86_64.apk":      false,
	} {
		if got := re.MatchString(name); got != want {
			t.Errorf("%s is offered: %v, want %v", name, got, want)
		}
	}
}

// TestNightlyAPKs offers the APK of each chip the nightly has, and neither
// those nightly.yml puts beside them while it replaces them nor another
// build's.
func TestNightlyAPKs(t *testing.T) {
	re := regexp.MustCompile(nightly.APKFilter)
	for name, want := range map[string]bool{
		"mixmusic-nightly-android-arm64-v8a.apk":             true,
		"mixmusic-nightly-android-armeabi-v7a.apk":           true,
		"mixmusic-nightly-android-x86_64.apk":                true,
		"mixmusic-nightly-android.apk":                       false,
		"new-mixmusic-nightly-android-arm64-v8a.apk":         false,
		"mixmusic-0.5.14-android-arm64-v8a.apk":              false,
		"mixmusic-0.5.14-beta-abcdef0-android-arm64-v8a.apk": false,
	} {
		if got := re.MatchString(name); got != want {
			t.Errorf("%s is offered: %v, want %v", name, got, want)
		}
	}
}

// TestNightlyRelease follows the nightly by the title and the names
// nightly.yml gives it, and no other release.
func TestNightlyRelease(t *testing.T) {
	re := regexp.MustCompile(nightly.TitleFilter)
	for title, want := range map[string]bool{
		"Nightly 2026-12-22 1937 7b6b902": true,
		"Beta beta-20261222-7f061a9":      false,
		"MixMusic v0.5.14":                false,
		"MixMusic v0.5.15 (Nightly)":      false,
		"MixMusic v0.5.13 (Android Beta)": false,
	} {
		if got := re.MatchString(title); got != want {
			t.Errorf("%q is followed: %v, want %v", title, got, want)
		}
	}
	workflow, err := os.ReadFile(filepath.Join(root, ".github", "workflows", "nightly.yml"))
	if err != nil {
		t.Fatal(err)
	}
	title := regexp.MustCompile(`(?m)^\s*title="([^"]*)"`).FindAllSubmatch(workflow, -1)
	if len(title) != 1 || !re.Match(title[0][1]) || !bytes.Contains(title[0][1], []byte("%H%M")) {
		t.Errorf("nightly.yml's titles are %q: the badge wants one, which %s matches, with the time, so each build changes it", title, nightly.TitleFilter)
	}
	if !bytes.Contains(workflow, []byte(`"nightly/mixmusic-nightly-$(basename "$apk")"`)) {
		t.Error("nightly.yml doesn't name the APKs mixmusic-nightly-*, as the badge wants")
	}
}

// TestImages keeps the docs' and the website's badge the same picture.
func TestImages(t *testing.T) {
	docs, err := os.ReadFile(filepath.Join(root, "docs", "obtainium.png"))
	if err != nil {
		t.Fatal(err)
	}
	site, err := os.ReadFile(filepath.Join(root, "site", "static", "assets", "obtainium.png"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(docs, site) {
		t.Error("docs/obtainium.png and site/static/assets/obtainium.png differ")
	}
}
