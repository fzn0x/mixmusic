package addons

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Facts are what a theme tells of itself beyond its look, for the pages that
// list, search and credit themes. Every one may be left out. They sit at the
// top level of theme.json and of the registry's entries, where the versions of
// MixMusic that don't know them pass over them: none may go inside "colors",
// for a color those don't know keeps them from installing the theme.
type Facts struct {
	// Tags are of the list Tags, maxTags at most.
	Tags []string `json:"tags,omitempty"`
	// License is the theme's own: License for the community's.
	License string `json:"license,omitempty"`
	// BasedOn is what the theme was made from, as a palette or a theme of
	// another app.
	BasedOn *Origin `json:"basedOn,omitempty"`
	// Homepage is an https address of the theme's own page.
	Homepage string `json:"homepage,omitempty"`
}

// Origin credits what a theme was made from.
type Origin struct {
	Name   string `json:"name"`
	Author string `json:"author"`
	// URL is the https address of its page or its repository.
	URL string `json:"url"`
	// License is its SPDX identifier, as "MIT".
	License string `json:"license"`
}

// Tags are the tags a theme may take, each a word on its look. Whether it's
// dark or light is its scheme's to tell.
var Tags = []string{
	"calm", "colorful", "cool", "minimal", "monochrome", "nature",
	"neon", "pastel", "playful", "retro", "space", "warm",
}

// maxTags is how many tags a theme takes at the most, so that each still sets
// it apart.
const maxTags = 4

// License is what the community's themes are published under, as all of the
// repository, as an SPDX expression (docs/license.md).
const License = "MIT OR GPL-3.0-only"

// spdxRe matches the SPDX identifier of a license, or an expression of a few.
var spdxRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.+-]{0,40}(?: (?:OR|AND|WITH) [A-Za-z0-9][A-Za-z0-9.+-]{0,40}){0,3}$`)

// ParseFacts reads and checks the facts of a theme's manifest. ParseTheme
// passes them over: a theme whose facts are wrong loads all the same.
func ParseFacts(manifest []byte) (Facts, error) {
	var f Facts
	if err := json.Unmarshal(manifest, &f); err != nil {
		return f, fmt.Errorf("theme.json: %w", err)
	}
	return f, f.Validate()
}

// Validate checks every fact told.
func (f Facts) Validate() error {
	var errs []error
	if len(f.Tags) > maxTags {
		errs = append(errs, fmt.Errorf("a theme has %d tags at most", maxTags))
	}
	for i, tag := range f.Tags {
		switch {
		case !slices.Contains(Tags, tag):
			errs = append(errs, fmt.Errorf("tag %q is unknown; known ones: %s", tag, strings.Join(Tags, ", ")))
		case slices.Contains(f.Tags[:i], tag):
			errs = append(errs, fmt.Errorf("tag %q is there twice", tag))
		}
	}
	if f.License != "" && f.License != License {
		errs = append(errs, fmt.Errorf("license %q isn't %q, which themes are published under", f.License, License))
	}
	if f.BasedOn != nil {
		if err := f.BasedOn.validate(); err != nil {
			errs = append(errs, fmt.Errorf("basedOn: %w", err))
		}
	}
	if f.Homepage != "" && !validPage(f.Homepage) {
		errs = append(errs, errors.New("homepage must be an https address"))
	}
	return errors.Join(errs...)
}

func (o Origin) validate() error {
	var errs []error
	for _, w := range []struct{ field, text string }{{"name", o.Name}, {"author", o.Author}} {
		if !validWords(w.text) {
			errs = append(errs, fmt.Errorf("%s is required, on one line, at most 60 characters", w.field))
		}
	}
	if !validPage(o.URL) {
		errs = append(errs, errors.New("url must be an https address"))
	}
	if !spdxRe.MatchString(o.License) {
		errs = append(errs, errors.New(`license must be an SPDX identifier, as "MIT"`))
	}
	return errors.Join(errs...)
}

// validWords reports whether s is a name to show on a line.
func validWords(s string) bool {
	return strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= 60 && !strings.ContainsFunc(s, unicode.IsControl)
}

// validPage reports whether s is the https address of a web page, without a
// user name or a password in it.
func validPage(s string) bool {
	u, err := url.Parse(s)
	return err == nil && len(s) <= 300 && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && !strings.ContainsAny(s, " \"'<>`\\")
}

// known returns the facts of f this version of MixMusic knows and that hold:
// a registry may be newer than the app, or somebody else's.
func (f Facts) known() Facts {
	var tags []string
	for _, tag := range f.Tags {
		if len(tags) < maxTags && slices.Contains(Tags, tag) && !slices.Contains(tags, tag) {
			tags = append(tags, tag)
		}
	}
	f.Tags = tags
	if !spdxRe.MatchString(f.License) {
		f.License = ""
	}
	if f.BasedOn != nil && f.BasedOn.validate() != nil {
		f.BasedOn = nil
	}
	if !validPage(f.Homepage) {
		f.Homepage = ""
	}
	return f
}
