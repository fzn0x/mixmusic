package app

// The font files the user adds for the interface's typeface (#602): a
// TrueType or OpenType font, or a collection of them, copied into the data
// folder's fonts, where the interface finds it as it starts, by the family
// its name table gives. Its letters stay on this computer.

import (
	"bytes"
	"errors"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/image/font/sfnt"

	"github.com/fzn0x/mixmusic/locales"
)

// FontFile is a font file of the data folder's fonts: the family its first
// font's name table gives, and its bytes.
type FontFile struct {
	Family string
	Data   []byte
}

// errNotFont is a file that isn't a TrueType or OpenType font.
var errNotFont = wordedLater("the file isn't a TrueType or OpenType font", locales.AppearanceTypefaceNotFont, nil)

// fontExts are the extensions of the font files the data folder keeps.
var fontExts = []string{".ttf", ".otf", ".ttc", ".otc"}

// fontsDir is the data folder's fonts.
func (a *App) fontsDir() string { return filepath.Join(a.opts.DataDir, "fonts") }

// FontFiles reads the font files of the data folder's fonts, in the order
// of their names. One that doesn't read is left out, and logged.
func (s *System) FontFiles() []FontFile {
	entries, err := os.ReadDir(s.a.fontsDir())
	if err != nil {
		return nil
	}
	var out []FontFile
	for _, e := range entries {
		if e.IsDir() || !slices.Contains(fontExts, strings.ToLower(filepath.Ext(e.Name()))) {
			continue
		}
		path := filepath.Join(s.a.fontsDir(), e.Name())
		f, err := readFontFile(path)
		if err != nil {
			log.Printf("mixmusic: the font file %s: %v", e.Name(), err)
			continue
		}
		out = append(out, f)
	}
	return out
}

// AddFont copies the font file at path into the data folder's fonts, and
// returns it: the file of the same bytes already there, if any, else a
// copy under its own name, numbered after a file of that name.
func (s *System) AddFont(path string) (FontFile, error) {
	f, err := readFontFile(path)
	if err != nil {
		return FontFile{}, err
	}
	dir := s.a.fontsDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return FontFile{}, err
	}
	ext := strings.ToLower(filepath.Ext(path))
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	for n := 1; ; n++ {
		name := base + ext
		if n > 1 {
			name = base + "-" + strconv.Itoa(n) + ext
		}
		dst := filepath.Join(dir, name)
		have, err := os.ReadFile(dst)
		switch {
		case err == nil && bytes.Equal(have, f.Data):
			return f, nil
		case err == nil:
			continue
		case !errors.Is(err, os.ErrNotExist):
			return FontFile{}, err
		}
		if err := os.WriteFile(dst, f.Data, 0o644); err != nil {
			return FontFile{}, err
		}
		return f, nil
	}
}

// readFontFile reads the font file at path, which must be a font of
// fontExts: its family, and its bytes.
func readFontFile(path string) (FontFile, error) {
	if !slices.Contains(fontExts, strings.ToLower(filepath.Ext(path))) {
		return FontFile{}, errNotFont
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return FontFile{}, err
	}
	family, err := fontFamily(data)
	if err != nil {
		return FontFile{}, err
	}
	return FontFile{Family: family, Data: data}, nil
}

// fontFamily is the family of data's first font, as its name table gives
// it: its typographic family, which holds all its weights, else its
// family.
func fontFamily(data []byte) (string, error) {
	c, err := sfnt.ParseCollection(data)
	if err != nil {
		return "", errNotFont
	}
	f, err := c.Font(0)
	if err != nil {
		return "", errNotFont
	}
	var b sfnt.Buffer
	for _, id := range []sfnt.NameID{sfnt.NameIDTypographicFamily, sfnt.NameIDFamily} {
		if name, err := f.Name(&b, id); err == nil && strings.TrimSpace(name) != "" {
			return strings.TrimSpace(name), nil
		}
	}
	return "", errNotFont
}
