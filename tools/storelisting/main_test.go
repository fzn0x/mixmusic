package main

import (
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestListing checks the repository's own listing, as the command does.
func TestListing(t *testing.T) {
	if err := check(filepath.Join("..", "..")); err != nil {
		t.Errorf("%v\nSee Releases in CONTRIBUTING.md", err)
	}
}

func TestVersionCode(t *testing.T) {
	for version, want := range map[string]int{"0.5.14": 514, "0.5.9": 509, "1.0.0": 10000, "1.2.3-beta.1": 10203} {
		if got, err := versionCode(version); err != nil || got != want {
			t.Errorf("versionCode(%q) = %d, %v, want %d", version, got, err, want)
		}
	}
	for _, version := range []string{"", "0.5", "0.5.x", "1.2.3.4"} {
		if got, err := versionCode(version); err == nil {
			t.Errorf("versionCode(%q) = %d, want an error", version, got)
		}
	}
}

// picture is a PNG, or a JPEG, of a size.
func picture(t *testing.T, format string, w, h int) string {
	t.Helper()
	var b bytes.Buffer
	img := image.NewGray(image.Rect(0, 0, w, h))
	err := png.Encode(&b, img)
	if format == "jpeg" {
		b.Reset()
		err = jpeg.Encode(&b, img, nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// TestCheck breaks a good listing one way at a time, and reads what check
// says of each.
func TestCheck(t *testing.T) {
	const en, de = listing + "/en-US/", listing + "/de/"
	good := func() map[string]string {
		return map[string]string{
			"package.json":               `{"version": "0.5.14"}`,
			"CHANGELOG.md":               "# Changelog\n\n## [Unreleased]\n\n## [0.5.14] - 2026-12-11\n\n## [0.5.13] - 2026-12-05\n",
			"README.md":                  "",
			"README.de.md":               "",
			en + "title.txt":             "MixMusic\n",
			en + "short_description.txt": strings.Repeat("é", 80) + "\n",
			en + "full_description.txt":  "One player.\r\n\r\n<b>Play</b><br>\r\n• Mixes\r\n",
			en + "changelogs/514.txt":    strings.Repeat("é", 500) + "\n",
			en + "changelogs/513.txt":    "Phones.\n",
			en + "images/icon.png":       picture(t, "png", 512, 512),
			de + "title.txt":             "MixMusic\n",
			de + "short_description.txt": "Ein Player\n",
			de + "full_description.txt":  "Ein Player.\n",

			en + "images/phoneScreenshots/1.png":      picture(t, "png", 1080, 2400),
			en + "images/phoneScreenshots/2.jpg":      picture(t, "jpeg", 1080, 2400),
			en + "images/tenInchScreenshots/1.png":    picture(t, "png", 2560, 1600),
			de + "images/sevenInchScreenshots/1.jpeg": picture(t, "jpeg", 800, 1280),

			// What macOS and Windows leave.
			listing + "/.DS_Store":                   "x",
			en + ".DS_Store":                         "x",
			en + "changelogs/.DS_Store":              "x",
			en + "images/Thumbs.db":                  "x",
			en + "images/phoneScreenshots/Thumbs.db": "x",
		}
	}
	for _, c := range []struct {
		name string
		// put is the files changed, and taken out where they are "".
		put map[string]string
		// want is in what check says, "" for a good listing.
		want string
	}{
		{"good", nil, ""},
		{"no listing of a README's language", map[string]string{"README.fr.md": "x"}, "android/fr: no listing"},
		{"a listing of no README", map[string]string{listing + "/fr/title.txt": "MixMusic"}, "android/fr: a listing is in a folder of a language"},
		{"a text missing", map[string]string{de + "short_description.txt": ""}, "de/short_description.txt is missing"},
		{"an empty text", map[string]string{de + "full_description.txt": "\n"}, "de/full_description.txt: it is empty"},
		{"a title too long", map[string]string{en + "title.txt": strings.Repeat("é", 51)}, "title.txt: 51 characters, and F-Droid cuts it after 50"},
		{"a short text too long", map[string]string{en + "short_description.txt": strings.Repeat("é", 81)}, "81 characters"},
		{"a short text of two lines", map[string]string{en + "short_description.txt": "One\nplayer"}, "more than one line"},
		{"a short text with HTML", map[string]string{en + "short_description.txt": "<b>One</b> player"}, "no HTML there"},
		{"a description too long", map[string]string{en + "full_description.txt": strings.Repeat("é", 4001)}, "4001 characters"},
		{"a space at the end", map[string]string{en + "full_description.txt": "One player. \n"}, "starts or ends with a space"},
		{"not UTF-8", map[string]string{en + "title.txt": "Mix\xffMusic"}, "title.txt isn't UTF-8"},
		{"a broken character", map[string]string{de + "full_description.txt": "Ein Pl\uFFFDyer."}, "a character in it is broken"},
		{"a link", map[string]string{en + "full_description.txt": `<a href="https://x">x</a>`}, `F-Droid doesn't show <a href="https://x">`},
		{"an open element", map[string]string{en + "full_description.txt": "<b>Play"}, "<b> isn't closed"},
		{"an element closed twice", map[string]string{en + "full_description.txt": "<b>Play</b></b>"}, "</b> closes nothing"},
		{"a file of another name", map[string]string{de + "short.txt": "x"}, "de/short.txt: a listing has title.txt"},
		{"no changelog of the version", map[string]string{en + "changelogs/514.txt": ""}, "changelogs/514.txt is missing: what's new on Android in 0.5.14"},
		{"a changelog too long", map[string]string{en + "changelogs/514.txt": strings.Repeat("é", 501)}, "501 characters"},
		{"a changelog named after the version", map[string]string{en + "changelogs/0.5.14.txt": "x"}, "0.5.14.txt: a changelog is named after"},
		{"a changelog of no version", map[string]string{en + "changelogs/599.txt": "x"}, "599.txt: a changelog is named after"},
		{"a changelog's padded number", map[string]string{en + "changelogs/0514.txt": "x"}, "0514.txt: a changelog is named after"},
		{"no icon", map[string]string{en + "images/icon.png": ""}, "images/icon.png is missing"},
		{"a small icon", map[string]string{en + "images/icon.png": picture(t, "png", 192, 192)}, "icon.png is 192 by 192, not 512 by 512"},
		{"a folder of no device", map[string]string{en + "images/screenshots/1.png": picture(t, "png", 1080, 2400)}, "images/screenshots: a listing has"},
		{"a screenshot's name", map[string]string{en + "images/phoneScreenshots/home.png": picture(t, "png", 1080, 2400)}, "home.png: a screenshot is a PNG or a JPEG named by its place"},
		{"a tenth screenshot", map[string]string{en + "images/phoneScreenshots/10.png": picture(t, "png", 1080, 2400)}, "10.png: a screenshot is a PNG or a JPEG named by its place"},
		{"a WebP", map[string]string{en + "images/phoneScreenshots/3.webp": "x"}, "3.webp: a screenshot is a PNG or a JPEG"},
		{"a JPEG named PNG", map[string]string{en + "images/phoneScreenshots/3.png": picture(t, "jpeg", 1080, 2400)}, "3.png is a JPEG"},
		{"no picture", map[string]string{en + "images/phoneScreenshots/3.png": "x"}, "3.png: image: unknown format"},
		{"a phone on its side", map[string]string{en + "images/phoneScreenshots/3.png": picture(t, "png", 2400, 1080)}, "a phone's stands upright"},
		{"a screenshot too large", map[string]string{en + "images/tvScreenshots/1.png": picture(t, "png", 3841, 2160)}, "its sides are from 320 to 3840"},
		{"a screenshot too small", map[string]string{en + "images/tvScreenshots/1.png": picture(t, "png", 640, 319)}, "its sides are from 320 to 3840"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			files := good()
			for name, text := range c.put {
				files[name] = text
			}
			for name, text := range files {
				if _, changed := c.put[name]; changed && text == "" {
					continue
				}
				file := filepath.Join(root, filepath.FromSlash(name))
				if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			err := check(root)
			switch {
			case c.want == "" && err != nil:
				t.Errorf("a good listing: %v", err)
			case c.want != "" && err == nil:
				t.Errorf("nothing is wrong, want %q", c.want)
			case c.want != "" && (!strings.Contains(err.Error(), c.want) || strings.Contains(err.Error(), "\n")):
				t.Errorf("got %q, want %q alone", err, c.want)
			}
		})
	}
}
