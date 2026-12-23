package main

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/colorfile"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// The colours from a file, in Settings › Appearance › Colour and type.

// colorSources are the choices of Colours from a file.
func colorSources() []struct {
	source settings.ColorSource
	label  string
} {
	return []struct {
		source settings.ColorSource
		label  string
	}{
		{settings.ColorsTheme, locales.ColorFileSourceOff()},
		{settings.ColorsPywal, "pywal"},
		{settings.ColorsMatugen, "matugen"},
		{settings.ColorsFile, locales.ColorFileSourceFile()},
	}
}

// colorFileHelp is where docs/themes.md tells how to set up a colour file.
const colorFileHelp = "https://fzn0x.github.io/mixmusic/docs/themes/#colours-from-a-file"

func init() { addSettings(colorTypeRows, 10, (*shell).colorFileSettings) }

// colorFileSettings chooses where the colours come from, and tells what
// MixMusic read of the file. Phones have no such rows, as they follow no
// colour file (colorsFromFile).
func (s *shell) colorFileSettings() {
	if onPhone {
		return
	}
	sources := colorSources()
	labels := make([]string, len(sources))
	chosen := labels[0]
	for i, cs := range sources {
		labels[i] = cs.label
		if cs.source == s.set.ColorSource {
			chosen = cs.label
		}
	}
	s.row(locales.ColorFileSourceTitle(), locales.ColorFileSourceDescription(), func() {
		// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.selectOf(&chosen, labels).Style(style.Width(200)).Label(locales.ColorFileSourceTitle()).Changed() {
			if i := slices.Index(labels, chosen); i >= 0 && sources[i].source != s.set.ColorSource {
				s.set.ColorSource = sources[i].source
				s.save()
			}
		}
	}, "wallpaper", "a file of your own")
	source := s.set.ColorSource
	if source == settings.ColorsTheme {
		return
	}
	note, bad := colorFileNote(s.colorFile, s.set, time.Now())
	// The search finds the file's row by what it shows: the file, what
	// MixMusic read of it, and its links and button.
	shown := ""
	if s.colorFile.Source == source {
		shown = s.colorFile.Path
	}
	words := []string{string(source), shown, "how to set it up"}
	switch source {
	case settings.ColorsMatugen:
		words = append(words, "copy the template")
	case settings.ColorsFile:
		words = append(words, s.set.ColorFile, "choose")
	}
	if !s.findable(locales.ColorFileTitle(), note, words...) {
		return
	}
	s.show(func() { s.colorFileRow(source, shown, note, bad) })
}

// colorFileRow shows the colour file of source, shown where it is, note
// what MixMusic read of it, which bad tells is a problem.
func (s *shell) colorFileRow(source settings.ColorSource, shown, note string, bad bool) {
	k := &s.lk
	s.settingRow(func(text ui.Element) {
		text.Children(func() {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.ColorFileTitle()).Style(style.FontSize(k.bodySize()))
			if shown != "" {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(shown).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			}
			ink := k.muted
			if bad {
				ink = k.danger
			}
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(note).Style(style.FontSize(k.smallSize()), style.TextColor(ink))
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			ui.Row().Style(style.Gap(16)).Padding(4, 0, 0).Children(func() {
				if s.link("color-file-help", locales.ColorFileHelpLink()) {
					s.openExternal(colorFileHelp)
				}
				if source == settings.ColorsMatugen && s.link("copy-template", locales.ColorFileCopyTemplate()) {
					copyText(colorfile.MatugenTemplate)
					s.notes = append(s.notes, notice(locales.ColorFileTemplateCopied()))
				}
			})
		})
	}, func() {
		if source != settings.ColorsFile {
			return
		}
		in, _ := s.settingInput("color-file", s.set.ColorFile, func(path string) {
			s.set.ColorFile = settings.CleanPath(path)
			s.save()
		})
		// As narrow as a phone, the path gives up width to Choose beside
		// it, which would run past the row's end (#1104).
		in.Placeholder(k.sentence(locales.ColorFilePathPlaceholder())).Width(260).MinWidth(120).Label(locales.ColorFileTitle())
		s.button("choose-color-file", locales.ColorFileChoose(), false).Label(locales.ColorFileChooseTitle()).OnClick(func() {
			s.chooseColorFile()
		})
	})
}

// colorsFromFile tells whether the colours come from a colour file: never
// on a phone, which follows none (#1105). pywal and matugen run on
// computers, and write nowhere a phone's MixMusic reads; a path typed there
// reaches no other app's files, and a file chosen comes as a copy, which
// never changes to follow. A phone wears the theme's colours, though its
// settings name a file, as they could before.
func (s *shell) colorsFromFile() bool { return s.set.ColorSource != settings.ColorsTheme && !onPhone }

// colorFileNote tells what MixMusic read of the colour file the settings
// name, as of now, and whether that's a problem.
func colorFileNote(st app.ColorFileStatus, set settings.Settings, now time.Time) (string, bool) {
	source := set.ColorSource
	switch {
	case source == settings.ColorsFile && set.ColorFile == "":
		return locales.ColorFileNoPath(), false
	case st.Source != source || st.Path == "" && st.Err == "":
		return locales.ColorFileReading(), false
	case st.Missing && source == settings.ColorsPywal:
		return locales.ColorFileMissingPywal(), true
	case st.Missing && source == settings.ColorsMatugen:
		return locales.ColorFileMissingMatugen(), true
	case st.Missing:
		return locales.ColorFileMissing(), true
	case st.Err != "" && !st.Colors.Empty():
		return locales.ColorFileUnreadKept(strings.TrimSuffix(colorFileFault(st), "."), clockOf(st.ReadAt, now)), true
	case st.Err != "":
		return locales.ColorFileUnread(strings.TrimSuffix(colorFileFault(st), ".")), true
	}
	return locales.ColorFileRead(clockOf(st.ReadAt, now)), false
}

// clockOf is the time of t, with its day unless it is now's, in the
// language's way.
func clockOf(t, now time.Time) string {
	if y, m, d := t.Date(); y == now.Year() && m == now.Month() && d == now.Day() {
		return dateIn(t, "jm")
	}
	return dateIn(t, "MMMdjm")
}

// openFileDialog asks the user for files, as MyGo's dialog does; tests
// replace it.
var openFileDialog = func(opts mygo.OpenDialogOptions) ([]string, error) { return mygo.Dialog.Open(opts) }

// chooseColorFile asks the user for a colour file, beside the main thread,
// and reads the one they choose.
func (s *shell) chooseColorFile() {
	win := s.win
	go func() {
		paths, err := openFileDialog(mygo.OpenDialogOptions{Parent: win, Title: locales.ColorFileChooseTitle(), ShowHiddenFiles: true,
			Filters: []mygo.FileFilter{{Name: locales.ColorFileFilterColours(), Extensions: []string{"json"}}, {Name: locales.ColorFileFilterAll(), Extensions: []string{"*"}}}})
		s.update(func() {
			switch {
			case err != nil:
				s.notes = append(s.notes, noticeOf(err))
			case len(paths) > 0 && paths[0] != s.set.ColorFile:
				s.set.ColorFile = paths[0]
				s.save()
			}
		})
	}()
}
