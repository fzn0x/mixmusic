package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSummarySkipsAPicture passes over a paragraph that is only a picture,
// as a release page's banner, and leaves out a picture within the
// summary (#1422).
func TestSummarySkipsAPicture(t *testing.T) {
	for _, c := range []struct{ notes, want string }{
		{"![MixMusic 0.5.14](https://example.com/b.webp)\n\nMixMusic 0.5.14 plays more.\n\n## Highlights", "MixMusic 0.5.14 plays more."},
		{"MixMusic plays more. ![a cover](https://example.com/c.webp)\n\n![banner](https://example.com/b.webp)", "MixMusic plays more."},
		{"![banner](https://example.com/b.webp)\n\n## Highlights\n\n- More.", ""},
		{"[![MixMusic](https://example.com/b.webp)](https://mixmusic.functionx.dev)\n\nMixMusic plays more.", "MixMusic plays more."},
	} {
		if got := summary(c.notes); got != c.want {
			t.Errorf("summary(%q) = %q, want %q", c.notes, got, c.want)
		}
	}
}

// TestReleasePagesSummary reads every release page of .github/releases as
// the update offer does: each opens with a sentence of its own, never a
// picture or a heading, so a copy of MixMusic offering the update, even
// one that predates the pages, shows what the release is about (#1422).
func TestReleasePagesSummary(t *testing.T) {
	pages, err := filepath.Glob("../../.github/releases/v*.md")
	if err != nil || len(pages) == 0 {
		t.Fatalf("no release pages: %v", err)
	}
	for _, page := range pages {
		b, err := os.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		notes := string(b)
		first, _, _ := strings.Cut(strings.TrimSpace(notes), "\n\n")
		if strings.HasPrefix(first, "!") || strings.HasPrefix(first, "#") || strings.HasPrefix(first, "<") {
			t.Errorf("%s opens with %q: copies that offer the update show it as its summary", page, first)
		}
		if got := summary(notes); got == "" || strings.Contains(got, "](") {
			t.Errorf("%s sums up as %q", page, got)
		}
	}
}
