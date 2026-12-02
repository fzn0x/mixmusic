package main

import "github.com/fzn0x/mixmusic/internal/app"

// onPhone tells whether MixMusic runs on a phone or a tablet (app.OnPhone),
// for the windows to leave out what belongs to computers: tests set it to
// try what phones show.
var onPhone = app.OnPhone()
