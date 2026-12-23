package main

// Letters no font draws (#673). MixMusic's faces have no Chinese, Japanese
// or Korean letters, and few of other scripts, and on Linux MyGo draws a
// letter that no installed font has as empty space, without a word of it.
// So, on Linux only, the interface notes the scripts of the titles,
// artists, albums and lyric lines it shows, internal/fontcover asks
// fontconfig once for each script, off the interface's thread, and a toast
// tells, once for each kind of letters in a run, what is missing and which
// package of the system holds it. Settings › On the desktop turns it off
// for good. Windows and macOS draw these scripts with fonts of their own.

import (
	"os"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/fontcover"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// missingFontHelp is the Troubleshooting item of letters that show blank on
// Linux, which the toast's How to fix opens: the page, as its items have no
// headings of their own to link to.
const missingFontHelp = "https://fzn0x.github.io/mixmusic/docs/troubleshooting/"

func init() { addSettings(desktopRows, 25, (*shell).missingFontRow) }

// missingFontRow turns the toast of missing fonts on and off, on Linux
// only.
func (s *shell) missingFontRow() {
	if !fontcover.Supported() {
		return
	}
	s.row(locales.MissingFontTitle(), locales.MissingFontDesc(), func() {
		s.toggle(func(st *settings.Settings) *bool { return &st.FontNotice }, locales.MissingFontTitle()).Key("missing-font")
	}, "fonts letters blank tofu missing cjk chinese japanese korean emoji")
}

// seeLetters notes the letters of the texts the interface shows, in the
// main window, while the toast is on. It scans a text once for each frame
// it shows in, and asks fontconfig once for each script, never for each
// row.
func (s *shell) seeLetters(texts ...string) {
	if !s.main || !s.set.FontNotice {
		return
	}
	if s.letters == nil {
		if !fontcover.Supported() {
			return
		}
		s.letters = fontcover.NewWatch(s.lettersAnswered)
	}
	for _, t := range texts {
		s.letters.See(t)
	}
}

// lettersAnswered tells, on the main thread, of the letters fontconfig
// found no font for, as its answer comes off the thread: the toast's
// keeper runs as the window's state changes, and an answer changes none.
func (s *shell) lettersAnswered() { s.update(s.missingFontToast) }

// seeTrack notes the letters of a track's title, artists and album.
func (s *shell) seeTrack(t media.Track) {
	s.seeLetters(t.Title)
	for _, a := range t.Artists {
		s.seeLetters(a.Name)
	}
	if t.Album != nil {
		s.seeLetters(t.Album.Name)
	}
}

// osRelease is what the system says of itself, which names the package of
// a font. Tests replace it.
var osRelease = func() string {
	for _, file := range []string{"/etc/os-release", "/usr/lib/os-release"} {
		if b, err := os.ReadFile(file); err == nil {
			return string(b)
		}
	}
	return ""
}

// missingFontToast tells of the kinds of letters found to have no font
// since the frame before, each once for the run.
func (s *shell) missingFontToast() {
	// What plays shows in the player bar, whatever page the window is on.
	if cur, ok := s.st.Current(); ok {
		s.seeTrack(cur.Track)
	}
	if s.letters == nil || !s.main {
		return
	}
	groups := s.letters.Take()
	if len(groups) == 0 {
		return
	}
	distro := fontcover.DistroOf(osRelease())
	for _, g := range groups {
		s.tellKeyed(ui.Toast{
			ID:       "missing-font-" + count(int(g)),
			Title:    missingFontMessage(g, distro),
			Timeout:  20 * time.Second,
			Action:   locales.MissingFontHow(),
			OnAction: func() { s.openExternal(missingFontHelp) },
		})
	}
}

// missingFontMessage says what to install for the group's letters: the
// package of the distribution where it is known, else the kind of font.
func missingFontMessage(g fontcover.Group, d fontcover.Distro) string {
	font := missingFontKind(g)
	if pkg := fontcover.Package(d, g); pkg != "" {
		return locales.MissingFontPackage(font, pkg)
	}
	return locales.MissingFontNotice(font)
}

// missingFontKind is the kind of font the group's letters need, as "a Thai
// font".
func missingFontKind(g fontcover.Group) string {
	switch g {
	case fontcover.CJK:
		return locales.MissingFontCjk()
	case fontcover.ThaiGroup:
		return locales.MissingFontThai()
	case fontcover.DevanagariGroup:
		return locales.MissingFontDevanagari()
	case fontcover.BengaliGroup:
		return locales.MissingFontBengali()
	case fontcover.HebrewGroup:
		return locales.MissingFontHebrew()
	case fontcover.ArabicGroup:
		return locales.MissingFontArabic()
	case fontcover.EthiopicGroup:
		return locales.MissingFontEthiopic()
	}
	return locales.MissingFontEmoji()
}
