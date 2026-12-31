package main

// The typeface (#602): Settings › Appearance › Colour and type sets the
// text, and the titles apart, in a face of the user's choice, in place of
// the theme's: one MixMusic carries, one the computer has, or a font file
// of theirs, which MixMusic copies into the data folder and registers as
// it starts (app.FontFile). Only the family changes: each layout keeps its
// weights, and the letters a face lacks, as Chinese ones, come from the
// system's font, as they do for MixMusic's own faces.

import (
	"cmp"
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// ownFaces are the faces MixMusic carries, as the typeface's menus offer
// them first.
var ownFaces = []string{face, faceRound, faceMaterial, faceArchivo}

// lyricFaces are those the menu of the lyrics' face offers first: the Glass
// style's too, which is cut for lines as large.
var lyricFaces = append(slices.Clone(ownFaces), faceInter)

// ownCuts are the single weights MixMusic carries under families of their
// own, each for one use, which the menus of the text's face leave out.
var ownCuts = []string{faceSemilight, faceInter}

// userFontsOnce registers the font files of the data folder once.
var userFontsOnce sync.Once

// registerUserFonts registers the font files the user added, after
// MixMusic's own faces (registerFonts), whose families they leave alone.
func (s *shell) registerUserFonts() {
	userFontsOnce.Do(func() {
		for _, f := range s.svc.System.FontFiles() {
			registerUserFont(f)
		}
	})
}

// registerUserFont registers a font file the user added under its family,
// unless MixMusic carries a face of that family.
func registerUserFont(f app.FontFile) error {
	if slices.Contains(ownFaces, f.Family) || slices.Contains(ownCuts, f.Family) {
		return nil
	}
	return ui.RegisterFont(f.Data, f.Family)
}

// lyricsFace is the family the lyrics are set in, but for the full-screen
// ones (lyricStyle): the text's, or the one the user chose for lyrics (#1484).
func (k *look) lyricsFace() string {
	if k.lyrics != "" {
		return k.lyrics
	}
	return k.body
}

// lyricStyle is the style of the full-screen lyrics with the id, in the face
// the user chose for lyrics, if any: the weight, the size and the rest stay the
// style's.
func (k *look) lyricStyle(id settings.LyricStyle) lyricStyle {
	st := k.lyricStyleOf(id)
	if k.lyrics != "" {
		st.family = k.lyrics
	}
	return st
}

// chosenFace is the family of the typeface name the settings give, as the
// text takes it: "" for the default, or for a family neither MixMusic nor
// the computer has, as one of another computer's settings.
func chosenFace(name string) string {
	if name == "" {
		return ""
	}
	if strings.EqualFold(name, face) {
		return face
	}
	for _, f := range ui.FontFamilies() {
		if strings.EqualFold(f.Name, name) {
			return f.Name
		}
	}
	return ""
}

func init() { addSettings(colorTypeRows, 45, (*shell).typefaceRow) }

// typefaceRow chooses the face of the text and that of the titles.
func (s *shell) typefaceRow() {
	s.row(locales.AppearanceTypeface(), deviceWords(locales.AppearanceTypefaceDescription, locales.AppearanceTypefaceDescriptionDevice), func() {
		ui.Row().Style(style.Gap(12), style.Wrap(true)).Children(func() {
			s.faceSelect("text-face", locales.AppearanceTypefaceText(), &s.set.TextFont)
			s.faceSelect("title-face", locales.AppearanceTypefaceTitles(), &s.set.TitleFont)
		})
	}, "font", "typeface")
}

// defaultFace is the first choice of the typeface's menus, which leaves
// the setting empty: the theme's face, or MixMusic's own on a phone, a
// tablet or a TV, where the themes have none of theirs (themeFaces).
func defaultFace() string {
	if onPhone {
		return face
	}
	return locales.AppearanceTypefaceTheme()
}

// faceSelect is a menu of faces, under label, for the setting name of the
// text's or the titles': the default (defaultFace) first (faceMenu).
func (s *shell) faceSelect(key, label string, name *string) {
	k := &s.lk
	ui.Column().Style(style.Gap(4)).Children(func() {
		ui.Text(label).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
		s.faceMenu(label, defaultFace(), ownFaces, name)
	})
}

// faceMenu is a menu of faces that label names, for the setting name: first,
// which leaves it empty, own, MixMusic's own faces, the computer's and those
// of the files the user added, then a font file, which it asks for.
func (s *shell) faceMenu(label, first string, own []string, name *string) ui.Element {
	file := locales.AppearanceTypefaceFile()
	picked := ui.NewSignal(cmp.Or(*name, first))
	return s.selectOf(picked, faceChoices(first, file, *name, own)).Style(s.lk.wideField(220)).Label(label).OnChange(func() {
		chosen := picked.Peek()
		switch chosen {
		case file:
			// The menu shows the face set until a file gives another.
			picked.Set(cmp.Or(*name, first))
			s.chooseFontFile(name)
		case first:
			*name = ""
			s.save()
		default:
			*name = chosen
			s.save()
		}
	})
}

// faceChoices are the labels of a menu of faces: first for the default, own,
// MixMusic's own faces, the families the computer has and those of the files
// the user added, by name, each once, with current among them, and file.
func faceChoices(first, file, current string, own []string) []string {
	out := []string{first}
	for _, f := range own {
		if f != first {
			out = append(out, f)
		}
	}
	for _, f := range ui.FontFamilies() {
		if !slices.Contains(ownCuts, f.Name) && !slices.Contains(out, f.Name) {
			out = append(out, f.Name)
		}
	}
	if current != "" && !slices.Contains(out, current) {
		out = append(out, current)
	}
	return append(out, file)
}

// chooseFontFile asks for a font file, beside the main thread, copies it
// into the data folder, registers it, and sets name, the text's, the titles'
// or the lyrics' setting, to its family. Why it can't is a toast.
func (s *shell) chooseFontFile(name *string) {
	win := s.win
	go func() {
		paths, err := openFileDialog(mygo.OpenDialogOptions{Parent: win, Title: locales.AppearanceTypefaceFileTitle(),
			Filters: []mygo.FileFilter{{Name: locales.AppearanceTypefaceFileFilter(), Extensions: []string{"ttf", "otf", "ttc", "otc"}}}})
		if err == nil && len(paths) == 0 {
			return
		}
		var f app.FontFile
		if err == nil {
			f, err = s.svc.System.AddFont(paths[0])
		}
		if err == nil {
			err = registerUserFont(f)
		}
		s.update(func() {
			if err != nil {
				s.tell(player.Notice{Message: locales.AppearanceTypefaceFileFailed(errorText(err)), Error: true})
				return
			}
			*name = f.Family
			s.save()
		})
	}()
}
