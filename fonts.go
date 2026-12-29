package main

import (
	"log"
	"sync"

	"github.com/egoist/mygo/ui"

	fontfiles "github.com/fzn0x/mixmusic/fonts"
	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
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
	{"selawkl.ttf", fontfiles.SelawikLight, face},
	{"selawk.ttf", fontfiles.SelawikRegular, face},
	{"selawksb.ttf", fontfiles.SelawikSemibold, face},
	{"selawkb.ttf", fontfiles.SelawikBold, face},
	{"selawksl.ttf", fontfiles.SelawikSemilight, faceSemilight},
	{"quicksand-light.ttf", fontfiles.QuicksandLight, faceRound},
	{"quicksand-regular.ttf", fontfiles.QuicksandRegular, faceRound},
	{"quicksand-bold.ttf", fontfiles.QuicksandBold, faceRound},
	{"robotoflex-regular.ttf", fontfiles.RobotoFlexRegular, faceMaterial},
	{"robotoflex-medium.ttf", fontfiles.RobotoFlexMedium, faceMaterial},
	{"robotoflex-bold.ttf", fontfiles.RobotoFlexBold, faceMaterial},
	{"archivo-semicondensed-extrabold.ttf", fontfiles.ArchivoExtraBold, faceArchivo},
	{"interdisplay-bold.ttf", fontfiles.InterDisplayBold, faceInter},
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
		{locales.FontNoticeInterface, "OFL.txt"},
		{locales.FontNoticeMochi, "quicksand-OFL.txt"},
		{locales.FontNoticeMaterial, "robotoflex-OFL.txt"},
		{locales.FontNoticeWalnut, "archivo-OFL.txt"},
		{locales.FontNoticeGlass, "interdisplay-OFL.txt"},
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
	for _, file := range []string{"OFL.txt", "quicksand-OFL.txt", "robotoflex-OFL.txt", "archivo-OFL.txt", "interdisplay-OFL.txt"} {
		if text, err := fontfiles.Licenses.ReadFile(file); err == nil {
			texts[file] = string(text)
		}
	}
	return texts
})
