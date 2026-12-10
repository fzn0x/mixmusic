// Package fontcover finds letters the computer's fonts can't draw, on
// Linux (#673). MixMusic carries no font for Chinese, Japanese and Korean
// letters, nor for most other scripts, and on Linux MyGo draws a letter
// that no installed font has as empty space, and says nothing: MyGo gives
// an app no word of it either. So the app asks fontconfig itself, as
// fc-list does, once for each script it sees, and keeps the answer.
package fontcover

import (
	"strings"
	"sync"
)

// Script is a kind of letter whose font a computer may lack: its letters
// are the ones of a range of the Unicode, which fontconfig covers by a
// language, or, for emoji, by a character.
type Script uint8

// The scripts MixMusic asks about. Han, Kana and Hangul are the three
// ways Chinese, Japanese and Korean are written: a font that has one of
// them may lack another.
const (
	NoScript Script = iota
	Han
	Kana
	Hangul
	Thai
	Devanagari
	Bengali
	Hebrew
	Arabic
	Ethiopic
	Emoji
	scripts
)

// Group is what a person installs a font for: Han, Kana and Hangul are
// one, the font of Chinese, Japanese and Korean.
type Group uint8

// The groups, in the order the settings name them.
const (
	NoGroup Group = iota
	CJK
	ThaiGroup
	DevanagariGroup
	BengaliGroup
	HebrewGroup
	ArabicGroup
	EthiopicGroup
	EmojiGroup
	groups
)

// Group is the group the script's font belongs to.
func (s Script) Group() Group {
	switch s {
	case Han, Kana, Hangul:
		return CJK
	case Thai:
		return ThaiGroup
	case Devanagari:
		return DevanagariGroup
	case Bengali:
		return BengaliGroup
	case Hebrew:
		return HebrewGroup
	case Arabic:
		return ArabicGroup
	case Ethiopic:
		return EthiopicGroup
	case Emoji:
		return EmojiGroup
	}
	return NoGroup
}

// Of is the script of a letter, NoScript for a letter of one MixMusic's
// faces draw, as Latin, Greek and Cyrillic, or for none.
func Of(r rune) Script {
	if r < 0x0590 {
		return NoScript
	}
	switch {
	case r >= 0x0590 && r <= 0x05FF, r >= 0xFB1D && r <= 0xFB4F:
		return Hebrew
	case r >= 0x0600 && r <= 0x06FF, r >= 0x0750 && r <= 0x077F, r >= 0x08A0 && r <= 0x08FF,
		r >= 0xFB50 && r <= 0xFDFF, r >= 0xFE70 && r <= 0xFEFF:
		return Arabic
	case r >= 0x0900 && r <= 0x097F:
		return Devanagari
	case r >= 0x0980 && r <= 0x09FF:
		return Bengali
	case r >= 0x0E01 && r <= 0x0E5B:
		return Thai
	case r >= 0x1200 && r <= 0x139F, r >= 0x2D80 && r <= 0x2DDF:
		return Ethiopic
	case r >= 0x1100 && r <= 0x11FF, r >= 0x3130 && r <= 0x318F, r >= 0xA960 && r <= 0xA97F,
		r >= 0xAC00 && r <= 0xD7FF:
		return Hangul
	case r >= 0x3040 && r <= 0x30FF, r >= 0x31F0 && r <= 0x31FF, r >= 0xFF66 && r <= 0xFF9F:
		return Kana
	case r >= 0x3400 && r <= 0x4DBF, r >= 0x4E00 && r <= 0x9FFF, r >= 0xF900 && r <= 0xFAFF,
		r >= 0x20000 && r <= 0x2FA1F:
		return Han
	case r >= 0x1F300 && r <= 0x1FAFF, r >= 0x1F1E6 && r <= 0x1F1FF:
		return Emoji
	}
	return NoScript
}

// mask is a set of scripts.
type mask uint16

func (m mask) has(s Script) bool { return m&(1<<s) != 0 }

// Find is the scripts of the letters of text, in the order of Script, each
// once. Text of Latin letters alone, the most, costs one pass over its
// bytes.
func Find(text string) []Script {
	var seen mask
	for _, r := range text {
		if r >= 0x0590 {
			if s := Of(r); s != NoScript {
				seen |= 1 << s
			}
		}
	}
	if seen == 0 {
		return nil
	}
	var out []Script
	for s := Han; s < scripts; s++ {
		if seen.has(s) {
			out = append(out, s)
		}
	}
	return out
}

// Distro is a family of Linux distributions, which name their font
// packages alike.
type Distro uint8

// The distributions whose packages are known.
const (
	OtherDistro Distro = iota
	Debian             // and Ubuntu, Mint, Pop!_OS and what derives from them
	Fedora             // and what derives from it
	Arch               // and Manjaro, EndeavourOS and what derives from it
	OpenSUSE           // Tumbleweed, Leap and SUSE Linux Enterprise
)

// DistroOf is the distribution an /etc/os-release names, by its ID and
// ID_LIKE.
func DistroOf(osRelease string) Distro {
	var ids []string
	for _, line := range strings.Split(osRelease, "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok || (key != "ID" && key != "ID_LIKE") {
			continue
		}
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		ids = append(ids, strings.Fields(strings.ToLower(value))...)
	}
	for _, id := range ids {
		switch id {
		case "debian", "ubuntu":
			return Debian
		case "fedora":
			return Fedora
		case "arch":
			return Arch
		case "opensuse", "opensuse-leap", "opensuse-tumbleweed", "suse", "sles":
			return OpenSUSE
		}
	}
	return OtherDistro
}

