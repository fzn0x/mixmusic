package main

import (
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// The look worn, saved as a theme (#1636): what the settings, a colour file
// and the cover playing make of a theme is written as a theme of its own,
// which is worn in their place.

func init() { addSettings(colorTypeRows, 80, (*shell).saveLookRow) }

// saveLookRow opens the dialog that saves the look worn as a theme.
func (s *shell) saveLookRow() {
	title := locales.AppearanceSaveLook()
	s.row(title, locales.AppearanceSaveLookDescription(), func() {
		s.button("save-look", locales.LibrarySave(), false).Label(title).OnClick(func() { s.savingLook.Set(true) })
	}, "theme", "export")
}

// saveLookDialog asks for the name of the theme to save the look as, and
// whether it's a dark one or a light one, as the look is at first.
func (s *shell) saveLookDialog() {
	dialogOf(s.savingLook, func(_ bool, open *ui.Signal[bool]) {
		k := &s.lk
		at := 0
		if !k.dark {
			at = 1
		}
		name, scheme := ui.NewSignal(""), ui.NewSignal(at)
		save := func() {
			if n := strings.TrimSpace(name.Peek()); n != "" && !s.themeNamed(n) {
				s.closeDialog(open)
				s.saveLook(n, scheme.Peek() == 1)
			}
		}
		s.dialog(open, dialogOptions{key: "save-look", title: locales.AppearanceSaveLook(), width: 520}, func() {
			ui.Text(locales.AppearanceSaveLookAbout()).Style(style.FontSize(k.bodySize()))
			if s.set.FollowSystem && !s.oneMode {
				ui.Text(locales.AppearanceSaveLookMode()).Style(style.FontSize(k.bodySize()))
			}
			s.keyboard(ui.TextInput(name), fieldName).MaxLength(addons.MaxName).OnSubmit(save).Key("save-look-name").AutoFocus().
				Placeholder(k.sentence(locales.RailName())).Label(locales.RailName()).Style(fieldWidth(360))
			ui.Show(func() bool { return s.themeNamed(strings.TrimSpace(name.Get())) }, func() {
				s.alertText(locales.AppearanceSaveLookTaken()).Style(style.FontSize(k.smallSize()), style.TextColor(k.danger))
			})
			s.segmented("save-look-scheme", locales.AppearanceSaveLookScheme(), scheme, nil, locales.AppearanceSaveLookDark(), locales.AppearanceSaveLookLight())
		}, func() {
			s.dialogButton("save-look-cancel", locales.ShortcutsCancel(), false).OnClick(func() { s.closeDialog(open) })
			s.dialogButton("save-look-ok", locales.LibrarySave(), true).Disabled(func() bool {
				n := strings.TrimSpace(name.Get())
				return n == "" || s.themeNamed(n)
			}).OnClick(save)
		})
	})
}

// themeNamed tells whether a theme has the name already: the lists of themes
// tell them apart by it.
func (s *shell) themeNamed(name string) bool {
	return slices.ContainsFunc(s.inv.Themes, func(t addons.Theme) bool { return strings.EqualFold(t.Name, name) })
}

// saveLook saves the look worn as a theme of the name, a light one or a dark
// one, wears it, and tells so, with a way to its file.
func (s *shell) saveLook(name string, light bool) {
	th, text, titles := s.wornTheme()
	th.Name, th.Scheme = name, "dark"
	if light {
		th.Scheme = "light"
	}
	th, corrected := th.Readable()
	id, err := s.svc.Addons.SaveTheme(th)
	if err != nil {
		s.tell(player.Notice{Message: locales.AppearanceSaveLookFailed(errorText(err)), Error: true})
		return
	}
	// The look saved is worn in the modes the settings show, the trial's
	// over (themetry.go).
	s.endTrial()
	s.wearSaved(id, text, titles)
	said := actionToast{message: locales.AppearanceSaveLookSaved(name), action: locales.AppearanceOpenThemesFolder(), run: func() { s.openFolder(addons.KindTheme) }}
	if corrected {
		said.message = locales.AppearanceSaveLookCorrected(name)
	}
	if !opensFolders() {
		said.action, said.run = locales.ShareMenu(), func() { s.showLook(id) }
	}
	s.tellAction(said)
}

// wornTheme is the look worn as a theme: the colours that the settings, the
// colour file and the cover playing give the theme chosen, before those a
// layout shifts for itself, which it does with any theme, and the theme's
// corner and faces, with the faces the user chose first. text and titles tell
// whether it holds the face chosen for each: a theme.json takes the names of
// most.
func (s *shell) wornTheme() (th addons.Theme, text, titles bool) {
	// A theme tried is the look worn (themetry.go).
	set, dark := s.set, s.lk.systemDark
	themes := wearTrial(&set, s.inv.Themes)
	k := newLook(settings.Settings{Appearance: settings.Appearance{
		Theme: set.ActiveTheme(dark), ThemeOptions: set.ThemeOptions, Accent: set.Accent, DynamicAccent: set.DynamicAccent,
		ColorSource: set.ColorSource, FontScale: 1, Layout: settings.LayoutTiles,
	}}, themes, dark, s.artColor, s.wornColors())
	th.Colors = map[string]string{}
	for name, c := range map[string]style.Color{
		"bg": k.bg, "surface": k.surface, "surface-2": k.surface2, "surface-3": k.surface3, "border": k.border,
		"text": k.text, "text-muted": k.muted, "accent": k.accent, "accent-text": k.accentText,
		"danger": k.danger, "success": k.success, "youtube": k.youtube, "spotify": k.spotify, "tile-text": k.tileText,
	} {
		th.Colors[name] = addons.Hex(nrgba(c))
	}
	for i, c := range k.tiles {
		th.Colors["tile-"+strconv.Itoa(i+1)] = addons.Hex(nrgba(c))
	}
	worn, _ := s.activeTheme()
	if trial.theme != nil {
		worn = *trial.theme
	}
	th.Radius = worn.Radius
	// A phone shows no theme's faces, but MixMusic's own (themeFaces).
	fonts := worn.Fonts
	if onPhone || fonts.Body == "" {
		fonts.Body = face + ", system-ui, sans-serif"
	}
	if onPhone || fonts.Display == "" {
		fonts.Display = fonts.Body
	}
	th.Fonts.Body, text = facesOf(chosenFace(set.TextFont), fonts.Body)
	th.Fonts.Display, titles = facesOf(chosenFace(set.TitleFont), fonts.Display)
	return th, text, titles
}

// facesOf is the font-family list of family, before the families of stack for
// a computer without it, and whether a theme can name it: "" can't be, nor
// can a name with a letter a theme.json takes none of, and stack stays.
func facesOf(family, stack string) (string, bool) {
	if family == "" || strings.ContainsAny(family, `,'"`) || !addons.ValidFonts(family) {
		return stack, false
	}
	if list := "'" + family + "', " + stack; addons.ValidFonts(list) {
		return list, true
	}
	return "'" + family + "', system-ui, sans-serif", true
}

// wearSaved wears the theme id, just saved, as it was saved: the settings it
// holds go back to the theme's, or they would go on over it. text and titles
// tell whether it holds the faces chosen for them. Follow the artwork stops
// only where a cover gave the accent saved. Following the system, the theme is
// that of the mode it's in, as one chosen is, or of both where a colour file of
// one mode gave both the look saved.
func (s *shell) wearSaved(id string, text, titles bool) {
	set := &s.set
	if set.DynamicAccent && s.artColor != "" {
		set.DynamicAccent = false
	}
	set.Accent = ""
	if w := s.wells["accent"]; w != nil {
		w.edits = 0
	}
	if s.colorsFromFile() {
		set.ColorSource = settings.ColorsTheme
	}
	// A phone leaves a theme's faces out: the setting is all it has.
	if text && !onPhone {
		set.TextFont = ""
	}
	if titles && !onPhone {
		set.TitleFont = ""
	}
	if set.FollowSystem && s.oneMode {
		set.LightTheme, set.DarkTheme = id, id
	}
	s.chooseTheme(id)
}

// showLook shows the theme.json of the theme id in its folder or, on a phone,
// opens the share sheet with it, beside the main thread, and says why when it
// can't.
func (s *shell) showLook(id string) {
	path, err := s.svc.Addons.ThemeFile(id)
	if err != nil {
		s.tell(noticeOf(err))
		return
	}
	if !onPhone {
		showInFolder(path)
		return
	}
	go func() {
		if err := shareSheet(mygo.ShareOptions{Files: []string{path}}); err != nil {
			s.update(func() { s.tell(noticeOf(err)) })
		}
	}()
}

// savedLookMenu is the menu of the card of t, a theme saved of a look: to
// reach its file, and to delete it, which no other page does.
func (s *shell) savedLookMenu(m *ui.Menu, t addons.Theme) {
	m.Item(showInFolderLabel()).OnClick(func() { s.showLook(t.ID) })
	m.Separator()
	m.Item(locales.LibraryDeleteItem()).OnClick(func() {
		s.ask(locales.LibraryTagsDeleteTitle(t.Name), locales.AppearanceSaveLookDelete(), locales.LibraryDeleteItem(), func() {
			s.uninstall(addons.KindTheme, addons.Entry{ID: t.ID, Name: t.Name})
		})
	})
}

// unwear wears the default themes in place of the theme id, about to go,
// where the settings name it.
func (s *shell) unwear(id string) {
	d, worn := settings.Default(), false
	for _, of := range []struct{ now, then *string }{{&s.set.Theme, &d.Theme}, {&s.set.LightTheme, &d.LightTheme}, {&s.set.DarkTheme, &d.DarkTheme}} {
		if *of.now == id {
			*of.now, worn = *of.then, true
		}
	}
	if worn {
		s.save()
	}
}
