package main

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// MyGo's source, at the version of go.mod, still has what the change goes in:
// a new MyGo that finds the release before otherwise fails here, not in a
// release.
func TestPatchFitsMyGo(t *testing.T) {
	dir, err := moduleDir()
	if err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(source)))
	if err != nil {
		t.Fatal(err)
	}
	got, err := patch(src)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), source, got, parser.SkipObjectResolution); err != nil {
		t.Fatal(err)
	}
	body := string(got)[strings.Index(string(got), renamed)+len(renamed):]
	body, _, _ = strings.Cut(body, "\n}\n")
	// The names it looks for: that of the latest release's update file, and
	// that of an earlier release's.
	for _, want := range []string{"c.updateFeed(target)", "update.ManifestName(target)"} {
		if !strings.Contains(body, want) {
			t.Errorf("fetchDeltaManifest has no %s after the change", want)
		}
	}
	// Anything else it did with the target would take the new name too.
	if n := strings.Count(body, "target"); n != 2 {
		t.Errorf("fetchDeltaManifest reads target %d times, not 2:\n%s", n, body)
	}
}

func TestPatchRefusesAnotherSource(t *testing.T) {
	for _, src := range []string{"package main\n", lookup + "}\n" + lookup + "}\n"} {
		if _, err := patch([]byte(src)); err == nil {
			t.Errorf("patch took %q", src)
		}
	}
}

// The line added names each target as its files are named, and leaves
// Windows'.
func TestRenames(t *testing.T) {
	_, line, _ := strings.Cut(renamed, "\n")
	if want := `	target = strings.NewReplacer("linux-", "linux-gtk4-", "darwin-", "darwin-macos13-").Replace(target)` + "\n"; line != want {
		t.Errorf("the line added is %q, not %q", line, want)
	}
	for target, want := range map[string]string{
		"linux-amd64":      "linux-gtk4-amd64",
		"linux-arm64":      "linux-gtk4-arm64",
		"darwin-universal": "darwin-macos13-universal",
		"windows-amd64":    "windows-amd64",
	} {
		if got := strings.NewReplacer(names...).Replace(target); got != want {
			t.Errorf("%s is looked for as %s, not %s", target, got, want)
		}
	}
}

// The names are those the release gives its files, and those the app looks
// for.
func TestNames(t *testing.T) {
	for file, wants := range map[string][]string{
		"../../.github/workflows/desktop-apps.yml": {
			`linux-*) files="` + linuxFiles + `$arch" ;;`,
			`darwin-*) files="` + macFiles + `$arch" ;;`,
		},
		"../../internal/app/updates.go": {
			`linuxFiles = "` + strings.TrimSuffix(linuxFiles, "-") + `"`,
			`macFiles   = "` + strings.TrimSuffix(strings.TrimPrefix(macFiles, "darwin-"), "-") + `"`,
		},
	} {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range wants {
			if !strings.Contains(string(data), want) {
				t.Errorf("%s has no %s", file, want)
			}
		}
	}
}
