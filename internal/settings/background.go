package settings

import "regexp"

// BackgroundFit is how the picture of the user's own sits behind the
// window (#667).
type BackgroundFit string

const (
	// BackgroundFill crops the picture to the window, around the focal
	// point.
	BackgroundFill BackgroundFit = "fill"
	// BackgroundWhole shows the whole picture, on the theme's ground.
	BackgroundWhole BackgroundFit = "fit"
)

// The ranges and the defaults of the picture's sliders.
const (
	BackgroundBlurMax                        = 60
	BackgroundBlurDefault                    = 24
	BackgroundLevelMin, BackgroundLevelMax   = 50, 200
	BackgroundDimMax                         = 85
	BackgroundDimDefault                     = 40
	BackgroundPanelsMin, BackgroundPanelsMax = 15, 100
	BackgroundPanelsDefault                  = 70
)

// Background is the picture or animated GIF of the user's own behind the
// app, which replaces the theme's ground while it is on (#667).
type Background struct {
	// File is the name of the copy MixMusic keeps in the data folder's
	// background folder: "" for none.
	File string `json:"file"`
	// On shows the picture; off keeps it without showing it.
	On bool `json:"on"`
	// Blur is the blur's radius in pixels, 0 to 60.
	Blur int `json:"blur"`
	// Contrast and Brightness are in per cent, 50 to 200.
	Contrast   int `json:"contrast"`
	Brightness int `json:"brightness"`
	// Fit is how the picture sits: filling the window, or whole.
	Fit BackgroundFit `json:"fit"`
	// FocalX and FocalY are the point of the picture a fill keeps in view,
	// from 0 to 1 across and down it.
	FocalX float64 `json:"focalX"`
	FocalY float64 `json:"focalY"`
	// Dim lays the theme's ground colour over the picture, in per cent, 0
	// to 85: the window dims it further where text wouldn't read.
	Dim int `json:"dim"`
	// Panels is how much the sidebar, the side panel, the player bar, the
	// search box and the dialogs cover the picture, in per cent, 15 to 100.
	Panels int `json:"panels"`
	// MiniPlayer shows the picture in the mini player too.
	MiniPlayer bool `json:"miniPlayer"`
}

// defaultBackground is the picture's settings before there is one.
func defaultBackground() Background {
	return Background{On: true, Blur: BackgroundBlurDefault, Contrast: 100, Brightness: 100, Fit: BackgroundFill,
		FocalX: 0.5, FocalY: 0.5, Dim: BackgroundDimDefault, Panels: BackgroundPanelsDefault, MiniPlayer: true}
}

// backgroundFileRe matches the name of a copy MixMusic keeps: nothing
// that could leave the folder.
var backgroundFileRe = regexp.MustCompile(`^picture-[0-9a-f]{12}\.(?:jpg|png|gif)$`)

// ValidBackgroundFile reports whether name is the name of a copy.
func ValidBackgroundFile(name string) bool { return backgroundFileRe.MatchString(name) }

// Shows tells whether the picture shows: there is one, and it is on.
func (b Background) Shows() bool { return b.On && b.File != "" }

// clean is b with every value in its range.
func (b Background) clean(d Background) Background {
	if !ValidBackgroundFile(b.File) {
		b.File = ""
	}
	b.Blur = min(max(b.Blur, 0), BackgroundBlurMax)
	b.Contrast = min(max(b.Contrast, BackgroundLevelMin), BackgroundLevelMax)
	b.Brightness = min(max(b.Brightness, BackgroundLevelMin), BackgroundLevelMax)
	if b.Fit != BackgroundWhole {
		b.Fit = BackgroundFill
	}
	b.FocalX, b.FocalY = unit(b.FocalX, d.FocalX), unit(b.FocalY, d.FocalY)
	b.Dim = min(max(b.Dim, 0), BackgroundDimMax)
	b.Panels = min(max(b.Panels, BackgroundPanelsMin), BackgroundPanelsMax)
	return b
}

// unit is v if it is from 0 to 1, else def.
func unit(v, def float64) float64 {
	if !(v >= 0 && v <= 1) {
		return def
	}
	return v
}
