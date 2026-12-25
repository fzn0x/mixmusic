package main

import (
	"embed"
	"log"
	"sync"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
)

// The interface's face is Selawik, as the web interface's was, in
// TrueType, which MyGo reads: the WOFF2 files of the web interface
// unpacked. OFL.txt is their license. Mochi's round face, Quicksand, which
// no system has, comes along in its static weights, as MyGo reads no
// variable font; quicksand-OFL.txt is theirs. Roboto Flex, the Material
// themes' face, comes as static instances of its variable font, at the
// weights of Material's type scale, and Archivo SemiCondensed ExtraBold
// sets the Walnut themes' headings; robotoflex-OFL.txt and archivo-OFL.txt
// are their licenses. Inter Display Bold, Inter's cut for large text, sets
// the Glass style of the full-screen lyrics: its Latin, Greek and Cyrillic
// letters, from Inter 4.1, under interdisplay-OFL.txt.
//
//go:embed fonts/*.txt
var fontLicenses embed.FS

// The faces, each in a variable of its own: these are the program's own
// bytes, which MyGo reads where they are. Read from an embed.FS, each would
// be a copy, over a megabyte in all for as long as MixMusic runs (#1705).
// Nothing may write in them.
var (
	//go:embed fonts/selawkl.ttf
	selawikLight []byte
	//go:embed fonts/selawk.ttf
	selawikRegular []byte
	//go:embed fonts/selawksb.ttf
	selawikSemibold []byte
	//go:embed fonts/selawkb.ttf
	selawikBold []byte
	//go:embed fonts/selawksl.ttf
	selawikSemilight []byte
	//go:embed fonts/quicksand-light.ttf
	quicksandLight []byte
	//go:embed fonts/quicksand-regular.ttf
	quicksandRegular []byte
	//go:embed fonts/quicksand-bold.ttf
	quicksandBold []byte
	//go:embed fonts/robotoflex-regular.ttf
	robotoFlexRegular []byte
	//go:embed fonts/robotoflex-medium.ttf
	robotoFlexMedium []byte
	//go:embed fonts/robotoflex-bold.ttf
	robotoFlexBold []byte
	//go:embed fonts/archivo-semicondensed-extrabold.ttf
	archivoExtraBold []byte
	//go:embed fonts/interdisplay-bold.ttf
	interDisplayBold []byte
)

const (
	// face is the family of the interface's text.
	face = "Selawik"
	// faceSemilight is Selawik Semilight, the nav labels' weight, 350 in
	// the web interface. It says it weighs 300, as Selawik Light does, so
	// it is registered under a family of its own, which MyGo keeps to its
	// file (fonts).
	faceSemilight = "Selawik Semilight"
	// faceRound is Quicksand, Mochi's face.
	faceRound = "Quicksand"
	// faceMaterial is Roboto Flex, the Material themes' face, and
	// faceArchivo Archivo SemiCondensed, the Walnut themes' headings'.
	faceMaterial = "Roboto Flex"
	faceArchivo  = "Archivo SemiCondensed"
	// faceInter is Inter Display Bold, which the Glass style of the
	// full-screen lyrics is set in. Its family is its own, not Inter
	// Display: a computer may have all of that one, which a family
	// registered hides, and a user or a theme may set text in it.
	faceInter = "Inter Display Bold"
)

var fontsOnce sync.Once

// fonts are the faces MixMusic registers, in the order it registers them.
// Selawik Light and Semilight both say they weigh 300, and are both of the
// family Selawik in their names: weight 300 of Selawik is the one that
// comes first, so Light does, for the page titles and pivots. Registered
// from a map, in another order each launch, the titles were Semilight in
// about half of them, heavier and wider (#241). Before MyGo 0.8, Windows
// and Linux looked the nav labels' Selawik Semilight up as the family of
// its file, Selawik, and set them in Light; every system keeps it to its
// file now.
var fonts = []struct {
	file   string
	data   []byte
	family string
}{
	{"fonts/selawkl.ttf", selawikLight, face},
	{"fonts/selawk.ttf", selawikRegular, face},
	{"fonts/selawksb.ttf", selawikSemibold, face},
	{"fonts/selawkb.ttf", selawikBold, face},
	{"fonts/selawksl.ttf", selawikSemilight, faceSemilight},
	{"fonts/quicksand-light.ttf", quicksandLight, faceRound},
	{"fonts/quicksand-regular.ttf", quicksandRegular, faceRound},
	{"fonts/quicksand-bold.ttf", quicksandBold, faceRound},
	{"fonts/robotoflex-regular.ttf", robotoFlexRegular, faceMaterial},
	{"fonts/robotoflex-medium.ttf", robotoFlexMedium, faceMaterial},
	{"fonts/robotoflex-bold.ttf", robotoFlexBold, faceMaterial},
	{"fonts/archivo-semicondensed-extrabold.ttf", archivoExtraBold, faceArchivo},
	{"fonts/interdisplay-bold.ttf", interDisplayBold, faceInter},
}

// registerFonts registers the faces once.
func registerFonts() {
	fontsOnce.Do(func() {
		for _, f := range fonts {
			if err := ui.RegisterFont(f.data, f.family); err != nil {
				log.Printf("mixmusic: the font %s: %v", f.file, err)
			}
		}
	})
}

// fontNotices are the licenses of the faces MixMusic includes, which its
// copies must reproduce, as those of its code. Settings › About shows them
// in every frame, and every section does while the user searches the
// settings: the files are read once, and the names, which the language
// may change, on each call.
func fontNotices() []app.Notice {
	texts := fontLicenseTexts()
	var notices []app.Notice
	for _, f := range []struct {
		name func() string
		file string
	}{
		{locales.FontNoticeInterface, "fonts/OFL.txt"},
		{locales.FontNoticeMochi, "fonts/quicksand-OFL.txt"},
		{locales.FontNoticeMaterial, "fonts/robotoflex-OFL.txt"},
		{locales.FontNoticeWalnut, "fonts/archivo-OFL.txt"},
		{locales.FontNoticeGlass, "fonts/interdisplay-OFL.txt"},
	} {
		if text, ok := texts[f.file]; ok {
			notices = append(notices, app.Notice{Name: f.name(), Text: text})
		}
	}
	return notices
}

// fontLicenseTexts are the texts of the license files fontNotices names,
// by file: they are read once.
var fontLicenseTexts = sync.OnceValue(func() map[string]string {
	texts := map[string]string{}
	for _, file := range []string{"fonts/OFL.txt", "fonts/quicksand-OFL.txt", "fonts/robotoflex-OFL.txt", "fonts/archivo-OFL.txt", "fonts/interdisplay-OFL.txt"} {
		if text, err := fontLicenses.ReadFile(file); err == nil {
			texts[file] = string(text)
		}
	}
	return texts
})
