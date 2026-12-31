package main

import (
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/brand"
)

// The icons of the services what plays comes from, which mark it as theirs
// (sourceMark), as Simple Icons draws them (brand). The marks are their
// owners' (docs/license.md).
var servicePaths = map[string]string{
	"spotify":      brand.SpotifyIcon,
	"youtubeMusic": brand.YouTubeMusicIcon,
}

var serviceIcons = makeServiceIcons()

func makeServiceIcons() map[string]*ui.SVG {
	icons := make(map[string]*ui.SVG, len(servicePaths))
	for name, d := range servicePaths {
		icons[name] = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor"><path d="` + d + `"/></svg>`))
	}
	return icons
}
