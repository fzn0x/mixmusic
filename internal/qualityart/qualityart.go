// Package qualityart holds the icons of the badges that tell the quality of what
// plays (#1731).
//
// The symbol of Opus is that of the Opus project's logo, doc/opus_logo.svg of
// its sources, under the license of libopus (opus.License). Wave and Bars are
// wave-sine-bold and waveform-bold of Phosphor, and FLAC, the project's name as
// its logo writes it, is flac-16 of Qlementine Icons, both under the MIT
// license. Surround is MixMusic's own.
package qualityart

import (
	_ "embed"
	"strconv"
)

var (
	//go:embed LICENSE.phosphor
	phosphor string
	//go:embed LICENSE.qlementine-icons
	qlementine string
	// License is that of Phosphor's icons and of Qlementine Icons', which
	// copies must reproduce.
	License = "Phosphor\n\n" + phosphor + "\n\nQlementine Icons\n\n" + qlementine
)

// Icon is a drawing, a path in a box as wide as it is high.
type Icon struct {
	box  int
	path string
}

// SVG is the icon as an SVG image, in the colour of the text around it.
func (i Icon) SVG() []byte {
	box := strconv.Itoa(i.box)
	return []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ` + box + ` ` + box + `" fill="currentColor" fill-rule="evenodd"><path d="` + i.path + `"/></svg>`)
}

var (
	// Opus is the symbol of Opus.
	Opus = Icon{24, "M22.45 6.42C21.22 5.39 19.32 4.7 16.76 4.35L14.88 10.33C14.84 10.55 14.77 10.8 14.66 11.09C14.47 11.57 14.24 11.96 13.97 12.27C13.7 12.58 13.39 12.83 13.05 13C12.72 13.18 12.35 13.3 11.95 13.37C11.56 13.44 11.15 13.46 10.72 13.43C10.3 13.41 9.94 13.35 9.64 13.26C9.35 13.17 9.07 13.02 8.82 12.81C8.64 12.6 8.53 12.33 8.5 11.99C8.47 11.65 8.56 11.24 8.75 10.74C8.92 10.31 9.14 9.93 9.4 9.62C9.67 9.3 9.98 9.05 10.33 8.87C10.67 8.7 11.03 8.58 11.42 8.52C11.8 8.46 12.23 8.44 12.71 8.47C13.1 8.49 13.46 8.55 13.8 8.65C13.96 8.69 14.1 8.75 14.22 8.82L15.67 4.23C15.31 4.19 14.94 4.17 14.57 4.14C10.92 3.93 7.86 4.35 5.38 5.4C2.9 6.46 1.24 8.02 0.42 10.09C0.17 10.72 0.04 11.32 0.02 11.88L0.01 11.88C-0.22 15.95 2.39 18.24 4.01 19.26C4.66 19.69 5.23 19.91 5.23 19.91L5.97 17.54L6.19 16.96C7.17 17.15 8.25 17.27 9.45 17.34C13.12 17.56 16.19 17.14 18.67 16.09C21.15 15.03 22.79 13.49 23.59 11.44C24.39 9.39 24.01 7.72 22.45 6.42Z"}
	// FLAC is the name of FLAC, as its logo writes it.
	FLAC = Icon{16, "M.821 7.73L0 7.728l.295-1.4l.526.001V6.2q.001-.58.181-.992q.182-.421.511-.686q.341-.274.809-.4a4 4 0 0 1 1.05-.128l.397 1.56l-.481-.01c-.306-.007-.535.065-.683.203c-.144.133-.213.345-.213.595l.906-.017v1.4h-.906v3.99l-1.57.18v-4.17zM5.79 4.21l.005 7.52l-1.59.204v-7.54l1.59-.182zM6.22 10.1c0-1.14.742-1.93 1.84-1.92c.551.003.974.161 1.26.469l.002-.299a.77.77 0 0 0-.25-.602c-.158-.149-.41-.224-.773-.224c-.274 0-.552.045-.77.106a2.7 2.7 0 0 0-.534.182l.238-1.46q.152-.064.53-.142c.252-.053.57-.079.963-.079c.58 0 1.14.174 1.51.515c.44.403.54.688.542 1.48c.005 1.21-.103 3.68-.103 3.68l-1.38.135l.003-.48c-.292.356-.715.561-1.24.565c-1.04.007-1.84-.782-1.84-1.92zm3.05-.111c0-.427-.339-.716-.771-.716s-.771.292-.771.716c0 .425.317.716.771.716s.771-.289.771-.716M11.3 9.04c0-1.75 1.25-2.95 2.83-2.95c.726 0 1.38.252 1.88.694l-.835 1.22a1.27 1.27 0 0 0-.924-.382c-.737 0-1.36.578-1.36 1.42c0 .77.588 1.43 1.36 1.43c.391 0 .721-.148.954-.402l.85 1.23c-.49.448-1.15.704-1.92.704c-1.66 0-2.83-1.2-2.83-2.95z"}
	// Wave is a wave, for what keeps every sample.
	Wave = Icon{256, "M242.86 133.1c-23 49-43 70.9-64.82 70.9c-27.64 0-43.8-34.44-60.9-70.9c-7.14-15.32-14.61-31.1-22.22-42.37C88.39 81.09 82.53 76 78 76c-3.82 0-18.24 4.12-43.09 57.1a12 12 0 0 1-21.73-10.2c23-49 43-70.9 64.82-70.9c27.64 0 43.8 34.44 60.9 70.9c7.19 15.32 14.61 31.15 22.22 42.37c6.53 9.64 12.39 14.73 17 14.73c3.82 0 18.24-4.12 43.09-57.1a12 12 0 0 1 21.73 10.2Z"}
	// Bars are levels, for what leaves some out.
	Bars = Icon{256, "M60 96v64a12 12 0 0 1-24 0V96a12 12 0 0 1 24 0m28-76a12 12 0 0 0-12 12v192a12 12 0 0 0 24 0V32a12 12 0 0 0-12-12m40 32a12 12 0 0 0-12 12v128a12 12 0 0 0 24 0V64a12 12 0 0 0-12-12m40 32a12 12 0 0 0-12 12v64a12 12 0 0 0 24 0V96a12 12 0 0 0-12-12m40-16a12 12 0 0 0-12 12v96a12 12 0 0 0 24 0V80a12 12 0 0 0-12-12"}
	// Surround is five speakers around who listens, for 5.1.
	Surround = Icon{24, "M4 7a2.4 2.4 0 1 0 0 4.8a2.4 2.4 0 1 0 0-4.8M12 2.5a2.4 2.4 0 1 0 0 4.8a2.4 2.4 0 1 0 0-4.8M20 7a2.4 2.4 0 1 0 0 4.8a2.4 2.4 0 1 0 0-4.8M6.5 16.5a2.4 2.4 0 1 0 0 4.8a2.4 2.4 0 1 0 0-4.8M17.5 16.5a2.4 2.4 0 1 0 0 4.8a2.4 2.4 0 1 0 0-4.8"}
)
