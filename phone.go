package main

import "github.com/fzn0x/mixmusic/internal/app"

// onPhone tells whether MixMusic runs on a phone or a tablet (app.OnPhone),
// for the windows to leave out what belongs to computers: tests set it to
// try what phones show.
var onPhone = app.OnPhone()

// opensFolders tells whether the system shows MixMusic's folders in a file
// manager and gives it others from a picker: computers do, and phones,
// whose apps keep their files to themselves, don't (#893).
func opensFolders() bool { return !onPhone }
