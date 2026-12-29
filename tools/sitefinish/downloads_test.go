package main

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// TestDownloads keeps the files that the home page's download cards link
// to among those a release has, as its notes list them (#1841).
func TestDownloads(t *testing.T) {
	read := func(name, pattern string) map[string]bool {
		data, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		found := map[string]bool{}
		for _, m := range regexp.MustCompile(pattern).FindAllStringSubmatch(string(data), -1) {
			found[m[1]] = true
		}
		if len(found) == 0 {
			t.Fatalf("%s names no file", name)
		}
		return found
	}
	released := read(".github/release-notes.md", `/mixmusic-\{version\}([^)\s]+)\)`)
	for file := range read("site/templates/index.html", `data-file href="\{\{ file \}\}([^"]+)"`) {
		if !released[file] {
			t.Errorf("the site links to mixmusic-<version>%s, which .github/release-notes.md doesn't list", file)
		}
	}
}
