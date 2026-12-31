package main

import "github.com/egoist/mygo/ui"

// alertText is a text that tells of a problem just met, as why a page can't
// show, which screen readers read out as it appears (errorAlert). What stands
// for days, as a folder that can't be read, is plain text, read in its turn, as
// is what tells of an address half typed.
func (s *shell) alertText(text string) ui.Element { return errorAlert(ui.Text(text)) }

// errorAlert has screen readers read t, the problem met, out at once as it
// appears or changes, a computer's and a phone's alike. Announce it nowhere
// else: a phone's would say it twice.
func errorAlert(t ui.Element) ui.Element { return withRole(t, ui.RoleAlert) }
