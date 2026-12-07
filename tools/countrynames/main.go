// Command countrynames makes locales/countries.tsv, the names of the
// countries of YouTube Music's content (youtube.Regions) in each language
// MixMusic shows, which Settings › Accounts › YouTube Music › Country lists
// (#650). They are CLDR's, as golang.org/x/text/language/display has them:
// read here, as the app would otherwise carry every language's name of
// every region, 2 MB, to show 109 of them.
//
// Its first line holds the codes of the countries, its next ones a
// language each, by its tag, then the countries' names in it, in that
// order, tab-separated. Run it again when a language joins locales/ or
// locales/more/, or when Regions change:
//
//	go run ./tools/countrynames
package main

import (
	"bytes"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/text/language"
	"golang.org/x/text/language/display"

	"github.com/fzn0x/mixmusic/internal/youtube"
)

func main() {
	dir := flag.String("dir", "locales", "the folder of the catalogs, en.json among them")
	out := flag.String("o", "locales/countries.tsv", "the file to write")
	flag.Parse()
	tags, err := languages(*dir)
	if err != nil {
		log.Fatal(err)
	}
	data, err := table(tags)
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(*out, data, 0o644); err != nil {
		log.Fatal(err)
	}
}

// languages are the tags of the catalogs of dir and of dir/more, sorted.
func languages(dir string) ([]string, error) {
	var tags []string
	for _, pattern := range []string{filepath.Join(dir, "*.json"), filepath.Join(dir, "more", "*.json")} {
		files, err := filepath.Glob(pattern)
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			tags = append(tags, strings.TrimSuffix(filepath.Base(f), ".json"))
		}
	}
	slices.Sort(tags)
	return tags, nil
}

// table writes the names of youtube.Regions in each language of tags, ""
// for one CLDR doesn't name, whose English name the app shows. A language
// CLDR names no country in fails it, as its names would be another
// language's.
func table(tags []string) ([]byte, error) {
	var b bytes.Buffer
	b.WriteString("tag\t" + strings.Join(youtube.Regions, "\t") + "\n")
	english := names("en")
	for _, tag := range tags {
		row := names(tag)
		if tag != "en" && slices.Equal(row, english) {
			return nil, fmt.Errorf("CLDR names the countries of %s as those of English", tag)
		}
		var missing []string
		for i, name := range row {
			if strings.ContainsAny(name, "\t\n") {
				return nil, fmt.Errorf("CLDR's name of %s in %s is %q", youtube.Regions[i], tag, name)
			}
			if name == "" {
				missing = append(missing, youtube.Regions[i])
			}
		}
		if len(missing) > 0 {
			log.Printf("%s: CLDR has no name of %s", tag, strings.Join(missing, ", "))
		}
		b.WriteString(tag + "\t" + strings.Join(row, "\t") + "\n")
	}
	return b.Bytes(), nil
}

// names are the names of youtube.Regions in the language of tag.
func names(tag string) []string {
	namer := display.Regions(language.Make(tag))
	out := make([]string, len(youtube.Regions))
	for i, code := range youtube.Regions {
		out[i] = namer.Name(language.MustParseRegion(code))
	}
	return out
}