// packages are the packages that carry each group's font, by distribution,
// each of its distribution's own package search (docs/architecture/fonts.md
// lists the pages): Debian's and Ubuntu's fonts-noto-core and Arch's
// noto-fonts hold the Noto Sans of every script of the groups but CJK and
// emoji, which have a package of their own, and Fedora and openSUSE have
// a package for each script.
var packages = map[Distro][groups]string{
	Debian: {CJK: "fonts-noto-cjk", ThaiGroup: "fonts-noto-core", DevanagariGroup: "fonts-noto-core",
		BengaliGroup: "fonts-noto-core", HebrewGroup: "fonts-noto-core", ArabicGroup: "fonts-noto-core",
		EthiopicGroup: "fonts-noto-core", EmojiGroup: "fonts-noto-color-emoji"},
	Fedora: {CJK: "google-noto-sans-cjk-vf-fonts", ThaiGroup: "google-noto-sans-thai-vf-fonts",
		DevanagariGroup: "google-noto-sans-devanagari-vf-fonts", BengaliGroup: "google-noto-sans-bengali-vf-fonts",
		HebrewGroup: "google-noto-sans-hebrew-vf-fonts", ArabicGroup: "google-noto-sans-arabic-vf-fonts",
		EthiopicGroup: "google-noto-sans-ethiopic-vf-fonts", EmojiGroup: "google-noto-color-emoji-fonts"},
	Arch: {CJK: "noto-fonts-cjk", ThaiGroup: "noto-fonts", DevanagariGroup: "noto-fonts",
		BengaliGroup: "noto-fonts", HebrewGroup: "noto-fonts", ArabicGroup: "noto-fonts",
		EthiopicGroup: "noto-fonts", EmojiGroup: "noto-fonts-emoji"},
	OpenSUSE: {CJK: "google-noto-sans-cjk-fonts", ThaiGroup: "google-noto-sans-thai-fonts",
		DevanagariGroup: "google-noto-sans-devanagari-fonts", BengaliGroup: "google-noto-sans-bengali-fonts",
		HebrewGroup: "google-noto-sans-hebrew-fonts", ArabicGroup: "google-noto-sans-arabic-fonts",
		EthiopicGroup: "google-noto-sans-ethiopic-fonts", EmojiGroup: "google-noto-coloremoji-fonts"},
}

// Package is the package that carries the font of the group on the
// distribution, or "" where it isn't known.
func Package(d Distro, g Group) string {
	p, ok := packages[d]
	if !ok || g >= groups {
		return ""
	}
	return p[g]
}

// Watch learns which scripts the computer has no font for, as the
// interface shows letters of them: See is told what is shown, asks
// fontconfig once for each script, off the calling thread, and keeps the
// answer; Take hands over, once each, the groups found to have no font.
type Watch struct {
	// covers tells whether a font has the script, and whether the
	// computer can tell at all; Linux's fontconfig, in tests another.
	covers func(Script) (covered, known bool)
	// wake runs, off the calling thread, as an answer came, so that the
	// interface looks again.
	wake func()

	mu      sync.Mutex
	asked   mask   // scripts asked about, or being asked
	told    uint16 // groups Take handed over
	missing []Group
}

// NewWatch is a Watch asking fontconfig, or nothing where the computer
// isn't a Linux one. wake may be nil.
func NewWatch(wake func()) *Watch { return NewWatchOf(systemCovers, wake) }

// NewWatchOf is a Watch that asks covers, which tells whether a font has
// the script, and whether it can tell at all: tests give their own.
func NewWatchOf(covers func(Script) (covered, known bool), wake func()) *Watch {
	return &Watch{covers: covers, wake: wake}
}

// Supported tells whether the computer can be asked: only Linux's can.
func Supported() bool { return supported }

// See notes the scripts of the text shown. It costs a scan of the text
// until each of its scripts has been seen once.
func (w *Watch) See(text string) {
	if w == nil || w.covers == nil {
		return
	}
	for _, s := range Find(text) {
		w.mu.Lock()
		fresh := !w.asked.has(s)
		w.asked |= 1 << s
		w.mu.Unlock()
		if fresh {
			go w.ask(s)
		}
	}
}

// ask asks whether a font has the script, and notes the group when none
// does, which Take then hands over.
func (w *Watch) ask(s Script) {
	covered, known := w.covers(s)
	if covered || !known {
		return
	}
	g := s.Group()
	w.mu.Lock()
	for _, m := range w.missing {
		if m == g {
			w.mu.Unlock()
			return
		}
	}
	w.missing = append(w.missing, g)
	w.mu.Unlock()
	if w.wake != nil {
		w.wake()
	}
}

// Take returns the groups found to have no font that it has not returned,
// each group once for the run.
func (w *Watch) Take() []Group {
	if w == nil {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	var out []Group
	for _, g := range w.missing {
		if w.told&(1<<g) == 0 {
			w.told |= 1 << g
			out = append(out, g)
		}
	}
	w.missing = w.missing[:0]
	return out
}
