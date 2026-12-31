package settings

import (
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
)

// Density chooses how much room the interface gives each element.
type Density string

const (
	DensityComfortable Density = "comfortable"
	DensityCompact     Density = "compact"
)

// Contrast chooses whether the theme takes its high contrast form (#1615).
type Contrast string

const (
	// ContrastSystem follows the system: Windows' contrast themes, and
	// Increase contrast on the others.
	ContrastSystem Contrast = "system"
	ContrastHigh   Contrast = "high"
	ContrastNormal Contrast = "normal"
)

// Contrasts are the choices of Contrast, in the order the settings list them.
var Contrasts = []Contrast{ContrastSystem, ContrastHigh, ContrastNormal}

// Layout chooses the layout design of the interface: its shapes, its
// density, its covers, its player bar, its headings and its motion. The
// theme sets its colours and faces.
type Layout string

const (
	// LayoutBlend has Expressive's rounded shapes and springs, and
	// Crate's dense rows, big covers and bold headings.
	LayoutBlend Layout = "blend"
	// LayoutExpressive is playful and colourful: tonal fills, big rounded
	// shapes, a floating player bar and springy motion.
	LayoutExpressive Layout = "expressive"
	// LayoutCrate is restrained: dense rows, big covers in cards and bold
	// tight headings, so that the covers do the work.
	LayoutCrate Layout = "crate"
	// LayoutTiles is MixMusic's first layout: flat tiles, giant light
	// lowercase words and outlined boxes.
	LayoutTiles Layout = "tiles"
	// LayoutGlass has frosted panels over one ground behind the whole
	// window, which the pages run under, and a player bar that floats.
	LayoutGlass Layout = "glass"
)

// Layouts are the layout designs, in the order the settings list them.
var Layouts = []Layout{LayoutBlend, LayoutExpressive, LayoutCrate, LayoutTiles, LayoutGlass}

// ColorSource chooses where the colours come from: the theme, or a file
// that pywal or matugen make of the wallpaper, or one of the user's.
type ColorSource string

const (
	// ColorsTheme wears the theme's own colours.
	ColorsTheme ColorSource = ""
	// ColorsPywal reads pywal's colors.json, in pywal's cache folder.
	ColorsPywal ColorSource = "pywal"
	// ColorsMatugen reads matugen.json in the data folder, which
	// MixMusic's matugen template writes.
	ColorsMatugen ColorSource = "matugen"
	// ColorsFile reads the file of Settings.ColorFile.
	ColorsFile ColorSource = "file"
)

// Ground chooses the ground of the now playing page: the theme's, or one
// of the cover of what plays (#602).
type Ground string

const (
	// GroundTheme is the theme's own ground.
	GroundTheme Ground = ""
	// GroundColor is the cover's colour, solid, under a soft vertical
	// gradient.
	GroundColor Ground = "color"
	// GroundGradient runs from the cover's colour to the theme's ground.
	GroundGradient Ground = "gradient"
	// GroundBlur is the cover, blurred to a wash of its colours.
	GroundBlur Ground = "blur"
	// GroundBlurGradient is the cover blurred, fading to the theme's
	// ground at the foot.
	GroundBlurGradient Ground = "blur-gradient"
	// GroundLights lights the theme's ground with the cover's colour.
	GroundLights Ground = "lights"
	// GroundDrifting is GroundLights, drifting, still while the computer
	// asks for less motion.
	GroundDrifting Ground = "drifting-lights"
	// GroundMoving is the cover, blurred to a wash of its colours that
	// flows while music plays (#1475), still as GroundDrifting is.
	GroundMoving Ground = "moving-cover"
)

// Grounds are the grounds of the now playing page, in the order the
// settings list them.
var Grounds = []Ground{GroundTheme, GroundColor, GroundGradient, GroundBlur, GroundBlurGradient, GroundLights, GroundDrifting, GroundMoving}

// The text sizes, Appearance.FontScale: from the smallest to the largest, in
// steps. The largest is also the most the text shows at, with the size the
// system asks for (#1614): what the pages have room for.
const (
	MinFontScale  = 0.85
	MaxFontScale  = 2.0
	FontScaleStep = 0.05
)

