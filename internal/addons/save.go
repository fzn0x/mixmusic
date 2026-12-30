package addons

import (
	"bytes"
	"encoding/json"
	"errors"
	"image/color"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/fzn0x/mixmusic/internal/colors"
)

// SavedAuthor is the author of the themes SaveTheme writes: a theme.json
// needs one, and MixMusic doesn't ask the user's name for it.
const SavedAuthor = "a MixMusic listener"

// SavedPrefix starts the ids of the themes SaveTheme writes, and of no other.
const SavedPrefix = "my-"

// SaveTheme writes t as a new theme of the user's, a folder with a
// theme.json, and returns the theme's id. The id is made of t's name, and is
// one no theme has: nothing is written over. SaveTheme sets the version, the
// author and the list of files too.
func (m *Manager) SaveTheme(t Theme) (id string, err error) {
	if m.Dir == "" {
		return "", errors.New("addons: no folder of add-ons")
	}
	parent, err := m.FolderOf(KindTheme)
	if err != nil {
		return "", err
	}
	if t.ID, err = freeID(parent, savedID(t.Name)); err != nil {
		return "", err
	}
	name := manifestName(KindTheme)
	t.Version, t.Author, t.Files = "1.0.0", SavedAuthor, []string{name}
	if err := t.Validate(); err != nil {
		return "", err
	}
	data, err := t.manifest()
	if err != nil {
		return "", err
	}
	// In a folder List passes over first, for the theme to be there whole or
	// not at all.
	tmp, err := os.MkdirTemp(parent, "."+t.ID+"-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	if err := os.WriteFile(filepath.Join(tmp, name), data, 0o644); err != nil {
		return "", err
	}
	return t.ID, os.Rename(tmp, filepath.Join(parent, t.ID))
}

// savedID is the id of a theme saved under name: my- and name's letters
// without their marks and its digits, with a dash for what is between them.
// The my- keeps it apart from the ids of the marketplace, which has none of
// those (tools/registry), and whose updates replace the theme of their id. A name with no Latin letter or digit gives
// my-theme.
func savedID(name string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(name)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case unicode.Is(unicode.Mn, r):
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
	}
	// Room for the number freeID may add.
	id := b.String()
	id = strings.Trim(id[:min(len(id), 50)], "-")
	switch {
	case id == "", id == "my":
		return "my-theme"
	case strings.HasPrefix(id, SavedPrefix):
		return id
	}
	return SavedPrefix + id
}

// freeID is id, or id with the first number after it, from 2, that makes an
// id no theme in the folder parent has.
func freeID(parent, id string) (string, error) {
	free := id
	for n := 2; ; n++ {
		_, err := os.Lstat(filepath.Join(parent, free))
		if errors.Is(err, os.ErrNotExist) {
			return free, nil
		}
		if err != nil {
			return "", err
		}
		free = id + "-" + strconv.Itoa(n)
	}
}

// manifest is t's theme.json, in the order docs/themes.md has its fields and
// its colours, for the user to change by hand.
func (t Theme) manifest() ([]byte, error) {
	shades := make([]string, len(ColorKeys))
	for i, key := range ColorKeys {
		// Neither holds what JSON escapes: Validate has seen to it.
		shades[i] = strconv.Quote(key) + ":" + strconv.Quote(t.Colors[key])
	}
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	err := enc.Encode(struct {
		ID      string          `json:"id"`
		Name    string          `json:"name"`
		Version string          `json:"version"`
		Author  string          `json:"author"`
		Scheme  string          `json:"scheme"`
		Colors  json.RawMessage `json:"colors"`
		Fonts   Fonts           `json:"fonts"`
		Radius  string          `json:"radius,omitempty"`
		Files   []string        `json:"files"`
	}{t.ID, t.Name, t.Version, t.Author, t.Scheme, json.RawMessage("{" + strings.Join(shades, ",") + "}"), t.Fonts, t.Radius, t.Files})
	return out.Bytes(), err
}

// Readable is t with the colours changed that keep its words from reading,
// until CheckContrast finds none, and tells whether any was. An ink goes to
// the nearest shade that reads on all its grounds. Where none does, it turns
// black or white, whichever reads on the window's ground, and the other
// grounds go to the nearest shades it reads on. The ink of the tiles stays
// light or dark, as it is, and the tiles change under it: white words on them
// are a choice of the user's, in Mix's options.
func (t Theme) Readable() (Theme, bool) {
	shown := map[string]color.NRGBA{}
	for _, key := range ColorKeys {
		c, ok := colors.Parse(t.Colors[key])
		if !ok {
			return t, false
		}
		shown[key] = c
	}
	bg := shown["bg"]
	changed := false
	t.Colors = maps.Clone(t.Colors)
	set := func(key string, c color.NRGBA) { shown[key], t.Colors[key], changed = c, Hex(c), true }
	readsOn := func(ink color.NRGBA, ground string) bool {
		on := colors.Over(shown[ground], bg)
		return colors.Contrast(colors.Over(ink, on), on) >= MinContrast
	}
	for _, p := range inkedPairs {
		reads := func(ink color.NRGBA) bool {
			return !slices.ContainsFunc(p.grounds, func(g string) bool { return !readsOn(ink, g) })
		}
		if reads(shown[p.ink]) {
			continue
		}
		ink := colors.Over(shown[p.ink], colors.Over(shown[p.grounds[0]], bg))
		tiles := p.fills && len(p.grounds) > 1
		if !tiles {
			if near, ok := colors.Nearest(ink, reads); ok {
				set(p.ink, near)
				continue
			}
		}
		white, black := color.NRGBA{R: 255, G: 255, B: 255, A: 255}, color.NRGBA{A: 255}
		light := colors.Contrast(white, bg) > colors.Contrast(black, bg)
		if tiles {
			light = colors.Contrast(ink, black) > colors.Contrast(ink, white)
		}
		if ink = black; light {
			ink = white
		}
		set(p.ink, ink)
		for _, g := range p.grounds {
			if readsOn(ink, g) {
				continue
			}
			if near, ok := colors.Nearest(colors.Over(shown[g], bg), func(ground color.NRGBA) bool { return colors.Contrast(ink, ground) >= MinContrast }); ok {
				set(g, near)
			}
		}
	}
	return t, changed
}
