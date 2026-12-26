package addons

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

// withFacts is validTheme with facts at its top level.
func withFacts(facts string) string {
	return strings.Replace(validTheme, `"scheme": "dark",`, `"scheme": "dark", `+facts+`,`, 1)
}

const goodFacts = `"tags": ["calm", "retro"], "license": "MIT OR GPL-3.0-only", "homepage": "https://example.com/themes/test",
	"basedOn": {"name": "Old Test", "author": "Someone Else", "url": "https://example.com/old", "license": "Apache-2.0"}`

func TestParseFacts(t *testing.T) {
	f, err := ParseFacts([]byte(withFacts(goodFacts)))
	want := Facts{Tags: []string{"calm", "retro"}, License: License, Homepage: "https://example.com/themes/test",
		BasedOn: &Origin{Name: "Old Test", Author: "Someone Else", URL: "https://example.com/old", License: "Apache-2.0"}}
	if err != nil || !reflect.DeepEqual(f, want) {
		t.Errorf("facts = %+v, %v", f, err)
	}
	if !reflect.DeepEqual(f.known(), want) {
		t.Errorf("known of them: %+v", f.known())
	}
	// Each may be left out, and so may all.
	if f, err := ParseFacts([]byte(validTheme)); err != nil || !reflect.DeepEqual(f, Facts{}) {
		t.Errorf("without facts: %+v, %v", f, err)
	}
}

// TestParseFactsRejects refuses facts that don't hold, which the registry
// tool tells of; the theme itself loads all the same, as it did in the versions
// that pass them over.
func TestParseFactsRejects(t *testing.T) {
	for name, c := range map[string]struct{ from, to, says string }{
		"unknown tag":           {`"retro"`, `"dark"`, `tag "dark" is unknown; known ones: calm`},
		"tag twice":             {`"retro"`, `"calm"`, `tag "calm" is there twice`},
		"too many tags":         {`"calm", "retro"`, `"calm", "retro", "cool", "space", "warm"`, "4 tags at most"},
		"tags as a word":        {`["calm", "retro"]`, `"calm"`, "theme.json"},
		"another license":       {`"license": "MIT OR GPL-3.0-only"`, `"license": "MIT"`, `license "MIT" isn't "MIT OR GPL-3.0-only"`},
		"license as an object":  {`"license": "MIT OR GPL-3.0-only"`, `"license": {"name": "MIT"}`, "theme.json"},
		"homepage over http":    {`"https://example.com/themes/test"`, `"http://example.com/themes/test"`, "homepage must be an https address"},
		"homepage of script":    {`"https://example.com/themes/test"`, `"javascript:alert(1)"`, "homepage must be an https address"},
		"homepage without host": {`"https://example.com/themes/test"`, `"https:///themes"`, "homepage must be an https address"},
		"homepage with a user":  {`"https://example.com/themes/test"`, `"https://example.com@evil.test/"`, "homepage must be an https address"},
		"homepage with a quote": {`"https://example.com/themes/test"`, `"https://example.com/\"onclick"`, "homepage must be an https address"},
		"origin without name":   {`"name": "Old Test"`, `"name": " "`, "basedOn: name is required"},
		"origin on two lines":   {`"name": "Old Test"`, `"name": "Old\nTest"`, "basedOn: name is required"},
		"origin without author": {`"author": "Someone Else", `, ``, "basedOn: author is required"},
		"origin without page":   {`"url": "https://example.com/old", `, ``, "basedOn: url must be an https address"},
		"origin's license":      {`"license": "Apache-2.0"`, `"license": "see the README"`, "basedOn: license must be an SPDX identifier"},
	} {
		facts := strings.Replace(goodFacts, c.from, c.to, 1)
		if facts == goodFacts {
			t.Fatalf("%s: the edit does not apply", name)
		}
		theme := []byte(withFacts(facts))
		if _, err := ParseFacts(theme); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := ParseTheme(theme); err != nil {
			t.Errorf("%s: the theme doesn't load: %v", name, err)
		}
	}
	long := strings.Repeat("ж", 60)
	if err := (Origin{Name: long, Author: long, URL: "https://example.com", License: "MIT OR GPL-3.0-only"}).validate(); err != nil {
		t.Errorf("names of 60 letters: %v", err)
	}
	if err := (Origin{Name: long + "ж", Author: long, URL: "https://example.com", License: "MIT"}).validate(); err == nil {
		t.Error("a name of 61 letters is taken")
	}
}

// TestKnownFacts keeps, of what a registry tells of a theme, what this version
// knows and what holds, each on its own.
func TestKnownFacts(t *testing.T) {
	sea := Origin{Name: "Sea", Author: "B", URL: "https://example.com/sea", License: "MIT"}
	noPage := sea
	noPage.URL = "http://example.com/sea"
	all := Facts{Tags: []string{"cool"}, License: "Apache-2.0", BasedOn: &sea, Homepage: "https://example.com"}
	for name, c := range map[string]struct {
		change func(*Facts)
		want   func(*Facts)
	}{
		"all":            {func(*Facts) {}, func(*Facts) {}},
		"a newer tag":    {func(f *Facts) { f.Tags = []string{"holographic", "cool", "cool"} }, func(*Facts) {}},
		"too many tags":  {func(f *Facts) { f.Tags = Tags }, func(f *Facts) { f.Tags = Tags[:maxTags] }},
		"no license":     {func(f *Facts) { f.License = "see <b>here</b>" }, func(f *Facts) { f.License = "" }},
		"a bad origin":   {func(f *Facts) { f.BasedOn = &noPage }, func(f *Facts) { f.BasedOn = nil }},
		"a bad homepage": {func(f *Facts) { f.Homepage = "file:///C:/x" }, func(f *Facts) { f.Homepage = "" }},
	} {
		got, want := all, all
		c.change(&got)
		c.want(&want)
		if got = got.known(); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v, not %+v", name, got, want)
		}
	}
}

func TestTagsInOrder(t *testing.T) {
	if !slices.IsSorted(Tags) || len(slices.Compact(slices.Clone(Tags))) != len(Tags) {
		t.Errorf("tags out of order, or twice: %q", Tags)
	}
}
