package main

import "github.com/fzn0x/mixmusic/internal/app"

// onPhone tells whether MixMusic runs on a phone or a tablet (app.OnPhone),
// for the windows to leave out what belongs to computers: tests set it to
// try what phones show.
var onPhone = app.OnPhone()

// phoneWindow tells whether the window is a phone's: a phone's or a
// tablet's in the phone's layout, with the tabs along its foot, and the
// now playing sheet in place of the side panel and the mini player
// (#1106, #1118). Its texts tell of what it shows. A computer's window as
// narrow keeps the computer's, for the layout it widens to again.
func (s *shell) phoneWindow() bool { return onPhone && s.phone.on }

// opensFolders tells whether the system shows MixMusic's folders in a file
// manager and gives it others from a picker: computers do, and phones,
// whose apps keep their files to themselves, don't (#893).
func opensFolders() bool { return !onPhone }
