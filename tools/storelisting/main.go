// Command storelisting checks MixMusic's store listing for Android (#1465):
// the texts, pictures and changelogs of fastlane/metadata/android, which
// F-Droid's repositories read from a source repository and show in their
// apps. F-Droid cuts a text that is too long and skips a file whose name or
// format it doesn't know, without a word, so this says it first:
//
//   - a listing for English and for each language the README is in;
//   - each text there, no longer than F-Droid shows, with the HTML it shows;
//   - what's new in the version of package.json, under its versionCode;
//   - pictures of the formats and the sizes stores take.
//
// Its test checks the repository's own, so CI does.
//
//	go run ./tools/storelisting
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"log"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// listing is the folder of the listings, a folder for each language, from
// the repository's root.
const listing = "fastlane/metadata/android"

// english is the listing F-Droid falls back on.
const english = "en-US"

// texts are the texts of a listing, which each has: their longest, in
// characters, and whether F-Droid shows them on one line.
var texts = map[string]struct {
	longest int
	line    bool
}{
	"title.txt":             {50, true},
	"short_description.txt": {80, true},
	"full_description.txt":  {4000, false},
}

// changelogLongest is the longest changelog of a version, in characters.
const changelogLongest = 500

// screenshots are the folders of a listing's screenshots, by the device,
// and whether it is held upright.
var screenshots = map[string]bool{
	"phoneScreenshots":     true,
	"sevenInchScreenshots": false,
	"tenInchScreenshots":   false,
	"tvScreenshots":        false,
}

// iconSize is the icon's width and height. A screenshot's sides are between
// shotSmallest and shotLargest.
const (
	iconSize     = 512
	shotSmallest = 320
	shotLargest  = 3840
)

func main() {
	root := flag.String("root", ".", "the repository's root")
	flag.Parse()
	if err := check(*root); err != nil {
		log.Fatalf("the store listing:\n%v", err)
	}
	fmt.Println("ok: the store listing")
}

// check returns all that is wrong with the listings of the repository at
// root.
func check(root string) error {
	version, err := packageVersion(root)
	if err != nil {
		return err
	}
	code, err := versionCode(version)
	if err != nil {
		return err
	}
	released, err := releasedCodes(root)
	if err != nil {
		return err
	}
	want, err := languages(root)
	if err != nil {
		return err
	}
	entries, err := readDir(root, listing)
	if err != nil {
		return err
	}
	var errs []error
	have := map[string]bool{}
	for _, e := range entries {
		dir := path.Join(listing, e.Name())
		if !e.IsDir() || !slices.Contains(want, e.Name()) {
			errs = append(errs, fmt.Errorf("%s: a listing is in a folder of a language of the READMEs: %s", dir, strings.Join(want, ", ")))
			continue
		}
		have[e.Name()] = true
		errs = append(errs, checkListing(root, dir, released)...)
	}
	for _, l := range want {
		if !have[l] {
			errs = append(errs, fmt.Errorf("%s: no listing, and the README is in that language", path.Join(listing, l)))
		}
	}
	// The version's changelog and the icon, which the other languages fall
	// back on.
	for name, why := range map[string]string{
		fmt.Sprintf("changelogs/%d.txt", code): "what's new on Android in " + version + ", which package.json names",
		"images/icon.png":                      "the icon, which go run ./tools/phoneicons draws",
	} {
		file := path.Join(listing, english, name)
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(file))); have[english] && err != nil {
			errs = append(errs, fmt.Errorf("%s is missing: %s", file, why))
		}
	}
	slices.SortFunc(errs, func(a, b error) int { return strings.Compare(a.Error(), b.Error()) })
	return errors.Join(errs...)
}

// packageVersion is the version of package.json.
func packageVersion(root string) (string, error) {
	data, err := os.ReadFile(filepath.Join(root, "package.json"))
	if err != nil {
		return "", err
	}
	var p struct{ Version string }
	if err := json.Unmarshal(data, &p); err != nil {
		return "", fmt.Errorf("package.json: %w", err)
	}
	return p.Version, nil
}

// versionCode is the number Android orders a version by, as MyGo makes it:
// 514 for 0.5.14.
func versionCode(version string) (int, error) {
	release, _, _ := strings.Cut(version, "-")
	parts := strings.Split(release, ".")
	if len(parts) != 3 {
		return 0, fmt.Errorf("version %q isn't x.y.z", version)
	}
	code := 0
	for i, by := range []int{10000, 100, 1} {
		n, err := strconv.Atoi(parts[i])
		if err != nil || n < 0 {
			return 0, fmt.Errorf("version %q isn't x.y.z", version)
		}
		code += n * by
	}
	return code, nil
}

