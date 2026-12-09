//go:build linux && !android && (amd64 || arm64)

package fontcover

import (
	"sync"

	"github.com/ebitengine/purego"
)

const supported = true

// fontconfig's values: FcResultMatch, FcMatchPattern and FcLangEqual.
const (
	fcResultMatch  = 0
	fcMatchPattern = 0
	fcLangEqual    = 0
)

// langs are the languages fontconfig tells fonts' coverage by, a font of
// any of which draws the script. Han has Chinese's, Japanese's and
// Korean's, as a font of one of them has the ideographs of the others as
// far as people write them; fontconfig's orthographies of ja and ko hold
// the kana and the hangul.
var langs = map[Script][]string{
	Han:        {"zh-cn", "zh-tw", "ja", "ko"},
	Kana:       {"ja"},
	Hangul:     {"ko"},
	Thai:       {"th"},
	Devanagari: {"hi"},
	Bengali:    {"bn"},
	Hebrew:     {"he"},
	Arabic:     {"ar"},
	Ethiopic:   {"am"},
}

// emojiChar is the emoji fontconfig is asked for, a grinning face, which
// every emoji font has.
const emojiChar = 0x1F600

var (
	fcOnce sync.Once
	fcOK   bool

	fcPatternCreate     func() uintptr
	fcPatternDestroy    func(p uintptr)
	fcPatternAddString  func(p uintptr, object, s string) int32
	fcPatternAddCharSet func(p uintptr, object string, cs uintptr) int32
	fcPatternGetLangSet func(p uintptr, object string, n int32, out *uintptr) int32
	fcPatternGetCharSet func(p uintptr, object string, n int32, out *uintptr) int32
	fcLangSetHasLang    func(ls uintptr, lang string) int32
	fcCharSetCreate     func() uintptr
	fcCharSetDestroy    func(cs uintptr)
	fcCharSetAddChar    func(cs uintptr, ucs4 uint32) int32
	fcCharSetHasChar    func(cs uintptr, ucs4 uint32) int32
	fcConfigSubstitute  func(config, p uintptr, kind int32) int32
	fcDefaultSubstitute func(p uintptr)
	fcFontMatch         func(config, p uintptr, result *int32) uintptr
)

// load loads libfontconfig, as MyGo's text engine does, and what the
// questions need of it: false where it is not there.
func load() bool {
	fcOnce.Do(func() {
		lib, err := purego.Dlopen("libfontconfig.so.1", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			return
		}
		ok := true
		bind := func(fn any, name string) {
			defer func() {
				if recover() != nil {
					ok = false
				}
			}()
			purego.RegisterLibFunc(fn, lib, name)
		}
		bind(&fcPatternCreate, "FcPatternCreate")
		bind(&fcPatternDestroy, "FcPatternDestroy")
		bind(&fcPatternAddString, "FcPatternAddString")
		bind(&fcPatternAddCharSet, "FcPatternAddCharSet")
		bind(&fcPatternGetLangSet, "FcPatternGetLangSet")
		bind(&fcPatternGetCharSet, "FcPatternGetCharSet")
		bind(&fcLangSetHasLang, "FcLangSetHasLang")
		bind(&fcCharSetCreate, "FcCharSetCreate")
		bind(&fcCharSetDestroy, "FcCharSetDestroy")
		bind(&fcCharSetAddChar, "FcCharSetAddChar")
		bind(&fcCharSetHasChar, "FcCharSetHasChar")
		bind(&fcConfigSubstitute, "FcConfigSubstitute")
		bind(&fcDefaultSubstitute, "FcDefaultSubstitute")
		bind(&fcFontMatch, "FcFontMatch")
		fcOK = ok
	})
	return fcOK
}

// fcMu keeps the questions one at a time: the first of them has fontconfig
// read the fonts, and the rest are quick.
var fcMu sync.Mutex

// systemCovers asks fontconfig whether a font draws the script, as
// `fc-list :lang=ja` does for Japanese, or as it has the character for
// emoji: the font it would pick for the language, and whether that one
// lists the language. known is false where fontconfig isn't there.
func systemCovers(s Script) (covered, known bool) {
	if !load() {
		return true, false
	}
	fcMu.Lock()
	defer fcMu.Unlock()
	if s == Emoji {
		return hasChar(emojiChar), true
	}
	for _, lang := range langs[s] {
		if hasLang(lang) {
			return true, true
		}
	}
	return false, len(langs[s]) > 0
}

// match is the font fontconfig picks for the pattern p, which is destroyed:
// 0 for none. The caller destroys the font.
func match(p uintptr) uintptr {
	fcConfigSubstitute(0, p, fcMatchPattern)
	fcDefaultSubstitute(p)
	var result int32
	m := fcFontMatch(0, p, &result)
	fcPatternDestroy(p)
	return m
}

// hasLang tells whether the font fontconfig picks for the language lists
// it, as MyGo's text engine tells of the fonts of Han.
func hasLang(lang string) bool {
	p := fcPatternCreate()
	fcPatternAddString(p, "lang", lang)
	m := match(p)
	if m == 0 {
		return false
	}
	defer fcPatternDestroy(m)
	var set uintptr
	return fcPatternGetLangSet(m, "lang", 0, &set) == fcResultMatch && fcLangSetHasLang(set, lang) == fcLangEqual
}

// hasChar tells whether the font fontconfig picks for the character has it.
func hasChar(r uint32) bool {
	cs := fcCharSetCreate()
	defer fcCharSetDestroy(cs)
	fcCharSetAddChar(cs, r)
	p := fcPatternCreate()
	fcPatternAddCharSet(p, "charset", cs)
	m := match(p)
	if m == 0 {
		return false
	}
	defer fcPatternDestroy(m)
	var got uintptr
	return fcPatternGetCharSet(m, "charset", 0, &got) == fcResultMatch && fcCharSetHasChar(got, r) != 0
}
