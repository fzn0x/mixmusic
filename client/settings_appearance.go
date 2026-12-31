package main

import (
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/internal/colorfile"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// The groups of Settings › Appearance.

// layoutChoices are the layout designs, in the order of settings.Layouts,
// as Settings › Appearance offers them.
func layoutChoices() []choice {
	return []choice{
		{locales.AppearanceLayoutBlend(), locales.AppearanceLayoutBlendDescription(), false},
		{locales.AppearanceLayoutExpressive(), locales.AppearanceLayoutExpressiveDescription(), false},
		{locales.AppearanceLayoutCrate(), locales.AppearanceLayoutCrateDescription(), false},
		{locales.AppearanceLayoutTiles(), locales.AppearanceLayoutTilesDescription(), false},
		{locales.AppearanceLayoutGlass(), locales.AppearanceLayoutGlassDescription(), false},
	}
}

func init() { addSettings("appearance", 10, (*shell).layoutSettings) }

// layoutSettings choose the layout design.
func (s *shell) layoutSettings() {
	k := &s.lk
	s.group(locales.AppearanceLayoutTitle(), func() {
		layout := ui.NewSignal(slices.Index(settings.Layouts, s.set.Layout))
		options := layoutChoices()
		if k.headings == headingsLight {
			// Tiles' own words are lowercase, as its other choices.
			options = s.lowLayoutChoices[:0]
			for _, o := range layoutChoices() {
				o.title = k.words(o.title)
				options = append(options, o)
			}
			s.lowLayoutChoices = options
		}
		s.choices("layout", locales.AppearanceLayoutTitle(), layout, options, func() {
			s.set.Layout = settings.Layouts[layout.Peek()]
			s.save()
		})
	})
}

func init() { addSettings("appearance", 20, (*shell).themeSettings) }

// themeSettings choose the theme, or one for each mode of the computer.
func (s *shell) themeSettings() {
	k := &s.lk
	s.groupWith(locales.AppearanceThemeTitle(), func() {
		s.link("more-themes", locales.AppearanceGetMoreThemes(), func() { s.navigate("/marketplace/themes") })
		if opensFolders() {
			s.link("themes-folder", locales.AppearanceOpenThemesFolder(), func() { s.openFolder(addons.KindTheme) })
		}
	}, func() {
		follow := deviceWords(locales.AppearanceFollowComputerDescription, locales.AppearanceFollowDeviceDescription)
		if s.oneMode {
			follow = locales.AppearanceFollowComputerOneModeDescription()
		}
		followLabel := deviceWords(locales.AppearanceFollowComputer, locales.AppearanceFollowDevice)
		s.row(followLabel, follow, func() {
			s.toggle(func(st *settings.Settings) *bool { return &st.FollowSystem }, followLabel, s.endTrial).Key("follow")
		})
		if s.set.FollowSystem {
			s.row(locales.AppearanceInLightMode(), "", func() { s.themeSelect("light-theme", locales.AppearanceThemeInLightMode(), &s.set.LightTheme) })
			s.row(locales.AppearanceInDarkMode(), "", func() { s.themeSelect("dark-theme", locales.AppearanceThemeInDarkMode(), &s.set.DarkTheme) })
			// The time of day in place of the computer's mode (#1852), but for a
			// colour file of one mode, which decides it. The description names
			// the computer, so a phone, a tablet or a TV goes without it.
			if !s.oneMode {
				hours := ""
				if !onPhone {
					hours = locales.AppearanceThemeHoursDescription()
				}
				s.row(locales.AppearanceThemeHours(), hours, func() {
					s.toggle(func(st *settings.Settings) *bool { return &st.ThemeHours.On }, locales.AppearanceThemeHours()).Key("theme-hours")
				}, "dark light night day time schedule automatic")
				if s.set.ThemeHours.On {
					s.row(locales.AppearanceThemeHoursDark(), "", func() { s.themeHourTimes() })
				}
			}
		}
		s.contrastRow()
		if !s.wornColors().Empty() {
			s.hint(locales.AppearanceColourFileSetsColours())
		}
		// The search finds a theme's card by the theme's name, who made it,
		// and whether it is light or dark.
		cards := s.inv.Themes
		if s.find.sifting() {
			cards = nil
			for _, t := range s.inv.Themes {
				if s.findable(t.Name, themeBy(t)+" "+t.Scheme) {
					cards = append(cards, t)
				}
			}
		}
		if len(cards) > 0 {
			s.show(func() {
				s.asChoices(ui.Row().Style(style.Wrap(true), style.Gap(10), style.Padding(14, 0)), locales.AppearanceThemeTitle(), ui.Horizontal|ui.Vertical).Children(func() {
					active := s.set.ActiveTheme(k.systemDark)
					for _, t := range cards {
						s.themeCard(t, active == t.ID)
					}
				})
			})
		}
		s.problems(addons.KindTheme)
	})
}

func init() { addSettings("appearance", 30, (*shell).themeOptionSettings) }

// themeOptionSettings show the options of the built-in themes, whose
// effects the native interface draws itself.
func (s *shell) themeOptionSettings() {
	if th, ok := s.activeTheme(); ok && th.Builtin && len(th.Options) > 0 {
		s.group(locales.AppearanceThemeOptions(th.Name), func() {
			for _, o := range th.Options {
				s.themeOption(th, o)
			}
		})
	}
}

// colorTypeRows are the rows of Settings › Appearance › Colour and type,
// which register from their features' files.
const colorTypeRows = "appearance › Colour and type"

func init() { addSettings("appearance", 40, (*shell).colorTypeSettings) }

// colorTypeSettings show the rows of colour and type.
func (s *shell) colorTypeSettings() {
	s.group(locales.AppearanceColourAndType(), func() { s.settingsOf(colorTypeRows) })
}

func init() { addSettings(colorTypeRows, 20, (*shell).accentRows) }

// accentRows choose where the accent colour comes from.
func (s *shell) accentRows() {
	artwork, accent := locales.AppearanceArtworkAccent(), locales.AppearanceAccentFallback()
	if s.colorsFromFile() {
		artwork = locales.AppearanceArtworkAccentOverFile()
		accent = locales.AppearanceAccentFallbackOverFile()
	}
	s.row(locales.AppearanceFollowArtwork(), artwork, func() {
		s.toggle(func(st *settings.Settings) *bool { return &st.DynamicAccent }, locales.AppearanceFollowArtwork()).Key("dynamic-accent")
	})
	s.row(locales.AppearanceAccentColour(), accent, func() { s.accentControl() })
}

func init() { addSettings(colorTypeRows, 40, (*shell).textSizeRow) }

// textSizeRow scales the text, on top of the system's text size, which its
// words tell where that isn't 100%. The slider ends where the two together are
// the largest (textScale): past there it would change nothing.
func (s *shell) textSizeRow() {
	system, most := systemTextScale(), settings.MaxFontScale
	about := percent(s.set.FontScale)
	if system != 1 {
		about = locales.AppearanceTextSizeOfSystem(about, percent(system))
	}
	if system > 1 {
		steps := math.Ceil((settings.MaxFontScale/system-settings.MinFontScale)/settings.FontScaleStep - 1e-6)
		most = settings.MinFontScale + max(steps, 3)*settings.FontScaleStep // 100% at least
	}
	s.row(locales.AppearanceTextSize(), about, func() {
		scale := ui.NewSignal(min(s.set.FontScale, most))
		s.stepSlider(scale, settings.MinFontScale, most, settings.FontScaleStep).Key("font-scale").Style(style.Width(200)).Label(locales.AppearanceTextSize()).
			Value(func() string { return percentOf(scale.Get()) }).OnPress(s.slideHold()).OnChange(func() {
			s.set.FontScale = scale.Peek()
			s.saveSoon("font-scale")
		})
	}, "font")
}

func init() { addSettings(colorTypeRows, 50, (*shell).densityRow) }

// densityRow chooses how much room the interface gives each element.
func (s *shell) densityRow() {
	s.row(locales.AppearanceDensity(), locales.AppearanceDensityDescription(), func() {
		at := 0
		if s.set.Density == settings.DensityCompact {
			at = 1
		}
		compact := ui.NewSignal(at)
		s.segmented("density", locales.AppearanceDensity(), compact, func() {
			s.set.Density = settings.DensityComfortable
			if compact.Peek() == 1 {
				s.set.Density = settings.DensityCompact
			}
			s.save()
		}, locales.AppearanceDensityComfortable(), locales.AppearanceDensityCompact())
	}, "comfortable spacing")
}

func init() { addSettings(colorTypeRows, 60, (*shell).sidebarRow) }

// sidebarRow shows the sidebar as icons only. A phone's window, which
// has no sidebar (hasSidebar), leaves the row out.
func (s *shell) sidebarRow() {
	if !s.hasSidebar() {
		return
	}
	s.row(locales.AppearanceIconsOnlySidebar(), locales.AppearanceIconsOnlySidebarDescription(), func() {
		s.toggle(func(st *settings.Settings) *bool { return &st.SidebarCollapsed }, locales.AppearanceIconsOnlySidebar()).Key("collapsed")
	}, "collapse")
}

// chooseTheme wears the theme id: following the computer, as the theme
// of the mode it's in, or the hours', where they go by the time of day.
func (s *shell) chooseTheme(id string) {
	// A theme chosen ends the one tried, first, for the look made again to
	// read the computer's mode, and the hours', which the trial held
	// (themetry.go).
	tried := trial.theme != nil
	s.endTrial()
	switch {
	case !s.set.FollowSystem:
		s.set.Theme = id
	case s.lk.systemDark:
		s.set.DarkTheme = id
	default:
		s.set.LightTheme = id
	}
	s.save()
	if tried {
		// The theme chosen shows at once, as the trial's did.
		s.restyle()
	}
}

// themeSelect chooses the theme of a mode of the computer, among the
// themes, the light ones first.
func (s *shell) themeSelect(key, label string, id *string) {
	themes := slices.Clone(s.inv.Themes)
	rank := func(t addons.Theme) int {
		if t.Scheme == "light" {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(themes, func(a, b addons.Theme) int {
		if r := rank(a) - rank(b); r != 0 {
			return r
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	labels := make([]string, len(themes))
	current := ""
	for i, t := range themes {
		labels[i] = locales.AppearanceThemeChoice(t.Name, t.Scheme)
		if t.ID == *id {
			current = labels[i]
		}
	}
	chosen := ui.NewSignal(current)
	s.selectOf(chosen, labels).Key(key).Style(s.lk.wideField(220)).Label(label).OnChange(func() {
		if i := slices.Index(labels, chosen.Peek()); i >= 0 {
			*id = themes[i].ID
			s.save()
			s.endTrial()
		}
	})
}

// themeCard shows a theme as themeFace does, a look saved with its menu, which
// has a button on a phone and on a TV: a remote has no other way to it.
func (s *shell) themeCard(t addons.Theme, current bool) {
	if t.Author != addons.SavedAuthor {
		s.themeFace(t, current)
		return
	}
	menu := func(m *ui.Menu) { s.savedLookMenu(m, t) }
	ui.Box().Key("saved-" + t.ID).Children(func() {
		s.contextMenu(s.themeFace(t, current), menu)
		if onPhone {
			s.menuOn(s.iconButton("theme-more-"+t.ID, "more", locales.TracksMoreFor(t.Name), false, 18), menu).
				Style(style.Position(style.Absolute), style.Bottom(6), style.InsetEnd(6), style.TextColor(s.cardLook(t.ID).muted))
		}
	})
}

// themeFace shows a theme in its own ground and ink, with its four tiles;
// the current one wears an accent outline.
func (s *shell) themeFace(t addons.Theme, current bool) ui.Element {
	k := &s.lk
	id, name := t.ID, t.Name
	tk := s.cardLook(id)
	card := s.buttonBase().Key("theme-"+id).Style(style.Width(k.wide(200)), style.MaxWidth(style.Percent(100)), style.MinHeight(124), style.Gap(4), style.Direction(style.Vertical), style.Align(style.Start), style.Justify(style.SpaceBetween), style.Padding(14), style.Background(tk.bg), style.BorderWidth(k.line), style.BorderColor(tk.border), style.Cursor(style.CursorPointer)).Label(name)
	if k.cards {
		card.Style(style.Radius(k.radiusSm))
	}
	if current {
		card.Style(style.BorderWidth(3), style.BorderColor(k.accent))
	}
	card.Description(themeBy(t))
	s.asChoice(card, func() bool { return current }, func() { s.chooseTheme(id) })
	card.Children(func() {
		ui.Text(name).Style(style.FontSize(24*k.heads()), style.FontWeight(style.Weight(tk.titleWeight())), style.Font(tk.display), style.TextColor(tk.text), k.shortLine())
		ui.Row().Style(style.Gap(4)).Children(func() {
			for i := range 4 {
				ui.Box().Style(style.Width(22), style.Height(22), style.Background(tk.tile(i)))
			}
		})
		ui.Text(themeBy(t)).Style(style.FontSize(k.captionSize()), style.TextColor(tk.muted), style.SingleLine(true))
	})
	return card
}

// themeBy tells who made a theme: "built in", "a saved look" for one MixMusic
// wrote of the look worn (savelook.go), or "by" its author.
func themeBy(t addons.Theme) string {
	if t.Builtin {
		return locales.AppearanceThemeBuiltIn()
	}
	if t.Author == addons.SavedAuthor {
		return locales.AppearanceThemeSaved()
	}
	return locales.AppearanceThemeBy(t.Author)
}

// cardLook is the look of theme id's card, made once for the themes
// installed: a look lists the system's fonts, which takes a while, and the
// cards show every theme in every frame. A card's look is the theme's own,
// in the layout design and the contrast chosen, whatever the other settings and the
// computer's light or dark.
func (s *shell) cardLook(id string) *look {
	themes := s.inv.Themes
	if s.cardLooks == nil || len(themes) != len(s.cardThemes) || len(themes) > 0 && &themes[0] != &s.cardThemes[0] ||
		s.cardLayout != s.set.Layout || s.cardStrong != s.lk.strong {
		s.cardLooks, s.cardThemes, s.cardLayout, s.cardStrong = map[string]*look{}, themes, s.set.Layout, s.lk.strong
	}
	tk, ok := s.cardLooks[id]
	if !ok {
		l := newLook(settings.Settings{Appearance: settings.Appearance{Theme: id, FontScale: 1, Layout: s.set.Layout, Contrast: s.worn().Contrast}}, themes, false, "", colorfile.Colors{})
		tk = &l
		s.cardLooks[id] = tk
	}
	return tk
}

// accentControl chooses the accent colour.
func (s *shell) accentControl() {
	s.colorControl("accent", locales.AppearanceAccentColour(), s.chosenAccent(), func(hex string) { s.set.Accent = hex })
	whose := locales.AppearanceUseTheme()
	if !s.wornColors().Empty() {
		whose = locales.AppearanceUseFile()
	}
	if s.set.Accent != "" {
		s.link("accent-theme", whose, func() {
			s.set.Accent = ""
			s.wells["accent"].edits = 0
			s.save()
		})
	}
}

// colorSaveAfter is how long a colour waits, once the user stops changing
// it, to be saved.
var colorSaveAfter = 500 * time.Millisecond

// colorWell is a colour well's colour, and how many of the user's changes
// to it wait to be saved.
type colorWell struct {
	color style.Color
	edits int
}

// colorControl is a colour well of a setting, which shows current until
// the user changes it, and set puts in the settings. The look follows the
// colour as it changes; the settings keep it once the user stops a moment,
// rather than at every step of a drag.
func (s *shell) colorControl(key, label string, current style.Color, set func(hex string)) {
	w := s.wells[key]
	if w == nil {
		w = &colorWell{}
		s.wells[key] = w
	}
	if w.edits == 0 {
		w.color = current
	}
	color := ui.NewSignal(w.color)
	s.colorWellOf(color).Key(key).Label(label).OnChange(func() {
		w.color = color.Peek()
		set(hexColor(w.color))
		s.restyle()
		w.edits++
		n := w.edits
		time.AfterFunc(colorSaveAfter, func() {
			s.update(func() {
				if w.edits == n {
					w.edits = 0
					s.save()
				}
			})
		})
	})
}

// keepColors saves at once the colours whose wells wait for the user to
// stop a moment, as the window closes or MixMusic quits first. The wells'
// own saves, once due, then find nothing to save.
func (s *shell) keepColors() {
	waiting := false
	for _, w := range s.wells {
		if w.edits > 0 {
			w.edits, waiting = 0, true
		}
	}
	if waiting {
		s.save()
	}
}

// activeTheme is the theme the look shows.
func (s *shell) activeTheme() (addons.Theme, bool) {
	id := s.set.ActiveTheme(s.lk.systemDark)
	for _, t := range s.inv.Themes {
		if t.ID == id {
			return t, true
		}
	}
	return addons.Theme{}, false
}

// themeOption is the control of an option of a theme.
func (s *shell) themeOption(th addons.Theme, o addons.Option) {
	value := optionValue(th, s.set.ThemeOptions[th.ID], o.ID)
	set := func(v string) {
		s.setThemeOption(th.ID, o.ID, v)
		s.save()
	}
	key := "option-" + th.ID + "-" + o.ID
	label := optionLabel(th, o.ID, o.Label)
	desc := ""
	if o.Type == addons.OptionRange {
		desc = value + o.Unit
	}
	s.row(label, desc, func() {
		switch o.Type {
		case addons.OptionToggle:
			on := ui.NewSignal(value == "true")
			s.switchOf(on, label).Key(key).OnChange(func() {
				set(strconv.FormatBool(on.Peek()))
			})
		case addons.OptionSelect:
			labels := make([]string, len(o.Choices))
			current := value
			for i, ch := range o.Choices {
				labels[i] = optionLabel(th, o.ID+"/"+ch.Value, ch.Label)
				if ch.Value == value {
					current = labels[i]
				}
			}
			chosen := ui.NewSignal(current)
			s.selectOf(chosen, labels).Key(key).Style(s.lk.wideField(200)).Label(label).OnChange(func() {
				if i := slices.Index(labels, chosen.Peek()); i >= 0 {
					set(o.Choices[i].Value)
				}
			})
		case addons.OptionRange:
			now, _ := strconv.ParseFloat(value, 64)
			v := ui.NewSignal(now)
			top, step := o.Max, o.Step
			if top <= o.Min {
				top = 100
			}
			if step <= 0 {
				step = 1
			}
			s.stepSlider(v, o.Min, top, step).Key(key).Style(style.Width(200)).Label(label).
				Value(func() string { return i18n.FormatNumber(i18n.Locale(), v.Get(), i18n.NumberOptions{}) + o.Unit }).OnPress(s.slideHold()).OnChange(func() {
				s.setThemeOption(th.ID, o.ID, strconv.FormatFloat(v.Peek(), 'f', -1, 64))
				s.saveSoon(key)
			})
		case addons.OptionColor:
			current, ok := parseColor(value)
			if !ok {
				current, _ = parseColor(o.Default)
			}
			s.colorControl(key, label, col(current), func(hex string) { s.setThemeOption(th.ID, o.ID, hex) })
		}
	})
}

// setThemeOption sets an option of a theme in the settings, whose maps
// are copied, not changed.
func (s *shell) setThemeOption(theme, id, value string) {
	options := maps.Clone(s.set.ThemeOptions)
	if options == nil {
		options = map[string]map[string]string{}
	}
	values := maps.Clone(options[theme])
	if values == nil {
		values = map[string]string{}
	}
	values[id] = value
	options[theme] = values
	s.set.ThemeOptions = options
}

// chosenAccent is the accent the user chose, or the active theme's, or
// the colour file's.
func (s *shell) chosenAccent() style.Color {
	if a, ok := parseColor(s.set.Accent); ok && s.set.Accent != "" {
		return col(a)
	}
	return s.lk.themeAccent
}

// wornColors are the colour file's colours the look wears, none while the
// theme's show.
func (s *shell) wornColors() colorfile.Colors {
	if !s.colorsFromFile() {
		return colorfile.Colors{}
	}
	return s.colorFile.Colors
}

// builtinOptionLabels say the labels of the built-in themes' options, by
// "theme/option" and "theme/option/choice", in the language shown; a
// community theme's labels are its own.
var builtinOptionLabels = map[string]func() string{
	"anime/screentone":    locales.ThemeOptionAnimeScreentone,
	"anime/speedlines":    locales.ThemeOptionAnimeSpeedlines,
	"aurora/blur":         locales.ThemeOptionAuroraBlur,
	"aurora/motion":       locales.ThemeOptionAuroraMotion,
	"aurora/tint":         locales.ThemeOptionAuroraTint,
	"glasshouse/blur":     locales.ThemeOptionGlasshouseBlur,
	"glasshouse/cover":    locales.ThemeOptionGlasshouseCover,
	"greenroom/wash":      locales.ThemeOptionGreenroomWash,
	"mix/texture":         locales.ThemeOptionMixTexture,
	"mix/texture/dots":    locales.ThemeOptionMixTextureDots,
	"mix/texture/none":    locales.ThemeOptionMixTextureNone,
	"mix/texture/slashes": locales.ThemeOptionMixTextureSlashes,
	"mix/texture/stripes": locales.ThemeOptionMixTextureStripes,
	"mix/white-tiles":     locales.ThemeOptionMixWhiteTiles,
	"mochi/sparkles":      locales.ThemeOptionMochiSparkles,
	"sakura/petals":       locales.ThemeOptionSakuraPetals,
	"terminal/glow":       locales.ThemeOptionTerminalGlow,
	"terminal/scanlines":  locales.ThemeOptionTerminalScanlines,
}

// optionLabel is the label of an option of th, or of one of its choices,
// in the language shown where th is built in.
func optionLabel(th addons.Theme, path, label string) string {
	if f, ok := builtinOptionLabels[th.ID+"/"+path]; ok && th.Builtin {
		return f()
	}
	return label
}

// themeHourTimes choose the hours the dark theme shows, from one time of the
// day to another, by half hours, as the sleep timer's bedtime does.
func (s *shell) themeHourTimes() {
	k := &s.lk
	h := &s.set.ThemeHours
	ui.Row().Style(style.Gap(8), style.Wrap(true), style.Align(style.Center)).Children(func() {
		from, to := ui.NewSignal(dayTime(h.Dark)), ui.NewSignal(dayTime(h.Light))
		s.selectOf(from, dayTimes(from.Peek())).Key("theme-hours-dark").Style(k.wideField(96)).Label(locales.AppearanceThemeHoursFrom()).OnChange(func() {
			h.Dark = from.Peek()
			s.save()
		})
		ui.Text(locales.AppearanceThemeHoursTo()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
		s.selectOf(to, dayTimes(to.Peek())).Key("theme-hours-light").Style(k.wideField(96)).Label(locales.AppearanceThemeHoursUntil()).OnChange(func() {
			h.Light = to.Peek()
			s.save()
		})
	})
}
