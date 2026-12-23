package main

// The typeface (#602): Settings › Appearance › Colour and type sets the
// text, and the titles apart, in a face of the user's choice, in place of
// the theme's: one MixMusic carries, one the computer has, or a font file
// of theirs, which MixMusic copies into the data folder and registers as
// it starts (app.FontFile). Only the family changes: each layout keeps its
// weights, and the letters a face lacks, as Chinese ones, come from the
// system's font, as they do for MixMusic's own faces.

import (
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// ownFaces are the faces MixMusic carries, as the typeface's menus offer
// them first.
var ownFaces = []string{face, faceRound, faceMaterial, faceArchivo}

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
	if slices.Contains(ownFaces, f.Family) || f.Family == faceSemilight {
		return nil
	}
	return ui.RegisterFont(f.Data, f.Family)
}

// chosenFace is the family of the typeface name the settings give, as the
// text takes it: "" for the theme's, or for a family neither MixMusic nor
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

// faceSelect is a menu of faces, under label, for the setting name: the
// theme's, MixMusic's own, the computer's and those of the files the user
// added, then a font file, which it asks for.
func (s *shell) faceSelect(key, label string, name *string) {
	k := &s.lk
	theme, file := locales.AppearanceTypefaceTheme(), locales.AppearanceTypefaceFile()
	labels := faceChoices(theme, file, *name)
	chosen := theme
	if *name != "" {
		chosen = *name
	}
	ui.Column().Style(style.Gap(4)).Children(func() {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
		// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.selectOf(&chosen, labels).Style(style.Width(220)).Label(label).Changed() {
			switch chosen {
			case file:
				s.chooseFontFile(name)
			case theme:
				*name = ""
				s.save()
			default:
				*name = chosen
				s.save()
			}
		}
	})
}

// faceChoices are the labels of a menu of faces: theme for the theme's,
// MixMusic's own faces, the families the computer has and those of the
// files the user added, by name, with current among them, and file.
func faceChoices(theme, file, current string) []string {
	out := []string{theme}
	out = append(out, ownFaces...)
	for _, f := range ui.FontFamilies() {
		if f.Name != faceSemilight && !slices.Contains(out, f.Name) {
			out = append(out, f.Name)
		}
	}
	if current != "" && !slices.Contains(out, current) {
		out = append(out, current)
	}
	return append(out, file)
}

// chooseFontFile asks for a font file, beside the main thread, copies it
// into the data folder, registers it, and sets name, the text's or the
// titles' setting, to its family. Why it can't is a toast.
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
				s.notes = append(s.notes, player.Notice{Message: locales.AppearanceTypefaceFileFailed(errorText(err)), Error: true})
				return
			}
			*name = f.Family
			s.save()
		})
	}()
}