// maxFontName bounds the length of the families of TextFont, TitleFont and
// LyricsFont, in bytes.
const maxFontName = 256

// maxColorFile bounds the length of Settings.ColorFile, in bytes.
const maxColorFile = 4096

// LongTitles modes for hovering truncated track titles and artist lines
// (settings.Appearance.LongTitles).
const (
	LongTitlesScroll  = "scroll"
	LongTitlesTooltip = "tooltip"
	LongTitlesOff     = "off"
)

// colorRe matches a colour of the accent, as "#ff8800" or "#f80".
var colorRe = regexp.MustCompile(`^#(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{6})$`)

// Appearance is how the interface looks: Settings › Appearance, and the
// side panel the user leaves open.
type Appearance struct {
	// Theme is the ID of the theme the interface wears, unless it follows
	// the computer.
	Theme string `json:"theme"`
	// FollowSystem shows LightTheme while the computer is in light mode
	// and DarkTheme while it is in dark mode, in place of Theme.
	FollowSystem bool `json:"followSystem"`
	// LightTheme is the ID of the theme of light mode, as FollowSystem
	// shows it.
	LightTheme string `json:"lightTheme"`
	// DarkTheme is the ID of the theme of dark mode, as FollowSystem
	// shows it.
	DarkTheme string `json:"darkTheme"`
	// ThemeHours has FollowSystem go by the time of day, not the computer's
	// mode, where it is on (#1852).
	ThemeHours ThemeHours `json:"themeHours"`
	// ThemeOptions holds the values of each theme's options, by theme ID
	// and option ID.
	ThemeOptions map[string]map[string]string `json:"themeOptions"`
	// Accent replaces the theme's accent color, unless empty.
	Accent string `json:"accent"`
	// DynamicAccent takes the accent color from the artwork playing.
	DynamicAccent bool `json:"dynamicAccent"`
	// ColorSource takes the colours from a file, over the theme's, which
	// keeps its type, corners and effects.
	ColorSource ColorSource `json:"colorSource"`
	// ColorFile is the file of ColorsFile: a full path, or one that starts
	// with ~.
	ColorFile string `json:"colorFile"`
	// Density is how much room the interface gives each element.
	Density Density `json:"density"`
	// Layout is the layout design; settings from before it have Blend's.
	Layout Layout `json:"layout"`
	// TextFont is the family the interface's text is set in, in place of
	// the theme's: one MixMusic carries, one the computer has, or one of
	// a font file kept in the data folder's fonts (#602). The theme's
	// while empty, or Selawik on a phone, a tablet or a TV (#1572).
	TextFont string `json:"textFont"`
	// TitleFont is the family of the titles, in place of the theme's, as
	// TextFont is of the text.
	TitleFont string `json:"titleFont"`
	// FontScale scales the text, from MinFontScale to MaxFontScale, of the
	// size the system asks for.
	FontScale float64 `json:"fontScale"`
	// Zoom scales the whole interface, one of ZoomSteps: the text, which
	// FontScale scales too, and everything else.
	Zoom float64 `json:"zoom"`
	// NowPlayingGround is the ground of the now playing page (#602): the
	// theme's at first. The Glass layout has GlassGround in its place.
	NowPlayingGround Ground `json:"nowPlayingGround"`
	// GlassGround is the ground of the now playing page in the Glass layout,
	// which lays a moving cover behind the whole window: one of its own, so
	// that what is chosen for the glass doesn't stay in the other layouts. It
	// is the moving cover at first.
	GlassGround Ground `json:"glassGround"`
	// GroundUnderBar lays the now playing ground under the player bar too, on
	// every page: Under the player bar too. It is off at first.
	GroundUnderBar bool `json:"groundUnderBar"`
	// GroundBeat has the moving cover quicken and swell a little on strong
	// beats (#1480), behind the full-screen lyrics too: The moving cover
	// follows the beat. It is off at first.
	GroundBeat bool `json:"groundBeat"`
	// SidebarCollapsed shows the sidebar as icons only.
	SidebarCollapsed bool `json:"sidebarCollapsed"`
	// WavyProgress draws the played part of the seek bar as a wave that
	// moves while the track plays and lies flat while it doesn't (#382).
	// It is off at first.
	WavyProgress bool `json:"wavyProgress"`
	// LongTitles chooses how hovering a truncated track title or artist line
	// in the queue reveals the full text: "tooltip" (floating tooltip, the
	// default), "scroll" (scroll once across and back on hover), or "off"
	// (stay clipped). Under Reduced motion or while saving battery, "scroll"
	// falls back to "tooltip".
	LongTitles string `json:"longTitles"`
	// Background is the picture or GIF of the user's own behind the app
	// (#667).
	Background Background `json:"background"`
	// LighterOnBattery eases the effects off while the computer runs on
	// battery (#675): what moves on its own holds still, as under Reduced
	// motion, dialogs are solid in place of frosted glass, and the
	// visualizer and plugin drawings take at most 15 frames a second. It is
	// on at first.
	LighterOnBattery bool `json:"lighterOnBattery"`
	// Contrast is whether the theme takes its high contrast form.
	Contrast Contrast `json:"contrast"`
	// Panel is the side panel beside the pages: "queue", "lyrics",
	// "comments" or "none". Settings from before it show the queue.
	Panel string `json:"panel"`
}