// heading starts the section of a released version in CHANGELOG.md.
var heading = regexp.MustCompile(`(?m)^## \[(\d+\.\d+\.\d+)\] - `)

// releasedCodes are the versionCodes of CHANGELOG.md's versions.
func releasedCodes(root string) (map[int]bool, error) {
	data, err := os.ReadFile(filepath.Join(root, "CHANGELOG.md"))
	if err != nil {
		return nil, err
	}
	codes := map[int]bool{}
	for _, m := range heading.FindAllStringSubmatch(string(data), -1) {
		code, err := versionCode(m[1])
		if err != nil {
			return nil, err
		}
		codes[code] = true
	}
	return codes, nil
}

// languages are the languages a listing is in: English, and those of the
// README's translations, README.<language>.md.
func languages(root string) ([]string, error) {
	files, err := filepath.Glob(filepath.Join(root, "README.*.md"))
	if err != nil {
		return nil, err
	}
	ls := []string{english}
	for _, f := range files {
		ls = append(ls, strings.TrimSuffix(strings.TrimPrefix(filepath.Base(f), "README."), ".md"))
	}
	return ls, nil
}

// readDir is what the folder dir holds, from the root, but the files macOS and
// Windows leave in a folder looked at, which .gitignore keeps out.
func readDir(root, dir string) ([]os.DirEntry, error) {
	entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(dir)))
	return slices.DeleteFunc(entries, func(e os.DirEntry) bool {
		return e.Name() == ".DS_Store" || e.Name() == "Thumbs.db"
	}), err
}

// checkListing returns what is wrong with the listing of a language, in
// dir from the root.
func checkListing(root, dir string, released map[int]bool) []error {
	entries, err := readDir(root, dir)
	if err != nil {
		return []error{err}
	}
	var errs []error
	have := map[string]bool{}
	for _, e := range entries {
		name := path.Join(dir, e.Name())
		have[e.Name()] = true
		limit, isText := texts[e.Name()]
		switch {
		case isText && !e.IsDir():
			errs = append(errs, checkText(root, name, limit.longest, limit.line)...)
		case e.Name() == "changelogs" && e.IsDir():
			errs = append(errs, checkChangelogs(root, name, released)...)
		case e.Name() == "images" && e.IsDir():
			errs = append(errs, checkImages(root, name)...)
		default:
			errs = append(errs, fmt.Errorf("%s: a listing has title.txt, short_description.txt, full_description.txt, changelogs and images", name))
		}
	}
	for t := range texts {
		if !have[t] {
			errs = append(errs, fmt.Errorf("%s is missing", path.Join(dir, t)))
		}
	}
	return errs
}

