package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

var root = filepath.Join("..", "..")

// TestAddress keeps the address of the READMEs, the docs and the site's page
// as the command prints it: F-Droid refuses the repository with another fingerprint.
func TestAddress(t *testing.T) {
	if !regexp.MustCompile(`^[0-9A-F]{64}$`).MatchString(fingerprint) {
		t.Errorf("the fingerprint is %q, not 64 hexadecimal digits", fingerprint)
	}
	files, err := filepath.Glob(filepath.Join(root, "README*.md"))
	if err != nil || len(files) < 2 {
		t.Fatalf("the READMEs: %v, %v", files, err)
	}
	files = append(files, filepath.Join(root, "docs", "getting-started.md"), filepath.Join(root, "site", "templates", "fdroid.html"))
	pattern := regexp.MustCompile(`https://[^\s"')>]*/fdroid/repo[^\s"')>]*`)
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Error(err)
			continue
		}
		found := pattern.FindAllString(string(data), -1)
		if len(found) == 0 {
			t.Errorf("%s doesn't give the repository's address", filepath.Base(f))
		}
		for _, a := range found {
			if a != address {
				t.Errorf("%s has %s, not %s. Put there what go run ./tools/fdroid prints.", filepath.Base(f), a, address)
			}
		}
	}
}

// TestCode keeps the picture of the code as the command draws it.
func TestCode(t *testing.T) {
	want, err := code()
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(root, "docs", "fdroid.png"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Error("docs/fdroid.png holds another address. Run go run ./tools/fdroid")
	}
}