// defaultAppearance is how a new install looks.
func defaultAppearance() Appearance {
	var a Appearance
	a.Theme = "mix"
	a.LightTheme = "daylight"
	a.DarkTheme = "mix"
	a.ThemeHours = ThemeHours{Dark: "18:00", Light: "06:00"}
	a.ThemeOptions = map[string]map[string]string{}
	a.DynamicAccent = true
	a.LongTitles = LongTitlesTooltip
	a.LighterOnBattery = true
	a.Contrast = ContrastSystem
	a.Density = DensityComfortable
	a.Layout = LayoutBlend
	a.GlassGround = GroundMoving
	a.Panel = "queue"
	a.Background = defaultBackground()
	a.FontScale = 1
	a.Zoom = 1
	return a
}

// clean is a with every value in its range, and d's in place of values
// that are missing or invalid.
func (a Appearance) clean(d Appearance) Appearance {
	if !ValidID(a.Theme) {
		a.Theme = d.Theme
	}
	if !ValidID(a.LightTheme) {
		a.LightTheme = d.LightTheme
	}
	if !ValidID(a.DarkTheme) {
		a.DarkTheme = d.DarkTheme
	}
	if _, ok := DayMinutes(a.ThemeHours.Dark); !ok {
		a.ThemeHours.Dark = d.ThemeHours.Dark
	}
	if _, ok := DayMinutes(a.ThemeHours.Light); !ok {
		a.ThemeHours.Light = d.ThemeHours.Light
	}
	options := make(map[string]map[string]string, len(a.ThemeOptions))
	for id, values := range a.ThemeOptions {
		options[id] = maps.Clone(values)
	}
	a.ThemeOptions = options
	if a.Accent != "" && !colorRe.MatchString(a.Accent) {
		a.Accent = ""
	}
	switch a.ColorSource {
	case ColorsTheme, ColorsPywal, ColorsMatugen, ColorsFile:
	default:
		a.ColorSource = ColorsTheme
	}
	a.ColorFile = CleanPath(a.ColorFile)
	if len(a.ColorFile) > maxColorFile {
		a.ColorFile = ""
	}
	if !slices.Contains([]string{"lyrics", "comments", "none"}, a.Panel) {
		a.Panel = d.Panel
	}
	if a.Density != DensityCompact {
		a.Density = DensityComfortable
	}
	switch a.LongTitles {
	case LongTitlesScroll, LongTitlesTooltip, LongTitlesOff:
	default:
		a.LongTitles = d.LongTitles
	}
	if !slices.Contains(Contrasts, a.Contrast) {
		a.Contrast = d.Contrast
	}
	if !slices.Contains(Layouts, a.Layout) {
		a.Layout = d.Layout
	}
	a.TextFont, a.TitleFont = cleanFont(a.TextFont), cleanFont(a.TitleFont)
	if !slices.Contains(Grounds, a.GlassGround) {
		a.GlassGround = d.GlassGround
	}
	if !slices.Contains(Grounds, a.NowPlayingGround) {
		a.NowPlayingGround = GroundTheme
	}
	if a.FontScale < MinFontScale || a.FontScale > MaxFontScale {
		a.FontScale = d.FontScale
	}
	a.Zoom = zoomStep(a.Zoom, d.Zoom)
	a.Background = a.Background.clean(d.Background)
	return a
}