// checkText returns what is wrong with a text: how long it is, at most
// longest characters, and its HTML, or, on one line, that it has any.
func checkText(root, name string, longest int, line bool) []error {
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
	if err != nil {
		return []error{err}
	}
	if !utf8.Valid(data) {
		return []error{fmt.Errorf("%s isn't UTF-8", name)}
	}
	// A checkout on Windows may end lines otherwise than the repository.
	text := strings.TrimSuffix(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	var errs []error
	bad := func(format string, a ...any) { errs = append(errs, fmt.Errorf(name+": "+format, a...)) }
	if strings.TrimSpace(text) == "" {
		bad("it is empty")
		return errs
	}
	if strings.ContainsRune(text, utf8.RuneError) {
		bad("a character in it is broken (U+FFFD)")
	}
	if text != strings.TrimSpace(text) {
		bad("it starts or ends with a space or an empty line")
	}
	if n := utf8.RuneCountInString(text); n > longest {
		bad("%d characters, and F-Droid cuts it after %d", n, longest)
	}
	if line {
		if strings.Contains(text, "\n") {
			bad("it has more than one line")
		}
		if strings.ContainsAny(text, "<>") {
			bad("F-Droid shows no HTML there")
		}
		return errs
	}
	if err := checkHTML(text); err != nil {
		bad("%v", err)
	}
	return errs
}

// shown are the HTML elements F-Droid shows in a description. It takes a
// link out without notice, so a listing has none.
var shown = []string{"b", "big", "blockquote", "br", "cite", "em", "i", "li", "ol", "small", "strike", "strong", "sub", "sup", "tt", "u", "ul"}

var tag = regexp.MustCompile(`<(/?)([a-zA-Z][a-zA-Z0-9]*)[^>]*>`)

// checkHTML tells of an element F-Droid doesn't show, and of one that
// isn't closed.
func checkHTML(text string) error {
	var open []string
	for _, m := range tag.FindAllStringSubmatch(text, -1) {
		name := strings.ToLower(m[2])
		switch {
		case !slices.Contains(shown, name):
			return fmt.Errorf("F-Droid doesn't show %s", m[0])
		case name == "br":
		case m[1] == "":
			open = append(open, name)
		case len(open) == 0 || open[len(open)-1] != name:
			return fmt.Errorf("%s closes nothing", m[0])
		default:
			open = open[:len(open)-1]
		}
	}
	if len(open) > 0 {
		return fmt.Errorf("<%s> isn't closed", open[len(open)-1])
	}
	return nil
}

// checkChangelogs returns what is wrong with the changelogs of dir:
// <versionCode>.txt, each of a version CHANGELOG.md has.
func checkChangelogs(root, dir string, released map[int]bool) []error {
	entries, err := readDir(root, dir)
	if err != nil {
		return []error{err}
	}
	var errs []error
	for _, e := range entries {
		name := path.Join(dir, e.Name())
		number, isText := strings.CutSuffix(e.Name(), ".txt")
		code, err := strconv.Atoi(number)
		if e.IsDir() || !isText || err != nil || strconv.Itoa(code) != number || !released[code] {
			errs = append(errs, fmt.Errorf("%s: a changelog is named after the versionCode of a version of CHANGELOG.md, as 514.txt is 0.5.14's", name))
			continue
		}
		errs = append(errs, checkText(root, name, changelogLongest, false)...)
	}
	return errs
}

// shot is the name of a screenshot, whose number orders it: nine at most, as
// F-Droid puts 10.png before 2.png.
var shot = regexp.MustCompile(`^[1-9]\.(png|jpg|jpeg)$`)

// checkImages returns what is wrong with a listing's pictures: its icon and
// the screenshots of each device.
func checkImages(root, dir string) []error {
	entries, err := readDir(root, dir)
	if err != nil {
		return []error{err}
	}
	var errs []error
	for _, e := range entries {
		name := path.Join(dir, e.Name())
		upright, isShots := screenshots[e.Name()]
		switch {
		case e.Name() == "icon.png" && !e.IsDir():
			size, err := pictureSize(root, name)
			if err != nil {
				errs = append(errs, err)
			} else if size != image.Pt(iconSize, iconSize) {
				errs = append(errs, fmt.Errorf("%s is %d by %d, not %d by %d", name, size.X, size.Y, iconSize, iconSize))
			}
		case isShots && e.IsDir():
			errs = append(errs, checkScreenshots(root, name, upright)...)
		default:
			errs = append(errs, fmt.Errorf("%s: a listing has icon.png and folders of screenshots, such as phoneScreenshots", name))
		}
	}
	return errs
}

// checkScreenshots returns what is wrong with the screenshots of a device.
func checkScreenshots(root, dir string, upright bool) []error {
	entries, err := readDir(root, dir)
	if err != nil {
		return []error{err}
	}
	var errs []error
	for _, e := range entries {
		name := path.Join(dir, e.Name())
		if e.IsDir() || !shot.MatchString(e.Name()) {
			errs = append(errs, fmt.Errorf("%s: a screenshot is a PNG or a JPEG named by its place, from 1.png to 9.png", name))
			continue
		}
		size, err := pictureSize(root, name)
		switch {
		case err != nil:
			errs = append(errs, err)
		case min(size.X, size.Y) < shotSmallest || max(size.X, size.Y) > shotLargest:
			errs = append(errs, fmt.Errorf("%s is %d by %d: its sides are from %d to %d", name, size.X, size.Y, shotSmallest, shotLargest))
		case upright && size.X >= size.Y:
			errs = append(errs, fmt.Errorf("%s is %d by %d: a phone's stands upright", name, size.X, size.Y))
		}
	}
	return errs
}

// pictureSize is the size of a PNG or a JPEG, whose name tells which.
func pictureSize(root, name string) (image.Point, error) {
	f, err := os.Open(filepath.Join(root, filepath.FromSlash(name)))
	if err != nil {
		return image.Point{}, err
	}
	defer f.Close()
	c, format, err := image.DecodeConfig(f)
	if err != nil {
		return image.Point{}, fmt.Errorf("%s: %w", name, err)
	}
	if ext := strings.TrimPrefix(path.Ext(name), "."); format != ext && !(format == "jpeg" && ext == "jpg") {
		return image.Point{}, fmt.Errorf("%s is a %s", name, strings.ToUpper(format))
	}
	return image.Pt(c.Width, c.Height), nil
}