// LayoutGround is the now playing ground of the layout chosen, to read and to
// choose: GlassGround in the Glass layout, and NowPlayingGround in the others.
func (a *Appearance) LayoutGround() *Ground {
	if a.Layout == LayoutGlass {
		return &a.GlassGround
	}
	return &a.NowPlayingGround
}

// cleanFont is the family name, without the spaces around it, or "" for
// one too long, or with a character no family has.
func cleanFont(name string) string {
	name = strings.TrimSpace(name)
	if len(name) > maxFontName || strings.ContainsFunc(name, unicode.IsControl) {
		return ""
	}
	return name
}

// ThemeHours are the hours of the day the dark theme shows, from Dark to
// Light, as "18:00" to "06:00", across midnight where Light comes first: the
// light one shows the rest of the day.
type ThemeHours struct {
	On    bool   `json:"on"`
	Dark  string `json:"dark"`
	Light string `json:"light"`
}

// ByHours tells whether the themes follow the time of day: they follow, the
// hours are on, and they are two times of the day apart.
func (a Appearance) ByHours() bool {
	from, ok := DayMinutes(a.ThemeHours.Dark)
	to, ok2 := DayMinutes(a.ThemeHours.Light)
	return a.FollowSystem && a.ThemeHours.On && ok && ok2 && from != to
}

// DarkAt tells whether the dark theme shows at t, where the themes follow:
// by the hours, where they go by them, else as dark says, the computer's mode.
func (a Appearance) DarkAt(t time.Time, dark bool) bool {
	if !a.ByHours() {
		return dark
	}
	from, _ := DayMinutes(a.ThemeHours.Dark)
	to, _ := DayMinutes(a.ThemeHours.Light)
	now := t.Hour()*60 + t.Minute()
	if from < to {
		return now >= from && now < to
	}
	return now >= from || now < to
}

// NextThemeHour is the next time after t that the hours have the themes
// change, the zero time where they don't go by them.
// The time is of the clock, as on a day that changes to or from summer time.
func (a Appearance) NextThemeHour(t time.Time) time.Time {
	if !a.ByHours() {
		return time.Time{}
	}
	var next time.Time
	y, mo, d := t.Date()
	for _, at := range []string{a.ThemeHours.Dark, a.ThemeHours.Light} {
		m, _ := DayMinutes(at)
		when := time.Date(y, mo, d, m/60, m%60, 0, 0, t.Location())
		if !when.After(t) {
			when = time.Date(y, mo, d+1, m/60, m%60, 0, 0, t.Location())
		}
		if next.IsZero() || when.Before(next) {
			next = when
		}
	}
	return next
}

// ActiveTheme returns the ID of the theme to show: Theme, or the light or
// dark one of the computer's appearance when the theme follows it.
func (a Appearance) ActiveTheme(dark bool) string {
	switch {
	case !a.FollowSystem:
		return a.Theme
	case dark:
		return a.DarkTheme
	default:
		return a.LightTheme
	}
}

// ZoomSteps are the zooms of the interface, from 80% to 200%.
var ZoomSteps = []float64{0.8, 0.9, 1, 1.1, 1.25, 1.5, 1.75, 2}

// zoomStep is the step of ZoomSteps nearest z, or def when z is outside
// them, as in settings from before the zoom.
func zoomStep(z, def float64) float64 {
	if !(z >= ZoomSteps[0] && z <= ZoomSteps[len(ZoomSteps)-1]) {
		return def
	}
	near := ZoomSteps[0]
	for _, step := range ZoomSteps {
		if math.Abs(step-z) < math.Abs(near-z) {
			near = step
		}
	}
	return near
}
